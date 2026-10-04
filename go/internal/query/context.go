package query

// Context is what a query runs with. The executor builds the one filters
// see; Text and HandleError are set in exactly two places: the server's query
// context and the executor's proxy.
type Context struct {
	Text        func(entry *Entry) (string, error)
	HandleError func(node *Node, context *Context, reason string) (bool, error)
	Plugin      map[string]any
}

// UnknownKeyError is the Go server's answer to a comparison nothing serves: a
// cmp no table row or plugin handles, or a keyValue no rule rewrites. The
// oracle matches every entry instead.
type UnknownKeyError struct {
	Key string
	Op  string
}

func (err *UnknownKeyError) Error() string {
	return "Unknown cmp mapping. key=" + err.Key + ", op=" + err.Op
}
