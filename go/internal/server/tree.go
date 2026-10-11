package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

type TreeChild struct {
	Type string          `json:"type"`
	Name string          `json:"name"`
	Hash string          `json:"hash"`
	Data json.RawMessage `json:"data,omitempty"`
}

type TreeObject struct {
	Type string      `json:"type"`
	Hash string      `json:"hash"`
	Data []TreeChild `json:"data"`
}

type treeNode struct {
	path []string
	data []TreeChild
}

// BuildTree preserves entry order and returns only objects in this projection.
func BuildTree(
	entries []*query.Entry, monthGroupSize, ignoreRecentYears, year int,
) (string, map[string]TreeObject, error) {
	if monthGroupSize < 1 || monthGroupSize > 12 || ignoreRecentYears < 0 {
		return "", nil, fmt.Errorf("invalid database tree grouping")
	}
	objects := make(map[string]TreeObject)
	stack := []*treeNode{{data: []TreeChild{}}}
	pop := func(to int) string {
		var hash string
		for index := len(stack) - 1; index >= to; index-- {
			node := stack[index]
			lines := make([]string, len(node.data))
			for index, child := range node.data {
				lines[index] = child.Type + " " + child.Hash + "  " + child.Name
			}
			hash = common.CreateHash(strings.Join(lines, "\n"))
			objects[hash] = TreeObject{
				Type: "home-gallery/database-tree@2.0", Hash: hash, Data: node.data,
			}
			if index > 0 {
				parent := stack[index-1]
				parent.data = append(parent.data, TreeChild{
					Type: "tree", Name: strings.Join(node.path, "/"), Hash: hash,
				})
			}
		}
		stack = stack[:to]
		return hash
	}
	for index, entry := range entries {
		date, _ := entry.Fields["date"].(string)
		if len(date) < 7 {
			return "", nil, fmt.Errorf("entry %d has no tree date", index)
		}
		entryYear, err := strconv.Atoi(date[:4])
		if err != nil {
			return "", nil, fmt.Errorf("entry %d has invalid tree year", index)
		}
		month, err := strconv.Atoi(date[5:7])
		if err != nil || month < 1 || month > 12 {
			return "", nil, fmt.Errorf("entry %d has invalid tree month", index)
		}
		if entryYear <= year-ignoreRecentYears {
			month += (monthGroupSize - month%monthGroupSize) % monthGroupSize
		}
		path := []string{date[:4], fmt.Sprintf("%02d", month)}
		for depth := 1; depth <= len(path); depth++ {
			if depth < len(stack) && slices.Equal(stack[depth].path, path[:depth]) {
				continue
			}
			if depth < len(stack) {
				pop(depth)
			}
			stack = append(stack, &treeNode{
				path: slices.Clone(path[:depth]), data: []TreeChild{},
			})
		}
		files, _ := entry.Fields["files"].([]any)
		if len(files) == 0 {
			return "", nil, fmt.Errorf("entry %d has no source file", index)
		}
		file, _ := files[0].(map[string]any)
		name, _ := file["filename"].(string)
		hash, _ := entry.Fields["hash"].(string)
		if name == "" || hash == "" {
			return "", nil, fmt.Errorf("entry %d has no tree filename or hash", index)
		}
		node := stack[len(path)]
		node.data = append(node.data, TreeChild{
			Type: "entry", Name: name, Hash: hash, Data: entry.Raw,
		})
	}
	return pop(0), objects, nil
}
