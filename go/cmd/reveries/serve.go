package main

import (
	"cmp"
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
	if file := os.Getenv("REVERIES_READY_URL_FILE"); file != "" {
		address := *listener.Addr().(*net.TCPAddr)
		if address.IP.IsUnspecified() {
			if address.IP.To4() != nil {
				address.IP = net.IPv4(127, 0, 0, 1)
			} else {
				address.IP = net.IPv6loopback
			}
		}
		readyPath := strings.TrimSuffix(server.RouterPrefix(gallery.config.Server.Prefix), "/") + "/ready"
		ready := url.URL{Scheme: "http", Host: address.String(), Path: readyPath}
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
		err := httpServer.Serve(listener)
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
		sources.WatchOptions.Presence = gallery.presence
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

// discoverPlugins asks the services every pluginRetryInterval while somebody is
// there and requests an import each time one starts to answer. A service may
// also have been away unseen: after an import it left incomplete, the next
// answer requests one. A registration error ends the server, as it does at
// start.
func discoverPlugins(ctx context.Context, gallery *Gallery, services *plugins.Services) error {
	if services == nil {
		return nil
	}
	answering := services.Answering(ctx)
	arrivals := gallery.presence.Arrivals()
	asked := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case incomplete := <-gallery.imported:
			// An import asked for here that stays incomplete asks for no other,
			// so a service that answers with errors starts no loop.
			if incomplete && !asked {
				answering = 0
			}
			asked = false
			continue
		case <-arrivals:
		case <-time.After(pluginRetryInterval):
		}
		if !gallery.presence.Here() {
			continue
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
			asked = true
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

// reportImport tells the plugin loop how an import ended.
func (gallery *Gallery) reportImport(incomplete bool) {
	select {
	case gallery.imported <- incomplete:
	default:
	}
}

// publishImport has the database of this process's own import loaded at once,
// with or without anybody there.
func (gallery *Gallery) publishImport() {
	select {
	case gallery.published <- struct{}{}:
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
	options.Published = gallery.publishImport
	report := func(result gallerypipeline.ImportResult, runErr error) error {
		if runErr != nil {
			return runErr
		}
		gallery.reportImport(result.Incomplete)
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
		Retry:         10 * time.Second,
		ImportOnStart: true,
		Unwatched:     inGalleryTrash,
	}
}

func (gallery *Gallery) logStartup() {
	if gallery.plugins != nil {
		for _, status := range gallery.plugins.Catalog() {
			if detail := cmp.Or(status.Error, status.HealthError, status.Warning); detail != "" {
				gallery.errorf("plugin service %s failed: %s", status.URL, detail)
			}
		}
	}
}

func (gallery *Gallery) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok"})
}

func (gallery *Gallery) handleReady(writer http.ResponseWriter, _ *http.Request) {
	if gallery.readinessError() != nil {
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
