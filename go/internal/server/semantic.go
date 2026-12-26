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

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/query"
)

const (
	semanticCacheSize     = 32
	semanticMinSimilarity = 0.05
	semanticModel         = "siglip"

	// wordsEmbedWait is how long a search waits for the embedding of its words
	// before it answers by text alone.
	wordsEmbedWait = 5 * time.Second

	// Each picture condition compares a vector of every photo and keeps what
	// it found, so one query has few of them.
	maxPictureConditions = 32

	descriptionsUnavailable = "Description search is unavailable. " +
		"These results match only names, tags, folders, places, dates and text in photos."
)

// SemanticQuery answers the explicit semantic: term of a query: the text is
// embedded by the inference service and an entry matches when its stored image
// embedding lies close enough, in the same embedding space. Free text is not
// rewritten into a semantic term; it stays a bag of words match. The search
// route's words term also matches by similarity, and keeps answering by text
// alone when no embedding can be had.
//
// An embedding is kept for the last 32 distinct terms, keyed by the lowercased
// text, and a term being fetched is awaited by every query that needs it.
type SemanticQuery struct {
	url     string
	timeout time.Duration
	client  *http.Client
	logf    func(string, ...any)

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
	Model    string
	Version  string
	Revision string
	Data     []float64
	vector   query.Vector
}

// semanticState holds what the terms of one query share: the best likeness of
// each entry to any of them, the entries their words name, and the words of the
// entry read last.
type semanticState struct {
	comparisons map[*query.Node]*semanticEmbedding
	best        map[*query.Entry]float64
	named       map[*query.Entry]bool
	read        *query.Entry
	words       string
}

// NewSemanticQuery builds the plugin for the inference service at
// apiServerURL, which is not configured when it is empty. The service has
// timeout to answer one request, 30 seconds when that is zero or less.
func NewSemanticQuery(apiServerURL string, timeout time.Duration) *SemanticQuery {
	return &SemanticQuery{
		url:     TextEmbedURL(apiServerURL),
		timeout: apiServerTimeout(timeout),
		client:  common.LocalInferenceClient(0),
		cache:   map[string]*embeddingRequest{},
		logf:    func(string, ...any) {},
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
	terms := findAST(value, isSemanticTerm)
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

func isSemanticTerm(node *query.Node) bool {
	return (node.Type == "keyValue" || node.Type == "cmp") && node.Key == "semantic"
}

func isSemanticComparison(node *query.Node) bool {
	return node.Type == "cmp" && node.Key == "semantic" && node.Operation == ":"
}

func isWordsComparison(node *query.Node) bool {
	return node.Type == "cmp" && node.Key == wordsKey && node.Operation == ":"
}

// comparesPictures reports a condition that compares pictures. A word does so
// only where an inference service is configured.
func (semantic *SemanticQuery) comparesPictures(node *query.Node) bool {
	if node.Type != "cmp" {
		return false
	}
	switch node.Key {
	case "semantic", "similar", "face":
		return true
	}
	return node.Key == wordsKey && semantic.url != ""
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
	if len(findAST(ast, semantic.comparesPictures)) > maxPictureConditions {
		return &query.ParseError{Message: "the query has more than 32 picture conditions"}
	}
	state := &semanticState{
		comparisons: map[*query.Node]*semanticEmbedding{},
		best:        map[*query.Entry]float64{}, named: map[*query.Entry]bool{},
	}
	for _, comparison := range findAST(ast, isWordsComparison) {
		text := strings.TrimSpace(semanticText(comparison.Value))
		if text == "" {
			continue
		}
		waiting, cancel := context.WithTimeout(ctx, wordsEmbedWait)
		embedding, err := semantic.embedding(waiting, text)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			semantic.logf("Search answered by text alone: %s", err)
			queryContext.Plugin["notice"] = descriptionsUnavailable
			continue
		}
		state.comparisons[comparison] = &embedding
	}
	for _, comparison := range findAST(ast, isSemanticComparison) {
		text := strings.TrimSpace(semanticText(comparison.Value))
		if text == "" {
			continue
		}
		embedding, err := semantic.embedding(ctx, text)
		if err != nil {
			return err
		}
		state.comparisons[comparison] = &embedding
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
		go semantic.fetch(request, key, text)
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
	revision, revisionOK := answer["revision"].(string)
	vector, isVector := query.ParseVector(answer["data"])
	if answer["model"] != semanticModel || !isString || !isVector || answer["revision"] != nil && !revisionOK {
		return semanticEmbedding{}, semanticFailure("invalid ML API response")
	}
	return semanticEmbedding{Model: semanticModel, Version: version, Revision: revision, Data: vector.Data, vector: vector}, nil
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

// HandleQuery claims the semantic comparison, which matches by similarity, and
// the semantic order key, which scores an entry by its best similarity.
func (semantic *SemanticQuery) HandleQuery(
	node *query.Node, queryContext *query.Context, _ string,
) (bool, error) {
	state, _ := queryContext.Plugin["semantic"].(*semanticState)
	switch {
	case isWordsComparison(node):
		var embedding *semanticEmbedding
		if state != nil {
			embedding = state.comparisons[node]
		}
		words := needles(semanticText(node.Value))
		node.Filter = func(entry *query.Entry) (bool, error) {
			have, err := state.wordsOf(queryContext, entry)
			if err != nil {
				return false, err
			}
			named := hasWords(words, have, entryDate(entry))
			if named && state != nil {
				state.named[entry] = true
			}
			if embedding == nil {
				return named, nil
			}
			pictured, err := state.matches(embedding, entry)
			if err != nil {
				queryContext.Plugin["notice"] = descriptionsUnavailable
			}
			return named || pictured, nil
		}
		return true, nil
	case node.Type == "orderKey" && node.Value == "relevance" && state != nil:
		node.Sort = sortRelevance(state)
		return true, nil
	case isSemanticComparison(node):
		var embedding *semanticEmbedding
		if state != nil {
			embedding = state.comparisons[node]
		}
		node.Filter = func(entry *query.Entry) (bool, error) {
			if embedding == nil {
				return false, nil
			}
			return state.matches(embedding, entry)
		}
		return true, nil
	case node.Type == "orderKey" && node.Value == "semantic":
		node.Score = func(entry *query.Entry) any {
			if state != nil {
				if best, scored := state.best[entry]; scored {
					return math.Max(-1, best)
				}
			}
			return float64(-1)
		}
		node.Direction = "desc"
		return true, nil
	}
	return false, nil
}

// wordsOf is the words of an entry's text, each between spaces. A state is
// absent where nothing prepared the query.
func (state *semanticState) wordsOf(queryContext *query.Context, entry *query.Entry) (string, error) {
	if state != nil && state.read == entry {
		return state.words, nil
	}
	text, err := queryContext.Text(entry)
	if err != nil {
		return "", err
	}
	words := " " + strings.Join(query.TextWords(text+entry.RecognizedText()), " ") + " "
	if state != nil {
		state.read, state.words = entry, words
	}
	return words, nil
}

// matches reports whether the picture of an entry is like embedding, and keeps
// the entry's best likeness.
func (state *semanticState) matches(embedding *semanticEmbedding, entry *query.Entry) (bool, error) {
	stored := entry.Embedding()
	if stored == nil || !stored.Semantic {
		return false, nil
	}
	if stored.Revision != embedding.Revision {
		return false, semanticFailure(fmt.Sprintf("entry %v stores embedding revision %q, the query revision is %q",
			entry.Fields["id"], stored.Revision, embedding.Revision))
	}
	if stored.Model != embedding.Model || stored.Version != embedding.Version ||
		len(stored.Vector.Data) != len(embedding.Data) {
		return false, semanticFailure(fmt.Sprintf(
			"entry %v stores embedding %v %s with %v dimensions, "+
				"the query embedding is %s %s with %d dimensions",
			entry.Fields["id"], stored.Model, stored.Version, len(stored.Vector.Data),
			embedding.Model, embedding.Version, len(embedding.Data),
		))
	}
	similarity := query.CosineSimilarity(stored.Vector, embedding.vector)
	if best, scored := state.best[entry]; scored {
		state.best[entry] = max(best, similarity)
	} else {
		state.best[entry] = similarity
	}
	return similarity >= semanticMinSimilarity, nil
}
