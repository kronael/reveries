package common

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var dateCodePattern = regexp.MustCompile(`%[dmbyYHMS]`)

var shortMonths = [...]string{
	"Jan", "Feb", "Mar", "Apr", "May", "Jun",
	"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
}

func HumanizeBytes(size float64) string {
	units := [...]string{"B", "KB", "MB", "GB", "TB", "PB"}
	unitIndex := 0
	for size > 786 && unitIndex < len(units)-1 {
		size /= 1024
		unitIndex++
	}
	digits := 0
	if unitIndex != 0 {
		digits = 1
	}
	return jsToFixed(size, digits) + units[unitIndex]
}

func HumanizeDuration(duration float64) string {
	hours := duration / 3600
	minutes := jsNumberToString(math.Floor(math.Mod(duration, 3600) / 60))
	seconds := jsToFixed(math.Mod(duration, 60), 0)
	if hours > 1 {
		return jsNumberToString(math.Floor(hours)) + ":" +
			strings.Repeat("0", max(0, 2-len(minutes))) + minutes + ":" +
			strings.Repeat("0", max(0, 2-len(seconds))) + seconds
	}
	return strings.Repeat("0", max(0, 2-len(minutes))) + minutes + ":" +
		strings.Repeat("0", max(0, 2-len(seconds))) + seconds
}

func FormatDate(format string, value any) string {
	if !dateTruthy(value) {
		return "Unkown"
	}
	date, valid := parseJSDate(value)
	return dateCodePattern.ReplaceAllStringFunc(format, func(code string) string {
		if !valid {
			switch code {
			case "%y":
				return "N"
			case "%b":
				return "undefined"
			default:
				return "NaN"
			}
		}
		switch code {
		case "%Y":
			return strconv.Itoa(date.Year())
		case "%y":
			year := strconv.Itoa(date.Year())
			if len(year) <= 2 {
				return ""
			}
			return year[2:min(4, len(year))]
		case "%m":
			return pad2(int(date.Month()))
		case "%b":
			return shortMonths[date.Month()-1]
		case "%d":
			return pad2(date.Day())
		case "%H":
			return pad2(date.Hour())
		case "%M":
			return pad2(date.Minute())
		default:
			return pad2(date.Second())
		}
	})
}

func dateTruthy(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case float64:
		return jsNumberTruthy(value)
	default:
		return true
	}
}

func parseJSDate(value any) (time.Time, bool) {
	switch value := value.(type) {
	case bool:
		if value {
			return time.UnixMilli(1).In(time.Local), true
		}
	case float64:
		if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 8.64e15 {
			return time.Time{}, false
		}
		return time.UnixMilli(int64(math.Trunc(value))).In(time.Local), true
	case string:
		return parseJSDateString(value)
	case time.Time:
		return value.In(time.Local), true
	}
	return time.Time{}, false
}

func parseJSDateString(value string) (time.Time, bool) {
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04",
	} {
		date, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return date.In(time.Local), true
		}
	}
	parts := strings.Split(value, "-")
	if len(parts) >= 1 && len(parts) <= 3 {
		year, err := strconv.Atoi(parts[0])
		if err == nil {
			month, day := 1, 1
			if len(parts) > 1 {
				month, err = strconv.Atoi(parts[1])
			}
			if err == nil && len(parts) > 2 {
				day, err = strconv.Atoi(parts[2])
			}
			if err == nil && month >= 1 && month <= 12 && day >= 1 && day <= 31 {
				return time.Date(
					year, time.Month(month), day, 0, 0, 0, 0, time.UTC,
				).In(time.Local), true
			}
		}
	}
	return time.Time{}, false
}

func pad2(value int) string {
	result := strconv.Itoa(value)
	if len(result) < 2 {
		return "0" + result
	}
	return result
}
