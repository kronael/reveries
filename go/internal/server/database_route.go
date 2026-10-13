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

// FilterDatabase reports the database with its entries replaced by the ones a
// query kept, leaving every other property in place.
func FilterDatabase(database *common.JSObject, filtered []any) *common.JSObject {
	return withProperty(database, "data", filtered)
}
