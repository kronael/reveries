package logging

import (
	"errors"
	"fmt"
	"io"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var ErrNilReader = errors.New("merged log reader must not be nil")

func (router *Router) Merge(reader io.Reader) error {
	if reader == nil {
		return ErrNilReader
	}
	splitter, err := NewSplitter([]byte{'\n'})
	if err != nil {
		return err
	}
	decoder := &common.UTF8Decoder{}
	buffer := make([]byte, 32*1024)
	for {
		count, readErr := reader.Read(buffer)
		if count > 0 {
			splitter.Append(decoder.Decode(buffer[:count], false))
			if err := drainLines(splitter, router.WriteRaw); err != nil {
				return err
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				return fmt.Errorf("read merged log stream: %w", readErr)
			}
			splitter.Append(decoder.Decode(nil, true))
			return drainLines(splitter, router.WriteRaw)
		}
		if count == 0 {
			return io.ErrNoProgress
		}
	}
}

func drainLines(splitter *Splitter, write func([]byte) error) error {
	for {
		line, ok := splitter.Next()
		if !ok {
			return nil
		}
		if err := write(line); err != nil {
			return err
		}
	}
}
