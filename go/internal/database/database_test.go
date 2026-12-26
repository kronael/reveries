package database

import "testing"

func TestDatabaseReadsEveryVersionOne(t *testing.T) {
	if databaseType != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want home-gallery/database@1.3.0", databaseType)
	}
	for fileType, compatible := range map[string]bool{
		"home-gallery/database@1.0.0": true,
		"home-gallery/database@2.0.0": false,
		"home-gallery/events@1.0":     false,
	} {
		_, err := sameDatabaseEntries([]byte(`{"type":"`+fileType+`","data":[]}`), nil)
		if (err == nil) != compatible {
			t.Errorf("%s: error = %v, compatible = %v", fileType, err, compatible)
		}
	}
}
