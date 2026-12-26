package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/query"
)

type mediaQuery struct {
	key      string
	executor *plugins.QueryExecutor
}

type mediaScore struct {
	embedding *query.Embedding
	hash      query.Vector
	face      *query.Face
	faceGroup string
	threshold float64
	scores    map[*query.Entry]float64
}

type mediaState struct {
	comparisons map[*query.Node]*mediaScore
	scores      []*mediaScore
}

func (plugin mediaQuery) Name() string   { return plugin.key }
func (plugin mediaQuery) Order() float64 { return 11 }

func (plugin mediaQuery) QueryTransformRules() []query.TransformRule {
	return []query.TransformRule{{Types: []string{"keyValue"}, Keys: []string{plugin.key},
		Transform: func(node *query.Node, context *query.Context) *query.Node {
			rewritten := semanticComparison(node, context)
			rewritten.Operation = "="
			return rewritten
		}}}
}

func (plugin mediaQuery) comparison(node *query.Node) bool {
	return node.Type == "cmp" && node.Key == plugin.key && node.Operation == "="
}

func (plugin mediaQuery) PrepareQuery(ctx context.Context, ast *query.Node, current *query.Context) error {
	state := &mediaState{comparisons: map[*query.Node]*mediaScore{}}
	// A seed written twice is looked up once.
	known := map[string]*mediaScore{}
	for _, comparison := range findAST(ast, plugin.comparison) {
		if current.Plugin["mediaSeed"] == true {
			return errors.New("similar and face seeds cannot depend on a seed query in the user filter")
		}
		value := semanticText(comparison.Value)
		if score := known[value]; score != nil {
			state.comparisons[comparison] = score
			continue
		}
		id := value
		faceIndex := 0
		if plugin.key == "face" {
			var index string
			var found bool
			id, index, found = strings.Cut(value, ".")
			parsed, err := strconv.Atoi(index)
			if !found || err != nil || parsed < 0 {
				return errors.New("invalid face seed")
			}
			faceIndex = parsed
		}
		if !IsShareID(id) {
			return fmt.Errorf("invalid %s seed id", plugin.key)
		}
		seedContext := *current
		seedContext.Plugin = map[string]any{"req": current.Plugin["req"], "mediaSeed": true}
		selected, err := plugin.executor.Execute(ctx, current.Entries, "id:"+id, &seedContext)
		if err != nil {
			return err
		}
		score := &mediaScore{scores: map[*query.Entry]float64{}}
		for _, entry := range selected.Entries {
			if plugin.key == "similar" {
				score.embedding, score.hash = entry.Embedding(), entry.SimilarityHash()
				if score.embedding != nil || len(score.hash.Data) > 0 {
					break
				}
			} else {
				score.faceGroup = FaceGroupOf(entry, faceIndex)
				faces := entry.Faces()
				if faceIndex >= len(faces) {
					continue
				}
				face := faces[faceIndex]
				threshold, ok := LookupFaceThreshold(face.Model)
				if !ok {
					return fmt.Errorf("unsupported face descriptor model %q", face.Model)
				}
				score.threshold = threshold
				if len(face.Vector.Data) == 0 {
					continue
				}
				score.face = &face
				break
			}
		}
		known[value] = score
		state.comparisons[comparison] = score
		state.scores = append(state.scores, score)
	}
	current.Plugin[plugin.key] = state
	return nil
}

func LookupFaceThreshold(model string) (float64, bool) {
	model, _, _ = strings.Cut(model, "@")
	switch model {
	case "face-api":
		return 0.55, true
	case "opencv/face_recognition_sface":
		return 1.128, true
	default:
		return 0, false
	}
}

func (plugin mediaQuery) HandleQuery(node *query.Node, current *query.Context, _ string) (bool, error) {
	state, _ := current.Plugin[plugin.key].(*mediaState)
	if plugin.comparison(node) {
		var score *mediaScore
		if state != nil {
			score = state.comparisons[node]
		}
		node.Filter = func(entry *query.Entry) (bool, error) {
			if score == nil {
				return false, nil
			}
			if plugin.key == "face" {
				return score.matchesFace(entry), nil
			}
			return score.matchesSimilar(entry), nil
		}
		return true, nil
	}
	if node.Type == "orderKey" && node.Value == plugin.key {
		node.Direction = "desc"
		if plugin.key == "face" {
			node.Direction = "asc"
		}
		node.Score = func(entry *query.Entry) any {
			best := float64(-1)
			if plugin.key == "face" {
				best = math.Inf(1)
			}
			if state != nil {
				for _, score := range state.scores {
					value, found := score.scores[entry]
					if !found {
						continue
					}
					if plugin.key == "face" {
						best = math.Min(best, value)
					} else {
						best = math.Max(best, value)
					}
				}
			}
			return best
		}
		return true, nil
	}
	return false, nil
}

func (score *mediaScore) matchesSimilar(entry *query.Entry) bool {
	stored := entry.Embedding()
	similarity := float64(-1)
	if stored != nil && score.embedding != nil && stored.Model == score.embedding.Model &&
		stored.Version == score.embedding.Version && stored.Revision == score.embedding.Revision && len(stored.Vector.Data) == len(score.embedding.Vector.Data) {
		similarity = query.CosineSimilarity(stored.Vector, score.embedding.Vector)
	} else if len(score.hash.Data) > 0 {
		similarity = query.CosineSimilarity(entry.SimilarityHash(), score.hash)
	}
	if math.IsNaN(similarity) || math.IsInf(similarity, 0) || similarity < 0.5 {
		return false
	}
	score.scores[entry] = similarity
	return true
}

func (score *mediaScore) matchesFace(entry *query.Entry) bool {
	if score.face == nil && score.faceGroup == "" {
		return false
	}
	best := math.Inf(1)
	if score.face != nil {
		for _, face := range entry.Faces() {
			best = math.Min(best, CompareFaces(face, *score.face))
		}
	}
	score.scores[entry] = best
	if score.faceGroup != "" {
		_, isMember := entry.FaceGroups[score.faceGroup]
		return isMember
	}
	return best < score.threshold
}

// FaceGroupOf is the seed of the face group that holds face index of entry,
// or empty. A face that the face service has since dropped answers with the
// group of the photo's only grouped face.
func FaceGroupOf(entry *query.Entry, index int) string {
	only := ""
	for seed, face := range entry.FaceGroups {
		if face == index {
			return seed
		}
		only = seed
	}
	if index >= len(entry.Faces()) && len(entry.FaceGroups) == 1 {
		return only
	}
	return ""
}

func CompareFaces(left, right query.Face) float64 {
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
