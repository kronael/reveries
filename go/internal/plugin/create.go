// Package plugin creates supported compiled Go and HTTP service scaffolds.
package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const galleryModule = "github.com/kronael/reveries/go"

var unsafeName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// CreateOptions selects the generated plugin scaffold.
type CreateOptions struct {
	Name, BaseDir, SourceType string
	Environments, Modules     []string
	Force                     bool
}

// ScaffoldKind maps source choices onto a supported native scaffold.
func ScaffoldKind(sourceType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "", "go", "compiled", "go-compiled", "vanilla", "javascript", "typescript":
		return "compiled", nil
	case "service", "go-service":
		return "service", nil
	case "single":
		return "", errors.New("legacy single-file backend JavaScript plugins are unsupported; use --sourceType go-compiled or go-service")
	default:
		return "", fmt.Errorf("unsupported plugin source type %q; use go-compiled or go-service", sourceType)
	}
}

// Create writes a compiled registration package or runnable HTTP service.
func Create(options CreateOptions) (string, error) {
	name := strings.Trim(unsafeName.ReplaceAllString(options.Name, "-"), "-")
	if name == "" {
		return "", errors.New("plugin create requires --name")
	}
	kind, err := ScaffoldKind(options.SourceType)
	if err != nil {
		return "", err
	}
	modules := append([]string(nil), options.Modules...)
	if len(modules) == 0 {
		modules = []string{"extractor", "database"}
	}
	if err := validateSelections(kind, modules, options.Environments); err != nil {
		return "", err
	}
	if options.BaseDir == "" {
		options.BaseDir = "plugins"
	}
	directory := filepath.Join(options.BaseDir, strings.ToLower(name))
	info, statErr := os.Lstat(directory)
	if statErr == nil {
		if !options.Force {
			return "", fmt.Errorf("plugin directory already exists: %s. Use --force to overwrite it", directory)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("plugin path is not a regular directory: %s", directory)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}

	siblings, err := os.ReadDir(options.BaseDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	identifier := goIdentifier(name)
	for _, sibling := range siblings {
		if sibling.IsDir() && sibling.Name() != filepath.Base(directory) && goIdentifier(sibling.Name()) == identifier {
			return "", fmt.Errorf("plugin names %q and %q both normalize to capability plugin.%s", name, sibling.Name(), identifier)
		}
	}

	files := map[string]string{}
	if kind == "compiled" {
		moduleRoot, err := findGalleryModule(options.BaseDir)
		if err != nil {
			return "", err
		}
		replacement, err := filepath.Rel(directory, moduleRoot)
		if err != nil {
			return "", err
		}
		packageName := goIdentifier(name)
		files["go.mod"] = compiledModuleSource(packageName, replacement)
		files["register.go"] = compiledSource(packageName, name, modules)
		files["register_test.go"] = compiledTestSource(packageName, modules)
		files["README.md"] = compiledReadme(name, options.SourceType)
	} else {
		files["go.mod"] = "module example.com/gallery-plugin/" + strings.ToLower(name) + "\n\ngo 1.27.5\n"
		files["main.go"] = serviceSource(name, modules)
		files["README.md"] = serviceReadme(name)
	}
	if contains(options.Environments, "browser") {
		files[filepath.Join("browser", "plugin.ts")] = "export const plugin = { name: " + quote(name) + ", version: \"1.0.0\" } as const\n"
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", err
	}
	filenames := make([]string, 0, len(files))
	for filename := range files {
		filenames = append(filenames, filename)
	}
	sort.Strings(filenames)
	for _, filename := range filenames {
		target := filepath.Join(directory, filename)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, []byte(files[filename]), 0o644); err != nil {
			return "", err
		}
	}
	return directory, nil
}

func validateSelections(kind string, modules, environments []string) error {
	seen := map[string]bool{}
	for _, module := range modules {
		if module != "extractor" && module != "database" && module != "query" {
			return fmt.Errorf("unsupported plugin module %q", module)
		}
		if seen[module] {
			return fmt.Errorf("duplicate plugin module %q", module)
		}
		seen[module] = true
		if kind == "service" && module == "query" {
			return errors.New("HTTP plugin services cannot bind query; use --sourceType go-compiled")
		}
	}
	for _, environment := range environments {
		if environment != "server" && environment != "browser" {
			return fmt.Errorf("unsupported plugin environment %q", environment)
		}
	}
	return nil
}

func findGalleryModule(baseDir string) (string, error) {
	candidates := []string{baseDir}
	workingDirectory, err := os.Getwd()
	if err == nil {
		candidates = append(candidates, workingDirectory)
	}
	for _, candidate := range candidates {
		absolute, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		for directory := absolute; ; directory = filepath.Dir(directory) {
			for _, moduleRoot := range []string{directory, filepath.Join(directory, "go")} {
				data, readErr := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
				if readErr == nil && strings.HasPrefix(string(data), "module "+galleryModule+"\n") {
					return moduleRoot, nil
				}
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	return "", errors.New("compiled plugin scaffold requires a Reveries checkout; use --sourceType go-service outside the source tree")
}

func compiledModuleSource(packageName, replacement string) string {
	return "module " + galleryModule + "/plugins/" + packageName + "\n\n" +
		"go 1.27.5\n\nrequire " + galleryModule + " v0.0.0\n\n" +
		"replace " + galleryModule + " => " + filepath.ToSlash(replacement) + "\n"
}

func compiledSource(packageName, name string, modules []string) string {
	var source strings.Builder
	source.WriteString("package ")
	source.WriteString(packageName)
	source.WriteString("\n\nimport (\n")
	if contains(modules, "extractor") || contains(modules, "database") {
		source.WriteString("\t\"context\"\n\n")
	}
	source.WriteString("\t\"")
	source.WriteString(galleryModule)
	source.WriteString("/internal/plugins\"")
	if contains(modules, "query") {
		source.WriteString("\n\t\"")
		source.WriteString(galleryModule)
		source.WriteString("/internal/query\"")
	}
	source.WriteString("\n)\n\nvar Definition = &plugins.Plugin{Name: ")
	source.WriteString(quote(name))
	source.WriteString(", Version: \"1.0.0\", Environments: []string{\"server\"}}\n\n")
	identifier := goIdentifier(name)
	if contains(modules, "extractor") {
		source.WriteString("type extractor struct{}\n\nfunc (extractor) Name() string { return \"")
		source.WriteString(identifier)
		source.WriteString("Extractor\" }\nfunc (extractor) Phase() string { return \"file\" }\nfunc (extractor) Extract(_ context.Context, input plugins.ExtractionInput) ([]plugins.ExtractionArtifact, error) {\n\treturn []plugins.ExtractionArtifact{{EntrySuffix: \"")
		source.WriteString(identifier)
		source.WriteString(".json\", Value: map[string]any{\"filename\": input.Filename}}}, nil\n}\n\n")
	}
	if contains(modules, "database") {
		source.WriteString("type databaseMapper struct{}\n\nfunc (databaseMapper) Name() string { return \"")
		source.WriteString(identifier)
		source.WriteString("Database\" }\nfunc (databaseMapper) Order() float64 { return 1 }\nfunc (databaseMapper) MapEntry(_ context.Context, input plugins.DatabaseInput) (any, error) {\n\treturn map[string]any{\"filename\": input.Filename}, nil\n}\n\n")
	}
	if contains(modules, "query") {
		source.WriteString("type queryPlugin struct{}\n\nfunc (queryPlugin) Name() string { return \"")
		source.WriteString(identifier)
		source.WriteString("Query\" }\nfunc (queryPlugin) Order() float64 { return 1 }\nfunc (queryPlugin) QueryText(*query.Entry) string { return \"")
		source.WriteString(identifier)
		source.WriteString("\" }\n\n")
	}
	source.WriteString("// Register attaches this compiled package to the gallery's deterministic registry.\n")
	source.WriteString("func Register(registry *plugins.ExtensionRegistry) error {\n")
	for _, module := range modules {
		switch module {
		case "extractor":
			source.WriteString("\tif err := registry.RegisterExtractor(Definition, extractor{}); err != nil")
		case "database":
			source.WriteString("\tif err := registry.RegisterDatabaseMapper(Definition, databaseMapper{}); err != nil")
		case "query":
			source.WriteString("\tif err := registry.RegisterQueryPlugin(Definition, queryPlugin{}); err != nil")
		}
		source.WriteString(" {\n\t\treturn err\n\t}\n")
	}
	source.WriteString("\treturn nil\n}\n")
	return source.String()
}

func compiledTestSource(packageName string, modules []string) string {
	var checks strings.Builder
	if contains(modules, "extractor") {
		checks.WriteString(`
    extractors, err := registry.Extractors()
    if err != nil || len(extractors) != 1 { t.Fatalf("extractors=%d err=%v", len(extractors), err) }
    artifacts, err := extractors[0].Extract(context.Background(), plugins.ExtractionInput{Filename: "photo.jpg"})
    if err != nil || len(artifacts) != 1 { t.Fatalf("artifacts=%v err=%v", artifacts, err) }
`)
	}
	if contains(modules, "database") {
		checks.WriteString(`
    mappers, err := registry.DatabaseMappers()
    if err != nil || len(mappers) != 1 { t.Fatalf("mappers=%d err=%v", len(mappers), err) }
    mapped, err := mappers[0].MapEntry(context.Background(), plugins.DatabaseInput{Filename: "photo.jpg"})
    if err != nil || mapped == nil { t.Fatalf("mapped=%v err=%v", mapped, err) }
`)
	}
	if contains(modules, "query") {
		checks.WriteString(`
    executor := plugins.NewQueryExecutor()
    if err := executor.AddRegistry(registry); err != nil { t.Fatal(err) }
    if got := executor.ComposeText("base", &query.Entry{}); !strings.Contains(got, "`)
		checks.WriteString(goIdentifier(packageName))
		checks.WriteString(`") {
        t.Fatalf("query text = %q", got)
    }
`)
	}
	imports := "\"testing\""
	if contains(modules, "extractor") || contains(modules, "database") {
		imports = "\"context\"\n    " + imports
	}
	if contains(modules, "query") {
		imports += "\n    \"strings\""
	}
	imports += "\n\n    \"" + galleryModule + "/internal/plugins\""
	if contains(modules, "query") {
		imports += "\n    \"" + galleryModule + "/internal/query\""
	}
	return `package ` + packageName + `

import (
    ` + imports + `
)

func TestRegister(t *testing.T) {
    registry := plugins.NewExtensionRegistry()
    if err := Register(registry); err != nil { t.Fatal(err) }
` + checks.String() + `
}
`
}

func compiledReadme(name, sourceType string) string {
	migration := ""
	switch strings.ToLower(sourceType) {
	case "vanilla", "javascript", "typescript":
		migration = "\nThe legacy `" + sourceType + "` backend flag was mapped to compiled Go; the gallery does not load backend JavaScript at runtime.\n"
	}
	return "# " + name + "\n\nThis package exposes `Register(*plugins.ExtensionRegistry)` and is linked into the gallery build. Import it in `go/cmd/reveries/extensions.go` and call `Register` from `newExtensionRegistry`; the calls there run in source order.\n" + migration
}

func serviceReadme(name string) string {
	return "# " + name + "\n\nRun `go run .`, then add its base URL to `pluginManager.plugins`. The gallery pulls `/plugin.json`; no mapper module or runtime JavaScript is loaded.\n"
}

func serviceSource(name string, modules []string) string {
	hooks := make([]string, 0, len(modules))
	for _, module := range modules {
		if module == "extractor" || module == "database" {
			hooks = append(hooks, module)
		}
	}
	// The descriptor consists only of JSON-native literals and strings.
	descriptor, _ := json.Marshal(map[string]any{
		"name": name, "version": "1.0.0", "apiVersion": "1.0",
		"capabilities": []any{map[string]any{
			"name": name + ".metadata", "hooks": hooks,
			"entrySuffix": strings.ToLower(name) + ".json",
			"mediaTypes":  []string{"image", "rawImage", "video"},
			"fields": []any{map[string]any{
				"from": "data", "to": "plugin." + goIdentifier(name),
			}},
		}},
	})
	return `package main

import (
    "encoding/json"
    "net/http"
    "os"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /plugin.json", func(w http.ResponseWriter, _ *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        if _, err := w.Write([]byte(` + quote(string(descriptor)) + `)); err != nil { return }
    })
    mux.HandleFunc("GET /extract.schema.json", func(w http.ResponseWriter, _ *http.Request) {
        write(w, map[string]any{"type": "object", "required": []string{"data"}, "properties": map[string]any{"data": map[string]any{"type": "array"}}})
    })
    mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { write(w, map[string]any{"status": "ok"}) })
    mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) { write(w, map[string]any{"ready": true}) })
    mux.HandleFunc("POST /extract", func(w http.ResponseWriter, _ *http.Request) { write(w, map[string]any{"data": []any{}}) })
    address := os.Getenv("PLUGIN_ADDRESS")
    if address == "" { address = ":8080" }
    if err := http.ListenAndServe(address, mux); err != nil { panic(err) }
}

func write(w http.ResponseWriter, value any) {
    w.Header().Set("Content-Type", "application/json")
    if err := json.NewEncoder(w).Encode(value); err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
    }
}
`
}

func goIdentifier(value string) string {
	var result strings.Builder
	for _, character := range strings.ToLower(value) {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' {
			result.WriteRune(character)
		}
	}
	identifier := result.String()
	if identifier == "" || identifier[0] >= '0' && identifier[0] <= '9' ||
		identifier == "main" || token.Lookup(identifier).IsKeyword() {
		return "plugin" + identifier
	}
	return identifier
}

func quote(value string) string { return fmt.Sprintf("%q", value) }

func contains(values []string, want string) bool {
	return slices.Contains(values, want)
}
