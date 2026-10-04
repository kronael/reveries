// Command gallery serves a Reveries gallery.
//
// This is the Go gallery server. It reads the same configuration, database,
// and storage layout the TypeScript gallery writes, and serves the same
// webapp, so a gallery built by either can be served by either.
//
// It serves; it does not yet build. Indexing, extraction, and database
// building remain with the TypeScript CLI until those are ported.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

// shutdownTimeout bounds how long in-flight requests have once a signal
// arrives.
const shutdownTimeout = 10 * time.Second

// initialEntryCount is how many entries the index page carries so the first
// screen renders before the database has been fetched.
const initialEntryCount = 50

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Failed:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command, configFile, err := parseArgs(args)
	if err != nil {
		return err
	}
	if command != "serve" {
		return fmt.Errorf("unknown command %q, expected serve", command)
	}

	gallery, err := loadGallery(configFile)
	if err != nil {
		return err
	}
	return serve(gallery)
}

// parseArgs reads the command and the configuration file it runs against.
func parseArgs(args []string) (command, configFile string, err error) {
	command = "serve"
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case "-c", "--config":
			if index+1 >= len(args) {
				return "", "", errors.New("-c needs a configuration file")
			}
			index++
			configFile = args[index]
		case "-h", "--help":
			fmt.Println("Usage: gallery serve -c <config>")
			os.Exit(0)
		default:
			if strings.HasPrefix(args[index], "-") {
				return "", "", fmt.Errorf("unknown option %q", args[index])
			}
			command = args[index]
		}
	}
	if configFile == "" {
		configFile = os.Getenv("GALLERY_CONFIG")
	}
	if configFile == "" {
		return "", "", errors.New("no configuration file given; use -c or GALLERY_CONFIG")
	}
	return command, configFile, nil
}

// Gallery is everything one served gallery needs.
type Gallery struct {
	DatabaseFile string
	EventsFile   string
	StorageDir   string
	WebappDir    string
	Address      string
	KeyFile      string
	CertFile     string

	config *galleryConfig
	logger *log.Logger
	auth   *server.Auth

	// queries runs every query the gallery answers.
	queries *plugins.QueryExecutor

	// webapp is the state every index page shares; basePath is the configured
	// base of the browser application and injectRemoteConsole says whether
	// the page loads the remote console.
	webapp              *common.JSObject
	basePath            string
	injectRemoteConsole bool

	// streams are the browsers watching for events.
	streams *eventStreams
	// eventMutex serializes appends so two writers cannot interleave.
	eventMutex sync.Mutex

	// mutex guards the loaded database, which a reload replaces.
	mutex    sync.RWMutex
	header   *common.JSObject
	entries  []*query.Entry
	loadedAt time.Time
}

// loadGallery reads the configuration and the database it names.
//
// A relative path in the configuration resolves against the configuration
// file's own directory, which is what the TypeScript loader does. See
// BUGS.md RV37 — the behaviour is kept, not the silence around it: this
// reports the directory it resolved against when a path is missing.
func loadGallery(configFile string) (*Gallery, error) {
	absoluteConfig, err := filepath.Abs(configFile)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	configDir := filepath.Dir(absoluteConfig)

	config, err := readGalleryConfig(absoluteConfig, environment())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", absoluteConfig, err)
	}

	resolve := func(value string) string {
		if value == "" || filepath.IsAbs(value) {
			return value
		}
		return filepath.Join(configDir, value)
	}

	databaseFile := resolve(config.Database.File)
	eventsFile := resolve(config.Events.File)
	storageDir := resolve(config.Storage.Dir)
	if databaseFile == "" {
		return nil, fmt.Errorf(
			"database.file is not set in %s (paths resolve against %s)",
			absoluteConfig, configDir,
		)
	}
	if storageDir == "" {
		return nil, fmt.Errorf(
			"storage.dir is not set in %s (paths resolve against %s)",
			absoluteConfig, configDir,
		)
	}

	webappDir := os.Getenv("GALLERY_WEBAPP_DIR")
	if webappDir == "" {
		webappDir = "/app/public"
	}
	if _, err := os.Stat(filepath.Join(webappDir, "index.html")); err != nil {
		return nil, fmt.Errorf("webapp index not found in %s: %w", webappDir, err)
	}

	logger := log.New(os.Stdout, "[gallery] ", 0)
	auth := server.NewAuth(config.authUsers(), config.authRules(), logger)
	apiServerURL, apiServerTimeout := config.apiServer()
	queries, err := server.NewQueryExecutor(server.QuerySettings{
		Users:            config.authUsers(),
		PublicFilter:     config.publicFilter(),
		APIServerURL:     apiServerURL,
		APIServerTimeout: apiServerTimeout,
	}, logger.Printf)
	if err != nil {
		return nil, err
	}

	prefixOrBase := config.Server.Prefix
	if prefixOrBase == "" {
		prefixOrBase = config.Server.BasePath
	}

	gallery := &Gallery{
		DatabaseFile: databaseFile,
		EventsFile:   eventsFile,
		StorageDir:   storageDir,
		WebappDir:    webappDir,
		Address: net.JoinHostPort(
			config.Server.Host, strconv.Itoa(int(*config.Server.Port)),
		),
		KeyFile:  resolve(config.Server.Key),
		CertFile: resolve(config.Server.Cert),
		config:   config,
		logger:   logger,
		auth:     auth,
		queries:  queries,
		webapp: server.StaticWebappState(
			config.Webapp.object(), config.downloadableSources(),
		),
		basePath:            server.BrowserBasePath(prefixOrBase),
		injectRemoteConsole: config.Server.RemoteConsoleToken != "",
		streams:             newEventStreams(),
	}
	if err := gallery.reload(); err != nil {
		return nil, err
	}
	return gallery, nil
}

// reload reads the database file into memory, replacing what is served.
//
// A database that cannot be read leaves the previous one in place, because a
// half-written rebuild must not empty a running gallery.
func (gallery *Gallery) reload() error {
	header, entries, err := readDatabase(gallery.DatabaseFile)
	if err != nil {
		return err
	}
	gallery.mutex.Lock()
	defer gallery.mutex.Unlock()
	gallery.header = header
	gallery.entries = entries
	gallery.loadedAt = time.Now()
	return nil
}

// readDatabase reads a gzipped gallery database, keeping the property order of
// its header so the served body matches the file.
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

	// The document is read key by key so the header keeps the order the file
	// wrote, and each entry keeps the bytes it was stored as next to its
	// decoded fields. Re-encoding the fields would sort their keys, which is
	// what the entry hash wants and what an HTTP response must not do.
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
	return header, entries, nil
}

// serve runs the HTTP server until a signal stops it.
func serve(gallery *Gallery) error {
	httpServer := &http.Server{
		Addr:              gallery.Address,
		Handler:           gallery.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	listener, err := net.Listen("tcp", gallery.Address)
	if err != nil {
		return err
	}
	gallery.logStartup()

	failed := make(chan error, 1)
	go func() {
		gallery.logf(
			"serving %d entries on %s", gallery.entryCount(), listener.Addr(),
		)
		var err error
		if gallery.KeyFile != "" && gallery.CertFile != "" {
			err = httpServer.ServeTLS(listener, gallery.CertFile, gallery.KeyFile)
		} else {
			err = httpServer.Serve(listener)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()

	select {
	case err := <-failed:
		return err
	case received := <-signals:
		gallery.logf("stopping on %s", received)
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return httpServer.Shutdown(shutdownContext)
}

// logStartup says which configured features the Go server does not provide.
func (gallery *Gallery) logStartup() {
	for _, plugin := range gallery.config.Plugins {
		if plugin.File != "" {
			gallery.logf(
				"plugin %s is a file plugin, which the Go server does not load",
				plugin.File,
			)
		}
	}
	importSources := gallery.config.Server.ImportSources
	if importSources != nil && *importSources {
		gallery.logf(
			"server.importSources is true; the Go server does not import " +
				"sources, run the batch CLI",
		)
	}
}

func (gallery *Gallery) loadedEntries() []*query.Entry {
	gallery.mutex.RLock()
	defer gallery.mutex.RUnlock()
	return gallery.entries
}

func (gallery *Gallery) entryCount() int {
	gallery.mutex.RLock()
	defer gallery.mutex.RUnlock()
	return len(gallery.entries)
}

func (gallery *Gallery) handleHealth(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok"})
}

func (gallery *Gallery) handleReady(writer http.ResponseWriter, _ *http.Request) {
	if gallery.entryCount() == 0 {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{
			"status": "no database",
		})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"status": "ok"})
}

// handleDatabase answers a database request with the entries its q parameter
// selects for the requesting user, paging when asked to.
func (gallery *Gallery) handleDatabase(writer http.ResponseWriter, request *http.Request) {
	gallery.mutex.RLock()
	header, loaded := gallery.header, gallery.entries
	gallery.mutex.RUnlock()

	if header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}

	text, display, err := server.QueryText(request.URL.Query()["q"])
	var selected []*query.Entry
	if err == nil {
		selected, err = gallery.query(request, loaded, text)
	}
	if err != nil {
		gallery.logf("Failed to filter database with query '%s': %s",
			display, server.ErrorChain(err))
		writeError(writer, http.StatusBadRequest,
			"Failed to filter database with query '"+display+"': "+common.JSError(err))
		return
	}
	entries := rawEntries(selected)

	// The parameters stay the strings they arrived as. The gallery decides
	// whether a page was asked for by truthiness, and "0" is a truthy string
	// where the number zero is not.
	params := request.URL.Query()
	offset := queryParam(params, "offset")
	limit := queryParam(params, "limit")

	paginated := server.DatabasePaginated(offset, limit)
	page := server.DatabasePage{}
	if paginated {
		page = server.DatabasePageOf(offset, limit, float64(len(entries)))
		entries = server.SliceEntries(entries, page)
	}

	body := server.DatabaseResponseBody(header, entries, page, paginated)
	// Marshalled, not serialized: the gallery serializer sorts property names
	// for the entry hash, and a response must keep the order it was written in.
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

// handleFiles serves a preview or original from the storage directory.
func (gallery *Gallery) handleFiles(writer http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(request.URL.Path, "/files/")
	if name == "" {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}

	root, err := filepath.Abs(gallery.StorageDir)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Storage is not readable")
		return
	}
	file := filepath.Join(root, filepath.FromSlash(name))
	// A file must stay inside the storage directory, so a traversing path is
	// refused rather than served. See BUGS.md RV14.
	if file != root && !strings.HasPrefix(file, root+string(filepath.Separator)) {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	server.ServeSourceFile(writer, request, file)
}

func (gallery *Gallery) routes() http.Handler {
	apiServerURL, apiServerTimeout := gallery.config.apiServer()
	protected := http.NewServeMux()
	protected.Handle("POST /text-embed", server.TextEmbedHandler(
		apiServerURL, apiServerTimeout, gallery.logf,
	))
	protected.HandleFunc("/api/database.json", gallery.handleDatabase)
	protected.HandleFunc("GET /api/events.json", gallery.handleEvents)
	protected.HandleFunc("POST /api/events", gallery.handlePushEvent)
	protected.HandleFunc("GET /api/events/stream", gallery.handleEventStream)
	protected.HandleFunc("/files/", gallery.handleFiles)
	protected.HandleFunc("/", gallery.handleWebapp)

	outer := http.NewServeMux()
	outer.HandleFunc("/health", gallery.handleHealth)
	outer.HandleFunc("/ready", gallery.handleReady)
	outer.Handle("/", gallery.staticAssets(gallery.auth.Middleware(protected)))
	return server.WithUser(outer)
}

func (gallery *Gallery) staticAssets(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet || request.Method == http.MethodHead {
			if file := gallery.assetFile(request.URL.Path); file != "" {
				http.ServeFile(writer, request, file)
				return
			}
		}
		next.ServeHTTP(writer, request)
	})
}

func (gallery *Gallery) assetFile(requestPath string) string {
	if server.IsIndex(requestPath) {
		return ""
	}
	root, err := filepath.Abs(gallery.WebappDir)
	if err != nil {
		return ""
	}
	file := filepath.Join(root, filepath.FromSlash(requestPath))
	if !strings.HasPrefix(file, root+string(filepath.Separator)) {
		return ""
	}
	info, err := os.Stat(file)
	if err != nil || info.IsDir() {
		return ""
	}
	return file
}

// handleWebapp serves the index page of the browser application with the
// state its first render needs. Any unknown path returns the application,
// because the routes belong to the browser.
func (gallery *Gallery) handleWebapp(writer http.ResponseWriter, request *http.Request) {
	html, err := os.ReadFile(filepath.Join(gallery.WebappDir, "index.html"))
	if err != nil {
		writeError(writer, http.StatusNotFound,
			"Failed to read index.html. Please see server logs for details")
		return
	}

	username, _ := server.RequestUser(request.Context())
	loaded := gallery.loadedEntries()
	share, err := gallery.sharePage(request, loaded)
	if err != nil {
		gallery.logf("Failed to query the shared entry: %s", server.ErrorChain(err))
		writeError(writer, http.StatusInternalServerError,
			"Failed to query the shared entry. Please see server logs for details")
		return
	}
	entries := share.entries
	if !share.shared {
		entries = gallery.firstEntries(request, loaded)
	}
	state := server.RequestWebappState(gallery.webapp, username, entries)
	if share.disableFeatures {
		state = server.ShareWebappState(state)
	}
	serialized, err := json.Marshal(state)
	if err != nil {
		writeError(writer, http.StatusInternalServerError,
			"Could not render the page state. Please see server logs for details")
		return
	}

	basePath := gallery.basePath
	if basePath == "/" {
		basePath = server.RelativeBase(request.URL.Path)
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
	_, _ = writer.Write([]byte(page))
}

func (gallery *Gallery) logf(format string, args ...any) {
	gallery.logger.Printf(format, args...)
}

// queryParam reads a query parameter as the gallery sees it: the string it
// arrived as, or nothing at all when it was not sent.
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

// environment reads the process environment as the configuration reader wants
// it.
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
