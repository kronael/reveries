package server

import "strings"

// WebappLogModule is the @home-gallery/logger module name the webapp route
// logs under.
const WebappLogModule = "server.webapp"

// WebappHeaders are the response headers of the index page. The page is never
// cached, so a redeployed webapp is picked up on the next request.
func WebappHeaders() [][2]string {
	return [][2]string{
		{"Content-Type", "text/html; charset=utf-8"},
		{"Cache-Control", "no-store, no-cache"},
	}
}

// WebappState is the per request state injected into the index page.
//
// SerializedState arrives already rendered: the state object is assembled by
// the middleware chain, and its JSON rendering is a separate contract.
type WebappState struct {
	BasePath            string
	InjectRemoteConsole bool
	SerializedState     string
}

// InjectWebapp rewrites the index page for one request.
//
// Each replacement hits the first occurrence only, and a base path of "/" is
// left alone so the shipped document keeps its root base.
func InjectWebapp(html string, state WebappState) string {
	if state.BasePath != "" && state.BasePath != "/" {
		html = strings.Replace(
			html, `<base href="/">`, `<base href="`+state.BasePath+`">`, 1,
		)
	}
	if state.InjectRemoteConsole {
		html = strings.Replace(
			html, "</head>", `<script src="/remote-console.js"></script></head>`, 1,
		)
	}
	return strings.Replace(
		html, "window.__homeGallery={}", "window.__homeGallery="+state.SerializedState, 1,
	)
}
