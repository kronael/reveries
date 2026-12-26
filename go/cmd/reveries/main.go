package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/server"
)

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
	issuers  sync.Map
	passkeys *webauthn.WebAuthn
	guesses  *server.Guesses

	importAgain chan struct{}

	faces         faceMemory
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

	passkeys, err := newPasskeys(config)
	if err != nil {
		return nil, fmt.Errorf("passkeys for server.publicUrl: %w", err)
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
		passkeys:            passkeys,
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
