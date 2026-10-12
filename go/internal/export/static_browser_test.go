package export

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportedProductionBrowserAtRootAndNestedPath(t *testing.T) {
	webapp := os.Getenv("REVERIES_WEBAPP_DIST")
	chrome := os.Getenv("CHROME_BIN")
	if webapp == "" || chrome == "" {
		t.Skip("set REVERIES_WEBAPP_DIST and CHROME_BIN for the production browser gate")
	}
	if _, err := os.Stat(filepath.Join(webapp, "index.html")); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, base, route string
	}{
		{name: "root", base: "/", route: "/view/browser-entry"},
		{name: "nested", base: "/gallery/", route: "/gallery/view/browser-entry"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			storageDir := filepath.Join(root, "storage")
			if err := os.Mkdir(storageDir, 0o755); err != nil {
				t.Fatal(err)
			}
			databaseFile := filepath.Join(root, "database.db")
			writeMetaDatabase(t, databaseFile, `{"type":"home-gallery/database@1.3.0","created":"2026-01-01T00:00:00.000Z","data":[{"id":"browser-entry","hash":"browser-hash","type":"image","date":"2026-01-01T00:00:00.000Z","files":[{"index":"photos","filename":"browser-proof.jpg"}],"previews":[],"plugin":{}}]}`)
			output := filepath.Join(root, "site")
			if _, err := ExportStatic(context.Background(), StaticOptions{
				DatabaseFile: databaseFile, StorageDir: storageDir,
				WebappDir: webapp, OutputDir: output, BasePath: test.base,
			}); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(staticBrowserHandler(output, test.base))
			defer server.Close()
			profile := filepath.Join(root, "chrome")
			command := exec.Command(
				chrome, "--headless=new", "--no-sandbox", "--disable-gpu",
				"--disable-dev-shm-usage", "--virtual-time-budget=5000",
				"--user-data-dir="+profile, "--dump-dom", server.URL+test.route,
			)
			browserOutput, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("browser failed: %v\n%s", err, browserOutput)
			}
			html := string(browserOutput)
			if !strings.Contains(html, "browser-proof.jpg") ||
				strings.Contains(html, "The app could not be loaded") {
				t.Fatalf("browser did not render exported entry:\n%s", html)
			}
		})
	}
}

func staticBrowserHandler(root, base string) http.Handler {
	prefix := strings.TrimRight(base, "/")
	if prefix == "" {
		prefix = "/"
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := filepath.Join(root, filepath.FromSlash(strings.TrimLeft(request.URL.Path, "/")))
		info, err := os.Stat(name)
		if err == nil && !info.IsDir() {
			http.ServeFile(writer, request, name)
			return
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			http.Error(writer, err.Error(), http.StatusInternalServerError)
			return
		}
		index := filepath.Join(root, strings.Trim(prefix, "/"), "index.html")
		http.ServeFile(writer, request, index)
	})
}
