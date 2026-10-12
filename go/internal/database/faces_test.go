package database

import (
	"encoding/json"
	"testing"
)

func TestFaceProjectionOmitsUnmeasuredAttributes(t *testing.T) {
	var raw map[string]any
	data := `{"width":100,"height":100,"descriptorModel":"opencv/face_recognition_sface@revision","data":[{"alignedRect":{"score":0.9,"box":{"x":10,"y":20,"width":30,"height":40}},"descriptor":[0.6,0.8]}]}`
	if err := json.Unmarshal([]byte(data), &raw); err != nil {
		t.Fatal(err)
	}
	faces := normalizeFaces(raw)
	if len(faces) != 1 {
		t.Fatalf("faces=%v", faces)
	}
	for _, field := range []string{"age", "expressions"} {
		if _, exists := faces[0][field]; exists {
			t.Fatalf("unmeasured %s appears in %v", field, faces[0])
		}
	}
	if faces[0]["descriptorModel"] != "opencv/face_recognition_sface@revision" {
		t.Fatalf("descriptor identity=%v", faces[0])
	}
}
