package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type serverRequest struct {
	Operation string       `json:"operation"`
	Rules     []serverRule `json:"rules"`
	IP        string       `json:"ip"`

	Users     []serverUser               `json:"users"`
	Username  string                     `json:"username"`
	Password  string                     `json:"password"`
	Headers   map[string]json.RawMessage `json:"headers"`
	Forwarded []string                   `json:"forwardedFor"`

	Requests []serverRequest `json:"requests"`
}

type serverUser struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type serverRule struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

func handleServer(decoder *json.Decoder) (any, error) {
	var request serverRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode server request: %w", err)
	}
	return runServer(request)
}

func runServer(request serverRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runServer(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "compileRules":
		compiled := []map[string]any{}
		for _, rule := range server.CompileRules(toServerRules(request.Rules)) {
			compiled = append(compiled, map[string]any{
				"type":          rule.Type,
				"value":         rule.Value,
				"networkPrefix": wireNumber(rule.NetworkPrefix),
				"networkMask":   wireNumber(rule.NetworkMask),
			})
		}
		return map[string]any{"rules": compiled}, nil
	case "isWhitelistIp":
		compiled := server.CompileRules(toServerRules(request.Rules))
		return map[string]any{
			"allowed": server.IsWhitelistIP(compiled, request.IP),
		}, nil
	case "defaultRules":
		values := []string{}
		for _, rule := range server.DefaultIPWhitelistRules() {
			values = append(values, rule.Type+":"+rule.Value)
		}
		return map[string]any{"rules": values}, nil
	case "matchesUser":
		auth := server.NewAuth(toServerUsers(request.Users), nil, discardLog())
		return map[string]any{
			"matches": auth.Matches(request.Username, request.Password),
		}, nil
	case "clientIp":
		return map[string]any{
			"ip": server.ClientIP(paritySocketAddress, request.Forwarded),
		}, nil
	case "authRequest":
		return runAuthRequest(request)
	default:
		return nil, fmt.Errorf("unknown server operation %q", request.Operation)
	}
}

// paritySocketAddress is the peer the oracle's requests come from.
const paritySocketAddress = "127.0.0.1:40000"

func discardLog() *log.Logger {
	return log.New(io.Discard, "", 0)
}

func toServerUsers(users []serverUser) []server.User {
	result := make([]server.User, len(users))
	for index, user := range users {
		result[index] = server.User{Username: user.Username, Password: user.Password}
	}
	return result
}

// runAuthRequest sends one request through the chain the gallery mounts, in
// front of a handler that names the user it saw, and reports what the client
// receives. A missing rules list selects the default rules.
func runAuthRequest(request serverRequest) (any, error) {
	var rules []server.Rule
	if request.Rules != nil {
		rules = toServerRules(request.Rules)
	}
	auth := server.NewAuth(toServerUsers(request.Users), rules, discardLog())

	echo := http.HandlerFunc(func(writer http.ResponseWriter, httpRequest *http.Request) {
		username, ignoreAuth := server.RequestUser(httpRequest.Context())
		body := map[string]any{"username": nil, "ignoreAuth": nil}
		if username != "" {
			body["username"] = username
		}
		if known, isBool := ignoreAuth.(bool); isBool {
			body["ignoreAuth"] = known
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(writer).Encode(body)
	})

	httpRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	httpRequest.RemoteAddr = paritySocketAddress
	for name, raw := range request.Headers {
		values, err := headerValues(raw)
		if err != nil {
			return nil, fmt.Errorf("header %s: %w", name, err)
		}
		for _, value := range values {
			// The wire form: a server strips the blanks around a header value.
			httpRequest.Header.Add(name, strings.Trim(value, " \t"))
		}
	}
	recorder := httptest.NewRecorder()
	server.WithUser(auth.Middleware(echo)).ServeHTTP(recorder, httpRequest)

	result := recorder.Result()
	defer result.Body.Close()
	text, err := io.ReadAll(result.Body)
	if err != nil {
		return nil, err
	}
	contentType := result.Header.Get("Content-Type")
	var body any = string(text)
	if strings.HasPrefix(contentType, "application/json") {
		var parsed any
		if err := json.Unmarshal(text, &parsed); err != nil {
			return nil, fmt.Errorf("decode echo body: %w", err)
		}
		body = parsed
	}
	var challenge any
	if value := result.Header.Get("WWW-Authenticate"); value != "" {
		challenge = value
	}
	return map[string]any{
		"status":          result.StatusCode,
		"contentType":     contentType,
		"wwwAuthenticate": challenge,
		"body":            body,
	}, nil
}

// headerValues reads a header given as one string or a list of lines.
func headerValues(raw json.RawMessage) ([]string, error) {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return nil, err
	}
	return many, nil
}

func toServerRules(rules []serverRule) []server.Rule {
	result := make([]server.Rule, len(rules))
	for index, rule := range rules {
		result[index] = server.Rule{Type: rule.Type, Value: rule.Value}
	}
	return result
}
