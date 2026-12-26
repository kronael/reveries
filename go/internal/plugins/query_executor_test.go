package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kronael/reveries/go/internal/query"
)

type basePlugin struct {
	name  string
	order float64
}

func (plugin basePlugin) Name() string   { return plugin.name }
func (plugin basePlugin) Order() float64 { return plugin.order }

type texterPlugin struct {
	basePlugin
	text string
}

func (plugin texterPlugin) QueryText(*query.Entry) string { return plugin.text }

type transformerPlugin struct {
	basePlugin
	rules []query.TransformRule
}

func (plugin transformerPlugin) QueryTransformRules() []query.TransformRule {
	return plugin.rules
}

type preparerPlugin struct {
	basePlugin
	prepare func(*query.Node, *query.Context) error
}

func (plugin preparerPlugin) PrepareQuery(
	_ context.Context, ast *query.Node, queryContext *query.Context,
) error {
	return plugin.prepare(ast, queryContext)
}

type handlerPlugin struct {
	basePlugin
	handle func(*query.Node, string) (bool, error)
}

func (plugin handlerPlugin) HandleQuery(
	node *query.Node, _ *query.Context, reason string,
) (bool, error) {
	return plugin.handle(node, reason)
}

func pluginNamesOf(executor *QueryExecutor) []string {
	names := []string{}
	for _, plugin := range executor.Plugins() {
		names = append(names, plugin.Name())
	}
	return names
}

func TestPlainWordsAreOneConditionWithinTheLengthLimit(t *testing.T) {
	words := strings.Repeat("a or ", 600) + "a"
	parsed, err := ParseSearch(words)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := parsed.Value.(*query.Node); value == nil || value.Value != words {
		t.Errorf("%d words are not one search", 601)
	}
	if _, err := ParseSearch(strings.Repeat("a", query.MaxLength+1)); err == nil {
		t.Error("plain words past the length limit were accepted")
	}
}

func TestASearchNamesTheMistakeInItsOrderWhereItStands(t *testing.T) {
	_, err := ParseSearch("red, boat order by 1")
	if err == nil || err.Error() != `unexpected "1" at line 1, column 20` {
		t.Errorf("error = %v", err)
	}
}

func TestQueryExecutorSortsPluginsByOrder(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{
		basePlugin{"third", 30}, basePlugin{"first", 10}, basePlugin{"second", 20},
	})
	if got := pluginNamesOf(executor); !reflect.DeepEqual(got, []string{"first", "second", "third"}) {
		t.Errorf("order = %v", got)
	}
}

func TestQueryExecutorTreatsMissingOrderAsOne(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{basePlugin{"ordered", 5}, basePlugin{"plain", 0}})
	if got := pluginNamesOf(executor); got[0] != "plain" {
		t.Errorf("order = %v, want the unordered plugin first", got)
	}
}

func TestQueryExecutorPreservesRegistrationOrderOnTies(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{
		basePlugin{"a", 10}, basePlugin{"b", 10}, basePlugin{"c", 10},
	})
	if got := pluginNamesOf(executor); !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Errorf("order = %v, want registration order", got)
	}
}

func TestQueryExecutorComposesText(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{
		texterPlugin{basePlugin{"late", 20}, "late"},
		texterPlugin{basePlugin{"early", 10}, "early"},
		basePlugin{"quiet", 15},
	})
	if got := executor.ComposeText("base", nil); got != "base early late" {
		t.Errorf("text = %q", got)
	}
	if got := NewQueryExecutor().ComposeText("base", nil); got != "base " {
		t.Errorf("bare text = %q, want the separator kept", got)
	}
}

func TestQueryExecutorAppendsTransformRules(t *testing.T) {
	executor := NewQueryExecutor()
	rule := query.TransformRule{Types: []string{"value"}}
	executor.AddQueryPlugins([]QueryPlugin{
		transformerPlugin{basePlugin{"b", 20}, []query.TransformRule{rule, rule}},
		transformerPlugin{basePlugin{"a", 10}, []query.TransformRule{rule}},
		basePlugin{"none", 15},
	})
	if got := len(executor.TransformRules()); got != len(query.TransformRules)+3 {
		t.Errorf("rules = %d", got)
	}
}

func TestQueryExecutorHandlesErrors(t *testing.T) {
	claim := func(result bool) QueryPlugin {
		return handlerPlugin{basePlugin{"handler", 0}, func(*query.Node, string) (bool, error) {
			return result, nil
		}}
	}
	contextHandled := func(result bool) *query.Context {
		return &query.Context{HandleError: func(*query.Node, *query.Context, string) (bool, error) {
			return result, nil
		}}
	}

	claiming := NewQueryExecutor()
	claiming.AddQueryPlugins([]QueryPlugin{claim(true)})
	if handled, _ := claiming.HandleQueryError(&query.Node{}, contextHandled(false), "r"); !handled {
		t.Error("a claiming plugin handler was ignored")
	}

	declining := NewQueryExecutor()
	declining.AddQueryPlugins([]QueryPlugin{claim(false)})
	if handled, _ := declining.HandleQueryError(&query.Node{}, contextHandled(false), "r"); handled {
		t.Error("a declining handler claimed the error")
	}
	if handled, _ := declining.HandleQueryError(&query.Node{}, contextHandled(true), "r"); !handled {
		t.Error("the context handler was ignored")
	}
}

func decodeEntries(t *testing.T, texts ...string) []*query.Entry {
	t.Helper()
	entries := make([]*query.Entry, len(texts))
	for index, text := range texts {
		entry, err := query.DecodeEntry(json.RawMessage(text))
		if err != nil {
			t.Fatal(err)
		}
		entries[index] = entry
	}
	return entries
}

func queryContextOf(handle func(node *query.Node, reason string) (bool, error)) *query.Context {
	return &query.Context{
		Text: func(entry *query.Entry) (string, error) {
			return query.StringifyEntry(entry.Fields)
		},
		HandleError: func(node *query.Node, _ *query.Context, reason string) (bool, error) {
			return handle(node, reason)
		},
		Plugin: map[string]any{},
	}
}

func idsOf(entries []*query.Entry) []string {
	ids := []string{}
	for _, entry := range entries {
		id, _ := entry.Fields["id"].(string)
		ids = append(ids, id[:1])
	}
	return ids
}

var executorEntries = []string{
	`{"id":"a0000000000","type":"image","date":"2026-01-01","width":10,"files":[{"filename":"a.jpg"}]}`,
	`{"id":"b0000000000","type":"image","date":"2026-01-02","width":20,"description":"a dog","files":[{"filename":"b.jpg"}]}`,
	`{"id":"c0000000000","type":"image","date":"2026-01-03","width":30,"files":[{"filename":"c.jpg"}]}`,
}

func TestQueryExecutorRunsEveryPhase(t *testing.T) {
	executor := NewQueryExecutor()
	entries := decodeEntries(t, executorEntries...)
	ignore := func(*query.Node, string) (bool, error) { return false, nil }

	result, err := executor.Execute(context.Background(), entries, "width > 10 order by width asc", queryContextOf(ignore))
	if err != nil {
		t.Fatal(err)
	}
	if got := idsOf(result.Entries); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("ids = %v", got)
	}
	if got := idsOf(entries); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("the caller's entries were reordered: %v", got)
	}
}

func TestQueryExecutorSeesPluginText(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{
		texterPlugin{basePlugin{"extra", 0}, "zebra"},
	})
	result, err := executor.Execute(
		context.Background(), decodeEntries(t, executorEntries...), "zebra",
		queryContextOf(func(*query.Node, string) (bool, error) { return false, nil }),
	)
	if err != nil || len(result.Entries) != 3 {
		t.Errorf("entries = %v, err = %v", result, err)
	}
}

func TestQueryExecutorAppliesPluginRulesAndPreparers(t *testing.T) {
	executor := NewQueryExecutor()
	var prepared string
	executor.AddQueryPlugins([]QueryPlugin{
		transformerPlugin{basePlugin{"rewrite", 10}, []query.TransformRule{{
			Types: []string{"value"},
			Transform: func(node *query.Node, _ *query.Context) *query.Node {
				if node.Value == "puppy" {
					return query.ValueAST("dog", node.Col)
				}
				return nil
			},
		}}},
		preparerPlugin{basePlugin{"prepare", 20}, func(ast *query.Node, _ *query.Context) error {
			if value, ok := ast.Value.(*query.Node); ok {
				prepared, _ = value.Value.(string)
			}
			return nil
		}},
	})
	result, err := executor.Execute(
		context.Background(), decodeEntries(t, executorEntries...), "puppy",
		queryContextOf(func(*query.Node, string) (bool, error) { return false, nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := idsOf(result.Entries); !slices.Equal(got, []string{"b"}) {
		t.Errorf("ids = %v", got)
	}
	if prepared != "dog" {
		t.Errorf("the preparer saw %q, want the transformed query", prepared)
	}
}

func TestQueryExecutorReportsEachFailingPhase(t *testing.T) {
	ignore := func(*query.Node, string) (bool, error) { return false, nil }
	entries := decodeEntries(t, executorEntries...)

	_, err := NewQueryExecutor().Execute(context.Background(), entries, "(", queryContextOf(ignore))
	var queryErr *QueryError
	if !errors.As(err, &queryErr) || queryErr.Message != "Failed to parse query '(': Error: the query ends too early at line 1, column 2" {
		t.Errorf("parse error = %v", err)
	}

	preparing := NewQueryExecutor()
	cause := errors.New("service down")
	preparing.AddQueryPlugins([]QueryPlugin{
		preparerPlugin{basePlugin{"prepare", 0}, func(*query.Node, *query.Context) error { return cause }},
	})
	_, err = preparing.Execute(context.Background(), entries, "dog", queryContextOf(ignore))
	if !errors.As(err, &queryErr) || queryErr.Message != "Failed to prepare query" || queryErr.Cause != cause {
		t.Errorf("prepare error = %v", err)
	}

	_, err = NewQueryExecutor().Execute(
		context.Background(), decodeEntries(t, `{"type":"image"}`), "dog", queryContextOf(ignore),
	)
	if !errors.As(err, &queryErr) || queryErr.Message != "Failed to filter entries by queryFilter" || queryErr.Cause == nil {
		t.Errorf("filter error = %v", err)
	}

	refusal := &query.UnknownKeyError{Key: "bogus", Op: ":"}
	_, err = NewQueryExecutor().Execute(
		context.Background(), entries, "bogus:dog",
		queryContextOf(func(*query.Node, string) (bool, error) { return false, refusal }),
	)
	if err != error(refusal) {
		t.Errorf("an unknown key was wrapped: %v", err)
	}

	other := errors.New("handler failed")
	_, err = NewQueryExecutor().Execute(
		context.Background(), entries, "exists(bogus)",
		queryContextOf(func(*query.Node, string) (bool, error) { return false, other }),
	)
	if !errors.As(err, &queryErr) || queryErr.Message != "Failed to create query filter and sort function" || queryErr.Cause != other {
		t.Errorf("assemble error = %v", err)
	}
}

func TestQueryExecutorLetsAPluginClaimAnUnknownKey(t *testing.T) {
	executor := NewQueryExecutor()
	executor.AddQueryPlugins([]QueryPlugin{
		handlerPlugin{basePlugin{"claim", 0}, func(node *query.Node, _ string) (bool, error) {
			if node.Type != "cmp" || node.Key != "bogus" {
				return false, nil
			}
			node.Filter = func(entry *query.Entry) (bool, error) {
				return entry.Fields["width"] == float64(20), nil
			}
			return true, nil
		}},
	})
	refuse := func(*query.Node, string) (bool, error) {
		return false, &query.UnknownKeyError{Key: "x", Op: "="}
	}
	result, err := executor.Execute(
		context.Background(), decodeEntries(t, executorEntries...), "bogus = 1",
		queryContextOf(refuse),
	)
	if err != nil || !slices.Equal(idsOf(result.Entries), []string{"b"}) {
		t.Errorf("result = %v, err = %v", result, err)
	}
}
