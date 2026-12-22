package query

import (
	"bytes"
	"encoding/json"
)

type Node struct {
	Type string

	Value    any
	HasValue bool

	Key    string
	HasKey bool

	Operation    string
	HasOperation bool

	Function    string
	HasFunction bool

	OrderBy    *Node
	HasOrderBy bool

	Direction    any
	HasDirection bool

	Col    int
	Offset int `json:"-"`

	Data    string
	HasData bool

	// Filter, Score and Sort are what Assemble derives from the node; they
	// are not part of its JSON form.
	Filter func(entry *Entry) (bool, error)
	Score  func(entry *Entry) any
	Sort   func(entries []*Entry) ([]*Entry, error)
}

type Undefined struct{}

func OrAST(values any, col ...int) *Node {
	return valueNodes("or", values, optionalCol(col))
}

func AndAST(values any, col ...int) *Node {
	return valueNodes("and", values, optionalCol(col))
}

func ComparisonAST(key, operation string, value *Node, col ...int) *Node {
	return &Node{
		Type:         "cmp",
		Key:          key,
		HasKey:       true,
		Operation:    operation,
		HasOperation: true,
		Value:        value,
		HasValue:     true,
		Col:          optionalCol(col),
	}
}

func ValueAST(value any, col ...int) *Node {
	return valueText("value", value, optionalCol(col))
}

func MarshalAST(node *Node) (string, error) {
	data, err := marshalJSON(node)
	return string(data), err
}

func valueNode(nodeType string, value *Node, col int) *Node {
	return &Node{Type: nodeType, Value: value, HasValue: true, Col: col}
}

func valueNodes(nodeType string, values any, col int) *Node {
	return &Node{Type: nodeType, Value: values, HasValue: true, Col: col}
}

func valueText(nodeType string, value any, col int) *Node {
	return &Node{Type: nodeType, Value: value, HasValue: true, Col: col}
}

func optionalCol(values []int) int {
	if len(values) == 0 {
		return 0
	}
	return values[0]
}

func (node *Node) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteByte('{')
	first := true
	write := func(name string, value any) error {
		encodedName, err := marshalJSON(name)
		if err != nil {
			return err
		}
		encodedValue, err := marshalJSON(value)
		if err != nil {
			return err
		}
		if !first {
			buffer.WriteByte(',')
		}
		first = false
		buffer.Write(encodedName)
		buffer.WriteByte(':')
		buffer.Write(encodedValue)
		return nil
	}

	if err := write("type", node.Type); err != nil {
		return nil, err
	}
	switch node.Type {
	case "query":
		if node.HasValue {
			if err := write("value", node.Value); err != nil {
				return nil, err
			}
		}
		if node.HasOrderBy {
			if err := write("orderBy", node.OrderBy); err != nil {
				return nil, err
			}
		}
	case "keyValue", "inList", "inRange", "allIn":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "cmp":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("op", node.Operation); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "cmpFn":
		if err := write("fn", node.Function); err != nil {
			return nil, err
		}
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
		if err := write("op", node.Operation); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	case "existsFn":
		if err := write("key", node.Key); err != nil {
			return nil, err
		}
	case "orderBy":
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
		if err := write("direction", node.Direction); err != nil {
			return nil, err
		}
	case "orderFn":
		if err := write("fn", node.Function); err != nil {
			return nil, err
		}
		if err := write("value", node.Value); err != nil {
			return nil, err
		}
	default:
		if node.HasFunction {
			if err := write("fn", node.Function); err != nil {
				return nil, err
			}
		}
		if node.HasKey {
			if err := write("key", node.Key); err != nil {
				return nil, err
			}
		}
		if node.HasOperation {
			if err := write("op", node.Operation); err != nil {
				return nil, err
			}
		}
		if node.HasValue {
			if err := write("value", node.Value); err != nil {
				return nil, err
			}
		}
	}
	if err := write("col", node.Col); err != nil {
		return nil, err
	}
	if node.HasData {
		if err := write("data", node.Data); err != nil {
			return nil, err
		}
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

func marshalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte{'\n'}), nil
}
