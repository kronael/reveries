package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestTextInAPhotoFollowsTheUsersFilter(t *testing.T) {
	server := newAccessServer(t)
	for login, want := range map[string]string{photoLinksAlice: `"total":1`, photoLinksBob: `"total":0`} {
		path := "/api/search.json?q=" + url.QueryEscape(`text:"hlavni nadrazi"`)
		if status, body := photoLinkCall(t, server, http.MethodGet, path, login, nil); status != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s searches: %d %s, want %s", login, status, body, want)
		}
	}
	if status, body := photoLinkCall(t, server, http.MethodGet, "/api/entry/"+aliceEntry, photoLinksAlice, nil); status != http.StatusOK || !strings.Contains(body, "Hlavní nádraží") {
		t.Errorf("alice's details: %d %s", status, body)
	}
	if status, _ := photoLinkCall(t, server, http.MethodGet, "/api/entry/"+aliceEntry, photoLinksBob, nil); status != http.StatusNotFound {
		t.Errorf("bob's details: %d, want 404", status)
	}
}
