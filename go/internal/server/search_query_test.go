package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/query"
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
		{"red boat tag:harbor", "second"},
		{"red boat tag:harbor order by date asc", "first"},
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
	if strings.Contains(plain.Stringified, "semantic") || len(stub.calls()) != 1 {
		t.Fatalf("database query changed: %s", plain.Stringified)
	}
}

func TestSearchTransformsKeepBooleanStructure(t *testing.T) {
	for text, want := range map[string]string{
		"red boat tag:harbor": `and(tag = harbor, semantic : "red boat") orderBy(date) desc`,
		"red or blue":         `or(semantic : "red", semantic : "blue") orderBy(date) desc`,
		"not red":             `not(semantic : "red") orderBy(date) desc`,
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
		if value := query.StringifyAST(got); value != want {
			t.Errorf("%q = %s, want %s", text, value, want)
		}
	}
}
