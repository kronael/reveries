package query

import (
	"slices"
	"sort"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// TransformRule is one AST rewrite. A nil Types, Keys or Ops matches any
// node; a non-nil empty one matches none.
type TransformRule struct {
	Types      []string
	Keys       []string
	Ops        []string
	MatchValue func(value any) bool
	Transform  func(node *Node, context *Context) *Node
}

func (rule *TransformRule) matches(node *Node) bool {
	if rule.Types != nil && !slices.Contains(rule.Types, node.Type) {
		return false
	}
	if rule.Keys != nil && !(node.HasKey && slices.Contains(rule.Keys, node.Key)) {
		return false
	}
	if rule.Ops != nil &&
		!(node.HasOperation && slices.Contains(rule.Ops, node.Operation)) {
		return false
	}
	return rule.MatchValue == nil || rule.MatchValue(valueOfValue(node))
}

func valueOfValue(node *Node) any {
	child := valueNodeOf(node)
	if child == nil {
		return common.Undefined{}
	}
	return child.Value
}

func valueNodeOf(node *Node) *Node {
	child, _ := node.Value.(*Node)
	return child
}

func childrenOf(node *Node) []*Node {
	switch typed := node.Value.(type) {
	case []*Node:
		return typed
	case []any:
		children := make([]*Node, 0, len(typed))
		for _, item := range typed {
			child, _ := item.(*Node)
			children = append(children, child)
		}
		return children
	default:
		return nil
	}
}

func withKey(node *Node, key string) *Node {
	rewritten := *node
	rewritten.Key = key
	return &rewritten
}

// TransformRules rewrite a parsed query into the keys and comparisons the
// filters serve. They run in order, each on the result of the one before.
var TransformRules = []TransformRule{
	{
		Keys: aliasKeys,
		Transform: func(node *Node, _ *Context) *Node {
			return withKey(node, keyAliases[node.Key])
		},
	},
	{
		Types: []string{"inRange"},
		Keys:  rangeKeys,
		Transform: func(node *Node, _ *Context) *Node {
			bounds := childrenOf(node)
			return AndAST([]*Node{
				ComparisonAST(node.Key, ">=", boundAt(bounds, 0), node.Col),
				ComparisonAST(node.Key, "<=", boundAt(bounds, 1), node.Col),
			}, node.Col)
		},
	},
	{
		Keys: []string{"location"},
		Transform: func(node *Node, _ *Context) *Node {
			return OrAST([]*Node{
				withKey(node, "country"),
				withKey(node, "state"),
				withKey(node, "city"),
				withKey(node, "road"),
			}, node.Col)
		},
	},
	{
		Keys: []string{"geo"},
		Transform: func(node *Node, _ *Context) *Node {
			return AndAST([]*Node{
				withKey(node, "latitude"),
				withKey(node, "longitude"),
			}, node.Col)
		},
	},
	{
		Types: []string{"keyValue"},
		Keys:  keyValueKeys,
		Transform: func(node *Node, _ *Context) *Node {
			return ComparisonAST(node.Key, "=", valueNodeOf(node), node.Col)
		},
	},
	{
		Types: []string{"cmp"},
		Keys:  []string{"ratio"},
		Ops:   []string{"="},
		MatchValue: func(value any) bool {
			text, _ := value.(string)
			return slices.Contains(ratioShortcuts, text)
		},
		Transform: func(node *Node, _ *Context) *Node {
			value := valueNodeOf(node)
			text, _ := value.Value.(string)
			switch text {
			case "panorama":
				return ComparisonAST(node.Key, ">", ValueAST("2", value.Col), node.Col)
			case "landscape":
				return ComparisonAST(node.Key, ">", ValueAST("1", value.Col), node.Col)
			case "square":
				return ComparisonAST(node.Key, "=", ValueAST("1", value.Col), node.Col)
			default:
				return ComparisonAST(node.Key, "<", ValueAST("1", value.Col), node.Col)
			}
		},
	},
}

var ratioShortcuts = []string{"panorama", "landscape", "square", "portrait"}

func boundAt(bounds []*Node, index int) *Node {
	if index >= len(bounds) {
		return nil
	}
	return bounds[index]
}

// SimplifyRules shrink a tree without changing what it asks. They run from the
// leaves up.
var SimplifyRules = []TransformRule{
	{
		Types: []string{"terms"},
		Transform: func(node *Node, _ *Context) *Node {
			rewritten := *node
			rewritten.Type = "and"
			return &rewritten
		},
	},
	{
		Types: []string{"paren"},
		Transform: func(node *Node, _ *Context) *Node {
			return valueNodeOf(node)
		},
	},
	{
		Types: []string{"cmp"},
		Transform: func(node *Node, _ *Context) *Node {
			value := valueNodeOf(node)
			if value != nil && (value.Type == "comboundValue" || value.Type == "identifier") {
				rewritten := *value
				rewritten.Type = "text"
				node.Value = &rewritten
			}
			return node
		},
	},
	{
		Types: []string{"and", "or"},
		Transform: func(node *Node, _ *Context) *Node {
			kept := []*Node{}
			for _, child := range childrenOf(node) {
				if child.Type != "noop" {
					kept = append(kept, child)
				}
			}
			node.Value = kept
			return node
		},
	},
	{
		Types: []string{"and", "or"},
		Transform: func(node *Node, _ *Context) *Node {
			merged := []*Node{}
			for _, child := range childrenOf(node) {
				if child.Type == node.Type {
					merged = append(merged, childrenOf(child)...)
				} else {
					merged = append(merged, child)
				}
			}
			node.Value = merged
			return node
		},
	},
	{
		Types: []string{"and", "or"},
		Transform: func(node *Node, _ *Context) *Node {
			unique := []*Node{}
			seen := []string{}
			for _, child := range childrenOf(node) {
				id := createID(child)
				if slices.Contains(seen, id) {
					continue
				}
				seen = append(seen, id)
				unique = append(unique, child)
			}
			node.Value = unique
			return node
		},
	},
	{
		Types: []string{"and", "or"},
		Transform: func(node *Node, _ *Context) *Node {
			if children := childrenOf(node); len(children) == 1 {
				return children[0]
			}
			return node
		},
	},
	{
		Types: []string{"and", "or"},
		Transform: func(node *Node, _ *Context) *Node {
			if len(childrenOf(node)) == 0 {
				return &Node{Type: "noop", Col: node.Col}
			}
			return node
		},
	},
	{
		Types: []string{"not"},
		Transform: func(node *Node, _ *Context) *Node {
			value := valueNodeOf(node)
			if value != nil && value.Type == "not" {
				return valueNodeOf(value)
			}
			return node
		},
	},
}

func createID(node *Node) string {
	properties := map[string]string{"type": node.Type}
	if node.HasKey {
		properties["key"] = node.Key
	}
	if node.HasOperation {
		properties["op"] = node.Operation
	}
	if node.HasFunction {
		properties["fn"] = node.Function
	}
	if node.HasOrderBy {
		properties["orderBy"] = "[object Object]"
	}
	if node.HasDirection {
		if _, undefined := node.Direction.(Undefined); !undefined {
			properties["direction"] = javascriptString(node.Direction)
		}
	}

	switch value := node.Value.(type) {
	case *Node:
		if value != nil {
			properties["value"] = createID(value)
		}
	case []*Node, []any:
		ids := []string{}
		for _, child := range childrenOf(node) {
			ids = append(ids, createID(child))
		}
		if node.Type == "and" {
			sort.Slice(ids, func(left, right int) bool {
				return common.CompareUTF16(ids[left], ids[right]) < 0
			})
		}
		properties["value"] = strings.Join(ids, ",")
	default:
		if node.HasValue && common.JSTruthy(value) {
			properties["value"] = "'" + javascriptString(value) + "'"
		}
	}

	names := make([]string, 0, len(properties))
	for name := range properties {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for index, name := range names {
		parts[index] = name + ":" + properties[name]
	}
	return "{" + strings.Join(parts, ",") + "}"
}
