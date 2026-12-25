package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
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

const zipPassword = "tokavi-47"

func postZip(login string, form url.Values) adminCall {
	form.Set("password", zipPassword)
	return postAs(login, "/api/zip", form)
}

// decryptZip opens every member, because a member left in the clear has no salt
// and fails its checksum.
func decryptZip(t *testing.T, archive *zip.Reader) map[string]string {
	t.Helper()
	contents := map[string]string{}
	for _, file := range archive.File {
		raw, err := file.OpenRaw()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(raw)
		if err != nil {
			t.Fatal(err)
		}
		plain := decryptMember(data, zipPassword)
		if file.Flags&1 == 0 || file.Method != zip.Store || len(plain) < 12 ||
			plain[11] != byte(file.ModifiedTime>>8) || crc32.ChecksumIEEE(plain[12:]) != file.CRC32 {
			t.Fatalf("%s is not a stored member under the password: flags %x, method %d, %d bytes",
				file.Name, file.Flags, file.Method, len(data))
		}
		contents[file.Name] = string(plain[12:])
	}
	return contents
}

func decryptMember(data []byte, password string) []byte {
	keys := newZipKeys(password)
	plain := make([]byte, len(data))
	for index, encrypted := range data {
		plain[index] = encrypted ^ keys.mask()
		keys.update(plain[index])
	}
	return plain
}

// The bytes come from Info-ZIP: zip -0 -X -P tokavi-47 with "original a".
func TestZipKeysMatchInfoZip(t *testing.T) {
	encrypted, err := hex.DecodeString("672ec0e891b6d60af8a5f7359c57c0df9ea315b6b027")
	if err != nil {
		t.Fatal(err)
	}
	if plain := decryptMember(encrypted, zipPassword); string(plain[12:]) != "original a" {
		t.Fatalf("decrypted %q", plain[12:])
	}
}

func TestZipNeedsAPassword(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	routes := gallery.routes()
	for _, form := range []url.Values{{"q": {""}}, {"id": {aliceEntry}}, {"q": {""}, "password": {"short"}}} {
		response := postAs(bobPass, "/api/zip", form).serve(routes)
		if response.Code != http.StatusBadRequest || strings.Contains(response.Body.String(), "PK") {
			t.Errorf("%v = %d %s, want 400", form, response.Code, response.Body)
		}
	}
	for _, path := range []string{"/api/zip?q=", "/api/zip?q=&password=" + zipPassword} {
		if response := (adminCall{path: path, login: bobPass}).serve(routes); response.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d, want 405", path, response.Code)
		}
	}
	filtered := postZip(bobPass, url.Values{})
	filtered.path += "?q=tag:b"
	if disposition := filtered.serve(routes).Header().Get("Content-Disposition"); !strings.Contains(disposition, "Tag b.zip") {
		t.Errorf("a query in the address gives %q, want its own photos only", disposition)
	}
	if response := postAs(bobPass, "/api/zip?password="+zipPassword, url.Values{"q": {""}}).serve(routes); response.Code != http.StatusBadRequest {
		t.Errorf("a password in the address = %d, want 400", response.Code)
	}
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
		login   string
		cookie  string
		archive string
		files   []string
	}{
		{"filtered", "", alicePass, "", `"All photos.zip"`, []string{"photos/a.jpg"}},
		{"unfiltered", "", bobPass, "", `"All photos.zip"`, []string{"photos/b.jpg", "photos/a.jpg"}},
		{"query", "tag:b", bobPass, "", `"Tag b.zip"`, []string{"photos/b.jpg"}},
		{"ordered", "order by date desc", bobPass, "", `"All photos.zip"`, []string{"photos/a.jpg", "photos/b.jpg"}},
		{"share", "", "", cookies[0].String(), `"All photos.zip"`, []string{"photos/a.jpg"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			zipCall := postZip(test.login, url.Values{"q": {test.query}})
			zipCall.headers = map[string]string{"Cookie": test.cookie}
			response := zipCall.serve(routes)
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
				if !file.Modified.Equal(time.Date(2024, 6, 1, 12, 30, 0, 0, time.UTC)) {
					t.Errorf("%s modified = %v", file.Name, file.Modified)
				}
			}
			for name, content := range decryptZip(t, archive) {
				want := "original a"
				if name == "photos/b.jpg" {
					want = "original b"
				}
				if content != want {
					t.Errorf("%s = %q, want %q", name, content, want)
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
		queries []string
		user    string
		code    int
	}{
		{[]string{"tag:missing"}, bobPass, http.StatusNotFound},
		{[]string{"tag:private"}, bobPass, http.StatusNotFound},
		{[]string{"tag:b"}, alicePass, http.StatusNotFound},
		{[]string{"("}, bobPass, http.StatusBadRequest},
		{[]string{"", "tag:b"}, bobPass, http.StatusBadRequest},
	} {
		response := postZip(test.user, url.Values{"q": test.queries}).serve(routes)
		if response.Code != test.code || response.Header().Get("Content-Type") == "application/zip" {
			t.Errorf("query %q = %d %s, want %d", test.queries, response.Code, response.Body, test.code)
		}
		if test.code == http.StatusNotFound &&
			!strings.Contains(response.Body.String(), "No downloadable photos") {
			t.Errorf("empty archive error = %s", response.Body)
		}
	}
}

func TestZipOfSelectedPhotos(t *testing.T) {
	gallery, _ := newZipTestGallery(t)
	response := postZip(bobPass, url.Values{"id": {aliceEntry, bobEntry, strings.Repeat("c", 40), "unknown"}}).serve(gallery.routes())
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
	response := postZip(bobPass, url.Values{"q": {""}}).serve(gallery.routes())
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
	response := postZip(bobPass, url.Values{"q": {""}}).serve(gallery.routes())
	archive, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatalf("zip = %d %s: %v", response.Code, response.Body, err)
	}
	if response.Header().Get("Content-Length") != strconv.Itoa(response.Body.Len()) ||
		len(archive.File) != 2 || archive.File[0].Name != "photos/b.jpg" {
		t.Fatalf("zip = %v, first %+v", response.Header(), archive.File[0])
	}
	if note := decryptZip(t, archive)["Missing photos.txt"]; !strings.Contains(note, "photos/a.jpg") {
		t.Fatalf("note = %q", note)
	}
	response = postZip(alicePass, url.Values{"q": {""}}).serve(gallery.routes())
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
	request := httptest.NewRequest(http.MethodPost, "/api/zip", strings.NewReader("password="+zipPassword))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
