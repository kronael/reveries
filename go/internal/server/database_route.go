package server

import "github.com/kronael/reveries/go/internal/common"

// DatabaseNotLoadedMessage is sent while the database is still being read.
const DatabaseNotLoadedMessage = "The gallery is starting. Try again in a minute."

// DatabaseResponseBody builds the body a database request answers with.
//
// The paged response names its limit and offset before spreading the database
// over them, so a database carrying those keys wins, and the filtered entries
// are written last.
func DatabaseResponseBody(
	database *common.JSObject,
	entries []any,
	offset int,
	limit int,
	paginated bool,
) *common.JSObject {
	if !paginated {
		return withProperty(database, "data", entries)
	}

	body := &common.JSObject{}
	body.Properties = append(body.Properties,
		common.Property{Name: "type", Value: propertyValue(database, "type")},
		common.Property{Name: "limit", Value: limit},
		common.Property{Name: "offset", Value: offset},
	)
	for _, property := range database.Properties {
		body = withProperty(body, property.Name, property.Value)
	}
	return withProperty(body, "data", entries)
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
