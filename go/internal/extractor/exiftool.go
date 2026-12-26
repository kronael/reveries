package extractor

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

var gpsCoordinatePattern = regexp.MustCompile(
	`^(\d+) deg (\d+)' ([0-9.]+)" ([NSEW])$`,
)

// ParseGPSCoordinate converts a printed coordinate into decimal degrees.
// A southern or western coordinate is negative.
func ParseGPSCoordinate(value string) (float64, bool) {
	match := gpsCoordinatePattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0, false
	}

	degrees, _ := strconv.ParseFloat(match[1], 64)
	minutes, _ := strconv.ParseFloat(match[2], 64)
	seconds, _ := strconv.ParseFloat(match[3], 64)
	decimal := degrees + minutes/60 + seconds/3600
	if match[4] == "S" || match[4] == "W" {
		decimal = -decimal
	}
	return decimal, true
}

// ParseGPSPositionTag converts a printed position into the space separated
// decimal pair the pipeline reads.
func ParseGPSPositionTag(value string) (string, bool) {
	latitude, longitude, found := strings.Cut(value, ", ")
	if !found {
		return "", false
	}
	first, ok := ParseGPSCoordinate(latitude)
	if !ok {
		return "", false
	}
	second, ok := ParseGPSCoordinate(longitude)
	if !ok {
		return "", false
	}
	return common.JSNumberToString(first) + " " + common.JSNumberToString(second), true
}
