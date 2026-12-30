package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/kronael/reveries/go/internal/events"
)

func TestPeopleMergeSurvivesRegroupAndUndo(t *testing.T) {
	var raw []json.RawMessage
	for _, entry := range peopleEntries(t)[:9] {
		raw = append(raw, entry.Raw())
	}
	// A shared photo has one face in each group.
	shared := peopleEntry(t, 20, peopleFace(peopleModel, 0, 0.1, 0.1), peopleFace(peopleModel, 3.8, 0.1, 0.1))
	raw = append(raw, shared.Raw())
	gallery := stateTestGallery(t, raw)
	configure := func() {
		gallery.config.Server.Auth = &authConfig{Public: &publicAuthConfig{Filter: text("id:0 and not id:0")}}
		current, err := gallery.newAccess([]userConfig{
			{Username: "alice", Password: "{PLAIN}pa"},
			{Username: "bob", Password: "{PLAIN}pb", Filter: text("not id:0000000000000000000000000000000000000001")},
			{Username: "share", Share: "token"},
		})
		if err != nil {
			t.Fatal(err)
		}
		gallery.accessState = current
	}
	configure()
	read := func(login, section string) browsePage {
		path := "/api/suggest.json?browse=people" + section
		result := adminCall{path: path, login: login}.serve(gallery.routes())
		var page browsePage
		if result.Code != 200 || json.Unmarshal(result.Body.Bytes(), &page) != nil {
			t.Fatalf("browse returned %d", result.Code)
		}
		return page
	}
	change := func(login string, form url.Values) int {
		return adminCall{path: "/api/people/merge", method: http.MethodPost, form: form, login: login}.serve(gallery.routes()).Code
	}
	list := func() []browseGroup { return read(alicePass, "&section=undated").Groups }
	groups := list()
	// Both hold the shared photo; a merge by hand may join them all the same.
	if len(groups) != 2 || groups[0].Count+groups[1].Count != 11 {
		t.Fatalf("before merge: %+v", groups)
	}
	form := url.Values{"left": {groups[0].Key}, "right": {groups[1].Key}}
	if status := change("", form); status != 401 {
		t.Fatalf("anonymous merge: %d", status)
	}
	share := adminCall{path: "/api/people/merge", method: http.MethodPost, form: form,
		headers: map[string]string{"Cookie": sessionCookie + "=" + gallery.sessions.start("share")}}.serve(gallery.routes())
	if share.Code != 403 {
		t.Fatalf("share merge: %d", share.Code)
	}
	if status := change(bobPass, form); status != 404 {
		t.Fatalf("filtered merge: %d", status)
	}
	if status := change(alicePass, form); status != 204 {
		t.Fatalf("merge: %d", status)
	}
	if status := change(alicePass, form); status != 404 {
		t.Fatalf("retry: %d", status)
	}
	checkUnion := func(count int) {
		groups := list()
		if len(groups) != 1 || groups[0].Count != count {
			t.Fatalf("merged %d groups, want one with %d entries", len(groups), count)
		}
		response := adminCall{path: "/api/search.json?q=" + url.QueryEscape(groups[0].Query), login: alicePass}.serve(gallery.routes())
		var page searchPage
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &page) != nil || page.Total != count {
			t.Fatalf("union search returned status %d, count %d", response.Code, page.Total)
		}
	}
	checkUnion(10)
	history := read(alicePass, "").Merges
	if len(history) != 1 {
		t.Fatal("missing undo")
	}
	undo := url.Values{"undo": {history[0].ID}}
	if len(read(bobPass, "").Merges) != 0 || change(bobPass, undo) != 404 {
		t.Fatal("filtered user can see or undo merge")
	}
	if got := read(bobPass, "&section=undated").Groups; len(got) != 2 {
		t.Fatal("filtered browse disclosed merge")
	}
	// Both seeds change, one seed leaves the library, and two new photos enter.
	raw = slices.Delete(raw, 1, 2)
	for i, v := range []float64{0.1, 3.8} {
		raw = append(raw, peopleEntry(t, 30+i, peopleFace(peopleModel, v, .5, .5)).Raw())
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, raw)
	config := stateTestConfig(t, gallery.DatabaseFile, gallery.EventsFile)
	var err error
	gallery, err = loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	configure()
	checkUnion(11)
	// Two explicit photos still form a merged card when neither has a listed group.
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{raw[0], shared.Raw()})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	checkUnion(2)
	// The old seed index now belongs to a different face with a different box.
	changed := peopleEntry(t, 2, peopleFace(peopleModel, 8, .6, .6))
	foreign := []json.RawMessage{changed.Raw()}
	for _, id := range []int{50, 51} {
		foreign = append(foreign, peopleEntry(t, id, peopleFace(peopleModel, 8, .2, .2)).Raw())
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, append(slices.Clone(raw), foreign...))
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	got := list()
	if len(got) != 2 {
		t.Fatal("reused seed absorbed a different person")
	}
	idx := slices.IndexFunc(got, func(row browseGroup) bool { return row.Key == "person:"+history[0].ID })
	if idx < 0 || got[idx].Count != 12 {
		t.Fatal("incorrect membership after seed reuse")
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, raw)
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	if status := change(alicePass, undo); status != 204 {
		t.Fatalf("undo after restart: %d", status)
	}
	if len(list()) != 2 || len(read(alicePass, "").Merges) != 0 {
		t.Fatal("undo did not restore two groups")
	}
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	groups = list()
	if len(groups) != 2 || groups[0].Count+groups[1].Count != 12 {
		t.Fatal("undo lost after reload")
	}
	for _, group := range groups {
		if !slices.Contains([]string{fmt.Sprintf("face:%040x.0", 30), fmt.Sprintf("face:%040x.0", 31)}, group.Key) {
			t.Fatal("old seed survived fixture")
		}
	}
}

func TestNamedPeopleMergeChain(t *testing.T) {
	gallery := stateTestGallery(t, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","tags":["person/Anna"]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","tags":["person/Ann"]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","tags":["person/Anne"]}`),
	})
	current, err := gallery.newAccess([]userConfig{{Username: "alice", Password: "{PLAIN}pa"}})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	routes := gallery.routes()
	change := func(form url.Values, status int) {
		t.Helper()
		res := adminCall{method: http.MethodPost, path: "/api/people/merge", login: alicePass, form: form}.serve(routes)
		if res.Code != status {
			t.Fatalf("merge response: %d, want %d", res.Code, status)
		}
	}
	named := func(name string) string { return "person:person/" + name }
	change(url.Values{"left": {named("anna")}, "right": {named("ann")}}, 204)
	first := gallery.snapshot().peopleMerges.history[0].ID
	change(url.Values{"left": {"person:" + first}, "right": {named("anne")}}, 204)
	if err := events.Append(gallery.EventsFile, []events.Event{{Type: "userAction", ID: "external"}}); err != nil {
		t.Fatal(err)
	}
	if err := gallery.reloadEventsLocked(); err != nil {
		t.Fatal(err)
	}
	next := gallery.snapshot().peopleMerges
	if len(next.history) != 1 {
		t.Fatal("nested merge has multiple undo operations")
	}
	latest := next.history[0].ID
	card := next.merged["person:"+latest]
	if card.row.browseTitle != "Anna" || len(card.members) != 3 {
		t.Fatal("chain did not keep first name and three photos")
	}
	change(url.Values{"undo": {first}}, 404)
	change(url.Values{"undo": {latest}}, 204)
	if index := gallery.snapshot().peopleMerges; len(index.history) != 1 || index.history[0].ID != first {
		t.Fatal("undo did not restore the first merge")
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	read := func(browse string) browsePage {
		res := adminCall{path: "/api/suggest.json?browse=" + browse, login: alicePass}.serve(routes)
		var page browsePage
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &page) != nil {
			t.Fatalf("%s: %d", browse, res.Code)
		}
		return page
	}
	if page := read("people"); len(page.Merges) != 1 || page.Merges[0].ID != first {
		t.Fatal("empty People section lost undo")
	}
	emptyPeople := func(row browseRow) bool { return row.Key == "people" && row.Count == 0 }
	if !slices.ContainsFunc(read("home").Categories, emptyPeople) {
		t.Fatal("author cannot reach empty People section to undo")
	}
	change(url.Values{"undo": {first}}, 204)
}

func TestActivePersonMergesOrdersChildrenFirst(t *testing.T) {
	parent := events.Event{Type: "personMerge", ID: "parent", Actions: []events.Action{{Action: "person:child"}, {Action: "face:other"}}}
	child := events.Event{Type: "personMerge", ID: "child", Actions: []events.Action{{Action: "face:first"}, {Action: "face:second"}}}
	got := activePersonMerges([]events.Event{parent, child})
	if len(got) != 2 || got[0].ID != "child" || got[1].ID != "parent" {
		t.Fatalf("merge order = %v", got)
	}
}

func TestResolveMissingNamedPersonDoesNotUseAnchors(t *testing.T) {
	card := &personCard{faces: map[string]bool{"face": true}}
	got := resolvePerson(map[string]*personCard{"face:other": card}, events.Action{Action: "person:person/Anna", Value: "face"})
	if got != nil {
		t.Fatal("missing named person resolved through an old face anchor")
	}
}

func TestWipedFaceSeedStillResolvesSurvivingAnchor(t *testing.T) {
	card := &personCard{faces: map[string]bool{"survivor.0:0,0,1,1": true}}
	got := resolvePerson(map[string]*personCard{"face:survivor.0": card}, events.Action{Action: "face:", Value: "survivor.0:0,0,1,1"})
	if got != card {
		t.Fatal("wiping the seed lost the surviving face")
	}
}

func TestAnchorFollowsAFaceThatWasDetectedAgain(t *testing.T) {
	anna := &personCard{faces: map[string]bool{"photo.1:0.102,0.2,0.11,0.19": true}}
	other := &personCard{faces: map[string]bool{"photo.0:0.6,0.2,0.1,0.2": true}}
	cards := map[string]*personCard{"face:anna": anna, "face:other": other}

	got := resolvePerson(cards, events.Action{Action: "face:gone", Value: "photo.0:0.1,0.205,0.1,0.2"})

	if got != anna {
		t.Fatalf("card = %v, want the one with the face at the same place", got)
	}
}

func TestAMergedPersonsListBearsTheName(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	if _, err := gallery.acceptEvent(events.Event{Type: "userAction", ID: "name",
		TargetIDs: []string{fmt.Sprintf("%040x", 7)},
		Actions:   []events.Action{{Action: "addTag", Value: "person/Anna"}}}); err != nil {
		t.Fatal(err)
	}
	current, err := gallery.newAccess([]userConfig{{Username: "alice", Password: "{PLAIN}pa"}})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	res := adminCall{method: http.MethodPost, path: "/api/people/merge", login: alicePass,
		form: url.Values{"left": {fmt.Sprintf("face:%040x.0", 2)}, "right": {"person:person/anna"}},
	}.serve(gallery.routes())
	if res.Code != http.StatusNoContent {
		t.Fatalf("merge: %d %s", res.Code, res.Body)
	}
	key := "person:" + gallery.snapshot().peopleMerges.history[0].ID
	res = adminCall{path: "/api/search.json?q=" + url.QueryEscape(key), login: alicePass}.serve(gallery.routes())
	var page searchPage
	if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Title != "Anna" || page.Face == "" {
		t.Fatalf("merged list title %q, face %q", page.Title, page.Face)
	}
}

// A person page offers its name for a change, and a change of it keeps a merge.
func TestAPersonsListTellsTheNameToChange(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	current, err := gallery.newAccess([]userConfig{{Username: "alice", Password: "{PLAIN}pa"}})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	read := func(query string) searchPage {
		t.Helper()
		res := adminCall{path: "/api/search.json?q=" + url.QueryEscape(query), login: alicePass}.serve(gallery.routes())
		var page searchPage
		if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	tag := func(id string, actions ...events.Action) {
		t.Helper()
		var targets []string
		for _, item := range read("face:" + fmt.Sprintf("%040x.0", 2)).Items {
			targets = append(targets, item.ID)
		}
		if _, err := gallery.acceptEvent(events.Event{Type: "userAction", ID: id, TargetIDs: targets, Actions: actions}); err != nil {
			t.Fatal(err)
		}
	}
	first := "face:" + fmt.Sprintf("%040x.0", 2)
	if page := read(first); page.Name != "" || !page.Nameable {
		t.Fatalf("unnamed list: %+v", page)
	}
	res := adminCall{method: http.MethodPost, path: "/api/people/merge", login: alicePass,
		form: url.Values{"left": {first}, "right": {"face:" + fmt.Sprintf("%040x.0", 7)}},
	}.serve(gallery.routes())
	if res.Code != http.StatusNoContent {
		t.Fatalf("merge: %d %s", res.Code, res.Body)
	}
	merged := "person:" + gallery.snapshot().peopleMerges.history[0].ID
	if page := read(merged); page.Title != "Merged person" || page.Name != "" || !page.Nameable {
		t.Fatalf("unnamed merged list: title %q name %q nameable %v", page.Title, page.Name, page.Nameable)
	}
	tag("name", events.Action{Action: "addTag", Value: "person/Ana"})
	for _, query := range []string{first, `tag:"person/Ana"`, merged} {
		if page := read(query); page.Title != "Ana" || page.Name != "Ana" || !page.Nameable {
			t.Fatalf("%s: title %q name %q nameable %v", query, page.Title, page.Name, page.Nameable)
		}
	}
	tag("rename", events.Action{Action: "removeTag", Value: "person/Ana"},
		events.Action{Action: "addTag", Value: "person/Anna"})
	for _, query := range []string{first, `tag:"person/Anna"`, merged} {
		if page := read(query); page.Name != "Anna" {
			t.Fatalf("renamed, %s: name %q", query, page.Name)
		}
	}
	// Naming back restores the name.
	tag("back", events.Action{Action: "removeTag", Value: "person/Anna"},
		events.Action{Action: "addTag", Value: "person/Ana"})
	if page := read(first); page.Name != "Ana" || read(`tag:"person/Anna"`).Total != 0 {
		t.Fatalf("named back: %+v", page)
	}
}

// A merge of two named people follows a new name by their faces.
func TestAMergeFollowsANewNameOfItsPeople(t *testing.T) {
	gallery := peopleBrowseGallery(t)
	current, err := gallery.newAccess([]userConfig{{Username: "alice", Password: "{PLAIN}pa"}})
	if err != nil {
		t.Fatal(err)
	}
	gallery.accessState = current
	tag := func(id, action, value string, photos ...int) {
		t.Helper()
		var targets []string
		for _, photo := range photos {
			targets = append(targets, fmt.Sprintf("%040x", photo))
		}
		if _, err := gallery.acceptEvent(events.Event{Type: "userAction", ID: id, TargetIDs: targets,
			Actions: []events.Action{{Action: action, Value: value}}}); err != nil {
			t.Fatal(err)
		}
	}
	tag("a", "addTag", "person/Ana", 2, 3, 4, 5)
	tag("b", "addTag", "person/Bo", 6, 7)
	res := adminCall{method: http.MethodPost, path: "/api/people/merge", login: alicePass,
		form: url.Values{"left": {"person:person/ana"}, "right": {"person:person/bo"}},
	}.serve(gallery.routes())
	if res.Code != http.StatusNoContent {
		t.Fatalf("merge: %d %s", res.Code, res.Body)
	}
	tag("c", "removeTag", "person/Ana", 1, 2, 3, 4, 5)
	tag("d", "addTag", "person/Anna", 1, 2, 3, 4, 5, 6, 7)
	view := gallery.snapshot().peopleMerges
	card := view.merged["person:"+view.history[0].ID]
	if card.row.browseTitle != "Anna" || len(card.parts) == 0 {
		t.Fatalf("merged card %q of %v", card.row.browseTitle, card.parts)
	}
}
