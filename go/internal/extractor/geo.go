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

// AcceptLanguage builds the Accept-Language header value.
//
// The first language keeps no quality, each later one gets a quality reduced
// by half its share of the list, and any language is accepted at 0.5.
func AcceptLanguage(languages []string) string {
	priorities := make([]string, 0, len(languages)+1)
	for index, language := range languages {
		if index == 0 {
			priorities = append(priorities, language)
			continue
		}
		percent := float64(index) * (1 / float64(len(languages)))
		quality := common.ToFixed(1-0.5*percent, 1)
		priorities = append(priorities, language+";q="+quality)
	}
	return strings.Join(append(priorities, "*;q=0.5"), ",")
}

// GeoPosition is a parsed exif GPSPosition.
type GeoPosition struct {
	Latitude  string
	Longitude string
}

// String renders the position the way log messages name it.
func (position GeoPosition) String() string {
	return position.Latitude + "/" + position.Longitude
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

// GeoURL builds the reverse lookup url.
func GeoURL(base string, position GeoPosition) string {
	return base + "/reverse?format=jsonv2&lat=" + position.Latitude +
		"&lon=" + position.Longitude + "&polygon_geojson=1"
}

// IsGeoResponseSuccessful accepts HTTP status codes from 100 through 299.
func IsGeoResponseSuccessful(statusCode int) bool {
	return statusCode >= 100 && statusCode < 300
}

// GeoBandwidthLimit is the status that stops every further lookup.
const GeoBandwidthLimit = 429
