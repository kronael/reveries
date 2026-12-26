package query

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/kronael/reveries/go/internal/common"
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
	if value.Type == "orderKey" {
		switch key := value.Value; key {
		case "date":
			compare = sortDate(direction)
		case "filename", "mtime", "ctime":
			compare = sortPrimaryFile(key.(string), direction)
		}
	}
	node.Sort = func(entries []*Entry) ([]*Entry, error) {
		slices.SortStableFunc(entries, func(left, right *Entry) int {
			value := compare(left, right)
			switch {
			case value < 0:
				return -1
			case value > 0:
				return 1
			default:
				return 0
			}
		})
		return entries, nil
	}
}

func assembleOrderKey(node *Node, context *Context) error {
	key, _ := node.Value.(string)
	switch key {
	case "date", "updated", "duration", "width", "height":
		node.Score = func(entry *Entry) any { return entry.field(key) }
		node.Direction = orderDescending
	case "filename":
		node.Direction = orderAscending
	case "mtime", "ctime":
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
	if direction == orderAscending {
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
		case valuesEqual(leftScore, rightScore):
			if compareValues(left.field("date"), right.field("date")) <= 0 {
				return value
			}
			return -value
		case leftTruthy && rightTruthy:
			if compareValues(leftScore, rightScore) < 0 {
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

func valuesEqual(left, right any) bool {
	switch l := left.(type) {
	case nil:
		return right == nil
	case common.Undefined:
		_, ok := right.(common.Undefined)
		return ok
	case bool:
		r, ok := right.(bool)
		return ok && l == r
	case float64:
		r, ok := right.(float64)
		return ok && l == r
	case string:
		r, ok := right.(string)
		return ok && l == r
	default:
		return false
	}
}

func compareValues(left, right any) int {
	if ls, ok := left.(string); ok {
		if rs, ok := right.(string); ok {
			return common.CompareUTF16(ls, rs)
		}
	}
	if lf, ok := left.(float64); ok {
		if rf, ok := right.(float64); ok {
			return cmp.Compare(lf, rf)
		}
	}
	return 0
}

func sortDate(direction any) func(*Entry, *Entry) float64 {
	descending := direction == orderDescending
	return func(left, right *Entry) float64 {
		a, _ := left.date()
		b, _ := right.date()
		order := comparePresent(common.CompareUTF16(a, b), a != "", b != "", descending)
		if order != 0 {
			return float64(order)
		}
		return float64(compareFileTies(left, right, primaryFile(left), primaryFile(right)))
	}
}

func sortPrimaryFile(key string, direction any) func(*Entry, *Entry) float64 {
	descending := direction == orderDescending
	return func(left, right *Entry) float64 {
		first, second := primaryFile(left), primaryFile(right)
		var order int
		if key == "filename" {
			a, b := primaryBasename(first), primaryBasename(second)
			order = comparePresent(common.CompareUTF16(a, b), a != "", b != "", descending)
		} else {
			a, hasA := fileMillis(first[key+"Ms"])
			b, hasB := fileMillis(second[key+"Ms"])
			order = comparePresent(cmp.Compare(a, b), hasA, hasB, descending)
		}
		if order != 0 {
			return float64(order)
		}
		return float64(compareFileTies(left, right, first, second))
	}
}

func primaryFile(entry *Entry) map[string]any {
	files, _ := entry.Fields["files"].([]any)
	if len(files) == 0 {
		return nil
	}
	file, _ := files[0].(map[string]any)
	return file
}

func primaryBasename(file map[string]any) string {
	filename, _ := file["filename"].(string)
	return ToLower(Basename(filename))
}

func fileMillis(value any) (float64, bool) {
	number, ok := value.(float64)
	return number, ok && !math.IsNaN(number) && !math.IsInf(number, 0)
}

func comparePresent(order int, hasLeft, hasRight, descending bool) int {
	switch {
	case hasLeft && !hasRight:
		return -1
	case !hasLeft && hasRight:
		return 1
	case !hasLeft:
		return 0
	case descending:
		return -order
	default:
		return order
	}
}

func compareFileTies(left, right *Entry, first, second map[string]any) int {
	a, b := primaryBasename(first), primaryBasename(second)
	if order := comparePresent(common.CompareUTF16(a, b), a != "", b != "", false); order != 0 {
		return order
	}
	for _, field := range []string{"index", "filename"} {
		a, _ := first[field].(string)
		b, _ := second[field].(string)
		if order := common.CompareUTF16(a, b); order != 0 {
			return order
		}
	}
	leftID, _ := left.Fields["id"].(string)
	rightID, _ := right.Fields["id"].(string)
	return common.CompareUTF16(leftID, rightID)
}
