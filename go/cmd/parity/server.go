package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type serverRequest struct {
	Operation string       `json:"operation"`
	Rules     []serverRule `json:"rules"`
	IP        string       `json:"ip"`

	Requests []serverRequest `json:"requests"`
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
	default:
		return nil, fmt.Errorf("unknown server operation %q", request.Operation)
	}
}

func toServerRules(rules []serverRule) []server.Rule {
	result := make([]server.Rule, len(rules))
	for index, rule := range rules {
		result[index] = server.Rule{Type: rule.Type, Value: rule.Value}
	}
	return result
}
