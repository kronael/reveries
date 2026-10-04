package query

// TransformAST rewrites a tree: rules from the root down, then optimizeRules
// from the leaves up. A rule that returns nil keeps the node as it is.
func TransformAST(
	node *Node,
	context *Context,
	rules, optimizeRules []TransformRule,
) *Node {
	return TraverseAST(node, TraverseOptions{
		Before: transformVisitor(rules, context),
		After:  transformVisitor(optimizeRules, context),
	})
}

func transformVisitor(rules []TransformRule, context *Context) func(*Node) *Node {
	return func(node *Node) *Node {
		for index := range rules {
			rule := &rules[index]
			if !rule.matches(node) {
				continue
			}
			if replacement := rule.Transform(node, context); replacement != nil {
				node = replacement
			}
		}
		return node
	}
}
