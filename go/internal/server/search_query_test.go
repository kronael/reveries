package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

func formatAST(node *query.Node) string {
	if node == nil {
		return ""
	}
	join := func(sep string) string {
		children, _ := node.Value.([]*query.Node)
		parts := make([]string, len(children))
		for i, child := range children {
			parts[i] = formatAST(child)
		}
		return strings.Join(parts, sep)
	}
	child := func() string {
		c, _ := node.Value.(*query.Node)
		return formatAST(c)
	}
	switch node.Type {
	case "query":
		out := ""
		if node.HasValue {
			out = child()
		}
		if node.HasOrderBy && node.OrderBy != nil {
			if out != "" {
				out += " "
			}
			out += formatAST(node.OrderBy)
		}
		return out
	case "and", "or", "terms":
		return node.Type + "(" + join(", ") + ")"
	case "not":
		return "not(" + child() + ")"
	case "keyValue":
		return node.Key + ":" + child()
	case "cmp":
		return node.Key + " " + node.Operation + " " + child()
	case "text":
		return fmt.Sprintf(`"%v"`, node.Value)
	case "value", "orderKey":
		return fmt.Sprint(node.Value)
	case "orderBy":
		out := "orderBy(" + child() + ")"
		if dir, ok := node.Direction.(string); ok && dir != "" {
			out += " " + dir
		}
		return out
	case "noop":
		return ""
	default:
		return node.Type
	}
}

func TestSearchTransformsBareTextWithoutChangingDatabaseQueries(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"red boat": vectorAnswer("test", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	first := embeddedEntry(t, "first", stored("test", 2, "[1,0]"))
	first.Fields["date"] = "2024-01-01"
	first.Fields["tags"] = []any{"harbor"}
	second := embeddedEntry(t, "second", stored("test", 2, "[0.8,0.2]"))
	second.Fields["date"] = "2026-01-01"
	second.Fields["tags"] = []any{"harbor"}
	other := embeddedEntry(t, "other", stored("test", 2, "[1,0]"))
	entries := []*query.Entry{first, second, other}
	for _, test := range []struct{ text, first string }{
		{"red boat tag:harbor", "first"},
		{"red boat tag:harbor order by date desc", "second"},
	} {
		queryContext := NewQueryContext(nil, silent)
		queryContext.Plugin["search"] = true
		result, err := executor.Execute(context.Background(), entries, test.text, queryContext)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Entries) != 2 || result.Entries[0].Fields["id"] != test.first {
			t.Fatalf("%q = %+v", test.text, result.Entries)
		}
	}
	if got := stub.calls(); len(got) != 1 || got[0] != "red boat" {
		t.Fatalf("embedded texts = %v", got)
	}
	plain, err := executor.Execute(context.Background(), entries, "red boat", NewQueryContext(nil, silent))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(formatAST(plain.QueryAST), "words") || len(stub.calls()) != 1 {
		t.Fatalf("database query changed: %s", formatAST(plain.QueryAST))
	}
}

func TestSearchTransformsKeepBooleanStructure(t *testing.T) {
	for text, want := range map[string]string{
		"red boat tag:harbor": `and(tag = harbor, words : "red boat") orderBy(relevance) desc`,
		"red or blue":         `or(words : "red", words : "blue") orderBy(relevance) desc`,
		"not red":             `not(words : "red") orderBy(relevance) desc`,
		"tag:beach":           `tag = beach orderBy(date) desc`,
		"order by width asc":  `orderBy(width) asc`,
	} {
		node, err := query.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		queryContext := NewQueryContext(nil, silent)
		queryContext.Plugin["search"] = true
		executor := newSemanticExecutor(t, "", time.Second)
		got := query.TransformAST(query.CloneAST(node), queryContext, executor.TransformRules(), query.SimplifyRules)
		if value := formatAST(got); value != want {
			t.Errorf("%q = %s, want %s", text, value, want)
		}
	}
}

func TestSearchWordsFindTextInAPhoto(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{
		"nadrazi praha": vectorAnswer("test", 1, 0),
	})
	executor := newSemanticExecutor(t, stub.URL, time.Second)
	sign := embeddedEntry(t, "sign", stored("test", 2, "[0,1]"))
	sign.Fields["plugin"] = map[string]any{"inferenceVision": map[string]any{
		"text": map[string]any{"data": "Praha\nHlavní nádraží"},
	}}
	partial := embeddedEntry(t, "partial", stored("test", 2, "[0,1]"))
	partial.Fields["plugin"] = map[string]any{"inferenceVision": map[string]any{
		"text": map[string]any{"data": "Praha"},
	}}
	alike := embeddedEntry(t, "alike", stored("test", 2, "[1,0]"))
	queryContext := NewQueryContext(nil, silent)
	queryContext.Plugin["search"] = true
	result, err := executor.Execute(context.Background(), []*query.Entry{sign, partial, alike}, "nadrazi praha", queryContext)
	if err != nil {
		t.Fatal(err)
	}
	found := []any{}
	for _, entry := range result.Entries {
		found = append(found, entry.Fields["id"])
	}
	if len(found) != 2 || !slices.Contains(found, any("sign")) || !slices.Contains(found, any("alike")) {
		t.Fatalf("found = %v, want sign and alike", found)
	}
}
