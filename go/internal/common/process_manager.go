package common

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// DefaultTerminateTimeout is how long a child may take to stop after the first
// signal before it is terminated.
const DefaultTerminateTimeout = time.Second

// ManagedProcess is one child the manager may stop.
type ManagedProcess struct {
	cmd              *exec.Cmd
	terminateTimeout time.Duration

	mutex    sync.Mutex
	stopped  bool
	exitCode int
	waited   chan struct{}
}

// NewManagedProcess watches a started child. The exit code is recorded as soon
// as the child stops, so killing an already stopped child reports it.
func NewManagedProcess(cmd *exec.Cmd, terminateTimeout time.Duration) *ManagedProcess {
	if terminateTimeout <= 0 {
		terminateTimeout = DefaultTerminateTimeout
	}
	process := &ManagedProcess{
		cmd:              cmd,
		terminateTimeout: terminateTimeout,
		waited:           make(chan struct{}),
	}

	go func() {
		_ = cmd.Wait()
		process.mutex.Lock()
		process.stopped = true
		process.exitCode = cmd.ProcessState.ExitCode()
		if process.exitCode < 0 {
			// A signalled child reports no exit code, like the oracle's null.
			process.exitCode = 0
		}
		process.mutex.Unlock()
		close(process.waited)
	}()
	return process
}

// Stopped reports whether the child has already exited.
func (process *ManagedProcess) Stopped() bool {
	process.mutex.Lock()
	defer process.mutex.Unlock()
	return process.stopped
}

// Kill signals the child and escalates to termination when it does not stop
// within the terminate timeout.
func (process *ManagedProcess) Kill(signal os.Signal) int {
	if process.Stopped() {
		process.mutex.Lock()
		defer process.mutex.Unlock()
		return process.exitCode
	}

	// The escalation is a termination request, not a kill, matching the
	// second signal the oracle sends.
	timer := time.AfterFunc(process.terminateTimeout, func() {
		_ = process.cmd.Process.Signal(syscall.SIGTERM)
	})
	defer timer.Stop()

	_ = process.cmd.Process.Signal(signal)
	<-process.waited

	process.mutex.Lock()
	defer process.mutex.Unlock()
	return process.exitCode
}

// ProcessManager stops every child it was given.
type ProcessManager struct {
	mutex     sync.Mutex
	isStopped bool
	processes []*ManagedProcess
}

// IsStopped reports whether the manager was asked to stop.
func (manager *ProcessManager) IsStopped() bool {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	return manager.isStopped
}

// AddProcess registers a started child. It is forgotten once it exits.
func (manager *ProcessManager) AddProcess(
	cmd *exec.Cmd,
	terminateTimeout time.Duration,
) *ManagedProcess {
	process := NewManagedProcess(cmd, terminateTimeout)

	manager.mutex.Lock()
	manager.processes = append(manager.processes, process)
	manager.mutex.Unlock()

	go func() {
		<-process.waited
		manager.mutex.Lock()
		remaining := manager.processes[:0]
		for _, candidate := range manager.processes {
			if candidate != process {
				remaining = append(remaining, candidate)
			}
		}
		manager.processes = remaining
		manager.mutex.Unlock()
	}()
	return process
}

// KillAll stops every registered child and reports their exit codes. The
// manager counts as stopped even when it held no children.
func (manager *ProcessManager) KillAll(signal os.Signal) []int {
	manager.mutex.Lock()
	manager.isStopped = true
	processes := make([]*ManagedProcess, len(manager.processes))
	copy(processes, manager.processes)
	manager.mutex.Unlock()

	if len(processes) == 0 {
		return nil
	}

	codes := make([]int, len(processes))
	waiting := sync.WaitGroup{}
	for index, process := range processes {
		waiting.Add(1)
		go func(index int, process *ManagedProcess) {
			defer waiting.Done()
			codes[index] = process.Kill(signal)
		}(index, process)
	}
	waiting.Wait()
	return codes
}
