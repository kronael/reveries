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

// Only a large enough face that looks at the camera has a clearness.
func TestFaceClearness(t *testing.T) {
	// Eyes 20 apart in a picture 1000 long, the nose in the middle.
	points := func(eyes, nose float64) map[string]any {
		var values []any
		for _, point := range [][2]float64{{0, 0}, {eyes, 0}, {eyes/2 + nose, 10},
			{2, 20}, {18, 20}} {
			values = append(values, map[string]any{"x": point[0], "y": point[1]})
		}
		return map[string]any{"refPointsForAlignment": values}
	}
	for _, test := range []struct {
		name      string
		landmarks map[string]any
		want      float64
	}{
		{"frontal", points(20, 0), 0.93},
		{"eyes at 1.5% of the longer side", points(15, 0), 0.93},
		{"small", points(14.9, 0), 0},
		{"nose 0.7 of the way to an eye", points(20, 7), 0.93},
		{"turned", points(20, -7.1), 0},
		{"no points", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			face := map[string]any{"landmarks": test.landmarks}
			if got := faceClearness(face, 0.93, 1000); got != test.want {
				t.Fatalf("clearness = %v, want %v", got, test.want)
			}
		})
	}
}
