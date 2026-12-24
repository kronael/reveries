package extractor

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripVideoMetadataRemovesTheLocation(t *testing.T) {
	for _, name := range []string{"clip.mp4", "clip.webm", "clip.mkv"} {
		t.Run(name, func(t *testing.T) { stripsVideo(t, filepath.Join(t.TempDir(), name)) })
	}
}

func stripsVideo(t *testing.T, video string) {
	t.Helper()
	output, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=d=1:s=64x64",
		"-metadata", "location=+50.0755+014.4378/", "-metadata", "title=secret", video).CombinedOutput()
	if err != nil {
		t.Fatalf("make a video: %v %s", err, output)
	}
	tags := func() string {
		output, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags:format=format_name:stream=width", video).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(output)
	}
	if before := tags(); !strings.Contains(before, "50.07") || !strings.Contains(before, "secret") {
		t.Fatalf("the fixture has no location: %s", before)
	}
	format := map[string]string{".mp4": "mp4", ".webm": "webm", ".mkv": "matroska"}[filepath.Ext(video)]
	for range 2 {
		if err := StripVideoMetadata(t.Context(), video); err != nil {
			t.Fatal(err)
		}
	}
	if after := tags(); strings.Contains(after, "50.07") || strings.Contains(after, "secret") || !strings.Contains(after, "width=64") || !strings.Contains(after, format) {
		t.Errorf("stripped video: %s", after)
	}
}
