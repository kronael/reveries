package server

import (
	"strings"

	"github.com/kronael/reveries/go/internal/query"
)

type searchQuery struct{}

func (searchQuery) Name() string { return "search" }

func (searchQuery) Order() float64 { return -1 }

func (searchQuery) QueryTransformRules() []query.TransformRule {
	return []query.TransformRule{{
		Types: []string{"query"},
		Transform: func(node *query.Node, context *query.Context) *query.Node {
			if context.Plugin["search"] != true {
				return nil
			}
			value, _ := node.Value.(*query.Node)
			node.Value = searchTerms(value)
			if !node.HasOrderBy || node.OrderBy == nil {
				node.HasOrderBy = true
				key := "date"
				searched, _ := node.Value.(*query.Node)
				if len(findAST(searched, isPictureTerm)) > 0 {
					key = "relevance"
				}
				node.OrderBy = &query.Node{
					Type: "orderBy", HasValue: true,
					Value: &query.Node{
						Type: "orderKey", Value: key, HasValue: true,
					},
					Direction: "asc", HasDirection: true,
				}
			}
			return node
		},
	}}
}

func isPictureTerm(node *query.Node) bool {
	return isSemanticTerm(node) || node.Key == wordsKey
}

func searchTerms(node *query.Node) *query.Node {
	if node == nil {
		return nil
	}
	switch node.Type {
	case "text", "identifier", "comboundValue", "value":
		value := *node
		value.Type = "text"
		return query.ComparisonAST(wordsKey, ":", &value, node.Col)
	case "terms", "and":
		children, _ := node.Value.([]*query.Node)
		kept := make([]*query.Node, 0, len(children))
		words := []string{}
		for _, child := range children {
			switch child.Type {
			case "text", "identifier", "comboundValue", "value":
				word, _ := child.Value.(string)
				words = append(words, word)
			default:
				kept = append(kept, searchTerms(child))
			}
		}
		if len(words) > 0 {
			value := &query.Node{
				Type: "text", Value: strings.Join(words, " "), HasValue: true,
			}
			kept = append(kept, query.ComparisonAST(wordsKey, ":", value))
		}
		node.Value = kept
	case "or":
		children, _ := node.Value.([]*query.Node)
		for index, child := range children {
			children[index] = searchTerms(child)
		}
	case "not", "paren":
		child, _ := node.Value.(*query.Node)
		node.Value = searchTerms(child)
	}
	return node
}
