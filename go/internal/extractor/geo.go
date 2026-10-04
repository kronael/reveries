package extractor

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// GeoLogModule is the @home-gallery/logger module name the geo reverse
// extractor logs under.
const GeoLogModule = "extractor.geoReverse"

// GeoReverseSuffix is the storage suffix of a stored lookup.
const GeoReverseSuffix = "geo-reverse.json"

// DefaultGeoURL is the public nominatim service.
const DefaultGeoURL = "https://nominatim.openstreetmap.org"

// DefaultAddressLanguages are the languages requested when none are set.
var DefaultAddressLanguages = []string{"en", "de"}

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

// SplitAddressLanguages accepts the comma separated form the configuration
// also allows.
func SplitAddressLanguages(languages string) []string {
	return strings.Split(languages, ",")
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

// IsGeoResponseSuccessful reports whether a response is used. The accepted
// range is wider than the media api client's: everything below 300 that is not
// an informational placeholder counts.
func IsGeoResponseSuccessful(statusCode int) bool {
	return statusCode >= 100 && statusCode < 300
}

// GeoBandwidthLimit is the status that stops every further lookup.
const GeoBandwidthLimit = 429

// GeoPassThrough reports whether an entry is forwarded without a lookup.
func GeoPassThrough(
	storage Storage,
	entry *Entry,
	position string,
	limitExceeded bool,
) bool {
	if limitExceeded {
		return true
	}
	if storage.HasFile(entry, GeoReverseSuffix) {
		return true
	}
	return position == ""
}

// GeoReverseOptions configures the geo reverse extractor.
type GeoReverseOptions struct {
	URL              string
	AddressLanguages []string
}

// GeoReverse looks up an address for each entry that carries a position.
type GeoReverse struct {
	storage        Storage
	options        GeoReverseOptions
	client         *http.Client
	log            LogSink
	acceptLanguage string
	limitExceeded  bool
}

func NewGeoReverse(
	storage Storage,
	options GeoReverseOptions,
	client *http.Client,
	log LogSink,
) *GeoReverse {
	if len(options.AddressLanguages) == 0 {
		options.AddressLanguages = DefaultAddressLanguages
	}
	if options.URL == "" {
		options.URL = DefaultGeoURL
	}
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}

	reverse := &GeoReverse{
		storage:        storage,
		options:        options,
		client:         client,
		log:            log,
		acceptLanguage: AcceptLanguage(options.AddressLanguages),
	}
	if log != nil {
		log.Debug(fmt.Sprintf(
			"Use geo server %s with languages %s",
			options.URL, strings.Join(options.AddressLanguages, ","),
		))
	}
	return reverse
}

// LimitExceeded reports whether the service refused further lookups.
func (reverse *GeoReverse) LimitExceeded() bool {
	return reverse.limitExceeded
}

// Process looks one entry up unless it is passed through. Every failure is
// logged and skipped so the pipeline continues.
func (reverse *GeoReverse) Process(entry *Entry, position string) {
	if GeoPassThrough(reverse.storage, entry, position, reverse.limitExceeded) {
		return
	}

	parsed, ok := ParseGeoPosition(position)
	if !ok {
		if parsed.Latitude == "" {
			reverse.logWarn(fmt.Sprintf(
				"Invalid geo position of %s: %s. Expecting space separated lat lon values",
				entry, position,
			))
			return
		}
		reverse.logWarn(fmt.Sprintf(
			"Invalid geo position values of %s: %s", entry, position,
		))
		return
	}

	url := GeoURL(reverse.options.URL, parsed)
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return
	}
	request.Header.Set("User-Agent", "home-gallery/1.0.0")
	request.Header.Set("Accept-Language", reverse.acceptLanguage)

	response, err := reverse.client.Do(request)
	if err != nil {
		reverse.logError(fmt.Sprintf(
			"Could not query geo reverse of %s for %s by URL %s: %s",
			entry, parsed, url, common.JSError(err),
		))
		return
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)

	if !IsGeoResponseSuccessful(response.StatusCode) {
		if response.StatusCode == GeoBandwidthLimit {
			reverse.logWarn("Bandwidth limit exceeded. Stop querying geo data")
			reverse.limitExceeded = true
			return
		}
		reverse.logWarn(fmt.Sprintf(
			"Could not query geo reverse of %s for %s by URL %s: "+
				"response code is %d with body %s)",
			entry, parsed, url, response.StatusCode,
			strings.ReplaceAll(string(body), "\n", `\n`),
		))
		return
	}

	data, err := ParseResponseBody(body)
	if err != nil {
		reverse.logWarn(fmt.Sprintf(
			"Could not parse request body of %s for %s by URL %s: %s",
			entry, parsed, url, common.JSError(err),
		))
		return
	}

	if err := reverse.storage.WriteFile(entry, GeoReverseSuffix, data); err != nil {
		reverse.logError(fmt.Sprintf(
			"Could write geo reverse of %s for %s: %s", entry, parsed, common.JSError(err),
		))
		return
	}
	reverse.logDebug(fmt.Sprintf(
		"Successful geo reverse lookup for %s for %s: %s",
		entry, parsed, describeAddress(data),
	))
}

// describeAddress renders the summary the success message carries.
func describeAddress(data any) string {
	object, _ := data.(map[string]any)
	osmType := jsPropertyString(object, "osm_type")
	address, _ := object["address"].(map[string]any)

	// The city and country are filtered by truthiness, so an absent field
	// disappears rather than rendering as undefined. The country code is
	// interpolated directly and does render as undefined.
	parts := []string{}
	for _, name := range []string{"city", "country"} {
		if value, ok := address[name]; ok && truthyJSValue(value) {
			parts = append(parts, jsPropertyString(address, name))
		}
	}
	code := jsPropertyString(address, "country_code")
	if code != "undefined" {
		code = strings.ToUpper(code)
	}
	return osmType + " at " + strings.Join(parts, ", ") + " (" + code + ")"
}

// truthyJSValue mirrors the truthiness test the address filter applies.
func truthyJSValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != ""
	case float64:
		return typed != 0 && !math.IsNaN(typed)
	default:
		return true
	}
}

func jsPropertyString(object map[string]any, name string) string {
	if object == nil {
		return "undefined"
	}
	value, ok := object[name]
	if !ok {
		return "undefined"
	}
	text, ok := value.(string)
	if !ok {
		return "undefined"
	}
	return text
}

func (reverse *GeoReverse) logDebug(message string) {
	if reverse.log != nil {
		reverse.log.Debug(message)
	}
}

func (reverse *GeoReverse) logWarn(message string) {
	if reverse.log != nil {
		reverse.log.Warn(message)
	}
}

func (reverse *GeoReverse) logError(message string) {
	if reverse.log != nil {
		reverse.log.Error(message)
	}
}
