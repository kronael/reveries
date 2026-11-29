// Package slideshow chooses the transition between consecutive slideshow
// photos. It reads photo facts and returns plain plans; it serves no HTTP and
// reads no files.
package slideshow

// Plan is the transition that brings one photo onto the screen.
type Plan struct {
	From      string  `json:"from"`
	ID        string  `json:"id"`
	MS        int     `json:"ms"`
	Seed      uint32  `json:"seed"`
	Amount    float64 `json:"amount"`
	Direction int     `json:"direction"`
}

type effect struct {
	id       string
	ms       int
	strongMS int
}

type change int

const (
	changeNormal change = iota
	changeStrong
	changeSimilar
)

const policy = "slideshow/2"

var experimental = true

var effects = []effect{
	{"fade", 300, 300}, {"wipe", 450, 550}, {"zoom", 500, 600},
	{"aperture", 500, 600}, {"dip", 450, 550},
}

var weights = map[change][]uint32{changeNormal: {90, 4, 2, 2, 2}, changeStrong: {60, 12, 8, 12, 8}}

func seedOf(from, to string) uint32 {
	seed := uint32(2166136261)
	for _, text := range []string{policy, "\x00", from, "\x00", to} {
		for index := range len(text) {
			seed = (seed ^ uint32(text[index])) * 16777619
		}
	}
	return seed
}

func choose(from, to string, kind change) Plan {
	seed := seedOf(from, to)
	direction := 1
	if seed>>8&1 == 1 {
		direction = -1
	}
	plan := Plan{From: from, ID: "fade", MS: effects[0].ms, Seed: seed, Amount: 0.5, Direction: direction}
	if kind == changeSimilar {
		plan.MS = 160
		return plan
	}
	if kind == changeStrong {
		plan.Amount = 1
	}
	if !experimental {
		return plan
	}
	bucket := seed % 100
	for index, weight := range weights[kind] {
		if bucket < weight {
			plan.ID, plan.MS = effects[index].id, effects[index].ms
			if kind == changeStrong {
				plan.MS = effects[index].strongMS
			}
			return plan
		}
		bucket -= weight
	}
	return plan
}
