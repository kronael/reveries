package query

// CloneAST copies a tree so a query can rewrite it without touching the
// original. Parse hands every empty query the same tree, so a caller that
// rewrites its result clones it first.
func CloneAST(node *Node) *Node {
	if node == nil {
		return nil
	}
	clone := *node
	clone.Value = cloneValue(node.Value)
	clone.OrderBy = CloneAST(node.OrderBy)
	clone.Filter = nil
	clone.Score = nil
	clone.Sort = nil
	return &clone
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case *Node:
		return CloneAST(typed)
	case []*Node:
		children := make([]*Node, len(typed))
		for index, child := range typed {
			children[index] = CloneAST(child)
		}
		return children
	case []any:
		children := make([]any, len(typed))
		for index, child := range typed {
			children[index] = cloneValue(child)
		}
		return children
	default:
		return value
	}
}
