package common

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var dateCodePattern = regexp.MustCompile(`%[dmbyYHMS]`)
var localDateTimePattern = regexp.MustCompile(
	`^(\d{4})-(\d{1,2})-(\d{1,2})[T ](\d{2}):(\d{2})` +
		`(?::(\d{2})(?:\.(\d+))?)?$`,
)
var dateOnlyPattern = regexp.MustCompile(
	`^(\d{4})(?:-(\d{1,2})(?:-(\d{1,2}))?)?$`,
)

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
	if date, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return date.In(time.Local), true
	}
	if match := localDateTimePattern.FindStringSubmatch(value); match != nil {
		return parseLocalDateTime(match)
	}
	match := dateOnlyPattern.FindStringSubmatch(value)
	if match == nil {
		return time.Time{}, false
	}
	year, _ := strconv.Atoi(match[1])
	month, day := 1, 1
	if match[2] != "" {
		month, _ = strconv.Atoi(match[2])
	}
	if match[3] != "" {
		day, _ = strconv.Atoi(match[3])
	}
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}
	wall := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if match[2] == "" || len(match[2]) == 2 &&
		(match[3] == "" || len(match[3]) == 2) {
		return wall.In(time.Local), true
	}
	return resolveLocalWallTime(wall), true
}

func parseLocalDateTime(match []string) (time.Time, bool) {
	values := make([]int, 6)
	for index := range values {
		values[index], _ = strconv.Atoi(match[index+1])
	}
	year, month, day := values[0], values[1], values[2]
	hour, minute, second := values[3], values[4], values[5]
	nanosecond := 0
	if fraction := match[7]; fraction != "" {
		fraction = (fraction + "000000000")[:9]
		nanosecond, _ = strconv.Atoi(fraction)
	}
	if month < 1 || month > 12 || day < 1 || day > 31 ||
		hour < 0 || hour > 24 || minute < 0 || minute > 59 ||
		second < 0 || second > 59 ||
		hour == 24 && (minute != 0 || second != 0 || nanosecond != 0) {
		return time.Time{}, false
	}
	wall := time.Date(
		year, time.Month(month), day, hour, minute, second, nanosecond, time.UTC,
	)
	return resolveLocalWallTime(wall), true
}

func resolveLocalWallTime(wall time.Time) time.Time {
	offsets := make(map[int]bool)
	for _, nearby := range []time.Time{
		wall.Add(-24 * time.Hour),
		wall,
		wall.Add(24 * time.Hour),
	} {
		_, offset := nearby.In(time.Local).Zone()
		offsets[offset] = true
	}
	var earliest time.Time
	for offset := range offsets {
		candidate := wall.Add(-time.Duration(offset) * time.Second).In(time.Local)
		if !sameWallTime(candidate, wall) {
			continue
		}
		if earliest.IsZero() || candidate.Before(earliest) {
			earliest = candidate
		}
	}
	if !earliest.IsZero() {
		return earliest
	}
	_, offset := wall.Add(-24 * time.Hour).In(time.Local).Zone()
	return wall.Add(-time.Duration(offset) * time.Second).In(time.Local)
}

func sameWallTime(date, wall time.Time) bool {
	return date.Year() == wall.Year() && date.Month() == wall.Month() &&
		date.Day() == wall.Day() && date.Hour() == wall.Hour() &&
		date.Minute() == wall.Minute() && date.Second() == wall.Second() &&
		date.Nanosecond() == wall.Nanosecond()
}

func pad2(value int) string {
	result := strconv.Itoa(value)
	if len(result) < 2 {
		return "0" + result
	}
	return result
}
