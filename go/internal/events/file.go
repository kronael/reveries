package events

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf16"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

func Write(filename string, source []Event) error {
	return WriteAt(filename, source, time.Now())
}

func WriteAt(filename string, source []Event, now time.Time) error {
	if _, err := os.Stat(filename); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			return err
		}
	}

	var data bytes.Buffer
	if err := writeJSONLine(&data, CreateHeaderAt(now)); err != nil {
		return err
	}
	for _, event := range source {
		if err := writeJSONLine(&data, event); err != nil {
			return err
		}
	}
	return os.WriteFile(filename, data.Bytes(), 0o666)
}

func Append(filename string, source []Event) error {
	stat, err := os.Stat(filename)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Write(filename, source)
		}
		return err
	}
	if stat.Size() == 0 {
		return Write(filename, source)
	}

	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return err
	}
	for _, event := range source {
		if err := writeJSONLine(file, event); err != nil {
			_ = file.Close()
			return err
		}
	}
	return file.Close()
}

func AppendOne(filename string, event Event) error {
	return Append(filename, []Event{event})
}

func Read(filename string) (Database, error) {
	file, err := os.Open(filename)
	if err != nil {
		return Database{}, err
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	headerFound := false
	database := Database{Data: make([]Event, 0)}
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimSuffix(line, []byte{'\n'})
			line = bytes.TrimSuffix(line, []byte{'\r'})
			if !headerFound {
				var parsed any
				if err := json.Unmarshal(line, &parsed); err == nil {
					var header Header
					_ = json.Unmarshal(line, &header)
					if !IsEventTypeCompatible(header.Type) {
						return Database{}, unknownHeaderError(line)
					}
					database.Type = header.Type
					database.Created = header.Created
					database.header, _ = decodeJSJSON(line)
					database.originalHeader = header
					headerFound = true
				}
			} else {
				var event Event
				if err := json.Unmarshal(line, &event); err == nil {
					database.Data = append(database.Data, event)
				}
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				return Database{}, readErr
			}
			break
		}
	}
	if !headerFound {
		return Database{}, errNoEventHeader
	}
	return database, nil
}

//lint:ignore ST1005 This error is part of the versioned Node compatibility contract.
var errNoEventHeader = errors.New("No event header found")

func writeJSONLine(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

type JSONError interface {
	error
	JSONMessage() json.RawMessage
}

type UnknownHeaderError struct {
	units []uint16
}

func (err *UnknownHeaderError) Error() string {
	return string(utf16.Decode(err.units))
}

func (err *UnknownHeaderError) JSONMessage() json.RawMessage {
	return json.RawMessage(common.QuoteJSUnits(err.units))
}

func unknownHeaderError(raw []byte) error {
	text := string(raw)
	if value, err := decodeJSJSON(raw); err == nil {
		text = string(value.marshal())
	}
	units := utf16.Encode([]rune(text))
	if len(units) > 45 {
		units = units[:45]
	}
	message := utf16.Encode([]rune("Unknown events database header: '"))
	message = append(message, units...)
	message = append(message, utf16.Encode([]rune(
		"...'. Expect '{\"type\":\""+HeaderType+"\",...}'",
	))...)
	return &UnknownHeaderError{units: message}
}
