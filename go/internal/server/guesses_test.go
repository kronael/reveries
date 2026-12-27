package server

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func failTimes(guesses *Guesses, count int) {
	for range count {
		guesses.Allow("alice", "10.0.0.5")
	}
}

func TestFiveFailuresLimitOnePairForTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		guesses := NewGuesses()
		failTimes(guesses, guessLimit-1)
		if !guesses.Allow("alice", "10.0.0.5") {
			t.Fatal("four failures limit the pair")
		}
		if guesses.Allow("alice", "10.0.0.5") {
			t.Fatal("five failures do not limit the pair")
		}
		if !guesses.Allow("alice", "10.0.0.6") || !guesses.Allow("bob", "10.0.0.5") {
			t.Error("another address or user is limited")
		}
		time.Sleep(guessWindow)
		if !guesses.Allow("alice", "10.0.0.5") {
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
		if got := guesses.failed[guessKey{sha256.Sum256([]byte("alice")), "10.0.0.5"}].count; got != 1 {
			t.Errorf("count = %d, want 1", got)
		}
		if len(guesses.failed) != 2 {
			t.Errorf("%d entries held, want the pair and its address", len(guesses.failed))
		}
	})
}

func TestAFloodOfNamesDoesNotRefuseTheFamily(t *testing.T) {
	guesses := NewGuesses()
	for i := range guessPairs + 10 {
		guesses.Allow(strconv.Itoa(i), fmt.Sprintf("10.0.%d.%d", i/200, i%200))
	}
	if !guesses.Allow("alice", "10.0.0.9") {
		t.Fatal("a full table refused a new pair")
	}
	if len(guesses.failed) != guessPairs {
		t.Fatal("guess table grew past its capacity")
	}
}

func TestGuessesCountAnIPv6NetworkOnce(t *testing.T) {
	guesses := NewGuesses()
	for i := range guessLimit {
		guesses.Allow("alice", fmt.Sprintf("2001:db8:1:2::%d", i))
	}
	if guesses.Allow("alice", "2001:db8:1:2:ffff::1") || !guesses.Allow("alice", "2001:db8:1:3::1") {
		t.Error("the limit does not follow the /64 network")
	}
}

func TestForgetFreesThePairAtOnce(t *testing.T) {
	guesses := NewGuesses()
	failTimes(guesses, guessLimit)
	guesses.Forget("alice", "10.0.0.5")
	if !guesses.Allow("alice", "10.0.0.5") {
		t.Error("the pair is limited after Forget")
	}
}

func TestOneAddressCannotFloodAwayItsOwnFailures(t *testing.T) {
	guesses := NewGuesses()
	failTimes(guesses, guessLimit)
	for i := range guessPairs + 10 {
		guesses.Allow(strconv.Itoa(i), "10.0.0.5")
	}
	if guesses.Allow("alice", "10.0.0.5") || !guesses.Allow("alice", "10.0.0.9") {
		t.Error("the flood freed its address or blocked another one")
	}
}

func TestManyGoodSignInsNeverLimitAnAddress(t *testing.T) {
	guesses := NewGuesses()
	for range clientLimit * 3 {
		if !guesses.Allow("alice", "10.0.0.5") {
			t.Fatal("a correct password was limited")
		}
		guesses.Forget("alice", "10.0.0.5")
	}
	if len(guesses.failed) != 0 {
		t.Errorf("%d entries stay", len(guesses.failed))
	}
}

func TestRefusalsAreLoggedOnceAMinuteWithTheirCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logged := &takenLog{}
		logger := log.New(logged, "", 0)
		guesses := NewGuesses()
		lines := func() string {
			synctest.Wait()
			return logged.take()
		}
		for range 50 {
			guesses.Report(logger, "203.0.113.5", `refused ip "203.0.113.5"`)
		}
		if got := lines(); got != "refused ip \"203.0.113.5\"\n" {
			t.Fatalf("at once = %q", got)
		}
		time.Sleep(time.Minute)
		if got := lines(); got != "refused ip \"203.0.113.5\" (49 more in the last minute)\n" {
			t.Fatalf("after a minute = %q", got)
		}
		guesses.Report(logger, "203.0.113.5", `refused ip "203.0.113.5"`)
		if got := lines(); got != "" {
			t.Fatalf("within the next minute = %q", got)
		}
		time.Sleep(3 * time.Minute)
		if got := lines(); got != "refused ip \"203.0.113.5\" (1 more in the last minute)\n" {
			t.Fatalf("count = %q", got)
		}
		for number := range 1000 {
			guesses.Report(logger, fmt.Sprint(number), fmt.Sprintf("refused %d", number))
		}
		if got := strings.Count(lines(), "\n"); got != reportAddresses {
			t.Fatalf("%d lines for 1000 addresses", got)
		}
		time.Sleep(time.Minute)
		if got := lines(); got != "refused 999 (900 more in the last minute)\n" {
			t.Fatalf("others = %q", got)
		}
		time.Sleep(time.Hour)
	})
}

// takenLog is a log the test reads while a timer may write it.
type takenLog struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (logged *takenLog) Write(line []byte) (int, error) {
	logged.mutex.Lock()
	defer logged.mutex.Unlock()
	return logged.buffer.Write(line)
}

func (logged *takenLog) take() string {
	logged.mutex.Lock()
	defer logged.mutex.Unlock()
	defer logged.buffer.Reset()
	return logged.buffer.String()
}
