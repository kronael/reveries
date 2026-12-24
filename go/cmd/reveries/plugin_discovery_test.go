package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/plugins"
)

// A service that is down does not hold the photos back: they import without it,
// and get its fields once it answers.
func TestServerImportsBeforeALateServiceAnswers(t *testing.T) {
	previous := pluginRetryInterval
	pluginRetryInterval = 20 * time.Millisecond
	t.Cleanup(func() { pluginRetryInterval = previous })
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))

	directory := t.TempDir()
	sourceDir := filepath.Join(directory, "photos")
	if err := os.Mkdir(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeNativeImage(t, filepath.Join(sourceDir, "one.jpg"))
	pluginAddress := fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	serverPort := availablePort(t)
	configFile := filepath.Join(directory, "reveries.config.yml")
	writeConfig := func(pluginURL string) {
		config := fmt.Sprintf(`sources:
  - dir: %q
    index: %q
storage: {dir: %q}
database: {file: %q}
events: {file: %q}
extractor: {geoReverse: {geonames: ''}, image: {previewSizes: [16]}, apiServer: {url: %q}}
server: {port: %d, importSources: true, watchSources: false, openBrowser: false}
`, sourceDir, filepath.Join(directory, "photos.idx"),
			filepath.Join(directory, "storage"),
			filepath.Join(directory, "database.db"),
			filepath.Join(directory, "events.db"), pluginURL, serverPort)
		if err := os.WriteFile(configFile, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeConfig("http://" + pluginAddress)
	runtime := testCLIRuntime(t)
	runtime.serve = serveGallery
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- runCLI(ctx, []string{"server", "--config", configFile}, runtime)
	}()

	databaseURL := fmt.Sprintf("http://127.0.0.1:%d/api/database.json", serverPort)
	waitForServedEntries(t, result, databaseURL, 1)
	if len(runtime.plugins.PendingServices()) != 1 {
		t.Fatalf("pending = %v", runtime.plugins.PendingServices())
	}

	var probes atomic.Int32
	listener, err := net.Listen("tcp", pluginAddress)
	if err != nil {
		t.Fatal(err)
	}
	plugin := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			_, _ = writer.Write([]byte(`{"name":"vision","version":"1.0.0","apiVersion":"1.0","capabilities":[{"name":"objects","hooks":["extractor","database"],"entrySuffix":"objects.json","mediaTypes":["image"],"fields":[{"from":"score","to":"plugin.score"}]}]}`))
		case "/extract.schema.json":
			_, _ = writer.Write([]byte(`{"type":"object"}`))
		case "/extract":
			_, _ = writer.Write([]byte(`{"score":0.5}`))
		case "/ready":
			// The service names itself while its models still load.
			if probes.Add(1) < 2 {
				http.Error(writer, "loading", http.StatusServiceUnavailable)
				return
			}
			_, _ = writer.Write([]byte(`{"ready":true}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	plugin.Listener = listener
	plugin.Start()
	defer plugin.Close()

	deadline := time.Now().Add(20 * time.Second)
	for body := ""; !strings.Contains(body, `"score":0.5`); {
		if time.Now().After(deadline) {
			t.Fatalf("the photo has no score: %s", body)
		}
		time.Sleep(50 * time.Millisecond)
		response, err := http.Get(databaseURL)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(response.Body)
		if err := errors.Join(err, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		body = string(data)
	}
	cancel()
	if err := waitForServeResult(t, result); err != nil {
		t.Fatal(err)
	}
}

// A late service whose dependency is missing ends discovery with the error
// that a start with the service up returns.
func TestPluginDiscoveryFailsOnALateServiceWithAMissingDependency(t *testing.T) {
	previous := pluginRetryInterval
	pluginRetryInterval = 20 * time.Millisecond
	t.Cleanup(func() { pluginRetryInterval = previous })
	address := fmt.Sprintf("127.0.0.1:%d", availablePort(t))
	services, err := plugins.LoadServicesInto(t.Context(), plugins.NewExtensionRegistry(),
		[]string{"http://" + address}, plugins.ServiceOptions{})
	if err != nil || len(services.Pending()) != 1 {
		t.Fatalf("services = %v, err = %v", services.Pending(), err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	plugin := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			_, _ = writer.Write([]byte(`{"name":"vision","version":"1.0.0","apiVersion":"1.0","requires":["missing"],"capabilities":[{"name":"objects","hooks":["extractor","database"],"entrySuffix":"objects.json","mediaTypes":["image"],"fields":[{"from":"score","to":"plugin.score"}]}]}`))
		case "/extract.schema.json":
			_, _ = writer.Write([]byte(`{"type":"object"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	plugin.Listener = listener
	plugin.Start()
	defer plugin.Close()
	err = discoverPlugins(t.Context(), &Gallery{}, services)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("discovery error = %v, want the missing dependency", err)
	}
}
