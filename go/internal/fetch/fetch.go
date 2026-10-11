// Package fetch imports and watches another Go gallery over HTTP.
package fetch

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

// Options selects the remote and local merge behavior.
type Options struct {
	ServerURL     string
	Query         string
	DatabaseFile  string
	EventsFile    string
	StorageDir    string
	Insecure      bool
	DeleteLocal   bool
	ForceDownload bool
	DownloadAll   bool
	Client        *http.Client
}

// Result reports the merged database and downloaded previews.
type Result struct{ RemoteEntries, Entries, Downloaded int }

type document struct {
	Type    string            `json:"type"`
	Created string            `json:"created"`
	Data    []json.RawMessage `json:"data"`
}

type entryIdentity struct {
	ID, Date string
	Files    []struct{ Index, Filename string }
	Previews []string
}

// Once downloads and atomically merges one remote gallery snapshot.
func Once(ctx context.Context, options Options) (Result, error) {
	client := httpClient(options)
	endpoint, err := endpointURL(options.ServerURL, "/api/database.json")
	if err != nil {
		return Result{}, err
	}
	if options.Query != "" {
		values := endpoint.Query()
		values.Set("q", options.Query)
		endpoint.RawQuery = values.Encode()
	}
	data, err := request(ctx, client, endpoint)
	if err != nil {
		return Result{}, err
	}
	var remote document
	if err := json.Unmarshal(data, &remote); err != nil {
		return Result{}, fmt.Errorf("decode remote database: %w", err)
	}
	if !strings.HasPrefix(remote.Type, "home-gallery/database@1.") {
		return Result{}, fmt.Errorf("incompatible remote database type %q", remote.Type)
	}
	local := document{Type: remote.Type, Data: []json.RawMessage{}}
	if existing, err := readGzip(options.DatabaseFile); err == nil {
		if err := json.Unmarshal(existing, &local); err != nil {
			return Result{}, fmt.Errorf("decode local database: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Result{}, err
	}
	merged, err := merge(local.Data, remote.Data, options.DeleteLocal)
	if err != nil {
		return Result{}, err
	}
	result := Result{RemoteEntries: len(remote.Data), Entries: len(merged)}
	remoteEvents, err := fetchEvents(ctx, client, options)
	if err != nil {
		return result, err
	}
	downloads, err := downloadEntries(local.Data, remote.Data, options.DownloadAll)
	if err != nil {
		return result, err
	}
	for _, raw := range downloads {
		var entry entryIdentity
		if err := json.Unmarshal(raw, &entry); err != nil {
			return result, err
		}
		for _, preview := range entry.Previews {
			target, err := safeStorageTarget(options.StorageDir, preview)
			if err != nil {
				return result, err
			}
			if !options.ForceDownload {
				if info, err := os.Lstat(target); err == nil {
					if !info.Mode().IsRegular() {
						return result, fmt.Errorf("local preview %s is not a regular file", target)
					}
					continue
				} else if !errors.Is(err, os.ErrNotExist) {
					return result, err
				}
			}
			fileURL, err := endpointURL(options.ServerURL, "/files/"+strings.TrimLeft(filepath.ToSlash(preview), "/"))
			if err != nil {
				return result, err
			}
			body, err := request(ctx, client, fileURL)
			if err != nil {
				return result, err
			}
			if err := atomicWrite(target, body); err != nil {
				return result, err
			}
			result.Downloaded++
		}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	encoded, err := json.Marshal(document{Type: remote.Type, Created: now, Data: merged})
	if err != nil {
		return result, err
	}
	if options.EventsFile != "" {
		if err := mergeEventsAtomic(options.EventsFile, remoteEvents); err != nil {
			return result, err
		}
	}
	if err := writeGzipAtomic(options.DatabaseFile, encoded); err != nil {
		return result, err
	}
	return result, nil
}

// Watch performs an initial fetch and refetches for databaseReloaded SSE events.
func Watch(ctx context.Context, options Options, report func(Result, error) error) error {
	result, err := Once(ctx, options)
	if report != nil {
		if reportErr := report(result, err); reportErr != nil {
			return reportErr
		}
	}
	if err != nil {
		return err
	}
	endpoint, err := endpointURL(options.ServerURL, "/api/events/stream")
	if err != nil {
		return err
	}
	requestValue, err := newRequest(ctx, endpoint)
	if err != nil {
		return err
	}
	response, err := httpClient(options).Do(requestValue)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("watch %s: HTTP %d", publicURL(endpoint), response.StatusCode)
	}
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") || !strings.Contains(line, "databaseReloaded") {
			continue
		}
		result, err := Once(ctx, options)
		if report != nil {
			if reportErr := report(result, err); reportErr != nil {
				return reportErr
			}
		}
		if err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

func merge(local, remote []json.RawMessage, deleteLocal bool) ([]json.RawMessage, error) {
	remoteFiles := map[string]map[string]bool{}
	remoteIndices := map[string]bool{}
	for _, raw := range remote {
		var item entryIdentity
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		if item.ID == "" {
			return nil, errors.New("remote entry has no id")
		}
		for _, file := range item.Files {
			remoteIndices[file.Index] = true
			if remoteFiles[file.Index] == nil {
				remoteFiles[file.Index] = map[string]bool{}
			}
			remoteFiles[file.Index][file.Filename] = true
		}
	}
	result := []json.RawMessage{}
	for _, raw := range local {
		var item entryIdentity
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		remove := false
		for _, file := range item.Files {
			if deleteLocal && remoteIndices[file.Index] {
				remove = true
			}
			if remoteFiles[file.Index][file.Filename] {
				remove = true
			}
		}
		if remove {
			continue
		}
		result = append(result, raw)
	}
	result = append(result, remote...)
	sort.SliceStable(result, func(left, right int) bool {
		var one, two entryIdentity
		// Merge validated every entry before sorting.
		_ = json.Unmarshal(result[left], &one)
		// Merge validated every entry before sorting.
		_ = json.Unmarshal(result[right], &two)
		return one.Date > two.Date
	})
	return result, nil
}

func fetchEvents(
	ctx context.Context,
	client *http.Client,
	options Options,
) ([]events.Event, error) {
	if options.EventsFile == "" {
		return nil, nil
	}
	endpoint, err := endpointURL(options.ServerURL, "/api/events.json")
	if err != nil {
		return nil, err
	}
	data, err := request(ctx, client, endpoint)
	if err != nil {
		return nil, err
	}
	var remote events.Database
	if err := json.Unmarshal(data, &remote); err != nil {
		return nil, fmt.Errorf("decode remote events: %w", err)
	}
	if !events.IsEventTypeCompatible(remote.Type) {
		return nil, fmt.Errorf("incompatible remote events type %q", remote.Type)
	}
	return remote.Data, nil
}

func endpointURL(base, suffix string) (*url.URL, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + suffix
	return parsed, nil
}

func httpClient(options Options) *http.Client {
	if options.Client != nil {
		return options.Client
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: options.Insecure} //nolint:gosec // Explicit CLI --insecure compatibility option.
	return &http.Client{Timeout: 60 * time.Second, Transport: transport}
}

func request(ctx context.Context, client *http.Client, endpoint *url.URL) ([]byte, error) {
	req, err := newRequest(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	const maximum = 256 << 20
	data, readErr := io.ReadAll(io.LimitReader(response.Body, maximum+1))
	err = errors.Join(readErr, response.Body.Close())
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s: HTTP %d", publicURL(endpoint), response.StatusCode)
	}
	if len(data) > maximum {
		return nil, fmt.Errorf("GET %s: response exceeds 256 MiB", publicURL(endpoint))
	}
	return data, nil
}

func newRequest(ctx context.Context, endpoint *url.URL) (*http.Request, error) {
	requestURL := *endpoint
	credentials := requestURL.User
	requestURL.User = nil
	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet, requestURL.String(), nil,
	)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		password, _ := credentials.Password()
		request.SetBasicAuth(credentials.Username(), password)
	}
	return request, nil
}

func publicURL(endpoint *url.URL) string {
	value := *endpoint
	value.User = nil
	return value.String()
}

func safeStorageTarget(root, relative string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relative))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe remote file %q", relative)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	parent := resolvedRoot
	for part := range strings.SplitSeq(filepath.Dir(clean), string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(parent, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("remote file parent %s is not a directory", parent)
		}
	}
	target := filepath.Join(parent, filepath.Base(clean))
	if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("local preview %s is a symlink", target)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return target, nil
}

func downloadEntries(
	local []json.RawMessage,
	remote []json.RawMessage,
	downloadAll bool,
) ([]json.RawMessage, error) {
	result := append([]json.RawMessage{}, remote...)
	if !downloadAll {
		return result, nil
	}
	indices := map[string]bool{}
	remoteIDs := map[string]bool{}
	for _, raw := range remote {
		var entry entryIdentity
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		remoteIDs[entry.ID] = true
		if len(entry.Files) > 0 {
			indices[entry.Files[0].Index] = true
		}
	}
	for _, raw := range local {
		var entry entryIdentity
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		if len(entry.Files) > 0 && indices[entry.Files[0].Index] &&
			!remoteIDs[entry.ID] {
			result = append(result, raw)
		}
	}
	return result, nil
}

func mergeEventsAtomic(filename string, remote []events.Event) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(filename), ".fetch-events-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	if err := temporary.Close(); err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			// The merge error is more useful than a temporary cleanup error.
			_ = os.Remove(name)
		}
	}()
	if source, err := os.Open(filename); err == nil {
		target, openErr := os.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0o600)
		if openErr != nil {
			// The destination open error is the actionable failure.
			_ = source.Close()
			return openErr
		}
		_, copyErr := io.Copy(target, source)
		err = errors.Join(copyErr, target.Close(), source.Close())
		if err != nil {
			return err
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if err := events.Write(name, nil); err != nil {
			return err
		}
	} else {
		return err
	}
	if _, err := events.Merge(name, remote); err != nil {
		return err
	}
	file, err := os.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	err = errors.Join(file.Sync(), file.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(name, filename); err != nil {
		return err
	}
	published = true
	return nil
}

func atomicWrite(filename string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(filename), ".fetch-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	published := false
	defer func() {
		if !published {
			// The write error is more useful than a temporary cleanup error.
			_ = os.Remove(name)
		}
	}()
	_, writeErr := temporary.Write(data)
	err = errors.Join(writeErr, temporary.Sync(), temporary.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(name, filename); err != nil {
		return err
	}
	published = true
	return nil
}

func readGzip(filename string) ([]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		// The gzip header error is the actionable failure.
		_ = file.Close()
		return nil, err
	}
	var output bytes.Buffer
	_, copyErr := output.ReadFrom(reader)
	return output.Bytes(), errors.Join(copyErr, reader.Close(), file.Close())
}

func writeGzipAtomic(filename string, data []byte) error {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	writer.Header.OS = 3
	_, writeErr := writer.Write(data)
	err := errors.Join(writeErr, writer.Close())
	if err != nil {
		return err
	}
	return atomicWrite(filename, compressed.Bytes())
}
