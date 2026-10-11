//go:build linux

package export

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const renameNoReplace = 1

// publishDirectoryExclusive atomically renames a directory without replacing
// a destination that appeared after the caller's initial existence check.
func publishDirectoryExclusive(source, target string) error {
	systemCall := renameat2SystemCall()
	if systemCall == 0 {
		return fmt.Errorf("exclusive directory publication is unsupported on linux/%s", runtime.GOARCH)
	}
	sourcePointer, err := syscall.BytePtrFromString(source)
	if err != nil {
		return err
	}
	targetPointer, err := syscall.BytePtrFromString(target)
	if err != nil {
		return err
	}
	const atCurrentWorkingDirectory = ^uintptr(99) // AT_FDCWD is -100.
	_, _, callErr := syscall.RawSyscall6(
		systemCall,
		atCurrentWorkingDirectory, uintptr(unsafe.Pointer(sourcePointer)),
		atCurrentWorkingDirectory, uintptr(unsafe.Pointer(targetPointer)),
		renameNoReplace, 0,
	)
	if callErr != 0 {
		return &os.LinkError{Op: "renameat2", Old: source, New: target, Err: callErr}
	}
	return nil
}

func renameat2SystemCall() uintptr {
	switch runtime.GOARCH {
	case "386":
		return 353
	case "amd64":
		return 316
	case "arm":
		return 382
	case "arm64", "loong64", "riscv64":
		return 276
	case "ppc64", "ppc64le":
		return 357
	case "s390x":
		return 347
	default:
		return 0
	}
}
