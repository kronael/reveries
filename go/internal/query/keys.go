package query

var keyAliases = map[string]string{
	"y":      "year",
	"m":      "month",
	"d":      "day",
	"H":      "hour",
	"M":      "minute",
	"lat":    "latitude",
	"lon":    "longitude",
	"lng":    "longitude",
	"street": "road",
}

var aliasKeys = []string{"y", "m", "d", "H", "M", "lat", "lon", "lng", "street"}

var numericKeys = append(
	append([]string{}, DateKeys...),
	"latitude", "longitude", "filesize", "height", "width", "ratio",
	"duration", "iso",
)

var rangeKeys = append(append([]string{}, numericKeys...), "date")

var textKeys = []string{
	"road", "person", "id", "type", "index", "file", "filename", "path", "ext", "model",
	"make", "description", "country", "state", "city", "tag", "object", "text",
}

var keyValueKeys = append(append([]string{}, numericKeys...), textKeys...)
