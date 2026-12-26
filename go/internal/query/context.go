package query

// Context is what a query runs with. The executor builds the one filters
// see; Text and HandleError are set in exactly two places: the server's query
// context and the executor's proxy.
type Context struct {
	Entries     []*Entry
	Text        func(entry *Entry) (string, error)
	HandleError func(node *Node, context *Context, reason string) (bool, error)
	Plugin      map[string]any

	lowered lowerCache
}

// lowerCache is the one cache of a query, which all its comparisons share.
func (context *Context) lowerCache() lowerCache {
	if context.lowered == nil {
		context.lowered = lowerCache{}
	}
	return context.lowered
}

// UnknownKeyError reports a comparison nothing serves: a cmp no table row or
// plugin handles, or a keyValue no rule rewrites.
type UnknownKeyError struct {
	Key string
	Op  string
}

func (err *UnknownKeyError) Error() string {
	return "Unknown cmp mapping. key=" + err.Key + ", op=" + err.Op
}

// UnservedExpressionError reports a list, exists, count or other expression
// nothing serves. Reason is empty for a node type the query package does not
// assemble.
type UnservedExpressionError struct {
	Type   string
	Reason string
}

func (err *UnservedExpressionError) Error() string {
	if err.Reason == "" {
		return "Unknown " + err.Type + " expression"
	}
	return err.Reason
}
