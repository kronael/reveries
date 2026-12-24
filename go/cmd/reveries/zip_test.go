package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newZipTestGallery(t *testing.T) (*Gallery, string) {
	t.Helper()
	directory := t.TempDir()
	source := t.TempDir()
	webapp := t.TempDir()
	mustReplaceBytes(t, filepath.Join(webapp, "index.html"), []byte(indexPage))
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	for name, content := range map[string]string{
		"a.jpg": "original a", "b.jpg": "original b",
	} {
		file := filepath.Join(source, name)
		mustReplaceBytes(t, file, []byte(content))
		modified := time.Date(2024, 6, 1, 12, 30, 0, 0, time.UTC)
		if err := os.Chtimes(file, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	database := filepath.Join(directory, "database.db")
	mustReplaceDatabase(t, database, []json.RawMessage{
		json.RawMessage(`{"id":"` + aliceEntry + `","type":"image","date":"2025-01-01T00:00:00Z",` +
			`"tags":["a"],"files":[{"index":"photos","filename":"a.jpg"}]}`),
		json.RawMessage(`{"id":"` + bobEntry + `","type":"image","date":"2024-01-01T00:00:00Z",` +
			`"tags":["b"],"files":[{"index":"photos","filename":"b.jpg"}]}`),
		json.RawMessage(`{"id":"cccccccccccccccccccccccccccccccccccccccc","type":"image",` +
			`"tags":["private"],"files":[{"index":"private","filename":"c.jpg"}]}`),
	})
	private := t.TempDir()
	mustReplaceBytes(t, filepath.Join(private, "c.jpg"), []byte("private original"))
	users := filepath.Join(directory, "users.yml")
	mustReplaceBytes(t, users, []byte(
		"- {username: alice, password: '{PLAIN}pa', filter: 'tag:a'}\n"+
			"- {username: bob, password: '{PLAIN}pb'}\n"+
			"- {username: owner, password: '{PLAIN}secret', admin: true}\n"+
			"- {username: album, share: album-token, filter: 'tag:a'}\n"))
	config := writeConfig(t,
		"database: {file: "+database+"}\n"+
			"storage: {dir: "+t.TempDir()+"}\n"+
			"events: {file: "+filepath.Join(directory, "events.db")+"}\n"+
			"sources:\n"+
			"  - {index: "+filepath.Join(directory, "photos.idx")+
			", dir: "+source+", downloadable: true}\n"+
			"  - {index: "+filepath.Join(directory, "private.idx")+
			", dir: "+private+", downloadable: false}\n"+
			"server:\n  auth:\n    rules: [{deny: all}]\n    usersFile: "+users+"\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	return gallery, source
}

func TestZipDownloadableOriginalsRespectTheUserAndQuery(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	routes := gallery.routes()
	opened := call{path: "/auth/share/album-token", peer: remote}.serve(routes)
	cookies := opened.Result().Cookies()
	if opened.Code != http.StatusSeeOther || len(cookies) != 1 {
		t.Fatalf("share sign-in = %d %v", opened.Code, cookies)
	}
	for _, test := range []struct {
		name    string
		query   string
		headers map[string]string
		archive string
		files   []string
	}{
		{"filtered", "", basicHeader(alicePass), `"All photos.zip"`, []string{"photos/a.jpg"}},
		{"unfiltered", "", basicHeader(bobPass), `"All photos.zip"`, []string{"photos/b.jpg", "photos/a.jpg"}},
		{"query", "tag:b", basicHeader(bobPass), `"Tag b.zip"`, []string{"photos/b.jpg"}},
		{"ordered", "order by date desc", basicHeader(bobPass), `"All photos.zip"`, []string{"photos/a.jpg", "photos/b.jpg"}},
		{"share", "", map[string]string{"Cookie": cookies[0].String()}, `"All photos.zip"`, []string{"photos/a.jpg"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := call{
				path: "/api/zip?q=" + url.QueryEscape(test.query), peer: remote,
				headers: test.headers,
			}.serve(routes)
			if response.Code != http.StatusOK {
				t.Fatalf("zip = %d %s, want 200", response.Code, response.Body)
			}
			header := response.Header()
			if header.Get("Content-Type") != "application/zip" ||
				header.Get("Content-Disposition") != "attachment; filename="+test.archive ||
				header.Get("Content-Length") != strconv.Itoa(response.Body.Len()) ||
				header.Get("Cache-Control") != "private, no-store" {
				t.Errorf("zip headers = %v", header)
			}
			archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, file := range archive.File {
				names = append(names, file.Name)
				if file.Method != zip.Store {
					t.Errorf("%s method = %d, want Store", file.Name, file.Method)
				}
				if !file.Modified.Equal(time.Date(2024, 6, 1, 12, 30, 0, 0, time.UTC)) {
					t.Errorf("%s modified = %v", file.Name, file.Modified)
				}
				handle, err := file.Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(handle)
				closeErr := handle.Close()
				if err != nil || closeErr != nil {
					t.Fatalf("read %s: %v, close: %v", file.Name, err, closeErr)
				}
				want := "original a"
				if file.Name == "photos/b.jpg" {
					want = "original b"
				}
				if string(data) != want {
					t.Errorf("%s = %q, want %q", file.Name, data, want)
				}
			}
			if !slices.Equal(names, test.files) {
				t.Errorf("members = %v, want %v", names, test.files)
			}
		})
	}
}

func TestZipRejectsEmptyAndInvalidQueries(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	routes := gallery.routes()
	for _, test := range []struct {
		query string
		user  string
		code  int
	}{
		{"tag:missing", bobPass, http.StatusNotFound},
		{"tag:private", bobPass, http.StatusNotFound},
		{"tag:b", alicePass, http.StatusNotFound},
		{"(", bobPass, http.StatusBadRequest},
		{"&q=tag:b", bobPass, http.StatusBadRequest},
	} {
		response := call{
			path: "/api/zip?q=" + test.query, peer: remote,
			headers: basicHeader(test.user),
		}.serve(routes)
		if response.Code != test.code || response.Header().Get("Content-Type") == "application/zip" {
			t.Errorf("query %q = %d %s, want %d", test.query, response.Code, response.Body, test.code)
		}
		if test.code == http.StatusNotFound &&
			!strings.Contains(response.Body.String(), "No downloadable photos") {
			t.Errorf("empty archive error = %s", response.Body)
		}
	}
}

func TestZipOfSelectedPhotos(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	form := url.Values{"id": {aliceEntry, bobEntry, strings.Repeat("c", 40), "unknown"}}
	request := httptest.NewRequest(http.MethodPost, "/api/zip", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.RemoteAddr = remote
	request.SetBasicAuth("bob", "pb")
	response := httptest.NewRecorder()
	gallery.routes().ServeHTTP(response, request)
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatalf("zip = %d %s: %v", response.Code, response.Body, err)
	}
	if len(archive.File) != 2 || response.Header().Get("Content-Disposition") != "attachment; filename=photos.zip" {
		t.Fatalf("%d files, %v", len(archive.File), response.Header())
	}
}

func TestZipKeepsPhotosWhoseNamesMeetOnWindows(t *testing.T) {
	gallery, source := newZipTestGallery(t)
	for _, name := range []string{"12:30.jpg", "12_30.JPG"} {
		mustReplaceBytes(t, filepath.Join(source, name), []byte(name))
	}
	mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{json.RawMessage(`{"id":"` + aliceEntry + `","type":"image",` +
		`"files":[{"index":"photos","filename":"12:30.jpg"},{"index":"photos","filename":"12_30.JPG"}]}`)})
	if err := gallery.reload(); err != nil {
		t.Fatal(err)
	}
	response := call{path: "/api/zip?q=", peer: remote, headers: basicHeader(bobPass)}.serve(gallery.routes())
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil || len(archive.File) != 2 ||
		archive.File[0].Name != "photos/12_30.jpg" || archive.File[1].Name != "photos/12_30_.JPG" {
		t.Fatalf("zip = %d %v, %v", response.Code, archive, err)
	}
}

func TestZipListsMissingOriginals(t *testing.T) {
	gallery, source := newZipTestGallery(t)
	if err := os.Remove(filepath.Join(source, "a.jpg")); err != nil {
		t.Fatal(err)
	}
	response := call{path: "/api/zip?q=", peer: remote, headers: basicHeader(bobPass)}.serve(gallery.routes())
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatalf("zip = %d %s: %v", response.Code, response.Body, err)
	}
	if response.Header().Get("Content-Length") != strconv.Itoa(response.Body.Len()) ||
		len(archive.File) != 2 || archive.File[0].Name != "photos/b.jpg" {
		t.Fatalf("zip = %v, first %+v", response.Header(), archive.File[0])
	}
	note, err := fs.ReadFile(archive, "Missing photos.txt")
	if err != nil || !strings.Contains(string(note), "photos/a.jpg") {
		t.Fatalf("note = %q, %v", note, err)
	}
	response = call{path: "/api/zip?q=", peer: remote, headers: basicHeader(alicePass)}.serve(gallery.routes())
	if response.Code != http.StatusInternalServerError || strings.Contains(response.Body.String(), "PK") {
		t.Fatalf("nothing left = %d %s", response.Code, response.Body)
	}
}

func TestZipNamesOpenOnWindows(t *testing.T) {
	for name, want := range map[string]string{
		"photos/Žlutý kůň.jpg":                "photos/Žlutý kůň.jpg",
		"photos/Léto.../2024-06-01 12:30.jpg": "photos/Léto/2024-06-01 12_30.jpg",
		`photos/what? "yes" <a|b>*\.jpg`:      "photos/what_ _yes_ _a_b___.jpg",
	} {
		if got := windowsPath(name); got != want {
			t.Errorf("windowsPath(%q) = %q, want %q", name, got, want)
		}
	}
}

type failingZipResponse struct {
	*httptest.ResponseRecorder
	writes int
}

func (response *failingZipResponse) Write(data []byte) (int, error) {
	response.writes++
	if response.writes > 1 {
		return 0, errors.New("fixture output failure")
	}
	return response.ResponseRecorder.Write(data)
}

func TestZipWriteFailureAbortsTheDownload(t *testing.T) {
	gallery, source := newZipTestGallery(t)
	mustReplaceBytes(t, filepath.Join(source, "a.jpg"), bytes.Repeat([]byte("a"), 65536))
	var console bytes.Buffer
	if _, err := configureServerLogger(gallery, []loggerConfig{
		{Type: "console", Level: "error", Format: "json"},
	}, &console); err != nil {
		t.Fatal(err)
	}
	response := &failingZipResponse{ResponseRecorder: httptest.NewRecorder()}
	request := httptest.NewRequest(http.MethodGet, "/api/zip?q=", nil)
	request.RemoteAddr = remote
	request.SetBasicAuth("bob", "pb")
	func() {
		defer func() {
			if reason := recover(); reason != http.ErrAbortHandler {
				t.Errorf("handler ended with %v, want an aborted response", reason)
			}
		}()
		gallery.routes().ServeHTTP(response, request)
	}()
	if response.Code != http.StatusOK || response.Body.Len() == 0 ||
		!strings.Contains(console.String(), "fixture output failure") {
		t.Fatalf("write failure = %d, %d bytes, log %s",
			response.Code, response.Body.Len(), &console)
	}
	if _, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len())); err == nil {
		t.Fatal("write failure produced a complete archive")
	}
}
