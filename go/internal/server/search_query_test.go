package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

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
	if strings.Contains(plain.Stringified, "words") || len(stub.calls()) != 1 {
		t.Fatalf("database query changed: %s", plain.Stringified)
	}
}

func TestSearchTransformsKeepBooleanStructure(t *testing.T) {
	for text, want := range map[string]string{
		"red boat tag:harbor": `and(tag = harbor, words : "red boat") orderBy(relevance) asc`,
		"red or blue":         `or(words : "red", words : "blue") orderBy(relevance) asc`,
		"not red":             `not(words : "red") orderBy(relevance) asc`,
		"tag:beach":           `tag = beach orderBy(date) asc`,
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
		if value := query.StringifyAST(got); value != want {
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
