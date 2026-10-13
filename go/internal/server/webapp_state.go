package server

import "github.com/reveries-gallery/reveries/go/internal/common"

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
	disabled, _ := propertyValue(webapp, "disabled").([]string)
	if disabled == nil {
		disabled = []string{}
	}
	listed := make([]any, len(sources))
	for index, source := range sources {
		listed[index] = &common.JSObject{Properties: []common.Property{
			{Name: "indexName", Value: source.IndexName},
			{Name: "downloadable", Value: true},
		}}
	}

	state := withProperty(webapp, "title", title)
	state = withProperty(state, "disabled", disabled)
	return withProperty(state, "sources", listed)
}
