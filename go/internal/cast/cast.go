// Package cast implements the local Chromecast v2 slideshow boundary.
package cast

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	receiverNamespace   = "urn:x-cast:com.google.cast.receiver"
	mediaNamespace      = "urn:x-cast:com.google.cast.media"
	connectionNamespace = "urn:x-cast:com.google.cast.tp.connection"
	heartbeatNamespace  = "urn:x-cast:com.google.cast.tp.heartbeat"
	defaultReceiver     = "receiver-0"
	defaultAppID        = "CC1AD845"
)

// Device is a discovered Google Cast receiver.
type Device struct {
	ID, Name, Host string
	Port           int
}

// Media is one image or video load request.
type Media struct{ Type, Title, Image, Video string }

// Player sends framed Cast v2 messages over the receiver's TLS socket.
type Player struct {
	Address string
	Dial    func(context.Context, string) (net.Conn, error)
}

// Discover returns the first Chromecast mDNS response before timeout.
func Discover(ctx context.Context, timeout time.Duration) (Device, error) {
	connection, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		return Device{}, err
	}
	defer func() {
		// Datagram close cannot change an already completed discovery result.
		_ = connection.Close()
	}()
	query := dnsQuery("_googlecast._tcp.local")
	if _, err := connection.WriteTo(query, &net.UDPAddr{IP: net.ParseIP("224.0.0.251"), Port: 5353}); err != nil {
		return Device{}, err
	}
	deadline := time.Now().Add(timeout)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	if err := connection.SetReadDeadline(deadline); err != nil {
		return Device{}, err
	}
	buffer := make([]byte, 64<<10)
	for {
		count, _, err := connection.ReadFrom(buffer)
		if err != nil {
			return Device{}, fmt.Errorf("DNS scanner timeout. No Chromecast device found: %w", err)
		}
		devices, parseErr := ParseMDNSMessage(buffer[:count])
		if parseErr != nil {
			continue
		}
		for _, device := range devices {
			if device.Host != "" {
				if device.Port == 0 {
					device.Port = 8009
				}
				return device, nil
			}
		}
	}
}

func dnsQuery(name string) []byte {
	message := make([]byte, 12)
	binary.BigEndian.PutUint16(message[4:6], 1)
	for label := range strings.SplitSeq(name, ".") {
		message = append(message, byte(len(label)))
		message = append(message, label...)
	}
	message = append(message, 0, 0, 12, 0, 1)
	return message
}

// Play launches the default receiver and repeats media until the context ends.
func (player Player) Play(ctx context.Context, media []Media, delay time.Duration, random bool) error {
	if len(media) == 0 {
		return errors.New("cast slideshow has no playable media")
	}
	dial := player.Dial
	if dial == nil {
		dial = func(ctx context.Context, address string) (net.Conn, error) {
			dialer := &tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}} //nolint:gosec // Cast receivers use device-local self-signed certificates.
			return dialer.DialContext(ctx, "tcp", address)
		}
	}
	connection, err := dial(ctx, player.Address)
	if err != nil {
		return err
	}
	defer func() {
		// The protocol or cancellation error remains the actionable result.
		_ = connection.Close()
	}()
	stopCancellation := context.AfterFunc(ctx, func() {
		// Closing the socket is the only portable way to unblock a Cast read.
		_ = connection.Close()
	})
	defer stopCancellation()
	reader := bufio.NewReader(connection)
	requestID := 1
	if err := sendJSON(connection, defaultReceiver, connectionNamespace, map[string]any{"type": "CONNECT", "origin": map[string]any{}}); err != nil {
		return err
	}
	if err := sendJSON(connection, defaultReceiver, receiverNamespace, map[string]any{"type": "GET_STATUS", "requestId": requestID}); err != nil {
		return err
	}
	status, err := waitType(ctx, reader, connection, "RECEIVER_STATUS")
	if err != nil {
		return err
	}
	transport, session := receiverSession(status)
	if transport == "" {
		requestID++
		if err := sendJSON(connection, defaultReceiver, receiverNamespace, map[string]any{"type": "LAUNCH", "appId": defaultAppID, "requestId": requestID}); err != nil {
			return err
		}
		status, err = waitType(ctx, reader, connection, "RECEIVER_STATUS")
		if err != nil {
			return err
		}
		transport, session = receiverSession(status)
	}
	if transport == "" {
		return errors.New("cast receiver did not provide a transport id")
	}
	if err := sendJSON(connection, transport, connectionNamespace, map[string]any{"type": "CONNECT", "origin": map[string]any{}}); err != nil {
		return err
	}
	index := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		itemIndex := index % len(media)
		index++
		if random {
			itemIndex = rand.IntN(len(media))
		}
		item := media[itemIndex]
		requestID++
		content := item.Image
		contentType := "image/jpg"
		metadata := map[string]any{"type": 0, "metadataType": 0}
		if item.Type == "video" {
			content, contentType = item.Video, "video/mp4"
			metadata["title"] = item.Title
			metadata["images"] = []any{map[string]any{"url": item.Image}}
		}
		payload := map[string]any{"type": "LOAD", "requestId": requestID, "sessionId": session, "autoplay": true, "currentTime": 0,
			"media": map[string]any{"contentId": content, "contentType": contentType, "streamType": "BUFFERED", "metadata": metadata},
		}
		if err := sendJSON(connection, transport, mediaNamespace, payload); err != nil {
			return err
		}
		status, err := waitType(ctx, reader, connection, "MEDIA_STATUS")
		if err != nil {
			return err
		}
		if item.Type == "video" {
			for {
				finished, stateErr := videoState(status)
				if stateErr != nil {
					return stateErr
				}
				if finished {
					break
				}
				status, err = waitType(ctx, reader, connection, "MEDIA_STATUS")
				if err != nil {
					return err
				}
			}
		} else {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
}

func sendJSON(writer io.Writer, destination, namespace string, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	message := []byte{}
	message = appendVarintField(message, 1, 0)
	message = appendStringField(message, 2, "sender-0")
	message = appendStringField(message, 3, destination)
	message = appendStringField(message, 4, namespace)
	message = appendVarintField(message, 5, 0)
	message = appendStringField(message, 6, string(payload))
	frame := make([]byte, 4+len(message))
	binary.BigEndian.PutUint32(frame, uint32(len(message)))
	copy(frame[4:], message)
	written, err := writer.Write(frame)
	if err == nil && written != len(frame) {
		return io.ErrShortWrite
	}
	return err
}

func waitType(
	ctx context.Context,
	reader *bufio.Reader,
	writer io.Writer,
	expected string,
) (map[string]any, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		message, err := readMessage(reader)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		var value map[string]any
		if err := json.Unmarshal([]byte(message), &value); err != nil {
			return nil, err
		}
		messageType, _ := value["type"].(string)
		if messageType == "PING" {
			if err := sendJSON(writer, defaultReceiver, heartbeatNamespace, map[string]any{"type": "PONG"}); err != nil {
				return nil, err
			}
			continue
		}
		if messageType == "INVALID_REQUEST" || strings.HasSuffix(messageType, "_FAILED") || messageType == "ERROR" {
			return nil, fmt.Errorf("cast receiver rejected request: %s", message)
		}
		if messageType == expected {
			return value, nil
		}
	}
}

func videoState(message map[string]any) (bool, error) {
	statuses, _ := message["status"].([]any)
	if len(statuses) == 0 {
		return false, errors.New("cast media status has no player state")
	}
	status, _ := statuses[0].(map[string]any)
	if status["playerState"] != "IDLE" {
		return false, nil
	}
	reason, _ := status["idleReason"].(string)
	if reason == "" || reason == "FINISHED" {
		return true, nil
	}
	return false, fmt.Errorf("cast video stopped: %s", reason)
}

func readMessage(reader io.Reader) (string, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(reader, header); err != nil {
		return "", err
	}
	length := binary.BigEndian.Uint32(header)
	if length > 1<<20 {
		return "", errors.New("cast message exceeds 1 MiB")
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(reader, data); err != nil {
		return "", err
	}
	for len(data) > 0 {
		key, count := binary.Uvarint(data)
		if count <= 0 {
			return "", errors.New("invalid cast protobuf key")
		}
		data = data[count:]
		field, wire := key>>3, key&7
		if wire == 0 {
			_, count = binary.Uvarint(data)
			if count <= 0 {
				return "", errors.New("invalid cast protobuf value")
			}
			data = data[count:]
			continue
		}
		if wire != 2 {
			return "", fmt.Errorf("unsupported cast protobuf wire type %d", wire)
		}
		size, count := binary.Uvarint(data)
		if count <= 0 || uint64(len(data[count:])) < size {
			return "", errors.New("invalid cast protobuf length")
		}
		value := data[count : count+int(size)]
		data = data[count+int(size):]
		if field == 6 {
			return string(value), nil
		}
	}
	return "", errors.New("cast message has no JSON payload")
}

func appendVarintField(target []byte, field, value uint64) []byte {
	target = binary.AppendUvarint(target, field<<3)
	return binary.AppendUvarint(target, value)
}
func appendStringField(target []byte, field uint64, value string) []byte {
	target = binary.AppendUvarint(target, field<<3|2)
	target = binary.AppendUvarint(target, uint64(len(value)))
	return append(target, value...)
}

func receiverSession(status map[string]any) (string, string) {
	statusValue, _ := status["status"].(map[string]any)
	applications, _ := statusValue["applications"].([]any)
	for _, value := range applications {
		application, _ := value.(map[string]any)
		if application["appId"] == defaultAppID {
			transport, _ := application["transportId"].(string)
			session, _ := application["sessionId"].(string)
			return transport, session
		}
	}
	return "", ""
}

// ParseMDNSMessage extracts Chromecast devices from DNS answer records.
func ParseMDNSMessage(data []byte) ([]Device, error) {
	if len(data) < 12 {
		return nil, errors.New("short DNS message")
	}
	questions := int(binary.BigEndian.Uint16(data[4:6]))
	records := int(binary.BigEndian.Uint16(data[6:8])) + int(binary.BigEndian.Uint16(data[8:10])) + int(binary.BigEndian.Uint16(data[10:12]))
	offset := 12
	for range questions {
		_, next, err := dnsName(data, offset)
		if err != nil {
			return nil, err
		}
		offset = next + 4
	}
	txt, hosts, ports := map[string]map[string]string{}, map[string]string{}, map[string]int{}
	targets := map[string]string{}
	for range records {
		name, next, err := dnsName(data, offset)
		if err != nil {
			return nil, err
		}
		offset = next
		if offset+10 > len(data) {
			return nil, errors.New("short DNS record")
		}
		typeCode := binary.BigEndian.Uint16(data[offset:])
		size := int(binary.BigEndian.Uint16(data[offset+8:]))
		offset += 10
		if offset+size > len(data) {
			return nil, errors.New("short DNS record data")
		}
		value := data[offset : offset+size]
		offset += size
		switch typeCode {
		case 1:
			if len(value) == 4 {
				hosts[name] = net.IP(value).String()
			}
		case 16:
			properties := map[string]string{}
			for cursor := 0; cursor < len(value); {
				length := int(value[cursor])
				cursor++
				if cursor+length > len(value) {
					break
				}
				key, val, _ := strings.Cut(string(value[cursor:cursor+length]), "=")
				properties[key] = val
				cursor += length
			}
			txt[name] = properties
		case 33:
			if len(value) >= 6 {
				port := int(binary.BigEndian.Uint16(value[4:6]))
				target, _, err := dnsName(data, offset-size+6)
				if err == nil {
					ports[name] = port
					targets[name] = target
				}
			}
		}
	}
	devices := []Device{}
	for name, properties := range txt {
		if properties["md"] != "Chromecast" {
			continue
		}
		host := hosts[name]
		if target := targets[name]; target != "" {
			host = hosts[target]
		}
		devices = append(devices, Device{ID: properties["id"], Name: properties["fn"], Host: host, Port: ports[name]})
	}
	sort.Slice(devices, func(one, two int) bool { return devices[one].ID < devices[two].ID })
	return devices, nil
}

func dnsName(data []byte, offset int) (string, int, error) {
	labels := []string{}
	next := offset
	jumped := false
	visited := map[int]bool{}
	for {
		if offset >= len(data) {
			return "", 0, errors.New("short DNS name")
		}
		length := int(data[offset])
		if length&0xc0 == 0xc0 {
			if offset+1 >= len(data) {
				return "", 0, errors.New("short DNS pointer")
			}
			pointer := int(data[offset]&0x3f)<<8 | int(data[offset+1])
			if visited[pointer] {
				return "", 0, errors.New("cyclic DNS pointer")
			}
			visited[pointer] = true
			if !jumped {
				next = offset + 2
				jumped = true
			}
			offset = pointer
			continue
		}
		offset++
		if length == 0 {
			if !jumped {
				next = offset
			}
			break
		}
		if offset+length > len(data) {
			return "", 0, errors.New("short DNS label")
		}
		labels = append(labels, string(data[offset:offset+length]))
		offset += length
	}
	return strings.Join(labels, "."), next, nil
}

// GalleryMedia fetches a gallery database and maps its usable previews.
func GalleryMedia(ctx context.Context, serverURL, query string, maximum int, reverse bool, client *http.Client) ([]Media, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	base, err := url.Parse(serverURL)
	if err != nil {
		return nil, err
	}
	credentials := base.User
	base.User = nil
	endpoint := *base
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/api/database.json"
	if query != "" {
		values := endpoint.Query()
		values.Set("q", query)
		endpoint.RawQuery = values.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		password, _ := credentials.Password()
		req.SetBasicAuth(credentials.Username(), password)
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		closeErr := response.Body.Close()
		return nil, errors.Join(
			fmt.Errorf("GET %s: HTTP %d", endpoint.String(), response.StatusCode),
			closeErr,
		)
	}
	var document struct {
		Data []struct {
			Type, Date string
			Files      []struct{ Filename string }
			Previews   []string
		} `json:"data"`
	}
	decodeErr := json.NewDecoder(response.Body).Decode(&document)
	if err := errors.Join(decodeErr, response.Body.Close()); err != nil {
		return nil, err
	}
	sort.SliceStable(document.Data, func(one, two int) bool {
		if reverse {
			return document.Data[one].Date > document.Data[two].Date
		}
		return document.Data[one].Date < document.Data[two].Date
	})
	result := []Media{}
	for _, entry := range document.Data {
		if len(entry.Files) == 0 {
			continue
		}
		image := selectPreview(entry.Previews, "image", maximum)
		video := selectPreview(entry.Previews, "video", maximum)
		if image == "" || entry.Type == "video" && video == "" {
			continue
		}
		baseURL := strings.TrimRight(base.String(), "/")
		item := Media{Type: "image", Title: strings.TrimSuffix(path.Base(entry.Files[0].Filename), path.Ext(entry.Files[0].Filename)), Image: baseURL + "/files/" + image}
		if entry.Type == "video" {
			item.Type = "video"
			item.Video = baseURL + "/files/" + video
		}
		result = append(result, item)
	}
	return result, nil
}

var previewPattern = regexp.MustCompile(`(^|-)(image|video)-preview-(\d+)\.(jpe?g|mp4)$`)

func selectPreview(previews []string, kind string, maximum int) string {
	selected, selectedSize := "", -1
	fallback, fallbackSize := "", -1
	for _, preview := range previews {
		match := previewPattern.FindStringSubmatch(strings.ToLower(path.Base(preview)))
		if len(match) != 5 || match[2] != kind {
			continue
		}
		size, err := strconv.Atoi(match[3])
		if err != nil {
			continue
		}
		if size > fallbackSize {
			fallback, fallbackSize = preview, size
		}
		if (maximum <= 0 || size <= maximum) && size > selectedSize {
			selected, selectedSize = preview, size
		}
	}
	if selected != "" {
		return selected
	}
	return fallback
}
