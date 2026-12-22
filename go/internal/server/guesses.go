package server

import (
	"crypto/sha256"
	"sync"
	"time"
)

const (
	guessLimit  = 5
	guessWindow = 15 * time.Minute
	guessPairs  = 4096
)

type guessKey struct {
	username [sha256.Size]byte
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
	now := time.Now()
	guesses.prune(now)
	key := guessKey{sha256.Sum256([]byte(username)), address}
	held := guesses.failed[key]
	return held.count >= guessLimit && now.Sub(held.last) < guessWindow
}

func (guesses *Guesses) Fail(username, address string) bool {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	now := time.Now()
	key := guessKey{sha256.Sum256([]byte(username)), address}
	held, exists := guesses.failed[key]
	if !exists && len(guesses.failed) >= guessPairs {
		return false
	}
	if now.Sub(held.last) >= guessWindow {
		held.count = 0
	}
	guesses.failed[key] = guess{count: held.count + 1, last: now}
	return true
}

func (guesses *Guesses) prune(now time.Time) {
	if now.Sub(guesses.pruned) >= guessWindow {
		for key, held := range guesses.failed {
			if now.Sub(held.last) >= guessWindow {
				delete(guesses.failed, key)
			}
		}
		guesses.pruned = now
	}
}

func (guesses *Guesses) Forget(username, address string) {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	delete(guesses.failed, guessKey{sha256.Sum256([]byte(username)), address})
}
