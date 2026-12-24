package server

import (
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

var (
	trailingSlashPattern = regexp.MustCompile(`([^/])/$`)
	directoryPattern     = regexp.MustCompile(`^.*[/\\]`)
	shareIDPattern       = regexp.MustCompile(`^\w{4,40}$`)
	imagePreviewPattern  = regexp.MustCompile(`-image-preview-(\d+)\.`)
)

// MetaEntry is the database entry a share page describes.
type MetaEntry struct {
	ID           string
	Files        []string
	Previews     []string
	Model        string
	ISO          string
	ShutterSpeed string
	Aperture     string
	FocalLength  string
	Width        string
	Height       string
}

// MetaRequest is the incoming request a public url is derived from.
type MetaRequest struct {
	Protocol  string
	Host      string
	BasePath  string
	PublicURL string
}

// IsShareID reports whether a path parameter can address an entry.
func IsShareID(id string) bool {
	return shareIDPattern.MatchString(id)
}

// PublicURL derives the absolute url the meta tags point at, dropping a single
// trailing slash unless the url is only a slash.
func PublicURL(request MetaRequest) string {
	basePath := request.BasePath
	if basePath == "" {
		basePath = "/"
	}

	publicURL := request.PublicURL
	if publicURL == "" {
		publicURL = request.Protocol + "://" + request.Host + basePath
	}
	return trailingSlashPattern.ReplaceAllString(publicURL, "$1")
}

// SocialMetaTags renders escaped metadata for a share page. The largest image
// preview supplies the image URL.
func SocialMetaTags(entry MetaEntry, request MetaRequest) string {
	publicURL := PublicURL(request)

	title := "Photo"
	if len(entry.Files) > 0 && entry.Files[0] != "" {
		title = entry.Files[0]
	}
	title = directoryPattern.ReplaceAllString(title, "")

	description := describeEntry(entry)
	preview := LargestImagePreview(entry.Previews)

	id := entry.ID
	if len(id) > 7 {
		id = id[:7]
	}

	tags := []string{
		`<meta name="twitter:card" content="summary_large_image">`,
		`<meta property="og:type" content="article">`,
		`<meta property="og:title" content="` + html.EscapeString(title) + `">`,
		`<meta property="og:description" content="` + html.EscapeString(description) + `">`,
		`<meta property="og:image" content="` + html.EscapeString(publicURL+"/files/"+preview) + `"/>`,
		`<meta property="og:image:width" content="` + html.EscapeString(entry.Width) + `">`,
		`<meta property="og:image:height" content="` + html.EscapeString(entry.Height) + `"/>`,
		`<meta property="og:url" content="` + html.EscapeString(publicURL+"/share/"+id) + `"/>`,
	}
	return "  " + strings.Join(tags, "\n  ") + "\n"
}

func describeEntry(entry MetaEntry) string {
	parts := []string{}
	if entry.Model != "" {
		parts = append(parts, entry.Model)
	}
	if entry.ISO != "" {
		parts = append(parts, "ISO/"+entry.ISO)
	}
	if entry.ShutterSpeed != "" {
		parts = append(parts, entry.ShutterSpeed+"s")
	}
	if entry.Aperture != "" {
		parts = append(parts, "f/"+entry.Aperture)
	}
	if entry.FocalLength != "" {
		parts = append(parts, entry.FocalLength+"mm")
	}
	return strings.Join(parts, " | ")
}

// LargestImagePreview names the biggest still among previews, or nothing.
func LargestImagePreview(previews []string) string {
	selected := ""
	largest := -1
	for _, preview := range previews {
		match := imagePreviewPattern.FindStringSubmatch(preview)
		if match == nil {
			continue
		}
		size, err := strconv.Atoi(match[1])
		if err == nil && size > largest {
			selected = preview
			largest = size
		}
	}
	return selected
}

// VideoPreview names the playable video among previews, or nothing.
func VideoPreview(previews []string) string {
	index := slices.IndexFunc(previews, func(preview string) bool {
		return strings.Contains(preview, "-video-preview-")
	})
	if index < 0 {
		return ""
	}
	return previews[index]
}

// InjectSocialMetaTags places the meta tags before the closing head tag. A body
// without a head is returned untouched.
func InjectSocialMetaTags(body, metaTags string) string {
	if !strings.Contains(body, "</head>") {
		return body
	}
	return strings.Replace(body, "</head>", metaTags+"</head>", 1)
}

// SharePath reports the kind, "view" or "share", and the id of a request path
// that addresses one entry: /view/<id> or /share/<id>, with or without more
// segments after it. The match ignores case, as the TypeScript router does,
// and the id is the decoded segment. A path that does not address an entry
// reports no kind.
func SharePath(escapedPath string) (kind, id string) {
	segments := strings.SplitN(strings.TrimPrefix(escapedPath, "/"), "/", 3)
	if len(segments) < 2 || segments[1] == "" {
		return "", ""
	}
	kind = strings.ToLower(segments[0])
	if kind != "view" && kind != "share" {
		return "", ""
	}
	id, err := url.PathUnescape(segments[1])
	if err != nil {
		return "", ""
	}
	return kind, id
}

// ShareWebappState disables editing, event streams and gallery navigation.
func ShareWebappState(state *common.JSObject) *common.JSObject {
	pages := objectProperty(state, "pages")
	mediaView := objectProperty(pages, "mediaView")

	mediaView = AppendDisabled(
		mediaView, "nav", "edit", "map", "similar", "annotation",
	)
	pages = AppendDisabled(
		pages, "date", "map", "edit", "video", "tag",
	)
	pages = withProperty(pages, "mediaView", mediaView)

	state = AppendDisabled(state, "serverEvents", "edit")
	return withProperty(state, "pages", pages)
}

func AppendDisabled(object *common.JSObject, names ...string) *common.JSObject {
	disabled, _ := propertyValue(object, "disabled").([]string)
	return withProperty(object, "disabled", append(slices.Clone(disabled), names...))
}

func objectProperty(object *common.JSObject, name string) *common.JSObject {
	value, _ := propertyValue(object, name).(*common.JSObject)
	if value == nil {
		return &common.JSObject{}
	}
	return value
}

// MetaEntryOf reads the fields a share page describes from a database entry.
// The camera settings count only when truthy, and the dimensions are written
// as a template literal writes them: a missing one is the text undefined.
func MetaEntryOf(fields map[string]any) MetaEntry {
	truthy := func(name string) string {
		if !common.JSTruthy(fields[name]) {
			return ""
		}
		return jsToString(fields[name])
	}
	printed := func(name string) string {
		value, present := fields[name]
		if !present {
			return jsToString(common.Undefined{})
		}
		return jsToString(value)
	}

	entry := MetaEntry{
		Model:        truthy("model"),
		ISO:          truthy("iso"),
		ShutterSpeed: truthy("shutterSpeed"),
		Aperture:     truthy("aperture"),
		FocalLength:  truthy("focalLength"),
		Width:        printed("width"),
		Height:       printed("height"),
	}
	entry.ID, _ = fields["id"].(string)

	files, _ := fields["files"].([]any)
	if len(files) > 0 {
		first, _ := files[0].(map[string]any)
		if filename, _ := first["filename"].(string); filename != "" {
			entry.Files = []string{filename}
		}
	}
	previews, _ := fields["previews"].([]any)
	for _, preview := range previews {
		if name, isName := preview.(string); isName {
			entry.Previews = append(entry.Previews, name)
		}
	}
	return entry
}
