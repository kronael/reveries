package common

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// LocalInferenceClient connects directly to loopback and private addresses.
func LocalInferenceClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: localInferenceTransport}
}

var localInferenceTransport = &http.Transport{
	DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if err := checkInferenceAddresses(addresses); err != nil {
			return nil, err
		}
		var dialer net.Dialer
		for _, addr := range addresses {
			var conn net.Conn
			conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(addr.Unmap().String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, err
	},
	IdleConnTimeout: 90 * time.Second,
}

func checkInferenceAddresses(addresses []netip.Addr) error {
	if len(addresses) == 0 {
		return fmt.Errorf("no inference addresses")
	}
	for _, addr := range addresses {
		addr = addr.Unmap()
		if !addr.IsLoopback() && !addr.IsPrivate() {
			return fmt.Errorf("inference requires a loopback or private address: %s", addr)
		}
	}
	return nil
}
