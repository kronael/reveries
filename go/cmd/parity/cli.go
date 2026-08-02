package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/cli"
)

type cliRequest struct {
	Operation string            `json:"operation"`
	Key       string            `json:"key"`
	Keys      []string          `json:"keys"`
	Config    map[string]string `json:"config"`
	Env       map[string]string `json:"env"`

	Requests []cliRequest `json:"requests"`
}

type cliResolveRequest struct {
	Object  map[string]any    `json:"object"`
	Keys    []string          `json:"keys"`
	Config  map[string]any    `json:"config"`
	BaseDir string            `json:"baseDir"`
	Env     map[string]string `json:"env"`
}

func handleCLIResolve(decoder *json.Decoder) (any, error) {
	var request cliResolveRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli resolve request: %w", err)
	}

	cli.ResolveAll(request.Object, request.Keys, request.Config, request.BaseDir, request.Env)
	return map[string]any{"object": request.Object}, nil
}

type cliConfigRequest struct {
	Config  map[string]any    `json:"config"`
	BaseDir string            `json:"baseDir"`
	Env     map[string]string `json:"env"`
}

func handleCLIConfig(decoder *json.Decoder) (any, error) {
	var request cliConfigRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli config request: %w", err)
	}
	return map[string]any{
		"config": cli.ResolveConfig(request.Config, request.BaseDir, request.Env),
	}, nil
}

type cliValidateRequest struct {
	Config map[string]any `json:"config"`
}

type validateLog struct {
	messages []string
}

func (log *validateLog) Warn(message string) {
	log.messages = append(log.messages, message)
}

func handleCLIValidate(decoder *json.Decoder) (any, error) {
	var request cliValidateRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli validate request: %w", err)
	}

	log := &validateLog{}
	messages := []string{}
	errorMessage := any(nil)
	if err := cli.ValidateConfig(request.Config, cli.OSPaths(), log); err != nil {
		errorMessage = err.Error()
	}
	messages = append(messages, log.messages...)
	return map[string]any{"error": errorMessage, "warnings": messages}, nil
}

func handleCLI(decoder *json.Decoder) (any, error) {
	var request cliRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode cli request: %w", err)
	}
	return runCLI(request)
}

func runCLI(request cliRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runCLI(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "resolveEnv":
		name, found := cli.ResolveEnv(request.Env, request.Key)
		if !found {
			return map[string]any{"name": false}, nil
		}
		return map[string]any{"name": name}, nil
	case "useEnvDefaults":
		config := map[string]string{}
		for key, value := range request.Config {
			config[key] = value
		}
		cli.UseEnvDefaults(request.Keys, config, request.Env)

		values := []map[string]string{}
		for _, key := range request.Keys {
			values = append(values, map[string]string{"key": key, "value": config[key]})
		}
		return map[string]any{"config": values}, nil
	default:
		return nil, fmt.Errorf("unknown cli operation %q", request.Operation)
	}
}
