package stream

type Less[T any] func(left T, right T) (bool, error)

func Sort[T any](less Less[T], reverse bool) *Stage[[]T, []T] {
	return NewStage(func(entries []T, emit Emit[[]T]) error {
		for index := 1; index < len(entries); index++ {
			for current := index; current > 0; current-- {
				left := entries[current]
				right := entries[current-1]
				if reverse {
					left, right = right, left
				}
				ordered, err := less(left, right)
				if err != nil {
					return err
				}
				if !ordered {
					break
				}
				entries[current], entries[current-1] =
					entries[current-1], entries[current]
			}
		}
		return emit(entries)
	}, nil)
}
