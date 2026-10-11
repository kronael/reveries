package events

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type durableFile interface {
	io.Reader
	io.Writer
	io.Seeker
	Stat() (os.FileInfo, error)
	Sync() error
	Truncate(size int64) error
}

type databaseReadMode uint8

const (
	compatibleDatabaseRead databaseReadMode = iota
	strictDatabaseRead
)

func Write(filename string, source []Event) error {
	return WriteAt(filename, source, time.Now())
}

func WriteAt(filename string, source []Event, now time.Time) error {
	return withEventLock(filename, true, func() error {
		return writeAtUnlocked(filename, source, now)
	})
}

func Append(filename string, source []Event) error {
	eventsData, err := encodeEvents(source)
	if err != nil {
		return fmt.Errorf("%s: encode events: %w", filename, err)
	}
	return withEventLock(filename, true, func() error {
		return appendUnlocked(filename, eventsData, time.Now())
	})
}

func AppendOne(filename string, event Event) error {
	return Append(filename, []Event{event})
}

func Read(filename string) (Database, error) {
	var database Database
	err := withEventLock(filename, false, func() error {
		var err error
		database, err = readUnlocked(filename)
		return err
	})
	return database, err
}

func writeAtUnlocked(filename string, source []Event, now time.Time) error {
	data, err := encodeDatabase(source, now)
	if err != nil {
		return fmt.Errorf("%s: encode events: %w", filename, err)
	}
	return replaceFile(filename, data)
}

func readUnlocked(filename string) (Database, error) {
	file, err := os.Open(filename)
	if err != nil {
		return Database{}, err
	}
	database, err := readDatabase(filename, file, compatibleDatabaseRead)
	closeErr := file.Close()
	if err != nil {
		return Database{}, errors.Join(err, closeErr)
	}
	if closeErr != nil {
		return Database{}, fmt.Errorf("%s: close after read: %w", filename, closeErr)
	}
	return database, nil
}

func appendUnlocked(filename string, eventsData []byte, now time.Time) error {
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return err
	}
	stat, err := file.Stat()
	if err != nil {
		return errors.Join(err, file.Close())
	}
	originalSize := stat.Size()
	data := eventsData
	if originalSize == 0 {
		headerData, encodeErr := encodeHeader(now)
		if encodeErr != nil {
			return errors.Join(encodeErr, file.Close())
		}
		data = append(headerData, eventsData...)
	} else {
		if _, err := readDatabase(filename, file, strictDatabaseRead); err != nil {
			return errors.Join(err, file.Close())
		}
	}

	appendErr := appendData(filename, file, originalSize, data)
	closeErr := file.Close()
	if appendErr != nil {
		if originalSize == 0 {
			return repairNewFile(filename, errors.Join(appendErr, closeErr))
		}
		return errors.Join(appendErr, closeErr)
	}
	if closeErr != nil {
		return fmt.Errorf(
			"%s: append is synced but close failed: %w",
			filename, closeErr,
		)
	}
	if originalSize == 0 {
		if err := syncDirectory(filepath.Dir(filename)); err != nil {
			return fmt.Errorf(
				"%s: append is readable but directory sync failed: %w",
				filename, err,
			)
		}
	}
	return nil
}

func appendData(
	filename string,
	file durableFile,
	originalSize int64,
	data []byte,
) error {
	if len(data) == 0 {
		return nil
	}
	if _, err := file.Seek(originalSize, io.SeekStart); err != nil {
		return fmt.Errorf("%s:%d: seek for append: %w", filename, originalSize, err)
	}
	written, err := writeAll(file, data)
	if err != nil {
		cause := fmt.Errorf(
			"%s:%d: append write failed: %w",
			filename, originalSize+int64(written)+1, err,
		)
		return rollbackAppend(filename, file, originalSize, cause)
	}
	if err := file.Sync(); err != nil {
		cause := fmt.Errorf("%s:%d: append sync failed: %w", filename, originalSize+1, err)
		return rollbackAppend(filename, file, originalSize, cause)
	}
	return nil
}

func rollbackAppend(
	filename string,
	file durableFile,
	originalSize int64,
	cause error,
) error {
	if err := file.Truncate(originalSize); err != nil {
		return fmt.Errorf(
			"%s:%d: unrepaired append damage after %v; truncate failed: %w",
			filename, originalSize+1, cause, err,
		)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf(
			"%s:%d: unrepaired append durability after %v; rollback sync failed: %w",
			filename, originalSize+1, cause, err,
		)
	}
	return cause
}

func repairNewFile(filename string, cause error) error {
	if err := os.Remove(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(
			"%s: unrepaired first append after %v; remove failed: %w",
			filename, cause, err,
		)
	}
	if err := syncDirectory(filepath.Dir(filename)); err != nil {
		return fmt.Errorf(
			"%s: first append failed and removal directory sync failed after %v: %w",
			filename, cause, err,
		)
	}
	return cause
}

func readDatabase(
	filename string,
	reader io.Reader,
	mode databaseReadMode,
) (Database, error) {
	buffered := bufio.NewReader(reader)
	database := Database{Data: make([]Event, 0)}
	lineNumber := 1
	headerFound := false
	for {
		line, readErr := buffered.ReadBytes('\n')
		atEOF := errors.Is(readErr, io.EOF)
		if len(line) == 0 && atEOF {
			break
		}
		if atEOF && mode == strictDatabaseRead {
			return Database{}, fmt.Errorf(
				"%s:%d:%d: truncated event file tail",
				filename, lineNumber, len(line)+1,
			)
		}
		if readErr != nil && !atEOF {
			return Database{}, fmt.Errorf(
				"%s:%d: read event line: %w", filename, lineNumber, readErr,
			)
		}
		line = bytes.TrimSuffix(line, []byte{'\n'})
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if !utf8.Valid(line) && mode == strictDatabaseRead {
			return Database{}, fmt.Errorf(
				"%s:%d:%d: invalid UTF-8",
				filename, lineNumber, firstInvalidUTF8(line)+1,
			)
		}
		if !headerFound {
			header, value, err := decodeHeader(line)
			if err != nil {
				if mode == strictDatabaseRead {
					return Database{}, recordError(
						filename, lineNumber, line, "malformed event header", err,
					)
				}
				if atEOF {
					break
				}
				continue
			}
			if !IsEventTypeCompatible(header.Type) {
				err := unknownHeaderError(line)
				if mode == strictDatabaseRead {
					return Database{}, recordError(
						filename, lineNumber, line, "invalid event header", err,
					)
				}
				return Database{}, err
			}
			database.Type = header.Type
			database.Created = header.Created
			database.header = value
			database.originalHeader = header
			headerFound = true
		} else {
			var event Event
			if err := json.Unmarshal(line, &event); err != nil {
				if mode == strictDatabaseRead {
					return Database{}, recordError(
						filename, lineNumber, line, "malformed event line", err,
					)
				}
				if atEOF {
					break
				}
				continue
			}
			database.Data = append(database.Data, event)
		}
		if atEOF {
			break
		}
		lineNumber++
	}
	if !headerFound {
		if mode == strictDatabaseRead {
			return Database{}, fmt.Errorf("%s:1:1: %w", filename, errNoEventHeader)
		}
		return Database{}, errNoEventHeader
	}
	return database, nil
}

func decodeHeader(line []byte) (Header, *jsonValue, error) {
	value, err := decodeJSJSON(line)
	if err != nil {
		return Header{}, nil, err
	}
	if value.kind != jsonObject {
		return Header{}, value, nil
	}
	var header Header
	if err := json.Unmarshal(line, &header); err != nil {
		return Header{}, nil, err
	}
	return header, value, nil
}

func recordError(
	filename string,
	lineNumber int,
	line []byte,
	kind string,
	err error,
) error {
	column := 1
	var syntaxError *json.SyntaxError
	if errors.As(err, &syntaxError) && syntaxError.Offset > 0 {
		column = int(syntaxError.Offset)
	}
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) && typeError.Offset > 0 {
		column = int(typeError.Offset)
	}
	if column > len(line)+1 {
		column = len(line) + 1
	}
	return fmt.Errorf(
		"%s:%d:%d: %s: %w", filename, lineNumber, column, kind, err,
	)
}

func firstInvalidUTF8(data []byte) int {
	for index := 0; index < len(data); {
		_, size := utf8.DecodeRune(data[index:])
		if size == 1 && data[index] >= utf8.RuneSelf {
			return index
		}
		index += size
	}
	return 0
}

func encodeDatabase(source []Event, now time.Time) ([]byte, error) {
	var data bytes.Buffer
	if err := writeJSONLine(&data, CreateHeaderAt(now)); err != nil {
		return nil, err
	}
	if err := writeEvents(&data, source); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func encodeHeader(now time.Time) ([]byte, error) {
	var data bytes.Buffer
	if err := writeJSONLine(&data, CreateHeaderAt(now)); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func encodeEvents(source []Event) ([]byte, error) {
	var data bytes.Buffer
	if err := writeEvents(&data, source); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func writeEvents(writer io.Writer, source []Event) error {
	for _, event := range source {
		if err := writeJSONLine(writer, event); err != nil {
			return err
		}
	}
	return nil
}

func writeAll(writer io.Writer, data []byte) (int, error) {
	written := 0
	for written < len(data) {
		count, err := writer.Write(data[written:])
		written += count
		if err != nil {
			return written, err
		}
		if count == 0 {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}

func replaceFile(filename string, data []byte) (result error) {
	directory := filepath.Dir(filename)
	temporary, err := os.CreateTemp(directory, ".events-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	renamed := false
	defer func() {
		if !renamed {
			result = errors.Join(result, os.Remove(temporaryName))
		}
	}()

	mode := os.FileMode(0o666)
	if stat, statErr := os.Stat(filename); statErr == nil {
		mode = stat.Mode().Perm()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return errors.Join(statErr, temporary.Close())
	}
	if err := temporary.Chmod(mode); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if _, err := writeAll(temporary, data); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(err, temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryName, filename); err != nil {
		return err
	}
	renamed = true
	if err := syncDirectory(directory); err != nil {
		return fmt.Errorf(
			"%s: replacement is readable but directory sync failed: %w",
			filename, err,
		)
	}
	return nil
}

func syncDirectory(directory string) error {
	file, err := os.Open(directory)
	if err != nil {
		return err
	}
	syncErr := file.Sync()
	return errors.Join(syncErr, file.Close())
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
