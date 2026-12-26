package query

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func formatAST(node *Node) string {
	if node == nil {
		return ""
	}
	join := func(sep string) string {
		children, _ := node.Value.([]*Node)
		parts := make([]string, len(children))
		for i, child := range children {
			parts[i] = formatAST(child)
		}
		return strings.Join(parts, sep)
	}
	child := func() string {
		c, _ := node.Value.(*Node)
		return formatAST(c)
	}
	switch node.Type {
	case "query":
		out := ""
		if node.HasValue {
			out = child()
		}
		if node.HasOrderBy && node.OrderBy != nil {
			if out != "" {
				out += " "
			}
			out += formatAST(node.OrderBy)
		}
		return out
	case "and", "or", "terms":
		return node.Type + "(" + join(", ") + ")"
	case "not":
		return "not(" + child() + ")"
	case "keyValue":
		return node.Key + ":" + child()
	case "cmp":
		return node.Key + " " + node.Operation + " " + child()
	case "text":
		return fmt.Sprintf(`"%v"`, node.Value)
	case "value", "orderKey":
		return fmt.Sprint(node.Value)
	case "orderBy":
		out := "orderBy(" + child() + ")"
		if dir, ok := node.Direction.(string); ok && dir != "" {
			out += " " + dir
		}
		return out
	case "noop":
		return ""
	default:
		return node.Type
	}
}

func transformed(t *testing.T, text string) *Node {
	t.Helper()
	parsed, err := Parse(text)
	if err != nil {
		t.Fatalf("Parse(%q): %v", text, err)
	}
	return TransformAST(CloneAST(parsed), &Context{}, TransformRules, SimplifyRules)
}

// The expected texts pin the HomeGallery transformed tree format.
func TestTransformASTRewritesAndSimplifies(t *testing.T) {
	tests := map[string]string{
		"y:2010":                 "year = 2010",
		"lat > 40":               "latitude > 40",
		"street:main":            "road = main",
		"M:5 H:3":                "and(minute = 5, hour = 3)",
		"year in [2010:2020]":    "and(year >= 2010, year <= 2020)",
		"location:quebec":        "or(country = quebec, state = quebec, city = quebec, road = quebec)",
		"geo:46.81":              "and(latitude = 46.81, longitude = 46.81)",
		"ratio:landscape":        "ratio > 1",
		"ratio:square":           "ratio = 1",
		"ratio:portrait":         "ratio < 1",
		"ratio:panorama":         "ratio > 2",
		"date:2010":              "date:2010",
		"boat boat":              "and(boat, boat)",
		"not not boat":           "boat",
		"(boat)":                 "boat",
		"boat or cat or boat":    "or(boat, cat, boat)",
		"a and (b and c)":        "and(a, b, c)",
		"a (b c)":                "and(a, b, c)",
		"a or (b or c)":          "or(a, b, c)",
		"(a and b) or (b and a)": "or(and(a, b), and(b, a))",
		"tag:a tag:A":            "and(tag = a, tag = A)",
		"a (b or c) d":           "and(a, or(b, c), d)",
		"a b order by width":     "and(a, b) orderBy(width)",
		"":                       "",
	}
	for text, want := range tests {
		got := formatAST(transformed(t, text))
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestTransformASTDoesNotTouchTheParsedEmptyQuery(t *testing.T) {
	before := formatAST(emptyQuery)
	formatAST(transformed(t, ""))
	if after := formatAST(emptyQuery); after != before {
		t.Errorf("the shared empty query was rewritten: %s, was %s", after, before)
	}
}

func TestRuleMatchingDistinguishesNilFromEmpty(t *testing.T) {
	node := &Node{Type: "cmp", Key: "year", HasKey: true}
	tests := []struct {
		rule TransformRule
		want bool
	}{
		{TransformRule{}, true},
		{TransformRule{Types: []string{}}, false},
		{TransformRule{Keys: []string{}}, false},
		{TransformRule{Ops: []string{"="}}, false},
		{TransformRule{Types: []string{"cmp"}, Keys: []string{"year"}}, true},
	}
	for index, test := range tests {
		if got := test.rule.matches(node); got != test.want {
			t.Errorf("rule %d matches = %v, want %v", index, got, test.want)
		}
	}
}

func TestTransformASTKeepsTheNodeWhenARuleReturnsNil(t *testing.T) {
	root := parseClone(t, "boat")
	seen := []string{}
	rules := []TransformRule{{
		Types: []string{"value"},
		Transform: func(node *Node, _ *Context) *Node {
			seen = append(seen, node.Type)
			return nil
		},
	}}
	got := TransformAST(root, &Context{}, rules, nil)
	if got != root || !slices.Equal(seen, []string{"value"}) {
		t.Errorf("seen = %v", seen)
	}
}

func parseClone(t *testing.T, text string) *Node {
	t.Helper()
	node, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return CloneAST(node)
}

func TestCloneASTCopiesTheWholeTree(t *testing.T) {
	original := parseClone(t, "a and (b or c) order by width")
	clone := CloneAST(original)
	clone.Value.(*Node).Value.([]*Node)[0].Value = "changed"
	clone.OrderBy.Direction = "asc"
	got := formatAST(original)
	want := formatAST(parseClone(t, "a and (b or c) order by width"))
	if got != want {
		t.Errorf("the original was changed: %q, want %q", got, want)
	}
}
