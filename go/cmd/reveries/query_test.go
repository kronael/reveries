package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

const filteredUsers = `server:
  auth:
    users:
      - {username: owner, password: '{PLAIN}owner'}
      - {username: agent, password: '{PLAIN}agent', filter: 'not object:boat'}
    rules: [{type: deny, value: all}]
`

func databaseCall(query string, headers map[string]string) call {
	path := "/api/database.json"
	if query != "" {
		path += "?" + query
	}
	return call{path: path, peer: loopback, headers: headers}
}

type databaseBody struct {
	Limit  *int `json:"limit"`
	Offset *int `json:"offset"`
	Data   []struct {
		ID      string  `json:"id"`
		Width   float64 `json:"width"`
		Objects []struct {
			Class string `json:"class"`
		} `json:"objects"`
		Files []struct {
			Filename string `json:"filename"`
		} `json:"files"`
	} `json:"data"`
}

func (body databaseBody) hasObject(class string) bool {
	for _, entry := range body.Data {
		for _, object := range entry.Objects {
			if object.Class == class {
				return true
			}
		}
	}
	return false
}

func readDatabaseBody(t *testing.T, recorder *httptest.ResponseRecorder) databaseBody {
	t.Helper()
	if recorder.Code != 200 {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body)
	}
	var body databaseBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not a database: %v", err)
	}
	return body
}

func errorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not an error: %v: %s", err, recorder.Body)
	}
	if body.Error.Code != recorder.Code {
		t.Errorf("error code %d, status %d", body.Error.Code, recorder.Code)
	}
	return body.Error.Message
}

func TestQuerySelectsFromTheDatabase(t *testing.T) {
	routes := newRoutes(t, "")

	all := readDatabaseBody(t, databaseCall("", nil).serve(routes))
	if len(all.Data) != 16 {
		t.Fatalf("an absent q selects %d entries, want 16", len(all.Data))
	}
	dogs := readDatabaseBody(t, databaseCall("q=object:dog", nil).serve(routes))
	if len(dogs.Data) != 1 || dogs.Data[0].Files[0].Filename != "golden-retriever.jpg" {
		t.Errorf("object:dog selects %+v, want the retriever", dogs.Data)
	}
	none := readDatabaseBody(t, databaseCall("q=", nil).serve(routes))
	if len(none.Data) != 16 {
		t.Errorf("an empty q selects %d entries, want 16", len(none.Data))
	}

	for query, increasing := range map[string]bool{
		"order by width": false, "order by width asc": true,
	} {
		ordered := readDatabaseBody(t, databaseCall("q="+url.QueryEscape(query), nil).serve(routes))
		if len(ordered.Data) != 16 {
			t.Fatalf("%s selects %d entries, want 16", query, len(ordered.Data))
		}
		for index := 1; index < len(ordered.Data); index++ {
			previous, current := ordered.Data[index-1].Width, ordered.Data[index].Width
			if increasing && previous > current || !increasing && previous < current {
				t.Errorf("%s: width %v before %v", query, previous, current)
			}
		}
	}
}

func TestQueryFailuresAreA400WithTheCauseHidden(t *testing.T) {
	routes := newRoutes(t, "")

	cases := []struct {
		query string
		want  string
	}{
		{
			"q=bogus:dog",
			"Failed to filter database with query 'bogus:dog': Error: " +
				"Unknown cmp mapping. key=bogus, op=:",
		},
		{
			"q=year:abc",
			"Failed to filter database with query 'year:abc': Error: " +
				"Unknown cmp mapping. key=year, op==",
		},
		{
			"q=tag+in+%28x%29",
			"Failed to filter database with query 'tag in (x)': Error: " +
				"Unknown inList compare mapping. key=tag is unknown",
		},
		{
			"q=a&q=b",
			"Failed to filter database with query 'a,b': Error: " +
				"Failed to parse query 'a,b': TypeError: text?.trim is not a function",
		},
	}
	for _, test := range cases {
		recorder := databaseCall(test.query, nil).serve(routes)
		if recorder.Code != 400 {
			t.Errorf("%s: status %d, want 400", test.query, recorder.Code)
			continue
		}
		if got := errorMessage(t, recorder); got != test.want {
			t.Errorf("%s: message %q, want %q", test.query, got, test.want)
		}
	}

	recorder := databaseCall("q=%28", nil).serve(routes)
	prefix := "Failed to filter database with query '(': Error: " +
		"Failed to parse query '(': Error: "
	if recorder.Code != 400 || !strings.HasPrefix(errorMessage(t, recorder), prefix) {
		t.Errorf("q=(: status %d, body %s", recorder.Code, recorder.Body)
	}
}

func TestBracketedQueryParametersFailLikeARepeatedOne(t *testing.T) {
	routes := newRoutes(t, "")

	for _, query := range []string{"q[]=a", "q[0]=a", "q[x]=y", "q=b&q[]=a"} {
		recorder := databaseCall(query, nil).serve(routes)
		if recorder.Code != 400 {
			t.Errorf("%s: status %d, want 400", query, recorder.Code)
			continue
		}
		if got := errorMessage(t, recorder); !strings.HasSuffix(
			got, "TypeError: text?.trim is not a function",
		) {
			t.Errorf("%s: message %q", query, got)
		}
	}

	if got := readDatabaseBody(t, databaseCall("q=boat&other[]=a", nil).serve(routes)); len(got.Data) == 0 {
		t.Error("a bracketed parameter other than q changed the answer")
	}
}

func TestAShareIDWithABadEscapeIsA400(t *testing.T) {
	server := httptest.NewServer(newRoutes(t, ""))
	defer server.Close()

	for _, path := range []string{"/view/%zz", "/share/%zz"} {
		connection, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, err = fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n", path)
		if err != nil {
			t.Fatal(err)
		}
		status, err := bufio.NewReader(connection).ReadString('\n')
		_ = connection.Close()
		if err != nil || !strings.HasPrefix(status, "HTTP/1.1 400 ") {
			t.Errorf("%s: %q, %v", path, status, err)
		}
	}
}

func TestPagingFollowsTheQuery(t *testing.T) {
	routes := newRoutes(t, "")

	whole := readDatabaseBody(t, databaseCall("q=boat", nil).serve(routes))
	if len(whole.Data) == 0 || len(whole.Data) >= 10 {
		t.Fatalf("q=boat selects %d entries, the test needs one to nine", len(whole.Data))
	}
	paged := readDatabaseBody(t, databaseCall("q=boat&limit=1", nil).serve(routes))
	if paged.Limit == nil || *paged.Limit != len(whole.Data) {
		t.Errorf("limit = %v, want the floor %d", paged.Limit, len(whole.Data))
	}
	if len(paged.Data) != len(whole.Data) {
		t.Errorf("page holds %d entries, want %d", len(paged.Data), len(whole.Data))
	}

	second := readDatabaseBody(t, databaseCall("limit=12&offset=10", nil).serve(routes))
	if len(second.Data) != 6 || *second.Offset != 10 {
		t.Errorf("limit 12 offset 10: %d entries, offset %v", len(second.Data), second.Offset)
	}
}

func TestAUserFilterHidesWhatItNamesFromThatUserOnly(t *testing.T) {
	routes := newRoutes(t, filteredUsers)
	agent := basicHeader("agent:agent")
	owner := basicHeader("owner:owner")

	ownerBody := readDatabaseBody(t, databaseCall("", owner).serve(routes))
	if len(ownerBody.Data) != 16 || !ownerBody.hasObject("boat") {
		t.Fatalf("the owner sees %d entries, want all 16 with a boat", len(ownerBody.Data))
	}

	for _, query := range []string{"", "q=boat", "q=object:boat", "q=object:boat%20or%20dog"} {
		body := readDatabaseBody(t, databaseCall(query, agent).serve(routes))
		if body.hasObject("boat") {
			t.Errorf("%q: the agent sees a boat", query)
		}
		if query == "" && len(body.Data) >= 16 {
			t.Errorf("the agent sees %d entries, want fewer than 16", len(body.Data))
		}
	}
	if body := readDatabaseBody(t, databaseCall("q=object:boat", agent).serve(routes)); len(body.Data) != 0 {
		t.Errorf("object:boat selects %d entries for the agent", len(body.Data))
	}
}

type indexState struct {
	Disabled []string `json:"disabled"`
	Pages    struct {
		Disabled  []string `json:"disabled"`
		MediaView struct {
			Disabled []string `json:"disabled"`
		} `json:"mediaView"`
	} `json:"pages"`
	SearchPage searchPage `json:"searchPage"`
}

func readIndexState(t *testing.T, page string) indexState {
	t.Helper()
	const marker = `<script id="gallery" type="application/json">`
	start := strings.Index(page, marker)
	if start < 0 {
		t.Fatalf("page has no state: %s", page)
	}
	var state indexState
	decoder := json.NewDecoder(strings.NewReader(page[start+len(marker):]))
	if err := decoder.Decode(&state); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	return state
}

func indexEntryIDs(t *testing.T, page string) []string {
	t.Helper()
	ids := []string{}
	for _, entry := range readIndexState(t, page).SearchPage.Items {
		ids = append(ids, entry.ID)
	}
	return ids
}

func TestAUserFilterHoldsOnTheIndexPage(t *testing.T) {
	routes := newRoutes(t, filteredUsers)

	hidden := readDatabaseBody(t, databaseCall("q=object:boat", basicHeader("owner:owner")).serve(routes))
	hiddenIDs := map[string]bool{}
	for _, entry := range hidden.Data {
		hiddenIDs[entry.ID] = true
	}

	page := call{path: "/", peer: loopback, headers: basicHeader("agent:agent")}.serve(routes)
	ids := indexEntryIDs(t, page.Body.String())
	if len(ids) == 0 || len(ids) >= 16 {
		t.Errorf("the agent's index page holds %d entries", len(ids))
	}
	for _, id := range ids {
		if hiddenIDs[id] {
			t.Errorf("the agent's index page holds the hidden entry %s", id)
		}
	}

	owner := call{path: "/", peer: loopback, headers: basicHeader("owner:owner")}.serve(routes)
	if got := len(indexEntryIDs(t, owner.Body.String())); got != 16 {
		t.Errorf("the owner's index page holds %d entries, want 16", got)
	}
}

func TestAPublicFilterAppliesToARequestWithoutAUser(t *testing.T) {
	routes := newRoutes(t, "server:\n  auth:\n    public: {filter: 'object:dog'}\n")

	body := readDatabaseBody(t, databaseCall("", nil).serve(routes))
	if len(body.Data) != 1 || !body.hasObject("dog") {
		t.Errorf("the public filter leaves %d entries", len(body.Data))
	}
}

func TestAFilterThatCannotRunFailsStartup(t *testing.T) {
	cases := []struct {
		filter string
		want   []string
	}{
		{"bogus:x", []string{`"agent"`, "Unknown cmp mapping. key=bogus, op=:"}},
		{"year:abc", []string{`"agent"`, "Unknown cmp mapping. key=year"}},
		{"tag in (x)", []string{`"agent"`, "Unknown inList compare mapping. key=tag"}},
		{"exists(tag)", []string{`"agent"`, "Unknown exists mapping. key=tag"}},
		{"(", []string{`"agent"`, "does not parse"}},
		{"order by date", []string{`"agent"`, "no filter expression"}},
	}
	for _, test := range cases {
		fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
		config := writeConfig(t, "database: {file: "+filepath.Join(fixture, "database.db")+"}\n"+
			"storage: {dir: "+filepath.Join(fixture, "storage")+"}\n"+
			"server:\n  auth:\n    users:\n      - {username: agent, password: x, filter: '"+test.filter+"'}\n")
		_, err = loadGallery(config)
		if err == nil {
			t.Errorf("%q: loadGallery succeeded", test.filter)
			continue
		}
		for _, part := range test.want {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("%q: error %q lacks %q", test.filter, err, part)
			}
		}
	}
}

func TestAViewPageCarriesItsWindowAndItsMetaTags(t *testing.T) {
	routes := newRoutes(t, "")
	all := readDatabaseBody(t, databaseCall("", nil).serve(routes))
	id := all.Data[0].ID[:7]

	for _, path := range []string{"/view/" + id, "/view/" + id + "/more", "/VIEW/" + id} {
		page := call{path: path, peer: loopback}.serve(routes).Body.String()
		if got := indexEntryIDs(t, page); len(got) != len(all.Data) || !contains(got, all.Data[0].ID) {
			t.Errorf("%s: entries %v, want %s", path, got, all.Data[0].ID)
		}
		if !strings.Contains(page, `<meta property="og:title" content="`) {
			t.Errorf("%s: no og:title in %s", path, page)
		}
		if strings.Contains(page, `"database"`) {
			t.Errorf("%s: a view page disables features", path)
		}
	}

	for _, path := range []string{"/view/zzzzzz", "/view/ab", "/view/%E2%82%AC%E2%82%AC%E2%82%AC%E2%82%AC", "/share/zzzzzz"} {
		page := call{path: path, peer: loopback}.serve(routes).Body.String()
		if got := indexEntryIDs(t, page); len(got) != 0 {
			t.Errorf("%s: entries %v, want none", path, got)
		}
		if strings.Contains(page, "og:title") {
			t.Errorf("%s: meta tags for no entry", path)
		}
	}

	other := call{path: "/search/" + id, peer: loopback}.serve(routes).Body.String()
	if got := indexEntryIDs(t, other); len(got) != 16 || strings.Contains(other, "og:title") {
		t.Errorf("a path that is no share page carries %d entries", len(got))
	}
}

func TestAShareAddressesTheForwardedHost(t *testing.T) {
	routes := newRoutes(t, "")
	all := readDatabaseBody(t, databaseCall("", nil).serve(routes))
	id := all.Data[0].ID[:7]

	request := httptest.NewRequest("GET", "/view/"+id, nil)
	request.Host = "192.0.2.7:8443"
	request.RemoteAddr = loopback
	request.Header.Set("X-Forwarded-Proto", "https, http")
	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, request)

	want := `<meta property="og:url" content="https://192.0.2.7:8443/share/` + id + `"/>`
	if !strings.Contains(recorder.Body.String(), want) {
		t.Errorf("page lacks %s: %s", want, recorder.Body)
	}
}

func TestASharePageDisablesWhatItCannotServe(t *testing.T) {
	routes := newRoutes(t, "webapp: {pages: {disabled: [map], mediaView: {disabled: [nav]}}}\n")
	all := readDatabaseBody(t, databaseCall("", nil).serve(routes))
	id := all.Data[0].ID[:7]

	state := readIndexState(t, call{path: "/share/" + id, peer: loopback}.serve(routes).Body.String())
	for _, name := range []string{"serverEvents", "edit"} {
		if !contains(state.Disabled, name) {
			t.Errorf("disabled %v lacks %s", state.Disabled, name)
		}
	}
	if got := state.Pages.Disabled; got[0] != "map" || !contains(got, "video") || !contains(got, "tag") {
		t.Errorf("pages.disabled = %v", got)
	}
	if got := state.Pages.MediaView.Disabled; got[0] != "nav" || !contains(got, "annotation") {
		t.Errorf("pages.mediaView.disabled = %v", got)
	}

	view := readIndexState(t, call{path: "/view/" + id, peer: loopback}.serve(routes).Body.String())
	if contains(view.Disabled, "database") || len(view.Pages.Disabled) != 1 {
		t.Errorf("a view page changed the disabled lists: %+v", view)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestAShareNeverRevealsAHiddenEntry(t *testing.T) {
	routes := newRoutes(t, filteredUsers)
	boats := readDatabaseBody(t, databaseCall("q=object:boat", basicHeader("owner:owner")).serve(routes))
	if len(boats.Data) == 0 {
		t.Fatal("the fixture has no boat")
	}
	id := boats.Data[0].ID[:7]

	agent := call{path: "/view/" + id, peer: loopback, headers: basicHeader("agent:agent")}.serve(routes)
	if got := indexEntryIDs(t, agent.Body.String()); len(got) != 0 {
		t.Errorf("the agent's view page holds %v", got)
	}
	if strings.Contains(agent.Body.String(), "og:title") {
		t.Errorf("the agent's view page carries meta tags for a hidden entry")
	}

	owner := call{path: "/view/" + id, peer: loopback, headers: basicHeader("owner:owner")}.serve(routes)
	if got := indexEntryIDs(t, owner.Body.String()); !contains(got, boats.Data[0].ID) {
		t.Errorf("the owner's view page holds %v", got)
	}
}
