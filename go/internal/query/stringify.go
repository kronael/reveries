package query

import (
	"fmt"
	"strings"
)

type StringifyContext struct {
	ASTErrorHandler func(*Node, *StringifyContext) bool
}

func StringifyAST(node *Node, contexts ...*StringifyContext) string {
	context := &StringifyContext{ASTErrorHandler: func(*Node, *StringifyContext) bool { return false }}
	if len(contexts) > 0 && contexts[0] != nil {
		context = contexts[0]
	}
	if context.ASTErrorHandler == nil {
		context.ASTErrorHandler = func(*Node, *StringifyContext) bool { return false }
	}

	TraverseAST(node, TraverseOptions{After: func(current *Node) *Node {
		if current.Type == "" {
			context.ASTErrorHandler(current, context)
			return current
		}

		var data string
		switch current.Type {
		case "query":
			value := ""
			if child, ok := current.Value.(*Node); current.HasValue && ok {
				value = child.Data
			}
			separator := ""
			if current.HasValue && current.HasOrderBy {
				separator = " "
			}
			order := ""
			if current.HasOrderBy && current.OrderBy != nil {
				order = current.OrderBy.Data
			}
			data = value + separator + order
		case "terms":
			data = "terms(" + joinNodeData(current.Value, ", ") + ")"
		case "paren":
			data = "(" + childData(current.Value) + ")"
		case "not":
			data = "not(" + childData(current.Value) + ")"
		case "or":
			data = "or(" + joinNodeData(current.Value, ", ") + ")"
		case "and":
			data = "and(" + joinNodeData(current.Value, ", ") + ")"
		case "keyValue":
			data = current.Key + ":" + childData(current.Value)
		case "cmp":
			data = current.Key + " " + current.Operation + " " + childData(current.Value)
		case "cmpFn":
			data = current.Function + "(" + current.Key + ") " + current.Operation + " " + childData(current.Value)
		case "existsFn":
			data = "exists(" + current.Key + ")"
		case "inList":
			data = current.Key + " in (" + joinNodeData(current.Value, ", ") + ")"
		case "inRange":
			data = current.Key + " in [" + joinNodeData(current.Value, " : ") + "]"
		case "allIn":
			data = current.Key + " all in (" + joinNodeData(current.Value, ", ") + ")"
		case "text":
			data = "\"" + fmt.Sprint(current.Value) + "\""
		case "identifier", "comboundValue", "value":
			data = fmt.Sprint(current.Value)
		case "orderBy":
			data = "orderBy(" + childData(current.Value) + ")"
			if truthyDirection(current.Direction) {
				data += " " + fmt.Sprint(current.Direction)
			}
		case "orderKey":
			data = fmt.Sprint(current.Value)
		case "orderFn":
			data = current.Function + "(" + fmt.Sprint(current.Value) + ")"
		default:
			context.ASTErrorHandler(current, context)
		}
		current.Data = data
		current.HasData = true
		return current
	}})
	return node.Data
}

func childData(value any) string {
	child, _ := value.(*Node)
	if child == nil {
		return ""
	}
	return child.Data
}

func joinNodeData(value any, separator string) string {
	children, _ := value.([]*Node)
	data := make([]string, len(children))
	for index, child := range children {
		data[index] = child.Data
	}
	return strings.Join(data, separator)
}

func truthyDirection(value any) bool {
	switch direction := value.(type) {
	case string:
		return direction != ""
	case bool:
		return direction
	default:
		return value != nil
	}
}
