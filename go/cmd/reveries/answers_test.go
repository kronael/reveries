package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnswerCacheClearsAtTheCap(t *testing.T) {
	var cache answerCache
	first := answerKey{path: "/a"}
	second := answerKey{path: "/b"}
	cache.put(first, make([]byte, 10<<20))
	cache.put(second, make([]byte, 10<<20))
	if _, found := cache.get(first); found {
		t.Error("the first answer survived the cap")
	}
	if _, found := cache.get(second); !found {
		t.Error("the second answer was dropped")
	}
	if cache.bytes != 10<<20+2 {
		t.Errorf("bytes = %d, want %d", cache.bytes, 10<<20+2)
	}
}

func TestAnswerCacheCountsTheRequestTowardTheCap(t *testing.T) {
	var cache answerCache
	padding := string(make([]byte, 256<<10))
	for index := range 100 {
		cache.put(answerKey{path: "/api/search.json", query: fmt.Sprint(index, padding)}, []byte("{}"))
	}
	if cache.bytes > answerCacheBytes {
		t.Errorf("bytes = %d, over the cap %d", cache.bytes, answerCacheBytes)
	}
	if len(cache.answers) >= 100 {
		t.Errorf("kept %d padded requests, want the cap to clear some", len(cache.answers))
	}
}

func TestARepeatedRequestIsAnsweredFromTheCache(t *testing.T) {
	gallery := searchTestGallery(t)
	paths := []string{
		"/api/search.json?q=tag:beach",
		"/api/search.json?q=tag:visible",
		"/api/suggest.json",
		"/api/suggest.json?browse=albums&section=2024",
	}
	for _, path := range paths {
		first := searchResponse(t, gallery, path, nil)
		second := searchResponse(t, gallery, path, nil)
		if first.Code != http.StatusOK || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
			t.Errorf("%s: %d %s, then %s", path, first.Code, first.Body, second.Body)
		}
	}
	if got := len(gallery.snapshot().answers.answers); got != len(paths) {
		t.Errorf("the generation holds %d answers, want %d", got, len(paths))
	}
}

const answerUsers = "- {username: root, password: '{PLAIN}rootpw', admin: true}\n" +
	"- {username: alice, password: '{PLAIN}alicepw'}\n" +
	"- {username: bob, password: '{PLAIN}bobpw', filter: 'tag:beach'}\n" +
	"- {username: album, filter: 'tag:hidden', share: album-token}\n"

func answersGallery(t *testing.T) (*Gallery, http.Handler) {
	t.Helper()
	directory := t.TempDir()
	database := filepath.Join(directory, "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{
		json.RawMessage(`{"id":"` + searchFirstID + `","type":"image","date":"2026-03-01T00:00:00Z","tags":["beach","@alice/summer"]}`),
		json.RawMessage(`{"id":"` + searchSecondID + `","type":"image","date":"2025-02-01T00:00:00Z","tags":["beach"]}`),
		json.RawMessage(`{"id":"` + searchThirdID + `","type":"image","date":"2024-02-01T00:00:00Z","tags":["hidden"]}`),
	})
	users := filepath.Join(directory, "users.yml")
	if err := os.WriteFile(users, []byte(answerUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	config := stateTestConfig(t, database, filepath.Join(directory, "events.db"))
	settings := string(readBytes(t, config)) +
		"server:\n  auth:\n    usersFile: " + users + "\n    rules: [{deny: all}]\n"
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	return gallery, gallery.routes()
}

func answerAs(t *testing.T, routes http.Handler, path string, headers map[string]string) string {
	t.Helper()
	recorder := call{path: path, peer: remote, headers: headers}.serve(routes)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path, recorder.Code, recorder.Body)
	}
	return recorder.Body.String()
}

func answerTotal(t *testing.T, routes http.Handler, headers map[string]string) int {
	t.Helper()
	var page struct{ Total int }
	body := answerAs(t, routes, "/api/search.json", headers)
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	return page.Total
}

func TestEachUserGetsTheirOwnAnswer(t *testing.T) {
	_, routes := answersGallery(t)
	root := basicHeader("root:rootpw")
	bob := basicHeader("bob:bobpw")
	share := map[string]string{"Cookie": shareCookie(t, routes).String()}
	for range 2 {
		for _, test := range []struct {
			user    string
			headers map[string]string
			total   int
		}{{"root", root, 3}, {"bob", bob, 2}, {"share", share, 1}} {
			if got := answerTotal(t, routes, test.headers); got != test.total {
				t.Errorf("%s total = %d, want %d", test.user, got, test.total)
			}
		}
	}
}

func TestAFollowToggleAndAFilterEditChangeTheNextAnswer(t *testing.T) {
	gallery, routes := answersGallery(t)
	bob := basicHeader("bob:bobpw")
	if body := answerAs(t, routes, "/api/suggest.json", bob); strings.Contains(body, "@alice/summer") {
		t.Fatalf("bob sees an unfollowed tag: %s", body)
	}
	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Follows = []string{"alice"}
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if body := answerAs(t, routes, "/api/suggest.json", bob); !strings.Contains(body, "@alice/summer") {
		t.Errorf("bob does not see the followed tag: %s", body)
	}

	if got := answerTotal(t, routes, bob); got != 2 {
		t.Fatalf("bob total = %d, want 2", got)
	}
	err = gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Filter = text("tag:hidden")
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := answerTotal(t, routes, bob); got != 1 {
		t.Errorf("bob total after the filter edit = %d, want 1", got)
	}
}

func TestATagEventEmptiesTheAnswers(t *testing.T) {
	gallery := searchTestGallery(t)
	path := "/api/search.json?q=tag:fresh"
	var page searchPage
	searchResponse(t, gallery, path, &page)
	if page.Total != 0 {
		t.Fatalf("total = %d, want 0", page.Total)
	}
	event := `{"type":"userAction","id":"answers-1","targetIds":["` + searchFirstID + `"],` +
		`"actions":[{"action":"addTag","value":"fresh"}]}`
	if response := pushEvent(gallery, event); response.Code != http.StatusCreated {
		t.Fatalf("push = %d %s", response.Code, response.Body)
	}
	if got := len(gallery.snapshot().answers.answers); got != 0 {
		t.Errorf("the new generation holds %d answers, want 0", got)
	}
	searchResponse(t, gallery, path, &page)
	if page.Total != 1 {
		t.Errorf("total after the tag = %d, want 1", page.Total)
	}
}
