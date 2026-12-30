package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/presence"
	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

// idleAfter is how long a request of a person keeps regular work running.
var idleAfter = 10 * time.Minute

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
	assets       map[string]asset
	Address      string

	config      *galleryConfig
	logger      *log.Logger
	errorLogger *log.Logger

	trusted []server.WhitelistRule

	sources []server.DownloadableSource

	plugins *plugins.ExtensionRegistry

	webapp   *common.JSObject
	basePath string

	streams  *eventStreams
	sessions *sessionStore
	issuers  sync.Map
	passkeys *webauthn.WebAuthn
	guesses  *server.Guesses

	importAgain chan struct{}
	published   chan struct{}
	imported    chan bool
	presence    *presence.Presence

	faces         faceMemory
	storedEntries map[entrySum]*query.Entry // of the last database read
	refreshMutex  sync.Mutex
	sourceMutex   sync.Mutex
	sidecars      chan struct{} // closed when the last write asked for has ended
	usersMutex    sync.Mutex
	stateMutex    sync.RWMutex
	accessState   *access
	generation    *galleryGeneration
	databaseError error
	eventsError   error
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
	assets, err := loadAssets(webappDir)
	if err != nil {
		return nil, err
	}

	logger := log.New(os.Stdout, "[reveries] ", 0)
	trusted := server.CompileTrusted(config.trustedProxies())
	snapshot, err := loadUsers(config)
	if err != nil {
		return nil, err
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
		assets:       assets,
		Address: net.JoinHostPort(
			config.Server.Host, strconv.Itoa(int(*config.Server.Port)),
		),
		config:      config,
		logger:      logger,
		errorLogger: log.New(logger.Writer(), logger.Prefix(), logger.Flags()),
		trusted:     trusted,
		sources:     downloadableSources,
		plugins:     registry,
		webapp: server.StaticWebappState(
			config.Webapp.object(), downloadableSources,
		),
		basePath:    server.BrowserBasePath(config.Server.Prefix),
		streams:     newEventStreams(),
		sessions:    newSessionStore(),
		passkeys:    passkeys,
		guesses:     server.NewGuesses(),
		importAgain: make(chan struct{}, 1),
		published:   make(chan struct{}, 1),
		imported:    make(chan bool, 1),
		presence:    presence.New(idleAfter),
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
