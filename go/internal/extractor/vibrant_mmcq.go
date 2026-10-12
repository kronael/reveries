// Copyright (c) 2015 Jari Zwarts and AKFish.
// MIT license; see vibrant_LICENSE.md and the root NOTICE.
package extractor

import (
	"math"
	"sort"
)

const (
	vibrantSigBits = 5
	vibrantRShift  = 8 - vibrantSigBits
)

type vibrantVBox struct {
	hist              *[1 << (3 * vibrantSigBits)]uint32
	r1, r2            int
	g1, g2            int
	b1, b2            int
	empty             bool
	countCache        int
	volumeCache       int
	average           [3]float64
	averageCalculated bool
}

type vibrantQueue struct {
	contents []*vibrantVBox
	less     func(*vibrantVBox, *vibrantVBox) bool
	sorted   bool
}

func generateVibrantPalette(pixels vibrantPixels) vibrantPalette {
	filtered := pixels.data
	for offset := 0; offset < len(filtered); offset += 4 {
		if filtered[offset+3] < 125 ||
			(filtered[offset] > 250 && filtered[offset+1] > 250 && filtered[offset+2] > 250) {
			filtered[offset+3] = 0
		}
	}
	swatches := vibrantQuantize(filtered)
	kept := swatches[:0]
	for _, swatch := range swatches {
		if !(swatch.RGB[0] > 250 && swatch.RGB[1] > 250 && swatch.RGB[2] > 250) {
			kept = append(kept, swatch)
		}
	}
	return vibrantGenerate(kept)
}

func vibrantQuantize(pixels []uint8) []*vibrantSwatch {
	box := buildVibrantVBox(pixels)
	queue := &vibrantQueue{
		contents: []*vibrantVBox{box},
		less: func(left, right *vibrantVBox) bool {
			return left.count() < right.count()
		},
	}
	splitVibrantBoxes(queue, 48)
	queue.less = func(left, right *vibrantVBox) bool {
		return left.count()*left.volume() < right.count()*right.volume()
	}
	queue.sorted = false
	splitVibrantBoxes(queue, 64-len(queue.contents))
	swatches := make([]*vibrantSwatch, 0, len(queue.contents))
	for len(queue.contents) != 0 {
		box := queue.pop()
		color := box.avg()
		swatches = append(swatches, &vibrantSwatch{
			RGB:        []float64{color[0], color[1], color[2]},
			Population: uint32(box.count()),
		})
	}
	return swatches
}

func buildVibrantVBox(pixels []uint8) *vibrantVBox {
	hist := new([1 << (3 * vibrantSigBits)]uint32)
	r1, g1, b1 := 32, 32, 32
	r2, g2, b2 := 0, 0, 0
	populated := false
	for offset := 0; offset < len(pixels); offset += 4 {
		if pixels[offset+3] == 0 {
			continue
		}
		red := int(pixels[offset]) >> vibrantRShift
		green := int(pixels[offset+1]) >> vibrantRShift
		blue := int(pixels[offset+2]) >> vibrantRShift
		hist[vibrantColorIndex(red, green, blue)]++
		r1 = min(r1, red)
		r2 = max(r2, red)
		g1 = min(g1, green)
		g2 = max(g2, green)
		b1 = min(b1, blue)
		b2 = max(b2, blue)
		populated = true
	}
	return &vibrantVBox{
		hist: hist, r1: r1, r2: r2, g1: g1, g2: g2, b1: b1, b2: b2,
		empty: !populated, countCache: -1, volumeCache: -1,
	}
}

func splitVibrantBoxes(queue *vibrantQueue, target int) {
	lastSize := len(queue.contents)
	for len(queue.contents) < target {
		box := queue.pop()
		if box == nil || box.count() == 0 {
			break
		}
		left, right := box.split()
		queue.push(left)
		if right != nil && right.count() > 0 {
			queue.push(right)
		}
		if len(queue.contents) == lastSize {
			break
		}
		lastSize = len(queue.contents)
	}
}

func (queue *vibrantQueue) push(box *vibrantVBox) {
	queue.contents = append(queue.contents, box)
	queue.sorted = false
}

func (queue *vibrantQueue) pop() *vibrantVBox {
	if len(queue.contents) == 0 {
		return nil
	}
	if !queue.sorted {
		sort.SliceStable(queue.contents, func(i, j int) bool {
			return queue.less(queue.contents[i], queue.contents[j])
		})
		queue.sorted = true
	}
	last := len(queue.contents) - 1
	box := queue.contents[last]
	queue.contents = queue.contents[:last]
	return box
}

func (box *vibrantVBox) clone() *vibrantVBox {
	return &vibrantVBox{
		hist: box.hist, r1: box.r1, r2: box.r2, g1: box.g1, g2: box.g2,
		b1: box.b1, b2: box.b2, empty: box.empty,
		countCache: -1, volumeCache: -1,
	}
}

func (box *vibrantVBox) volume() int {
	if box.volumeCache < 0 {
		box.volumeCache = (box.r2 - box.r1 + 1) *
			(box.g2 - box.g1 + 1) * (box.b2 - box.b1 + 1)
	}
	return box.volumeCache
}

func (box *vibrantVBox) count() int {
	if box.countCache >= 0 {
		return box.countCache
	}
	count := 0
	if !box.empty {
		for red := box.r1; red <= box.r2; red++ {
			for green := box.g1; green <= box.g2; green++ {
				for blue := box.b1; blue <= box.b2; blue++ {
					count += int(box.hist[vibrantColorIndex(red, green, blue)])
				}
			}
		}
	}
	box.countCache = count
	return count
}

func (box *vibrantVBox) avg() [3]float64 {
	if box.averageCalculated {
		return box.average
	}
	box.averageCalculated = true
	if box.empty {
		return box.average
	}
	population := 0
	redSum, greenSum, blueSum := float64(0), float64(0), float64(0)
	const multiplier = 1 << (8 - vibrantSigBits)
	for red := box.r1; red <= box.r2; red++ {
		for green := box.g1; green <= box.g2; green++ {
			for blue := box.b1; blue <= box.b2; blue++ {
				count := box.hist[vibrantColorIndex(red, green, blue)]
				population += int(count)
				redSum += float64(count) * (float64(red) + 0.5) * multiplier
				greenSum += float64(count) * (float64(green) + 0.5) * multiplier
				blueSum += float64(count) * (float64(blue) + 0.5) * multiplier
			}
		}
	}
	if population != 0 {
		box.average = [3]float64{
			math.Trunc(redSum / float64(population)),
			math.Trunc(greenSum / float64(population)),
			math.Trunc(blueSum / float64(population)),
		}
	} else {
		box.average = [3]float64{
			math.Trunc(multiplier * float64(box.r1+box.r2+1) / 2),
			math.Trunc(multiplier * float64(box.g1+box.g2+1) / 2),
			math.Trunc(multiplier * float64(box.b1+box.b2+1) / 2),
		}
	}
	return box.average
}

func (box *vibrantVBox) split() (*vibrantVBox, *vibrantVBox) {
	count := box.count()
	if count == 0 {
		return nil, nil
	}
	if count == 1 {
		return box.clone(), nil
	}
	redWidth := box.r2 - box.r1 + 1
	greenWidth := box.g2 - box.g1 + 1
	blueWidth := box.b2 - box.b1 + 1
	dimension := 2
	first, last := box.b1, box.b2
	if redWidth >= greenWidth && redWidth >= blueWidth {
		dimension, first, last = 0, box.r1, box.r2
	} else if greenWidth >= blueWidth {
		dimension, first, last = 1, box.g1, box.g2
	}
	accumulated := make([]uint32, last+1)
	total := uint32(0)
	for value := first; value <= last; value++ {
		sum := uint32(0)
		for red := box.r1; red <= box.r2; red++ {
			for green := box.g1; green <= box.g2; green++ {
				for blue := box.b1; blue <= box.b2; blue++ {
					values := [3]int{red, green, blue}
					if values[dimension] == value {
						sum += box.hist[vibrantColorIndex(red, green, blue)]
					}
				}
			}
		}
		total += sum
		accumulated[value] = total
	}
	reverse := make([]uint32, len(accumulated))
	splitPoint := -1
	for index, value := range accumulated {
		if splitPoint < 0 && float64(value) > float64(total)/2 {
			splitPoint = index
		}
		reverse[index] = total - value
	}
	cut := splitPoint
	leftWidth := splitPoint - first
	rightWidth := last - splitPoint
	if leftWidth <= rightWidth {
		cut = min(last-1, int(math.Trunc(float64(splitPoint)+float64(rightWidth)/2)))
		cut = max(0, cut)
	} else {
		cut = max(first, int(math.Trunc(float64(splitPoint-1)-float64(leftWidth)/2)))
		cut = min(last, cut)
	}
	for accumulated[cut] == 0 {
		cut++
	}
	remaining := reverse[cut]
	for remaining == 0 && cut > 0 && accumulated[cut-1] != 0 {
		cut--
		remaining = reverse[cut]
	}
	left := box.clone()
	right := box.clone()
	switch dimension {
	case 0:
		left.r2 = cut
		right.r1 = cut + 1
	case 1:
		left.g2 = cut
		right.g1 = cut + 1
	default:
		left.b2 = cut
		right.b1 = cut + 1
	}
	return left, right
}

func vibrantColorIndex(red, green, blue int) int {
	return (red << (2 * vibrantSigBits)) + (green << vibrantSigBits) + blue
}
