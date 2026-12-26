package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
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

// MarshalJSON writes the properties in the order they were added, so an object
// that carries its own ordering keeps it through JSON as well.
func (object JSObject) MarshalJSON() ([]byte, error) {
	buffer := bytes.Buffer{}
	buffer.WriteByte('{')
	for index, property := range object.Properties {
		if index > 0 {
			buffer.WriteByte(',')
		}
		name, err := json.Marshal(property.Name)
		if err != nil {
			return nil, err
		}
		buffer.Write(name)
		buffer.WriteByte(':')
		value, err := json.Marshal(property.Value)
		if err != nil {
			return nil, err
		}
		buffer.Write(value)
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

type visit struct {
	typeName reflect.Type
	pointer  uintptr
}

func Serialize(value any, excludes ...any) (string, error) {
	exclude := any(nil)
	if len(excludes) > 0 {
		exclude = excludes[0]
	}
	excludeTree, err := normalizeExcludes(exclude)
	if err != nil {
		return "", err
	}
	return serializeValue(reflect.ValueOf(value), excludeTree, make(map[visit]bool))
}

func serializeValue(
	value reflect.Value,
	excludes map[string]any,
	visiting map[visit]bool,
) (string, error) {
	if !value.IsValid() {
		return "null", nil
	}
	if value.CanInterface() {
		switch value := value.Interface().(type) {
		case Undefined:
			return "null", nil
		case Hole:
			return "", nil
		case JSString:
			return quoteJSUnits(value), nil
		case JSObject:
			return serializeProperties(value.Properties, excludes, visiting)
		case *JSObject:
			if value == nil {
				return "null", nil
			}
			leave, err := enterVisit(reflect.ValueOf(value), visiting)
			if err != nil {
				return "", err
			}
			defer leave()
			return serializeProperties(value.Properties, excludes, visiting)
		}
	}

	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return "null", nil
		}
		if value.Kind() == reflect.Pointer {
			leave, err := enterVisit(value, visiting)
			if err != nil {
				return "", err
			}
			defer leave()
		}
		value = value.Elem()
	}

	switch value.Kind() {
	case reflect.Bool:
		return strconv.FormatBool(value.Bool()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return jsNumberToString(float64(value.Int())), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr:
		return jsNumberToString(float64(value.Uint())), nil
	case reflect.Float32, reflect.Float64:
		number := value.Float()
		if math.IsNaN(number) || math.IsInf(number, 0) {
			return "null", nil
		}
		return jsNumberToString(number), nil
	case reflect.String:
		return quoteJSString(value.String()), nil
	case reflect.Array:
		return serializeArray(value, excludes, visiting)
	case reflect.Slice:
		if value.IsNil() {
			return "null", nil
		}
		leave, err := enterVisit(value, visiting)
		if err != nil {
			return "", err
		}
		defer leave()
		return serializeArray(value, excludes, visiting)
	case reflect.Map:
		if value.IsNil() {
			return "null", nil
		}
		if value.Type().Key().Kind() != reflect.String {
			return "", fmt.Errorf("serialize map key %s is not a string", value.Type().Key())
		}
		leave, err := enterVisit(value, visiting)
		if err != nil {
			return "", err
		}
		defer leave()
		properties := make([]Property, 0, value.Len())
		iterator := value.MapRange()
		for iterator.Next() {
			properties = append(properties, Property{
				Name: iterator.Key().String(), Value: iterator.Value().Interface(),
			})
		}
		return serializeProperties(properties, excludes, visiting)
	case reflect.Struct:
		return serializeProperties(structProperties(value), excludes, visiting)
	default:
		return "", fmt.Errorf("serialize unsupported type %s", value.Type())
	}
}

func serializeArray(
	value reflect.Value,
	excludes map[string]any,
	visiting map[visit]bool,
) (string, error) {
	parts := make([]string, value.Len())
	for i := 0; i < value.Len(); i++ {
		part, err := serializeValue(value.Index(i), excludes, visiting)
		if err != nil {
			return "", err
		}
		parts[i] = part
	}
	return "[" + strings.Join(parts, ",") + "]", nil
}

func serializeProperties(
	properties []Property,
	excludes map[string]any,
	visiting map[visit]bool,
) (string, error) {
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
		serialized, err := serializeValue(
			reflect.ValueOf(latest[name]), nested, visiting,
		)
		if err != nil {
			return "", fmt.Errorf("serialize property %q: %w", name, err)
		}
		parts[i] = `"` + name + `":` + serialized
	}
	return "{" + strings.Join(parts, ",") + "}", nil
}

func structProperties(value reflect.Value) []Property {
	fields := reflect.VisibleFields(value.Type())
	properties := make([]Property, 0, len(fields))
	for _, fieldType := range fields {
		if !fieldType.IsExported() {
			continue
		}
		name, options, _ := strings.Cut(fieldType.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		fieldValue, err := value.FieldByIndexErr(fieldType.Index)
		if err != nil {
			continue
		}
		fieldKind := fieldType.Type.Kind()
		if fieldKind == reflect.Pointer {
			fieldKind = fieldType.Type.Elem().Kind()
		}
		if fieldType.Anonymous && name == "" && fieldKind == reflect.Struct {
			continue
		}
		if strings.Contains(","+options+",", ",omitempty,") &&
			isEmptyJSONValue(fieldValue) {
			continue
		}
		if name == "" {
			name = fieldType.Name
		}
		properties = append(properties, Property{
			Name: name, Value: fieldValue.Interface(),
		})
	}
	return properties
}

func isEmptyJSONValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32,
		reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Interface, reflect.Pointer:
		return value.IsZero()
	default:
		return false
	}
}

func enterVisit(value reflect.Value, visiting map[visit]bool) (func(), error) {
	pointer := value.Pointer()
	if pointer == 0 {
		return func() {}, nil
	}
	key := visit{typeName: value.Type(), pointer: pointer}
	if visiting[key] {
		return nil, fmt.Errorf("serialize cyclic value of type %s", value.Type())
	}
	visiting[key] = true
	return func() { delete(visiting, key) }, nil
}

func normalizeExcludes(value any) (map[string]any, error) {
	result := make(map[string]any)
	if value == nil {
		return result, nil
	}
	if err := mergeExcludes(
		result,
		reflect.ValueOf(value),
		make(map[visit]bool),
	); err != nil {
		return nil, err
	}
	return result, nil
}

func mergeExcludes(
	target map[string]any,
	value reflect.Value,
	visiting map[visit]bool,
) error {
	for value.IsValid() && value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if !value.IsValid() {
		return nil
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		leave, err := enterVisit(value, visiting)
		if err != nil {
			return err
		}
		defer leave()
		return mergeExcludes(target, value.Elem(), visiting)
	}
	switch value.Kind() {
	case reflect.String:
		addExcludePath(target, value.String())
		return nil
	case reflect.Array:
		for i := 0; i < value.Len(); i++ {
			if err := mergeExcludes(target, value.Index(i), visiting); err != nil {
				return err
			}
		}
		return nil
	case reflect.Slice:
		if value.IsNil() {
			return nil
		}
		leave, err := enterVisit(value, visiting)
		if err != nil {
			return err
		}
		defer leave()
		for i := 0; i < value.Len(); i++ {
			if err := mergeExcludes(target, value.Index(i), visiting); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		if value.IsNil() {
			return nil
		}
		if value.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("exclude map key %s is not a string", value.Type().Key())
		}
		leave, err := enterVisit(value, visiting)
		if err != nil {
			return err
		}
		defer leave()
		iterator := value.MapRange()
		for iterator.Next() {
			name := iterator.Key().String()
			entry := iterator.Value()
			for entry.Kind() == reflect.Interface {
				if entry.IsNil() {
					break
				}
				entry = entry.Elem()
			}
			if entry.IsValid() && entry.Kind() == reflect.Bool {
				target[name] = entry.Bool()
				continue
			}
			nested := make(map[string]any)
			if err := mergeExcludes(nested, entry, visiting); err != nil {
				return fmt.Errorf("exclude property %q: %w", name, err)
			}
			target[name] = nested
		}
		return nil
	default:
		return fmt.Errorf("unsupported excludes type %s", value.Type())
	}
}

func addExcludePath(target map[string]any, path string) {
	parts := strings.Split(path, ".")
	current := target
	for _, part := range parts[:len(parts)-1] {
		nested, ok := current[part].(map[string]any)
		if !ok {
			nested = make(map[string]any)
			current[part] = nested
		}
		current = nested
	}
	current[parts[len(parts)-1]] = true
}

func compareUTF16(left, right string) int {
	if asciiText(left) && asciiText(right) {
		if strings.HasPrefix(left, right) || strings.HasPrefix(right, left) {
			return len(left) - len(right)
		}
		return strings.Compare(left, right)
	}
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

func asciiText(value string) bool {
	for index := range value {
		if value[index] >= 128 {
			return false
		}
	}
	return true
}

// ArrayIndex reads a property name that JavaScript orders as an array index.
func ArrayIndex(name string) (uint64, bool) {
	if name == "" || name != "0" && name[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(name, 10, 32)
	return index, err == nil && index < 0xffffffff
}

func CompareUTF16(left, right string) int {
	return compareUTF16(left, right)
}

func CompareJSUnits(left, right []uint16) int {
	for index := 0; index < min(len(left), len(right)); index++ {
		if left[index] < right[index] {
			return -1
		}
		if left[index] > right[index] {
			return 1
		}
	}
	return len(left) - len(right)
}

func quoteJSString(value string) string {
	return quoteJSUnits(utf16.Encode([]rune(value)))
}

func QuoteJSUnits(units []uint16) string {
	return quoteJSUnits(units)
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
