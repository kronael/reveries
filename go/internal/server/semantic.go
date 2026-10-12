package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

const (
	semanticCacheSize     = 32
	semanticMinSimilarity = 0.05
	semanticModel         = "siglip"
)

// SemanticQuery answers the explicit semantic: term of a query: the text is
// embedded by the inference service and an entry matches when its stored image
// embedding lies close enough, in the same embedding space. Free text is not
// rewritten into a semantic term; it stays a bag of words match.
//
// An embedding is kept for the last 32 distinct terms, keyed by the lowercased
// text, and a term being fetched is awaited by every query that needs it.
type SemanticQuery struct {
	url     string
	timeout time.Duration
	client  *http.Client

	mutex sync.Mutex
	cache map[string]*embeddingRequest
	order []string
}

type embeddingRequest struct {
	done      chan struct{}
	embedding semanticEmbedding
	err       error
}

type semanticEmbedding struct {
	Model   string
	Version string
	Data    []float64
}

type semanticScore struct {
	embedding semanticEmbedding
	scores    map[*query.Entry]float64
}

type semanticState struct {
	comparisons map[*query.Node]*semanticScore
	scores      []*semanticScore
}

// NewSemanticQuery builds the plugin for the inference service at
// apiServerURL, which is not configured when it is empty. The service has
// timeout to answer one request.
func NewSemanticQuery(apiServerURL string, timeout time.Duration) *SemanticQuery {
	return &SemanticQuery{
		url:     TextEmbedURL(apiServerURL),
		timeout: timeout,
		client:  &http.Client{},
		cache:   map[string]*embeddingRequest{},
	}
}

func (semantic *SemanticQuery) Name() string { return "semantic" }

func (semantic *SemanticQuery) Order() float64 { return 10 }

// QueryTransformRules reports the rules that order a query by similarity when
// it has a semantic term and no order, and that turn a semantic keyValue into
// the comparison the plugin handles.
func (semantic *SemanticQuery) QueryTransformRules() []query.TransformRule {
	return []query.TransformRule{
		{Types: []string{"query"}, Transform: orderBySemantic},
		{
			Types:     []string{"keyValue"},
			Keys:      []string{"semantic"},
			Transform: semanticComparison,
		},
	}
}

func orderBySemantic(node *query.Node, _ *query.Context) *query.Node {
	value, _ := node.Value.(*query.Node)
	terms := findAST(value, func(child *query.Node) bool {
		return (child.Type == "keyValue" || child.Type == "cmp") &&
			child.Key == "semantic"
	})
	if len(terms) == 0 || node.HasOrderBy && node.OrderBy != nil {
		return nil
	}

	rewritten := *node
	rewritten.HasOrderBy = true
	rewritten.OrderBy = &query.Node{
		Type: "orderBy",
		Value: &query.Node{
			Type: "orderKey", Value: "semantic", HasValue: true, Col: node.Col,
		},
		HasValue:     true,
		Direction:    "desc",
		HasDirection: true,
		Col:          node.Col,
	}
	return &rewritten
}

func semanticComparison(node *query.Node, _ *query.Context) *query.Node {
	col := node.Col
	if value, _ := node.Value.(*query.Node); value != nil {
		col = value.Col
	}

	rewritten := *node
	rewritten.Type = "cmp"
	rewritten.Operation = ":"
	rewritten.HasOperation = true
	rewritten.Value = &query.Node{
		Type: "text", Value: semanticText(node.Value), HasValue: true, Col: col,
	}
	rewritten.HasValue = true
	return &rewritten
}

// semanticText reads the text of a term: its value when that is truthy, as a
// string, and empty otherwise.
func semanticText(value any) string {
	node, _ := value.(*query.Node)
	if node == nil || !common.JSTruthy(node.Value) {
		return ""
	}
	return jsToString(node.Value)
}

func isSemanticComparison(node *query.Node) bool {
	return node.Type == "cmp" && node.Key == "semantic" && node.Operation == ":"
}

// findAST lists the nodes of a tree that satisfy matches, parents before
// children. A node whose value is a list is searched through that list only;
// the order of such a node is not searched.
func findAST(node *query.Node, matches func(*query.Node) bool) []*query.Node {
	if node == nil {
		return nil
	}
	found := []*query.Node{}
	if matches(node) {
		found = append(found, node)
	}

	switch value := node.Value.(type) {
	case []*query.Node:
		for _, child := range value {
			found = append(found, findAST(child, matches)...)
		}
		return found
	case []any:
		for _, item := range value {
			child, _ := item.(*query.Node)
			found = append(found, findAST(child, matches)...)
		}
		return found
	case *query.Node:
		found = append(found, findAST(value, matches)...)
	}
	if node.HasOrderBy {
		found = append(found, findAST(node.OrderBy, matches)...)
	}
	return found
}

// PrepareQuery embeds the text of every semantic comparison, in the order the
// query reads them, and keeps what the filter and the order need in the query
// context. A comparison with an empty text matches nothing and asks nothing.
func (semantic *SemanticQuery) PrepareQuery(
	ctx context.Context, ast *query.Node, queryContext *query.Context,
) error {
	state := &semanticState{comparisons: map[*query.Node]*semanticScore{}}
	for _, comparison := range findAST(ast, isSemanticComparison) {
		text := strings.TrimFunc(semanticText(comparison.Value), isJSWhitespace)
		if text == "" {
			state.comparisons[comparison] = nil
			continue
		}
		embedding, err := semantic.embedding(ctx, text)
		if err != nil {
			return err
		}
		score := &semanticScore{
			embedding: embedding, scores: map[*query.Entry]float64{},
		}
		state.comparisons[comparison] = score
		state.scores = append(state.scores, score)
	}
	queryContext.Plugin["semantic"] = state
	return nil
}

func (semantic *SemanticQuery) embedding(
	ctx context.Context, text string,
) (semanticEmbedding, error) {
	if semantic.url == "" {
		return semanticEmbedding{}, semanticFailure("ML API is not configured")
	}

	key := query.ToLower(text)
	request, owner := semantic.lookup(key)
	if owner {
		semantic.fetch(request, key, text)
	}
	select {
	case <-request.done:
		return request.embedding, request.err
	case <-ctx.Done():
		return semanticEmbedding{}, ctx.Err()
	}
}

// lookup finds the request for key and makes it the newest, or starts one and
// reports that the caller owns fetching it. A request evicted while in flight
// still completes for those awaiting it.
func (semantic *SemanticQuery) lookup(key string) (*embeddingRequest, bool) {
	semantic.mutex.Lock()
	defer semantic.mutex.Unlock()

	if request, cached := semantic.cache[key]; cached {
		semantic.forgetOrder(key)
		semantic.order = append(semantic.order, key)
		return request, false
	}

	request := &embeddingRequest{done: make(chan struct{})}
	semantic.cache[key] = request
	semantic.order = append(semantic.order, key)
	for len(semantic.order) > semanticCacheSize {
		delete(semantic.cache, semantic.order[0])
		semantic.order = semantic.order[1:]
	}
	return request, true
}

func (semantic *SemanticQuery) forgetOrder(key string) {
	for index, ordered := range semantic.order {
		if ordered == key {
			semantic.order = append(semantic.order[:index], semantic.order[index+1:]...)
			return
		}
	}
}

// fetch asks the service on behalf of every query awaiting request. It is not
// tied to the first query's context, so that query going away does not fail
// the others; the service's timeout bounds it.
func (semantic *SemanticQuery) fetch(request *embeddingRequest, key, text string) {
	request.embedding, request.err = semantic.post(text)
	if request.err != nil {
		semantic.mutex.Lock()
		if semantic.cache[key] == request {
			delete(semantic.cache, key)
			semantic.forgetOrder(key)
		}
		semantic.mutex.Unlock()
	}
	close(request.done)
}

func (semantic *SemanticQuery) post(text string) (semanticEmbedding, error) {
	var payload bytes.Buffer
	encoder := json.NewEncoder(&payload)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(map[string]string{"text": text}); err != nil {
		return semanticEmbedding{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), semantic.timeout)
	defer cancel()
	body := bytes.NewReader(bytes.TrimSuffix(payload.Bytes(), []byte("\n")))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, semantic.url, body)
	if err != nil {
		return semanticEmbedding{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := semantic.client.Do(request)
	if err != nil {
		return semanticEmbedding{}, err
	}
	defer response.Body.Close()

	// an unreadable body is an empty one, as the service's answer is judged
	// by its status and by what it parses to
	data, _ := io.ReadAll(response.Body)
	var parsed any
	if err := json.Unmarshal(data, &parsed); err != nil {
		parsed = nil
	}
	answer, _ := parsed.(map[string]any)

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return semanticEmbedding{}, semanticFailure(
			failureMessage(answer, response.StatusCode),
		)
	}
	version, isString := answer["version"].(string)
	vector, isVector := vectorOf(answer["data"])
	if !common.JSLooseEqual(answer["model"], semanticModel) || !isString || !isVector {
		return semanticEmbedding{}, semanticFailure("invalid ML API response")
	}
	return semanticEmbedding{Model: semanticModel, Version: version, Data: vector}, nil
}

func semanticFailure(detail string) error {
	return errors.New("Semantic search failed: " + detail)
}

func failureMessage(body map[string]any, status int) string {
	if detail, ok := body["error"].(map[string]any); ok {
		if message := detail["message"]; common.JSTruthy(message) {
			return jsToString(message)
		}
	}
	return "HTTP " + strconv.Itoa(status)
}

func vectorOf(value any) ([]float64, bool) {
	var vector []float64
	switch typed := value.(type) {
	case []float64:
		vector = typed
	case []any:
		vector = make([]float64, len(typed))
		for index, item := range typed {
			number, ok := item.(float64)
			if !ok {
				return nil, false
			}
			vector[index] = number
		}
	default:
		return nil, false
	}
	if len(vector) == 0 {
		return nil, false
	}
	for _, number := range vector {
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return nil, false
		}
	}
	return vector, true
}

// HandleQuery claims the semantic comparison, which matches by similarity, and
// the semantic order key, which scores an entry by its best similarity.
func (semantic *SemanticQuery) HandleQuery(
	node *query.Node, queryContext *query.Context, _ string,
) (bool, error) {
	state, _ := queryContext.Plugin["semantic"].(*semanticState)
	switch {
	case isSemanticComparison(node):
		var score *semanticScore
		if state != nil {
			score = state.comparisons[node]
		}
		node.Filter = func(entry *query.Entry) (bool, error) {
			if score == nil {
				return false, nil
			}
			return score.matches(entry)
		}
		return true, nil
	case node.Type == "orderKey" && node.Value == "semantic":
		var scores []*semanticScore
		if state != nil {
			scores = state.scores
		}
		node.Score = func(entry *query.Entry) any {
			best := float64(-1)
			for _, score := range scores {
				similarity, scored := score.scores[entry]
				if !scored {
					similarity = -1
				}
				best = math.Max(best, similarity)
			}
			return best
		}
		node.Direction = "desc"
		return true, nil
	}
	return false, nil
}

type storedEmbedding struct {
	model      any
	version    string
	dimensions any
	data       []float64
}

func (score *semanticScore) matches(entry *query.Entry) (bool, error) {
	stored, ok := storedEmbeddingOf(entry)
	if !ok {
		return false, nil
	}
	if !stored.sameSpace(score.embedding) {
		return false, semanticFailure(fmt.Sprintf(
			"entry %v stores embedding %v %s with %v dimensions, "+
				"the query embedding is %s %s with %d dimensions",
			entry.Fields["id"], stored.model, stored.version, stored.dimensions,
			score.embedding.Model, score.embedding.Version, len(score.embedding.Data),
		))
	}
	similarity := cosineSimilarity(stored.data, score.embedding.Data)
	score.scores[entry] = similarity
	return similarity >= semanticMinSimilarity, nil
}

func storedEmbeddingOf(entry *query.Entry) (storedEmbedding, bool) {
	fields, ok := entry.Fields["semanticEmbedding"].(map[string]any)
	if !ok {
		return storedEmbedding{}, false
	}
	version, isString := fields["version"].(string)
	data, isVector := vectorOf(fields["data"])
	valid := common.JSLooseEqual(fields["schema"], float64(1)) &&
		common.JSLooseEqual(fields["model"], semanticModel) &&
		isString &&
		common.JSLooseEqual(fields["encoding"], "float32") &&
		isVector &&
		common.JSLooseEqual(fields["dimensions"], float64(len(data)))
	if !valid {
		return storedEmbedding{}, false
	}
	return storedEmbedding{
		model: fields["model"], version: version,
		dimensions: fields["dimensions"], data: data,
	}, true
}

func (stored storedEmbedding) sameSpace(query semanticEmbedding) bool {
	return common.JSLooseEqual(stored.model, query.Model) &&
		stored.version == query.Version &&
		common.JSLooseEqual(stored.dimensions, float64(len(query.Data)))
}

// cosineSimilarity accumulates in index order with every product rounded to a
// float64 before it is added, so that a fused multiply-add cannot change the
// stored score.
func cosineSimilarity(left, right []float64) float64 {
	var dot, leftMagnitude, rightMagnitude float64
	for index := range left {
		dot += float64(left[index] * right[index])
		leftMagnitude += float64(left[index] * left[index])
		rightMagnitude += float64(right[index] * right[index])
	}
	denominator := math.Sqrt(leftMagnitude) * math.Sqrt(rightMagnitude)
	if denominator == 0 || math.IsNaN(denominator) {
		return -1
	}
	return dot / denominator
}
