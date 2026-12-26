package server

import (
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

// jsToString renders a query value the way string conversion would.
func jsToString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case common.Undefined:
		return "undefined"
	case string:
		return typed
	case float64:
		return common.JSNumberToString(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(typed))
		for index, item := range typed {
			if item == nil {
				continue
			}
			parts[index] = jsToString(item)
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}
