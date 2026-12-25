package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const (
	faceJoinScale    = 0.80
	faceMergeScale   = 0.92
	minSeedFaceWidth = 0.05
	minPersonPhotos  = 3
	maxNewFaces      = 200
)

type faceCluster struct {
	model   string
	sum     []float64
	squares float64
	count   int
	seed    string
	changed bool
}

type faceMemory struct {
	photos  map[string]*query.Entry
	groups  map[string]*faceCluster
	waiting int
}

type candidateFace struct {
	id      string
	entry   *query.Entry
	index   int
	face    query.Face
	area    float64
	cluster *faceCluster
}

func (face *candidateFace) key() string {
	return face.id + "." + strconv.Itoa(face.index)
}

func (face *candidateFace) single() *faceCluster {
	return &faceCluster{
		model: face.face.Model, sum: face.face.Vector.Data,
		squares: face.face.Vector.Norm * face.face.Vector.Norm, count: 1,
	}
}

func (cluster *faceCluster) add(other *faceCluster) {
	for i, value := range other.sum {
		cluster.sum[i] += value
	}
	cluster.squares += other.squares
	cluster.count += other.count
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
		if distance := cluster.meanSquaredDistance(other); distance < minimum {
			nearest, minimum = other, distance
		}
	}
	return nearest
}

func isSameDescriptor(left, right query.Face) bool {
	return left.Model == right.Model &&
		slices.Equal(left.Vector.Data, right.Vector.Data)
}

// Each call adds at most maxNewFaces faces; memory.waiting counts the rest.
func (memory *faceMemory) group(entries []*query.Entry) []*faceGroup {
	faces := memory.collectFaces(entries)
	clusters := keepClusters(faces)
	clusters, memory.waiting = addFaces(clusters, faces)
	faces = slices.DeleteFunc(faces, func(face *candidateFace) bool {
		return face.cluster == nil
	})
	mergeClusters(clusters, faces)
	memory.remember(entries, faces)
	return listGroups(faces)
}

func (memory *faceMemory) collectFaces(entries []*query.Entry) []*candidateFace {
	var faces []*candidateFace
	for _, entry := range entries {
		id := entryID(entry)
		current := entry.Faces()
		old := memory.photos[id]
		isKept := old == entry || old != nil &&
			slices.EqualFunc(old.Faces(), current, isSameDescriptor)
		width, _ := entry.Fields["width"].(float64)
		height, _ := entry.Fields["height"].(float64)
		for index, face := range current {
			_, ok := server.LookupFaceThreshold(face.Model)
			if !ok || len(face.Vector.Data) == 0 {
				continue
			}
			candidate := &candidateFace{
				id: id, entry: entry, index: index, face: face,
				area: face.Width * face.Height * width * height,
			}
			if isKept {
				candidate.cluster = memory.groups[candidate.key()]
			}
			faces = append(faces, candidate)
		}
	}
	slices.SortFunc(faces, func(left, right *candidateFace) int {
		return cmp.Or(cmp.Compare(right.area, left.area),
			cmp.Compare(left.id, right.id),
			cmp.Compare(left.index, right.index))
	})
	return faces
}

func keepClusters(faces []*candidateFace) []*faceCluster {
	var clusters []*faceCluster
	copies := map[*faceCluster]*faceCluster{}
	for _, face := range faces {
		old := face.cluster
		if old == nil {
			continue
		}
		if copies[old] == nil {
			copies[old] = &faceCluster{
				model: old.model, sum: make([]float64, len(face.face.Vector.Data)),
			}
			clusters = append(clusters, copies[old])
		}
		face.cluster = copies[old]
		if old.seed == face.key() {
			face.cluster.seed = old.seed
		}
		face.cluster.add(face.single())
	}
	return clusters
}

func addFaces(clusters []*faceCluster, faces []*candidateFace) (
	all []*faceCluster, waiting int,
) {
	added := 0
	for _, face := range faces {
		if face.cluster != nil {
			continue
		}
		if added == maxNewFaces {
			waiting++
			continue
		}
		added++
		single := face.single()
		face.cluster = nearestCluster(clusters, single, faceJoinScale)
		if face.cluster == nil {
			face.cluster = &faceCluster{
				model: single.model, sum: make([]float64, len(single.sum)),
			}
			clusters = append(clusters, face.cluster)
		}
		face.cluster.add(single)
		face.cluster.changed = true
	}
	return clusters, waiting
}

func mergeClusters(clusters []*faceCluster, faces []*candidateFace) {
	for _, cluster := range clusters {
		if !cluster.changed || cluster.count == 0 {
			continue
		}
		for {
			other := nearestCluster(clusters, cluster, faceMergeScale)
			if other == nil {
				break
			}
			if other.count > cluster.count {
				cluster, other = other, cluster
			}
			cluster.add(other)
			cluster.seed = cmp.Or(cluster.seed, other.seed)
			other.count = 0
			for _, face := range faces {
				if face.cluster == other {
					face.cluster = cluster
				}
			}
		}
	}
}

func (memory *faceMemory) remember(entries []*query.Entry, faces []*candidateFace) {
	memory.photos = make(map[string]*query.Entry, len(entries))
	for _, entry := range entries {
		memory.photos[entryID(entry)] = entry
	}
	memory.groups = make(map[string]*faceCluster, len(faces))
	for _, face := range faces {
		memory.groups[face.key()] = face.cluster
		face.cluster.sum = nil
	}
}

func listGroups(faces []*candidateFace) []*faceGroup {
	seeds := map[*faceCluster]*candidateFace{}
	members := map[*faceCluster]map[*query.Entry]int{}
	for _, face := range faces {
		if members[face.cluster] == nil {
			members[face.cluster] = map[*query.Entry]int{}
		}
		index, found := members[face.cluster][face.entry]
		if !found || face.index < index {
			members[face.cluster][face.entry] = face.index
		}
		if face.face.Width >= minSeedFaceWidth &&
			(seeds[face.cluster] == nil || face.cluster.seed == face.key()) {
			seeds[face.cluster] = face
		}
	}
	var groups []*faceGroup
	for _, face := range faces {
		cluster := face.cluster
		if seeds[cluster] != face || len(members[cluster]) < minPersonPhotos {
			continue
		}
		cluster.seed = face.key()
		groups = append(groups, &faceGroup{
			seed: face.entry, seedIndex: face.index, members: members[cluster],
		})
	}
	return groups
}
