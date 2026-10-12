package common

import "math"

const minGallopWins = 7

// SortJS orders items in place the way V8's Array.prototype.sort does.
//
// V8 sorts with TimSort, so a comparator that is not a consistent ordering
// (one that never reports a tie, for instance) yields V8's permutation and
// not the one another stable sort would. The comparator is called exactly as
// V8 calls it, and a NaN result counts as zero.
func SortJS[T any](items []T, compare func(left, right T) float64) {
	if len(items) < 2 {
		return
	}
	state := &timSort[T]{
		items:     items,
		compare:   compare,
		minGallop: minGallopWins,
	}
	state.sort()
}

type timRun struct {
	base   int
	length int
}

type timSort[T any] struct {
	items     []T
	compare   func(left, right T) float64
	minGallop int
	runs      []timRun
}

func (state *timSort[T]) order(left, right T) float64 {
	result := state.compare(left, right)
	if math.IsNaN(result) {
		return 0
	}
	return result
}

func (state *timSort[T]) sort() {
	items := state.items
	minRun := computeMinRun(len(items))
	low := 0
	remaining := len(items)
	for remaining != 0 {
		runLength := state.countAndMakeRun(low, low+remaining)
		if runLength < minRun {
			forced := min(minRun, remaining)
			state.binaryInsertionSort(low, low+runLength, low+forced)
			runLength = forced
		}
		state.runs = append(state.runs, timRun{base: low, length: runLength})
		state.mergeCollapse()
		low += runLength
		remaining -= runLength
	}
	state.mergeForceCollapse()
}

func computeMinRun(length int) int {
	carry := 0
	for length >= 64 {
		carry |= length & 1
		length >>= 1
	}
	return length + carry
}

func (state *timSort[T]) countAndMakeRun(lowArg, high int) int {
	items := state.items
	low := lowArg + 1
	if low == high {
		return 1
	}
	runLength := 2
	descending := state.order(items[low], items[low-1]) < 0
	previous := items[low]
	for index := low + 1; index < high; index++ {
		order := state.order(items[index], previous)
		if descending {
			if order >= 0 {
				break
			}
		} else if order < 0 {
			break
		}
		previous = items[index]
		runLength++
	}
	if descending {
		for left, right := lowArg, lowArg+runLength-1; left < right; left, right = left+1, right-1 {
			items[left], items[right] = items[right], items[left]
		}
	}
	return runLength
}

func (state *timSort[T]) binaryInsertionSort(low, startArg, high int) {
	items := state.items
	start := startArg
	if low == startArg {
		start++
	}
	for ; start < high; start++ {
		pivot := items[start]
		left := low
		right := start
		for left < right {
			middle := left + ((right - left) >> 1)
			if state.order(pivot, items[middle]) < 0 {
				right = middle
			} else {
				left = middle + 1
			}
		}
		copy(items[left+1:start+1], items[left:start])
		items[left] = pivot
	}
}

func (state *timSort[T]) runLength(index int) int {
	return state.runs[index].length
}

func (state *timSort[T]) invariant(index int) bool {
	if index < 2 {
		return true
	}
	return state.runLength(index-2) > state.runLength(index-1)+state.runLength(index)
}

func (state *timSort[T]) mergeCollapse() {
	for len(state.runs) > 1 {
		index := len(state.runs) - 2
		if !state.invariant(index+1) || !state.invariant(index) {
			if state.runLength(index-1) < state.runLength(index+1) {
				index--
			}
			state.mergeAt(index)
		} else if state.runLength(index) <= state.runLength(index+1) {
			state.mergeAt(index)
		} else {
			break
		}
	}
}

func (state *timSort[T]) mergeForceCollapse() {
	for len(state.runs) > 1 {
		index := len(state.runs) - 2
		if index > 0 && state.runLength(index-1) < state.runLength(index+1) {
			index--
		}
		state.mergeAt(index)
	}
}

func (state *timSort[T]) mergeAt(index int) {
	items := state.items
	baseA, lengthA := state.runs[index].base, state.runs[index].length
	baseB, lengthB := state.runs[index+1].base, state.runs[index+1].length
	state.runs[index].length = lengthA + lengthB
	if index == len(state.runs)-3 {
		state.runs[index+1] = state.runs[index+2]
	}
	state.runs = state.runs[:len(state.runs)-1]

	skipped := state.gallopRight(items, items[baseB], baseA, lengthA, 0)
	baseA += skipped
	lengthA -= skipped
	if lengthA == 0 {
		return
	}

	lengthB = state.gallopLeft(items, items[baseA+lengthA-1], baseB, lengthB, lengthB-1)
	if lengthB == 0 {
		return
	}

	if lengthA <= lengthB {
		state.mergeLow(baseA, lengthA, baseB, lengthB)
	} else {
		state.mergeHigh(baseA, lengthA, baseB, lengthB)
	}
}

func (state *timSort[T]) gallopLeft(
	array []T, key T, base, length, hint int,
) int {
	lastOffset := 0
	offset := 1
	if state.order(array[base+hint], key) < 0 {
		maxOffset := length - hint
		for offset < maxOffset {
			if state.order(array[base+hint+offset], key) >= 0 {
				break
			}
			lastOffset = offset
			offset = (offset << 1) + 1
		}
		if offset > maxOffset {
			offset = maxOffset
		}
		lastOffset += hint
		offset += hint
	} else {
		maxOffset := hint + 1
		for offset < maxOffset {
			if state.order(array[base+hint-offset], key) < 0 {
				break
			}
			lastOffset = offset
			offset = (offset << 1) + 1
		}
		if offset > maxOffset {
			offset = maxOffset
		}
		previous := lastOffset
		lastOffset = hint - offset
		offset = hint - previous
	}
	lastOffset++
	for lastOffset < offset {
		middle := lastOffset + ((offset - lastOffset) >> 1)
		if state.order(array[base+middle], key) < 0 {
			lastOffset = middle + 1
		} else {
			offset = middle
		}
	}
	return offset
}

func (state *timSort[T]) gallopRight(
	array []T, key T, base, length, hint int,
) int {
	lastOffset := 0
	offset := 1
	if state.order(key, array[base+hint]) < 0 {
		maxOffset := hint + 1
		for offset < maxOffset {
			if state.order(key, array[base+hint-offset]) >= 0 {
				break
			}
			lastOffset = offset
			offset = (offset << 1) + 1
		}
		if offset > maxOffset {
			offset = maxOffset
		}
		previous := lastOffset
		lastOffset = hint - offset
		offset = hint - previous
	} else {
		maxOffset := length - hint
		for offset < maxOffset {
			if state.order(key, array[base+hint+offset]) < 0 {
				break
			}
			lastOffset = offset
			offset = (offset << 1) + 1
		}
		if offset > maxOffset {
			offset = maxOffset
		}
		lastOffset += hint
		offset += hint
	}
	lastOffset++
	for lastOffset < offset {
		middle := lastOffset + ((offset - lastOffset) >> 1)
		if state.order(key, array[base+middle]) < 0 {
			offset = middle
		} else {
			lastOffset = middle + 1
		}
	}
	return offset
}

type mergeExit int

const (
	mergeRunning mergeExit = iota
	mergeSucceed
	mergeCopyRest
)

func (state *timSort[T]) mergeLow(baseA, lengthA, baseB, lengthB int) {
	items := state.items
	temp := make([]T, lengthA)
	copy(temp, items[baseA:baseA+lengthA])
	dest := baseA
	cursorTemp := 0
	cursorB := baseB

	items[dest] = items[cursorB]
	dest++
	cursorB++
	lengthB--

	exit := mergeRunning
	if lengthB == 0 {
		exit = mergeSucceed
	} else if lengthA == 1 {
		exit = mergeCopyRest
	}

	gallop := state.minGallop
	for exit == mergeRunning {
		winsA, winsB := 0, 0
		for exit == mergeRunning {
			if state.order(items[cursorB], temp[cursorTemp]) < 0 {
				items[dest] = items[cursorB]
				dest++
				cursorB++
				winsB++
				lengthB--
				winsA = 0
				if lengthB == 0 {
					exit = mergeSucceed
				} else if winsB >= gallop {
					break
				}
			} else {
				items[dest] = temp[cursorTemp]
				dest++
				cursorTemp++
				winsA++
				lengthA--
				winsB = 0
				if lengthA == 1 {
					exit = mergeCopyRest
				} else if winsA >= gallop {
					break
				}
			}
		}
		if exit != mergeRunning {
			break
		}

		gallop++
		first := true
		for exit == mergeRunning && (winsA >= minGallopWins || winsB >= minGallopWins || first) {
			first = false
			gallop = max(1, gallop-1)
			state.minGallop = gallop

			winsA = state.gallopRight(temp, items[cursorB], cursorTemp, lengthA, 0)
			if winsA > 0 {
				copy(items[dest:], temp[cursorTemp:cursorTemp+winsA])
				dest += winsA
				cursorTemp += winsA
				lengthA -= winsA
				if lengthA == 1 {
					exit = mergeCopyRest
					break
				}
				if lengthA == 0 {
					exit = mergeSucceed
					break
				}
			}

			items[dest] = items[cursorB]
			dest++
			cursorB++
			lengthB--
			if lengthB == 0 {
				exit = mergeSucceed
				break
			}

			winsB = state.gallopLeft(items, temp[cursorTemp], cursorB, lengthB, 0)
			if winsB > 0 {
				copy(items[dest:], items[cursorB:cursorB+winsB])
				dest += winsB
				cursorB += winsB
				lengthB -= winsB
				if lengthB == 0 {
					exit = mergeSucceed
					break
				}
			}

			items[dest] = temp[cursorTemp]
			dest++
			cursorTemp++
			lengthA--
			if lengthA == 1 {
				exit = mergeCopyRest
				break
			}
		}
		if exit != mergeRunning {
			break
		}

		gallop++
		state.minGallop = gallop
	}

	if exit == mergeSucceed {
		if lengthA > 0 {
			copy(items[dest:], temp[cursorTemp:cursorTemp+lengthA])
		}
		return
	}
	copy(items[dest:], items[cursorB:cursorB+lengthB])
	items[dest+lengthB] = temp[cursorTemp]
}

func (state *timSort[T]) mergeHigh(baseA, lengthA, baseB, lengthB int) {
	items := state.items
	temp := make([]T, lengthB)
	copy(temp, items[baseB:baseB+lengthB])
	dest := baseB + lengthB - 1
	cursorTemp := lengthB - 1
	cursorA := baseA + lengthA - 1

	items[dest] = items[cursorA]
	dest--
	cursorA--
	lengthA--

	exit := mergeRunning
	if lengthA == 0 {
		exit = mergeSucceed
	} else if lengthB == 1 {
		exit = mergeCopyRest
	}

	gallop := state.minGallop
	for exit == mergeRunning {
		winsA, winsB := 0, 0
		for exit == mergeRunning {
			if state.order(temp[cursorTemp], items[cursorA]) < 0 {
				items[dest] = items[cursorA]
				dest--
				cursorA--
				winsA++
				lengthA--
				winsB = 0
				if lengthA == 0 {
					exit = mergeSucceed
				} else if winsA >= gallop {
					break
				}
			} else {
				items[dest] = temp[cursorTemp]
				dest--
				cursorTemp--
				winsB++
				lengthB--
				winsA = 0
				if lengthB == 1 {
					exit = mergeCopyRest
				} else if winsB >= gallop {
					break
				}
			}
		}
		if exit != mergeRunning {
			break
		}

		gallop++
		first := true
		for exit == mergeRunning && (winsA >= minGallopWins || winsB >= minGallopWins || first) {
			first = false
			gallop = max(1, gallop-1)
			state.minGallop = gallop

			position := state.gallopRight(items, temp[cursorTemp], baseA, lengthA, lengthA-1)
			winsA = lengthA - position
			if winsA > 0 {
				dest -= winsA
				cursorA -= winsA
				copy(items[dest+1:], items[cursorA+1:cursorA+1+winsA])
				lengthA -= winsA
				if lengthA == 0 {
					exit = mergeSucceed
					break
				}
			}

			items[dest] = temp[cursorTemp]
			dest--
			cursorTemp--
			lengthB--
			if lengthB == 1 {
				exit = mergeCopyRest
				break
			}

			position = state.gallopLeft(temp, items[cursorA], 0, lengthB, lengthB-1)
			winsB = lengthB - position
			if winsB > 0 {
				dest -= winsB
				cursorTemp -= winsB
				copy(items[dest+1:], temp[cursorTemp+1:cursorTemp+1+winsB])
				lengthB -= winsB
				if lengthB == 1 {
					exit = mergeCopyRest
					break
				}
				if lengthB == 0 {
					exit = mergeSucceed
					break
				}
			}

			items[dest] = items[cursorA]
			dest--
			cursorA--
			lengthA--
			if lengthA == 0 {
				exit = mergeSucceed
				break
			}
		}
		if exit != mergeRunning {
			break
		}

		gallop++
		state.minGallop = gallop
	}

	if exit == mergeSucceed {
		if lengthB > 0 {
			copy(items[dest-(lengthB-1):], temp[:lengthB])
		}
		return
	}
	dest -= lengthA
	cursorA -= lengthA
	copy(items[dest+1:], items[cursorA+1:cursorA+1+lengthA])
	items[dest] = temp[cursorTemp]
}
