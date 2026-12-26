package server

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/common"
)

var (
	trailingSlashPattern = regexp.MustCompile(`([^/])/$`)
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

// ViewID is the id of a request path that addresses one entry, /view/<id> with
// or without more segments after it, or nothing. The match ignores case, as
// the TypeScript router does, and the id is the decoded segment.
func ViewID(escapedPath string) string {
	segments := strings.SplitN(strings.TrimPrefix(escapedPath, "/"), "/", 3)
	if len(segments) < 2 || !strings.EqualFold(segments[0], "view") {
		return ""
	}
	id, err := url.PathUnescape(segments[1])
	if err != nil {
		return ""
	}
	return id
}

func AppendDisabled(object *common.JSObject, names ...string) *common.JSObject {
	disabled, _ := propertyValue(object, "disabled").([]string)
	return withProperty(object, "disabled", append(slices.Clone(disabled), names...))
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
