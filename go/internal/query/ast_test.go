package query

import (
	"reflect"
	"testing"
)

func TestASTFactories(t *testing.T) {
	t.Parallel()

	or := OrAST([]*Node{ValueAST("a"), ValueAST("b", 2)}, 1)
	if or.Type != "or" || or.Col != 1 || len(childrenOf(or)) != 2 {
		t.Fatalf("or = %#v", or)
	}
	and := AndAST([]*Node{})
	if and.Type != "and" || and.Col != 0 || len(childrenOf(and)) != 0 {
		t.Fatalf("and = %#v", and)
	}
	cmp := ComparisonAST("size", ">=", ValueAST("10"), 3)
	if cmp.Type != "cmp" || cmp.Key != "size" || cmp.Operation != ">=" || cmp.Col != 3 {
		t.Fatalf("cmp = %#v", cmp)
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
