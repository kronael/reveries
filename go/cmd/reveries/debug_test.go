package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestHTTPDebugConsoleValidatesTheTokenAndBody(t *testing.T) {
	gallery := newHTTPTestGallery(t,
		"server: {remoteConsoleToken: correct-token}\n",
	)
	server := startHTTPTestGallery(t, gallery)
	valid := `{"clientId":"browser","date":"2026-10-11T00:00:00Z",` +
		`"debugToken":"correct-token","debugSession":"test",` +
		`"method":"log","args":[]}`
	status, _, body := httpCall(
		t, server.Client(), http.MethodPost, server.URL+"/api/debug/console",
		valid, map[string]string{"Content-Type": "application/json"},
	)
	if status != http.StatusCreated || len(body) != 0 {
		t.Fatalf("valid event = %d %s", status, body)
	}

	cases := []struct {
		name        string
		body        string
		contentType string
		want        int
	}{
		{"wrong token", strings.Replace(valid, "correct-token", "wrong", 1), "application/json", 400},
		{"missing args", strings.Replace(valid, `,"args":[]`, "", 1), "application/json", 400},
		{"malformed", `{`, "application/json", 400},
		{"trailing json", valid + `{}`, "application/json", 400},
		{"wrong media type", valid, "text/plain", 400},
		{
			"too large",
			`{"clientId":"` + strings.Repeat("x", debugBodyLimit+1) + `"}`,
			"application/json",
			413,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			status, header, body := httpCall(
				t, server.Client(), http.MethodPost,
				server.URL+"/api/debug/console", test.body,
				map[string]string{"Content-Type": test.contentType},
			)
			if status != test.want || !strings.Contains(header.Get("Content-Type"), "application/json") {
				t.Fatalf("response = %d %q %s", status, header.Get("Content-Type"), body)
			}
		})
	}

	status, _, body = httpCall(
		t, server.Client(), http.MethodGet, server.URL+"/api/debug/console", "", nil,
	)
	if status != http.StatusMethodNotAllowed || !strings.Contains(string(body), `"code":405`) {
		t.Fatalf("wrong method = %d %s", status, body)
	}
}

func TestRemoteDebugTokenGeneratesOnlyForShortConfiguredValues(t *testing.T) {
	if token, err := remoteDebugToken(""); err != nil || token != "" {
		t.Fatalf("disabled token = %q, %v", token, err)
	}
	if token, err := remoteDebugToken("fixed-token"); err != nil || token != "fixed-token" {
		t.Fatalf("fixed token = %q, %v", token, err)
	}
	token, err := remoteDebugToken("tiny")
	if err != nil || len(token) != 13 || token[6] != '-' {
		t.Fatalf("generated token = %q, %v", token, err)
	}
}
