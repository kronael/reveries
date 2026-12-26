package server

import "github.com/kronael/reveries/go/internal/common"

const defaultWebappTitle = "Reveries"

func StaticWebappState(
	webapp *common.JSObject,
	sources []DownloadableSource,
) *common.JSObject {
	if webapp == nil {
		webapp = &common.JSObject{}
	}

	title, _ := propertyValue(webapp, "title").(string)
	if title == "" {
		title = defaultWebappTitle
	}
	listed := make([]any, len(sources))
	for index, source := range sources {
		listed[index] = &common.JSObject{Properties: []common.Property{
			{Name: "indexName", Value: source.IndexName},
			{Name: "downloadable", Value: true},
		}}
	}

	state := withProperty(webapp, "title", title)
	return withProperty(state, "sources", listed)
}
