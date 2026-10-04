package main

import (
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type jsSortRequest struct {
	Cases []jsSortCase `json:"cases"`
}

type jsSortCase struct {
	Items      [][2]float64 `json:"items"`
	Direction  float64      `json:"direction"`
	Comparator string       `json:"comparator"`
}

func handleJSSort(decoder *json.Decoder) (any, error) {
	var request jsSortRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode js sort request: %w", err)
	}

	permutations := make([][]int, len(request.Cases))
	for index, testCase := range request.Cases {
		order := make([]int, len(testCase.Items))
		for position := range order {
			order[position] = position
		}
		items := testCase.Items
		direction := testCase.Direction
		compare := func(left, right int) float64 {
			a, b := items[left], items[right]
			if testCase.Comparator == "arbitrary" {
				return float64((int64(left)*2654435761+int64(right)*40503)%7 - 3)
			}
			if testCase.Comparator == "consistent" {
				if a[0] != b[0] {
					return a[0] - b[0]
				}
				return a[1] - b[1]
			}
			if a[0] == b[0] {
				if a[1] <= b[1] {
					return direction
				}
				return -direction
			}
			if a[0] < b[0] {
				return direction
			}
			return -direction
		}
		common.SortJS(order, compare)
		permutations[index] = order
	}
	return map[string]any{"permutations": permutations}, nil
}
