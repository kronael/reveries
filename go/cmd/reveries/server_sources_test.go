package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
)

func TestMissingDatabaseLoadsAsUnavailableGallery(t *testing.T) {
	gallery, _, databaseFile, _ := sourceServerFixture(t)
	if _, err := os.Stat(databaseFile); !os.IsNotExist(err) {
		t.Fatalf("database stat error = %v", err)
	}
	response := call{path: "/ready", peer: loopback}.serve(gallery.routes())
	if response.Code != http.StatusServiceUnavailable ||
		!strings.Contains(response.Body.String(), "reload failed") {
		t.Fatalf("ready response = %d %s", response.Code, response.Body)
	}
}

func TestServePublishesTheLiveReadyURL(t *testing.T) {
	for _, prefix := range []string{"", "/gallery"} {
		t.Run("prefix "+prefix, func(t *testing.T) { checkLiveReadyURL(t, prefix) })
	}
}

func checkLiveReadyURL(t *testing.T, prefix string) {
	file := filepath.Join(t.TempDir(), "ready-url")
	t.Setenv("REVERIES_READY_URL_FILE", file)
	gallery := newGallery(t, "server:\n  prefix: \""+prefix+"\"\n")
	gallery.Address = "127.0.0.1:0"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- serveWithContext(ctx, gallery, sourceLaunch{}) }()

	deadline := time.Now().Add(5 * time.Second)
	var data []byte
	for len(data) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		data, _ = os.ReadFile(file)
	}
	if len(data) == 0 {
		t.Fatal("server did not publish its readiness URL")
	}
	ready := strings.TrimSpace(string(data))
	if !strings.HasSuffix(ready, prefix+"/ready") {
		t.Fatalf("readiness URL %s lacks the prefix %q", ready, prefix)
	}
	waitForHTTPStatus(t, result, ready, http.StatusOK)
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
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

// Without watching a failed import keeps the server, which imports again when
// asked. An end would start the same import over and over.
func TestAFailedImportWithoutWatchingKeepsTheServer(t *testing.T) {
	gallery, launch, databaseFile, sourceDir := sourceServerFixture(t)
	launch.Watch = false
	var logs lockedBuffer
	gallery.errorLogger.SetOutput(&logs)
	// A folder in the place of the database makes the import fail.
	if err := os.Mkdir(databaseFile, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runSourceLifecycle(ctx, gallery, withAgain(gallery, launch)) }()
	defer cancel()
	waitFor := func(what string, met func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !met() {
			select {
			case err := <-done:
				t.Fatalf("the server's source loop ended: %v", err)
			case <-time.After(10 * time.Millisecond):
			}
			if time.Now().After(deadline) {
				t.Fatalf("no %s for %s: %s", what, sourceDir, logs.String())
			}
		}
	}
	waitFor("failed import", func() bool { return strings.Contains(logs.String(), "Failed to import sources") })
	if err := os.Remove(databaseFile); err != nil {
		t.Fatal(err)
	}
	gallery.requestImport()
	waitFor("database", func() bool {
		info, err := os.Stat(databaseFile)
		return err == nil && !info.IsDir()
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func withAgain(gallery *Gallery, launch sourceLaunch) sourceLaunch {
	launch.WatchOptions.Again = gallery.importAgain
	return launch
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

func TestServeKeepsServingWhenAWatchScanFails(t *testing.T) {
	gallery, launch, _, sourceDir := sourceServerFixture(t)
	var logs lockedBuffer
	configureServerLogger(
		gallery, []loggerConfig{{Type: "console", Level: "error"}}, &logs,
	)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, launch)
	}()
	baseURL := "http://" + gallery.Address
	waitForServedEntries(t, result, baseURL+"/api/database.json", 1)
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	if err := os.Chmod(sourceDir, 0o000); err != nil {
		t.Fatal(err)
	}
	// the temporary directory must be removable again
	defer os.Chmod(sourceDir, 0o700) //nolint:errcheck
	deadline := time.Now().Add(8 * time.Second)
	for !strings.Contains(logs.String(), "scan source") {
		if time.Now().After(deadline) {
			t.Fatalf("no scan failure logged: %q", logs.String())
		}
		select {
		case err := <-result:
			t.Fatalf("server stopped on a scan failure: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	waitForHTTPStatus(t, result, baseURL+"/health", http.StatusOK)
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

func TestServeKeepsServingWhenTheStartupImportFails(t *testing.T) {
	gallery, launch, databaseFile, _ := sourceServerFixture(t)
	var logs lockedBuffer
	configureServerLogger(
		gallery, []loggerConfig{{Type: "console", Level: "error"}}, &logs,
	)
	if err := os.Mkdir(databaseFile, 0o755); err != nil {
		t.Fatal(err)
	}
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, launch)
	}()
	baseURL := "http://" + gallery.Address
	deadline := time.Now().Add(8 * time.Second)
	for !strings.Contains(logs.String(), "Failed to import sources") {
		if time.Now().After(deadline) {
			t.Fatalf("no import failure logged: %q", logs.String())
		}
		select {
		case err := <-result:
			t.Fatalf("server stopped on a startup import failure: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	waitForHTTPStatus(t, result, baseURL+"/health", http.StatusOK)
	if err := os.Remove(databaseFile); err != nil {
		t.Fatal(err)
	}
	waitForServedEntries(t, result, baseURL+"/api/database.json", 1)
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (buffer *lockedBuffer) Write(data []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.Write(data)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()
	return buffer.buffer.String()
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
extractor: {geoReverse: {geonames: ''}, apiServer: {url: ''}}
server: {importSources: true, watchSources: true}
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
		t.Context(), gallery.config, gallery.plugins,
	)
	if err != nil {
		t.Fatal(err)
	}
	launch := sourceLaunch{
		Import: true,
		Watch:  true,
		Options: configuredImportOptions(
			gallery.config, configuredPipelineSources(gallery.config),
			extractorOptionsFromConfig(gallery.config), services,
		),
		WatchOptions: gallerypipeline.WatchOptions{
			PollInterval:  10 * time.Millisecond,
			Delay:         10 * time.Millisecond,
			MaxDelay:      20 * time.Millisecond,
			Retry:         10 * time.Millisecond,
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

// The sources route serves any regular file under a downloadable source,
// excluded or never indexed, and sends HTML and SVG as active same-origin
// content.
func TestSourcesServeOnlyInertIndexedFiles(t *testing.T) {
	source := t.TempDir()
	if err := os.MkdirAll(filepath.Join(source, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		".git/config": "token",
		"page.html":   "<script>alert(1)</script>",
	} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	routes := newRoutes(t, "sources: [{dir: "+source+", index: "+filepath.Join(t.TempDir(), "photos.idx")+
		", downloadable: true, excludes: ['.git']}]\n")
	if got := (call{path: "/api/sources/photos/.git/config", peer: loopback}).serve(routes).Code; got != http.StatusNotFound {
		t.Errorf("excluded .git/config: status %d, want 404", got)
	}
	page := call{path: "/api/sources/photos/page.html", peer: loopback}.serve(routes)
	inert := page.Header().Get("X-Content-Type-Options") == "nosniff" ||
		strings.Contains(page.Header().Get("Content-Security-Policy"), "sandbox") ||
		strings.HasPrefix(page.Header().Get("Content-Disposition"), "attachment")
	if page.Code == http.StatusOK && !inert {
		t.Errorf("an HTML original is served as active same-origin content: %q", page.Header().Get("Content-Type"))
	}
}

// docker stop sends SIGKILL ten seconds after SIGTERM, so a download in flight
// must not hold the stop until the kill or turn it into an error exit.
func TestServeStopsWithinTheContainerGraceWhenADownloadIsInFlight(t *testing.T) {
	gallery := stateTestGallery(t, nil)
	gallery.Address = fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	if err := os.WriteFile(filepath.Join(gallery.StorageDir, "big.bin"), make([]byte, 256<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		result <- serveWithContext(ctx, gallery, sourceLaunch{})
	}()
	waitForHTTPStatus(t, result, "http://"+gallery.Address+"/health", http.StatusOK)

	connection, err := net.Dial("tcp", gallery.Address)
	if err != nil {
		t.Fatal(err)
	}
	// The connection is closed by the deferred call; the test ends anyway.
	defer connection.Close() //nolint:errcheck
	// The client never reads, so the response stays in flight like a slow download.
	if _, err := connection.Write([]byte("GET /files/big.bin HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)

	started := time.Now()
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("a requested stop returned %v after %s", err, time.Since(started))
		}
		if elapsed := time.Since(started); elapsed > 8*time.Second {
			t.Fatalf("stop took %s, docker kills at 10s", elapsed)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("stop did not finish")
	}
}

func TestServerTimesOutConnectionsButNotEventStreams(t *testing.T) {
	gallery := stateTestGallery(t, nil)
	server := newHTTPServer(gallery.Address, gallery.routes())
	if server.IdleTimeout <= 0 || server.ReadTimeout <= 0 {
		t.Fatalf("idle timeout %s, read timeout %s", server.IdleTimeout, server.ReadTimeout)
	}

	server.ReadTimeout = 200 * time.Millisecond
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, "http://"+listener.Addr().String()+"/api/events/stream", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	lines := make(chan string, 64)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	for line := range lines {
		if strings.Contains(line, "databaseReloaded") {
			break
		}
	}

	time.Sleep(2 * server.ReadTimeout)
	gallery.streams.publish([]byte(`{"type":"after-read-timeout"}`))
	timeout := time.After(3 * time.Second)
	for {
		select {
		case line, open := <-lines:
			if !open {
				t.Fatal("stream ended at the read timeout")
			}
			if strings.Contains(line, "after-read-timeout") {
				return
			}
		case <-timeout:
			t.Fatal("no message after the read timeout")
		}
	}
}
