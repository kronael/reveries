package database

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDatabaseReadsEveryVersionOne(t *testing.T) {
	if databaseType != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want home-gallery/database@1.3.0", databaseType)
	}
	for stored, compatible := range map[string]bool{
		`{"type":"home-gallery/database@1.0.0","data":[]}`:   true,
		`{"type":"home-gallery/database@1.0.0","data":null}`: true,
		`{"type":"home-gallery/database@1.0.0","data":{}}`:   false,
		`{"type":"home-gallery/database@2.0.0","data":[]}`:   false,
		`{"type":"home-gallery/events@1.0","data":[]}`:       false,
	} {
		filename := filepath.Join(t.TempDir(), "database.db")
		var compressed bytes.Buffer
		writer := gzip.NewWriter(&compressed)
		if _, err := writer.Write([]byte(stored)); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(writer.Close(), os.WriteFile(filename, compressed.Bytes(), 0o600)); err != nil {
			t.Fatal(err)
		}
		_, _, err := sameDatabaseEntries(filename, nil)
		if (err == nil) != compatible {
			t.Errorf("%s: error = %v, compatible = %v", stored, err, compatible)
		}
	}
}
