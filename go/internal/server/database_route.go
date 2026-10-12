package server

import "github.com/reveries-gallery/reveries/go/internal/common"

// DatabaseLogModule is the @home-gallery/logger module name the database route
// logs under.
const DatabaseLogModule = "server.api.database"

// DatabaseNotLoadedMessage is sent while the database is still being read.
const DatabaseNotLoadedMessage = "Database file is not loaded yet."

// DatabasePaginated reports whether a request asks for a page. An absent or
// empty parameter is not a request for one, so a whole database is sent.
func DatabasePaginated(offset, limit any) bool {
	return common.JSTruthy(offset) || common.JSTruthy(limit)
}

// DatabaseResponseBody builds the body a database request answers with.
//
// The paged response names its limit and offset before spreading the database
// over them, so a database carrying those keys wins, and the filtered entries
// are written last.
func DatabaseResponseBody(
	database *common.JSObject,
	entries []any,
	page DatabasePage,
	paginated bool,
) *common.JSObject {
	if !paginated {
		return withProperty(database, "data", entries)
	}

	body := &common.JSObject{}
	body.Properties = append(body.Properties,
		common.Property{Name: "type", Value: propertyValue(database, "type")},
		common.Property{Name: "limit", Value: page.Limit},
		common.Property{Name: "offset", Value: page.Offset},
	)
	for _, property := range database.Properties {
		body = withProperty(body, property.Name, property.Value)
	}
	return withProperty(body, "data", entries)
}

// SliceEntries reports the page of entries a request asked for.
func SliceEntries(entries []any, page DatabasePage) []any {
	length := float64(len(entries))
	start := page.Offset
	if start > length {
		start = length
	}
	end := start + page.Limit
	if end > length {
		end = length
	}
	if end < start {
		end = start
	}
	return entries[int(start):int(end)]
}

// withProperty sets a property, keeping its position when it already exists.
func withProperty(object *common.JSObject, name string, value any) *common.JSObject {
	result := &common.JSObject{Properties: make([]common.Property, len(object.Properties))}
	copy(result.Properties, object.Properties)

	for index, property := range result.Properties {
		if property.Name == name {
			result.Properties[index].Value = value
			return result
		}
	}
	result.Properties = append(result.Properties, common.Property{Name: name, Value: value})
	return result
}

func propertyValue(object *common.JSObject, name string) any {
	for _, property := range object.Properties {
		if property.Name == name {
			return property.Value
		}
	}
	return common.Undefined{}
}

// FirstEntriesCacheKey builds the key the first entries are cached under.
//
// The key carries the moment it was built, so it is different on every call
// and the cache can never be hit. See BUGS.md RV21.
func FirstEntriesCacheKey(username string, count float64, now string) string {
	return "firstEntries:" + username + ":" + common.JSNumberToString(count) + now
}

// FirstEntries reports the leading entries of a filtered database, which the
// share pages render before the browser has loaded anything.
//
// An empty database short circuits before the filter runs, and a filter
// failure yields no entries rather than an error.
func FirstEntries[Entry any](
	entries []Entry,
	count float64,
	filter func([]Entry) ([]Entry, error),
) []Entry {
	if len(entries) == 0 {
		return []Entry{}
	}

	filtered, err := filter(entries)
	if err != nil {
		return []Entry{}
	}
	if float64(len(filtered)) < count {
		count = float64(len(filtered))
	}
	if count < 0 {
		count = 0
	}
	return filtered[:int(count)]
}

// FilterDatabase reports the database with its entries replaced by the ones a
// query kept, leaving every other property in place.
func FilterDatabase(database *common.JSObject, filtered []any) *common.JSObject {
	return withProperty(database, "data", filtered)
}
