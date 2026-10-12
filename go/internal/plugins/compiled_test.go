package plugins

import (
	"context"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/query"
)

type compiledTestQuery struct {
	name, text string
	order      float64
}

func (plugin compiledTestQuery) Name() string                  { return plugin.name }
func (plugin compiledTestQuery) Order() float64                { return plugin.order }
func (plugin compiledTestQuery) QueryText(*query.Entry) string { return plugin.text }

type compiledTestExtractor struct {
	name  string
	phase string
}

func (plugin compiledTestExtractor) Name() string { return plugin.name }
func (plugin compiledTestExtractor) Phase() string {
	if plugin.phase == "" {
		return "file"
	}
	return plugin.phase
}
func (compiledTestExtractor) Extract(context.Context, ExtractionInput) ([]ExtractionArtifact, error) {
	return nil, nil
}

type compiledTestMapper struct {
	name  string
	order float64
}

func (plugin compiledTestMapper) Name() string   { return plugin.name }
func (plugin compiledTestMapper) Order() float64 { return plugin.order }
func (compiledTestMapper) MapEntry(context.Context, DatabaseInput) (any, error) {
	return nil, nil
}

type compiledEmptyQuery struct{ name string }

func (plugin compiledEmptyQuery) Name() string { return plugin.name }
func (compiledEmptyQuery) Order() float64      { return 1 }

type catalogReadingExtractor struct {
	registry *ExtensionRegistry
	t        *testing.T
}

func (catalogReadingExtractor) Name() string { return "catalog-extractor" }
func (extractor catalogReadingExtractor) Phase() string {
	readCatalogFromGetter(extractor.t, extractor.registry)
	return "file"
}
func (catalogReadingExtractor) Extract(
	context.Context,
	ExtractionInput,
) ([]ExtractionArtifact, error) {
	return nil, nil
}

type catalogReadingMapper struct {
	registry *ExtensionRegistry
	t        *testing.T
}

func (catalogReadingMapper) Name() string { return "catalog-mapper" }
func (mapper catalogReadingMapper) Order() float64 {
	readCatalogFromGetter(mapper.t, mapper.registry)
	return 1
}
func (catalogReadingMapper) MapEntry(context.Context, DatabaseInput) (any, error) {
	return nil, nil
}

type catalogReadingQuery struct {
	registry *ExtensionRegistry
	t        *testing.T
}

func (catalogReadingQuery) Name() string { return "catalog-query" }
func (plugin catalogReadingQuery) Order() float64 {
	readCatalogFromGetter(plugin.t, plugin.registry)
	return 1
}
func (catalogReadingQuery) QueryText(*query.Entry) string { return "" }

func readCatalogFromGetter(t *testing.T, registry *ExtensionRegistry) {
	t.Helper()
	if !registry.mu.TryLock() {
		t.Error("registry mutex is held during a compiled extension getter")
		return
	}
	registry.mu.Unlock()
	registry.Catalog()
}

func testRegistry(disabled []string, log LogSink) *ExtensionRegistry {
	return NewExtensionRegistry(disabled, log)
}

func TestCompiledQueryExecutesThroughRegistry(t *testing.T) {
	registry := NewExtensionRegistry(nil, nil)
	if err := registry.RegisterQueryPlugin(&Plugin{Name: "search", Version: "1.0.0"}, compiledTestQuery{name: "caption", text: "find-me"}); err != nil {
		t.Fatal(err)
	}
	executor := NewQueryExecutor()
	if err := executor.AddRegistry(registry); err != nil {
		t.Fatal(err)
	}
	entry, err := query.DecodeEntry([]byte(`{"id":"one"}`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := executor.Execute(context.Background(), []*query.Entry{entry}, "find-me", &query.Context{
		Text:        func(*query.Entry) (string, error) { return "base", nil },
		HandleError: func(*query.Node, *query.Context, string) (bool, error) { return false, nil },
	})
	if err != nil || len(result.Entries) != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestCompiledRegistryHonorsDisableDependencyAndEnvironment(t *testing.T) {
	registry := NewExtensionRegistry([]string{"disabled.skip"}, nil)
	dependent := &Plugin{Name: "dependent", Version: "1.0.0", Requires: []string{"core"}}
	core := &Plugin{Name: "core", Version: "1.0.0"}
	browser := &Plugin{Name: "browser", Version: "1.0.0", Environments: []string{"browser"}}
	disabled := &Plugin{Name: "disabled", Version: "1.0.0"}
	for plugin, name := range map[*Plugin]string{dependent: "second", core: "first", browser: "browser", disabled: "skip"} {
		if err := registry.RegisterExtractor(plugin, compiledTestExtractor{name: name}); err != nil {
			t.Fatal(err)
		}
	}
	values, err := registry.Extractors()
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(values))
	for index, value := range values {
		names[index] = value.Name()
	}
	if len(names) != 2 || names[0] != "first" || names[1] != "second" {
		t.Fatalf("compiled extractor order=%v", names)
	}
}

func TestCompiledRegistryValidatesTypedHooks(t *testing.T) {
	tests := []struct {
		name string
		run  func(*ExtensionRegistry, *Plugin) error
		want string
	}{
		{
			name: "extractor name",
			run: func(registry *ExtensionRegistry, plugin *Plugin) error {
				return registry.RegisterExtractor(plugin, compiledTestExtractor{})
			},
			want: "Plugin extension of type extractor has no name of plugin fixture",
		},
		{
			name: "extractor phase",
			run: func(registry *ExtensionRegistry, plugin *Plugin) error {
				return registry.RegisterExtractor(plugin, compiledTestExtractor{
					name: "bad", phase: "later",
				})
			},
			want: "Registration error for plugin fixture: extractor phase \"later\" is invalid",
		},
		{
			name: "database order",
			run: func(registry *ExtensionRegistry, plugin *Plugin) error {
				return registry.RegisterDatabaseMapper(plugin, compiledTestMapper{
					name: "bad", order: math.NaN(),
				})
			},
			want: "Registration error for plugin fixture: database mapper order is NaN",
		},
		{
			name: "query capability",
			run: func(registry *ExtensionRegistry, plugin *Plugin) error {
				return registry.RegisterQueryPlugin(plugin, compiledEmptyQuery{name: "bad"})
			},
			want: "Registration error for plugin fixture: query plugin has no executable hook",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := testRegistry(nil, nil)
			plugin := &Plugin{Name: "fixture", Version: "1.0.0"}
			err := test.run(registry, plugin)
			if err == nil || err.Error() != test.want {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
			catalog := registry.Catalog()
			if len(catalog) != 1 || catalog[0].Ready || catalog[0].Error != test.want {
				t.Fatalf("catalog = %+v", catalog)
			}
		})
	}
}

func TestCompiledRegistryGettersCanReadCatalog(t *testing.T) {
	registry := testRegistry(nil, nil)
	plugin := &Plugin{Name: "fixture", Version: "1.0.0"}
	if err := registry.RegisterExtractor(plugin, catalogReadingExtractor{
		registry: registry, t: t,
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterDatabaseMapper(plugin, catalogReadingMapper{
		registry: registry, t: t,
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterQueryPlugin(plugin, catalogReadingQuery{
		registry: registry, t: t,
	}); err != nil {
		t.Fatal(err)
	}

	catalog := registry.Catalog()
	if len(catalog) != 1 || len(catalog[0].Extensions) != 3 {
		t.Fatalf("catalog = %+v", catalog)
	}
}

func TestCompiledRegistryPreservesDisableDuplicateAndStatus(t *testing.T) {
	log := &recordingLog{}
	registry := testRegistry([]string{"fixture.skip"}, log)
	plugin := &Plugin{Name: "fixture", Version: "1.0.0"}
	if err := registry.RegisterExtractor(plugin, compiledTestExtractor{
		name: "skip", phase: "invalid",
	}); err != nil {
		t.Fatalf("disabled registration = %v", err)
	}
	if err := registry.RegisterExtractor(plugin, compiledTestExtractor{name: "keep"}); err != nil {
		t.Fatal(err)
	}
	err := registry.RegisterExtractor(plugin, compiledTestExtractor{name: "keep"})
	if err == nil || !strings.Contains(err.Error(), "duplicate extractor extension keep") {
		t.Fatalf("duplicate error = %v", err)
	}
	wantLog := []string{
		"info: Plugin extension fixture.skip is disabled. Skip extension registration",
	}
	if !reflect.DeepEqual(log.messages, wantLog) {
		t.Fatalf("messages = %v, want %v", log.messages, wantLog)
	}
	catalog := registry.Catalog()
	if len(catalog) != 2 || !catalog[0].Ready || catalog[0].Name != "fixture" ||
		len(catalog[0].Extensions) != 1 || catalog[0].Extensions[0].Name != "keep" ||
		catalog[1].Ready || !strings.Contains(catalog[1].Error, "duplicate") {
		t.Fatalf("catalog = %+v", catalog)
	}
}
