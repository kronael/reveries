package extractor

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripVideoMetadataRemovesTheLocation(t *testing.T) {
	video := filepath.Join(t.TempDir(), "clip.mp4")
	output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=1:s=64x64",
		"-metadata", "location=+50.0755+014.4378/", "-metadata", "title=secret", video).CombinedOutput()
	if err != nil {
		t.Fatalf("make a video: %v %s", err, output)
	}
	tags := func() string {
		output, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags:stream=nb_frames", video).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(output)
	}
	if before := tags(); !strings.Contains(before, "50.07") || !strings.Contains(before, "secret") {
		t.Fatalf("the fixture has no location: %s", before)
	}
	for range 2 {
		if err := StripVideoMetadata(t.Context(), video); err != nil {
			t.Fatal(err)
		}
	}
	if after := tags(); strings.Contains(after, "50.07") || strings.Contains(after, "secret") || !strings.Contains(after, "nb_frames=25") {
		t.Errorf("stripped video: %s", after)
	}
}
