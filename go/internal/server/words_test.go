package server

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/query"
)

func wordEntry(t *testing.T, id, date, file, tag, embedding string) *query.Entry {
	t.Helper()
	entry := embeddedEntry(t, id, embedding)
	entry.Fields["date"] = date
	entry.Fields["files"] = []any{map[string]any{"filename": file}}
	if tag != "" {
		entry.Fields["tags"] = []any{tag}
	}
	return entry
}

func searchIDs(t *testing.T, url, text string, entries []*query.Entry) ([]string, string) {
	t.Helper()
	queryContext := NewQueryContext(nil, silent)
	queryContext.Plugin["search"] = true
	result, err := newSemanticExecutor(t, url, time.Second).Execute(context.Background(), entries, text, queryContext)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	ids := []string{}
	for _, entry := range result.Entries {
		ids = append(ids, entry.Fields["id"].(string))
	}
	return ids, result.Notice
}

func familyEntries(t *testing.T) []*query.Entry {
	return []*query.Entry{
		wordEntry(t, "look", "2024-03-01", "a/one.jpg", "", stored("test", 2, "[0.6,0.8]")),
		wordEntry(t, "best", "2026-05-01", "a/two.jpg", "", stored("test", 2, "[1,0]")),
		wordEntry(t, "tagged", "2025-12-24", "b/three.jpg", "person/Nevěsta", stored("test", 2, "[0,1]")),
		wordEntry(t, "folder", "2023-07-01", "svatba-2023/IMG_1234.jpg", "", ""),
	}
}

func TestSearchWordsFindNamesFoldersDatesAndPictures(t *testing.T) {
	answers := map[string]stubAnswer{}
	for _, text := range []string{"boat", "nevesta", "svatba 2023", "img_1234.jpg", "prosinec", "july", "a,b"} {
		answers[text] = vectorAnswer("test", 1, 0)
	}
	stub := newEmbeddingStub(t, answers)
	entries := familyEntries(t)
	for text, want := range map[string][]string{
		"boat":         {"best", "look"},
		"nevesta":      {"tagged", "best", "look"},
		"Svatba 2023":  {"folder", "best", "look"},
		"img_1234.jpg": {"folder", "best", "look"},
		"prosinec":     {"tagged", "best", "look"},
		"July":         {"folder", "best", "look"},
		"a,b":          {"best", "look"},
	} {
		ids, notice := searchIDs(t, stub.URL, text, entries)
		if !slices.Equal(ids, want) || notice != "" {
			t.Errorf("%q = %v %q, want %v", text, ids, notice, want)
		}
	}
}

func TestSearchWordsListTheNewestMatchFirst(t *testing.T) {
	ids, _ := searchIDs(t, "", "sea", []*query.Entry{
		wordEntry(t, "old", "2023-07-01", "sea/one.jpg", "", ""),
		wordEntry(t, "new", "2026-07-01", "sea/two.jpg", "", ""),
		wordEntry(t, "middle", "2024-07-01", "sea/three.jpg", "", ""),
	})
	if want := []string{"new", "middle", "old"}; !slices.Equal(ids, want) {
		t.Errorf("sea = %v, want %v", ids, want)
	}
}

func TestSearchWordsStillAnswerWithoutTheInferenceService(t *testing.T) {
	broken := newEmbeddingStub(t, map[string]stubAnswer{})
	broken.Close()
	for _, url := range []string{"", broken.URL} {
		ids, notice := searchIDs(t, url, "nevesta", familyEntries(t))
		if !slices.Equal(ids, []string{"tagged"}) || notice != descriptionsUnavailable {
			t.Errorf("%q = %v %q", url, ids, notice)
		}
		queryContext := NewQueryContext(nil, silent)
		queryContext.Plugin["search"] = true
		if _, err := newSemanticExecutor(t, url, time.Second).Execute(context.Background(), familyEntries(t), "semantic:boat", queryContext); err == nil {
			t.Errorf("%q: explicit semantic succeeded", url)
		}
	}
}

func TestSearchWordsReportIncompatibleEmbeddings(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{"nevesta": vectorAnswer("other", 1, 0)})
	ids, notice := searchIDs(t, stub.URL, "nevesta", familyEntries(t))
	if !slices.Equal(ids, []string{"tagged"}) || notice != descriptionsUnavailable {
		t.Errorf("%v %q", ids, notice)
	}
}

func TestSearchQueryOperatorsStayErrors(t *testing.T) {
	for _, text := range []string{"tag:(", "year:abc", "https://example.com"} {
		queryContext := NewQueryContext(nil, silent)
		queryContext.Plugin["search"] = true
		if _, err := newSemanticExecutor(t, "", time.Second).Execute(context.Background(), familyEntries(t), text, queryContext); err == nil {
			t.Errorf("%q succeeded", text)
		}
	}
}

func TestAnUnreadableSearchLeavesTheEmptyQueryAlone(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{"boat, (": vectorAnswer("test", 1, 0)})
	searchIDs(t, stub.URL, "boat, (", familyEntries(t))
	if ids, _ := searchIDs(t, stub.URL, "", familyEntries(t)); len(ids) != 4 {
		t.Errorf("an empty query finds %v", ids)
	}
}

func TestSearchWordsKeepAnAddedOrder(t *testing.T) {
	stub := newEmbeddingStub(t, map[string]stubAnswer{"boat, (blue": vectorAnswer("test", 1, 0)})
	ids, _ := searchIDs(t, stub.URL, "boat, (blue order by date desc", familyEntries(t))
	if !slices.Equal(ids, []string{"best", "look"}) {
		t.Errorf("by date = %v", ids)
	}
	ids, _ = searchIDs(t, stub.URL, "boat, (blue order by date asc", familyEntries(t))
	if !slices.Equal(ids, []string{"look", "best"}) {
		t.Errorf("reversed = %v", ids)
	}
}

func TestSearchWordsShorterThanThreeLettersMatchWholeWords(t *testing.T) {
	for _, test := range []struct {
		search, have string
		want         bool
	}{
		{"al", " al ", true},
		{"al", " album ", false},
		{"alb", " album ", true},
	} {
		if got := hasWords(needles(test.search), test.have, ""); got != test.want {
			t.Errorf("%q in %q = %v", test.search, test.have, got)
		}
	}
}
