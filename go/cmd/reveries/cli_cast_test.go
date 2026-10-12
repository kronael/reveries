package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gallerycast "github.com/reveries-gallery/reveries/go/internal/cast"
)

type failAfterWriter struct{ writes int }

func (writer *failAfterWriter) Write(value []byte) (int, error) {
	writer.writes++
	if writer.writes > 1 {
		return 0, errors.New("fixture output failure")
	}
	return len(value), nil
}

func TestPlayWithCastProxyServesMediaAndCloses(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/files/image.jpg" {
			http.NotFound(writer, request)
			return
		}
		_, _ = io.WriteString(writer, "image") // fixture response
	}))
	defer upstream.Close()
	proxy, media, err := gallerycast.NewProxy(gallerycast.ProxyOptions{
		ServerURL: upstream.URL, Host: "127.0.0.1", Port: 0,
	}, []gallerycast.Media{{Type: "image", Image: upstream.URL + "/files/image.jpg"}})
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("player stopped")
	err = playWithCastProxy(context.Background(), proxy, func(context.Context) error {
		response, err := http.Get(media[0].Image)
		if err != nil {
			return err
		}
		data, readErr := io.ReadAll(response.Body)
		if err := errors.Join(readErr, response.Body.Close()); err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK || string(data) != "image" {
			return errors.New("proxy returned wrong media")
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error=%v", err)
	}
	requestContext, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, media[0].Image, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := http.DefaultClient.Do(request); err == nil {
		t.Fatal("proxy still accepts connections after player stopped")
	}
}

func TestRunCastCLIClosesProxyAfterLaterSetupFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/database.json" {
			http.NotFound(writer, request)
			return
		}
		_, _ = io.WriteString(writer, `{"type":"home-gallery/database@1.3.0","data":[{"id":"one","files":[],"previews":["preview.jpg"]}]}`)
	}))
	defer server.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	output := &failAfterWriter{}
	err = runCastCLI(context.Background(), cliInvocation{values: map[string]any{
		"serverUrl": server.URL, "proxy": true, "proxyIp": "127.0.0.1", "port": float64(port),
	}}, cliRuntime{out: output, env: map[string]string{"REVERIES_CAST_ADDRESS": "127.0.0.1:1"}})
	if err == nil || !strings.Contains(err.Error(), "fixture output failure") {
		t.Fatalf("error=%v", err)
	}
	rebound, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("proxy listener leaked: %v", err)
	}
	_ = rebound.Close()
}
