package extractor

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

// gpsNumericTags are read numerically because their printed form rounds the
// seconds, losing precision the pipeline stores.
var gpsNumericTags = []string{"GPSLatitude", "GPSLongitude", "GPSPosition"}

// ReadExifTags runs the given exiftool on a file and returns its tags.
//
// The coordinates are read a second time with numeric output, because their
// printed degrees, minutes and seconds are rounded.
func ReadExifTags(exiftool, file string) (map[string]any, error) {
	tags, err := runExifTool(exiftool, []string{"-json", "-struct", file})
	if err != nil {
		return nil, err
	}

	arguments := []string{"-json", "-n"}
	for _, tag := range gpsNumericTags {
		arguments = append(arguments, "-"+tag)
	}
	numeric, err := runExifTool(exiftool, append(arguments, file))
	if err != nil {
		return tags, nil
	}
	for _, tag := range gpsNumericTags {
		if value, ok := numeric[tag]; ok {
			tags[tag] = value
		}
	}
	return tags, nil
}

func runExifTool(exiftool string, arguments []string) (map[string]any, error) {
	output, err := exec.Command(exiftool, arguments...).Output()
	if err != nil {
		return nil, err
	}

	var documents []map[string]any
	if err := json.Unmarshal(output, &documents); err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return map[string]any{}, nil
	}
	return documents[0], nil
}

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
