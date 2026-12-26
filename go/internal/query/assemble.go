package query

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

var errNoFilter = errors.New("child.filter is not a function")

func matchAll(*Entry) (bool, error) { return true, nil }

// Assemble derives the filter and the sort of a transformed query tree and
// stores them on its nodes; the query node's Filter and Sort are the ones to
// run.
//
// A comparison nothing serves matches every entry and is reported to
// Context.HandleError, whose error aborts the assembly.
func Assemble(node *Node, context *Context) error {
	var failure error
	TraverseAST(node, TraverseOptions{After: func(current *Node) *Node {
		if failure == nil {
			failure = assembleNode(current, context)
		}
		return nil
	}})
	return failure
}

func assembleNode(node *Node, context *Context) error {
	switch node.Type {
	case "query":
		node.Filter = matchAll
		if value := valueNodeOf(node); value != nil && value.Filter != nil {
			node.Filter = value.Filter
		}
		node.Sort = func(entries []*Entry) ([]*Entry, error) { return entries, nil }
		if node.OrderBy != nil && node.OrderBy.Sort != nil {
			node.Sort = node.OrderBy.Sort
		}
	case "paren":
		if value := valueNodeOf(node); value != nil {
			node.Filter = value.Filter
		}
	case "or":
		node.Filter = anyOf(childrenOf(node))
	case "terms", "and":
		node.Filter = allOf(childrenOf(node))
	case "not":
		node.Filter = negate(valueNodeOf(node))
	case "cmp":
		return assembleCompare(node, context)
	case "cmpFn":
		return assembleCompareFn(node, context)
	case "existsFn":
		return assembleExists(node, context)
	case "inList":
		return assembleInList(node, context)
	case "allIn":
		return assembleAllIn(node, context)
	case "identifier", "value", "text", "comboundValue":
		assembleValue(node, context)
	case "orderBy":
		assembleOrderBy(node)
	case "orderKey":
		return assembleOrderKey(node, context)
	case "orderFn":
		return assembleOrderFn(node, context)
	case "noop":
		node.Filter = matchAll
	default:
		node.Filter = matchAll
		node.Sort = func(entries []*Entry) ([]*Entry, error) { return entries, nil }
		return handleUnknown(node, context)
	}
	return nil
}

func handleUnknown(node *Node, context *Context) error {
	_, err := context.HandleError(node, context, "")
	return err
}

func anyOf(children []*Node) func(*Entry) (bool, error) {
	return func(entry *Entry) (bool, error) {
		for _, child := range children {
			if child.Filter == nil {
				return false, errNoFilter
			}
			matched, err := child.Filter(entry)
			if err != nil || matched {
				return matched, err
			}
		}
		return false, nil
	}
}

func allOf(children []*Node) func(*Entry) (bool, error) {
	return func(entry *Entry) (bool, error) {
		for _, child := range children {
			if child.Filter == nil {
				return false, errNoFilter
			}
			matched, err := child.Filter(entry)
			if err != nil || !matched {
				return false, err
			}
		}
		return true, nil
	}
}

func negate(child *Node) func(*Entry) (bool, error) {
	return func(entry *Entry) (bool, error) {
		if child == nil || child.Filter == nil {
			return false, errNoFilter
		}
		matched, err := child.Filter(entry)
		return !matched, err
	}
}

func valueTextOf(node *Node) (string, bool) {
	value := valueNodeOf(node)
	if value == nil {
		return "", false
	}
	text, ok := value.Value.(string)
	return text, ok
}

func displayValue(node *Node) string {
	value := valueNodeOf(node)
	if value == nil {
		return "undefined"
	}
	return fmt.Sprint(value.Value)
}

func assembleCompare(node *Node, context *Context) error {
	text, _ := valueTextOf(node)
	if node.Key == "person" && node.Operation == "=" {
		node.Filter = func(entry *Entry) (bool, error) { return slices.Contains(entry.PersonMerges, text), nil }
		return nil
	}
	kind := CompareKindOf(node.Key, node.Operation, text)
	if kind == CompareUnsupported {
		node.Filter = matchAll
		_, err := context.HandleError(
			node, context, UnknownCompareMessage(node.Key, node.Operation),
		)
		return err
	}
	rightTag := ToLower(text)
	rightYear := jsNumber(text)
	rightText := foldPhrase(text)
	node.Filter = func(entry *Entry) (bool, error) {
		if entry.metadata != nil {
			switch {
			case kind == CompareTag:
				return CompareTextList(entry.metadata.tags, node.Operation,
					rightTag, entry.metadata.hasTags), nil
			case kind == CompareDateField && node.Key == "year":
				return CompareNumbers(entry.metadata.year, node.Operation,
					rightYear), nil
			case kind == CompareRecognizedText:
				return compareRecognizedText(entry.metadata.text, node.Operation, rightText), nil
			}
		}
		return compareEntry(entry.Fields, node.Key, node.Operation, text, kind), nil
	}
	return nil
}

var countKeys = []string{"tags", "faces", "objects", "files"}

func assembleCompareFn(node *Node, context *Context) error {
	text, _ := valueTextOf(node)
	supported := node.Function == "count" &&
		slices.Contains(countKeys, node.Key) &&
		slices.Contains(numericOps, node.Operation) &&
		IsNumberText(text)
	if !supported {
		node.Filter = matchAll
		_, err := context.HandleError(node, context, "Unknown cmpFn compare mapping. fn="+
			node.Function+", key="+node.Key+", op="+node.Operation+
			" or value='"+displayValue(node)+"' is unknown")
		return err
	}
	right := common.JSToNumber(text)
	node.Filter = func(entry *Entry) (bool, error) {
		return CompareNumbers(float64(listLength(entry, node.Key)), node.Operation, right), nil
	}
	return nil
}

func assembleExists(node *Node, context *Context) error {
	if ExistsFilterKindOf(node.Key) == ExistsUnknown {
		node.Filter = matchAll
		_, err := context.HandleError(node, context, UnknownExistsMessage(node.Key))
		return err
	}
	node.Filter = func(entry *Entry) (bool, error) {
		return ExistsFilter(entry.Fields, node.Key), nil
	}
	return nil
}

func listTexts(node *Node) []string {
	children := childrenOf(node)
	texts := make([]string, len(children))
	for index, child := range children {
		texts[index] = ToLower(child.Value)
	}
	return texts
}

func assembleInList(node *Node, context *Context) error {
	if node.Key != "tags" {
		node.Filter = matchAll
		_, err := context.HandleError(node, context, UnknownInListMessage(node.Key))
		return err
	}
	values := listTexts(node)
	node.Filter = func(entry *Entry) (bool, error) {
		return InListFilter(entry.Fields, node.Key, values), nil
	}
	return nil
}

func assembleAllIn(node *Node, context *Context) error {
	if node.Key != "tags" {
		node.Filter = matchAll
		_, err := context.HandleError(
			node, context, "Unknown allIn function mapping. key="+node.Key+" is known",
		)
		return err
	}

	values := []string{}
	for _, value := range listTexts(node) {
		if !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	node.Filter = func(entry *Entry) (bool, error) {
		tags, _ := entry.Fields["tags"].([]any)
		if len(tags) == 0 {
			return false, nil
		}
		matching := 0
		for _, tag := range tags {
			if slices.Contains(values, ToLower(tag)) {
				matching++
			}
		}
		return matching == len(values), nil
	}
	return nil
}

func assembleValue(node *Node, context *Context) {
	needle := ToLower(node.Value)
	node.Filter = func(entry *Entry) (bool, error) {
		text, err := context.Text(entry)
		if err != nil {
			return false, err
		}
		return strings.Contains(text, needle), nil
	}
}
