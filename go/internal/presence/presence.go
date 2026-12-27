// Package presence keeps the one fact regular work depends on: whether a
// signed-in person is there. Nothing touches a disk on a timer without one.
package presence

import (
	"sync"
	"time"
)

// Presence says whether a person asked for something within the idle time. A
// nil Presence is always there.
type Presence struct {
	mutex    sync.Mutex
	idle     time.Duration
	last     time.Time
	arrivals []chan struct{}
}

// New starts with nobody there.
func New(idle time.Duration) *Presence { return &Presence{idle: idle} }

// Seen records a request of a person and wakes the loops if nobody was there.
func (presence *Presence) Seen() {
	presence.mutex.Lock()
	defer presence.mutex.Unlock()
	if !presence.here() {
		for _, arrival := range presence.arrivals {
			select {
			case arrival <- struct{}{}:
			default:
			}
		}
	}
	presence.last = time.Now()
}

// Here says whether somebody is there.
func (presence *Presence) Here() bool {
	if presence == nil {
		return true
	}
	presence.mutex.Lock()
	defer presence.mutex.Unlock()
	return presence.here()
}

func (presence *Presence) here() bool {
	return !presence.last.IsZero() && time.Since(presence.last) < presence.idle
}

// While is tick while somebody is there and nil, which never delivers, with
// nobody there: a loop then waits for an arrival.
func (presence *Presence) While(tick <-chan time.Time) <-chan time.Time {
	if presence.Here() {
		return tick
	}
	return nil
}

// Arrivals returns a new channel that gets a value when somebody comes after
// nobody was there. Each waiting loop takes its own.
func (presence *Presence) Arrivals() <-chan struct{} {
	if presence == nil {
		return nil
	}
	presence.mutex.Lock()
	defer presence.mutex.Unlock()
	arrival := make(chan struct{}, 1)
	presence.arrivals = append(presence.arrivals, arrival)
	return arrival
}
