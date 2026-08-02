package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/database"
)

type databaseRequest struct {
	Operation string `json:"operation"`

	Type string      `json:"type"`
	Data []wireValue `json:"data"`

	BaseVersion string `json:"baseVersion"`

	Requests []databaseRequest `json:"requests"`
}

type databaseLog struct {
	messages []map[string]string
}

func (log *databaseLog) Debug(message string) { log.record("debug", message) }
func (log *databaseLog) Info(message string)  { log.record("info", message) }

func (log *databaseLog) record(level, message string) {
	log.messages = append(log.messages, map[string]string{
		"level": level,
		"msg":   message,
	})
}

func handleDatabase(decoder *json.Decoder) (any, error) {
	var request databaseRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode database request: %w", err)
	}
	return runDatabase(request)
}

func runDatabase(request databaseRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runDatabase(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "fileType":
		fileType := database.DatabaseFileType()
		return map[string]any{"type": fileType.String()}, nil
	case "migrationsFor":
		versions := []string{}
		base := common.NewSemVer(request.BaseVersion)
		for _, migration := range database.MigrationsFor(base, database.Migrations()) {
			versions = append(versions, migration.Version)
		}
		return map[string]any{"versions": versions}, nil
	case "migrate":
		return runDatabaseMigrate(request)
	default:
		return nil, fmt.Errorf("unknown database operation %q", request.Operation)
	}
}

func runDatabaseMigrate(request databaseRequest) (any, error) {
	entries := make([]*common.JSObject, len(request.Data))
	for index, value := range request.Data {
		decoded, err := value.decode()
		if err != nil {
			return nil, err
		}
		object, ok := decoded.(common.JSObject)
		if !ok {
			return nil, fmt.Errorf("database entry %d is not an object", index)
		}
		entries[index] = &object
	}

	log := &databaseLog{}
	data := &database.Database{Type: request.Type, Data: entries}
	if err := database.Migrate(data, log); err != nil {
		return map[string]any{"error": err.Error()}, nil
	}

	serialized := []string{}
	for _, entry := range entries {
		text, err := common.Serialize(*entry)
		if err != nil {
			return nil, err
		}
		serialized = append(serialized, text)
	}

	messages := log.messages
	if messages == nil {
		messages = []map[string]string{}
	}
	return map[string]any{
		"type":    data.Type,
		"entries": serialized,
		"logs":    messages,
		"error":   nil,
	}, nil
}
