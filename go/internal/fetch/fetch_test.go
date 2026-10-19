package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func TestEmptyEventsFileFollowsTheUmask(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	filename := filepath.Join(t.TempDir(), "events.db")
	if err := mergeEventsAtomic(filename, nil); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("events.db mode = %v, want 0644 under umask 022", info.Mode().Perm())
	}
}

func TestOnceMergesTwoGalleriesThroughPrefix(t *testing.T) {
	preview := "aa/bb/remote-preview-800.jpg"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/gallery/api/database.json":
			if request.URL.Query().Get("q") != "tag:remote" {
				t.Errorf("query=%q", request.URL.RawQuery)
			}
			writeFetchJSON(t, writer, map[string]any{"type": "home-gallery/database@1.3.0", "created": "now", "data": []any{
				map[string]any{"id": "remote", "date": "2026-02-01", "files": []any{map[string]any{"index": "remote", "filename": "remote.jpg"}}, "previews": []string{preview}},
			}})
		case "/gallery/api/events.json":
			writeFetchJSON(t, writer, map[string]any{"type": "home-gallery/events@1.0", "created": "2026-01-01T00:00:00.000Z", "data": []any{}})
		case "/gallery/files/" + preview:
			_, _ = writer.Write([]byte("jpeg")) // fixture response
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	local := `{"type":"home-gallery/database@1.3.0","created":"old","data":[{"id":"local","date":"2026-01-01","files":[{"index":"local","filename":"local.jpg"}],"previews":[]}]}`
	if err := writeGzipAtomic(databaseFile, []byte(local)); err != nil {
		t.Fatal(err)
	}
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL + "/gallery", Query: "tag:remote", DatabaseFile: databaseFile,
		EventsFile: filepath.Join(root, "events.db"), StorageDir: filepath.Join(root, "storage"),
	})
	if err != nil || result.RemoteEntries != 1 || result.Entries != 2 || result.Downloaded != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := readGzip(databaseFile)
	if err != nil {
		t.Fatal(err)
	}
	var document document
	if err := json.Unmarshal(data, &document); err != nil || len(document.Data) != 2 {
		t.Fatalf("database=%s err=%v", data, err)
	}
	previewData, err := os.ReadFile(filepath.Join(root, "storage", filepath.FromSlash(preview)))
	if err != nil || string(previewData) != "jpeg" {
		t.Fatalf("preview=%q err=%v", previewData, err)
	}
}

func TestFailedPreviewDoesNotReplaceDatabase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/database.json" {
			writeFetchJSON(t, writer, map[string]any{"type": "home-gallery/database@1.3.0", "data": []any{map[string]any{"id": "remote", "date": "now", "files": []any{}, "previews": []string{"missing.jpg"}}}})
			return
		}
		http.Error(writer, "missing", http.StatusBadGateway)
	}))
	defer server.Close()
	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	original := `{"type":"home-gallery/database@1.3.0","created":"old","data":[]}`
	if err := writeGzipAtomic(databaseFile, []byte(original)); err != nil {
		t.Fatal(err)
	}
	if _, err := Once(context.Background(), Options{ServerURL: server.URL, DatabaseFile: databaseFile, StorageDir: filepath.Join(root, "storage")}); err == nil {
		t.Fatal("failed fetch succeeded")
	}
	after, err := readGzip(databaseFile)
	if err != nil || string(after) != original {
		t.Fatalf("database=%s err=%v", after, err)
	}
}

func TestOnceAuthenticatesReusesFilesAndDownloadsAllRemoteIndexPreviews(t *testing.T) {
	var mu sync.Mutex
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, password, ok := request.BasicAuth()
		if !ok || username != "owner" || password != "secret" {
			writer.Header().Set("WWW-Authenticate", `Basic realm="gallery"`)
			http.Error(writer, "authentication required", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		requests = append(requests, request.URL.Path)
		mu.Unlock()
		switch request.URL.Path {
		case "/gallery/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "created": "now",
				"data": []any{map[string]any{
					"id": "remote-new", "date": "2026-02-01",
					"files":    []any{map[string]any{"index": "remote", "filename": "new.jpg"}},
					"previews": []string{"new-preview.jpg"},
				}},
			})
		case "/gallery/api/events.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/events@1.0", "created": "now", "data": []any{},
			})
		case "/gallery/files/old-preview.jpg":
			_, _ = writer.Write([]byte("old-preview")) // fixture response
		case "/gallery/files/new-preview.jpg":
			t.Error("existing new preview was downloaded again")
			http.Error(writer, "unexpected", http.StatusConflict)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	local := `{"type":"home-gallery/database@1.3.0","created":"old","data":[{"id":"remote-old","date":"2026-01-01","files":[{"index":"remote","filename":"old.jpg"}],"previews":["old-preview.jpg"]},{"id":"local","date":"2025-01-01","files":[{"index":"local","filename":"local.jpg"}],"previews":[]}]}`
	if err := writeGzipAtomic(databaseFile, []byte(local)); err != nil {
		t.Fatal(err)
	}
	storageDir := filepath.Join(root, "storage")
	newPreview := filepath.Join(storageDir, "new-preview.jpg")
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPreview, []byte("reuse"), 0o644); err != nil {
		t.Fatal(err)
	}
	authenticatedURL := strings.Replace(server.URL, "://", "://owner:secret@", 1)
	result, err := Once(context.Background(), Options{
		ServerURL: authenticatedURL + "/gallery", DatabaseFile: databaseFile,
		EventsFile: filepath.Join(root, "events.db"), StorageDir: storageDir,
		DownloadAll: true,
	})
	if err != nil || result.Entries != 3 || result.Downloaded != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	data, err := os.ReadFile(filepath.Join(storageDir, "old-preview.jpg"))
	if err != nil || string(data) != "old-preview" {
		t.Fatalf("old preview=%q err=%v", data, err)
	}
	data, err = os.ReadFile(newPreview)
	if err != nil || string(data) != "reuse" {
		t.Fatalf("new preview=%q err=%v", data, err)
	}
	mu.Lock()
	requestLog := strings.Join(requests, "\n")
	mu.Unlock()
	if strings.Contains(requestLog, "/files/new-preview.jpg") ||
		!strings.Contains(requestLog, "/files/old-preview.jpg") {
		t.Fatalf("requests=%s", requestLog)
	}
}

func TestOnceSkipsRemoteEventsHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": []any{},
			})
		case "/api/events.json":
			http.Error(writer, "events failed", http.StatusServiceUnavailable)
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	original := `{"type":"home-gallery/database@1.3.0","created":"old","data":[{"id":"local"}]}`
	if err := writeGzipAtomic(databaseFile, []byte(original)); err != nil {
		t.Fatal(err)
	}
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL, DatabaseFile: databaseFile,
		EventsFile: filepath.Join(root, "events.db"), StorageDir: filepath.Join(root, "storage"),
	})
	if err != nil || result.RemoteEntries != 0 || result.Entries != 1 {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	after, readErr := readGzip(databaseFile)
	if readErr != nil || string(after) == original {
		t.Fatalf("database=%s err=%v", after, readErr)
	}
}

func TestOnceSkipsRemoteEventsNetworkFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0",
				"data": []any{map[string]any{
					"id": "remote", "date": "2026-01-01",
					"files": []any{}, "previews": []any{},
				}},
			})
		case "/api/events.json":
			connection, _, err := writer.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			if err := connection.Close(); err != nil {
				t.Error(err)
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	databaseFile := filepath.Join(root, "database.db")
	result, err := Once(context.Background(), Options{
		ServerURL: server.URL, DatabaseFile: databaseFile,
		EventsFile: filepath.Join(root, "events.db"), StorageDir: filepath.Join(root, "storage"),
	})
	if err != nil || result.RemoteEntries != 1 || result.Entries != 1 {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	entries := readFetchEntries(t, databaseFile)
	if len(entries) != 1 || entries[0].ID != "remote" {
		t.Fatalf("entries=%+v", entries)
	}
}

func TestOnceReturnsLocalEventsWriteFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": []any{},
			})
		case "/api/events.json":
			writeFetchJSON(t, writer, map[string]any{
				"type": events.HeaderType,
				"data": []events.Event{{Type: "tag", ID: "remote"}},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	blocker := filepath.Join(root, "blocker")
	if err := os.WriteFile(blocker, []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	databaseFile := filepath.Join(root, "database.db")
	original := `{"type":"home-gallery/database@1.3.0","created":"old","data":[]}`
	if err := writeGzipAtomic(databaseFile, []byte(original)); err != nil {
		t.Fatal(err)
	}
	_, err := Once(context.Background(), Options{
		ServerURL: server.URL, DatabaseFile: databaseFile,
		EventsFile: filepath.Join(blocker, "events.db"), StorageDir: filepath.Join(root, "storage"),
	})
	if err == nil {
		t.Fatal("local events write failure succeeded")
	}
	after, readErr := readGzip(databaseFile)
	if readErr != nil || string(after) != original {
		t.Fatalf("database=%s err=%v", after, readErr)
	}
}

func TestWatchReturnsRefetchFailure(t *testing.T) {
	databaseCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			databaseCalls++
			if databaseCalls > 1 {
				http.Error(writer, "reload failed", http.StatusBadGateway)
				return
			}
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": []any{},
			})
		case "/api/events/stream":
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = writer.Write([]byte("data: {\"type\":\"server\",\"action\":\"databaseReloaded\"}\n\n")) // fixture response
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	reports := 0
	err := Watch(context.Background(), Options{
		ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
		StorageDir: filepath.Join(root, "storage"),
	}, func(_ Result, _ error) error {
		reports++
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP 502") || reports != 2 {
		t.Fatalf("reports=%d error=%v", reports, err)
	}
}

func TestWatchDoesNotApplySnapshotTimeoutToEventStream(t *testing.T) {
	streamStarted := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/api/database.json":
			writeFetchJSON(t, writer, map[string]any{"type": "home-gallery/database@1.3.0", "data": []any{}})
		case "/api/events/stream":
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			writer.(http.Flusher).Flush()
			close(streamStarted)
			<-request.Context().Done()
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	root := t.TempDir()
	go func() {
		done <- Watch(ctx, Options{
			ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
			StorageDir: filepath.Join(root, "storage"),
			Client:     &http.Client{Timeout: 25 * time.Millisecond},
		}, nil)
	}()
	select {
	case <-streamStarted:
	case <-ctx.Done():
		t.Fatalf("event stream did not start: %v", ctx.Err())
	}
	select {
	case err := <-done:
		t.Fatalf("quiet stream ended at snapshot timeout: %v", err)
	case <-time.After(75 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("watch error=%v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not stop after cancellation")
	}
}

func TestMergeEventsUsesRealJournalLock(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "events.db")
	lock, err := os.OpenFile(filename+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- mergeEventsAtomic(filename, []events.Event{{Type: "tag", ID: "remote", TargetIDs: []string{"one"}}})
	}()
	select {
	case err := <-done:
		t.Fatalf("merge bypassed journal lock: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestWatchBoundsEventStreamHeaderWait(t *testing.T) {
	client := httpClient(Options{})
	transport := client.Transport.(*http.Transport)
	if transport.ResponseHeaderTimeout <= 0 {
		t.Fatal("default event stream has no header deadline")
	}
	transport.ResponseHeaderTimeout = 25 * time.Millisecond
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/api/database.json" {
			writeFetchJSON(t, writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "data": []any{},
			})
			return
		}
		<-request.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	root := t.TempDir()
	err := Watch(ctx, Options{
		ServerURL: server.URL, DatabaseFile: filepath.Join(root, "database.db"),
		StorageDir: filepath.Join(root, "storage"), Client: client,
	}, nil)
	var timeout interface{ Timeout() bool }
	if !errors.As(err, &timeout) || !timeout.Timeout() || ctx.Err() != nil {
		t.Fatalf("header wait did not expire before context: %v", err)
	}
}

func writeFetchJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}
