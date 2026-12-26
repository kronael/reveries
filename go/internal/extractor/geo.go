package extractor

import (
	"math"
	"regexp"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

// GeoReverseSuffix is the storage suffix of a stored lookup.
const GeoReverseSuffix = "geo-reverse.json"

var geoPositionPattern = regexp.MustCompile(`^[-0-9+.eE]+ [-0-9+.eE]+$`)

// GeoPosition is a parsed exif GPSPosition.
type GeoPosition struct {
	Latitude  string
	Longitude string
}

// ParseGeoPosition converts an exif GPSPosition into the fixed point strings
// the request carries.
//
// Both coordinates are formatted before they are checked, so the validity test
// runs on the strings: a value that is not a number formats as NaN, and a
// position within a thousandth of the origin is discarded.
func ParseGeoPosition(position string) (GeoPosition, bool) {
	if !geoPositionPattern.MatchString(position) {
		return GeoPosition{}, false
	}

	parts := strings.Split(position, " ")
	latitude := common.ToFixed(common.JSToNumber(parts[0]), 7)
	longitude := common.ToFixed(common.JSToNumber(parts[1]), 7)

	parsed := GeoPosition{Latitude: latitude, Longitude: longitude}
	if latitude == "NaN" || longitude == "NaN" {
		return parsed, false
	}
	largest := math.Max(
		math.Abs(common.JSToNumber(latitude)),
		math.Abs(common.JSToNumber(longitude)),
	)
	if largest < 0.001 {
		return parsed, false
	}
	return parsed, true
}
