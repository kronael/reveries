// Copyright (c) 2015 Jari Zwarts and AKFish.
// MIT license; see vibrant_LICENSE.md and the root NOTICE.
package extractor

import "math"

func vibrantGenerate(swatches []*vibrantSwatch) vibrantPalette {
	maxPopulation := uint32(0)
	for _, swatch := range swatches {
		maxPopulation = max(maxPopulation, swatch.Population)
	}
	palette := vibrantPalette{}
	palette.Vibrant = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.5, 0.3, 0.7, 1, 0.35, 1,
	)
	palette.LightVibrant = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.74, 0.55, 1, 1, 0.35, 1,
	)
	palette.DarkVibrant = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.26, 0, 0.45, 1, 0.35, 1,
	)
	palette.Muted = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.5, 0.3, 0.7, 0.3, 0, 0.4,
	)
	palette.LightMuted = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.74, 0.55, 1, 0.3, 0, 0.4,
	)
	palette.DarkMuted = findVibrantVariation(
		&palette, swatches, maxPopulation, 0.26, 0, 0.45, 0.3, 0, 0.4,
	)
	fillVibrantPalette(&palette)
	return palette
}

func findVibrantVariation(
	palette *vibrantPalette,
	swatches []*vibrantSwatch,
	maxPopulation uint32,
	targetLightness, minLightness, maxLightness float64,
	targetSaturation, minSaturation, maxSaturation float64,
) *vibrantSwatch {
	var selected *vibrantSwatch
	maxValue := float64(0)
	for _, swatch := range swatches {
		hsl := vibrantRGBToHSL(swatch.RGB)
		if hsl[1] < minSaturation || hsl[1] > maxSaturation ||
			hsl[2] < minLightness || hsl[2] > maxLightness ||
			vibrantSelected(palette, swatch) {
			continue
		}
		value := ((1-math.Abs(hsl[1]-targetSaturation))*3 +
			(1-math.Abs(hsl[2]-targetLightness))*6.5 +
			(float64(swatch.Population)/float64(maxPopulation))*0.5) / 10
		if selected == nil || value > maxValue {
			selected = swatch
			maxValue = value
		}
	}
	return selected
}

func vibrantSelected(palette *vibrantPalette, swatch *vibrantSwatch) bool {
	return palette.Vibrant == swatch || palette.LightVibrant == swatch ||
		palette.DarkVibrant == swatch || palette.Muted == swatch ||
		palette.LightMuted == swatch || palette.DarkMuted == swatch
}

func fillVibrantPalette(palette *vibrantPalette) {
	if palette.Vibrant == nil && palette.DarkVibrant == nil &&
		palette.LightVibrant == nil {
		if palette.DarkMuted != nil {
			palette.DarkVibrant = vibrantAtLightness(palette.DarkMuted, 0.26)
		}
		if palette.LightMuted != nil {
			palette.DarkVibrant = vibrantAtLightness(palette.LightMuted, 0.26)
		}
	}
	if palette.Vibrant == nil && palette.DarkVibrant != nil {
		palette.Vibrant = vibrantAtLightness(palette.DarkVibrant, 0.5)
	} else if palette.Vibrant == nil && palette.LightVibrant != nil {
		palette.Vibrant = vibrantAtLightness(palette.LightVibrant, 0.5)
	}
	if palette.DarkVibrant == nil && palette.Vibrant != nil {
		palette.DarkVibrant = vibrantAtLightness(palette.Vibrant, 0.26)
	}
	if palette.LightVibrant == nil && palette.Vibrant != nil {
		palette.LightVibrant = vibrantAtLightness(palette.Vibrant, 0.74)
	}
	if palette.Muted == nil && palette.Vibrant != nil {
		palette.Muted = vibrantAtLightness(palette.Vibrant, 0.3)
	}
	if palette.DarkMuted == nil && palette.DarkVibrant != nil {
		palette.DarkMuted = vibrantAtLightness(palette.DarkVibrant, 0.3)
	}
	if palette.LightMuted == nil && palette.LightVibrant != nil {
		palette.LightMuted = vibrantAtLightness(palette.LightVibrant, 0.3)
	}
}

func vibrantAtLightness(source *vibrantSwatch, lightness float64) *vibrantSwatch {
	hsl := vibrantRGBToHSL(source.RGB)
	hsl[2] = lightness
	rgb := vibrantHSLToRGB(hsl)
	return &vibrantSwatch{RGB: []float64{rgb[0], rgb[1], rgb[2]}}
}

func vibrantRGBToHSL(rgb []float64) [3]float64 {
	red := rgb[0] / 255
	green := rgb[1] / 255
	blue := rgb[2] / 255
	maximum := math.Max(red, math.Max(green, blue))
	minimum := math.Min(red, math.Min(green, blue))
	lightness := (maximum + minimum) / 2
	if maximum == minimum {
		return [3]float64{0, 0, lightness}
	}
	delta := maximum - minimum
	saturation := delta / (maximum + minimum)
	if lightness > 0.5 {
		saturation = delta / (2 - maximum - minimum)
	}
	hue := float64(0)
	switch maximum {
	case red:
		hue = (green - blue) / delta
		if green < blue {
			hue += 6
		}
	case green:
		hue = (blue-red)/delta + 2
	default:
		hue = (red-green)/delta + 4
	}
	return [3]float64{hue / 6, saturation, lightness}
}

func vibrantHSLToRGB(hsl [3]float64) [3]float64 {
	hue, saturation, lightness := hsl[0], hsl[1], hsl[2]
	if saturation == 0 {
		value := lightness * 255
		return [3]float64{value, value, value}
	}
	q := lightness + saturation - lightness*saturation
	if lightness < 0.5 {
		q = lightness * (1 + saturation)
	}
	p := 2*lightness - q
	return [3]float64{
		vibrantHueToRGB(p, q, hue+1.0/3) * 255,
		vibrantHueToRGB(p, q, hue) * 255,
		vibrantHueToRGB(p, q, hue-1.0/3) * 255,
	}
}

func vibrantHueToRGB(p, q, value float64) float64 {
	if value < 0 {
		value++
	}
	if value > 1 {
		value--
	}
	if value < 1.0/6 {
		return p + (q-p)*6*value
	}
	if value < 1.0/2 {
		return q
	}
	if value < 2.0/3 {
		return p + (q-p)*(2.0/3-value)*6
	}
	return p
}
