package main

import (
	"cmp"
	"math"
	"slices"

	"github.com/reveries-gallery/reveries/go/internal/query"
	"github.com/reveries-gallery/reveries/go/internal/server"
)

type faceGroup struct {
	seed      *query.Entry
	seedIndex int
	members   map[*query.Entry]int
}

func groupFaces(entries []*query.Entry) []*faceGroup {
	type candidate struct {
		entry     *query.Entry
		index     int
		face      query.Face
		area      float64
		threshold float64
	}
	var faces []candidate
	for _, entry := range entries {
		width, _ := entry.Fields["width"].(float64)
		height, _ := entry.Fields["height"].(float64)
		for index, face := range entry.Faces() {
			threshold, ok := server.FaceDistance(face.Model)
			if !ok || len(face.Vector.Data) == 0 {
				continue
			}
			faces = append(faces, candidate{
				entry: entry, index: index, face: face,
				area:      face.Width * face.Height * width * height,
				threshold: threshold,
			})
		}
	}
	slices.SortFunc(faces, func(left, right candidate) int {
		if order := cmp.Compare(right.area, left.area); order != 0 {
			return order
		}
		if order := cmp.Compare(entryID(left.entry), entryID(right.entry)); order != 0 {
			return order
		}
		return cmp.Compare(left.index, right.index)
	})
	var seeds []candidate
	for _, face := range faces {
		if face.face.Width < 0.05 {
			continue
		}
		matched := false
		for _, seed := range seeds {
			if faceDistance(face.face, seed.face) < face.threshold {
				matched = true
				break
			}
		}
		if !matched {
			seeds = append(seeds, face)
		}
	}
	var groups []*faceGroup
	for _, seed := range seeds {
		group := &faceGroup{
			seed: seed.entry, seedIndex: seed.index,
			members: map[*query.Entry]int{},
		}
		nearest := map[*query.Entry]float64{}
		for _, face := range faces {
			distance := faceDistance(face.face, seed.face)
			if distance >= seed.threshold {
				continue
			}
			best, found := nearest[face.entry]
			if !found || distance < best ||
				(distance == best && face.index < group.members[face.entry]) {
				nearest[face.entry] = distance
				group.members[face.entry] = face.index
			}
		}
		if len(group.members) >= 3 {
			groups = append(groups, group)
		}
	}
	return groups
}

func faceDistance(left, right query.Face) float64 {
	if left.Model != right.Model || len(left.Vector.Data) != len(right.Vector.Data) {
		return math.Inf(1)
	}
	var squared float64
	for index, value := range left.Vector.Data {
		difference := value - right.Vector.Data[index]
		squared += float64(difference * difference)
	}
	return math.Sqrt(squared)
}
