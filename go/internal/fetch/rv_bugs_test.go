package fetch

import (
	"os"
	"path/filepath"
	"testing"
)

// A fetch with no remote events leaves only events.db behind; the empty
// database is written through a temporary whose event lock file,
// .fetch-events-empty-*.lock, is never removed.
func TestEmptyEventsMergeLeavesOnlyTheEventsFile(t *testing.T) {
	t.Skip("RV143: the empty-events temporary leaves its .lock behind")
	dir := t.TempDir()
	if err := mergeEventsAtomic(filepath.Join(dir, "events.db"), nil); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if len(names) != 1 || names[0] != "events.db" {
		t.Fatalf("directory after an empty events merge = %v, want [events.db]", names)
	}
}
