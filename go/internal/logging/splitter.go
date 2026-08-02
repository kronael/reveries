package logging

import (
	"bytes"
	"errors"
)

var ErrEmptySeparator = errors.New("log separator must not be empty")

type Splitter struct {
	separator []byte
	buffer    []byte
	end       int
}

func NewSplitter(separator []byte) (*Splitter, error) {
	if len(separator) == 0 {
		return nil, ErrEmptySeparator
	}
	return &Splitter{separator: append([]byte(nil), separator...)}, nil
}

func (splitter *Splitter) Append(data []byte) {
	remaining := len(splitter.buffer) - splitter.end
	buffer := make([]byte, remaining, remaining+len(data))
	copy(buffer, splitter.buffer[splitter.end:])
	buffer = append(buffer, data...)
	splitter.buffer = buffer
	splitter.end = 0
}

func (splitter *Splitter) Next() ([]byte, bool) {
	index := bytes.Index(splitter.buffer[splitter.end:], splitter.separator)
	if index < 0 {
		return nil, false
	}
	start := splitter.end
	splitter.end += index + len(splitter.separator)
	return append([]byte(nil), splitter.buffer[start:splitter.end]...), true
}
