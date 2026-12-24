package server

import (
	"crypto/sha256"
	"net/netip"
	"sync"
	"time"
)

const (
	guessLimit  = 5
	clientLimit = 100
	guessWindow = 15 * time.Minute
	guessPairs  = 4096
)

type guessKey struct {
	username [sha256.Size]byte
	address  string
}

// keyOf counts an IPv6 client by its /64 network, which one client owns whole.
func keyOf(username, address string) guessKey {
	if ip, err := netip.ParseAddr(address); err == nil && ip.Is6() && !ip.Is4In6() {
		network, _ := ip.Prefix(64)
		address = network.String()
	}
	return guessKey{sha256.Sum256([]byte(username)), address}
}

type guess struct {
	count int
	last  time.Time
}

// Guesses counts wrong passwords per username and client address in memory.
// A pair that failed guessLimit times is limited until guessWindow has passed
// since its last failure. An address that failed clientLimit times over all
// usernames is limited in the same way.
type Guesses struct {
	mutex  sync.Mutex
	failed map[guessKey]guess
	pruned time.Time
}

func NewGuesses() *Guesses { return &Guesses{failed: map[guessKey]guess{}} }

// Allow reserves an attempt before password verification.
func (guesses *Guesses) Allow(username, address string) bool {
	guesses.mutex.Lock()
	defer guesses.mutex.Unlock()
	now := time.Now()
	guesses.prune(now)
	pair, client := keyOf(username, address), keyOf("", address)
	if guesses.count(pair, now) >= guessLimit || guesses.count(client, now) >= clientLimit {
		return false
	}
	for _, key := range []guessKey{pair, client} {
		if _, exists := guesses.failed[key]; !exists && len(guesses.failed) >= guessPairs {
			guesses.dropOldest()
		}
		guesses.failed[key] = guess{count: guesses.count(key, now) + 1, last: now}
	}
	return true
}

func (guesses *Guesses) count(key guessKey, now time.Time) int {
	held := guesses.failed[key]
	if now.Sub(held.last) >= guessWindow {
		return 0
	}
	return held.count
}

// dropOldest makes room, so that a flood of names cannot refuse the family.
func (guesses *Guesses) dropOldest() {
	var oldest guessKey
	var last time.Time
	for key, held := range guesses.failed {
		if last.IsZero() || held.last.Before(last) {
			oldest, last = key, held.last
		}
	}
	delete(guesses.failed, oldest)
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
	delete(guesses.failed, keyOf(username, address))
	client := keyOf("", address)
	if held := guesses.failed[client]; held.count > 1 {
		held.count--
		guesses.failed[client] = held
	} else {
		delete(guesses.failed, client)
	}
}
