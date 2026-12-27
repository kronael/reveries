package presence

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestSomebodyIsThereForTheIdleTimeAfterARequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		presence := New(10 * time.Minute)
		arrivals := presence.Arrivals()
		if presence.Here() {
			t.Fatal("somebody is there before any request")
		}
		presence.Seen()
		if !presence.Here() || len(arrivals) != 1 {
			t.Fatalf("after a request: here %t, arrivals %d", presence.Here(), len(arrivals))
		}
		<-arrivals
		time.Sleep(9 * time.Minute)
		presence.Seen()
		if len(arrivals) != 0 {
			t.Fatal("a person who stayed arrived again")
		}
		time.Sleep(10*time.Minute - time.Second)
		if !presence.Here() {
			t.Fatal("gone before the idle time passed")
		}
		time.Sleep(time.Second)
		if presence.Here() {
			t.Fatal("still there after the idle time")
		}
		presence.Seen()
		if len(arrivals) != 1 {
			t.Fatal("no arrival after a pause")
		}
	})
}

func TestNoPresenceMeansAlwaysThere(t *testing.T) {
	var presence *Presence
	if !presence.Here() || presence.Arrivals() != nil {
		t.Fatal("a nil presence is not always there")
	}
}

// A loop that waits for While(tick) sleeps while nobody is there.
func TestNothingTicksWithNobodyThere(t *testing.T) {
	presence := New(time.Minute)
	tick := make(chan time.Time)
	if presence.While(tick) != nil {
		t.Fatal("a tick with nobody there")
	}
	presence.Seen()
	if presence.While(tick) == nil {
		t.Fatal("no tick with somebody there")
	}
}
