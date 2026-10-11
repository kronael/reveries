package server

import (
	"slices"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

const defaultWebappTitle = "Home Gallery"

// StaticWebappState is the state every index page shares: the configured
// webapp section with title, disabled, pluginManager and sources set. A key
// the section already holds keeps its position, and the others follow in that
// order. The configured browser plugin URLs keep their order.
func StaticWebappState(
	webapp *common.JSObject,
	sources []DownloadableSource,
	plugins []string,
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
	state = withProperty(state, "pluginManager", &common.JSObject{
		Properties: []common.Property{{Name: "plugins", Value: plugins}},
	})
	return withProperty(state, "sources", listed)
}

// RequestWebappState adds what depends on the request to the static state:
// "pwa" joins the disabled list for a named user, and the first entries are
// attached.
func RequestWebappState(
	static *common.JSObject,
	username string,
	entries []any,
) *common.JSObject {
	state := static
	if username != "" {
		disabled, _ := propertyValue(static, "disabled").([]string)
		state = withProperty(state, "disabled", append(slices.Clone(disabled), "pwa"))
	}
	return withProperty(state, "entries", entries)
}
