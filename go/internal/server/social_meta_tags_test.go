package server

import (
	"html"
	"strings"
	"testing"
)

func TestSocialMetaTagsEscapeAttributeValues(t *testing.T) {
	fields := []string{"title", "description", "image", "width", "height", "url"}
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			payload := `"><script>alert(1)</script>`
			entry := MetaEntry{ID: "abcd"}
			request := MetaRequest{PublicURL: "https://gallery.test"}
			switch field {
			case "title":
				entry.Files = []string{`photo" onload="alert(1).jpg`}
				payload = entry.Files[0]
			case "description":
				entry.Model = payload
			case "image":
				entry.Previews = []string{"a-image-preview-1." + payload}
			case "width":
				entry.Width = payload
			case "height":
				entry.Height = payload
			case "url":
				request.PublicURL += payload
			}
			tags := SocialMetaTags(entry, request)
			if strings.Contains(tags, payload) {
				t.Fatalf("raw attribute value appears in HTML: %s", tags)
			}
			if !strings.Contains(tags, html.EscapeString(payload)) {
				t.Fatalf("escaped attribute value missing: %s", tags)
			}
		})
	}
}
