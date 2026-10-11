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

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/reveries-gallery/reveries/go/internal/events"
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
type mcpCollectionInput struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	EntryIDs []string `json:"entry_ids"`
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
		var failure struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(response.body.Bytes(), &failure) != nil || failure.Message == "" {
			failure.Message = http.StatusText(response.status)
		}
		return nil, fmt.Errorf("gallery request failed (%d): %s", response.status, failure.Message)
	}
	if !json.Valid(response.body.Bytes()) {
		return nil, errors.New("gallery returned invalid JSON")
	}
	return append(json.RawMessage{}, response.body.Bytes()...), nil
}

func addMCPTool[Input any](instance *mcp.Server, name, description string,
	handler func(context.Context, Input) (json.RawMessage, error)) {
	mcp.AddTool[Input, any](instance, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, input Input) (*mcp.CallToolResult, any, error) {
			result, err := handler(ctx, input)
			return nil, map[string]json.RawMessage{"data": result}, err
		})
}

var mcpEntryID = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (gallery *Gallery) mcpHandler(routes http.Handler) http.Handler {
	handler := mcp.NewStreamableHTTPHandler(func(original *http.Request) *mcp.Server {
		instance := mcp.NewServer(&mcp.Implementation{Name: "reveries", Version: defaultVersion}, nil)
		read := func(ctx context.Context, target string) (json.RawMessage, error) {
			return mcpREST(ctx, original, routes, http.MethodGet, target, nil)
		}
		addMCPTool(instance, "search", "Search gallery entries with the gallery query language.",
			func(ctx context.Context, input mcpSearchInput) (json.RawMessage, error) {
				result, err := read(ctx, "/api/database.json?"+url.Values{"q": {input.Query}}.Encode())
				if err != nil {
					return nil, err
				}
				var database struct {
					Data []json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal(result, &database); err != nil {
					return nil, err
				}
				for index, entry := range database.Data {
					database.Data[index], err = mcpEntry(entry)
					if err != nil {
						return nil, err
					}
				}
				return json.Marshal(database.Data)
			})
		addMCPTool(instance, "get_entry", "Inspect one entry without vector payloads.",
			func(ctx context.Context, input mcpIDInput) (json.RawMessage, error) {
				if !mcpEntryID.MatchString(input.ID) {
					return nil, errors.New("invalid entry id")
				}
				result, err := read(ctx, "/api/database.json?q=id:"+input.ID)
				if err != nil {
					return nil, err
				}
				var database struct {
					Data []json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal(result, &database); err != nil {
					return nil, err
				}
				if len(database.Data) != 1 {
					return nil, errors.New("entry not found")
				}
				return mcpEntry(database.Data[0])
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
		addMCPTool(instance, "put_collection", "Durably replace an album or slideshow and its ordered members.",
			func(ctx context.Context, input mcpCollectionInput) (json.RawMessage, error) {
				collection := events.Collection{ID: input.ID, Name: input.Name, Kind: input.Kind, EntryIDs: input.EntryIDs}
				return mcpREST(ctx, original, routes, http.MethodPut,
					"/api/collections/"+url.PathEscape(input.ID), collection)
			})
		addMCPTool(instance, "delete_collection", "Durably delete one collection.",
			func(ctx context.Context, input mcpIDInput) (json.RawMessage, error) {
				return mcpREST(ctx, original, routes, http.MethodDelete,
					"/api/collections/"+url.PathEscape(input.ID), nil)
			})
		addMCPTool(instance, "list_collections", "List collections in saved order.",
			func(ctx context.Context, _ struct{}) (json.RawMessage, error) {
				return read(ctx, "/api/collections.json")
			})
		addMCPTool(instance, "get_collection", "Read one collection and its ordered member IDs.",
			func(ctx context.Context, input mcpIDInput) (json.RawMessage, error) {
				return read(ctx, "/api/collections/"+url.PathEscape(input.ID))
			})
		addMCPTool(instance, "plugins", "Read compiled and HTTP service plugin status.",
			func(ctx context.Context, _ struct{}) (json.RawMessage, error) {
				return read(ctx, "/api/plugins.json")
			})
		return instance
	}, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxEventRequestBytes,
		PropagateRequestCancellation: true,
		// Public proxy hosts use the gallery auth boundary and cross-origin protection.
		DisableLocalhostProtection: true,
	})
	return http.NewCrossOriginProtection().Handler(handler)
}

func mcpEntry(raw json.RawMessage) (json.RawMessage, error) {
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, err
	}
	delete(entry, "similarityEmbeddings")
	delete(entry, "semanticEmbeddings")
	if raw, found := entry["semanticEmbedding"]; found {
		var embedding map[string]json.RawMessage
		if err := json.Unmarshal(raw, &embedding); err != nil {
			return nil, err
		}
		delete(embedding, "data")
		data, err := json.Marshal(embedding)
		if err != nil {
			return nil, err
		}
		entry["semanticEmbedding"] = data
	}
	if raw, found := entry["faces"]; found {
		var faces []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &faces); err != nil {
			return nil, err
		}
		for _, face := range faces {
			delete(face, "descriptor")
		}
		data, err := json.Marshal(faces)
		if err != nil {
			return nil, err
		}
		entry["faces"] = data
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
