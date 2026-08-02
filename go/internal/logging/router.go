package logging

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Level int

const (
	LevelTrace Level = 10
	LevelDebug Level = 20
	LevelInfo  Level = 30
	LevelWarn  Level = 40
	LevelError Level = 50
	LevelFatal Level = 60
)

var ErrNilDestination = errors.New("log destination writer must not be nil")

type Destination struct {
	MinLevel Level
	Writer   io.Writer
}

type routedDestination struct {
	Destination
	sequence uint64
}

type Router struct {
	mu           sync.RWMutex
	writeMu      sync.Mutex
	destinations []routedDestination
	sequence     uint64
}

func NewRouter() *Router {
	return &Router{}
}

func (router *Router) Add(destination Destination) error {
	if destination.Writer == nil {
		return ErrNilDestination
	}

	router.mu.Lock()
	defer router.mu.Unlock()
	router.sequence++
	router.destinations = append(router.destinations, routedDestination{
		Destination: destination,
		sequence:    router.sequence,
	})
	sort.SliceStable(router.destinations, func(left, right int) bool {
		leftDestination := router.destinations[left]
		rightDestination := router.destinations[right]
		if leftDestination.MinLevel != rightDestination.MinLevel {
			return leftDestination.MinLevel < rightDestination.MinLevel
		}
		return leftDestination.sequence > rightDestination.sequence
	})
	return nil
}

func (router *Router) WriteRaw(data []byte) error {
	level, route := rawLevel(data)
	if !route {
		return nil
	}
	return router.write(level, data)
}

func (router *Router) Write(level Level, data []byte) error {
	return router.write(float64(level), data)
}

func (router *Router) write(level float64, data []byte) error {
	router.writeMu.Lock()
	defer router.writeMu.Unlock()

	router.mu.RLock()
	destinations := append([]routedDestination(nil), router.destinations...)
	router.mu.RUnlock()
	for _, destination := range destinations {
		if float64(destination.MinLevel) > level {
			break
		}
		written, err := destination.Writer.Write(data)
		if err != nil {
			return fmt.Errorf(
				"write log destination at level %d: %w",
				destination.MinLevel,
				err,
			)
		}
		if written != len(data) {
			return fmt.Errorf(
				"write log destination at level %d: %w",
				destination.MinLevel,
				io.ErrShortWrite,
			)
		}
	}
	return nil
}

func rawLevel(data []byte) (float64, bool) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil || value == nil {
		return float64(LevelInfo), true
	}
	object, ok := value.(map[string]any)
	if !ok {
		return 0, false
	}
	level, ok := object["level"]
	if !ok || level == nil {
		return 0, false
	}
	switch typedLevel := level.(type) {
	case float64:
		return typedLevel, !math.IsNaN(typedLevel)
	case string:
		return javascriptNumericString(typedLevel)
	default:
		return 0, false
	}
}

func javascriptNumericString(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, true
	}
	switch value {
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}
	if len(value) > 2 && value[0] == '0' {
		base := 0
		switch value[1] {
		case 'b', 'B':
			base = 2
		case 'o', 'O':
			base = 8
		case 'x', 'X':
			base = 16
		}
		if base != 0 {
			integer, err := strconv.ParseUint(value[2:], base, 64)
			return float64(integer), err == nil
		}
	}
	level, err := strconv.ParseFloat(value, 64)
	return level, err == nil && !math.IsNaN(level)
}
