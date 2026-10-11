package cast

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPlayerWaitsForVideoCompletionAndStopsOnCancellation(t *testing.T) {
	client, server := net.Pipe()
	peerDone := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		defer server.Close()
		reader := bufio.NewReader(server)
		if err := readCastMessages(reader, 2); err != nil {
			peerDone <- err
			return
		}
		if err := sendJSON(server, "sender-0", heartbeatNamespace, map[string]any{"type": "PING"}); err != nil {
			peerDone <- err
			return
		}
		pong, err := readCastJSON(reader)
		if err != nil || pong["type"] != "PONG" {
			peerDone <- errors.New("player did not answer Cast heartbeat")
			return
		}
		if err := sendJSON(server, "sender-0", receiverNamespace, map[string]any{
			"type": "RECEIVER_STATUS", "status": map[string]any{"applications": []any{}},
		}); err != nil {
			peerDone <- err
			return
		}
		launch, err := readCastJSON(reader)
		if err != nil || launch["type"] != "LAUNCH" {
			peerDone <- errors.New("player did not launch the default receiver")
			return
		}
		if err := sendReceiverStatus(server); err != nil {
			peerDone <- err
			return
		}
		if err := readCastMessages(reader, 1); err != nil {
			peerDone <- err
			return
		}
		first, err := readCastJSON(reader)
		if err != nil || first["type"] != "LOAD" {
			peerDone <- errors.New("player did not load first video")
			return
		}
		if err := sendMediaStatus(server, "PLAYING", ""); err != nil {
			peerDone <- err
			return
		}
		if err := server.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
			peerDone <- err
			return
		}
		if _, err := readMessage(reader); err == nil {
			peerDone <- errors.New("player advanced before video completion")
			return
		} else if networkErr, ok := err.(net.Error); !ok || !networkErr.Timeout() {
			peerDone <- err
			return
		}
		if err := server.SetReadDeadline(time.Time{}); err != nil {
			peerDone <- err
			return
		}
		if err := sendMediaStatus(server, "IDLE", "FINISHED"); err != nil {
			peerDone <- err
			return
		}
		second, err := readCastJSON(reader)
		if err != nil || second["type"] != "LOAD" {
			peerDone <- errors.New("player did not advance after video completion")
			return
		}
		cancel()
		peerDone <- nil
	}()
	used := false
	player := Player{Address: "fixture", Dial: func(context.Context, string) (net.Conn, error) {
		if used {
			t.Fatal("dialed twice")
		}
		used = true
		return client, nil
	}}
	err := player.Play(ctx, []Media{{
		Type: "video", Title: "one", Image: "http://gallery/files/one.jpg",
		Video: "http://gallery/files/one.mp4",
	}}, 0, false)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("play error=%v", err)
	}
	if err := <-peerDone; err != nil {
		t.Fatal(err)
	}
}

func TestPlayerReturnsReceiverAndMediaFailures(t *testing.T) {
	tests := []struct {
		name     string
		response map[string]any
		media    bool
	}{
		{name: "receiver", response: map[string]any{"type": "INVALID_REQUEST"}},
		{name: "media", response: map[string]any{"type": "LOAD_FAILED"}, media: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client, server := net.Pipe()
			peerDone := make(chan error, 1)
			go func() {
				defer server.Close()
				reader := bufio.NewReader(server)
				if err := readCastMessages(reader, 2); err != nil {
					peerDone <- err
					return
				}
				if test.media {
					if err := sendReceiverStatus(server); err != nil {
						peerDone <- err
						return
					}
					if err := readCastMessages(reader, 2); err != nil {
						peerDone <- err
						return
					}
				}
				peerDone <- sendJSON(server, "sender-0", mediaNamespace, test.response)
			}()
			player := Player{Address: "fixture", Dial: func(context.Context, string) (net.Conn, error) {
				return client, nil
			}}
			err := player.Play(context.Background(), []Media{{Type: "image", Image: "http://gallery/files/one.jpg"}}, 0, false)
			if err == nil || !strings.Contains(err.Error(), "rejected request") {
				t.Fatalf("error=%v", err)
			}
			if err := <-peerDone; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGalleryMediaAuthenticatesSelectsSizesAndSkipsMalformedEntries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, password, ok := request.BasicAuth()
		if !ok || username != "owner" || password != "secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		if request.URL.Path != "/gallery/api/database.json" || request.URL.Query().Get("q") != "type:image" {
			http.Error(writer, "wrong request", http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(writer, `{"data":[
			{"type":"image","date":"2024","files":[],"previews":["bad-image-preview-800.jpg"]},
			{"type":"image","date":"2023","files":[{"filename":"large.jpg"}],"previews":["a-image-preview-1280.jpg","a-image-preview-1920.jpg"]},
			{"type":"video","date":"2025","files":[{"filename":"clip.mov"}],"previews":["v-image-preview-600.jpg","v-video-preview-720.mp4","v-video-preview-2160.mp4"]},
			{"type":"image","date":"2022","files":[{"filename":"photo.jpg"}],"previews":["p-image-preview-320.jpg","p-image-preview-800.jpg","p-image-preview-1280.jpg"]}
		]}`) // fixture response
	}))
	defer server.Close()
	authenticated := strings.Replace(server.URL, "://", "://owner:secret@", 1) + "/gallery"
	media, err := GalleryMedia(context.Background(), authenticated, "type:image", 1000, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(media) != 3 || media[0].Title != "photo" || !strings.HasSuffix(media[0].Image, "p-image-preview-800.jpg") {
		t.Fatalf("media=%+v", media)
	}
	if media[1].Title != "large" || !strings.HasSuffix(media[1].Image, "a-image-preview-1920.jpg") {
		t.Fatalf("fallback media=%+v", media[1])
	}
	if media[2].Type != "video" || !strings.HasSuffix(media[2].Video, "v-video-preview-720.mp4") || strings.Contains(media[2].Video, "secret") {
		t.Fatalf("video=%+v", media[2])
	}
}

func TestProxyForwardsAuthenticatedRangesAndRejectsOtherPaths(t *testing.T) {
	content := []byte("0123456789")
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		username, password, ok := request.BasicAuth()
		if !ok || username != "owner" || password != "secret" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		if request.URL.Path != "/gallery/files/movie.mp4" {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("ETag", `"fixture"`)
		http.ServeContent(writer, request, "movie.mp4", time.Unix(1, 0), strings.NewReader(string(content)))
	}))
	defer upstream.Close()
	serverURL := strings.Replace(upstream.URL, "://", "://owner:secret@", 1) + "/gallery"
	publicURL := upstream.URL + "/gallery/files/movie.mp4"
	proxy, media, err := NewProxy(ProxyOptions{
		ServerURL: serverURL, Host: "127.0.0.1", Port: 0,
	}, []Media{{Type: "video", Image: publicURL, Video: publicURL}})
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- proxy.Serve() }()
	request, err := http.NewRequest(http.MethodGet, media[0].Video, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Range", "bytes=2-5")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusPartialContent || string(body) != "2345" || response.Header.Get("Content-Range") != "bytes 2-5/10" {
		t.Fatalf("status=%d range=%q body=%q", response.StatusCode, response.Header.Get("Content-Range"), body)
	}
	for _, target := range []string{proxy.BaseURL + "/files/not-allowed.mp4", proxy.BaseURL + "/files/../secret"} {
		response, err := http.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close() // status is the assertion; the error body is irrelevant
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("target=%s status=%d", target, response.StatusCode)
		}
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := proxy.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("proxy Serve goroutine did not stop")
	}
}

func TestProxyTraversalGuardRunsBeforeAllowList(t *testing.T) {
	upstreamCalled := false
	handler := &proxyHandler{
		upstream: &url.URL{Scheme: "http", Host: "upstream.invalid"},
		client: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			upstreamCalled = true
			return nil, errors.New("must not reach upstream")
		})},
		prefix:  "/session/files/",
		allowed: map[string]bool{"../secret": true},
	}
	request := httptest.NewRequest(http.MethodGet, "http://proxy.invalid/session/files/ok", nil)
	request.URL.Path = "/session/files/../secret"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound || upstreamCalled {
		t.Fatalf("status=%d upstreamCalled=%v", response.Code, upstreamCalled)
	}
}

func TestParseMDNSMessageFindsChromecast(t *testing.T) {
	message := make([]byte, 12)
	binary.BigEndian.PutUint16(message[6:8], 3)
	srv := []byte{0, 0, 0, 0, 31, 73}
	srv = append(srv, dnsEncodedName("cast.local")...)
	message = append(message, dnsRecord("Living._googlecast._tcp.local", 33, srv)...)
	message = append(message, dnsRecord("cast.local", 1, []byte{127, 0, 0, 1})...)
	txt := append([]byte{13}, []byte("md=Chromecast")...)
	txt = append(txt, 7)
	txt = append(txt, []byte("id=abc1")...)
	txt = append(txt, 14)
	txt = append(txt, []byte("fn=Living Room")...)
	message = append(message, dnsRecord("Living._googlecast._tcp.local", 16, txt)...)
	devices, err := ParseMDNSMessage(message)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Host != "127.0.0.1" || devices[0].Port != 8009 || devices[0].Name != "Living Room" {
		t.Fatalf("devices=%+v", devices)
	}
}

func TestDNSNameRejectsCompressionPointerCycle(t *testing.T) {
	if _, _, err := dnsName([]byte{0xc0, 0x00}, 0); err == nil || !strings.Contains(err.Error(), "cyclic") {
		t.Fatalf("cycle error=%v", err)
	}
}

func readCastMessages(reader *bufio.Reader, count int) error {
	for range count {
		if _, err := readMessage(reader); err != nil {
			return err
		}
	}
	return nil
}

func readCastJSON(reader *bufio.Reader) (map[string]any, error) {
	payload, err := readMessage(reader)
	if err != nil {
		return nil, err
	}
	var value map[string]any
	return value, json.Unmarshal([]byte(payload), &value)
}

func sendReceiverStatus(writer io.Writer) error {
	return sendJSON(writer, "sender-0", receiverNamespace, map[string]any{
		"type": "RECEIVER_STATUS",
		"status": map[string]any{"applications": []any{map[string]any{
			"appId": defaultAppID, "transportId": "transport-1", "sessionId": "session-1",
		}}},
	})
}

func sendMediaStatus(writer io.Writer, state, reason string) error {
	status := map[string]any{"playerState": state}
	if reason != "" {
		status["idleReason"] = reason
	}
	return sendJSON(writer, "sender-0", mediaNamespace, map[string]any{
		"type": "MEDIA_STATUS", "status": []any{status},
	})
}

func dnsRecord(name string, kind uint16, value []byte) []byte {
	result := dnsEncodedName(name)
	header := make([]byte, 10)
	binary.BigEndian.PutUint16(header, kind)
	binary.BigEndian.PutUint16(header[2:], 1)
	binary.BigEndian.PutUint16(header[8:], uint16(len(value)))
	result = append(result, header...)
	return append(result, value...)
}

func dnsEncodedName(name string) []byte {
	result := []byte{}
	for label := range strings.SplitSeq(name, ".") {
		result = append(result, byte(len(label)))
		result = append(result, label...)
	}
	return append(result, 0)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (function roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return function(request)
}
