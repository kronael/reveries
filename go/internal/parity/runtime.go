package parity

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"time"
)

type Config struct {
	Component string
	Seed      uint32
	EpochMS   int64
	Trace     *Buffer
}

type Runtime struct {
	component     string
	seed          uint32
	epochMS       int64
	trace         *Buffer
	streams       map[string]*mulberry32
	clockIndex    int64
	deterministic bool
}

type mulberry32 struct {
	state uint32
}

func Live() *Runtime {
	return &Runtime{}
}

func New(config Config) *Runtime {
	return &Runtime{
		component:     config.Component,
		seed:          config.Seed,
		epochMS:       config.EpochMS,
		trace:         config.Trace,
		streams:       make(map[string]*mulberry32),
		deterministic: true,
	}
}

func (runtime *Runtime) ISO(site string, fallback func() string) string {
	if !runtime.deterministic {
		return fallback()
	}
	value := time.UnixMilli(runtime.nextTime()).UTC().
		Format("2006-01-02T15:04:05.000Z")
	runtime.record(site, "clock", PhaseClock, value)
	return value
}

func (runtime *Runtime) Year(site string, fallback func() int) int {
	if !runtime.deterministic {
		return fallback()
	}
	value := time.UnixMilli(runtime.nextTime()).UTC().Year()
	runtime.record(site, "clock", PhaseClock, value)
	return value
}

func (runtime *Runtime) Random(stream string, fallback func() float64) float64 {
	if !runtime.deterministic {
		return fallback()
	}
	value := float64(runtime.stream(stream).next()) / 4294967296
	runtime.record(stream, stream, PhaseRNG, value)
	return value
}

func (runtime *Runtime) UUID(stream string, fallback func() string) string {
	if !runtime.deterministic {
		return fallback()
	}
	bytes := make([]byte, 16)
	random := runtime.stream(stream)
	for offset := 0; offset < len(bytes); offset += 4 {
		binary.BigEndian.PutUint32(bytes[offset:], random.next())
	}
	bytes[6] = bytes[6]&0x0f | 0x40
	bytes[8] = bytes[8]&0x3f | 0x80
	value := fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16],
	)
	runtime.record(stream, stream, PhaseID, value)
	return value
}

func (runtime *Runtime) Emit(
	site string,
	key string,
	phase Phase,
	data any,
) {
	runtime.record(site, key, phase, data)
}

func (runtime *Runtime) nextTime() int64 {
	value := runtime.epochMS + runtime.clockIndex
	runtime.clockIndex++
	return value
}

func (runtime *Runtime) stream(name string) *mulberry32 {
	stream, ok := runtime.streams[name]
	if !ok {
		stream = &mulberry32{state: deriveSeed(runtime.seed, name)}
		runtime.streams[name] = stream
	}
	return stream
}

func (runtime *Runtime) record(site, key string, phase Phase, data any) {
	if runtime.trace == nil {
		return
	}
	runtime.trace.Emit(Event{
		Component: runtime.component,
		Site:      site,
		Key:       key,
		Phase:     phase,
		Data:      data,
	})
}

func (random *mulberry32) next() uint32 {
	random.state += 0x6d2b79f5
	value := random.state
	value = (value ^ value>>15) * (value | 1)
	value ^= value + (value^value>>7)*(value|61)
	return value ^ value>>14
}

func deriveSeed(seed uint32, stream string) uint32 {
	hash := uint32(0x811c9dc5)
	text := strconv.FormatUint(uint64(seed), 10) + ":" + stream
	for _, value := range []byte(text) {
		hash = (hash ^ uint32(value)) * 0x01000193
	}
	return hash
}

func Float64Hex(value float64) string {
	bits := math.Float64bits(value)
	if math.IsNaN(value) {
		bits = 0x7ff8000000000000
	}
	return fmt.Sprintf("%016x", bits)
}
