package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func TestRealGalleryFetchesAuthenticatedGoGallery(t *testing.T) {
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
	binary := filepath.Join(distDir, ".gallery-fetch-test-"+strconv.Itoa(os.Getpid()))
	t.Cleanup(func() {
		// A test failure must not leave its private executable behind.
		_ = os.Remove(binary)
	})
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = packageDir
	build.Env = withoutEnvironment(os.Environ(), "GOROOT")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build real executable: %v\n%s", err, output)
	}

	port := availablePort(t)
	fixture := filepath.Join(projectRoot, "tests", "fixtures", "gallery")
	serverDir := t.TempDir()
	storageDir := filepath.Join(serverDir, "storage")
	copyTree(t, filepath.Join(fixture, "storage"), storageDir)
	eventsFile := filepath.Join(serverDir, "events.db")
	if err := events.Write(eventsFile, nil); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(serverDir, "reveries.config.yml")
	config := fmt.Sprintf(`storage:
  dir: %q
database:
  file: %q
events:
  file: %q
server:
  host: 127.0.0.1
  port: %d
  auth:
    users:
      - username: owner
        password: "{PLAIN}owner-e2e"
    rules:
      - type: deny
        value: all
`, storageDir, filepath.Join(fixture, "database.db"), eventsFile, port)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var serverOutput bytes.Buffer
	server := exec.Command(
		binary, "server", "--config", configFile,
		"--port", strconv.Itoa(port), "--no-open-browser",
		"--no-import-sources", "--no-watch-sources",
	)
	server.Dir = fixture
	server.Env = append(
		withoutEnvironment(os.Environ(), "GOROOT"),
		"REVERIES_WEBAPP_DIR="+filepath.Join(projectRoot, "packages", "webapp"),
	)
	server.Stdout = &serverOutput
	server.Stderr = &serverOutput
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped && server.Process != nil {
			// The test failure remains the actionable error.
			_ = server.Process.Signal(os.Interrupt)
			// The test failure remains the actionable error.
			_ = server.Wait()
		}
	})
	waitForGallery(t, fmt.Sprintf("http://127.0.0.1:%d/health", port), &serverOutput)

	local := t.TempDir()
	remoteURL := fmt.Sprintf("http://owner:owner-e2e@127.0.0.1:%d", port)
	output := runGalleryProcess(
		t, binary, local, nil, "fetch", "--server-url", remoteURL,
		"--database", filepath.Join(local, "database.db"),
		"--events", filepath.Join(local, "events.db"),
		"--storage", filepath.Join(local, "storage"), "--download-all",
	)
	if !strings.Contains(output, "fetched 16 remote entries, merged 16") {
		t.Fatalf("fetch output=%q", output)
	}
	file, err := os.Open(filepath.Join(local, "database.db"))
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(reader)
	if err := errors.Join(readErr, reader.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	var document struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &document); err != nil || len(document.Data) != 16 {
		t.Fatalf("database entries=%d err=%v", len(document.Data), err)
	}
	localEvents, err := events.Read(filepath.Join(local, "events.db"))
	if err != nil || len(localEvents.Data) != 0 {
		t.Fatalf("events entries=%d err=%v", len(localEvents.Data), err)
	}

	badURL := fmt.Sprintf("http://owner:wrong-secret@127.0.0.1:%d", port)
	bad := exec.Command(
		binary, "fetch", "--server-url", badURL,
		"--database", filepath.Join(local, "bad.db"),
		"--events", filepath.Join(local, "bad-events.db"),
		"--storage", filepath.Join(local, "bad-storage"),
	)
	bad.Dir = local
	bad.Env = withoutEnvironment(os.Environ(), "GOROOT")
	badOutput, err := bad.CombinedOutput()
	if err == nil || !strings.Contains(string(badOutput), "HTTP 401") ||
		strings.Contains(string(badOutput), "wrong-secret") {
		t.Fatalf("unauthorized error=%v output=%q", err, badOutput)
	}
	if err := server.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := server.Wait(); err != nil {
		t.Fatalf("server shutdown: %v\n%s", err, serverOutput.String())
	}
	stopped = true
}

func copyTree(t *testing.T, source, target string) {
	t.Helper()
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func waitForGallery(t *testing.T, url string, output *bytes.Buffer) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		response, err := http.Get(url)
		if err == nil {
			// The status code is sufficient for the readiness probe.
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start: %v\n%s", err, output.String())
		}
		time.Sleep(25 * time.Millisecond)
	}
}
