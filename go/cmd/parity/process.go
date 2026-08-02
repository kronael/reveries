package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type processRequest struct {
	Children []processChild `json:"children"`
	Signal   string         `json:"signal"`
}

type processChild struct {
	// Script is run with sh so both sides start the same program.
	Script           string `json:"script"`
	TerminateTimeout int    `json:"terminateTimeout"`
	// WaitForExit starts the child and lets it finish before the kill, which
	// exercises the already stopped path.
	WaitForExit bool `json:"waitForExit"`
}

func handleProcess(decoder *json.Decoder) (any, error) {
	var request processRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode process request: %w", err)
	}

	manager := &common.ProcessManager{}
	processes := []*common.ManagedProcess{}
	for _, child := range request.Children {
		cmd := exec.Command("sh", "-c", child.Script)
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		timeout := time.Duration(child.TerminateTimeout) * time.Millisecond
		process := manager.AddProcess(cmd, timeout)
		processes = append(processes, process)

		if child.WaitForExit {
			for !process.Stopped() {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}

	signal := os.Signal(syscall.SIGINT)
	if request.Signal == "SIGTERM" {
		signal = syscall.SIGTERM
	}

	before := manager.IsStopped()
	codes := manager.KillAll(signal)
	if codes == nil {
		codes = []int{}
	}

	stopped := []bool{}
	for _, process := range processes {
		stopped = append(stopped, process.Stopped())
	}
	return map[string]any{
		"stoppedBefore":   before,
		"stoppedAfter":    manager.IsStopped(),
		"codes":           codes,
		"childrenStopped": stopped,
	}, nil
}
