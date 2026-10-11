package plugins

import (
	"context"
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

type compiledTestExtractor struct{ name string }

func (plugin compiledTestExtractor) Name() string { return plugin.name }
func (compiledTestExtractor) Phase() string       { return "file" }
func (compiledTestExtractor) Extract(context.Context, ExtractionInput) ([]ExtractionArtifact, error) {
	return nil, nil
}

func TestCompiledQueryExecutesThroughRegistry(t *testing.T) {
	registry := NewExtensionRegistry([]SchemaBinding{{Type: "query", Schema: QuerySchema}}, nil, nil)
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
	registry := NewExtensionRegistry([]SchemaBinding{{Type: "extractor", Schema: ExtractorSchema}}, []string{"disabled.skip"}, nil)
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
