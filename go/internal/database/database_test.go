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
	for fileType, compatible := range map[string]bool{
		"home-gallery/database@1.0.0": true,
		"home-gallery/database@2.0.0": false,
		"home-gallery/events@1.0":     false,
	} {
		filename := filepath.Join(t.TempDir(), "database.db")
		var stored bytes.Buffer
		writer := gzip.NewWriter(&stored)
		if _, err := writer.Write([]byte(`{"type":"` + fileType + `","data":[]}`)); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(writer.Close(), os.WriteFile(filename, stored.Bytes(), 0o600)); err != nil {
			t.Fatal(err)
		}
		_, _, err := sameDatabaseEntries(filename, nil)
		if (err == nil) != compatible {
			t.Errorf("%s: error = %v, compatible = %v", fileType, err, compatible)
		}
	}
}
