package server

import (
	"sync"
	"time"
)

const (
	guessLimit  = 5
	guessWindow = 15 * time.Minute
)

type guessKey struct {
	username string
	address  string
}

type guess struct {
	count int
	last  time.Time
}

// Guesses counts wrong passwords per username and client address in memory.
// A pair that failed guessLimit times is limited until guessWindow has passed
// since its last failure.
type Guesses struct {
	mutex  sync.Mutex
	failed map[guessKey]guess
	pruned time.Time
}

func NewGuesses() *Guesses { return &Guesses{failed: map[guessKey]guess{}} }

func (guesses *Guesses) IsLimited(username, address string) bool {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	held := guesses.failed[guessKey{username, address}]
	return held.count >= guessLimit && time.Since(held.last) < guessWindow
}

func (guesses *Guesses) Fail(username, address string) {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	now := time.Now()
	if now.Sub(guesses.pruned) >= guessWindow {
		for key, held := range guesses.failed {
			if now.Sub(held.last) >= guessWindow {
				delete(guesses.failed, key)
			}
		}
		guesses.pruned = now
	}
	key := guessKey{username, address}
	held := guesses.failed[key]
	if now.Sub(held.last) >= guessWindow {
		held.count = 0
	}
	guesses.failed[key] = guess{count: held.count + 1, last: now}
}

func (guesses *Guesses) Forget(username, address string) {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	delete(guesses.failed, guessKey{username, address})
}
