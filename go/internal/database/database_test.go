package database

import "testing"

func TestDatabaseFileTypeReadsFromVersionOne(t *testing.T) {
	fileType := DatabaseFileType()
	if got := fileType.String(); got != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want home-gallery/database@1.3.0", got)
	}
	if got := fileType.MinSemVer.String(); got != "1.0.0" {
		t.Errorf("min version = %q, want 1.0.0", got)
	}
}
