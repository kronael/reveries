package common

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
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
		if !strings.Contains(err.Error(), "inference requires a loopback or private address") {
			t.Fatal(err)
		}
	}
}

func TestInferenceAddressSet(t *testing.T) {
	var local []netip.Addr
	for _, raw := range []string{"::1", "127.0.0.1", "10.1.2.3", "::ffff:192.168.0.1", "172.31.0.1", "fd00::1"} {
		local = append(local, netip.MustParseAddr(raw))
	}
	if err := checkInferenceAddresses(local); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"169.254.1.1", "fe80::1", "172.32.0.1", "2001:db8::1", "::ffff:192.0.2.1"} {
		if checkInferenceAddresses(append(local, netip.MustParseAddr(raw))) == nil {
			t.Errorf("accepted mixed result with %s", raw)
		}
	}
}

func TestLocalhostIsIPv4Loopback(t *testing.T) {
	for _, host := range []string{"LocalHost", "localhost."} {
		addresses, err := inferenceAddresses(context.Background(), host)
		if err != nil || len(addresses) != 1 || addresses[0] != netip.MustParseAddr("127.0.0.1") {
			t.Fatalf("%s resolved to %v, %v", host, addresses, err)
		}
	}
}
