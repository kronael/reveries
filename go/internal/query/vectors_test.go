package query

import (
	"reflect"
	"testing"
)

func TestFacesCarryTheirBox(t *testing.T) {
	entry := entryOf(t, `{"faces":[
		{"x":0.1,"y":0.2,"width":0.3,"height":0.4,
		 "descriptorModel":"opencv/face_recognition_sface@1",
		 "descriptor":[3,4]},
		{"descriptor":[3,4]},
		{"x":"0.1","y":null,"width":true,"height":[],
		 "descriptor":[3,4]}
	]}`)
	want := []Face{
		{
			Model:  "opencv/face_recognition_sface@1",
			Vector: Vector{Data: []float64{3, 4}, Norm: 5},
			X:      0.1, Y: 0.2, Width: 0.3, Height: 0.4,
		},
		{Model: "face-api", Vector: Vector{Data: []float64{3, 4}, Norm: 5}},
		{Model: "face-api", Vector: Vector{Data: []float64{3, 4}, Norm: 5}},
	}
	for name, candidate := range map[string]*Entry{
		"decoded": entry, "prepared": PrepareEntry(entry),
	} {
		t.Run(name, func(t *testing.T) {
			if got := candidate.Faces(); !reflect.DeepEqual(got, want) {
				t.Fatalf("Faces() = %#v, want %#v", got, want)
			}
		})
	}
}

func TestAnimalObjectsExcludeOnlySFaceMatchesAtTheirLocation(t *testing.T) {
	entry := entryOf(t, `{"objects":[
		{"class":"horse","x":0,"y":0,"width":0.8,"height":1},
		{"class":"person","x":0.4,"y":0,"width":0.2,"height":1}],
		"faces":[
		{"x":0.1,"y":0.1,"width":0.1,"height":0.1,"descriptorModel":"opencv/face_recognition_sface@1","descriptor":[1]},
		{"x":0.4,"y":0.1,"width":0.1,"height":0.1,"descriptorModel":"opencv/face_recognition_sface@1","descriptor":[1]},
		{"x":0.9,"y":0.1,"width":0.1,"height":0.1,"descriptorModel":"opencv/face_recognition_sface@1","descriptor":[1]},
		{"x":0.1,"y":0.1,"width":0.1,"height":0.1,"descriptor":[1]}]}`)
	for _, candidate := range []*Entry{entry, PrepareEntry(entry)} {
		faces := candidate.Faces()
		if len(faces) != 4 {
			t.Fatal("filtering changed the face indices")
		}
		for index, face := range faces {
			if (len(face.Vector.Data) > 0) != (index > 0) {
				t.Errorf("unexpected searchable face at index %d", index)
			}
		}
	}
}
