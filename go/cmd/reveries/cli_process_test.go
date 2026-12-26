package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	galleryindex "github.com/kronael/reveries/go/internal/index"
)

func TestRealGalleryExecutableContracts(t *testing.T) {
	packageDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	goRoot := filepath.Clean(filepath.Join(packageDir, "..", ".."))
	projectRoot := filepath.Dir(goRoot)
	distDir := filepath.Join(goRoot, "dist")
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(distDir, ".gallery-process-test-"+strconv.Itoa(os.Getpid()))
	t.Cleanup(func() { _ = os.Remove(binary) })
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = packageDir
	build.Env = withoutEnvironment(os.Environ(), "GOROOT")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build real executable: %v\n%s", err, output)
	}

	processDir := t.TempDir()
	if output := runGalleryProcess(t, binary, processDir, nil, "--version"); output != "1.20.0\n" {
		t.Fatalf("version = %q", output)
	}
	full := runGalleryProcess(t, binary, processDir, nil, "--full-version")
	for _, part := range []string{"Build version: 1.20.0", "commit ", "created by go1.27.5", " at "} {
		if !strings.Contains(full, part) {
			t.Fatalf("full version %q omits %q", full, part)
		}
	}

	configFile := filepath.Join(t.TempDir(), "initialized.yml")
	runGalleryProcess(t, binary, processDir, nil,
		"run", "init", "--config", configFile, "--source", "/photos")
	if data := mustReadFile(t, configFile); !bytes.Contains(data, []byte("dir: '/photos'")) {
		t.Fatalf("initialized config = %s", data)
	}

	media, err := os.ReadFile(filepath.Join(projectRoot, "tests", "fixtures", "native-photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), media, 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(t.TempDir(), "source.idx")
	created := runGalleryProcess(t, binary, processDir, nil,
		"index", "create", "--directory", source, "--index", indexFile)
	if !strings.Contains(created, "with 1 entries") {
		t.Fatalf("index create = %q", created)
	}
	indexed, _, err := galleryindex.Read(indexFile)
	if err != nil || len(indexed.Data) != 1 || indexed.Data[0].FileType != "f" {
		t.Fatalf("read index: err=%v entries=%+v", err, indexed.Data)
	}
	expectGalleryExit(t, binary, processDir, 1,
		"server", "--port", "not-a-number")
	expectGalleryExit(t, binary, processDir, 2,
		"index", "create", "--directory", filepath.Join(processDir, "missing"),
		"--index", filepath.Join(t.TempDir(), "missing.idx"))
	expectGalleryExit(t, binary, processDir, 1,
		"index", "create", "--directory", source,
		"--index", filepath.Join(t.TempDir(), "limited.idx"),
		"--add-limits", "1,1,1,1")
	t.Run("index is unlimited without add-limits", func(t *testing.T) {
		testRealIndexUnlimitedByDefault(t, binary)
	})
	t.Run("unreadable subtree preserves published index", func(t *testing.T) {
		testRealIndexPermissionBoundary(t, binary)
	})

	testRealServerPortAndLogging(t, binary, projectRoot)
	t.Run("run server imports and watches with server defaults", func(t *testing.T) {
		testRealRunServerLifecycle(t, binary, projectRoot)
	})
	t.Run("server resolves configured and API service dependencies", func(t *testing.T) {
		testRealServerServiceDependencies(t, binary, projectRoot)
	})
	t.Run("server stops during service discovery", func(t *testing.T) {
		testRealServerDiscoveryCancellation(t, binary, projectRoot)
	})
}

type realGalleryProcess struct {
	command *exec.Cmd
	output  bytes.Buffer
	done    chan struct{}
	err     error
}

func startRealGallery(
	t *testing.T,
	binary string,
	projectRoot string,
	directory string,
	args ...string,
) *realGalleryProcess {
	t.Helper()
	process := &realGalleryProcess{done: make(chan struct{})}
	process.command = exec.Command(binary, args...)
	process.command.Dir = directory
	process.command.Env = append(
		withoutEnvironment(os.Environ(), "GOROOT"),
		"REVERIES_WEBAPP_DIR="+filepath.Join(projectRoot, "packages", "webapp"),
	)
	process.command.Stdout = &process.output
	process.command.Stderr = &process.output
	if err := process.command.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		process.err = process.command.Wait()
		close(process.done)
	}()
	t.Cleanup(func() {
		select {
		case <-process.done:
			return
		default:
		}
		_ = process.command.Process.Signal(os.Interrupt)
		select {
		case <-process.done:
		case <-time.After(8 * time.Second):
			_ = process.command.Process.Kill()
			<-process.done
		}
	})
	return process
}

func stopRealGallery(t *testing.T, process *realGalleryProcess) {
	t.Helper()
	select {
	case <-process.done:
	default:
		if err := process.command.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-process.done:
	case <-time.After(8 * time.Second):
		t.Fatal("gallery process did not stop")
	}
	if process.err != nil {
		t.Fatalf("gallery process: %v\n%s", process.err, process.output.String())
	}
}

func waitForRealEntries(
	t *testing.T,
	process *realGalleryProcess,
	url string,
	want int,
	timeout time.Duration,
) {
	t.Helper()
	client := &http.Client{Timeout: 250 * time.Millisecond}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-process.done:
			t.Fatalf(
				"gallery stopped before serving %d entries: %v\n%s",
				want, process.err, process.output.String(),
			)
		case <-deadline.C:
			stopRealGallery(t, process)
			t.Fatalf(
				"gallery did not serve %d entries: %v\n%s",
				want, process.err, process.output.String(),
			)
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

func testRealRunServerLifecycle(t *testing.T, binary, projectRoot string) {
	directory := t.TempDir()
	sourceDir := filepath.Join(directory, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(projectRoot, "tests", "fixtures", "native-photo.jpg")
	data := mustReadFile(t, fixture)
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	port := availablePort(t)
	configFile := filepath.Join(directory, "reveries.config.yml")
	config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {geoReverse: {geonames: ''}, apiServer: {url: ''}}
server: {host: 127.0.0.1, port: %d}
`, sourceDir, filepath.Join(directory, "photos.idx"),
		filepath.Join(directory, "storage"), filepath.Join(directory, "database.db"),
		filepath.Join(directory, "events.db"), port)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	process := startRealGallery(
		t, binary, projectRoot, directory, "run", "server", "--config", configFile,
	)
	databaseURL := fmt.Sprintf("http://127.0.0.1:%d/api/database.json", port)
	waitForRealEntries(t, process, databaseURL, 1, 8*time.Second)
	fullVersion := runGalleryProcess(t, binary, directory, nil, "--full-version")
	_, created, _ := strings.Cut(strings.TrimSpace(fullVersion), " at ")
	if _, err := time.Parse(time.RFC3339, created); err != nil {
		t.Fatalf("executable build date = %q: %v", created, err)
	}
	aboutURL := fmt.Sprintf("http://127.0.0.1:%d/about", port)
	status, _, about := httpCall(t, &http.Client{Timeout: time.Second}, http.MethodGet, aboutURL, "", nil)
	if status != http.StatusOK || !strings.Contains(string(about), "<dt>Build date</dt><dd>"+created+"</dd>") {
		t.Fatalf("About page = %d %s", status, about)
	}

	writeNativeImage(t, filepath.Join(sourceDir, "two.jpg"))
	waitForRealEntries(t, process, databaseURL, 2, 16*time.Second)
	stopRealGallery(t, process)
}

func testRealServerServiceDependencies(t *testing.T, binary, projectRoot string) {
	core, _ := realPluginService(t, "core", nil, false)
	defer core.Close()
	dependent, _ := realPluginService(t, "dependent", []string{"core"}, false)
	defer dependent.Close()
	directory := t.TempDir()
	sourceDir := filepath.Join(directory, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := mustReadFile(
		t, filepath.Join(projectRoot, "tests", "fixtures", "native-photo.jpg"),
	)
	if err := os.WriteFile(filepath.Join(sourceDir, "one.jpg"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	port := availablePort(t)
	configFile := filepath.Join(directory, "reveries.config.yml")
	config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {geoReverse: {geonames: ''}, apiServer: {url: %q}}
pluginManager: {plugins: [{url: %q}]}
server: {host: 127.0.0.1, port: %d}
`, sourceDir, filepath.Join(directory, "photos.idx"),
		filepath.Join(directory, "storage"), filepath.Join(directory, "database.db"),
		filepath.Join(directory, "events.db"), core.URL, dependent.URL, port)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	process := startRealGallery(
		t, binary, projectRoot, directory, "server", "--config", configFile,
	)
	waitForRealEntries(
		t, process, fmt.Sprintf("http://127.0.0.1:%d/api/database.json", port),
		1, 8*time.Second,
	)
	stopRealGallery(t, process)
}

func testRealServerDiscoveryCancellation(t *testing.T, binary, projectRoot string) {
	service, started := realPluginService(t, "blocked", nil, true)
	defer service.Close()
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(directory, "reveries.config.yml")
	config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {geoReverse: {geonames: ''}, apiServer: {url: %q}}
server: {host: 127.0.0.1, port: %d}
`, filepath.Join(directory, "photos"), filepath.Join(directory, "photos.idx"),
		filepath.Join(directory, "storage"), filepath.Join(directory, "database.db"),
		filepath.Join(directory, "events.db"), service.URL, availablePort(t))
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	process := startRealGallery(
		t, binary, projectRoot, directory, "server", "--config", configFile,
	)
	select {
	case <-started:
	case <-process.done:
		t.Fatalf("gallery stopped before discovery: %v\n%s", process.err, process.output.String())
	case <-time.After(8 * time.Second):
		t.Fatal("gallery did not start service discovery")
	}
	stopRealGallery(t, process)
	if strings.Contains(process.output.String(), "Failed:") {
		t.Fatalf("canceled discovery output = %q", process.output.String())
	}
}

func realPluginService(
	t *testing.T,
	name string,
	requires []string,
	block bool,
) (*httptest.Server, <-chan struct{}) {
	t.Helper()
	started := make(chan struct{})
	var start sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			start.Do(func() { close(started) })
			if block {
				<-request.Context().Done()
				return
			}
			writeRealPluginJSON(t, writer, map[string]any{
				"name": name, "version": "1.0.0", "apiVersion": "1.0",
				"requires": requires,
				"capabilities": []map[string]any{{
					"name": name, "hooks": []string{"database"},
					"entrySuffix": name + ".json", "mediaTypes": []string{"image"},
					"fields": []any{},
				}},
			})
		case "/ready":
			writeRealPluginJSON(t, writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	return server, started
}

func writeRealPluginJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}

func expectGalleryExit(
	t *testing.T,
	binary string,
	directory string,
	want int,
	args ...string,
) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = directory
	command.Env = withoutEnvironment(os.Environ(), "GOROOT")
	output, err := command.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != want {
		t.Fatalf("gallery %v exit = %v, want %d\n%s", args, err, want, output)
	}
}

func testRealIndexUnlimitedByDefault(t *testing.T, binary string) {
	source := t.TempDir()
	for index := range 201 {
		filename := filepath.Join(source, fmt.Sprintf("photo-%03d.jpg", index))
		if err := os.WriteFile(filename, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	indexFile := filepath.Join(t.TempDir(), "unlimited.idx")
	created := runGalleryProcess(t, binary, t.TempDir(), nil,
		"index", "create", "--directory", source, "--index", indexFile)
	if !strings.Contains(created, "with 201 entries") {
		t.Fatalf("unlimited index create = %q", created)
	}
	indexed, _, err := galleryindex.Read(indexFile)
	if err != nil || len(indexed.Data) != 201 {
		t.Fatalf("read unlimited index: err=%v len=%d", err, len(indexed.Data))
	}
}

func testRealIndexPermissionBoundary(t *testing.T, binary string) {
	root := t.TempDir()
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	blocked := filepath.Join(source, "blocked")
	outputDir := filepath.Join(root, "output")
	for _, directory := range []string{source, blocked, outputDir} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(blocked, "hidden.jpg"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(outputDir, 0o777); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(outputDir, "permission.idx")
	runGalleryProcess(t, binary, root, nil,
		"index", "create", "--directory", source, "--index", indexFile)
	before := mustReadFile(t, indexFile)
	if err := os.Chmod(indexFile, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0o755) })
	command := exec.Command(
		binary, "index", "update", "--directory", source,
		"--index", indexFile,
	)
	command.Dir = root
	command.Env = withoutEnvironment(os.Environ(), "GOROOT")
	if os.Geteuid() == 0 {
		command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{
			Uid: 65534, Gid: 65534,
		}}
	}
	output, err := command.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
		t.Fatalf("permission-bounded index exit = %v, want 2\n%s", err, output)
	}
	if !strings.Contains(strings.ToLower(string(output)), "permission denied") {
		t.Fatalf("permission-bounded index output = %q", output)
	}
	after := mustReadFile(t, indexFile)
	if !bytes.Equal(after, before) {
		t.Fatal("failed permission-bounded update changed the published index")
	}
}

func testRealServerPortAndLogging(t *testing.T, binary, projectRoot string) {
	port := availablePort(t)
	configuredPort := availablePort(t)
	for configuredPort == port {
		configuredPort = availablePort(t)
	}
	configFile := filepath.Join(t.TempDir(), "reveries.config.yml")
	config := fmt.Sprintf(`database:
  file: %q
events:
  file: %q
storage:
  dir: %q
server:
  host: 127.0.0.1
  port: %d
  importSources: false
  watchSources: false
logger:
  - type: console
    level: info
`, filepath.Join(projectRoot, "tests", "fixtures", "gallery", "database.db"),
		filepath.Join(t.TempDir(), "events.db"), t.TempDir(), configuredPort)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	command := exec.Command(
		binary, "--log-json-format", "server", "--config", configFile,
		"--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"--prefix", "/gallery", "--no-import-sources",
		"--no-watch-sources",
	)
	command.Dir = t.TempDir()
	command.Env = append(
		withoutEnvironment(os.Environ(), "GOROOT"),
		"REVERIES_WEBAPP_DIR="+filepath.Join(projectRoot, "packages", "webapp"),
	)
	command.Stdout = &output
	command.Stderr = &output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped && command.Process != nil {
			_ = command.Process.Signal(os.Interrupt)
			_ = command.Wait()
		}
	})

	url := fmt.Sprintf("http://127.0.0.1:%d/gallery/health", port)
	deadline := time.Now().Add(8 * time.Second)
	for {
		response, err := http.Get(url)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("health status = %s", response.Status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not use --port %d: %v\n%s", port, err, output.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := command.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("server shutdown: %v\n%s", err, output.String())
	}
	stopped = true
	if !strings.Contains(output.String(), `"level":"info"`) ||
		!strings.Contains(output.String(), fmt.Sprintf("127.0.0.1:%d", port)) {
		t.Fatalf("json startup log = %q", output.String())
	}
}

func runGalleryProcess(
	t *testing.T,
	binary string,
	directory string,
	environment []string,
	args ...string,
) string {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = directory
	command.Env = append(withoutEnvironment(os.Environ(), "GOROOT"), environment...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("gallery %v: %v\n%s", args, err, output)
	}
	return string(output)
}

func availablePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func withoutEnvironment(environment []string, name string) []string {
	prefix := name + "="
	result := make([]string, 0, len(environment))
	for _, value := range environment {
		if !strings.HasPrefix(value, prefix) {
			result = append(result, value)
		}
	}
	return result
}

func writeContractFile(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeContractGzip(t *testing.T, path, value string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(file)
	_, writeErr := writer.Write([]byte(value))
	if err := errors.Join(writeErr, writer.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
}
