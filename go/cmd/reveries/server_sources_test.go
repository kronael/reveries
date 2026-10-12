package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
	gallerypipeline "github.com/reveries-gallery/reveries/go/internal/pipeline"
)

func TestMissingDatabaseLoadsAsUnavailableGallery(t *testing.T) {
	gallery, _, databaseFile, _ := sourceServerFixture(t)
	if _, err := os.Stat(databaseFile); !os.IsNotExist(err) {
		t.Fatalf("database stat error = %v", err)
	}
	response := call{path: "/ready", peer: loopback}.serve(gallery.routes())
	if response.Code != http.StatusServiceUnavailable ||
		!strings.Contains(response.Body.String(), "database is not loaded") {
		t.Fatalf("ready response = %d %s", response.Code, response.Body)
	}
}

func TestServeImportsConfiguredSourcesOnStart(t *testing.T) {
	gallery, launch, _, _ := sourceServerFixture(t)
	launch.Watch = false
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, launch)
	}()
	baseURL := "http://" + gallery.Address
	waitForHTTPStatus(t, result, baseURL+"/health", http.StatusOK)
	waitForServedEntries(t, result, baseURL+"/api/database.json", 1)
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

func TestServeWatchesConfiguredSourcesContinuously(t *testing.T) {
	gallery, launch, _, sourceDir := sourceServerFixture(t)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, launch)
	}()
	baseURL := "http://" + gallery.Address
	waitForHTTPStatus(t, result, baseURL+"/health", http.StatusOK)
	waitForServedEntries(t, result, baseURL+"/api/database.json", 1)

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "native-photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "two.jpg"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	waitForServedEntries(t, result, baseURL+"/api/database.json", 2)
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

func TestServeReturnsContinuousWatchErrorsToTheCaller(t *testing.T) {
	gallery, launch, _, sourceDir := sourceServerFixture(t)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, launch)
	}()
	baseURL := "http://" + gallery.Address
	waitForServedEntries(t, result, baseURL+"/api/database.json", 1)
	if err := os.Rename(sourceDir, sourceDir+"-unavailable"); err != nil {
		t.Fatal(err)
	}
	err := waitForServeResult(t, result)
	if err == nil || !strings.Contains(err.Error(), "watch sources") ||
		!strings.Contains(err.Error(), "scan source") {
		t.Fatalf("serve error = %v", err)
	}
}

func TestSourceImportStopsCleanlyWithTheCLIContext(t *testing.T) {
	gallery, launch, _, _ := sourceServerFixture(t)
	launch.Watch = false
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runSourceLifecycle(ctx, gallery, launch); err != nil {
		t.Fatal(err)
	}
}

func sourceServerFixture(
	t *testing.T,
) (*Gallery, sourceLaunch, string, string) {
	t.Helper()
	directory := t.TempDir()
	sourceDir := filepath.Join(directory, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNativeImage(t, filepath.Join(sourceDir, "one.jpg"))
	databaseFile := filepath.Join(directory, "database.db")
	configFile := filepath.Join(directory, "reveries.config.yml")
	config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {apiServer: {url: ''}}
server: {importSources: true, watchSources: true, openBrowser: false}
`, sourceDir, filepath.Join(directory, "photos.idx"),
		filepath.Join(directory, "storage"), databaseFile,
		filepath.Join(directory, "events.db"))
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	gallery, err := loadGallery(configFile)
	if err != nil {
		t.Fatal(err)
	}
	services, err := loadConfiguredPluginServices(
		t.Context(), gallery.config, gallery.plugins, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := gallerycli.ReadConfig(configFile, environment())
	if err != nil {
		t.Fatal(err)
	}
	extractorOptions, err := extractorOptionsFromConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	launch := sourceLaunch{
		Import: true,
		Watch:  true,
		Options: configuredImportOptions(
			gallery.config, configuredPipelineSources(gallery.config, false),
			extractorOptions, services,
		),
		WatchOptions: gallerypipeline.WatchOptions{
			PollInterval:  10 * time.Millisecond,
			Delay:         10 * time.Millisecond,
			MaxDelay:      20 * time.Millisecond,
			ImportOnStart: true,
		},
	}
	return gallery, launch, databaseFile, sourceDir
}

func waitForHTTPStatus(
	t *testing.T,
	result <-chan error,
	url string,
	want int,
) {
	t.Helper()
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-result:
			t.Fatalf("server stopped before %s returned %d: %v", url, want, err)
		case <-deadline.C:
			t.Fatalf("%s did not return %d", url, want)
		case <-ticker.C:
			response, err := client.Get(url)
			if err != nil {
				continue
			}
			status := response.StatusCode
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if status == want {
				return
			}
		}
	}
}

func waitForServedEntries(
	t *testing.T,
	result <-chan error,
	url string,
	want int,
) {
	t.Helper()
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-result:
			t.Fatalf("server stopped before serving %d entries: %v", want, err)
		case <-deadline.C:
			t.Fatalf("server did not serve %d entries", want)
		case <-ticker.C:
			response, err := client.Get(url)
			if err != nil {
				continue
			}
			var body struct {
				Data []json.RawMessage `json:"data"`
			}
			decodeErr := json.NewDecoder(response.Body).Decode(&body)
			closeErr := response.Body.Close()
			if decodeErr == nil && closeErr == nil &&
				response.StatusCode == http.StatusOK && len(body.Data) == want {
				return
			}
		}
	}
}

func waitForServeResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(8 * time.Second):
		t.Fatal("server did not stop")
		return nil
	}
}
