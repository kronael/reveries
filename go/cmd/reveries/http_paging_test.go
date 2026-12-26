package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestDatabaseWireAndPaginationPreserveFixtureOrder(t *testing.T) {
	routes := newRoutes(t, "")
	ids := []string{
		"e268dbb03b404267f39cec9de368d0d5700e8075",
		"403eb372e8727ba9a6b3509f54721a20a900dea6",
		"4fe24e1a255936f2c307194bd57e5f6a38cacda3",
		"ccc9180113ee2806b402f174ed7bdd43ab6c9f54",
		"1effd5b35d539e47090dfe3a81dd17e70556a00d",
		"a9b866ad8d32b8b70e7eeb9786f9e3d3664505b6",
		"3520be683f79f729faa1d19877d064b35d2bbce7",
		"6784274f53a6c8e20461ea2077cddda4dae3e916",
		"3964ab8c263d588aa4860517443900eb21908686",
		"e55e5daf1533c6fd4665b00d3a440ae1753d9e92",
		"a10ca430972669924a8b49ae320ade6f69b2ac62",
		"df73799ef9ceed8d439c63ab3c21e68c6a6c77ef",
		"c02a0f664edc54a795e0a077525c5b978d703e5e",
		"e0d3f29e3a46b99eb0bf9370fb23137067470512",
		"ed97908852c9ee7a49f7ead37c328e2279d55a6a",
		"802078a8f2b262f73493a4be0336583b0e18c9ee",
	}
	cases := []struct {
		name, query string
		ids         []string
		limit       *int
		offset      *int
	}{
		{"full database", "", ids, nil, nil},
		{"small limit", "limit=5", ids[:5], new(5), new(0)},
		{"offset page", "limit=5&offset=2", ids[2:7], new(5), new(2)},
		{"explicit zero offset", "offset=0", ids, new(16), new(0)},
		{"limit past length", "limit=100", ids, new(100), new(0)},
		{"the largest limit", "offset=1&limit=9223372036854775807", ids[1:], new(9223372036854775807), new(1)},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			response := databaseCall(test.query, nil).serve(routes)
			if response.Code != http.StatusOK ||
				!strings.Contains(response.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("database response = %d %s", response.Code, response.Body)
			}
			var body struct {
				Type    string `json:"type"`
				Created string `json:"created"`
				Limit   *int   `json:"limit"`
				Offset  *int   `json:"offset"`
				Data    []struct {
					ID string `json:"id"`
				} `json:"data"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Type != "home-gallery/database@1.3.0" ||
				body.Created != "2026-08-05T21:06:19.193Z" {
				t.Fatalf("database identity = %q %q", body.Type, body.Created)
			}
			if !reflect.DeepEqual(body.Limit, test.limit) ||
				!reflect.DeepEqual(body.Offset, test.offset) {
				t.Errorf("page limit/offset = %v/%v, want %v/%v",
					body.Limit, body.Offset, test.limit, test.offset)
			}
			actual := make([]string, len(body.Data))
			for i, entry := range body.Data {
				actual[i] = entry.ID
			}
			if !reflect.DeepEqual(actual, test.ids) {
				t.Errorf("page IDs = %v, want %v", actual, test.ids)
			}
		})
	}
	t.Run("invalid limit", func(t *testing.T) {
		response := databaseCall("limit=abc", nil).serve(routes)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid limit status = %d %s, want 400", response.Code, response.Body)
		}
	})
}

func TestDeclaredFixturePreviewReturnsAnImage(t *testing.T) {
	routes := newRoutes(t, "")
	response := call{
		path: "/files/e2/68/dbb03b404267f39cec9de368d0d5700e8075-image-preview-128.jpg",
		peer: loopback,
	}.serve(routes)
	if response.Code != http.StatusOK ||
		!strings.HasPrefix(response.Header().Get("Content-Type"), "image/") ||
		response.Body.Len() <= 100 {
		t.Fatalf("declared preview = %d, %s, %d bytes", response.Code,
			response.Header().Get("Content-Type"), response.Body.Len())
	}
}
