package extractor

import (
	"errors"
	"image/jpeg"
	"os"

	nativevibrant "github.com/rainbow-me/vibrant"
)

type vibrantPalette struct {
	Vibrant      *vibrantSwatch `json:"Vibrant"`
	LightVibrant *vibrantSwatch `json:"LightVibrant"`
	DarkVibrant  *vibrantSwatch `json:"DarkVibrant"`
	Muted        *vibrantSwatch `json:"Muted"`
	LightMuted   *vibrantSwatch `json:"LightMuted"`
	DarkMuted    *vibrantSwatch `json:"DarkMuted"`
}

type vibrantSwatch struct {
	RGB        []uint32 `json:"rgb"`
	Population uint32   `json:"population"`
}

func extractVibrantPalette(filename string) (vibrantPalette, error) {
	handle, err := os.Open(filename)
	if err != nil {
		return vibrantPalette{}, err
	}
	image, decodeErr := jpeg.Decode(handle)
	if err := errors.Join(decodeErr, handle.Close()); err != nil {
		return vibrantPalette{}, err
	}
	palette := nativevibrant.NewPaletteBuilder(image).
		ClearTargets().
		AddTarget(nativevibrant.Vibrant).
		AddTarget(nativevibrant.LightVibrant).
		AddTarget(nativevibrant.DarkVibrant).
		AddTarget(nativevibrant.Muted).
		AddTarget(nativevibrant.LightMuted).
		AddTarget(nativevibrant.DarkMuted).
		Generate()
	swatches := map[string]*nativevibrant.Swatch{
		"Vibrant":      palette.VibrantSwatch(),
		"LightVibrant": palette.LightVibrantSwatch(),
		"DarkVibrant":  palette.DarkVibrantSwatch(),
		"Muted":        palette.MutedSwatch(),
		"LightMuted":   palette.LightMutedSwatch(),
		"DarkMuted":    palette.DarkMutedSwatch(),
	}
	fillMissingVibrantSwatches(swatches)
	return vibrantPalette{
		Vibrant:      encodeVibrantSwatch(swatches["Vibrant"]),
		LightVibrant: encodeVibrantSwatch(swatches["LightVibrant"]),
		DarkVibrant:  encodeVibrantSwatch(swatches["DarkVibrant"]),
		Muted:        encodeVibrantSwatch(swatches["Muted"]),
		LightMuted:   encodeVibrantSwatch(swatches["LightMuted"]),
		DarkMuted:    encodeVibrantSwatch(swatches["DarkMuted"]),
	}, nil
}

func encodeVibrantSwatch(swatch *nativevibrant.Swatch) *vibrantSwatch {
	if swatch == nil {
		return nil
	}
	red, green, blue, _ := swatch.Color().RGBA()
	return &vibrantSwatch{
		RGB: []uint32{red >> 8, green >> 8, blue >> 8}, Population: swatch.Population(),
	}
}

func fillMissingVibrantSwatches(swatches map[string]*nativevibrant.Swatch) {
	// node-vibrant 3.1.6 fills empty categories from a neighboring semantic swatch.
	if swatches["Vibrant"] == nil && swatches["DarkVibrant"] == nil && swatches["LightVibrant"] == nil {
		if swatches["DarkMuted"] != nil {
			swatches["DarkVibrant"] = vibrantSwatchAtLightness(swatches["DarkMuted"], 0.26)
		}
		if swatches["LightMuted"] != nil {
			swatches["DarkVibrant"] = vibrantSwatchAtLightness(swatches["LightMuted"], 0.26)
		}
	}
	if swatches["Vibrant"] == nil && swatches["DarkVibrant"] != nil {
		swatches["Vibrant"] = vibrantSwatchAtLightness(swatches["DarkVibrant"], 0.5)
	} else if swatches["Vibrant"] == nil && swatches["LightVibrant"] != nil {
		swatches["Vibrant"] = vibrantSwatchAtLightness(swatches["LightVibrant"], 0.5)
	}
	if swatches["DarkVibrant"] == nil && swatches["Vibrant"] != nil {
		swatches["DarkVibrant"] = vibrantSwatchAtLightness(swatches["Vibrant"], 0.26)
	}
	if swatches["LightVibrant"] == nil && swatches["Vibrant"] != nil {
		swatches["LightVibrant"] = vibrantSwatchAtLightness(swatches["Vibrant"], 0.74)
	}
	if swatches["Muted"] == nil && swatches["Vibrant"] != nil {
		swatches["Muted"] = vibrantSwatchAtLightness(swatches["Vibrant"], 0.3)
	}
	if swatches["DarkMuted"] == nil && swatches["DarkVibrant"] != nil {
		swatches["DarkMuted"] = vibrantSwatchAtLightness(swatches["DarkVibrant"], 0.3)
	}
	if swatches["LightMuted"] == nil && swatches["LightVibrant"] != nil {
		swatches["LightMuted"] = vibrantSwatchAtLightness(swatches["LightVibrant"], 0.3)
	}
}

func vibrantSwatchAtLightness(source *nativevibrant.Swatch, lightness float64) *nativevibrant.Swatch {
	hsl := source.HSL()
	hsl.L = lightness
	return nativevibrant.NewSwatch(hsl, 0)
}
