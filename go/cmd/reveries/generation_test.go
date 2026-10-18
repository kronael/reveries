package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/events"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

func TestGenerationPublishesEventMetadataAndRetainsOldSnapshot(t *testing.T) {
	gallery := searchTestGallery(t)
	before := gallery.snapshot()
	listener := make(chan []byte, 1)
	defer gallery.streams.add(listener)()
	accepted, err := gallery.acceptEvent(events.Event{
		Type: "userAction", ID: "metadata-tag", TargetIDs: []string{searchFirstID},
		Actions: []events.Action{{Action: "addTag", Value: "new"}},
	})
	if err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	select {
	case <-listener:
	default:
		t.Fatal("accepted event did not publish")
	}
	after := gallery.snapshot()
	if after == before || len(before.events) != 0 || len(after.events) != 1 {
		t.Fatal("event did not replace the snapshot")
	}
	for _, entry := range before.entries {
		if slices.Contains(before.metadata[entry].item.Tags, "new") || after.metadata[entry] != nil {
			t.Fatal("event changed old generation metadata")
		}
	}
	restarted, err := loadGallery(stateTestConfig(t, gallery.DatabaseFile, gallery.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []*Gallery{gallery, restarted} {
		var page searchPage
		searchResponse(t, current, "/api/search.json?q=tag:new", &page)
		if page.Total != 1 || page.Items[0].ID != searchFirstID || !slices.Contains(page.Items[0].Tags, "new") {
			t.Fatalf("event page = %+v", page)
		}
		var body suggestions
		searchResponse(t, current, "/api/suggest.json?q=tag:new", &body)
		if len(body.Recent) != 1 || body.Recent[0] != "new" {
			t.Fatalf("recent = %v", body.Recent)
		}
	}
}

func TestGenerationReadsRecentTagsFromPublishedEvents(t *testing.T) {
	gallery := searchTestGallery(t)
	accepted, err := events.AcceptOne(gallery.EventsFile, events.Event{
		Type: "userAction", ID: "external", TargetIDs: []string{searchFirstID},
		Actions: []events.Action{{Action: "addTag", Value: "external"}},
	})
	if err != nil || !accepted {
		t.Fatalf("accept = %v, %v", accepted, err)
	}
	var body suggestions
	searchResponse(t, gallery, "/api/suggest.json", &body)
	if len(body.Recent) != 0 {
		t.Fatal("suggestions mixed unpublished events into the current generation")
	}
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	before := gallery.snapshot()
	if err := os.WriteFile(gallery.EventsFile, []byte("invalid events"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := gallery.reload(); err == nil || before != gallery.snapshot() {
		t.Fatal("failed reload replaced the last good snapshot")
	}
	searchResponse(t, gallery, "/api/suggest.json", &body)
	if len(body.Recent) != 1 || body.Recent[0] != "external" {
		t.Fatalf("last good recent = %v", body.Recent)
	}
}

type waitingGenerationQuery struct {
	once            sync.Once
	started, resume chan struct{}
}

func (*waitingGenerationQuery) Name() string   { return "waiting-generation" }
func (*waitingGenerationQuery) Order() float64 { return 100 }
func (plugin *waitingGenerationQuery) PrepareQuery(ctx context.Context, _ *query.Node, _ *query.Context) error {
	plugin.once.Do(func() {
		close(plugin.started)
		select {
		case <-plugin.resume:
		case <-ctx.Done():
		}
	})
	return ctx.Err()
}

func TestGenerationKeepsInflightRequestsOnOneSnapshot(t *testing.T) {
	for _, path := range []string{
		"/api/search.json", "/api/suggest.json",
		"/api/suggest.json?browse=home&q=tag:beach",
		"/api/suggest.json?browse=albums&q=tag:beach",
		"/api/suggest.json?browse=albums&section=2026&q=tag:beach",
	} {
		t.Run(path, func(t *testing.T) {
			gallery := searchTestGallery(t)
			filterSearchGallery(t, gallery, "tag:visible")
			plugin := &waitingGenerationQuery{started: make(chan struct{}), resume: make(chan struct{})}
			resume := sync.OnceFunc(func() { close(plugin.resume) })
			defer resume()
			gallery.access().queries.AddQueryPlugins([]plugins.QueryPlugin{plugin})
			response := httptest.NewRecorder()
			done := make(chan struct{})
			go func() {
				defer close(done)
				gallery.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
			}()
			<-plugin.started
			mustReplaceDatabase(t, gallery.DatabaseFile, nil)
			if err := gallery.reload(); err != nil {
				t.Fatal(err)
			}
			resume()
			<-done
			if response.Code != http.StatusOK {
				t.Fatalf("request = %d %s", response.Code, response.Body)
			}
			switch path {
			case "/api/search.json":
				var page searchPage
				if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
					t.Fatal(err)
				}
				if page.Total != 2 || len(page.Items) != 2 {
					t.Fatalf("old page = %+v", page)
				}
			case "/api/suggest.json":
				var body suggestions
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if len(body.Tags) != 2 || body.Tags[0].Name != "beach" || body.Tags[0].Count != 2 {
					t.Fatalf("old suggestions = %+v", body)
				}
			default:
				var body browsePage
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Scope != "tag:beach" {
					t.Fatalf("browse scope = %+v", body)
				}
				switch body.Level {
				case "home":
					if body.Count != 2 || len(body.Categories) != 4 {
						t.Fatalf("old home = %+v", body)
					}
				case "sections":
					if body.Count != 2 || len(body.Sections) != 2 ||
						body.Sections[0].Key != "2026" || body.Sections[1].Key != "2025" {
						t.Fatalf("old sections = %+v", body)
					}
				case "groups":
					if body.Count != 1 || len(body.Groups) != 3 {
						t.Fatalf("old groups = %+v", body)
					}
					for _, group := range body.Groups {
						if group.Count != 1 || len(group.Covers) != 1 ||
							group.Covers[0].ID != searchFirstID {
							t.Fatalf("old group cover = %+v", group)
						}
					}
				default:
					t.Fatalf("browse level = %+v", body)
				}
				searchResponse(t, gallery, path, &body)
				if body.Count != 0 || body.Total != 0 || len(body.Categories) != 0 ||
					len(body.Sections) != 0 || len(body.Groups) != 0 {
					t.Fatalf("new browse = %+v", body)
				}
			}
			var page searchPage
			searchResponse(t, gallery, "/api/search.json", &page)
			if page.Total != 0 {
				t.Fatalf("new page = %+v", page)
			}
		})
	}
}
