package common

import (
	"math"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func TestSemVerPreservesJavaScriptCoercion(t *testing.T) {
	t.Parallel()

	version := NewSemVer("0x10.0b10.0o10")
	if version.Major != 16 || version.Minor != 2 || version.Patch != 8 {
		t.Fatalf("unexpected coerced version: %#v", version)
	}
	if version.String() != "16.2.8" {
		t.Fatalf("unexpected version string: %q", version.String())
	}

	invalid := NewSemVer("invalid.2")
	if !math.IsNaN(invalid.Major) || invalid.String() != "NaN.2" {
		t.Fatalf("invalid major did not propagate: %#v", invalid)
	}
}

func TestSemVerPreservesPartialVersionOrdering(t *testing.T) {
	t.Parallel()

	short := NewSemVer("1")
	long := NewSemVer("1.0")
	if !short.GreaterThan(long) || long.GreaterThan(short) {
		t.Fatal("partial version ordering lost its depth behavior")
	}
	if !short.GreaterThanOrEqual(long) || !long.GreaterThanOrEqual(short) {
		t.Fatal("partial version equality lost its symmetric wildcard behavior")
	}
}

func TestToFixedRoundsHalfAwayFromZero(t *testing.T) {
	tests := []struct {
		value  float64
		digits int
		want   string
	}{
		{value: 0, digits: 7, want: "0.0000000"},
		{value: 0.5, digits: 0, want: "1"},
		{value: -0.5, digits: 0, want: "-1"},
		{value: -0.4, digits: 0, want: "-0"},
		{value: 0.75, digits: 1, want: "0.8"},
		{value: 0.85, digits: 1, want: "0.8"},
		{value: 1.005, digits: 2, want: "1.00"},
		{value: 2.675, digits: 2, want: "2.67"},
		{value: 48.1234567891, digits: 7, want: "48.1234568"},
		{value: -11.5, digits: 7, want: "-11.5000000"},
		// A negative value keeps its sign even when it rounds to zero.
		{value: -4e-8, digits: 7, want: "-0.0000000"},
		{value: 1e-7, digits: 7, want: "0.0000001"},
		{value: 123456.789, digits: 2, want: "123456.79"},
	}

	for _, test := range tests {
		if got := ToFixed(test.value, test.digits); got != test.want {
			t.Errorf("ToFixed(%v, %d) = %q, want %q",
				test.value, test.digits, got, test.want)
		}
	}

	if got := ToFixed(math.NaN(), 7); got != "NaN" {
		t.Errorf("ToFixed(NaN) = %q", got)
	}
	if got := ToFixed(math.Inf(1), 2); got != "Infinity" {
		t.Errorf("ToFixed(Inf) = %q", got)
	}
}

func TestProcessManagerStopsEveryChild(t *testing.T) {
	manager := &ProcessManager{}
	if manager.IsStopped() {
		t.Error("a fresh manager reports itself stopped")
	}

	children := make([]*exec.Cmd, 2)
	for index := range children {
		cmd := exec.Command("sh", "-c", "sleep 30")
		if err := cmd.Start(); err != nil {
			t.Fatalf("start child: %v", err)
		}
		children[index] = cmd
		manager.AddProcess(cmd, 300*time.Millisecond)
	}

	codes := manager.KillAll(syscall.SIGINT)
	if len(codes) != 2 {
		t.Errorf("codes = %v, want one per child", codes)
	}
	if !manager.IsStopped() {
		t.Error("the manager does not report itself stopped")
	}
}

func TestProcessManagerWithoutChildren(t *testing.T) {
	manager := &ProcessManager{}
	if codes := manager.KillAll(syscall.SIGINT); len(codes) != 0 {
		t.Errorf("codes = %v, want none", codes)
	}
	// The manager counts as stopped even when it held no children.
	if !manager.IsStopped() {
		t.Error("the manager does not report itself stopped")
	}
}

func TestProcessManagerForgetsExitedChildren(t *testing.T) {
	manager := &ProcessManager{}
	cmd := exec.Command("sh", "-c", "exit 3")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	process := manager.AddProcess(cmd, 300*time.Millisecond)

	deadline := time.Now().Add(5 * time.Second)
	for !process.Stopped() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !process.Stopped() {
		t.Fatal("the child did not exit")
	}
	// A child is forgotten as soon as it exits, so nothing is left to kill.
	time.Sleep(50 * time.Millisecond)

	if codes := manager.KillAll(syscall.SIGINT); len(codes) != 0 {
		t.Errorf("codes = %v, want none", codes)
	}
}
