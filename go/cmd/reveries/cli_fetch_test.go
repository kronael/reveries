package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func TestCLIFetchUsesConfiguredEventsWithExplicitDatabaseAndStorage(t *testing.T) {
	remoteEvent := events.Event{
		Type: "userAction", ID: "remote-tag", TargetIDs: []string{"remote"},
		Actions: []events.Action{{Action: "addTag", Value: "tagged"}},
	}
	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			switch request.URL.Path {
			case "/api/database.json":
				writeJSONResponse(t, writer, map[string]any{
					"type": "home-gallery/database@1.3.0",
					"data": []any{map[string]any{
						"id": "remote", "date": "2026-10-12",
						"tags": []string{"remote"}, "files": []any{},
						"previews": []string{"preview.jpg"},
					}},
				})
			case "/api/events.json":
				writeJSONResponse(t, writer, map[string]any{
					"type": events.HeaderType, "data": []events.Event{remoteEvent},
				})
			case "/files/preview.jpg":
				_, _ = writer.Write([]byte("preview"))
			default:
				http.NotFound(writer, request)
			}
		},
	))
	defer server.Close()

	runtime := testCLIRuntime(t)
	configuredDatabase := filepath.Join(runtime.workingDir, "configured.db")
	configuredEvents := filepath.Join(runtime.workingDir, "events.db")
	configuredStorage := filepath.Join(runtime.workingDir, "configured-storage")
	configFile := filepath.Join(runtime.workingDir, "reveries.config.yml")
	config := fmt.Sprintf(
		"database: {file: %q}\nevents: {file: %q}\nstorage: {dir: %q}\n",
		configuredDatabase, configuredEvents, configuredStorage,
	)
	if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	explicitDatabase := filepath.Join(runtime.workingDir, "explicit.db")
	explicitStorage := filepath.Join(runtime.workingDir, "explicit-storage")
	if err := runCLI(t.Context(), []string{
		"fetch", "--config", configFile, "--server-url", server.URL,
		"--database", explicitDatabase, "--storage", explicitStorage,
	}, runtime); err != nil {
		t.Fatal(err)
	}

	storedEvents, err := events.Read(configuredEvents)
	if err != nil || len(storedEvents.Data) != 1 ||
		storedEvents.Data[0].ID != remoteEvent.ID {
		t.Fatalf("events=%+v err=%v", storedEvents.Data, err)
	}
	_, entries, err := readDatabase(explicitDatabase)
	if err != nil || len(entries) != 1 ||
		!reflect.DeepEqual(entries[0].Fields["tags"], []any{"remote"}) {
		t.Fatalf("entries=%+v err=%v", entries, err)
	}
	preview, err := os.ReadFile(filepath.Join(explicitStorage, "preview.jpg"))
	if err != nil || string(preview) != "preview" {
		t.Fatalf("preview=%q err=%v", preview, err)
	}
	for _, path := range []string{configuredDatabase, configuredStorage} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("configured override path %s exists: %v", path, err)
		}
	}
}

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
