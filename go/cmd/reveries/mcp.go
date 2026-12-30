package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/kronael/reveries/go/internal/events"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpSearchInput struct {
	Query string `json:"query"`
}
type mcpIDInput struct {
	ID string `json:"id"`
}
type mcpTagInput struct {
	EntryIDs []string `json:"entry_ids"`
	Tag      string   `json:"tag"`
	Action   string   `json:"action"`
}
type mcpResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (response *mcpResponse) Header() http.Header { return response.header }
func (response *mcpResponse) WriteHeader(status int) {
	if response.status == 0 {
		response.status = status
	}
}
func (response *mcpResponse) Write(data []byte) (int, error) {
	response.WriteHeader(http.StatusOK)
	return response.body.Write(data)
}

func mcpREST(ctx context.Context, original *http.Request, routes http.Handler,
	method, target string, input any) (json.RawMessage, error) {
	var body []byte
	var err error
	if input != nil {
		body, err = json.Marshal(input)
		if err != nil {
			return nil, err
		}
	}
	request := original.Clone(ctx)
	request.Method = method
	request.URL, err = url.Parse(target)
	if err != nil {
		return nil, err
	}
	request.RequestURI = target
	request.Body = io.NopCloser(bytes.NewReader(body))
	request.ContentLength = int64(len(body))
	request.Header.Set("Content-Type", "application/json")
	response := &mcpResponse{header: make(http.Header)}
	routes.ServeHTTP(response, request)
	if response.status < 200 || response.status >= 300 {
		var failure server.APIError
		if json.Unmarshal(response.body.Bytes(), &failure) != nil || failure.Error.Message == "" {
			failure.Error.Message = http.StatusText(response.status)
		}
		return nil, fmt.Errorf("gallery request failed (%d): %s", response.status, failure.Error.Message)
	}
	if !json.Valid(response.body.Bytes()) {
		return nil, errors.New("gallery returned invalid JSON")
	}
	return response.body.Bytes(), nil
}

func addMCPTool[Input any](instance *mcp.Server, name, description string,
	handler func(context.Context, Input) (json.RawMessage, error)) {
	mcp.AddTool[Input, any](instance, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, input Input) (*mcp.CallToolResult, any, error) {
			result, err := handler(ctx, input)
			return nil, map[string]json.RawMessage{"data": result}, err
		})
}

// withoutVectors marks the context of a request whose answer goes through
// mcpEntry. The whole answer is held in memory, where the vectors do not fit.
type withoutVectors struct{}

var mcpEntryID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (gallery *Gallery) mcpHandler(routes http.Handler) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(original *http.Request) *mcp.Server {
		instance := mcp.NewServer(&mcp.Implementation{Name: "reveries", Version: buildVersion}, nil)
		read := func(ctx context.Context, target string) (json.RawMessage, error) {
			return mcpREST(ctx, original, routes, http.MethodGet, target, nil)
		}
		addMCPTool(instance, "search", "Search gallery entries with the gallery query language.",
			func(ctx context.Context, input mcpSearchInput) (json.RawMessage, error) {
				result, err := read(context.WithValue(ctx, withoutVectors{}, true),
					"/api/database.json?"+url.Values{"q": {input.Query}}.Encode())
				if err != nil {
					return nil, err
				}
				var database struct {
					Data json.RawMessage `json:"data"`
				}
				err = json.Unmarshal(result, &database)
				return database.Data, err
			})
		addMCPTool(instance, "get_entry", "Inspect one entry without vector payloads.",
			func(ctx context.Context, input mcpIDInput) (json.RawMessage, error) {
				if !mcpEntryID.MatchString(input.ID) {
					return nil, errors.New("invalid entry id")
				}
				if gallery.snapshot().isTrashed(input.ID) {
					return nil, errors.New("entry not found")
				}
				return read(ctx, "/api/entry/"+input.ID)
			})
		addMCPTool(instance, "tag", "Durably add or remove one tag from gallery entries.",
			func(ctx context.Context, input mcpTagInput) (json.RawMessage, error) {
				action := ""
				switch input.Action {
				case "add":
					action = "addTag"
				case "remove":
					action = "removeTag"
				default:
					return nil, errors.New("tag action must be add or remove")
				}
				for _, id := range input.EntryIDs {
					if !mcpEntryID.MatchString(id) {
						return nil, errors.New("invalid entry id")
					}
				}
				event := events.Event{Type: "userAction", ID: rand.Text(), TargetIDs: input.EntryIDs,
					Actions: []events.Action{{Action: action, Value: input.Tag}}}
				return mcpREST(ctx, original, routes, http.MethodPost, "/api/events", event)
			})
		addMCPTool(instance, "plugins", "Read HTTP service plugin status.",
			func(ctx context.Context, _ struct{}) (json.RawMessage, error) {
				return read(ctx, "/api/plugins.json")
			})
		return instance
	}, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxEventRequestBytes,
		PropagateRequestCancellation: true,
		DisableLocalhostProtection:   true,
	})
	return http.NewCrossOriginProtection().Handler(handler)
}

func mcpEntry(raw json.RawMessage) (json.RawMessage, error) {
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, err
	}
	delete(entry, "similarityHash")
	delete(entry, "similarityEmbeddings")
	delete(entry, "semanticEmbeddings")
	for name, path := range map[string][]string{
		"semanticEmbedding": {"data"},
		"faces":             {"descriptor"},
		"plugin":            {"inferenceVision", "faces", "data", "descriptor"},
	} {
		if raw, found := entry[name]; found {
			var value any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&value); err != nil {
				return nil, err
			}
			deletePath(value, path)
			data, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			entry[name] = data
		}
	}
	var previews []string
	if raw, found := entry["previews"]; found {
		if err := json.Unmarshal(raw, &previews); err != nil {
			return nil, err
		}
	}
	urls := make([]string, 0, len(previews))
	for _, preview := range previews {
		parts := strings.Split(preview, "/")
		for index, part := range parts {
			if part == "" || part == "." || part == ".." || strings.Contains(part, "\\") {
				return nil, errors.New("invalid preview path")
			}
			parts[index] = url.PathEscape(part)
		}
		urls = append(urls, "files/"+strings.Join(parts, "/"))
	}
	data, err := json.Marshal(urls)
	if err != nil {
		return nil, err
	}
	entry["previewUrls"] = data
	return json.Marshal(entry)
}

// deletePath deletes the property at the end of path, in every item of a list
// on the way.
func deletePath(value any, path []string) {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			deletePath(item, path)
		}
	case map[string]any:
		if len(path) == 1 {
			delete(value, path[0])
			return
		}
		deletePath(value[path[0]], path[1:])
	}
}
