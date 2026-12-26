package query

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

	// Filter, Score and Sort are what Assemble derives from the node; they
	// are not part of its JSON form.
	Filter func(entry *Entry) (bool, error)
	Score  func(entry *Entry) any
	Sort   func(entries []*Entry) ([]*Entry, error)
}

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
