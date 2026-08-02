package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type filesystemRequest struct {
	Operation string             `json:"operation"`
	Filename  string             `json:"filename"`
	Value     string             `json:"value"`
	Units     *[]uint16          `json:"units"`
	Entries   []*filesystemEntry `json:"entries"`
	Lookup    string             `json:"lookup"`
	Entry     *filesystemEntry   `json:"entry"`
}

type filesystemEntry struct {
	ID       string              `json:"id"`
	Filename string              `json:"filename"`
	Size     float64             `json:"size"`
	Sidecars *[]*filesystemEntry `json:"sidecars,omitempty"`
}

type filesystemGroupSnapshot struct {
	Name string   `json:"name"`
	IDs  []string `json:"ids"`
}

func (entry *filesystemEntry) SidecarFilename() string {
	return entry.Filename
}

func (entry *filesystemEntry) SidecarSize() float64 {
	return entry.Size
}

func (entry *filesystemEntry) SidecarList() *[]*filesystemEntry {
	return entry.Sidecars
}

func (entry *filesystemEntry) SetSidecarList(sidecars *[]*filesystemEntry) {
	entry.Sidecars = sidecars
}

func handleFilesystem(decoder *json.Decoder) (any, error) {
	var request filesystemRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode filesystem request: %w", err)
	}

	switch request.Operation {
	case "catalog":
		return map[string]any{"catalog": common.FileTypeSpecs()}, nil
	case "fileType":
		return map[string]common.FileType{
			"type": common.GetFileTypeByExtension(request.Filename),
		}, nil
	case "sha1":
		value := request.Value
		if request.Units != nil {
			value = string(utf16.Decode(*request.Units))
		}
		return map[string]string{"hash": common.SHA1Hex(value)}, nil
	case "map":
		groups, err := common.MapNameToSidecars(request.Entries)
		if failure := filesystemPrototypeFailure(err); failure != nil {
			return failure, nil
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"input":  filesystemEntryIDs(request.Entries),
			"keys":   groups.Keys(),
			"groups": snapshotFilesystemGroups(groups),
		}, nil
	case "group":
		groups, err := common.GroupSidecarFiles(request.Entries)
		if failure := filesystemPrototypeFailure(err); failure != nil {
			return failure, nil
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"input":  filesystemEntryIDs(request.Entries),
			"groups": groups,
		}, nil
	case "lookup":
		groups, err := common.MapNameToSidecars(request.Entries)
		if failure := filesystemPrototypeFailure(err); failure != nil {
			return failure, nil
		}
		if err != nil {
			return nil, err
		}
		first, found, err := common.GetSidecarsByFilename(groups, request.Lookup)
		if failure := filesystemPrototypeFailure(err); failure != nil {
			return failure, nil
		}
		if err != nil {
			return nil, err
		}
		second, secondFound, err := common.GetSidecarsByFilename(groups, request.Lookup)
		if failure := filesystemPrototypeFailure(err); failure != nil {
			return failure, nil
		}
		if err != nil {
			return nil, err
		}
		ids := []string{}
		if found {
			ids = filesystemEntryIDs(*first)
		}
		return map[string]any{
			"found":    found,
			"ids":      ids,
			"sameList": found && secondFound && first == second,
		}, nil
	case "ungroup":
		if request.Entry == nil {
			return nil, errors.New("ungroup requires entry")
		}
		alias := request.Entry.Sidecars
		ungrouped := common.UngroupSidecarFiles(request.Entry)
		aliasIDs := []string{}
		if alias != nil {
			aliasIDs = filesystemEntryIDs(*alias)
		}
		return map[string]any{
			"output": filesystemEntryIDs(ungrouped),
			"entry":  request.Entry,
			"alias":  aliasIDs,
		}, nil
	default:
		return nil, fmt.Errorf(
			"unknown filesystem operation %q",
			request.Operation,
		)
	}
}

func snapshotFilesystemGroups(
	groups *common.SidecarMap[*filesystemEntry],
) []filesystemGroupSnapshot {
	keys := groups.Keys()
	values := groups.Values()
	result := make([]filesystemGroupSnapshot, len(keys))
	for index, key := range keys {
		result[index] = filesystemGroupSnapshot{
			Name: key,
			IDs:  filesystemEntryIDs(*values[index]),
		}
	}
	return result
}

func filesystemEntryIDs(entries []*filesystemEntry) []string {
	result := make([]string, len(entries))
	for index, entry := range entries {
		result[index] = entry.ID
	}
	return result
}

func filesystemPrototypeFailure(err error) map[string]string {
	var prototypeError *common.PrototypeGroupError
	if errors.As(err, &prototypeError) {
		return map[string]string{"error": "TypeError"}
	}
	return nil
}
