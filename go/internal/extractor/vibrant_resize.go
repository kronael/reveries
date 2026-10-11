// JavaScript Image Resizer (c) 2012 - Grant Galitz.
// Released to public domain 29 July 2013:
// https://github.com/grantgalitz/JS-Image-Resizer/issues/4
// Included through Jimp; see vibrant_LICENSE.md and the root NOTICE.
package extractor

import "math"

type vibrantPixels struct {
	data          []uint8
	width, height int
}

func resizeJimp(source []uint8, width, height int) vibrantPixels {
	targetWidth := int(math.Floor(float64(width)/5 + 0.5))
	targetHeight := int(math.Floor(float64(height)/5 + 0.5))
	widthBuffer := resizeJimpWidth(source, width, height, targetWidth)
	return vibrantPixels{
		data:   resizeJimpHeight(widthBuffer, targetWidth, height, targetHeight),
		width:  targetWidth,
		height: targetHeight,
	}
}

func resizeJimpWidth(source []uint8, width, height, targetWidth int) []float32 {
	const channels = 4
	ratio := float64(width) / float64(targetWidth)
	targetStride := targetWidth * channels
	sourceStride := width * channels
	result := make([]float32, targetStride*height)
	work := make([]float32, height*channels)
	opaque := make([]float64, height)
	actualPosition := 0
	currentPosition := float64(0)
	outputOffset := 0
	for outputOffset < targetStride {
		clear(work)
		clear(opaque)
		weight := ratio
		for {
			amountToNext := 1 + float64(actualPosition) - currentPosition
			multiplier := math.Min(weight, amountToNext)
			line := 0
			for pixelOffset := actualPosition; line < height*channels; {
				red := source[pixelOffset]
				pixelOffset++
				green := source[pixelOffset]
				pixelOffset++
				blue := source[pixelOffset]
				pixelOffset++
				alpha := source[pixelOffset]
				pixelOffset += sourceStride - channels + 1
				if alpha != 0 {
					work[line] = float32(float64(work[line]) + float64(red)*multiplier)
					work[line+1] = float32(float64(work[line+1]) + float64(green)*multiplier)
					work[line+2] = float32(float64(work[line+2]) + float64(blue)*multiplier)
					opaque[line/channels] += multiplier
				}
				work[line+3] = float32(float64(work[line+3]) + float64(alpha)*multiplier)
				line += channels
			}
			if weight >= amountToNext {
				actualPosition += channels
				currentPosition = float64(actualPosition)
				weight -= amountToNext
			} else {
				currentPosition += weight
				break
			}
			if weight <= 0 || actualPosition >= sourceStride {
				break
			}
		}
		for line, pixelOffset := 0, outputOffset; line < height*channels; {
			colorWeight := opaque[line/channels]
			multiplier := float64(0)
			if colorWeight != 0 {
				multiplier = 1 / colorWeight
			}
			result[pixelOffset] = float32(float64(work[line]) * multiplier)
			line++
			pixelOffset++
			result[pixelOffset] = float32(float64(work[line]) * multiplier)
			line++
			pixelOffset++
			result[pixelOffset] = float32(float64(work[line]) * multiplier)
			line++
			pixelOffset++
			result[pixelOffset] = float32(float64(work[line]) / ratio)
			line++
			pixelOffset += targetStride - channels + 1
		}
		outputOffset += channels
	}
	return result
}

func resizeJimpHeight(source []float32, width, height, targetHeight int) []uint8 {
	const channels = 4
	stride := width * channels
	ratio := float64(height) / float64(targetHeight)
	result := make([]uint8, stride*targetHeight)
	work := make([]float32, stride)
	opaque := make([]float64, width)
	actualPosition := 0
	currentPosition := float64(0)
	outputOffset := 0
	for outputOffset < len(result) {
		clear(work)
		clear(opaque)
		weight := ratio
		for {
			amountToNext := 1 + float64(actualPosition) - currentPosition
			multiplier := math.Min(weight, amountToNext)
			caret := actualPosition
			for pixelOffset := 0; pixelOffset < stride; pixelOffset += channels {
				red := source[caret]
				green := source[caret+1]
				blue := source[caret+2]
				alpha := source[caret+3]
				caret += channels
				if alpha != 0 {
					work[pixelOffset] = float32(float64(work[pixelOffset]) + float64(red)*multiplier)
					work[pixelOffset+1] = float32(float64(work[pixelOffset+1]) + float64(green)*multiplier)
					work[pixelOffset+2] = float32(float64(work[pixelOffset+2]) + float64(blue)*multiplier)
					opaque[pixelOffset/channels] += multiplier
				}
				work[pixelOffset+3] = float32(float64(work[pixelOffset+3]) + float64(alpha)*multiplier)
			}
			if weight >= amountToNext {
				actualPosition = caret
				currentPosition = float64(actualPosition)
				weight -= amountToNext
			} else {
				currentPosition += weight
				break
			}
			if weight <= 0 || actualPosition >= len(source) {
				break
			}
		}
		for pixelOffset := 0; pixelOffset < stride; pixelOffset += channels {
			colorWeight := opaque[pixelOffset/channels]
			multiplier := float64(0)
			if colorWeight != 0 {
				multiplier = 1 / colorWeight
			}
			result[outputOffset] = jsRoundByte(float64(work[pixelOffset]) * multiplier)
			outputOffset++
			result[outputOffset] = jsRoundByte(float64(work[pixelOffset+1]) * multiplier)
			outputOffset++
			result[outputOffset] = jsRoundByte(float64(work[pixelOffset+2]) * multiplier)
			outputOffset++
			result[outputOffset] = jsRoundByte(float64(work[pixelOffset+3]) / ratio)
			outputOffset++
		}
	}
	return result
}

func jsRoundByte(value float64) uint8 {
	return uint8(math.Floor(value + 0.5))
}
