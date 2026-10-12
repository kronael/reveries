package query

import (
	"math/rand/v2"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

const (
	orderAscending  = "asc"
	orderDescending = "desc"
)

var orderCountKeys = []string{"files", "tags", "faces", "objects"}

// UnknownOrderKeyMessage is what an ordering reports for a key it cannot read.
func UnknownOrderKeyMessage(value string) string {
	return "Unknown orderByKey mapping. value='" + value + "' is unknown"
}

// UnknownOrderFnMessage is what an ordering reports for an unknown function.
func UnknownOrderFnMessage(fn string) string {
	return "Unknown orderByFn compare mapping. fn=" + fn + " is unknown"
}

// UnknownOrderCountMessage is what a count ordering reports for a key it
// cannot count.
func UnknownOrderCountMessage(fn, value string) string {
	return "Unknown orderByFn mapping for fn=" + fn + ". value='" + value + "' is unknown"
}

func assembleOrderBy(node *Node) {
	value := valueNodeOf(node)
	if value.Sort != nil {
		node.Sort = value.Sort
		return
	}

	score := value.Score
	if score == nil {
		score = func(entry *Entry) any { return entry.field("date") }
	}
	direction := node.Direction
	if !common.JSTruthy(direction) {
		direction = value.Direction
	}
	if !common.JSTruthy(direction) {
		direction = orderAscending
	}
	compare := sortBy(score, direction)
	if value.Type == "orderKey" && value.Value == "date" {
		compare = sortDate(direction, compare)
	}
	node.Sort = func(entries []*Entry) ([]*Entry, error) {
		common.SortJS(entries, compare)
		return entries, nil
	}
}

func assembleOrderKey(node *Node, context *Context) error {
	key, _ := node.Value.(string)
	switch key {
	case "date", "updated", "duration", "width", "height":
		node.Score = func(entry *Entry) any { return entry.field(key) }
		node.Direction = orderDescending
	case "filesize":
		node.Score = firstFileSize
		node.Direction = orderDescending
	case "random":
		node.Sort = shuffle
	default:
		node.Score = func(*Entry) any { return float64(1) }
		node.Direction = orderAscending
		_, err := context.HandleError(node, context, UnknownOrderKeyMessage("undefined"))
		return err
	}
	return nil
}

func assembleOrderFn(node *Node, context *Context) error {
	value, _ := node.Value.(string)
	if node.Function != "count" {
		node.Score = func(*Entry) any { return float64(1) }
		node.Direction = orderAscending
		_, err := context.HandleError(node, context, UnknownOrderFnMessage(node.Function))
		return err
	}

	for _, key := range orderCountKeys {
		if key != value {
			continue
		}
		node.Score = func(entry *Entry) any { return float64(listLength(entry, key)) }
		node.Direction = orderDescending
		return nil
	}
	node.Score = func(*Entry) any { return float64(1) }
	node.Direction = orderAscending
	_, err := context.HandleError(
		node, context, UnknownOrderCountMessage(node.Function, "undefined"),
	)
	return err
}

func listLength(entry *Entry, key string) int {
	length, _ := common.JSLength(entry.Fields[key])
	return length
}

func firstFileSize(entry *Entry) any {
	files, ok := entry.Fields["files"].([]any)
	if !ok || len(files) == 0 {
		return float64(0)
	}
	first, ok := files[0].(map[string]any)
	if !ok {
		return float64(0)
	}
	if size := first["size"]; common.JSTruthy(size) {
		return size
	}
	return float64(0)
}

func shuffle(entries []*Entry) ([]*Entry, error) {
	for index := len(entries) - 1; index > 0; index-- {
		other := rand.IntN(index + 1)
		entries[other], entries[index] = entries[index], entries[other]
	}
	return entries, nil
}

func sortBy(score func(entry *Entry) any, direction any) func(left, right *Entry) float64 {
	value := float64(1)
	if common.JSLooseEqual(direction, orderAscending) {
		value = -1
	}
	scoreOf := func(entry *Entry) (any, bool) {
		result := score(entry)
		if common.JSTruthy(result) {
			return result, true
		}
		return float64(0), false
	}
	return func(left, right *Entry) float64 {
		leftScore, leftTruthy := scoreOf(left)
		rightScore, rightTruthy := scoreOf(right)
		switch {
		case common.JSLooseEqual(leftScore, rightScore):
			if common.JSLessOrEqual(left.field("date"), right.field("date")) {
				return value
			}
			return -value
		case leftTruthy && rightTruthy:
			if common.JSLess(leftScore, rightScore) {
				return value
			}
			return -value
		case leftTruthy:
			return -value
		case rightTruthy:
			return value
		default:
			return value
		}
	}
}

func sortDate(direction any, fallback func(*Entry, *Entry) float64) func(*Entry, *Entry) float64 {
	value := float64(1)
	if common.JSLooseEqual(direction, orderAscending) {
		value = -1
	}
	return func(left, right *Entry) float64 {
		a, aText := left.Fields["date"].(string)
		b, bText := right.Fields["date"].(string)
		if !aText || !bText || a == "" || b == "" {
			return fallback(left, right)
		}
		if common.CompareUTF16(a, b) <= 0 {
			return value
		}
		return -value
	}
}
