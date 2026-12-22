package server

import (
	"crypto/sha256"
	"strconv"
	"testing"
	"testing/synctest"
	"time"
)

func failTimes(guesses *Guesses, count int) {
	for range count {
		guesses.Fail("alice", "10.0.0.5")
	}
}

func TestFiveFailuresLimitOnePairForTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		guesses := NewGuesses()
		failTimes(guesses, guessLimit-1)
		if guesses.IsLimited("alice", "10.0.0.5") {
			t.Fatal("four failures limit the pair")
		}
		failTimes(guesses, 1)
		if !guesses.IsLimited("alice", "10.0.0.5") {
			t.Fatal("five failures do not limit the pair")
		}
		if guesses.IsLimited("alice", "10.0.0.6") || guesses.IsLimited("bob", "10.0.0.5") {
			t.Error("another address or user is limited")
		}
		time.Sleep(guessWindow)
		if guesses.IsLimited("alice", "10.0.0.5") {
			t.Error("the pair is limited after the window")
		}
	})
}

func TestAFailureAfterTheWindowStartsTheCountAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		guesses := NewGuesses()
		failTimes(guesses, guessLimit)
		time.Sleep(guessWindow)
		failTimes(guesses, 1)
		if guesses.IsLimited("alice", "10.0.0.5") {
			t.Error("the count did not restart")
		}
		if got := guesses.failed[guessKey{sha256.Sum256([]byte("alice")), "10.0.0.5"}].count; got != 1 {
			t.Errorf("count = %d, want 1", got)
		}
		if len(guesses.failed) != 1 {
			t.Errorf("%d pairs held, want 1", len(guesses.failed))
		}
	})
}

func TestGuessTableRefusesNewPairsUntilThereIsRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		guesses := NewGuesses()
		for i := range guessPairs {
			guesses.Fail(strconv.Itoa(i), "10.0.0.5")
		}
		if guesses.Fail("alice", "10.0.0.5") {
			t.Fatal("the full table recorded a new pair")
		}
		if len(guesses.failed) != guessPairs {
			t.Fatal("guess table grew past its capacity")
		}
		time.Sleep(guessWindow)
		if guesses.IsLimited("alice", "10.0.0.5") || !guesses.Fail("alice", "10.0.0.5") {
			t.Fatal("the table refused a new pair after expiration")
		}
	})
}

func TestForgetFreesThePairAtOnce(t *testing.T) {
	guesses := NewGuesses()
	failTimes(guesses, guessLimit)
	guesses.Forget("alice", "10.0.0.5")
	if guesses.IsLimited("alice", "10.0.0.5") {
		t.Error("the pair is limited after Forget")
	}
}
