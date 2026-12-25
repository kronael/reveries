package main

import (
	_ "embed"
	"encoding/binary"
	"math"

	"github.com/kronael/reveries/go/internal/query"
)

// coverWeights is a ridge regression on 3,470 rated photos of the public AVA
// set: little-endian float32, one weight per embedding dimension, then the bias.
//
//go:embed cover_weights.f32
var coverWeights []byte

const coverVersion = "google/siglip-base-patch16-256@b078df89e446d623010d890864d4207fe6399f61"

func coverWeight(index int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(coverWeights[4*index:])))
}

func coverScore(embedding *query.Embedding) float64 {
	dimensions := len(coverWeights)/4 - 1
	if embedding == nil || embedding.Version != coverVersion || embedding.Revision != "" ||
		len(embedding.Vector.Data) != dimensions {
		return 0
	}
	score := coverWeight(dimensions)
	for index, value := range embedding.Vector.Data {
		score += value * coverWeight(index)
	}
	return score
}
