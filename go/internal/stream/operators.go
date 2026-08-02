package stream

import "math"

func Map[I, O any](mapper func(I) (O, error)) *Stage[I, O] {
	return NewStage(func(entry I, emit Emit[O]) error {
		mapped, err := mapper(entry)
		if err != nil {
			return err
		}
		return emit(mapped)
	}, nil)
}

func Filter[T any](predicate func(T) (bool, error)) *Stage[T, T] {
	return NewStage(func(entry T, emit Emit[T]) error {
		accepted, err := predicate(entry)
		if err != nil {
			return err
		}
		if accepted {
			return emit(entry)
		}
		return nil
	}, nil)
}

func Each[T any](visit func(T) error) *Stage[T, T] {
	return NewStage(func(entry T, emit Emit[T]) error {
		if err := visit(entry); err != nil {
			return err
		}
		return emit(entry)
	}, nil)
}

func Flatten[T any]() *Stage[[]T, T] {
	return NewStage(func(entries []T, emit Emit[T]) error {
		for _, entry := range entries {
			if err := emit(entry); err != nil {
				return err
			}
		}
		return nil
	}, nil)
}

func Limit[T any](amount float64) *Stage[T, T] {
	count := float64(0)
	return NewStage(func(entry T, emit Emit[T]) error {
		if amount <= 0 {
			return emit(entry)
		}
		accepted := count < amount
		count++
		if accepted {
			return emit(entry)
		}
		return nil
	}, nil)
}

func Skip[T any](amount float64) *Stage[T, T] {
	if math.IsNaN(amount) || amount == 0 {
		amount = 0
	}
	count := float64(0)
	return NewStage(func(entry T, emit Emit[T]) error {
		accepted := count >= amount
		count++
		if accepted {
			return emit(entry)
		}
		return nil
	}, nil)
}

func Noop[T any]() *Stage[T, T] {
	return NewStage(func(entry T, emit Emit[T]) error {
		return emit(entry)
	}, nil)
}

func Purge[T any]() *Stage[T, T] {
	return NewStage(func(T, Emit[T]) error { return nil }, nil)
}

func Collect[T any]() *Stage[T, []T] {
	entries := make([]T, 0)
	return NewStage(
		func(entry T, _ Emit[[]T]) error {
			entries = append(entries, entry)
			return nil
		},
		func(emit Emit[[]T]) error {
			return emit(entries)
		},
	)
}
