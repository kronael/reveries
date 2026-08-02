package parity

import (
	"encoding/hex"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

type Undefined struct{}

func CanonicalJSON(value any) string {
	var output strings.Builder
	writeCanonical(&output, reflect.ValueOf(value))
	return output.String()
}

func writeCanonical(output *strings.Builder, value reflect.Value) {
	if !value.IsValid() {
		output.WriteString("null")
		return
	}
	if value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			output.WriteString("null")
			return
		}
		writeCanonical(output, value.Elem())
		return
	}
	if value.Type() == reflect.TypeFor[Undefined]() {
		output.WriteString(`{"$undefined":true}`)
		return
	}
	switch value.Kind() {
	case reflect.Bool:
		output.WriteString(strconv.FormatBool(value.Bool()))
	case reflect.String:
		output.WriteString(strconv.Quote(value.String()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		writeNumber(output, float64(value.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		writeNumber(output, float64(value.Uint()))
	case reflect.Float32, reflect.Float64:
		writeNumber(output, value.Convert(reflect.TypeFor[float64]()).Float())
	case reflect.Slice:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			output.WriteString(`{"$bytes":"`)
			output.WriteString(hex.EncodeToString(value.Bytes()))
			output.WriteString(`"}`)
			return
		}
		writeArray(output, value)
	case reflect.Array:
		writeArray(output, value)
	case reflect.Map:
		writeMap(output, value)
	case reflect.Struct:
		writeStruct(output, value)
	default:
		panic(fmt.Sprintf("unsupported canonical value %s", value.Type()))
	}
}

func writeNumber(output *strings.Builder, value float64) {
	output.WriteString(`{"$f64":"`)
	output.WriteString(Float64Hex(value))
	output.WriteString(`"}`)
}

func writeArray(output *strings.Builder, value reflect.Value) {
	output.WriteByte('[')
	for index := 0; index < value.Len(); index++ {
		if index > 0 {
			output.WriteByte(',')
		}
		writeCanonical(output, value.Index(index))
	}
	output.WriteByte(']')
}

func writeMap(output *strings.Builder, value reflect.Value) {
	if value.Type().Key().Kind() != reflect.String {
		panic(fmt.Sprintf("unsupported canonical map key %s", value.Type().Key()))
	}
	keys := make([]string, 0, value.Len())
	for _, key := range value.MapKeys() {
		keys = append(keys, key.String())
	}
	sortJSKeys(keys)
	output.WriteByte('{')
	for index, key := range keys {
		if index > 0 {
			output.WriteByte(',')
		}
		output.WriteString(strconv.Quote(key))
		output.WriteByte(':')
		mapKey := reflect.ValueOf(key).Convert(value.Type().Key())
		writeCanonical(output, value.MapIndex(mapKey))
	}
	output.WriteByte('}')
}

func writeStruct(output *strings.Builder, value reflect.Value) {
	fields := make(map[string]reflect.Value)
	typeOf := value.Type()
	for index := 0; index < value.NumField(); index++ {
		field := typeOf.Field(index)
		if !field.IsExported() {
			continue
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = value.Field(index)
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sortJSKeys(keys)
	output.WriteByte('{')
	for index, key := range keys {
		if index > 0 {
			output.WriteByte(',')
		}
		output.WriteString(strconv.Quote(key))
		output.WriteByte(':')
		writeCanonical(output, fields[key])
	}
	output.WriteByte('}')
}

func sortJSKeys(keys []string) {
	sort.Slice(keys, func(left, right int) bool {
		leftIndex, leftOK := arrayIndex(keys[left])
		rightIndex, rightOK := arrayIndex(keys[right])
		if leftOK != rightOK {
			return leftOK
		}
		if leftOK {
			return leftIndex < rightIndex
		}
		return compareUTF16(keys[left], keys[right]) < 0
	})
}

func arrayIndex(value string) (uint64, bool) {
	if value == "" || value != "0" && value[0] == '0' {
		return 0, false
	}
	index, err := strconv.ParseUint(value, 10, 32)
	return index, err == nil && index < 0xffffffff
}

func compareUTF16(left, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	length := min(len(leftUnits), len(rightUnits))
	for index := 0; index < length; index++ {
		if leftUnits[index] < rightUnits[index] {
			return -1
		}
		if leftUnits[index] > rightUnits[index] {
			return 1
		}
	}
	return len(leftUnits) - len(rightUnits)
}
