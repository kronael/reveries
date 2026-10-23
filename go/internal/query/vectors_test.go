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
