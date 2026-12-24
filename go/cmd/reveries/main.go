package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/kronael/reveries/go/internal/common"
	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const shutdownTimeout = 5 * time.Second

type sourceLaunch struct {
	Import       bool
	Watch        bool
	Options      gallerypipeline.ImportOptions
	WatchOptions gallerypipeline.WatchOptions
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Failed:", err)
		var exitErr *cliExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.Code)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	runtime, err := defaultCLIRuntime()
	if err != nil {
		return err
	}
	return runCLI(context.Background(), args, runtime)
}

type Gallery struct {
	DatabaseFile string
	EventsFile   string
	StorageDir   string
	WebappDir    string
	Address      string
	KeyFile      string
	CertFile     string

	config      *galleryConfig
	logger      *log.Logger
	errorLogger *log.Logger

	trusted []server.WhitelistRule

	sources    []server.DownloadableSource
	debugToken string

	plugins *plugins.ExtensionRegistry

	webapp              *common.JSObject
	basePath            string
	injectRemoteConsole bool

	streams  *eventStreams
	sessions *sessionStore
	guesses  *server.Guesses

	importAgain chan struct{}

	refreshMutex  sync.Mutex
	sourceMutex   sync.Mutex
	usersMutex    sync.Mutex
	stateMutex    sync.RWMutex
	accessState   *access
	generation    *galleryGeneration
	databaseError error
	eventsError   error
}

func loadGallery(configFile string) (*Gallery, error) {
	absoluteConfig, err := filepath.Abs(configFile)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	config, err := readGalleryConfig(absoluteConfig, environment())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", absoluteConfig, err)
	}
	registry := newExtensionRegistry()
	if _, err := loadConfiguredPluginServices(
		context.Background(), config, registry,
	); err != nil {
		return nil, err
	}
	return loadConfiguredGallery(absoluteConfig, config, registry)
}

func loadConfiguredGallery(
	absoluteConfig string,
	config *galleryConfig,
	registry *plugins.ExtensionRegistry,
) (*Gallery, error) {
	databaseFile := config.Database.File
	eventsFile := config.Events.File
	storageDir := config.Storage.Dir
	if databaseFile == "" {
		return nil, fmt.Errorf("database.file is not set in %s", absoluteConfig)
	}
	if storageDir == "" {
		return nil, fmt.Errorf("storage.dir is not set in %s", absoluteConfig)
	}

	webappDir, err := resolveWebappDir(os.Getenv("REVERIES_WEBAPP_DIR"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(webappDir, "index.html")); err != nil {
		return nil, fmt.Errorf("webapp index not found in %s: %w", webappDir, err)
	}
	indexFile, _, err := server.OpenRegularFileInRoot(webappDir, "index.html")
	if err != nil {
		return nil, fmt.Errorf("webapp index not found in %s: %w", webappDir, err)
	}
	if err := indexFile.Close(); err != nil {
		return nil, fmt.Errorf("close webapp index in %s: %w", webappDir, err)
	}

	logger := log.New(os.Stdout, "[reveries] ", 0)
	debugToken, err := remoteDebugToken(config.Server.RemoteConsoleToken)
	if err != nil {
		return nil, err
	}
	trusted := server.CompileTrusted(config.trustedProxies())
	snapshot, err := loadUsers(config)
	if err != nil {
		return nil, err
	}

	prefixOrBase := config.Server.Prefix
	if prefixOrBase == "" {
		prefixOrBase = config.Server.BasePath
	}

	downloadableSources := config.downloadableSources()
	gallery := &Gallery{
		DatabaseFile: databaseFile,
		EventsFile:   eventsFile,
		StorageDir:   storageDir,
		WebappDir:    webappDir,
		Address: net.JoinHostPort(
			config.Server.Host, strconv.Itoa(int(*config.Server.Port)),
		),
		KeyFile:     config.Server.Key,
		CertFile:    config.Server.Cert,
		config:      config,
		logger:      logger,
		errorLogger: log.New(logger.Writer(), logger.Prefix(), logger.Flags()),
		trusted:     trusted,
		sources:     downloadableSources,
		plugins:     registry,
		debugToken:  debugToken,
		webapp: server.StaticWebappState(
			config.Webapp.object(), downloadableSources,
		),
		basePath:            server.BrowserBasePath(prefixOrBase),
		injectRemoteConsole: config.Server.RemoteConsoleToken != "",
		streams:             newEventStreams(),
		sessions:            newSessionStore(),
		guesses:             server.NewGuesses(),
		importAgain:         make(chan struct{}, 1),
	}
	gallery.accessState, err = gallery.newAccess(snapshot.Users)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for index, invite := range snapshot.Invites {
		if invite.isActive(now) && invite.Filter != nil && *invite.Filter != "" {
			if err := gallery.validateInviteFilter(invite.Filter); err != nil {
				return nil, fmt.Errorf("server.auth.usersFile invite %d: %w", index+1, err)
			}
		}
	}
	gallery.accessState.invites, gallery.accessState.links = snapshot.Invites, snapshot.Links
	if err := gallery.reload(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return gallery, nil
}

func readDatabase(file string) (*common.JSObject, []*query.Entry, error) {
	handle, err := os.Open(file)
	if err != nil {
		return nil, nil, fmt.Errorf("open database %s: %w", file, err)
	}
	defer handle.Close()

	reader, err := gzip.NewReader(handle)
	if err != nil {
		return nil, nil, fmt.Errorf("read database %s: %w", file, err)
	}
	defer reader.Close()

	decoder := json.NewDecoder(reader)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, nil, fmt.Errorf("parse database %s: not an object", file)
	}

	header := &common.JSObject{}
	entries := []*query.Entry{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("parse database %s: %w", file, err)
		}
		name, isName := token.(string)
		if !isName {
			return nil, nil, fmt.Errorf("parse database %s: bad key", file)
		}

		if name == "data" {
			var raw []json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return nil, nil, fmt.Errorf("parse database %s data: %w", file, err)
			}
			entries = make([]*query.Entry, len(raw))
			for index, data := range raw {
				entry, err := query.DecodeEntry(data)
				if err != nil {
					return nil, nil, fmt.Errorf(
						"parse database %s entry %d: %w", file, index, err,
					)
				}
				entries[index] = entry
			}
			continue
		}

		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, nil, fmt.Errorf("parse database %s %s: %w", file, name, err)
		}
		header.Properties = append(
			header.Properties, common.Property{Name: name, Value: value},
		)
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, nil, fmt.Errorf("parse database %s: incomplete object", file)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, nil, fmt.Errorf("parse database %s: trailing JSON", file)
		}
		return nil, nil, fmt.Errorf("parse database %s: %w", file, err)
	}
	return header, entries, nil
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

func (gallery *Gallery) handleDatabase(writer http.ResponseWriter, request *http.Request) {
	generation := gallery.snapshot()

	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}

	text, display, err := server.RequestQueryText(request.URL.Query())
	var selected []*query.Entry
	if err == nil {
		selected, err = gallery.query(request, generation.entries, text)
	}
	if err != nil {
		gallery.logf("Failed to filter database with query %q: %s",
			display, server.ErrorChain(err))
		writeError(writer, http.StatusBadRequest,
			"Failed to filter database with query '"+display+"': "+common.JSError(err))
		return
	}
	entries := rawEntries(selected)

	params := request.URL.Query()
	offset := queryParam(params, "offset")
	limit := queryParam(params, "limit")

	paginated := server.DatabasePaginated(offset, limit)
	page := server.DatabasePage{}
	if paginated {
		page = server.DatabasePageOf(offset, limit, float64(len(entries)))
		entries = server.SliceEntries(entries, page)
	}

	body := server.DatabaseResponseBody(generation.header, entries, page, paginated)
	rendered, err := json.Marshal(body)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not render the database")
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store, no-cache")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(rendered)
}

func (gallery *Gallery) handleFiles(writer http.ResponseWriter, request *http.Request) {
	name, found := strings.CutPrefix(request.URL.Path, "/files/")
	if !found {
		name, found = strings.CutPrefix(request.URL.Path, "/view/files/")
	}
	if !found || name == "" {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}

	id := storageEntryID(name)
	shown, err := gallery.visibility(request, gallery.withTrash(request, gallery.snapshot(), id), []string{id})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	if !shown(id) {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	gallery.serveStored(writer, request, name, gallery.cacheScope(request))
}

func (gallery *Gallery) serveStored(writer http.ResponseWriter, request *http.Request, name, scope string) {
	handle, info, err := server.OpenRegularFileInRoot(gallery.StorageDir, name)
	if err != nil {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	writer.Header().Set("Cache-Control", scope+", no-cache")
	writer.Header().Set("ETag", fmt.Sprintf("\"%x-%x\"", info.Size(), info.ModTime().UnixNano()))
	server.ServeOpenFile(writer, request, handle, info)
}

func storageEntryID(name string) string {
	first, rest, _ := strings.Cut(name, "/")
	second, last, _ := strings.Cut(rest, "/")
	prefix, _, _ := strings.Cut(last, "-")
	if len(first) != 2 || len(second) != 2 || strings.Contains(last, "/") {
		return ""
	}
	return first + second + prefix
}

func (gallery *Gallery) cacheScope(request *http.Request) string {
	if gallery.accessFor(request).auth != nil {
		return "private"
	}
	return "public"
}

func (gallery *Gallery) routes() http.Handler {
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	protected := http.NewServeMux()
	protected.Handle("/text-embed", methods(server.TextEmbedHandler(
		apiServerURL, apiServerTimeout, gallery.errorf,
	), http.MethodPost))
	protected.Handle("/text-embed/", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/api/search.json", methods(
		http.HandlerFunc(gallery.handleSearch), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/suggest.json", methods(
		http.HandlerFunc(gallery.handleSuggest), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/entry/{id}", methods(
		http.HandlerFunc(gallery.handleEntry), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/database.json", methods(
		http.HandlerFunc(gallery.handleDatabase), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/events.json", methods(
		http.HandlerFunc(gallery.handleEvents), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/people/merge", methods(gallery.signedIn(http.HandlerFunc(gallery.handlePersonMerge)), http.MethodPost))
	protected.Handle("/api/events", methods(
		http.HandlerFunc(gallery.handlePushEvent), http.MethodPost,
	))
	protected.Handle("/api/events/stream", methods(
		http.HandlerFunc(gallery.handleEventStream), http.MethodGet,
	))
	protected.Handle("/api/sources", methods(
		http.HandlerFunc(gallery.handleSources), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/sources/", methods(
		http.HandlerFunc(gallery.handleSources), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/plugins.json", methods(
		http.HandlerFunc(gallery.handlePlugins), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/api/zip", methods(
		http.HandlerFunc(gallery.handleZip), http.MethodGet, http.MethodPost,
	))
	protected.Handle("/api/move", methods(
		http.HandlerFunc(gallery.handleMove), http.MethodGet, http.MethodPost,
	))
	protected.Handle("/mcp", methods(gallery.mcpHandler(protected), http.MethodPost))
	protected.Handle("/mcp/", http.HandlerFunc(handleUnknownAPI))
	if gallery.debugToken != "" {
		protected.Handle("/api/debug/console", methods(
			http.HandlerFunc(gallery.handleDebugConsole), http.MethodPost,
		))
	}
	protected.Handle("/api", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/api/", http.HandlerFunc(handleUnknownAPI))
	protected.Handle("/files", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/files/", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/view/files", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/view/files/", methods(
		http.HandlerFunc(gallery.handleFiles), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/plugins", methods(
		http.HandlerFunc(handleUnknownPluginAsset), http.MethodGet, http.MethodHead,
	))
	protected.Handle("/plugins/", methods(
		http.HandlerFunc(handleUnknownPluginAsset), http.MethodGet, http.MethodHead,
	))
	for pattern, handler := range gallery.adminRoutes() {
		protected.Handle(pattern, gallery.admin(handler))
	}
	for pattern, handler := range gallery.photoLinkRoutes() {
		protected.Handle(pattern, gallery.signedIn(handler))
	}
	for pattern, handler := range gallery.accountRoutes() {
		protected.Handle(pattern, gallery.signedIn(handler))
	}
	protected.Handle("/auth/logout", methods(
		http.HandlerFunc(gallery.handleLogout), http.MethodPost,
	))
	protected.Handle("/", methods(
		http.HandlerFunc(gallery.handleWebapp), http.MethodGet, http.MethodHead,
	))

	outer := http.NewServeMux()
	outer.Handle("/about", methods(http.HandlerFunc(gallery.handleAbout), http.MethodGet, http.MethodHead))
	for _, path := range []string{"/privacy", "/terms"} {
		outer.Handle(path, methods(http.HandlerFunc(gallery.handlePolicy), http.MethodGet, http.MethodHead))
	}
	outer.Handle("/health", methods(
		http.HandlerFunc(gallery.handleHealth), http.MethodGet, http.MethodHead,
	))
	outer.Handle("/ready", methods(
		http.HandlerFunc(gallery.handleReady), http.MethodGet, http.MethodHead,
	))
	outer.Handle("GET /auth/share/{token}", http.HandlerFunc(gallery.handleShareSignIn))
	for pattern, up := range map[string]string{"GET /share/{id}": "../", "GET /share/{id}/{$}": "../../"} {
		outer.Handle(pattern, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			redirect(writer, up+"view/"+url.PathEscape(request.PathValue("id")))
		}))
	}
	outer.Handle("GET /s/{name}", http.HandlerFunc(gallery.handlePhotoLink))
	outer.Handle("GET /s/{name}/photo", gallery.handlePhotoLinkFile(sharedPhoto))
	outer.Handle("GET /s/{name}/video", gallery.handlePhotoLinkFile(sharedVideo))
	outer.Handle("GET /join/{token}", http.HandlerFunc(gallery.handleJoin))
	for pattern, handler := range gallery.oauthRoutes() {
		outer.Handle(pattern, handler)
	}
	crossOrigin := http.NewCrossOriginProtection()
	// validated at load
	origin, _ := server.PublicOrigin(gallery.config.Server.PublicURL)
	if origin != "" {
		// well formed by PublicOrigin
		_ = crossOrigin.AddTrustedOrigin(origin)
	}
	outer.Handle("/auth/sign-in", crossOrigin.Handler(methods(
		http.HandlerFunc(gallery.handleSignIn), http.MethodGet, http.MethodHead, http.MethodPost,
	)))
	application := gallery.staticAssets(
		gallery.gate(crossOrigin.Handler(protected)),
	)
	outer.Handle("/", server.Compression(application))
	prefix := server.RouterPrefix(gallery.config.Server.Prefix)
	return server.SecurityHeaders(gallery.errorPages(rejectUnsafePath(mountPrefix(prefix, outer))))
}

func (gallery *Gallery) staticAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead {
			if server.IsIndex(request.URL.Path) || reservedHTTPPath(request.URL.Path) {
				next.ServeHTTP(writer, request)
				return
			}
			handle, info, err := gallery.assetFile(request.URL.Path)
			if err == nil {
				// Response completion makes a close error unactionable.
				defer handle.Close() //nolint:errcheck
				writer.Header().Set("Cache-Control", "public, max-age=3600")
				if strings.HasPrefix(request.URL.Path, "/assets/") {
					writer.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if strings.HasSuffix(request.URL.Path, ".webmanifest") {
					writer.Header().Set("Content-Type", "application/manifest+json")
				}
				server.ServeOpenFile(writer, request, handle, info)
				return
			}
			if filepath.Ext(request.URL.Path) != "" && !strings.HasPrefix(request.URL.Path, "/search/") {
				writeError(writer, http.StatusNotFound, "File not found")
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func (gallery *Gallery) assetFile(requestPath string) (*os.File, os.FileInfo, error) {
	if server.IsIndex(requestPath) || reservedHTTPPath(requestPath) {
		return nil, nil, os.ErrNotExist
	}
	return server.OpenRegularFileInRoot(
		gallery.WebappDir, strings.TrimPrefix(requestPath, "/"),
	)
}

func (gallery *Gallery) handleWebapp(writer http.ResponseWriter, request *http.Request) {
	handle, _, err := server.OpenRegularFileInRoot(gallery.WebappDir, "index.html")
	if err != nil {
		writeError(writer, http.StatusNotFound,
			"Failed to read index.html. Please see server logs for details")
		return
	}
	// The read result owns the response; a close error cannot change it.
	defer handle.Close() //nolint:errcheck
	html, err := io.ReadAll(handle)
	if err != nil {
		writeError(writer, http.StatusNotFound,
			"Failed to read index.html. Please see server logs for details")
		return
	}

	var share sharedPage
	bootstrap := searchPage{Items: []searchItem{}, Limit: 200}
	bootstrapQuery := ""
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		if strings.Trim(request.URL.Path, "/") != "plugin-status" {
			writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
			return
		}
	} else {
		id := server.ViewID(request.URL.EscapedPath())
		share, err = gallery.sharePage(request, gallery.withTrash(request, generation, id).entries)
		if err != nil {
			gallery.errorf("Failed to query the shared entry: %s", server.ErrorChain(err))
			writeError(writer, http.StatusInternalServerError,
				"Failed to query the shared entry. Please see server logs for details")
			return
		}
		var status int
		bootstrap, bootstrapQuery, status, err = gallery.bootstrapPage(request, generation, share)
		if err != nil {
			writeError(writer, status, server.ErrorChain(err))
			return
		}
	}
	state := &common.JSObject{Properties: append([]common.Property{}, gallery.webapp.Properties...)}
	state.Properties = append(state.Properties,
		common.Property{Name: "searchPage", Value: bootstrap},
		common.Property{Name: "searchQuery", Value: bootstrapQuery})
	user, err := gallery.webappUser(request)
	if err != nil {
		gallery.errorf("Failed to read the user's picture: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to read the user's picture. Please see server logs for details")
		return
	}
	if gallery.isShareUser(request) {
		state = server.AppendDisabled(state, "edit")
		state.Properties = append(state.Properties, common.Property{Name: "shareSession", Value: true})
	} else if user != nil {
		state.Properties = append(state.Properties, common.Property{Name: "user", Value: user})
	}
	serialized, err := json.Marshal(state)
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Could not render the page state. Please see server logs for details")
		return
	}

	basePath := gallery.basePath
	if basePath == "/" {
		basePath = server.RelativeBase(request.URL.EscapedPath())
	}
	page := server.InjectWebapp(string(html), server.WebappState{
		BasePath:            basePath,
		InjectRemoteConsole: gallery.injectRemoteConsole,
		SerializedState:     string(serialized),
	})
	if share.metaTags != "" {
		page = server.InjectSocialMetaTags(page, share.metaTags)
	}

	for _, header := range server.WebappHeaders() {
		writer.Header().Set(header[0], header[1])
	}
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write([]byte(page))
	}
}

func (gallery *Gallery) logf(format string, args ...any) {
	gallery.logger.Printf(format, args...)
}

func (gallery *Gallery) errorf(format string, args ...any) {
	gallery.errorLogger.Printf(format, args...)
}

func queryParam(query url.Values, name string) any {
	if !query.Has(name) {
		return nil
	}
	return query.Get(name)
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	server.WriteError(writer, status, message)
}

func environment() map[string]string {
	values := map[string]string{}
	for _, entry := range os.Environ() {
		name, value, found := strings.Cut(entry, "=")
		if found {
			values[name] = value
		}
	}
	return values
}
