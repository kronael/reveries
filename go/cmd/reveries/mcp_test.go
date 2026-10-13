package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type mcpTestResult struct {
	IsError           bool `json:"isError"`
	StructuredContent struct {
		Data json.RawMessage `json:"data"`
	} `json:"structuredContent"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func mcpRPC(t *testing.T, server *httptest.Server, prefix, user, method string, params any) json.RawMessage {
	t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{
		"Content-Type": "application/json", "Accept": "application/json, text/event-stream",
		"MCP-Protocol-Version": "2025-11-25",
	}
	for key, value := range basicHeader(user) {
		if user != "" {
			headers[key] = value
		}
	}
	status, _, received := httpCall(t, server.Client(), http.MethodPost, server.URL+prefix+"/mcp", string(body), headers)
	if status != http.StatusOK {
		t.Fatalf("%s: HTTP %d %s", method, status, received)
	}
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(received, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Error) != 0 {
		t.Fatalf("%s: protocol error %s", method, response.Error)
	}
	return response.Result
}

func mcpTool(t *testing.T, server *httptest.Server, prefix, user, name string, arguments any) mcpTestResult {
	t.Helper()
	raw := mcpRPC(t, server, prefix, user, "tools/call", map[string]any{"name": name, "arguments": arguments})
	var result mcpTestResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// Real MCP requests keep authentication, query filters and the exact bounded tool surface.
func TestMCPProtocolUsesRESTIdentityAtRootAndPrefix(t *testing.T) {
	for _, prefix := range []string{"", "/gallery"} {
		t.Run(prefix, func(t *testing.T) {
			gallery := newHTTPTestGallery(t, "server:\n  prefix: '"+prefix+"'\n  auth:\n    users: [{username: owner, password: '{PLAIN}secret'}, {username: agent, password: '{PLAIN}secret', filter: 'not object:boat'}]\n    rules: [{type: deny, value: all}]\n")
			server := startHTTPTestGallery(t, gallery)
			status, _, _ := httpCall(t, server.Client(), http.MethodPost, server.URL+prefix+"/mcp", `{}`, nil)
			if status != http.StatusUnauthorized {
				t.Fatalf("unauthenticated = %d", status)
			}
			initialized := mcpRPC(t, server, prefix, "agent:secret", "initialize", map[string]any{
				"protocolVersion": "2025-11-25", "capabilities": map[string]any{},
				"clientInfo": map[string]any{"name": "contract-test", "version": "1"},
			})
			if !bytes.Contains(initialized, []byte(`"name":"reveries"`)) {
				t.Fatalf("initialize: %s", initialized)
			}
			listed := mcpRPC(t, server, prefix, "agent:secret", "tools/list", map[string]any{})
			var list struct {
				Tools []struct {
					Name string `json:"name"`
				} `json:"tools"`
			}
			if err := json.Unmarshal(listed, &list); err != nil {
				t.Fatal(err)
			}
			names := []string{}
			for _, tool := range list.Tools {
				names = append(names, tool.Name)
			}
			slices.Sort(names)
			want := []string{"delete_collection", "get_collection", "get_entry", "list_collections", "plugins", "put_collection", "search", "tag"}
			if !reflect.DeepEqual(names, want) {
				t.Fatalf("tools=%v", names)
			}
			result := mcpTool(t, server, prefix, "agent:secret", "search", map[string]any{"query": "object:boat"})
			if result.IsError || string(result.StructuredContent.Data) != "[]" {
				t.Fatalf("agent filter: %+v", result)
			}
			owner := mcpTool(t, server, prefix, "owner:secret", "search", map[string]any{"query": "object:boat"})
			var entries []map[string]json.RawMessage
			if owner.IsError || json.Unmarshal(owner.StructuredContent.Data, &entries) != nil || len(entries) == 0 {
				t.Fatalf("owner search: %+v", owner)
			}
			var id string
			if err := json.Unmarshal(entries[0]["id"], &id); err != nil {
				t.Fatal(err)
			}
			inspected := mcpTool(t, server, prefix, "owner:secret", "get_entry", map[string]any{"id": id})
			if inspected.IsError || !bytes.Contains(inspected.StructuredContent.Data, []byte(id)) {
				t.Fatalf("get_entry: %+v", inspected)
			}
			var metadata map[string]json.RawMessage
			if err := json.Unmarshal(inspected.StructuredContent.Data, &metadata); err != nil {
				t.Fatal(err)
			}
			if _, found := metadata["tagQueries"]; !found {
				t.Fatal("MCP get_entry did not use the entry route projection")
			}
			var embedding map[string]json.RawMessage
			if err := json.Unmarshal(metadata["semanticEmbedding"], &embedding); err != nil {
				t.Fatal(err)
			}
			if _, exists := embedding["data"]; exists {
				t.Fatal("MCP exposed embedding vector")
			}
			var previews []string
			if err := json.Unmarshal(metadata["previewUrls"], &previews); err != nil {
				t.Fatal(err)
			}
			if len(previews) == 0 || !strings.HasPrefix(previews[0], "files/") {
				t.Fatalf("previews=%v", previews)
			}
			plugins := mcpTool(t, server, prefix, "owner:secret", "plugins", map[string]any{})
			if plugins.IsError || !json.Valid(plugins.StructuredContent.Data) {
				t.Fatalf("plugins: %+v", plugins)
			}
		})
	}
}

// MCP mutations use the REST projector, survive reload and reject invalid input before append.
func TestMCPMutationsPersistThroughREST(t *testing.T) {
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webappDir(t))
	eventFile := filepath.Join(t.TempDir(), "events.db")
	config := writeConfig(t, "database: {file: '"+filepath.Join(fixture, "database.db")+"'}\n"+
		"storage: {dir: '"+filepath.Join(fixture, "storage")+"'}\n"+
		"events: {file: '"+eventFile+"'}\n")
	gallery, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(gallery.routes())
	defer server.Close()
	entries := gallery.snapshot().entries
	id, _ := entries[0].Fields["id"].(string)
	collection := map[string]any{"id": "mcp-album", "name": "Album", "kind": "slideshow", "entry_ids": []string{id}}
	saved := mcpTool(t, server, "", "", "put_collection", collection)
	if saved.IsError {
		t.Fatalf("put_collection: %+v", saved)
	}
	list := mcpTool(t, server, "", "", "list_collections", map[string]any{})
	if list.IsError || !bytes.Contains(list.StructuredContent.Data, []byte("mcp-album")) {
		t.Fatalf("list: %+v", list)
	}
	got := mcpTool(t, server, "", "", "get_collection", map[string]any{"id": "mcp-album"})
	if got.IsError || !bytes.Equal(got.StructuredContent.Data, saved.StructuredContent.Data) {
		t.Fatalf("get: %+v", got)
	}
	tagged := mcpTool(t, server, "", "", "tag", map[string]any{"entry_ids": []string{id}, "tag": "mcp-tag", "action": "add"})
	if tagged.IsError {
		t.Fatalf("tag: %+v", tagged)
	}
	status, _, data := httpCall(t, server.Client(), http.MethodGet, server.URL+"/api/database.json?q=id:"+id, "", nil)
	if status != http.StatusOK || !bytes.Contains(data, []byte("mcp-tag")) {
		t.Fatalf("REST tag=%d %s", status, data)
	}
	before, err := os.ReadFile(eventFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []struct {
		name string
		args any
	}{
		{"tag", map[string]any{"entry_ids": []string{id}, "tag": "bad", "action": "wipe"}},
		{"tag", map[string]any{"entry_ids": []string{}, "tag": "bad", "action": "add"}},
		{"tag", map[string]any{"entry_ids": []string{id}, "tag": " ", "action": "add"}},
		{"tag", map[string]any{"entry_ids": []string{id}, "tag": "bad", "action": "add", "extra": true}},
		{"delete_collection", map[string]any{"id": "../../api/events"}},
		{"put_collection", map[string]any{"id": "bad", "name": "", "kind": "album", "entry_ids": []string{id}}},
		{"get_entry", map[string]any{"id": strings.Repeat("f", 40)}},
	} {
		result := mcpTool(t, server, "", "", invalid.name, invalid.args)
		if !result.IsError {
			t.Fatalf("invalid %s succeeded: %+v", invalid.name, result)
		}
	}
	after, err := os.ReadFile(eventFile)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("rejected tool changed event log: %v", err)
	}
	failed := mcpTool(t, server, "", "", "search",
		map[string]any{"query": "bogus:dog"})
	if !failed.IsError || len(failed.Content) != 1 ||
		!strings.Contains(failed.Content[0].Text, "Unknown cmp mapping. key=bogus, op=:") {
		t.Fatalf("query failure lost REST detail: %+v", failed)
	}
	restarted, err := loadGallery(config)
	if err != nil {
		t.Fatal(err)
	}
	if len(restarted.collections()) != 1 || restarted.collections()[0].ID != "mcp-album" {
		t.Fatalf("restarted=%+v", restarted.collections())
	}
	projected := restarted.snapshot().entries
	if !bytes.Contains(projected[0].Raw, []byte("mcp-tag")) {
		t.Fatal("restart lost accepted tag")
	}
	removed := mcpTool(t, server, "", "", "delete_collection", map[string]any{"id": "mcp-album"})
	if removed.IsError || len(gallery.collections()) != 0 {
		t.Fatalf("delete: %+v", removed)
	}
}

func TestMCPEntryOmitsEveryVectorPayload(t *testing.T) {
	raw := json.RawMessage(`{"id":"a","similarityHash":"legacy",` +
		`"similarityEmbeddings":{"data":[1]},"semanticEmbeddings":{"data":[1]},` +
		`"semanticEmbedding":{"model":"siglip","version":"v1","data":[1,0]},` +
		`"faces":[{"age":30,"descriptor":[1,2]}],"previews":["ab/cd/preview.jpg"]}`)
	data, err := mcpEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]any
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"similarityHash", "similarityEmbeddings", "semanticEmbeddings"} {
		if _, found := entry[field]; found {
			t.Errorf("%s is exposed", field)
		}
	}
	embedding, _ := entry["semanticEmbedding"].(map[string]any)
	if _, found := embedding["data"]; found || embedding["version"] != "v1" {
		t.Errorf("semanticEmbedding = %v", entry["semanticEmbedding"])
	}
	faces, _ := entry["faces"].([]any)
	face, _ := faces[0].(map[string]any)
	if _, found := face["descriptor"]; found || face["age"] != 30.0 {
		t.Errorf("faces = %v", entry["faces"])
	}
	if !reflect.DeepEqual(entry["previewUrls"], []any{"files/ab/cd/preview.jpg"}) {
		t.Errorf("previewUrls = %v", entry["previewUrls"])
	}
}

// Public proxy hosts work while cross-origin MCP writes and oversized bodies fail.
func TestMCPHTTPBoundaries(t *testing.T) {
	gallery := newHTTPTestGallery(t, "")
	server := startHTTPTestGallery(t, gallery)
	for _, test := range []struct {
		method, body, origin string
		want                 int
	}{
		{http.MethodGet, "", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "{}", "https://other.example", http.StatusForbidden},
		{http.MethodPost, strings.Repeat(" ", maxEventRequestBytes+1), "", http.StatusRequestEntityTooLarge},
	} {
		headers := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
		if test.origin != "" {
			headers["Origin"] = test.origin
		}
		status, _, body := httpCall(t, server.Client(), test.method, server.URL+"/mcp", test.body, headers)
		if status != test.want {
			t.Fatalf("%s boundary: %d %s", test.method, status, body)
		}
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "gallery.example.test"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", "2025-11-25")
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("public host=%d %s err=%v", response.StatusCode, body, err)
	}
}
