package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/server"
)

type queryCacheRequest struct {
	Operation   string              `json:"operation"`
	ContextType string              `json:"contextType"`
	Entries     []string            `json:"entries"`
	Steps       []queryCacheStep    `json:"steps"`
	Requests    []queryCacheRequest `json:"requests"`
}

type queryCacheStep struct {
	Kind    string `json:"kind"`
	Entry   int    `json:"entry"`
	Action  string `json:"action"`
	Entries []int  `json:"entries"`
}

type queryCacheLog struct {
	messages []map[string]string
}

func (log *queryCacheLog) Trace(message string) { log.record("trace", message) }
func (log *queryCacheLog) Debug(message string) { log.record("debug", message) }

func (log *queryCacheLog) record(level, message string) {
	log.messages = append(log.messages, map[string]string{
		"level": level,
		"msg":   message,
	})
}

func handleQueryCache(decoder *json.Decoder) (any, error) {
	var request queryCacheRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode query cache request: %w", err)
	}
	return runQueryCache(request)
}

func runQueryCache(request queryCacheRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runQueryCache(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "queryTextCache":
		return runQueryCacheScenario(request), nil
	default:
		return nil, fmt.Errorf("unknown query cache operation %q", request.Operation)
	}
}

func runQueryCacheScenario(request queryCacheRequest) any {
	log := &queryCacheLog{}
	if !server.UsesQueryTextCache(request.ContextType) {
		log.Debug("Skip query text cache for non server contexts")
		return map[string]any{
			"registered": false,
			"texts":      []string{},
			"calls":      0,
			"logs":       log.messages,
			"cached":     0,
		}
	}
	log.Debug("Use text cache for queries")

	entries := make([]*server.TextEntry, len(request.Entries))
	for index, id := range request.Entries {
		entries[index] = &server.TextEntry{ID: id}
	}

	cache := server.NewQueryTextCache(log)
	calls := 0
	textFn := cache.TextFn(func(entry *server.TextEntry) string {
		calls++
		return fmt.Sprintf("text:%s:%d", entry.ID, calls)
	})

	texts := []string{}
	for _, step := range request.Steps {
		switch step.Kind {
		case "text":
			texts = append(texts, textFn(entries[step.Entry]))
		case "serverEvent":
			cache.HandleServerEvent(step.Action)
		case "databaseEvent":
			updated := make([]*server.TextEntry, len(step.Entries))
			for index, entry := range step.Entries {
				updated[index] = entries[entry]
			}
			cache.HandleDatabaseEvent(step.Action, updated)
		}
	}

	messages := log.messages
	if messages == nil {
		messages = []map[string]string{}
	}
	return map[string]any{
		"registered": true,
		"texts":      texts,
		"calls":      calls,
		"logs":       messages,
	}
}
