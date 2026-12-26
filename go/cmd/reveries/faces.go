package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/query"
	"github.com/kronael/reveries/go/internal/server"
)

const (
	faceSide = 320
	// A preview that shows the face at sharpSide is sharp enough on a phone,
	// and a smaller preview decodes much faster.
	sharpSide = 240
)

// faceDecodes holds the memory of cutting faces to two previews at a time.
var faceDecodes = make(chan struct{}, 2)

func faceName(id string, index int) string {
	return id + "." + strconv.Itoa(index)
}

func parseFaceName(name string) (id string, index int, ok bool) {
	id, number, found := strings.Cut(name, ".")
	index, err := strconv.Atoi(number)
	return id, index, found && err == nil && index >= 0
}

// handleFace serves one face of a photo, cut out of a preview, to whom may
// see that photo. A photo in Trash gives no face.
func (gallery *Gallery) handleFace(writer http.ResponseWriter, request *http.Request, name string) {
	id, index, ok := parseFaceName(name)
	generation := gallery.snapshot()
	if !ok || generation == nil {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	shown, err := gallery.visibility(request, generation, []string{id})
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not check access")
		return
	}
	entry := generation.byID[id]
	if !shown(id) || entry == nil || index >= len(entry.Faces()) {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	face := entry.Faces()[index]
	preview := facePreview(face, generation.metadata[entry].item)
	handle, info, err := server.OpenRegularFileInRoot(gallery.StorageDir, preview)
	if err != nil {
		writeError(writer, http.StatusNotFound, "File not found")
		return
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	tag := fmt.Sprintf("\"%x-%x-%g-%g-%g-%g\"", info.Size(), info.ModTime().UnixNano(),
		face.X, face.Y, face.Width, face.Height)
	writer.Header().Set("Cache-Control", gallery.cacheScope(request)+", no-cache")
	writer.Header().Set("ETag", tag)
	if request.Header.Get("If-None-Match") == tag {
		writer.WriteHeader(http.StatusNotModified)
		return
	}
	select {
	case faceDecodes <- struct{}{}:
		defer func() { <-faceDecodes }()
	case <-request.Context().Done():
		return
	}
	source, err := jpeg.Decode(handle)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not read the preview")
		return
	}
	var cut bytes.Buffer
	if err := jpeg.Encode(&cut, cutFace(source, face), &jpeg.Options{Quality: 80}); err != nil {
		writeError(writer, http.StatusInternalServerError, "Could not cut the face")
		return
	}
	writer.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(writer, request, "", time.Time{}, bytes.NewReader(cut.Bytes()))
}

// faceSquare is the square around a face in a picture of width by height:
// half as large again as the face, and inside the picture.
func faceSquare(face query.Face, width, height float64) image.Rectangle {
	side := min(1.5*max(face.Width*width, face.Height*height), width, height)
	left := max(0, min((face.X+face.Width/2)*width-side/2, width-side))
	top := max(0, min((face.Y+face.Height/2)*height-side/2, height-side))
	size := max(1, int(side))
	return image.Rect(int(left), int(top), int(left)+size, int(top)+size)
}

// facePreview is the smallest still preview that shows the face at sharpSide
// pixels, or else the largest.
func facePreview(face query.Face, item searchItem) string {
	chosen := ""
	for _, preview := range item.Previews {
		if !browseStill(preview) {
			continue
		}
		chosen = preview
		scale := min(1, float64(previewSize(preview))/max(1, item.Width))
		if faceSquare(face, item.Width*scale, item.Height*scale).Dx() >= sharpSide {
			break
		}
	}
	return chosen
}

// cutFace crops the face and shrinks it to at most faceSide by averaging.
func cutFace(source image.Image, face query.Face) *image.RGBA {
	bounds := source.Bounds()
	square := faceSquare(face, float64(bounds.Dx()), float64(bounds.Dy()))
	from := square.Dx()
	crop := image.NewRGBA(image.Rect(0, 0, from, from))
	draw.Draw(crop, crop.Bounds(), source, bounds.Min.Add(square.Min), draw.Src)
	side := min(from, faceSide)
	small := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			var sum [4]int
			area := image.Rect(x*from/side, y*from/side, (x+1)*from/side, (y+1)*from/side)
			for row := area.Min.Y; row < area.Max.Y; row++ {
				for at := crop.PixOffset(area.Min.X, row); at < crop.PixOffset(area.Max.X, row); at++ {
					sum[at%4] += int(crop.Pix[at])
				}
			}
			for channel := range sum {
				small.Pix[small.PixOffset(x, y)+channel] = uint8(sum[channel] / (area.Dx() * area.Dy()))
			}
		}
	}
	return small
}
