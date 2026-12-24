package plugins

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/query"
)

// QueryPlugin is a registered query extension. A zero Order sorts as one, so
// an unordered plugin sorts with the defaults. What else a plugin does it
// declares by implementing the optional interfaces below.
type QueryPlugin interface {
	Name() string
	Order() float64
}

// QueryTexter adds text to what a bare word in a query is matched against.
type QueryTexter interface {
	QueryText(entry *query.Entry) string
}

// QueryTransformer adds rewrite rules that run after the built in ones.
type QueryTransformer interface {
	QueryTransformRules() []query.TransformRule
}

// QueryPreparer reads the transformed query before its filter is built, to
// fetch whatever the filter needs.
type QueryPreparer interface {
	PrepareQuery(ctx context.Context, ast *query.Node, queryContext *query.Context) error
}

// QueryHandler claims a query error before the context's own handler sees
// it. It may set the node's Filter or Score as it claims.
type QueryHandler interface {
	HandleQuery(node *query.Node, queryContext *query.Context, reason string) (bool, error)
}

func pluginOrder(plugin QueryPlugin) float64 {
	if plugin.Order() == 0 {
		return 1
	}
	return plugin.Order()
}

// QueryExecutor runs a query through the parse, transform, prepare, filter and
// sort phases, composing the behaviour of every registered plugin.
type QueryExecutor struct {
	plugins []QueryPlugin
}

// NewQueryExecutor starts with no plugins.
func NewQueryExecutor() *QueryExecutor {
	return &QueryExecutor{}
}

// AddRegistry resolves and adds every executable compiled query extension.
func (executor *QueryExecutor) AddRegistry(registry *ExtensionRegistry) error {
	if registry == nil {
		return nil
	}
	values, err := registry.QueryPlugins()
	if err != nil {
		return err
	}
	executor.AddQueryPlugins(values)
	return nil
}

// AddQueryPlugins uses registration order to break ties.
func (executor *QueryExecutor) AddQueryPlugins(plugins []QueryPlugin) {
	executor.plugins = append(executor.plugins, plugins...)
	sort.SliceStable(executor.plugins, func(left, right int) bool {
		return pluginOrder(executor.plugins[left]) < pluginOrder(executor.plugins[right])
	})
}

// Plugins reports the registered plugins in their sorted order.
func (executor *QueryExecutor) Plugins() []QueryPlugin {
	return executor.plugins
}

// TransformRules reports the built in rules followed by every plugin's rules
// in plugin order.
func (executor *QueryExecutor) TransformRules() []query.TransformRule {
	rules := append([]query.TransformRule{}, query.TransformRules...)
	for _, plugin := range executor.plugins {
		if transformer, ok := plugin.(QueryTransformer); ok {
			rules = append(rules, transformer.QueryTransformRules()...)
		}
	}
	return rules
}

// ComposeText renders the searchable text of an entry: the base text followed
// by every plugin's contribution, separated by spaces.
//
// The separator is added even when no plugin contributes, so the result of a
// bare executor ends with a space.
func (executor *QueryExecutor) ComposeText(base string, entry *query.Entry) string {
	texts := []string{}
	for _, plugin := range executor.plugins {
		if texter, ok := plugin.(QueryTexter); ok {
			texts = append(texts, texter.QueryText(entry))
		}
	}
	return base + " " + strings.Join(texts, " ")
}

func (executor *QueryExecutor) claim(
	node *query.Node, queryContext *query.Context, reason string,
) (bool, error) {
	for _, plugin := range executor.plugins {
		handler, ok := plugin.(QueryHandler)
		if !ok {
			continue
		}
		claimed, err := handler.HandleQuery(node, queryContext, reason)
		if err != nil || claimed {
			return claimed, err
		}
	}
	return false, nil
}

// HandleQueryError asks each plugin handler in order whether it claims the
// error, then the handler of queryContext. An error from a handler is
// returned as it is.
func (executor *QueryExecutor) HandleQueryError(
	node *query.Node, queryContext *query.Context, reason string,
) (bool, error) {
	claimed, err := executor.claim(node, queryContext, reason)
	if err != nil || claimed {
		return claimed, err
	}
	return queryContext.HandleError(node, queryContext, reason)
}

// Preparers reports the plugins that prepare a query, in plugin order.
func (executor *QueryExecutor) Preparers() []QueryPreparer {
	preparers := []QueryPreparer{}
	for _, plugin := range executor.plugins {
		if preparer, ok := plugin.(QueryPreparer); ok {
			preparers = append(preparers, preparer)
		}
	}
	return preparers
}

// QueryResult is what a query selected, and how it read the query.
type QueryResult struct {
	Entries     []*query.Entry
	QueryAST    *query.Node
	Stringified string
	// Notice says what a query could not do, for the person who asked.
	Notice string
}

// QueryError is a failed query phase. Message is what the Node executor's
// Error carries; Cause is for logs and is not part of the message.
type QueryError struct {
	Message string
	Cause   error
}

func (err *QueryError) Error() string {
	return err.Message
}

func (err *QueryError) Unwrap() error {
	return err.Cause
}

// ParseSearch reads what a person types. It is plain words unless it holds an
// operator, so punctuation and a dangling "or" are no syntax error.
func ParseSearch(text string) (*query.Node, error) {
	parsed, err := query.Parse(text)
	if err == nil || strings.ContainsAny(text, ":=<>~") || strings.IndexFunc(text, isWordRune) < 0 {
		return parsed, err
	}
	words, order := text, ""
	if start := strings.LastIndex(text, " order by "); start >= 0 {
		words, order = text[:start], text[start:]
	}
	ordered, err := query.Parse(order)
	if err != nil {
		return nil, err
	}
	parsed = &query.Node{Type: "query", HasValue: true, HasOrderBy: ordered.HasOrderBy,
		Value: &query.Node{Type: "text", Value: words, HasValue: true}}
	if ordered.HasOrderBy {
		parsed.OrderBy = query.CloneAST(ordered.OrderBy)
		parsed.OrderBy.Offset += len(utf16.Encode([]rune(words)))
	}
	return parsed, nil
}

func isWordRune(letter rune) bool { return unicode.IsLetter(letter) || unicode.IsDigit(letter) }

// Execute selects the entries that satisfy text, in the order text asks for.
// entries is not modified.
//
// A comparison or expression nothing serves ends the query with the
// *query.UnknownKeyError or *query.UnservedExpressionError that
// queryContext.HandleError returned for it; every other failure is a
// *QueryError.
func (executor *QueryExecutor) Execute(
	ctx context.Context,
	entries []*query.Entry,
	text string,
	queryContext *query.Context,
) (*QueryResult, error) {
	parse := query.Parse
	if queryContext.Plugin["search"] == true {
		parse = ParseSearch
	}
	parsed, err := parse(text)
	if err != nil {
		return nil, &QueryError{
			Message: "Failed to parse query '" + text + "': " + common.JSError(err),
			Cause:   err,
		}
	}
	ast := query.CloneAST(parsed)

	proxy := &query.Context{
		Entries: entries,
		Plugin:  queryContext.Plugin,
		Text: func(entry *query.Entry) (string, error) {
			base, err := queryContext.Text(entry)
			if err != nil {
				return "", err
			}
			return executor.ComposeText(base, entry), nil
		},
		HandleError: func(
			node *query.Node, current *query.Context, reason string,
		) (bool, error) {
			claimed, err := executor.claim(node, current, reason)
			if err != nil || claimed {
				return claimed, err
			}
			return queryContext.HandleError(node, current, reason)
		},
	}

	ast = query.TransformAST(ast, proxy, executor.TransformRules(), query.SimplifyRules)
	stringified, _ := query.StringifyAST(ast).(string)

	for _, preparer := range executor.Preparers() {
		if err := preparer.PrepareQuery(ctx, ast, proxy); err != nil {
			return nil, &QueryError{Message: "Failed to prepare query", Cause: err}
		}
	}

	if err := query.Assemble(ast, proxy); err != nil {
		var unknown *query.UnknownKeyError
		var unserved *query.UnservedExpressionError
		if errors.As(err, &unknown) || errors.As(err, &unserved) {
			return nil, err
		}
		return nil, &QueryError{
			Message: "Failed to create query filter and sort function",
			Cause:   err,
		}
	}

	filtered := make([]*query.Entry, 0, len(entries))
	for _, entry := range entries {
		matched, err := ast.Filter(entry)
		if err != nil {
			return nil, &QueryError{
				Message: "Failed to filter entries by queryFilter",
				Cause:   err,
			}
		}
		if matched {
			filtered = append(filtered, entry)
		}
	}

	sorted, err := ast.Sort(filtered)
	if err != nil {
		return nil, &QueryError{
			Message: "Failed to sort filtered entries by querySort",
			Cause:   err,
		}
	}
	notice, _ := queryContext.Plugin["notice"].(string)
	return &QueryResult{Entries: sorted, QueryAST: ast, Stringified: stringified, Notice: notice}, nil
}
