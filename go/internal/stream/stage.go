package stream

import "errors"

var ErrStageFlushed = errors.New("stream stage is already flushed")

type Emit[T any] func(T) error

type Stage[I, O any] struct {
	write   func(I, Emit[O]) error
	flush   func(Emit[O]) error
	flushed bool
}

func NewStage[I, O any](
	write func(I, Emit[O]) error,
	flush func(Emit[O]) error,
) *Stage[I, O] {
	if flush == nil {
		flush = func(Emit[O]) error { return nil }
	}
	return &Stage[I, O]{write: write, flush: flush}
}

func (stage *Stage[I, O]) Write(entry I, emit Emit[O]) error {
	if stage.flushed {
		return ErrStageFlushed
	}
	return stage.write(entry, emit)
}

func (stage *Stage[I, O]) Flush(emit Emit[O]) error {
	if stage.flushed {
		return ErrStageFlushed
	}
	stage.flushed = true
	return stage.flush(emit)
}

type Sink[T any] struct {
	write func(T) error
}

func Write[T any](write func(T) error) *Sink[T] {
	return &Sink[T]{write: write}
}

func (sink *Sink[T]) Write(entry T) error {
	return sink.write(entry)
}
