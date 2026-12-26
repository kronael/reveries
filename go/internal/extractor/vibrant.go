package extractor

import (
	"bytes"
	"image/jpeg"
	"os"
)

type vibrantPixels struct {
	data          []uint8
	width, height int
}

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

func decodeVibrantJPEG(data []byte) (vibrantPixels, error) {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return vibrantPixels{}, err
	}
	bounds := img.Bounds()
	width := max(1, (bounds.Dx()+2)/5)
	height := max(1, (bounds.Dy()+2)/5)
	rgba := make([]uint8, width*height*4)
	for y := range height {
		sy := bounds.Min.Y + min(bounds.Dy()-1, y*5+bounds.Dy()/(height*2))
		for x := range width {
			sx := bounds.Min.X + min(bounds.Dx()-1, x*5+bounds.Dx()/(width*2))
			r, g, b, a := img.At(sx, sy).RGBA()
			offset := (y*width + x) * 4
			rgba[offset] = uint8(r >> 8)
			rgba[offset+1] = uint8(g >> 8)
			rgba[offset+2] = uint8(b >> 8)
			rgba[offset+3] = uint8(a >> 8)
		}
	}
	return vibrantPixels{data: rgba, width: width, height: height}, nil
}
