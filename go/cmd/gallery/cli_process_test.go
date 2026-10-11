package main

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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
	for _, part := range []string{"Build version: 1.20.0", "commit ", "created by go1.27.2", " at "} {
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

	media, err := os.ReadFile(filepath.Join(goRoot, "parity", "fixtures", "photo.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "photo.jpg"), media, 0o644); err != nil {
		t.Fatal(err)
	}
	indexFile := filepath.Join(t.TempDir(), "source.idx")
	runGalleryProcess(t, binary, processDir, nil,
		"index", "create", "--directory", source, "--index", indexFile)
	stats := runGalleryProcess(t, binary, processDir, nil,
		"index", "stats", "--index", indexFile)
	if !strings.Contains(stats, "files: 1") {
		t.Fatalf("index stats = %q", stats)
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
	runGalleryProcess(t, binary, t.TempDir(), nil,
		"index", "create", "--directory", source, "--index", indexFile)
	stats := runGalleryProcess(t, binary, t.TempDir(), nil,
		"index", "stats", "--index", indexFile)
	if !strings.Contains(stats, "files: 201") {
		t.Fatalf("unlimited index stats = %q", stats)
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
	configFile := filepath.Join(t.TempDir(), "gallery.config.yml")
	config := fmt.Sprintf(`database:
  file: %q
events:
  file: %q
storage:
  dir: %q
server:
  host: 127.0.0.1
  port: %d
  openBrowser: false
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
		"--prefix", "/gallery",
	)
	command.Dir = t.TempDir()
	command.Env = append(
		withoutEnvironment(os.Environ(), "GOROOT"),
		"GALLERY_WEBAPP_DIR="+filepath.Join(projectRoot, "packages", "webapp"),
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
