package extractor

import (
	"os"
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
	RGB        []float64 `json:"rgb"`
	Population uint32    `json:"population"`
}

func extractVibrantPalette(filename string) (vibrantPalette, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return vibrantPalette{}, err
	}
	pixels, err := decodeVibrantJPEG(data)
	if err != nil {
		return vibrantPalette{}, err
	}
	return generateVibrantPalette(pixels), nil
}
