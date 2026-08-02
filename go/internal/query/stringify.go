package query

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

type StringifyContext struct {
	ASTErrorHandler func(*Node, *StringifyContext) bool
}

func StringifyAST(node *Node, contexts ...*StringifyContext) any {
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
				value = nodeData(child)
			}
			separator := ""
			if current.HasValue && current.HasOrderBy {
				separator = " "
			}
			order := ""
			if current.HasOrderBy && current.OrderBy != nil {
				order = nodeData(current.OrderBy)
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
			data = "\"" + javascriptString(current.Value) + "\""
		case "identifier", "comboundValue", "value":
			data = javascriptString(current.Value)
		case "orderBy":
			data = "orderBy(" + childData(current.Value) + ")"
			if truthyDirection(current.Direction) {
				data += " " + javascriptString(current.Direction)
			}
		case "orderKey":
			data = javascriptString(current.Value)
		case "orderFn":
			data = current.Function + "(" + javascriptString(current.Value) + ")"
		default:
			context.ASTErrorHandler(current, context)
		}
		current.Data = data
		current.HasData = true
		return current
	}})
	if !node.HasData {
		return Undefined{}
	}
	return node.Data
}

func childData(value any) string {
	child, _ := value.(*Node)
	if child == nil {
		return ""
	}
	return nodeData(child)
}

func joinNodeData(value any, separator string) string {
	var data []string
	switch children := value.(type) {
	case []*Node:
		data = make([]string, len(children))
		for index, child := range children {
			data[index] = nodeData(child)
		}
	case []any:
		data = make([]string, len(children))
		for index, child := range children {
			if child == nil {
				panic("cannot read properties of null (reading 'data')")
			}
			if childNode, ok := child.(*Node); ok {
				if childNode.HasData {
					data[index] = childNode.Data
				}
			}
		}
	}
	return strings.Join(data, separator)
}

func truthyDirection(value any) bool {
	switch direction := value.(type) {
	case string:
		return direction != ""
	case bool:
		return direction
	case float32:
		return direction != 0 && !math.IsNaN(float64(direction))
	case float64:
		return direction != 0 && !math.IsNaN(direction)
	case Undefined, nil:
		return false
	default:
		reflected := reflect.ValueOf(value)
		switch reflected.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return reflected.Int() != 0
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return reflected.Uint() != 0
		default:
			return true
		}
	}
}

func nodeData(node *Node) string {
	if node == nil || !node.HasData {
		return "undefined"
	}
	return node.Data
}

func javascriptString(value any) string {
	switch value := value.(type) {
	case Undefined:
		return "undefined"
	case nil:
		return "null"
	case string:
		return value
	case bool:
		return strconv.FormatBool(value)
	case float32:
		return javascriptFloat(float64(value), 32)
	case float64:
		return javascriptFloat(value, 64)
	case *Node:
		return "[object Object]"
	case []*Node:
		values := make([]string, len(value))
		for index := range value {
			values[index] = "[object Object]"
		}
		return strings.Join(values, ",")
	case []any:
		values := make([]string, len(value))
		for index, item := range value {
			if item != nil {
				if _, ok := item.(Undefined); !ok {
					values[index] = javascriptString(item)
				}
			}
		}
		return strings.Join(values, ",")
	default:
		reflected := reflect.ValueOf(value)
		switch reflected.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return strconv.FormatInt(reflected.Int(), 10)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return strconv.FormatUint(reflected.Uint(), 10)
		case reflect.Map, reflect.Struct, reflect.Pointer:
			return "[object Object]"
		default:
			return fmt.Sprint(value)
		}
	}
}

func javascriptFloat(value float64, bits int) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case value == 0:
		return "0"
	}
	text := strconv.FormatFloat(value, 'g', -1, bits)
	if exponent := strings.LastIndexByte(text, 'e'); exponent != -1 {
		head := text[:exponent+1]
		tail := text[exponent+1:]
		sign := ""
		if strings.HasPrefix(tail, "+") || strings.HasPrefix(tail, "-") {
			sign, tail = tail[:1], tail[1:]
		}
		tail = strings.TrimLeft(tail, "0")
		if tail == "" {
			tail = "0"
		}
		return head + sign + tail
	}
	return text
}
