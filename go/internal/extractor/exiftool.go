package extractor

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// ExifFeatureTags are the tags the gallery pipeline reads from an extraction.
//
// Parity is gated on these rather than on the whole payload: the rest of the
// output carries file system state and the tool's own version, which change
// with the environment rather than with the port.
var ExifFeatureTags = []string{
	"Make",
	"Model",
	"ISO",
	"FNumber",
	"FocalLength",
	"ExposureTime",
	"GPSPosition",
	"GPSLatitude",
	"GPSLongitude",
	"ImageWidth",
	"ImageHeight",
	"Orientation",
	"MIMEType",
	"FileType",
}

// ExifDateTags are read but not compared: the reader the oracle uses infers a
// timezone from the coordinates and renders the date in it, which is its own
// behaviour rather than the binary's. See BUGS.md RV19.
var ExifDateTags = []string{"DateTimeOriginal", "CreateDate"}

// ExifVolatileTags carry environment state rather than media metadata.
var ExifVolatileTags = []string{
	"SourceFile",
	"ExifToolVersion",
	"Directory",
	"FileName",
	"FileSize",
	"FileModifyDate",
	"FileAccessDate",
	"FileInodeChangeDate",
	"FilePermissions",
}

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

// ExifFeatures selects the tags the pipeline reads, skipping the ones the
// file does not carry.
//
// Coordinates are converted from the degrees, minutes and seconds the binary
// prints into the decimal degrees the pipeline stores.
func ExifFeatures(tags map[string]any) map[string]any {
	features := map[string]any{}
	for _, name := range ExifFeatureTags {
		value, ok := tags[name]
		if !ok {
			continue
		}
		switch name {
		case "GPSLatitude", "GPSLongitude":
			if text, ok := value.(string); ok {
				if decimal, converted := ParseGPSCoordinate(text); converted {
					features[name] = decimal
					continue
				}
			}
		case "GPSPosition":
			if text, ok := value.(string); ok {
				if position, converted := ParseGPSPositionTag(text); converted {
					features[name] = position
					continue
				}
				// A numeric position already reads as a decimal pair.
				features[name] = strings.ReplaceAll(text, ", ", " ")
				continue
			}
		}
		features[name] = value
	}
	return features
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

// IsVolatileExifTag reports whether a tag describes the environment rather
// than the media.
func IsVolatileExifTag(name string) bool {
	for _, volatile := range ExifVolatileTags {
		if volatile == name {
			return true
		}
	}
	return false
}
