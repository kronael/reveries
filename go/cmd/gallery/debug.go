package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
)

const debugBodyLimit = 1 << 20

type debugEvent struct {
	ClientID     string `json:"clientId"`
	Date         string `json:"date"`
	DebugToken   string `json:"debugToken"`
	DebugSession string `json:"debugSession"`
	Method       string `json:"method"`
	Args         []any  `json:"args"`
}

func remoteDebugToken(configured string) (string, error) {
	if configured == "" {
		return "", nil
	}
	if len(configured) > 4 {
		return configured, nil
	}
	random := make([]byte, 6)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate remote debug token: %w", err)
	}
	encoded := hex.EncodeToString(random)
	return encoded[:6] + "-" + encoded[6:], nil
}

func (gallery *Gallery) handleDebugConsole(
	writer http.ResponseWriter,
	request *http.Request,
) {
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(writer, http.StatusBadRequest, "Invalid event data")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, debugBodyLimit)
	decoder := json.NewDecoder(request.Body)
	var event debugEvent
	if err := decoder.Decode(&event); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(writer, http.StatusRequestEntityTooLarge, "Request body is too large")
			return
		}
		writeError(writer, http.StatusBadRequest, "Invalid event data")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) ||
		!gallery.validDebugEvent(event) {
		writeError(writer, http.StatusBadRequest, "Invalid event data")
		return
	}
	if event.Method == "log" {
		args := make([]string, len(event.Args))
		for index, value := range event.Args {
			args[index] = fmt.Sprint(value)
		}
		gallery.logf("remote console %s: %s", event.DebugSession, strings.Join(args, ", "))
	}
	writer.WriteHeader(http.StatusCreated)
}

func (gallery *Gallery) validDebugEvent(event debugEvent) bool {
	if gallery.debugToken == "" || event.ClientID == "" || event.Date == "" ||
		event.DebugToken == "" || event.DebugSession == "" ||
		event.Method == "" || event.Args == nil {
		return false
	}
	return subtle.ConstantTimeCompare(
		[]byte(event.DebugToken), []byte(gallery.debugToken),
	) == 1
}
