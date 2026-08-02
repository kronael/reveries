package common

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

var decimalNumberPattern = regexp.MustCompile(
	`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`,
)

func jsToNumber(value string) float64 {
	value = strings.TrimFunc(value, isJSSpace)
	if value == "" {
		return 0
	}

	if value == "Infinity" || value == "+Infinity" {
		return math.Inf(1)
	}
	if value == "-Infinity" {
		return math.Inf(-1)
	}

	if number, ok := parseNonDecimalInteger(value); ok {
		return number
	}
	if !decimalNumberPattern.MatchString(value) {
		return math.NaN()
	}

	number, err := strconv.ParseFloat(value, 64)
	if err != nil && !strings.Contains(err.Error(), "value out of range") {
		return math.NaN()
	}
	return number
}

func JSToNumber(value string) float64 {
	return jsToNumber(value)
}

func parseNonDecimalInteger(value string) (float64, bool) {
	if len(value) < 3 || value[0] != '0' {
		return 0, false
	}

	base := 0
	switch value[1] {
	case 'b', 'B':
		base = 2
	case 'o', 'O':
		base = 8
	case 'x', 'X':
		base = 16
	default:
		return 0, false
	}

	number := new(big.Int)
	if _, ok := number.SetString(value[2:], base); !ok {
		return math.NaN(), true
	}
	result, _ := number.Float64()
	return result, true
}

func isJSSpace(r rune) bool {
	switch r {
	case '\u0009', '\u000a', '\u000b', '\u000c', '\u000d', '\u0020',
		'\u00a0', '\u1680', '\u2000', '\u2001', '\u2002', '\u2003',
		'\u2004', '\u2005', '\u2006', '\u2007', '\u2008', '\u2009',
		'\u200a', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000',
		'\ufeff':
		return true
	default:
		return false
	}
}

func jsNumberTruthy(value float64) bool {
	return value != 0 && !math.IsNaN(value)
}

func jsNumberToString(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case value == 0:
		return "0"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	}

	negative := math.Signbit(value)
	mantissa := strconv.FormatFloat(math.Abs(value), 'e', -1, 64)
	exponentIndex := strings.IndexByte(mantissa, 'e')
	digits := strings.Replace(mantissa[:exponentIndex], ".", "", 1)
	exponent, _ := strconv.Atoi(mantissa[exponentIndex+1:])
	point := exponent + 1

	var result string
	switch {
	case len(digits) <= point && point <= 21:
		result = digits + strings.Repeat("0", point-len(digits))
	case 0 < point && point <= 21:
		result = digits[:point] + "." + digits[point:]
	case -6 < point && point <= 0:
		result = "0." + strings.Repeat("0", -point) + digits
	default:
		exponent = point - 1
		result = digits[:1]
		if len(digits) > 1 {
			result += "." + digits[1:]
		}
		sign := "+"
		if exponent < 0 {
			sign = "-"
			exponent = -exponent
		}
		result += "e" + sign + strconv.Itoa(exponent)
	}
	if negative {
		result = "-" + result
	}
	return result
}

func JSNumberToString(value float64) string {
	return jsNumberToString(value)
}

func jsToFixed(value float64, digits int) string {
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) >= 1e21 {
		return jsNumberToString(value)
	}

	negative := value < 0
	value = math.Abs(value)
	scaled := new(big.Rat).SetFloat64(value)
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	scaled.Mul(scaled, new(big.Rat).SetInt(factor))
	integer := new(big.Int)
	remainder := new(big.Int)
	integer.QuoRem(scaled.Num(), scaled.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(scaled.Denom()) >= 0 {
		integer.Add(integer, big.NewInt(1))
	}

	result := integer.String()
	if digits > 0 {
		for len(result) <= digits {
			result = "0" + result
		}
		point := len(result) - digits
		result = result[:point] + "." + result[point:]
	}
	if negative {
		result = "-" + result
	}
	return result
}

// ToInt32 is the ECMAScript abstract operation every bitwise operator applies
// to its operands: NaN and the infinities become zero, and the truncated value
// wraps modulo 2^32 into a signed 32-bit integer.
func ToInt32(value float64) int32 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}

	truncated := math.Trunc(value)
	wrapped := math.Mod(truncated, 4294967296)
	if wrapped < 0 {
		wrapped += 4294967296
	}
	return int32(uint32(wrapped))
}

// ToUint32 is the unsigned counterpart used by the >>> operator.
func ToUint32(value float64) uint32 {
	return uint32(ToInt32(value))
}

// ShiftLeft mirrors the JavaScript << operator, including its shift count mask.
func ShiftLeft(value, count float64) float64 {
	return float64(ToInt32(value) << (ToUint32(count) & 31))
}

// BitwiseAnd mirrors the JavaScript & operator.
func BitwiseAnd(left, right float64) float64 {
	return float64(ToInt32(left) & ToInt32(right))
}

// ToFixed mirrors Number.prototype.toFixed for the digit counts the gallery
// uses. JavaScript rounds the exact binary value half away from zero, which
// strconv does not do, so the value is rounded as a rational.
func ToFixed(value float64, digits int) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	}
	if math.Abs(value) >= 1e21 {
		return jsNumberToString(value)
	}

	rational := new(big.Rat).SetFloat64(value)
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	scaled := new(big.Rat).Mul(rational, new(big.Rat).SetInt(scale))

	numerator := new(big.Int).Set(scaled.Num())
	denominator := scaled.Denom()
	negative := numerator.Sign() < 0
	numerator.Abs(numerator)

	quotient, remainder := new(big.Int).QuoRem(numerator, denominator, new(big.Int))
	// Ties round away from zero rather than to even.
	if new(big.Int).Lsh(remainder, 1).Cmp(denominator) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}

	text := quotient.String()
	if digits > 0 {
		for len(text) <= digits {
			text = "0" + text
		}
		text = text[:len(text)-digits] + "." + text[len(text)-digits:]
	}
	// A negative value keeps its sign even when it rounds to zero, but
	// negative zero itself does not.
	if negative || value < 0 {
		text = "-" + text
	}
	return text
}

// JSTruthy mirrors the ToBoolean abstract operation for decoded JSON values.
func JSTruthy(value any) bool {
	switch typed := value.(type) {
	case nil, Undefined:
		return false
	case bool:
		return typed
	case float64:
		return typed != 0 && !math.IsNaN(typed)
	case string:
		return typed != ""
	default:
		return true
	}
}

// JSLength reports the length property JavaScript exposes on strings and
// arrays. Every other value has none.
func JSLength(value any) (int, bool) {
	switch typed := value.(type) {
	case string:
		return len(utf16.Encode([]rune(typed))), true
	case []any:
		return len(typed), true
	default:
		return 0, false
	}
}

// JSProperty reads a property, reporting an absent one as undefined.
func JSProperty(object map[string]any, name string) any {
	value, exists := object[name]
	if !exists {
		return Undefined{}
	}
	return value
}
