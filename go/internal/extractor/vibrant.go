package extractor

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"math"
	"os"
)

const maxVibrantPixels = 100_000_000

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
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return vibrantPixels{}, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxVibrantPixels {
		return vibrantPixels{}, fmt.Errorf("jpeg dimensions %dx%d exceed %d pixels", cfg.Width, cfg.Height, maxVibrantPixels)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return vibrantPixels{}, err
	}
	bounds := img.Bounds()
	dx, dy := bounds.Dx(), bounds.Dy()
	width := max(1, int(math.Floor(float64(dx)/5+0.5)))
	height := max(1, int(math.Floor(float64(dy)/5+0.5)))
	rgba := make([]uint8, width*height*4)
	rx := float64(dx) / float64(width)
	ry := float64(dy) / float64(height)
	for y := range height {
		fy0 := float64(y) * ry
		fy1 := float64(y+1) * ry
		iy0 := int(math.Floor(fy0))
		iy1 := min(dy, int(math.Ceil(fy1)))
		for x := range width {
			fx0 := float64(x) * rx
			fx1 := float64(x+1) * rx
			ix0 := int(math.Floor(fx0))
			ix1 := min(dx, int(math.Ceil(fx1)))
			var rSum, gSum, bSum, aSum, wSum float64
			for sy := iy0; sy < iy1; sy++ {
				wy := math.Min(float64(sy+1), fy1) - math.Max(float64(sy), fy0)
				for sx := ix0; sx < ix1; sx++ {
					wx := math.Min(float64(sx+1), fx1) - math.Max(float64(sx), fx0)
					w := wx * wy
					r, g, b, a := img.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					rSum += float64(r>>8) * w
					gSum += float64(g>>8) * w
					bSum += float64(b>>8) * w
					aSum += float64(a>>8) * w
					wSum += w
				}
			}
			offset := (y*width + x) * 4
			rgba[offset] = uint8(math.Round(rSum / wSum))
			rgba[offset+1] = uint8(math.Round(gSum / wSum))
			rgba[offset+2] = uint8(math.Round(bSum / wSum))
			rgba[offset+3] = uint8(math.Round(aSum / wSum))
		}
	}
	return vibrantPixels{data: rgba, width: width, height: height}, nil
}
