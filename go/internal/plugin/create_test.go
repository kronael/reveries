package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateBuildsCompiledRegistrationWithoutRuntimeJavaScript(t *testing.T) {
	base := t.TempDir()
	directory, err := Create(CreateOptions{
		Name: "My Vision", BaseDir: base, SourceType: "vanilla",
		Environments: []string{"server", "browser"},
		Modules:      []string{"extractor", "database", "query"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "register.go", "register_test.go", "README.md", "browser/plugin.ts"} {
		if _, err := os.Stat(filepath.Join(directory, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	source, err := os.ReadFile(filepath.Join(directory, "register.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"func Register(registry *plugins.ExtensionRegistry) error",
		`registry.RegisterExtractor(Definition, extractor{})`,
		`registry.RegisterDatabaseMapper(Definition, databaseMapper{})`,
		`registry.RegisterQueryPlugin(Definition, queryPlugin{})`,
	} {
		if !strings.Contains(string(source), text) {
			t.Errorf("generated compiled package omits %q", text)
		}
	}
	err = filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".js") {
			return fmt.Errorf("runtime JavaScript emitted at %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "test", "-race", "./...")
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("generated compiled registration does not build and register: %v\n%s", err, output)
	}
	if _, err := Create(CreateOptions{Name: "My Vision", BaseDir: base}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("existing directory error=%v", err)
	}
}

func TestCreateBuildsImportableCompiledPackagesForReservedNames(t *testing.T) {
	for _, name := range []string{"main", "type"} {
		t.Run(name, func(t *testing.T) {
			directory, err := Create(CreateOptions{
				Name: name, BaseDir: t.TempDir(), SourceType: "go-compiled",
				Modules: []string{"extractor"},
			})
			if err != nil {
				t.Fatal(err)
			}
			moduleData, err := os.ReadFile(filepath.Join(directory, "go.mod"))
			if err != nil {
				t.Fatal(err)
			}
			moduleLine, _, found := strings.Cut(string(moduleData), "\n")
			modulePath, ok := strings.CutPrefix(moduleLine, "module ")
			if !found || !ok {
				t.Fatalf("go.mod=%q", moduleData)
			}
			consumerDir := filepath.Join(directory, "consumer")
			if err := os.Mkdir(consumerDir, 0o755); err != nil {
				t.Fatal(err)
			}
			consumer := fmt.Sprintf(
				"package consumer\n\nimport plugin %q\n\nvar _ = plugin.Definition\n",
				modulePath,
			)
			if err := os.WriteFile(
				filepath.Join(consumerDir, "consumer.go"), []byte(consumer), 0o644,
			); err != nil {
				t.Fatal(err)
			}
			command := exec.Command("go", "test", "-race", "./...")
			command.Dir = directory
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("generated package %q is not importable: %v\n%s", name, err, output)
			}
		})
	}
}

func TestGeneratedServiceServesDescriptorSchemaHealthAndExtraction(t *testing.T) {
	base := t.TempDir()
	directory, err := Create(CreateOptions{
		Name: "Colour", BaseDir: base, SourceType: "go-service",
		Modules: []string{"extractor", "database"},
	})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(directory, ".service-test")
	command := exec.Command("go", "build", "-o", binary, ".")
	command.Dir = directory
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generated service does not build: %v\n%s", err, output)
	}
	address := availableAddress(t)
	var processOutput bytes.Buffer
	service := exec.Command(binary)
	service.Dir = directory
	service.Env = append(os.Environ(), "PLUGIN_ADDRESS="+address)
	service.Stdout = &processOutput
	service.Stderr = &processOutput
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped && service.Process != nil {
			// Cleanup errors must not hide the protocol assertion that failed.
			_ = service.Process.Kill()
			// Wait releases the process even when Kill reports it already exited.
			_ = service.Wait()
		}
	})
	baseURL := "http://" + address
	waitForService(t, baseURL+"/health", &processOutput)

	response, err := http.Get(baseURL + "/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var descriptor struct {
		Name         string `json:"name"`
		Capabilities []struct {
			Name   string                      `json:"name"`
			Hooks  []string                    `json:"hooks"`
			Fields []struct{ From, To string } `json:"fields"`
		} `json:"capabilities"`
	}
	decodeErr := json.NewDecoder(response.Body).Decode(&descriptor)
	if err := errors.Join(decodeErr, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || descriptor.Name != "Colour" ||
		len(descriptor.Capabilities) != 1 ||
		descriptor.Capabilities[0].Name != "Colour.metadata" ||
		strings.Join(descriptor.Capabilities[0].Hooks, ",") != "extractor,database" ||
		len(descriptor.Capabilities[0].Fields) != 1 ||
		descriptor.Capabilities[0].Fields[0].To != "plugin.colour" {
		t.Fatalf("descriptor=%+v status=%d", descriptor, response.StatusCode)
	}
	for _, route := range []string{"/extract.schema.json", "/ready"} {
		response, err := http.Get(baseURL + route)
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(response.Body)
		if err := errors.Join(readErr, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK || !json.Valid(data) {
			t.Fatalf("route=%s status=%d body=%s", route, response.StatusCode, data)
		}
	}
	response, err = http.Post(baseURL+"/extract?capability=Colour.metadata", "image/jpeg", strings.NewReader("jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(response.Body)
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || strings.TrimSpace(string(data)) != `{"data":[]}` {
		t.Fatalf("extract status=%d body=%s", response.StatusCode, data)
	}
	if err := service.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := service.Wait(); err == nil {
		t.Fatal("killed service exited successfully")
	}
	stopped = true
}

func TestCreateRejectsUnsupportedChoicesBeforeWriting(t *testing.T) {
	base := t.TempDir()
	tests := []struct {
		name    string
		options CreateOptions
		want    string
	}{
		{name: "module", options: CreateOptions{Name: "bad-module", BaseDir: base, Modules: []string{"backend-js"}}, want: "unsupported plugin module"},
		{name: "service query", options: CreateOptions{Name: "bad-service", BaseDir: base, SourceType: "go-service", Modules: []string{"query"}}, want: "cannot bind query"},
		{name: "single JS", options: CreateOptions{Name: "bad-single", BaseDir: base, SourceType: "single"}, want: "legacy single-file backend JavaScript"},
		{name: "environment", options: CreateOptions{Name: "bad-env", BaseDir: base, Environments: []string{"desktop"}}, want: "unsupported plugin environment"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Create(test.options)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error=%v", err)
			}
			if _, statErr := os.Stat(filepath.Join(base, test.options.Name)); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("failed scaffold left directory: %v", statErr)
			}
		})
	}
}

func availableAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func waitForService(t *testing.T, target string, output *bytes.Buffer) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		response, err := http.Get(target)
		if err == nil {
			// Readiness depends only on the status; the body is tested separately.
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("service did not start: %v\n%s", err, output.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCreateRejectsNormalizedCapabilityCollision(t *testing.T) {
	options := CreateOptions{Name: "photo-tags", BaseDir: t.TempDir(), SourceType: "service"}
	if _, err := Create(options); err != nil {
		t.Fatal(err)
	}
	options.Name = "photo_tags"
	options.Force = true
	if _, err := Create(options); err == nil || !strings.Contains(err.Error(), "plugin.phototags") {
		t.Fatalf("expected capability collision, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(options.BaseDir, options.Name)); !os.IsNotExist(err) {
		t.Fatalf("second scaffold exists or stat failed: %v", err)
	}
}
