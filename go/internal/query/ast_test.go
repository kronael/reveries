package query

import (
	"reflect"
	"testing"
)

func TestASTFactoriesMatchTypeScriptFieldOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		node *Node
		want string
	}{
		{"or", OrAST([]*Node{ValueAST("a"), ValueAST("b", 2)}, 1), `{"type":"or","value":[{"type":"value","value":"a","col":0},{"type":"value","value":"b","col":2}],"col":1}`},
		{"and default col", AndAST([]*Node{}), `{"type":"and","value":[],"col":0}`},
		{"comparison", ComparisonAST("size", ">=", ValueAST("10"), 3), `{"type":"cmp","key":"size","op":">=","value":{"type":"value","value":"10","col":0},"col":3}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := marshalJSON(test.node)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want {
				t.Fatalf("marshal mismatch\n got: %s\nwant: %s", got, test.want)
			}
		})
	}
}

func TestTraverseASTMatchesReplacementAndOrderSemantics(t *testing.T) {
	t.Parallel()

	term := ValueAST("term", 1)
	orderKey := valueText("orderKey", "date", 10)
	orderBy := &Node{Type: "orderBy", Value: orderKey, HasValue: true, Direction: false, HasDirection: true, Col: 2}
	root := &Node{Type: "query", Value: term, HasValue: true, OrderBy: orderBy, HasOrderBy: true, Col: 1}
	var trace []string
	got := TraverseAST(root, TraverseOptions{
		Before: func(node *Node) *Node {
			trace = append(trace, "before:"+node.Type)
			if node == term {
				return ValueAST("replacement", node.Col)
			}
			return nil
		},
		After: func(node *Node) *Node {
			trace = append(trace, "after:"+node.Type)
			return nil
		},
	})

	wantTrace := []string{"before:query", "before:value", "after:value", "before:orderBy", "before:orderKey", "after:orderKey", "after:orderBy", "after:query"}
	if !reflect.DeepEqual(trace, wantTrace) {
		t.Fatalf("trace mismatch\n got: %#v\nwant: %#v", trace, wantTrace)
	}
	if got != root || root.Value.(*Node).Value != "replacement" {
		t.Fatalf("replacement was not assigned: %#v", root.Value)
	}
}

func TestStringifyASTNormalizesAndMutatesPostorder(t *testing.T) {
	t.Parallel()

	left := &Node{Type: "cmp", Key: "width", HasKey: true, Operation: ">=", HasOperation: true, Value: ValueAST("10"), HasValue: true, Col: 1}
	right := &Node{Type: "inList", Key: "tag", HasKey: true, Value: []*Node{valueText("text", "a b", 20), ValueAST("c")}, HasValue: true, Col: 15}
	terms := AndAST([]*Node{left, right}, 1)
	orderKey := valueText("orderKey", "date", 30)
	orderBy := &Node{Type: "orderBy", Value: orderKey, HasValue: true, Direction: "desc", HasDirection: true, Col: 25}
	root := &Node{Type: "query", Value: terms, HasValue: true, OrderBy: orderBy, HasOrderBy: true, Col: 1}

	if got, want := StringifyAST(root), `and(width >= 10, tag in ("a b", c)) orderBy(date) desc`; got != want {
		t.Fatalf("string mismatch\n got: %q\nwant: %q", got, want)
	}
	for _, node := range []*Node{left.Value.(*Node), left, right.Value.([]*Node)[0], right, terms, orderKey, orderBy, root} {
		if !node.HasData {
			t.Fatalf("node %q was not mutated", node.Type)
		}
	}
}

func TestStringifyASTReportsMissingAndUnknownTypes(t *testing.T) {
	t.Parallel()

	missing := &Node{Col: 1}
	unknown := &Node{Type: "plugin", Col: 2}
	var reported []*Node
	context := &StringifyContext{ASTErrorHandler: func(node *Node, _ *StringifyContext) bool {
		reported = append(reported, node)
		return false
	}}
	StringifyAST(missing, context)
	StringifyAST(unknown, context)
	if missing.HasData {
		t.Fatal("missing type unexpectedly received data")
	}
	if !unknown.HasData || unknown.Data != "" {
		t.Fatal("unknown type did not receive empty data")
	}
	if !reflect.DeepEqual(reported, []*Node{missing, unknown}) {
		t.Fatalf("reported nodes mismatch: %#v", reported)
	}
}
