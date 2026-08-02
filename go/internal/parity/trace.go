package parity

import "strings"

const Schema = "reveries-parity/v1"

type Phase string

const (
	PhaseInput    Phase = "input"
	PhaseClock    Phase = "clock"
	PhaseRNG      Phase = "rng"
	PhaseID       Phase = "id"
	PhaseDecision Phase = "decision"
	PhaseEffect   Phase = "effect"
	PhaseFinal    Phase = "final"
)

type Header struct {
	Schema        string `json:"schema"`
	Kind          string `json:"kind"`
	Run           string `json:"run"`
	Role          string `json:"role"`
	Component     string `json:"component"`
	Fixture       string `json:"fixture"`
	FixtureSHA256 string `json:"fixtureSha256"`
	Commit        string `json:"commit"`
	EpochMS       int64  `json:"epochMs"`
	Seed          uint32 `json:"seed"`
}

type Event struct {
	Component string
	Site      string
	Key       string
	Phase     Phase
	Data      any
}

type Buffer struct {
	lines    []string
	sequence int
}

func NewBuffer(header Header) *Buffer {
	if header.Schema == "" {
		header.Schema = Schema
	}
	if header.Kind == "" {
		header.Kind = "header"
	}
	return &Buffer{lines: []string{CanonicalJSON(header)}}
}

func (buffer *Buffer) Emit(event Event) {
	record := map[string]any{
		"schema":    Schema,
		"kind":      "record",
		"seq":       buffer.sequence,
		"component": event.Component,
		"site":      event.Site,
		"key":       event.Key,
		"phase":     string(event.Phase),
		"data":      event.Data,
	}
	buffer.sequence++
	buffer.lines = append(buffer.lines, CanonicalJSON(record))
}

func (buffer *Buffer) String() string {
	return strings.Join(buffer.lines, "\n") + "\n"
}
