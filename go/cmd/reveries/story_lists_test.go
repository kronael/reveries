package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const storyUsers = "- {username: root, password: '{PLAIN}rootpw', admin: true}\n" +
	"- {username: alice, password: '{PLAIN}alicepw'}\n" +
	"- {username: bob, password: '{PLAIN}bobpw', filter: 'tag:bob'}\n" +
	"- {username: album, filter: 'tag:club', share: album-token}\n"

func storyPhoto(number int, date string, tags ...string) json.RawMessage {
	encoded, _ := json.Marshal(tags)
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"type":"image","date":%q,"tags":%s}`,
		discoverID(number), date, encoded))
}

// storyGallery holds one night out. The hidden photo 2 is what keeps photo 1, of
// May, and photo 3, of June, less than four hours apart.
func storyGallery(t *testing.T) *Gallery {
	t.Helper()
	directory := t.TempDir()
	database := filepath.Join(directory, "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{
		storyPhoto(1, "2024-05-31T22:00:00Z", "bob", "public", "dog"),
		storyPhoto(2, "2024-06-01T01:30:00Z", "Hidden", "bob", "public", "club", "dog"),
		storyPhoto(3, "2024-06-01T05:00:00Z", "club", "public", "dog"),
		storyPhoto(4, "2024-06-01T06:00:00Z"),
	})
	users := filepath.Join(directory, "users.yml")
	if err := os.WriteFile(users, []byte(storyUsers), 0o600); err != nil {
		t.Fatal(err)
	}
	config := stateTestConfig(t, database, filepath.Join(directory, "events.db"))
	settings := string(readBytes(t, config)) + "server:\n  auth:\n    usersFile: " + users +
		"\n    rules: [{allow: all}]\n    public: {filter: 'tag:public'}\n"
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	return gallery
}

func storyNumbers(t *testing.T, routes http.Handler, headers map[string]string, text string) string {
	t.Helper()
	var page searchPage
	body := answerAs(t, routes, "/api/search.json?q="+url.QueryEscape(text), headers)
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Error(err)
	}
	numbers := []string{}
	for _, item := range page.Items {
		numbers = append(numbers, strings.TrimLeft(item.ID, "0"))
	}
	slices.Sort(numbers)
	return strings.Join(numbers, " ")
}

func TestStoryQueryFollowsTheViewer(t *testing.T) {
	gallery := storyGallery(t)
	routes := gallery.routes()
	viewers := []struct {
		name      string
		headers   map[string]string
		may, june string
	}{
		{"admin", basicHeader("root:rootpw"), "1 2 3 4", ""},
		{"member", basicHeader("alice:alicepw"), "1", "3 4"},
		{"filtered account", basicHeader("bob:bobpw"), "1", ""},
		{"album link", map[string]string{"Cookie": shareCookie(t, routes).String()}, "", "3"},
		{"signed out", nil, "1", "3"},
	}
	check := func() {
		for _, viewer := range viewers {
			may := storyNumbers(t, routes, viewer.headers, `story:"2024-05"`)
			june := storyNumbers(t, routes, viewer.headers, `(story:"2024-06") order by date asc`)
			if may != viewer.may || june != viewer.june {
				t.Errorf("%s: May %q, June %q, want %q and %q", viewer.name, may, june, viewer.may, viewer.june)
			}
		}
	}
	var group sync.WaitGroup
	for range 4 {
		group.Go(check)
	}
	group.Wait()
	check()

	member := viewers[1].headers
	if got := storyNumbers(t, routes, member, `(story:"2024-06") (dog)`); got != "3" {
		t.Errorf("member's June dogs = %q, want 3", got)
	}
	database := answerAs(t, routes, "/api/database.json?q="+url.QueryEscape(`story:"2024-05"`), member)
	if !strings.Contains(database, discoverID(1)) || strings.Contains(database, discoverID(2)) ||
		strings.Contains(database, discoverID(3)) {
		t.Errorf("member's May from the database route = %s", database)
	}

	err := gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Filter = text("tag:club")
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	viewers[2].may, viewers[2].june = "", "3"
	check()
	err = gallery.editUsers(func(users []userConfig) ([]userConfig, error) {
		users[userIndex(users, "bob")].Admin = true
		users[userIndex(users, "bob")].Filter = nil
		return users, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	viewers[2].may, viewers[2].june = "1 2 3 4", ""
	check()
}

func TestStoryQueryRefusedInUserFilter(t *testing.T) {
	gallery := storyGallery(t)
	for _, filter := range []string{
		`story:"2024-05"`, `tag:club or not story:"2024-05"`, "similar:" + discoverID(1),
	} {
		change := func(users []userConfig) ([]userConfig, error) {
			users[userIndex(users, "album")].Filter = &filter
			return users, nil
		}
		if err := gallery.editUsers(change); err == nil || !strings.Contains(err.Error(), `"album"`) {
			t.Errorf("album link filter %s = %v", filter, err)
		}
		if err := gallery.validateInviteFilter(&filter); err == nil {
			t.Errorf("invite filter %s was accepted", filter)
		}
		config := stateTestConfig(t, filepath.Join(t.TempDir(), "database.db"), filepath.Join(t.TempDir(), "events.db"))
		settings := string(readBytes(t, config)) + "server:\n  auth:\n    public: {filter: '" + filter +
			"'}\n    users: [{username: alice, password: '{PLAIN}alicepw'}]\n"
		if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadGallery(config); err == nil || !strings.Contains(err.Error(), "filter cannot run") {
			t.Errorf("configured filter %s = %v", filter, err)
		}
	}
}

func TestStoryListMemory(t *testing.T) {
	const photoCount = 10_000
	start := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	entries := make([]json.RawMessage, photoCount)
	for index := range entries {
		taken := start.AddDate(0, 0, index/20).Add(time.Duration(index%20) * time.Minute)
		entries[index] = storyPhoto(index+1, taken.Format(time.RFC3339))
	}
	gallery := stateTestGallery(t, entries)
	generation := gallery.snapshot()
	buildAs := func() {
		current := *gallery.access()
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request = request.WithContext(context.WithValue(request.Context(), accessKey{}, &current))
		if _, _, err := gallery.storyList(request, generation, ""); err != nil {
			t.Fatal(err)
		}
	}
	heapBytes := func() int64 {
		runtime.GC()
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		return int64(memory.HeapAlloc)
	}

	buildAs()
	generation.stories.lists = nil
	before := heapBytes()
	for range storyListLimit {
		buildAs()
	}
	each := float64(heapBytes()-before) / (storyListLimit * photoCount)
	if len(generation.stories.lists) != storyListLimit || each > 24 {
		t.Errorf("%d lists hold %.1f bytes per photo each", len(generation.stories.lists), each)
	}
	t.Logf("%.1f bytes per photo and list", each)

	buildAs()
	if got := len(generation.stories.lists); got != 1 {
		t.Errorf("after a ninth viewer %d lists are kept, want 1", got)
	}
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	if got := len(gallery.snapshot().stories.lists); got != 0 {
		t.Errorf("a new generation starts with %d lists", got)
	}
}
