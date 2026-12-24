package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/server"
)

const shutdownTimeout = 5 * time.Second

type sourceLaunch struct {
	Import       bool
	Watch        bool
	Options      gallerypipeline.ImportOptions
	WatchOptions gallerypipeline.WatchOptions
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

var pluginRetryInterval = 5 * time.Second

func serveWithContext(
	ctx context.Context,
	gallery *Gallery,
	sources sourceLaunch,
) error {
	httpServer := newHTTPServer(gallery.Address, gallery.routes())

	listener, err := net.Listen("tcp", gallery.Address)
	if err != nil {
		return err
	}
	useTLS := gallery.KeyFile != "" && gallery.CertFile != ""
	if file := os.Getenv("REVERIES_READY_URL_FILE"); file != "" {
		address := *listener.Addr().(*net.TCPAddr)
		if address.IP.IsUnspecified() {
			if address.IP.To4() != nil {
				address.IP = net.IPv4(127, 0, 0, 1)
			} else {
				address.IP = net.IPv6loopback
			}
		}
		scheme := "http"
		if useTLS {
			scheme = "https"
		}
		readyPath := strings.TrimSuffix(server.RouterPrefix(gallery.config.Server.Prefix), "/") + "/ready"
		ready := url.URL{Scheme: scheme, Host: address.String(), Path: readyPath}
		if err := os.WriteFile(file, []byte(ready.String()+"\n"), 0o600); err != nil {
			listener.Close()
			return fmt.Errorf("write readiness URL: %w", err)
		}
	}
	gallery.logStartup()
	lifecycleContext, stopLifecycle := context.WithCancel(ctx)
	databaseDone := gallery.watch(lifecycleContext)

	serverFailed := make(chan error, 1)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		gallery.logf(
			"serving %d entries on %s", gallery.entryCount(), listener.Addr(),
		)
		var err error
		if useTLS {
			err = httpServer.ServeTLS(listener, gallery.CertFile, gallery.KeyFile)
		} else {
			err = httpServer.Serve(listener)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverFailed <- err
		}
	}()

	sourceResults := make(chan error, 1)
	activeSource := sourceResults
	sourceDone := make(chan struct{})
	go func() {
		defer close(sourceDone)
		sources.WatchOptions.Again = gallery.importAgain
		group, groupContext := errgroup.WithContext(lifecycleContext)
		group.Go(func() error { return discoverPlugins(groupContext, gallery, sources.Options.Services) })
		group.Go(func() error {
			gallery.emptyTrashLoop(groupContext)
			return nil
		})
		group.Go(func() error { return runSourceLifecycle(groupContext, gallery, sources) })
		sourceResults <- group.Wait()
	}()

	var runErr error
	for runErr == nil {
		select {
		case err := <-serverFailed:
			runErr = err
		case err := <-activeSource:
			activeSource = nil
			if err != nil {
				runErr = err
			}
		case <-ctx.Done():
			gallery.logf("stopping")
			stopLifecycle()
			runErr = context.Canceled
		}
	}
	stopLifecycle()
	<-sourceDone
	<-databaseDone
	gallery.streams.close()

	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := httpServer.Shutdown(shutdownContext)
	if errors.Is(shutdownErr, context.DeadlineExceeded) {
		shutdownErr = httpServer.Close()
	}
	<-serverDone
	if runErr == context.Canceled && ctx.Err() != nil {
		runErr = nil
	}
	if activeSource != nil {
		if sourceErr := <-sourceResults; sourceErr != nil {
			runErr = errors.Join(runErr, sourceErr)
		}
	}
	select {
	case serverErr := <-serverFailed:
		runErr = errors.Join(runErr, serverErr)
	default:
	}
	return errors.Join(runErr, shutdownErr)
}

// discoverPlugins asks the services every pluginRetryInterval and requests an
// import each time one starts to answer. A registration error ends the server,
// as it does at start.
func discoverPlugins(ctx context.Context, gallery *Gallery, services *plugins.Services) error {
	if services == nil {
		return nil
	}
	answering := services.Answering(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pluginRetryInterval):
		}
		if err := services.Retry(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("plugin discovery: %w", err)
		}
		before := answering
		answering = services.Answering(ctx)
		if answering > before {
			gallery.logf("a plugin service answers now")
			gallery.requestImport()
		}
	}
}

func (gallery *Gallery) requestImport() {
	select {
	case gallery.importAgain <- struct{}{}:
	default:
	}
}

func runSourceLifecycle(
	ctx context.Context,
	gallery *Gallery,
	launch sourceLaunch,
) error {
	if !launch.Import {
		return nil
	}
	options := launch.Options
	options.Logf = gallery.logf
	report := func(result gallerypipeline.ImportResult, runErr error) error {
		if runErr != nil {
			return runErr
		}
		gallery.logf(
			"imported %d files, extracted %d, database %d entries",
			result.Indexed, result.Extracted, result.Entries,
		)
		return nil
	}
	for !launch.Watch {
		result, err := gallerypipeline.Import(ctx, options)
		if reportErr := report(result, err); reportErr != nil {
			if errors.Is(reportErr, context.Canceled) && ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("import sources: %w", reportErr)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-launch.WatchOptions.Again:
		}
	}
	err := gallerypipeline.Watch(
		ctx,
		options,
		launch.WatchOptions,
		func(result gallerypipeline.ImportResult, runErr error) error {
			if runErr == nil {
				return report(result, nil)
			}
			if !errors.Is(runErr, context.Canceled) {
				gallery.errorf("Failed to import sources: %s", runErr)
			}
			return nil
		},
	)
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("watch sources: %w", err)
	}
	return nil
}

func serverWatchOptions() gallerypipeline.WatchOptions {
	return gallerypipeline.WatchOptions{
		PollInterval:  time.Second,
		Delay:         10 * time.Second,
		MaxDelay:      10 * time.Minute,
		ImportOnStart: true,
	}
}

func (gallery *Gallery) logStartup() {
	if gallery.debugToken != "" {
		gallery.logf("remote debug token is: %s", gallery.debugToken)
	}
	if gallery.plugins != nil {
		for _, status := range gallery.plugins.Catalog() {
			if detail := firstNonempty(status.Error, status.HealthError, status.Warning); detail != "" {
				gallery.errorf("plugin service %s failed: %s", status.URL, detail)
			}
		}
	}
}

func (gallery *Gallery) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok"})
}

func (gallery *Gallery) handleReady(writer http.ResponseWriter, _ *http.Request) {
	if err := gallery.readinessError(); err != nil {
		gallery.errorf("Not ready: %s", err)
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{
			"status": "reload failed",
		})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok"})
}

func (gallery *Gallery) logf(format string, args ...any) {
	gallery.logger.Printf(format, args...)
}

func (gallery *Gallery) errorf(format string, args ...any) {
	gallery.errorLogger.Printf(format, args...)
}
