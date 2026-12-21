package common

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// LocalInferenceClient connects directly to the host's loopback interface.
func LocalInferenceClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: localInferenceTransport}
}

var localInferenceTransport = &http.Transport{
	DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(host, "localhost") {
			host = "127.0.0.1"
		}
		if !net.ParseIP(host).IsLoopback() {
			return nil, fmt.Errorf("inference requires a loopback address: %s", host)
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, net.JoinHostPort(host, port))
	},
	IdleConnTimeout: 90 * time.Second,
}
