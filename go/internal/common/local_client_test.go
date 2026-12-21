package common

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLocalInferenceRejectsRemoteAddressAndRedirect(t *testing.T) {
	client := LocalInferenceClient(time.Second)
	remote := "http://192.0.2.1/extract"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, remote, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	for _, endpoint := range []string{remote, server.URL} {
		response, err := client.Post(endpoint, "image/jpeg", strings.NewReader("test"))
		if err == nil {
			response.Body.Close()
			t.Fatal("remote inference accepted")
		}
		if !strings.Contains(err.Error(), "inference requires a loopback address") {
			t.Fatal(err)
		}
	}
}
