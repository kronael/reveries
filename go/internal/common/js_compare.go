package common

import (
	"math"
	"reflect"
	"strings"
)

// JSToNumberValue converts a decoded JSON value the way the ToNumber
// operation does: arrays and objects convert through their string form.
func JSToNumberValue(value any) float64 {
	switch typed := value.(type) {
	case nil:
		return 0
	case Undefined:
		return math.NaN()
	case bool:
		if typed {
			return 1
		}
		return 0
	case float64:
		return typed
	case string:
		return JSToNumber(typed)
	default:
		return JSToNumber(jsPrimitiveString(value))
	}
}

func jsIsObject(value any) bool {
	switch value.(type) {
	case nil, Undefined, bool, float64, string:
		return false
	default:
		return true
	}
}

func jsIsNullish(value any) bool {
	switch value.(type) {
	case nil, Undefined:
		return true
	default:
		return false
	}
}

func jsPrimitiveString(value any) string {
	switch typed := value.(type) {
	case nil, Undefined:
		return ""
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return JSNumberToString(typed)
	case string:
		return typed
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			parts[index] = jsPrimitiveString(item)
		}
		return strings.Join(parts, ",")
	case []float64:
		parts := make([]string, len(typed))
		for index, item := range typed {
			parts[index] = JSNumberToString(item)
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

func jsSameObject(left, right any) bool {
	leftValue := reflect.ValueOf(left)
	rightValue := reflect.ValueOf(right)
	if leftValue.Type() != rightValue.Type() {
		return false
	}
	switch leftValue.Kind() {
	case reflect.Slice:
		return leftValue.Len() > 0 && leftValue.Len() == rightValue.Len() &&
			leftValue.Pointer() == rightValue.Pointer()
	case reflect.Map, reflect.Pointer:
		return leftValue.Pointer() == rightValue.Pointer()
	default:
		return false
	}
}

// JSLooseEqual is JavaScript's == over decoded JSON values. Two arrays or
// objects are equal only when they are the same object.
func JSLooseEqual(left, right any) bool {
	if jsIsNullish(left) || jsIsNullish(right) {
		return jsIsNullish(left) && jsIsNullish(right)
	}
	if jsIsObject(left) && jsIsObject(right) {
		return jsSameObject(left, right)
	}
	if jsIsObject(left) {
		return JSLooseEqual(jsPrimitiveString(left), right)
	}
	if jsIsObject(right) {
		return JSLooseEqual(left, jsPrimitiveString(right))
	}

	leftText, leftIsText := left.(string)
	rightText, rightIsText := right.(string)
	if leftIsText && rightIsText {
		return leftText == rightText
	}
	return JSToNumberValue(left) == JSToNumberValue(right)
}

// jsLessThan is the abstract relational comparison. defined is false when it
// is undefined, which is when a NaN is involved.
func jsLessThan(left, right any) (less, defined bool) {
	leftPrimitive := jsToPrimitive(left)
	rightPrimitive := jsToPrimitive(right)

	leftText, leftIsText := leftPrimitive.(string)
	rightText, rightIsText := rightPrimitive.(string)
	if leftIsText && rightIsText {
		return CompareUTF16(leftText, rightText) < 0, true
	}

	leftNumber := JSToNumberValue(leftPrimitive)
	rightNumber := JSToNumberValue(rightPrimitive)
	if math.IsNaN(leftNumber) || math.IsNaN(rightNumber) {
		return false, false
	}
	return leftNumber < rightNumber, true
}

func jsToPrimitive(value any) any {
	if jsIsObject(value) {
		return jsPrimitiveString(value)
	}
	return value
}

// JSLess is JavaScript's < over decoded JSON values; it is false when the
// comparison is undefined.
func JSLess(left, right any) bool {
	less, defined := jsLessThan(left, right)
	return defined && less
}

// JSLessOrEqual is JavaScript's <= over decoded JSON values; it is false when
// the comparison is undefined.
func JSLessOrEqual(left, right any) bool {
	greater, defined := jsLessThan(right, left)
	return defined && !greater
}

// JSStrictEqual is JavaScript's === over decoded JSON values. Two arrays or
// objects are equal only when they are the same object, and NaN equals
// nothing.
func JSStrictEqual(left, right any) bool {
	if jsIsObject(left) || jsIsObject(right) {
		return jsIsObject(left) && jsIsObject(right) && jsSameObject(left, right)
	}
	switch leftValue := left.(type) {
	case nil:
		return right == nil
	case Undefined:
		_, ok := right.(Undefined)
		return ok
	case bool:
		rightValue, ok := right.(bool)
		return ok && leftValue == rightValue
	case float64:
		rightValue, ok := right.(float64)
		return ok && leftValue == rightValue
	case string:
		rightValue, ok := right.(string)
		return ok && leftValue == rightValue
	default:
		return false
	}
}
