package cli

import (
	"strings"
	"testing"
)

func TestReadDataRejectsMalformedDefaultedSections(t *testing.T) {
	paths := []string{
		"storage", "database", "events", "server", "extractor",
		"pluginManager", "extractor.stream", "extractor.image",
		"extractor.video", "extractor.geoReverse", "extractor.apiServer",
	}
	for _, path := range paths {
		for _, value := range []string{`"broken"`, `[]`, `false`, `42`} {
			t.Run(path+"/"+value, func(t *testing.T) {
				parts := strings.Split(path, ".")
				raw := value
				for i := len(parts) - 1; i >= 0; i-- {
					raw = `{"` + parts[i] + `":` + raw + `}`
				}
				_, err := ReadData([]byte(raw), ConfigFormatJSON, "/base", nil)
				if err == nil || !strings.Contains(err.Error(), path) {
					t.Fatalf("ReadData(%s) error = %v, want section %s", raw, err, path)
				}
			})
		}
	}
}

func TestReadDataKeepsMissingNullAndObjectDefaults(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"server":null,"extractor":null,"pluginManager":null}`,
		`{"server":{},"extractor":{"image":null},"pluginManager":{}}`,
	} {
		config, err := ReadData([]byte(raw), ConfigFormatJSON, "/base", nil)
		if err != nil {
			t.Fatal(err)
		}
		if config["server"].(map[string]any)["port"] != float64(3000) {
			t.Fatalf("server defaults missing: %v", config["server"])
		}
	}
}
