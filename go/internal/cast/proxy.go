package cast

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProxyOptions configures the receiver-visible HTTP media proxy.
type ProxyOptions struct {
	ServerURL string
	Host      string
	Port      int
	Insecure  bool
	Client    *http.Client
}

// Proxy forwards only the media files selected for one Cast session.
// Serve is blocking; callers own the one long-lived goroutine used to run it.
type Proxy struct {
	BaseURL  string
	server   *http.Server
	listener net.Listener
	cancel   context.CancelFunc
}

// NewProxy binds the proxy and rewrites media URLs, but does not start serving.
func NewProxy(options ProxyOptions, media []Media) (*Proxy, []Media, error) {
	upstream, err := url.Parse(options.ServerURL)
	if err != nil {
		return nil, nil, err
	}
	if upstream.Scheme != "http" && upstream.Scheme != "https" {
		return nil, nil, fmt.Errorf("unsupported gallery URL scheme %q", upstream.Scheme)
	}
	if upstream.Host == "" {
		return nil, nil, errors.New("gallery URL has no host")
	}
	host := options.Host
	if host == "" {
		host = LocalIPv4()
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(options.Port)))
	if err != nil {
		return nil, nil, err
	}
	session, err := proxySession()
	if err != nil {
		return nil, nil, errors.Join(err, listener.Close())
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	baseURL := (&url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(host, strconv.Itoa(actualPort)),
		Path:   "/" + session,
	}).String()
	allowed, rewritten, err := proxyMedia(upstream, baseURL, media)
	if err != nil {
		return nil, nil, errors.Join(err, listener.Close())
	}
	client := options.Client
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			// This behavior is explicitly selected by the Cast --insecure flag.
			InsecureSkipVerify: options.Insecure, //nolint:gosec
		}
		client = &http.Client{Transport: transport, Timeout: 0}
	}
	handler := &proxyHandler{
		upstream: upstream,
		client:   client,
		prefix:   "/" + session + "/files/",
		allowed:  allowed,
	}
	proxyContext, cancel := context.WithCancel(context.Background())
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return proxyContext
		},
	}
	return &Proxy{
		BaseURL: baseURL, server: server, listener: listener, cancel: cancel,
	}, rewritten, nil
}

// Serve accepts proxy requests until Shutdown is called.
func (proxy *Proxy) Serve() error {
	err := proxy.server.Serve(proxy.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown stops the proxy and interrupts active receiver range requests.
func (proxy *Proxy) Shutdown(ctx context.Context) error {
	proxy.cancel()
	// A Cast receiver may hold a video response open indefinitely. This proxy
	// belongs to one slideshow, so cancellation closes those connections rather
	// than waiting for them to drain like a general-purpose HTTP server.
	closeErr := proxy.server.Close()
	if err := ctx.Err(); err != nil {
		return errors.Join(err, closeErr)
	}
	return closeErr
}

// Close releases a proxy that was bound but never served.
func (proxy *Proxy) Close() error {
	proxy.cancel()
	serverErr := proxy.server.Close()
	listenerErr := proxy.listener.Close()
	if errors.Is(serverErr, http.ErrServerClosed) || errors.Is(serverErr, net.ErrClosed) {
		serverErr = nil
	}
	if errors.Is(listenerErr, net.ErrClosed) {
		listenerErr = nil
	}
	return errors.Join(serverErr, listenerErr)
}

// LocalIPv4 selects a stable non-loopback address and falls back to loopback.
func LocalIPv4() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	addresses := []string{}
	for _, networkInterface := range interfaces {
		values, err := networkInterface.Addrs()
		if err != nil {
			continue
		}
		for _, value := range values {
			address, _, err := net.ParseCIDR(value.String())
			if err == nil && address.To4() != nil && !address.IsLoopback() {
				addresses = append(addresses, address.String())
			}
		}
	}
	if len(addresses) == 0 {
		return "127.0.0.1"
	}
	sort.Strings(addresses)
	return addresses[0]
}

type proxyHandler struct {
	upstream *url.URL
	client   *http.Client
	prefix   string
	allowed  map[string]bool
}

func (handler *proxyHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !strings.HasPrefix(request.URL.Path, handler.prefix) {
		http.NotFound(writer, request)
		return
	}
	relative := strings.TrimPrefix(request.URL.Path, handler.prefix)
	if relative == "" || path.Clean("/"+relative) != "/"+relative || !handler.allowed[relative] {
		http.NotFound(writer, request)
		return
	}
	upstreamURL := *handler.upstream
	credentials := upstreamURL.User
	upstreamURL.User = nil
	upstreamURL.Path = strings.TrimRight(upstreamURL.Path, "/") + "/files/" + relative
	upstreamURL.RawPath = ""
	upstreamURL.RawQuery = ""
	upstreamRequest, err := http.NewRequestWithContext(
		request.Context(), request.Method, upstreamURL.String(), nil,
	)
	if err != nil {
		http.Error(writer, "invalid upstream request", http.StatusBadGateway)
		return
	}
	if credentials != nil {
		password, _ := credentials.Password()
		upstreamRequest.SetBasicAuth(credentials.Username(), password)
	}
	for _, name := range []string{"Range", "If-Range", "If-Modified-Since", "If-None-Match"} {
		if value := request.Header.Get(name); value != "" {
			upstreamRequest.Header.Set(name, value)
		}
	}
	response, err := handler.client.Do(upstreamRequest)
	if err != nil {
		http.Error(writer, "upstream media request failed", http.StatusBadGateway)
		return
	}
	defer func() {
		// Headers may already be committed, so a close failure cannot be reported.
		_ = response.Body.Close()
	}()
	for _, name := range []string{
		"Accept-Ranges", "Content-Length", "Content-Range", "Content-Type",
		"ETag", "Last-Modified",
	} {
		if values := response.Header.Values(name); len(values) > 0 {
			writer.Header()[name] = append([]string(nil), values...)
		}
	}
	writer.WriteHeader(response.StatusCode)
	if request.Method == http.MethodHead {
		return
	}
	// The client sees a truncated response if the upstream fails mid-stream.
	_, _ = io.Copy(writer, response.Body)
}

func proxySession() (string, error) {
	buffer := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func proxyMedia(upstream *url.URL, baseURL string, media []Media) (map[string]bool, []Media, error) {
	prefix := strings.TrimRight(upstream.Path, "/") + "/files/"
	allowed := map[string]bool{}
	rewritten := append([]Media(nil), media...)
	for index := range rewritten {
		for _, target := range []*string{&rewritten[index].Image, &rewritten[index].Video} {
			if *target == "" {
				continue
			}
			parsed, err := url.Parse(*target)
			if err != nil || parsed.Host != upstream.Host || !strings.HasPrefix(parsed.Path, prefix) {
				return nil, nil, fmt.Errorf("media URL %q is outside gallery files", *target)
			}
			relative := strings.TrimPrefix(parsed.Path, prefix)
			if relative == "" || path.Clean("/"+relative) != "/"+relative {
				return nil, nil, fmt.Errorf("unsafe media URL %q", *target)
			}
			allowed[relative] = true
			public := baseURL + "/files/" + relative
			*target = public
		}
	}
	return allowed, rewritten, nil
}
