package database

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFilterKeepDryRunAndQueryFailurePreserveState(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "database.db")
	original := []byte(`{"type":"home-gallery/database@1.3.0","created":"old","data":[{"id":"image","type":"image"},{"id":"video","type":"video"}]}`)
	if err := writeCompressedAtomic(filename, original); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Filter(context.Background(), FilterOptions{
		DatabaseFile: filename, Query: "type:image", Keep: true, DryRun: true,
	})
	if err != nil || result.Before != 2 || result.After != 1 {
		t.Fatalf("dry-run result=%+v err=%v", result, err)
	}
	after, err := os.ReadFile(filename)
	if err != nil || string(after) != string(before) {
		t.Fatalf("dry-run changed bytes: err=%v", err)
	}
	if _, err := Filter(context.Background(), FilterOptions{
		DatabaseFile: filename, Query: "unknown:value", Keep: true,
	}); err == nil || !strings.Contains(err.Error(), "Unknown cmp mapping") {
		t.Fatalf("query error=%v", err)
	}
	after, err = os.ReadFile(filename)
	if err != nil || string(after) != string(before) {
		t.Fatalf("failed query changed bytes: err=%v", err)
	}

	when := time.Date(2026, time.October, 11, 12, 34, 56, 789000000, time.UTC)
	result, err = Filter(context.Background(), FilterOptions{
		DatabaseFile: filename, Query: "type:image", Keep: true,
		Now: func() time.Time { return when },
	})
	if err != nil || result.After != 1 {
		t.Fatalf("keep result=%+v err=%v", result, err)
	}
	data, err := readCompressed(filename)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Created string `json:"created"`
		Data    []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document.Created != "2026-10-11T12:34:56.789Z" || len(document.Data) != 1 || document.Data[0].ID != "image" {
		t.Fatalf("document=%+v", document)
	}
}

// The filter's HandleError returns (false, nil) for every node type except
// cmp and keyValue, so a list or function expression nothing serves matches
// every entry and `database remove` empties the database with exit 0.
func TestFilterFailsOnAnExpressionItCannotServe(t *testing.T) {
	t.Skip("RV92: HandleError lets an unserved list or function expression match every entry")
	filename := filepath.Join(t.TempDir(), "database.db")
	original := []byte(`{"type":"home-gallery/database@1.3.0","created":"old","data":[{"id":"image","type":"image","tags":["holiday"]},{"id":"video","type":"video"}]}`)
	if err := writeCompressedAtomic(filename, original); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"tag in (holiday)", "exists(tag)", "count(face) > 0"} {
		result, err := Filter(context.Background(), FilterOptions{
			DatabaseFile: filename, Query: text, DryRun: true,
		})
		if err == nil {
			t.Errorf("%s removes %d of %d entries without an error", text, result.Before-result.After, result.Before)
		}
	}
}
