package query

type TraverseOptions struct {
	Before func(*Node) *Node
	After  func(*Node) *Node
}

func TraverseAST(node *Node, options TraverseOptions) *Node {
	if options.Before != nil {
		if replacement := options.Before(node); replacement != nil {
			node = replacement
		}
	}

	switch value := node.Value.(type) {
	case []*Node:
		children := make([]*Node, len(value))
		for index, child := range value {
			if isAST(child) {
				children[index] = TraverseAST(child, options)
			} else {
				children[index] = child
			}
		}
		node.Value = children
	case []any:
		children := make([]any, len(value))
		for index, child := range value {
			childNode, ok := child.(*Node)
			if ok && isAST(childNode) {
				children[index] = TraverseAST(childNode, options)
			} else {
				children[index] = child
			}
		}
		node.Value = children
	case *Node:
		if isAST(value) {
			node.Value = TraverseAST(value, options)
		}
	}

	if node.Type == "query" && node.HasOrderBy && node.OrderBy != nil {
		node.OrderBy = TraverseAST(node.OrderBy, options)
	}

	if options.After != nil {
		if replacement := options.After(node); replacement != nil {
			node = replacement
		}
	}
	return node
}

func isAST(node *Node) bool {
	return node != nil && node.Type != ""
}
