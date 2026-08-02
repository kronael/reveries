package common

import "testing"

func TestGalleryFileTypeIgnoresAdditionalVersionFields(t *testing.T) {
	t.Parallel()

	fileType := NewGalleryFileType("database@1@ignored", nil)
	if fileType.Name != "database" || fileType.String() != "database@1" {
		t.Fatalf("unexpected file type: %#v", fileType)
	}
}

func TestGalleryFileTypeValidationUsesASCIIWordCharacters(t *testing.T) {
	t.Parallel()

	if !IsGalleryFileType("data_base/a-b@01") {
		t.Fatal("valid ASCII file type was rejected")
	}
	if IsGalleryFileType("dátabase@1") {
		t.Fatal("non-ASCII word character was accepted")
	}
}
