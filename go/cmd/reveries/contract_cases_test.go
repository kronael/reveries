package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

type preparedCommandContract struct {
	directory   string
	environment []string
	values      map[string]string
	verify      func(*testing.T)
}

func prepareCommandContract(
	t *testing.T,
	_ string,
	repoRoot string,
	fixturesRoot string,
	contract commandContract,
) preparedCommandContract {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "source")
	storageDir := filepath.Join(root, "storage")
	emptyWebapp := filepath.Join(root, "empty-webapp")
	for _, directory := range []string{source, storageDir, emptyWebapp} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := os.ReadFile(filepath.Join(repoRoot, "reveries.config.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, "reveries.config.schema.json"), schema, 0o644,
	); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"{{BLOCKED_PORT}}": "",
		"{{CAST_ADDRESS}}": "",
		"{{CONFIG}}":       filepath.Join(root, "reveries.config.yml"),
		"{{DATABASE}}":     filepath.Join(root, "database.db"),
		"{{EMPTY_WEBAPP}}": emptyWebapp,
		"{{EVENTS}}":       filepath.Join(root, "events.db"),
		"{{EXPORT_DIR}}":   filepath.Join(root, "export"),
		"{{FIXTURES}}":     fixturesRoot,
		"{{INDEX}}":        filepath.Join(root, "photos.idx"),
		"{{JOURNAL}}":      filepath.Join(root, "photos.idx.contract.journal"),
		"{{LOG_FILE}}":     filepath.Join(root, "gallery.log"),
		"{{ORPHAN}}":       "",
		"{{PEER_URL}}":     "",
		"{{PLUGIN_DIR}}":   filepath.Join(root, "plugins"),
		"{{ROOT}}":         root,
		"{{SOURCE}}":       source,
		"{{STORAGE}}":      storageDir,
		"{{WEBAPP}}":       filepath.Join(root, "webapp"),
	}
	prepared := preparedCommandContract{
		directory:   root,
		environment: []string{"HOME=" + filepath.Join(root, "home")},
		values:      values,
	}
	writeContractFile(
		t, filepath.Join(values["{{WEBAPP}}"], "index.html"),
		`<base href="/"><script>window.__homeGallery={}</script>`,
	)

	switch contract.ID {
	case "global-config-env", "global-config-discovery", "serve",
		"server-alias", "run-server":
		writeContractServerConfig(t, values, 0)
	case "global-logging":
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		values["{{BLOCKED_PORT}}"] = strconv.Itoa(
			listener.Addr().(*net.TCPAddr).Port,
		)
		writeContractServerConfig(t, values, 0)
	case "run-init":
		writeContractFile(
			t,
			filepath.Join(root, "reveries.config-example.yml"),
			"sources:\n  - dir: old\nstorage:\n  dir: cache\n",
		)
	case "index-default", "index-create":
		writeContractFile(t, filepath.Join(source, "photo.jpg"), "photo")
	case "index-update":
		writeContractIndex(t, source, values["{{INDEX}}"], "")
		writeContractFile(t, filepath.Join(source, "photo.jpg"), "photo")
	case "index-stats":
		writeContractFile(t, filepath.Join(source, "photo.jpg"), "photo")
		writeContractIndex(t, source, values["{{INDEX}}"], "")
	case "index-journal-apply", "index-journal-remove":
		writeContractIndex(t, source, values["{{INDEX}}"], "")
		writeContractFile(t, filepath.Join(source, "photo.jpg"), "photo")
		writeContractIndex(t, source, values["{{INDEX}}"], "contract")
	case "extract", "database-default", "database-create":
		writeContractIndex(t, source, values["{{INDEX}}"], "")
	case "database-remove":
		writeContractGzip(
			t,
			values["{{DATABASE}}"],
			`{"type":"home-gallery/database@1.3.0","created":"old",`+
				`"data":[{"id":"image","type":"image"},`+
				`{"id":"video","type":"video"}]}`,
		)
	case "storage-purge":
		writeContractGzip(t, values["{{DATABASE}}"], `{"type":"home-gallery/database@1.3.0","created":"old","data":[]}`)
		orphanID := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
		orphan := storage.EntryFilename(storageDir, orphanID, "preview.jpg")
		writeContractFile(t, orphan, "orphan")
		values["{{ORPHAN}}"] = orphan
	case "run-import":
		writeContractPipelineConfig(t, values)
	case "export-meta":
		prepareContractMetaExport(t, values)
	case "export-default", "export-static":
		prepared.environment = append(
			prepared.environment,
			"REVERIES_WEBAPP_DIR="+values["{{WEBAPP}}"],
		)
	case "fetch":
		prepared.verify = prepareContractFetchPeer(t, values)
	case "cast":
		prepared.verify = prepareContractCastPeers(t, &prepared, values)
	case "plugin-default", "plugin-list", "plugin-ls", "plugin-plugins",
		"plugin-list-plugins", "plugin-ls-plugins":
		prepared.verify = prepareContractPluginPeer(t, values)
	case "plugin-create":
		prepared.directory = repoRoot
	}
	return prepared
}

func contractCommand(
	ctx context.Context,
	binary string,
	args []string,
	terminal bool,
) *exec.Cmd {
	if !terminal {
		return exec.CommandContext(ctx, binary, args...)
	}
	parts := append([]string{binary}, args...)
	quoted := make([]string, len(parts))
	for index, part := range parts {
		quoted[index] = shellQuoteContractArgument(part)
	}
	return exec.CommandContext(
		ctx, "/usr/bin/script", "-qefc", strings.Join(quoted, " "), os.DevNull,
	)
}

func shellQuoteContractArgument(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func contractEnvironment(extra []string) []string {
	environment := make([]string, 0, len(os.Environ())+len(extra))
	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		if name == "GOROOT" || name == "HOME" ||
			strings.HasPrefix(name, "REVERIES_") {
			continue
		}
		environment = append(environment, value)
	}
	return append(environment, extra...)
}

func normalizeContractOutput(value string, terminal bool) string {
	if terminal {
		return strings.ReplaceAll(value, "\r\n", "\n")
	}
	return value
}

func assertCommandSideEffects(
	t *testing.T,
	effects []commandSideEffect,
	values map[string]string,
) {
	t.Helper()
	for _, effect := range effects {
		path := expandContractValue(effect.Path, values)
		info, err := os.Stat(path)
		switch effect.State {
		case "absent":
			if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("side effect %s exists: %v", path, err)
			}
			continue
		case "directory":
			if err != nil || !info.IsDir() {
				t.Errorf("side effect %s is not a directory: %v", path, err)
			}
			continue
		case "file":
			if err != nil || !info.Mode().IsRegular() {
				t.Errorf("side effect %s is not a file: %v", path, err)
				continue
			}
		}
		if info.Size() < effect.MinBytes {
			t.Errorf(
				"side effect %s is %d bytes, want at least %d",
				path, info.Size(), effect.MinBytes,
			)
		}
		if effect.Contains == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read side effect %s: %v", path, err)
			continue
		}
		want := expandContractValue(effect.Contains, values)
		if !strings.Contains(string(data), want) {
			t.Errorf("side effect %s omits %q", path, want)
		}
	}
}

func writeContractServerConfig(
	t *testing.T,
	values map[string]string,
	port int,
) {
	t.Helper()
	config := fmt.Sprintf(`storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {apiServer: {url: ''}}
server:
  host: 127.0.0.1
  port: %d
  openBrowser: false
  importSources: false
  watchSources: false
`, filepath.Join(values["{{FIXTURES}}"], "gallery", "storage"),
		filepath.Join(values["{{FIXTURES}}"], "gallery", "database.db"),
		values["{{EVENTS}}"], port)
	writeContractFile(t, values["{{CONFIG}}"], config)
}

func writeContractPipelineConfig(t *testing.T, values map[string]string) {
	t.Helper()
	config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
extractor: {apiServer: {url: ''}}
`, values["{{SOURCE}}"], values["{{INDEX}}"], values["{{STORAGE}}"],
		values["{{DATABASE}}"])
	writeContractFile(t, values["{{CONFIG}}"], config)
}

func writeContractIndex(t *testing.T, source, indexFile, journal string) {
	t.Helper()
	_, err := galleryindex.Update(
		context.Background(), source, indexFile,
		galleryindex.Options{Checksum: true, Journal: journal},
	)
	if err != nil {
		t.Fatal(err)
	}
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

func prepareContractMetaExport(t *testing.T, values map[string]string) {
	t.Helper()
	image := filepath.Join(values["{{SOURCE}}"], "one.jpg")
	writeContractFile(t, image, "image")
	writeContractIndex(t, values["{{SOURCE}}"], values["{{INDEX}}"], "")
	writeContractGzip(
		t,
		values["{{DATABASE}}"],
		`{"type":"home-gallery/database@1.3.0",`+
			`"created":"2026-01-01T00:00:00.000Z",`+
			`"data":[{"id":"one","type":"image","tags":[],`+
			`"files":[{"index":"photos","filename":"one.jpg"}]}]}`,
	)
	date := "2026-10-11T00:00:00.000Z"
	err := events.Write(values["{{EVENTS}}"], []events.Event{{
		Type: "userAction", ID: "contract-event", Date: &date,
		TargetIDs: []string{"one"},
		Actions:   []events.Action{{Action: "addTag", Value: "contract-tag"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func prepareContractPluginPeer(
	t *testing.T,
	values map[string]string,
) func(*testing.T) {
	t.Helper()
	var descriptors atomic.Int32
	var ready atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(
		writer http.ResponseWriter,
		request *http.Request,
	) {
		switch request.URL.Path {
		case "/plugin.json":
			descriptors.Add(1)
			writeContractJSON(writer, map[string]any{
				"name": "fixture", "version": "1.0.0", "apiVersion": "1.0",
				"capabilities": []any{map[string]any{
					"name": "objects", "hooks": []string{"extractor", "database"},
					"entrySuffix": "objects.json", "mediaTypes": []string{"image"},
					"fields": []any{map[string]any{"from": "data", "to": "plugin.objects"}},
				}},
			})
		case "/extract.schema.json":
			writeContractJSON(writer, map[string]any{"type": "object"})
		case "/ready":
			ready.Add(1)
			writeContractJSON(writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	values["{{PEER_URL}}"] = server.URL
	config := fmt.Sprintf(`storage: {dir: %q}
extractor: {apiServer: {url: ''}}
pluginManager:
  plugins:
    - url: %q
`, values["{{STORAGE}}"], server.URL)
	writeContractFile(t, values["{{CONFIG}}"], config)
	return func(t *testing.T) {
		t.Helper()
		if descriptors.Load() != 1 || ready.Load() != 1 {
			t.Errorf(
				"plugin peer requests = descriptor %d, ready %d",
				descriptors.Load(), ready.Load(),
			)
		}
	}
}

func prepareContractFetchPeer(
	t *testing.T,
	values map[string]string,
) func(*testing.T) {
	t.Helper()
	var databaseRequests atomic.Int32
	var eventRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(
		writer http.ResponseWriter,
		request *http.Request,
	) {
		switch request.URL.Path {
		case "/api/database.json":
			databaseRequests.Add(1)
			writeContractJSON(writer, map[string]any{
				"type": "home-gallery/database@1.3.0", "created": "now",
				"data": []any{map[string]any{
					"id": "remote", "date": "2026-10-11",
					"files": []any{map[string]any{
						"index": "remote", "filename": "one.jpg",
					}},
					"previews": []any{},
				}},
			})
		case "/api/events.json":
			eventRequests.Add(1)
			writeContractJSON(writer, map[string]any{
				"type": "home-gallery/events@1.0", "created": "now",
				"data": []any{},
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	values["{{PEER_URL}}"] = server.URL
	return func(t *testing.T) {
		t.Helper()
		if databaseRequests.Load() != 1 || eventRequests.Load() != 1 {
			t.Errorf(
				"fetch peer requests = database %d, events %d",
				databaseRequests.Load(), eventRequests.Load(),
			)
		}
	}
}

func prepareContractCastPeers(
	t *testing.T,
	prepared *preparedCommandContract,
	values map[string]string,
) func(*testing.T) {
	t.Helper()
	var databaseRequests atomic.Int32
	gallery := httptest.NewServer(http.HandlerFunc(func(
		writer http.ResponseWriter,
		request *http.Request,
	) {
		if request.URL.Path != "/api/database.json" {
			http.NotFound(writer, request)
			return
		}
		databaseRequests.Add(1)
		writeContractJSON(writer, map[string]any{
			"type": "home-gallery/database@1.3.0",
			"data": []any{map[string]any{
				"id": "cast-entry", "type": "image", "date": "2026-10-11",
				"files":    []any{map[string]any{"filename": "one.jpg"}},
				"previews": []string{"one-image-preview-800.jpg"},
			}},
		})
	}))
	t.Cleanup(gallery.Close)
	values["{{PEER_URL}}"] = gallery.URL
	address, loads, done := startContractCastPeer(t, gallery.URL)
	values["{{CAST_ADDRESS}}"] = address
	prepared.environment = append(
		prepared.environment, "REVERIES_CAST_ADDRESS="+address,
	)
	return func(t *testing.T) {
		t.Helper()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("Cast peer did not finish")
		}
		if databaseRequests.Load() != 1 || loads.Load() != 1 {
			t.Errorf(
				"Cast boundaries = database %d, loads %d",
				databaseRequests.Load(), loads.Load(),
			)
		}
	}
}

func startContractCastPeer(
	t *testing.T,
	galleryURL string,
) (string, *atomic.Int32, <-chan error) {
	t.Helper()
	tlsSource := httptest.NewTLSServer(http.NotFoundHandler())
	certificate := tlsSource.TLS.Certificates[0]
	tlsSource.Close()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	loads := &atomic.Int32{}
	done := make(chan error, 1)
	go func() {
		done <- runContractCastPeer(listener, galleryURL, loads)
	}()
	return listener.Addr().String(), loads, done
}

func runContractCastPeer(
	listener net.Listener,
	galleryURL string,
	loads *atomic.Int32,
) error {
	connection, err := listener.Accept()
	if err != nil {
		return err
	}
	defer connection.Close()
	reader := bufio.NewReader(connection)
	for range 2 {
		if _, err := readContractCastJSON(reader); err != nil {
			return err
		}
	}
	if err := writeContractCastJSON(connection, "urn:x-cast:com.google.cast.receiver", map[string]any{
		"type": "RECEIVER_STATUS",
		"status": map[string]any{"applications": []any{map[string]any{
			"appId":       "CC1AD845",
			"transportId": "contract-transport",
			"sessionId":   "contract-session",
		}}},
	}); err != nil {
		return err
	}
	if _, err := readContractCastJSON(reader); err != nil {
		return err
	}
	message, err := readContractCastJSON(reader)
	if err != nil {
		return err
	}
	if message["type"] != "LOAD" {
		return fmt.Errorf("Cast peer received %v", message["type"])
	}
	media, _ := message["media"].(map[string]any)
	wantContent := galleryURL + "/files/one-image-preview-800.jpg"
	if media["contentId"] != wantContent {
		return fmt.Errorf("Cast content = %v", media["contentId"])
	}
	loads.Add(1)
	return writeContractCastJSON(
		connection,
		"urn:x-cast:com.google.cast.media",
		map[string]any{"type": "INVALID_REQUEST"},
	)
}

func readContractCastJSON(reader io.Reader) (map[string]any, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header)
	if length > 1<<20 {
		return nil, fmt.Errorf("Cast frame is %d bytes", length)
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(reader, data); err != nil {
		return nil, err
	}
	payload := ""
	for len(data) != 0 {
		key, count := binary.Uvarint(data)
		if count <= 0 {
			return nil, errors.New("invalid Cast key")
		}
		data = data[count:]
		wire := key & 7
		if wire == 0 {
			_, count = binary.Uvarint(data)
			if count <= 0 {
				return nil, errors.New("invalid Cast value")
			}
			data = data[count:]
			continue
		}
		if wire != 2 {
			return nil, fmt.Errorf("unsupported Cast wire type %d", wire)
		}
		size, sizeCount := binary.Uvarint(data)
		if sizeCount <= 0 || size > uint64(len(data[sizeCount:])) {
			return nil, errors.New("invalid Cast field")
		}
		field := data[sizeCount : sizeCount+int(size)]
		if key>>3 == 6 {
			payload = string(field)
		}
		data = data[sizeCount+int(size):]
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(payload), &value); err != nil {
		return nil, err
	}
	return value, nil
}

func writeContractCastJSON(
	writer io.Writer,
	namespace string,
	value map[string]any,
) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	message := []byte{}
	message = appendContractCastVarint(message, 1, 0)
	message = appendContractCastString(message, 2, "receiver-0")
	message = appendContractCastString(message, 3, "sender-0")
	message = appendContractCastString(message, 4, namespace)
	message = appendContractCastVarint(message, 5, 0)
	message = appendContractCastString(message, 6, string(payload))
	frame := make([]byte, 4+len(message))
	binary.BigEndian.PutUint32(frame, uint32(len(message)))
	copy(frame[4:], message)
	_, err = writer.Write(frame)
	return err
}

func appendContractCastVarint(data []byte, field, value uint64) []byte {
	data = binary.AppendUvarint(data, field<<3)
	return binary.AppendUvarint(data, value)
}

func appendContractCastString(data []byte, field uint64, value string) []byte {
	data = binary.AppendUvarint(data, field<<3|2)
	data = binary.AppendUvarint(data, uint64(len(value)))
	return append(data, value...)
}

func writeContractJSON(writer http.ResponseWriter, value any) {
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	}
}
