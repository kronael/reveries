package main

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const (
	faceJoinScale   = 0.80
	faceMergeScale  = 0.92
	minClearness    = 0.925
	minOldFaceWidth = 0.05
	minPersonPhotos = 3
	maxNewFaces     = 200
)

type faceCluster struct {
	model   string
	sum     []float64
	squares float64
	count   int
	photos  map[string]bool
	seed    string
	changed bool
	isClear bool
}

type faceMemory struct {
	photos   map[string]*query.Entry
	faces    []*candidateFace
	waiting  []*candidateFace
	clusters []*faceCluster
}

type candidateFace struct {
	id      string
	entry   *query.Entry
	index   int
	width   float64
	area    float64
	isClear bool
	cluster *faceCluster
}

func (face *candidateFace) key() string {
	return face.id + "." + strconv.Itoa(face.index)
}

func isClearFace(face query.Face) bool {
	return face.Clearness >= minClearness ||
		face.Model == "face-api" && face.Width >= minOldFaceWidth
}

func newCluster(face query.Face, photo string) *faceCluster {
	return &faceCluster{
		model: face.Model, sum: slices.Clone(face.Vector.Data),
		squares: face.Vector.Norm * face.Vector.Norm, count: 1,
		photos: map[string]bool{photo: true}, isClear: isClearFace(face),
	}
}

func (cluster *faceCluster) add(other *faceCluster) {
	for i, value := range other.sum {
		cluster.sum[i] += value
	}
	cluster.squares += other.squares
	cluster.count += other.count
	maps.Copy(cluster.photos, other.photos)
	cluster.isClear = cluster.isClear || other.isClear
}

func (cluster *faceCluster) sharesPhoto(other *faceCluster) bool {
	small, large := cluster.photos, other.photos
	if len(small) > len(large) {
		small, large = large, small
	}
	for photo := range small {
		if large[photo] {
			return true
		}
	}
	return false
}

func (cluster *faceCluster) meanSquaredDistance(other *faceCluster) float64 {
	if cluster.model != other.model || len(cluster.sum) != len(other.sum) {
		return math.Inf(1)
	}
	var dot float64
	for i, value := range other.sum {
		dot += cluster.sum[i] * value
	}
	count, otherCount := float64(cluster.count), float64(other.count)
	return cluster.squares/count + other.squares/otherCount -
		2*dot/(count*otherCount)
}

func nearestCluster(
	clusters []*faceCluster, cluster *faceCluster, scale float64,
) (nearest *faceCluster) {
	threshold, _ := server.LookupFaceThreshold(cluster.model)
	minimum := (threshold * scale) * (threshold * scale)
	for _, other := range clusters {
		if other == cluster || other.count == 0 {
			continue
		}
		distance := cluster.meanSquaredDistance(other)
		if distance < minimum && !cluster.sharesPhoto(other) {
			nearest, minimum = other, distance
		}
	}
	return nearest
}

func isSameDescriptor(left, right query.Face) bool {
	return left.Model == right.Model &&
		slices.Equal(left.Vector.Data, right.Vector.Data)
}

// group keeps the group of every known face and adds the first new faces.
// groupWaiting adds the next ones, until memory.waiting is empty.
func (memory *faceMemory) group(entries []*query.Entry) []*faceGroup {
	memory.load(entries)
	return memory.groupWaiting()
}

func (memory *faceMemory) groupWaiting() []*faceGroup {
	count := min(len(memory.waiting), maxNewFaces)
	for _, face := range memory.waiting[:count] {
		memory.addFace(face)
	}
	memory.waiting = memory.waiting[count:]
	memory.mergeClusters()
	if len(memory.waiting) == 0 {
		for _, cluster := range memory.clusters {
			cluster.sum, cluster.photos = nil, nil
		}
		memory.clusters, memory.waiting = nil, nil
	}
	return listGroups(memory.faces)
}

func (memory *faceMemory) load(entries []*query.Entry) {
	groups := make(map[string]*faceCluster, len(memory.faces))
	for _, face := range memory.faces {
		groups[face.key()] = face.cluster
	}
	photos := memory.photos
	memory.photos = make(map[string]*query.Entry, len(entries))
	memory.faces, memory.waiting, memory.clusters = nil, nil, nil
	kept := map[*faceCluster]*faceCluster{}
	for _, entry := range entries {
		id := entryID(entry)
		memory.photos[id] = entry
		current := entry.Faces()
		old := photos[id]
		isKept := old != nil &&
			slices.EqualFunc(old.Faces(), current, isSameDescriptor)
		width, _ := entry.Fields["width"].(float64)
		height, _ := entry.Fields["height"].(float64)
		for index, face := range current {
			_, ok := server.LookupFaceThreshold(face.Model)
			if !ok || len(face.Vector.Data) == 0 {
				continue
			}
			candidate := &candidateFace{
				id: id, entry: entry, index: index, width: face.Width,
				area: face.Width * face.Height * width * height, isClear: isClearFace(face),
			}
			memory.faces = append(memory.faces, candidate)
			group := groups[candidate.key()]
			if !isKept || group == nil {
				continue
			}
			candidate.cluster = kept[group]
			if candidate.cluster == nil {
				candidate.cluster = newCluster(face, id)
				kept[group] = candidate.cluster
			} else {
				candidate.cluster.add(newCluster(face, id))
			}
			if group.seed == candidate.key() {
				candidate.cluster.seed = group.seed
			}
		}
	}
	slices.SortFunc(memory.faces, func(left, right *candidateFace) int {
		return cmp.Or(cmp.Compare(right.area, left.area),
			cmp.Compare(left.id, right.id),
			cmp.Compare(left.index, right.index))
	})
	listed := map[*faceCluster]bool{}
	for _, face := range memory.faces {
		if face.cluster == nil {
			memory.waiting = append(memory.waiting, face)
		} else if !listed[face.cluster] {
			listed[face.cluster] = true
			memory.clusters = append(memory.clusters, face.cluster)
		}
	}
}

func (memory *faceMemory) addFace(face *candidateFace) {
	single := newCluster(face.entry.Faces()[face.index], face.id)
	face.cluster = nearestCluster(memory.clusters, single, faceJoinScale)
	if face.cluster == nil {
		face.cluster = single
		memory.clusters = append(memory.clusters, single)
	} else {
		face.cluster.add(single)
	}
	face.cluster.changed = true
}

func (memory *faceMemory) mergeClusters() {
	for _, cluster := range memory.clusters {
		if !cluster.changed || cluster.count == 0 {
			continue
		}
		cluster.changed = false
		for {
			other := nearestCluster(memory.clusters, cluster, faceMergeScale)
			if other == nil {
				break
			}
			if other.count > cluster.count {
				cluster, other = other, cluster
			}
			seed := cmp.Or(cluster.seed, other.seed)
			if other.isClear && !cluster.isClear {
				seed = cmp.Or(other.seed, cluster.seed)
			}
			cluster.add(other)
			cluster.seed = seed
			other.count = 0
			for _, face := range memory.faces {
				if face.cluster == other {
					face.cluster = cluster
				}
			}
		}
	}
	memory.clusters = slices.DeleteFunc(memory.clusters, func(cluster *faceCluster) bool {
		return cluster.count == 0
	})
}

func listGroups(faces []*candidateFace) []*faceGroup {
	seeds := map[*faceCluster]*candidateFace{}
	members := map[*faceCluster]map[*query.Entry]int{}
	for _, face := range faces {
		if face.cluster == nil {
			continue
		}
		if members[face.cluster] == nil {
			members[face.cluster] = map[*query.Entry]int{}
		}
		members[face.cluster][face.entry] = face.index
		if !face.isClear && face.width < minOldFaceWidth {
			continue
		}
		seed := seeds[face.cluster]
		if seed == nil || face.cluster.seed == face.key() ||
			face.cluster.seed != seed.key() && face.isClear && !seed.isClear {
			seeds[face.cluster] = face
		}
	}
	var groups []*faceGroup
	for _, face := range faces {
		cluster := face.cluster
		if cluster == nil || seeds[cluster] != face || len(members[cluster]) < minPersonPhotos {
			continue
		}
		cluster.seed = face.key()
		groups = append(groups, &faceGroup{
			seed: face.entry, seedIndex: face.index, members: members[cluster],
			isClear: cluster.isClear,
		})
	}
	return groups
}
