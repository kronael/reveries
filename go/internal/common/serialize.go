package common

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

type Undefined struct{}
type Hole struct{}
type JSString []uint16

type Property struct {
	Name  string
	Value any
}

type JSObject struct {
	Properties []Property
}

func Serialize(value any, excludes ...any) string {
	exclude := any(map[string]any{})
	if len(excludes) > 0 {
		exclude = excludes[0]
	}
	return serializeValue(value, normalizeExcludes(exclude))
}

func serializeValue(value any, excludes map[string]any) string {
	switch value := value.(type) {
	case nil, Undefined:
		return "null"
	case Hole:
		return ""
	case bool:
		return strconv.FormatBool(value)
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return "null"
		}
		return jsNumberToString(value)
	case string:
		return quoteJSString(value)
	case JSString:
		return quoteJSUnits(value)
	case []any:
		parts := make([]string, len(value))
		for i, entry := range value {
			parts[i] = serializeValue(entry, excludes)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case JSObject:
		return serializeObject(value.Properties, excludes)
	case *JSObject:
		return serializeObject(value.Properties, excludes)
	case map[string]any:
		properties := make([]Property, 0, len(value))
		for name, entry := range value {
			properties = append(properties, Property{Name: name, Value: entry})
		}
		return serializeObject(properties, excludes)
	default:
		return ""
	}
}

func serializeObject(properties []Property, excludes map[string]any) string {
	latest := make(map[string]any, len(properties))
	for _, property := range properties {
		latest[property.Name] = property.Value
	}
	names := make([]string, 0, len(latest))
	for name := range latest {
		if excluded, ok := excludes[name].(bool); !ok || !excluded {
			names = append(names, name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		return compareUTF16(names[i], names[j]) < 0
	})
	parts := make([]string, len(names))
	for i, name := range names {
		nested, _ := excludes[name].(map[string]any)
		parts[i] = `"` + name + `":` + serializeValue(latest[name], nested)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func normalizeExcludes(value any) map[string]any {
	result := make(map[string]any)
	var add func(any)
	add = func(value any) {
		switch value := value.(type) {
		case string:
			parts := strings.Split(value, ".")
			current := result
			for _, part := range parts[:len(parts)-1] {
				nested, ok := current[part].(map[string]any)
				if !ok {
					nested = make(map[string]any)
					current[part] = nested
				}
				current = nested
			}
			current[parts[len(parts)-1]] = true
		case []string:
			for _, entry := range value {
				add(entry)
			}
		case []any:
			for _, entry := range value {
				add(entry)
			}
		case map[string]any:
			result = value
		}
	}
	add(value)
	return result
}

func compareUTF16(left, right string) int {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return len(a) - len(b)
}

func quoteJSString(value string) string {
	return quoteJSUnits(utf16.Encode([]rune(value)))
}

func quoteJSUnits(units []uint16) string {
	var result strings.Builder
	result.WriteByte('"')
	for i := 0; i < len(units); i++ {
		unit := units[i]
		r := rune(unit)
		if utf16.IsSurrogate(r) {
			if i+1 < len(units) && 0xd800 <= unit && unit <= 0xdbff &&
				0xdc00 <= units[i+1] && units[i+1] <= 0xdfff {
				r = utf16.DecodeRune(r, rune(units[i+1]))
				i++
			} else {
				result.WriteString(`\u`)
				result.WriteString(fmtHex4(unit))
				continue
			}
		}
		switch r {
		case '"':
			result.WriteString(`\"`)
		case '\\':
			result.WriteString(`\\`)
		case '\b':
			result.WriteString(`\b`)
		case '\t':
			result.WriteString(`\t`)
		case '\n':
			result.WriteString(`\n`)
		case '\f':
			result.WriteString(`\f`)
		case '\r':
			result.WriteString(`\r`)
		default:
			if r < 0x20 {
				result.WriteString(`\u00`)
				result.WriteString(strconv.FormatInt(int64(r>>4), 16))
				result.WriteString(strconv.FormatInt(int64(r&15), 16))
			} else {
				result.WriteRune(r)
			}
		}
	}
	result.WriteByte('"')
	return result.String()
}

func fmtHex4(value uint16) string {
	const digits = "0123456789abcdef"
	return string([]byte{
		digits[value>>12],
		digits[(value>>8)&15],
		digits[(value>>4)&15],
		digits[value&15],
	})
}
