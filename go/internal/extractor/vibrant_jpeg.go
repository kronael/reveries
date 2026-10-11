// Copyright 2011 notmasteryet.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// Included through jpeg-js, Copyright (c) 2014 Eugene Ware.
// See vibrant_LICENSE.md and the root NOTICE.
package extractor

import (
	"errors"
	"fmt"
)

const (
	vibrantJPEGMaxResolutionPixels = 100 * 1000 * 1000
	vibrantJPEGMaxMemoryBytes      = 512 * 1024 * 1024
)

var vibrantZigZag = [64]int{
	0, 1, 8, 16, 9, 2, 3, 10, 17, 24, 32, 25, 18, 11, 4, 5,
	12, 19, 26, 33, 40, 48, 41, 34, 27, 20, 13, 6, 7, 14, 21, 28,
	35, 42, 49, 56, 57, 50, 43, 36, 29, 22, 15, 23, 30, 37, 44, 51,
	58, 59, 52, 45, 38, 31, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63,
}

type vibrantHuffman struct {
	counts  [16]int
	values  []uint8
	minCode [17]int
	maxCode [17]int
	valPtr  [17]int
}

type vibrantJPEGComponent struct {
	h, v              int
	quantizationIndex int
	quantization      *[64]int32
	dc, ac            *vibrantHuffman
	pred              int32
	blocksPerLine     int
	blocksPerColumn   int
	blocks            [][][64]int32
}

type vibrantJPEGFrame struct {
	progressive                bool
	width, height              int
	maxH, maxV                 int
	mcusPerLine, mcusPerColumn int
	components                 map[uint8]*vibrantJPEGComponent
	order                      []uint8
}

type vibrantJPEGDecoder struct {
	data            []byte
	offset          int
	frame           *vibrantJPEGFrame
	quantization    [4]*[64]int32
	dc, ac          [4]*vibrantHuffman
	restartInterval int
	bitsData        int
	bitsCount       int
	eobRun          int
	acState         int
	acNext          int32
	memoryUsed      uint64
	scans           int
}

func vibrantColorByte(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(value)
}

func decodeVibrantJPEG(data []byte) (vibrantPixels, error) {
	decoder := vibrantJPEGDecoder{data: data}
	if err := decoder.parse(); err != nil {
		return vibrantPixels{}, err
	}
	return decoder.pixels()
}

func (decoder *vibrantJPEGDecoder) readUint16() (int, error) {
	if decoder.offset < 0 || len(decoder.data)-decoder.offset < 2 {
		return 0, errors.New("unexpected end of JPEG")
	}
	value := int(decoder.data[decoder.offset])<<8 |
		int(decoder.data[decoder.offset+1])
	decoder.offset += 2
	return value, nil
}

func (decoder *vibrantJPEGDecoder) readSegmentEnd() (int, error) {
	length, err := decoder.readUint16()
	if err != nil {
		return 0, err
	}
	if length < 2 || length-2 > len(decoder.data)-decoder.offset {
		return 0, errors.New("invalid JPEG data block")
	}
	return decoder.offset + length - 2, nil
}

func (decoder *vibrantJPEGDecoder) requestMemory(amount uint64) error {
	if amount > vibrantJPEGMaxMemoryBytes-decoder.memoryUsed {
		return errors.New("JPEG memory limit exceeded")
	}
	decoder.memoryUsed += amount
	return nil
}

func (decoder *vibrantJPEGDecoder) parse() error {
	marker, err := decoder.readUint16()
	if err != nil || marker != 0xffd8 {
		return errors.New("SOI not found")
	}
	for {
		marker, err = decoder.readUint16()
		if err != nil {
			return err
		}
		if marker == 0xffd9 {
			break
		}
		switch marker {
		case 0xff00:
		case 0xffff:
			if decoder.offset < len(decoder.data) && decoder.data[decoder.offset] != 0xff {
				decoder.offset--
			}
		case 0xffdb:
			if err := decoder.readQuantization(); err != nil {
				return err
			}
		case 0xffc0, 0xffc1, 0xffc2:
			if decoder.frame != nil {
				return errors.New("multiple JPEG frames")
			}
			if err := decoder.readFrame(marker == 0xffc2); err != nil {
				return err
			}
		case 0xffc4:
			if err := decoder.readHuffman(); err != nil {
				return err
			}
		case 0xffdd:
			end, endErr := decoder.readSegmentEnd()
			if endErr != nil || end-decoder.offset != 2 {
				return errors.New("invalid JPEG restart interval")
			}
			decoder.restartInterval, err = decoder.readUint16()
			if err != nil {
				return err
			}
		case 0xffdc:
			end, endErr := decoder.readSegmentEnd()
			if endErr != nil || end-decoder.offset != 2 {
				return errors.New("invalid JPEG line count")
			}
			decoder.offset = end
		case 0xffda:
			if err := decoder.readScan(); err != nil {
				return err
			}
			decoder.scans++
		default:
			if marker >= 0xffe0 && marker <= 0xffef || marker == 0xfffe {
				end, readErr := decoder.readSegmentEnd()
				if readErr != nil {
					return readErr
				}
				decoder.offset = end
				continue
			}
			return fmt.Errorf("unknown JPEG marker %x", marker)
		}
	}
	if decoder.frame == nil {
		return errors.New("missing JPEG frame")
	}
	if decoder.scans == 0 {
		return errors.New("missing JPEG scan")
	}
	for _, component := range decoder.frame.components {
		component.quantization = decoder.quantization[component.quantizationIndex]
		if component.quantization == nil {
			return errors.New("missing JPEG quantization table")
		}
	}
	return nil
}

func (decoder *vibrantJPEGDecoder) readQuantization() error {
	end, err := decoder.readSegmentEnd()
	if err != nil {
		return err
	}
	for decoder.offset < end {
		spec := decoder.data[decoder.offset]
		decoder.offset++
		precision := int(spec >> 4)
		if precision > 1 || spec&15 >= 4 {
			return errors.New("invalid JPEG quantization table")
		}
		if end-decoder.offset < 64*(precision+1) {
			return errors.New("truncated JPEG quantization table")
		}
		table := new([64]int32)
		for index := range 64 {
			value := int(decoder.data[decoder.offset])
			decoder.offset++
			if precision == 1 {
				value = value<<8 | int(decoder.data[decoder.offset])
				decoder.offset++
			}
			table[vibrantZigZag[index]] = int32(value)
		}
		decoder.quantization[spec&15] = table
	}
	return nil
}

func (decoder *vibrantJPEGDecoder) readFrame(progressive bool) error {
	end, err := decoder.readSegmentEnd()
	if err != nil {
		return err
	}
	if end-decoder.offset < 6 || decoder.data[decoder.offset] != 8 {
		return errors.New("unsupported JPEG precision")
	}
	decoder.offset++
	height, err := decoder.readUint16()
	if err != nil {
		return err
	}
	width, err := decoder.readUint16()
	if err != nil {
		return err
	}
	count := int(decoder.data[decoder.offset])
	decoder.offset++
	if width == 0 || height == 0 || uint64(width)*uint64(height) > vibrantJPEGMaxResolutionPixels {
		return errors.New("invalid JPEG resolution")
	}
	if count != 1 && count != 3 {
		return errors.New("unsupported JPEG color mode")
	}
	if end-decoder.offset != 3*count {
		return errors.New("invalid JPEG frame components")
	}
	frame := &vibrantJPEGFrame{
		progressive: progressive, width: width, height: height,
		components: make(map[uint8]*vibrantJPEGComponent, count),
	}
	for range count {
		id := decoder.data[decoder.offset]
		sampling := decoder.data[decoder.offset+1]
		component := &vibrantJPEGComponent{
			h: int(sampling >> 4), v: int(sampling & 15),
			quantizationIndex: int(decoder.data[decoder.offset+2]),
		}
		decoder.offset += 3
		if frame.components[id] != nil || component.h < 1 || component.h > 4 ||
			component.v < 1 || component.v > 4 || component.quantizationIndex >= 4 {
			return errors.New("invalid JPEG frame component")
		}
		frame.components[id] = component
		frame.order = append(frame.order, id)
		frame.maxH = max(frame.maxH, component.h)
		frame.maxV = max(frame.maxV, component.v)
	}
	frame.mcusPerLine = (width + 8*frame.maxH - 1) / (8 * frame.maxH)
	frame.mcusPerColumn = (height + 8*frame.maxV - 1) / (8 * frame.maxV)
	var memory uint64
	for _, component := range frame.components {
		component.blocksPerLine = ((width+7)/8*component.h + frame.maxH - 1) / frame.maxH
		component.blocksPerColumn = ((height+7)/8*component.v + frame.maxV - 1) / frame.maxV
		rows := frame.mcusPerColumn * component.v
		columns := frame.mcusPerLine * component.h
		memory += uint64(rows) * (uint64(columns)*256 + 24)
	}
	if err := decoder.requestMemory(memory); err != nil {
		return err
	}
	for _, component := range frame.components {
		rows := frame.mcusPerColumn * component.v
		columns := frame.mcusPerLine * component.h
		component.blocks = make([][][64]int32, rows)
		for row := range rows {
			component.blocks[row] = make([][64]int32, columns)
		}
	}
	decoder.frame = frame
	return nil
}

func buildVibrantHuffman(counts [16]int, values []uint8) *vibrantHuffman {
	table := &vibrantHuffman{counts: counts, values: values}
	code := 0
	index := 0
	for length := 1; length <= 16; length++ {
		if counts[length-1] == 0 {
			table.minCode[length] = -1
			table.maxCode[length] = -1
		} else {
			table.minCode[length] = code
			table.valPtr[length] = index
			code += counts[length-1]
			table.maxCode[length] = code - 1
			index += counts[length-1]
		}
		code <<= 1
	}
	return table
}

func (decoder *vibrantJPEGDecoder) readHuffman() error {
	end, err := decoder.readSegmentEnd()
	if err != nil {
		return err
	}
	for decoder.offset < end {
		if end-decoder.offset < 17 {
			return errors.New("truncated JPEG Huffman table")
		}
		spec := decoder.data[decoder.offset]
		decoder.offset++
		if spec>>4 > 1 || spec&15 >= 4 {
			return errors.New("invalid JPEG Huffman selector")
		}
		var counts [16]int
		total := 0
		available := 1
		for index := range 16 {
			counts[index] = int(decoder.data[decoder.offset])
			decoder.offset++
			total += counts[index]
			available = available*2 - counts[index]
			if available < 0 {
				return errors.New("invalid JPEG Huffman counts")
			}
		}
		if total == 0 || total > 256 || end-decoder.offset < total {
			return errors.New("invalid JPEG Huffman values")
		}
		values := append([]uint8(nil), decoder.data[decoder.offset:decoder.offset+total]...)
		decoder.offset += total
		table := buildVibrantHuffman(counts, values)
		if spec>>4 == 0 {
			decoder.dc[spec&15] = table
		} else {
			decoder.ac[spec&15] = table
		}
	}
	return nil
}

func (decoder *vibrantJPEGDecoder) readScan() error {
	if decoder.frame == nil {
		return errors.New("JPEG scan without frame")
	}
	end, err := decoder.readSegmentEnd()
	if err != nil {
		return err
	}
	if end-decoder.offset < 4 {
		return errors.New("truncated JPEG scan")
	}
	count := int(decoder.data[decoder.offset])
	decoder.offset++
	if count < 1 || count > len(decoder.frame.components) || end-decoder.offset != 2*count+3 {
		return errors.New("invalid JPEG scan components")
	}
	components := make([]*vibrantJPEGComponent, 0, count)
	seen := make(map[uint8]bool, count)
	for range count {
		id := decoder.data[decoder.offset]
		component := decoder.frame.components[id]
		spec := decoder.data[decoder.offset+1]
		decoder.offset += 2
		if component == nil || seen[id] || spec>>4 >= 4 || spec&15 >= 4 {
			return errors.New("invalid JPEG scan component")
		}
		seen[id] = true
		component.dc = decoder.dc[spec>>4]
		component.ac = decoder.ac[spec&15]
		components = append(components, component)
	}
	spectralStart := int(decoder.data[decoder.offset])
	spectralEnd := int(decoder.data[decoder.offset+1])
	approximation := decoder.data[decoder.offset+2]
	decoder.offset += 3
	previous := int(approximation >> 4)
	successive := int(approximation & 15)
	if decoder.frame.progressive {
		if spectralStart > spectralEnd || spectralEnd > 63 ||
			(spectralStart == 0 && spectralEnd != 0) ||
			(spectralStart != 0 && count != 1) || previous > 13 || successive > 13 ||
			(previous != 0 && previous != successive+1) {
			return errors.New("invalid progressive JPEG scan")
		}
	} else if spectralStart != 0 || spectralEnd != 63 || approximation != 0 {
		return errors.New("invalid sequential JPEG scan")
	}
	return decoder.decodeScan(components, spectralStart, spectralEnd, previous, successive)
}

func (decoder *vibrantJPEGDecoder) readBit() (int, error) {
	if decoder.bitsCount > 0 {
		decoder.bitsCount--
		return decoder.bitsData >> decoder.bitsCount & 1, nil
	}
	if decoder.offset >= len(decoder.data) {
		return 0, errors.New("unexpected end of JPEG scan")
	}
	decoder.bitsData = int(decoder.data[decoder.offset])
	decoder.offset++
	if decoder.bitsData == 0xff {
		if decoder.offset >= len(decoder.data) || decoder.data[decoder.offset] != 0 {
			return 0, errors.New("unexpected marker in JPEG scan")
		}
		decoder.offset++
	}
	decoder.bitsCount = 7
	return decoder.bitsData >> 7, nil
}

func (decoder *vibrantJPEGDecoder) decodeHuffman(table *vibrantHuffman) (int, error) {
	if table == nil {
		return 0, errors.New("missing JPEG Huffman table")
	}
	code := 0
	for length := 1; length <= 16; length++ {
		bit, err := decoder.readBit()
		if err != nil {
			return 0, err
		}
		code = code<<1 | bit
		if table.maxCode[length] >= 0 && code >= table.minCode[length] && code <= table.maxCode[length] {
			index := table.valPtr[length] + code - table.minCode[length]
			if index < 0 || index >= len(table.values) {
				return 0, errors.New("invalid JPEG Huffman index")
			}
			return int(table.values[index]), nil
		}
	}
	return 0, errors.New("invalid JPEG Huffman sequence")
}

func (decoder *vibrantJPEGDecoder) receive(length int) (int, error) {
	value := 0
	for range length {
		bit, err := decoder.readBit()
		if err != nil {
			return 0, err
		}
		value = value<<1 | bit
	}
	return value, nil
}

func (decoder *vibrantJPEGDecoder) receiveExtended(length int) (int32, error) {
	if length < 1 || length > 16 {
		return 0, errors.New("invalid JPEG coefficient size")
	}
	value, err := decoder.receive(length)
	if err != nil {
		return 0, err
	}
	if value >= 1<<(length-1) {
		return int32(value), nil
	}
	return int32(value + (-1 << length) + 1), nil
}

func (decoder *vibrantJPEGDecoder) decodeBlock(
	component *vibrantJPEGComponent,
	block *[64]int32,
	spectralStart, spectralEnd, previous, successive int,
) error {
	if !decoder.frame.progressive {
		value, err := decoder.decodeHuffman(component.dc)
		if err != nil {
			return err
		}
		difference := int32(0)
		if value != 0 {
			difference, err = decoder.receiveExtended(value)
			if err != nil {
				return err
			}
		}
		component.pred += difference
		block[0] = component.pred
		for index := 1; index < 64; {
			runSize, err := decoder.decodeHuffman(component.ac)
			if err != nil {
				return err
			}
			size := runSize & 15
			run := runSize >> 4
			if size == 0 {
				if run < 15 {
					break
				}
				index += 16
				continue
			}
			index += run
			if index >= 64 {
				return errors.New("invalid JPEG coefficient run")
			}
			coefficient, err := decoder.receiveExtended(size)
			if err != nil {
				return err
			}
			block[vibrantZigZag[index]] = coefficient
			index++
		}
		return nil
	}
	if spectralStart == 0 {
		if previous == 0 {
			value, err := decoder.decodeHuffman(component.dc)
			if err != nil {
				return err
			}
			difference := int32(0)
			if value != 0 {
				difference, err = decoder.receiveExtended(value)
				if err != nil {
					return err
				}
			}
			component.pred += difference << successive
			block[0] = component.pred
			return nil
		}
		bit, err := decoder.readBit()
		if err == nil {
			block[0] |= int32(bit << successive)
		}
		return err
	}
	if previous == 0 {
		if decoder.eobRun > 0 {
			decoder.eobRun--
			return nil
		}
		for index := spectralStart; index <= spectralEnd; {
			runSize, err := decoder.decodeHuffman(component.ac)
			if err != nil {
				return err
			}
			size := runSize & 15
			run := runSize >> 4
			if size == 0 {
				if run < 15 {
					value, receiveErr := decoder.receive(run)
					if receiveErr != nil {
						return receiveErr
					}
					decoder.eobRun = value + (1 << run) - 1
					break
				}
				index += 16
				continue
			}
			index += run
			if index > spectralEnd {
				return errors.New("invalid JPEG coefficient run")
			}
			value, receiveErr := decoder.receiveExtended(size)
			if receiveErr != nil {
				return receiveErr
			}
			block[vibrantZigZag[index]] = value * int32(1<<successive)
			index++
		}
		return nil
	}
	run := 0
	for index := spectralStart; index <= spectralEnd; index++ {
		position := vibrantZigZag[index]
		direction := int32(1)
		if block[position] < 0 {
			direction = -1
		}
		switch decoder.acState {
		case 0:
			runSize, err := decoder.decodeHuffman(component.ac)
			if err != nil {
				return err
			}
			size := runSize & 15
			run = runSize >> 4
			if size == 0 {
				if run < 15 {
					value, receiveErr := decoder.receive(run)
					if receiveErr != nil {
						return receiveErr
					}
					decoder.eobRun = value + (1 << run)
					decoder.acState = 4
				} else {
					run = 16
					decoder.acState = 1
				}
			} else {
				if size != 1 {
					return errors.New("invalid progressive JPEG encoding")
				}
				decoder.acNext, err = decoder.receiveExtended(size)
				if err != nil {
					return err
				}
				if run != 0 {
					decoder.acState = 2
				} else {
					decoder.acState = 3
				}
			}
			index--
		case 1, 2:
			if block[position] != 0 {
				bit, err := decoder.readBit()
				if err != nil {
					return err
				}
				block[position] += int32(bit<<successive) * direction
			} else {
				run--
				if run == 0 {
					if decoder.acState == 2 {
						decoder.acState = 3
					} else {
						decoder.acState = 0
					}
				}
			}
		case 3:
			if block[position] != 0 {
				bit, err := decoder.readBit()
				if err != nil {
					return err
				}
				block[position] += int32(bit<<successive) * direction
			} else {
				block[position] = decoder.acNext << successive
				decoder.acState = 0
			}
		case 4:
			if block[position] != 0 {
				bit, err := decoder.readBit()
				if err != nil {
					return err
				}
				block[position] += int32(bit<<successive) * direction
			}
		}
	}
	if decoder.acState == 4 {
		decoder.eobRun--
		if decoder.eobRun == 0 {
			decoder.acState = 0
		}
	}
	return nil
}

func (decoder *vibrantJPEGDecoder) decodeScan(
	components []*vibrantJPEGComponent,
	spectralStart, spectralEnd, previous, successive int,
) error {
	decoder.bitsCount = 0
	decoder.acState = 0
	expected := decoder.frame.mcusPerLine * decoder.frame.mcusPerColumn
	if len(components) == 1 {
		expected = components[0].blocksPerLine * components[0].blocksPerColumn
	}
	interval := decoder.restartInterval
	if interval == 0 {
		interval = expected
	}
	for mcu := 0; mcu < expected; {
		for _, component := range components {
			component.pred = 0
		}
		decoder.eobRun = 0
		for count := 0; count < interval && mcu < expected; count++ {
			if len(components) == 1 {
				component := components[0]
				row := mcu / component.blocksPerLine
				column := mcu % component.blocksPerLine
				if row < len(component.blocks) {
					if err := decoder.decodeBlock(component, &component.blocks[row][column], spectralStart, spectralEnd, previous, successive); err != nil {
						return err
					}
				}
			} else {
				mcuRow := mcu / decoder.frame.mcusPerLine
				mcuColumn := mcu % decoder.frame.mcusPerLine
				for _, component := range components {
					for row := range component.v {
						for column := range component.h {
							blockRow := mcuRow*component.v + row
							blockColumn := mcuColumn*component.h + column
							if blockRow < len(component.blocks) {
								if err := decoder.decodeBlock(component, &component.blocks[blockRow][blockColumn], spectralStart, spectralEnd, previous, successive); err != nil {
									return err
								}
							}
						}
					}
				}
			}
			mcu++
		}
		if mcu == expected {
			for decoder.offset < len(decoder.data)-2 {
				if decoder.data[decoder.offset] == 0xff && decoder.data[decoder.offset+1] != 0 {
					break
				}
				decoder.offset++
			}
		}
		decoder.bitsCount = 0
		if decoder.offset+1 >= len(decoder.data) {
			return errors.New("JPEG marker not found")
		}
		marker := int(decoder.data[decoder.offset])<<8 | int(decoder.data[decoder.offset+1])
		if marker < 0xff00 {
			return errors.New("JPEG marker not found")
		}
		if marker >= 0xffd0 && marker <= 0xffd7 {
			decoder.offset += 2
		} else {
			if mcu < expected {
				return errors.New("incomplete JPEG scan")
			}
			break
		}
	}
	return nil
}

func vibrantInverse(block *[64]int32, quantization *[64]int32) [64]uint8 {
	const (
		cos1     = int32(4017)
		sin1     = int32(799)
		cos3     = int32(3406)
		sin3     = int32(2276)
		cos6     = int32(1567)
		sin6     = int32(3784)
		sqrt2    = int32(5793)
		sqrtHalf = int32(2896)
	)
	var values [64]int32
	for index := range 64 {
		values[index] = block[index] * quantization[index]
	}
	for row := 0; row < 64; row += 8 {
		if values[row+1] == 0 && values[row+2] == 0 && values[row+3] == 0 &&
			values[row+4] == 0 && values[row+5] == 0 && values[row+6] == 0 &&
			values[row+7] == 0 {
			value := (sqrt2*values[row] + 512) >> 10
			for index := range 8 {
				values[row+index] = value
			}
			continue
		}
		v0 := (sqrt2*values[row] + 128) >> 8
		v1 := (sqrt2*values[row+4] + 128) >> 8
		v2 := values[row+2]
		v3 := values[row+6]
		v4 := (sqrtHalf*(values[row+1]-values[row+7]) + 128) >> 8
		v7 := (sqrtHalf*(values[row+1]+values[row+7]) + 128) >> 8
		v5 := values[row+3] << 4
		v6 := values[row+5] << 4
		v0, v1 = (v0+v1+1)>>1, (v0-v1+1)>>1
		v2, v3 = (v2*cos6-v3*sin6+128)>>8, (v2*sin6+v3*cos6+128)>>8
		v4, v6 = (v4+v6+1)>>1, (v4-v6+1)>>1
		v5, v7 = (v7-v5+1)>>1, (v7+v5+1)>>1
		v0, v3 = (v0+v3+1)>>1, (v0-v3+1)>>1
		v1, v2 = (v1+v2+1)>>1, (v1-v2+1)>>1
		v4, v7 = (v4*cos3-v7*sin3+2048)>>12, (v4*sin3+v7*cos3+2048)>>12
		v5, v6 = (v5*cos1-v6*sin1+2048)>>12, (v5*sin1+v6*cos1+2048)>>12
		values[row] = v0 + v7
		values[row+7] = v0 - v7
		values[row+1] = v1 + v6
		values[row+6] = v1 - v6
		values[row+2] = v2 + v5
		values[row+5] = v2 - v5
		values[row+3] = v3 + v4
		values[row+4] = v3 - v4
	}
	for column := range 8 {
		if values[8+column] == 0 && values[16+column] == 0 &&
			values[24+column] == 0 && values[32+column] == 0 &&
			values[40+column] == 0 && values[48+column] == 0 &&
			values[56+column] == 0 {
			value := (sqrt2*values[column] + 8192) >> 14
			for row := range 8 {
				values[row*8+column] = value
			}
			continue
		}
		v0 := (sqrt2*values[column] + 2048) >> 12
		v1 := (sqrt2*values[32+column] + 2048) >> 12
		v2 := values[16+column]
		v3 := values[48+column]
		v4 := (sqrtHalf*(values[8+column]-values[56+column]) + 2048) >> 12
		v7 := (sqrtHalf*(values[8+column]+values[56+column]) + 2048) >> 12
		v5 := values[24+column]
		v6 := values[40+column]
		v0, v1 = (v0+v1+1)>>1, (v0-v1+1)>>1
		v2, v3 = (v2*cos6-v3*sin6+2048)>>12, (v2*sin6+v3*cos6+2048)>>12
		v4, v6 = (v4+v6+1)>>1, (v4-v6+1)>>1
		v5, v7 = (v7-v5+1)>>1, (v7+v5+1)>>1
		v0, v3 = (v0+v3+1)>>1, (v0-v3+1)>>1
		v1, v2 = (v1+v2+1)>>1, (v1-v2+1)>>1
		v4, v7 = (v4*cos3-v7*sin3+2048)>>12, (v4*sin3+v7*cos3+2048)>>12
		v5, v6 = (v5*cos1-v6*sin1+2048)>>12, (v5*sin1+v6*cos1+2048)>>12
		values[column] = v0 + v7
		values[56+column] = v0 - v7
		values[8+column] = v1 + v6
		values[48+column] = v1 - v6
		values[16+column] = v2 + v5
		values[40+column] = v2 - v5
		values[24+column] = v3 + v4
		values[32+column] = v3 - v4
	}
	var output [64]uint8
	for index := range 64 {
		value := int32(128) + ((values[index] + 8) >> 4)
		output[index] = uint8(max(int32(0), min(int32(255), value)))
	}
	return output
}

func vibrantComponentLines(component *vibrantJPEGComponent) [][]uint8 {
	width := component.blocksPerLine * 8
	lines := make([][]uint8, component.blocksPerColumn*8)
	for row := range component.blocksPerColumn {
		for index := range 8 {
			lines[row*8+index] = make([]uint8, width)
		}
		for column := range component.blocksPerLine {
			block := vibrantInverse(&component.blocks[row][column], component.quantization)
			for y := range 8 {
				copy(lines[row*8+y][column*8:column*8+8], block[y*8:y*8+8])
			}
		}
	}
	return lines
}

func (decoder *vibrantJPEGDecoder) pixels() (vibrantPixels, error) {
	frame := decoder.frame
	if err := decoder.requestMemory(uint64(frame.width) * uint64(frame.height) * 4); err != nil {
		return vibrantPixels{}, err
	}
	for _, component := range frame.components {
		rows := uint64(component.blocksPerColumn) * 8
		if err := decoder.requestMemory(rows * (uint64(component.blocksPerLine)*8 + 24)); err != nil {
			return vibrantPixels{}, err
		}
	}
	components := make([][][]uint8, 0, len(frame.order))
	for _, id := range frame.order {
		components = append(components, vibrantComponentLines(frame.components[id]))
	}
	if len(components) != 1 && len(components) != 3 {
		return vibrantPixels{}, errors.New("unsupported JPEG color mode")
	}
	data := make([]uint8, frame.width*frame.height*4)
	offset := 0
	for y := range frame.height {
		for x := range frame.width {
			if len(components) == 1 {
				value := components[0][y][x]
				data[offset], data[offset+1], data[offset+2] = value, value, value
			} else {
				yComponent := frame.components[frame.order[0]]
				cbComponent := frame.components[frame.order[1]]
				crComponent := frame.components[frame.order[2]]
				yValue := float64(components[0][y*yComponent.v/frame.maxV][x*yComponent.h/frame.maxH])
				cb := float64(components[1][y*cbComponent.v/frame.maxV][x*cbComponent.h/frame.maxH]) - 128
				cr := float64(components[2][y*crComponent.v/frame.maxV][x*crComponent.h/frame.maxH]) - 128
				data[offset] = vibrantColorByte(yValue + 1.402*cr)
				data[offset+1] = vibrantColorByte(yValue - 0.3441363*cb - 0.71413636*cr)
				data[offset+2] = vibrantColorByte(yValue + 1.772*cb)
			}
			data[offset+3] = 255
			offset += 4
		}
	}
	return resizeJimp(data, frame.width, frame.height), nil
}
