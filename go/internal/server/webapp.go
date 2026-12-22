package server

import (
	"regexp"
	"strings"
)

var baseTag = regexp.MustCompile(`<base href="[^"]*">`)

const webappStateTag = `<script id="gallery" type="application/json">`

const webappPolicy = "default-src 'none'; script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: https://*.tile.openstreetmap.org; " +
	"manifest-src 'self'; font-src 'self'; media-src 'self'; connect-src 'self'; base-uri 'self'; " +
	"form-action 'self'; frame-ancestors 'none'"

// WebappLogModule is the @home-gallery/logger module name the webapp route
// logs under.
const WebappLogModule = "server.webapp"

// WebappHeaders are the response headers of the index page. The page is never
// cached, so a redeployed webapp is picked up on the next request.
func WebappHeaders() [][2]string {
	return [][2]string{
		{"Content-Type", "text/html; charset=utf-8"},
		{"Cache-Control", "no-store, no-cache"},
		{"Content-Security-Policy", webappPolicy},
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

// IsIndex reports whether a request path is the index page, which the static
// assets never serve.
func IsIndex(path string) bool {
	return path == "/" || path == "/index.html"
}

// BrowserBasePath gives a base path its leading and trailing slash. A path
// with a scheme, such as http://example.com/gallery, keeps its start.
func BrowserBasePath(basePath string) string {
	path := basePath
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") && !strings.Contains(path, "://") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return path
}

// RouterPrefix is the path the router mounts under: the base path without its
// trailing slash, except for the root.
func RouterPrefix(basePath string) string {
	path := BrowserBasePath(basePath)
	if len(path) >= 2 && path[len(path)-2] != '/' {
		return strings.TrimSuffix(path, "/")
	}
	return path
}

// RelativeBase points a page back at the application root from the requested
// path, so the gallery works behind a proxy that strips a prefix: "/" and
// "/view" give "./", "/view/abc" gives "../".
func RelativeBase(path string) string {
	depth := strings.Count(strings.TrimPrefix(path, "/"), "/")
	if depth == 0 {
		return "./"
	}
	return strings.Repeat("../", depth)
}

// InjectWebapp rewrites the index page for one request.
//
// Each replacement hits the first occurrence only. The first base tag is
// rewritten whatever it holds, and a base path of "/" or none leaves the
// shipped document alone. The remote console script is injected relative, so
// it resolves against the base like every other URL.
func InjectWebapp(html string, state WebappState) string {
	if state.BasePath != "" && state.BasePath != "/" {
		if span := baseTag.FindStringIndex(html); span != nil {
			html = html[:span[0]] + `<base href="` + state.BasePath + `">` +
				html[span[1]:]
		}
	}
	if state.InjectRemoteConsole {
		html = strings.Replace(
			html, "</head>", `<script src="remote-console.js"></script></head>`, 1,
		)
	}
	return strings.Replace(
		html, webappStateTag+"{}</script>", webappStateTag+state.SerializedState+"</script>", 1,
	)
}
