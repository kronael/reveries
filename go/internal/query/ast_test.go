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
