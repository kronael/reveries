package query

import (
	"math"
	"strings"
)

type Vector struct {
	Data []float64
	Norm float64
}

type Embedding struct {
	Model    string
	Version  string
	Revision string
	Vector   Vector
	Semantic bool
}

type Face struct {
	Model     string
	Vector    Vector
	X         float64
	Y         float64
	Width     float64
	Height    float64
	Clearness float64
}

func ParseVector(value any) (Vector, bool) {
	var data []float64
	switch typed := value.(type) {
	case []float64:
		data = typed
	case []any:
		data = make([]float64, len(typed))
		for index, item := range typed {
			number, ok := item.(float64)
			if !ok {
				return Vector{}, false
			}
			data[index] = number
		}
	default:
		return Vector{}, false
	}
	if len(data) == 0 {
		return Vector{}, false
	}
	var squared float64
	for _, number := range data {
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return Vector{}, false
		}
		squared += float64(number * number)
	}
	return Vector{Data: data, Norm: math.Sqrt(squared)}, true
}

// Each product rounds to float64 before addition, so fused multiply-add cannot
// change scores at a threshold.
func CosineSimilarity(left, right Vector) float64 {
	if len(left.Data) != len(right.Data) {
		return -1
	}
	denominator := left.Norm * right.Norm
	if denominator == 0 || math.IsNaN(denominator) {
		return -1
	}
	var dot float64
	for index, number := range left.Data {
		dot += float64(number * right.Data[index])
	}
	return dot / denominator
}

func (entry *Entry) Embedding() *Embedding {
	if entry.metadata != nil {
		return entry.metadata.embedding
	}
	return embeddingOf(entry.Fields)
}

func embeddingOf(fields map[string]any) *Embedding {
	value, ok := fields["semanticEmbedding"].(map[string]any)
	if !ok {
		return nil
	}
	version, versionOK := value["version"].(string)
	revision, revisionOK := value["revision"].(string)
	if value["revision"] != nil && !revisionOK {
		return nil
	}
	vector, vectorOK := ParseVector(value["data"])
	if value["model"] != "siglip" || !versionOK || !vectorOK ||
		value["dimensions"] != float64(len(vector.Data)) {
		return nil
	}
	return &Embedding{Model: "siglip", Version: version, Revision: revision, Vector: vector,
		Semantic: (value["schema"] == float64(1) || value["schema"] == "1") && value["encoding"] == "float32"}
}

func (entry *Entry) Faces() []Face {
	if entry.metadata != nil {
		return entry.metadata.faces
	}
	return facesOf(entry.Fields)
}

func facesOf(fields map[string]any) []Face {
	values, _ := fields["faces"].([]any)
	objects, _ := fields["objects"].([]any)
	faces := make([]Face, len(values))
	for index, raw := range values {
		value, _ := raw.(map[string]any)
		model, _ := value["descriptorModel"].(string)
		if model == "" {
			model = "face-api"
		}
		vector, _ := ParseVector(value["descriptor"])
		x, xOK := value["x"].(float64)
		y, yOK := value["y"].(float64)
		width, _ := value["width"].(float64)
		height, _ := value["height"].(float64)
		clearness, _ := value["clearness"].(float64)
		baseModel, _, _ := strings.Cut(model, "@")
		if baseModel == "opencv/face_recognition_sface" && xOK && yOK && width > 0 && height > 0 &&
			animalAt(objects, x+width/2, y+height/2) {
			vector = Vector{}
		}
		faces[index] = Face{
			Model: model, Vector: vector,
			X: x, Y: y, Width: width, Height: height, Clearness: clearness,
		}
	}
	return faces
}

// A person box takes precedence when a rider overlaps an animal.
func animalAt(objects []any, x, y float64) bool {
	animal := false
	for _, raw := range objects {
		object, _ := raw.(map[string]any)
		left, xOK := object["x"].(float64)
		top, yOK := object["y"].(float64)
		width, _ := object["width"].(float64)
		height, _ := object["height"].(float64)
		if !xOK || !yOK || width <= 0 || height <= 0 ||
			x < left || x > left+width || y < top || y > top+height {
			continue
		}
		switch object["class"] {
		case "person":
			return false
		case "bird", "cat", "dog", "horse", "sheep", "cow", "elephant", "bear", "zebra", "giraffe":
			animal = true
		}
	}
	return animal
}

func (entry *Entry) SimilarityHash() Vector {
	if entry.metadata != nil {
		return entry.metadata.hash
	}
	return hashOf(entry.Fields)
}

func hashOf(fields map[string]any) Vector {
	hash, _ := fields["similarityHash"].(string)
	data := make([]float64, 0, len(hash)*3)
	for _, character := range hash {
		value := strings.IndexRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", character)
		if value < 0 {
			value = 0
		}
		for range 3 {
			part := float64(value & 3)
			data = append(data, part*part/9)
			value >>= 2
		}
	}
	vector, _ := ParseVector(data)
	return vector
}
