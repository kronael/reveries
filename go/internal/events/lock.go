package events

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func withEventLock(filename string, action func() error) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filename+".lock", os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return fmt.Errorf("%s: open event lock: %w", filename, err)
	}
	if err := lockEventFile(lock, true); err != nil {
		return errors.Join(
			fmt.Errorf("%s: acquire event lock: %w", filename, err),
			lock.Close(),
		)
	}
	actionErr := action()
	unlockErr := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	closeErr := lock.Close()
	if actionErr != nil {
		return errors.Join(actionErr, unlockErr, closeErr)
	}
	if unlockErr != nil {
		return fmt.Errorf("%s: release event lock: %w", filename, unlockErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%s: close event lock: %w", filename, closeErr)
	}
	return nil
}

func withSharedEventLock(filename string, action func() error) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	if err := lockEventFile(file, false); err != nil {
		return errors.Join(
			fmt.Errorf("%s: acquire event lock: %w", filename, err),
			file.Close(),
		)
	}
	return errors.Join(action(), file.Close())
}

func lockEventFile(file *os.File, exclusive bool) error {
	operation := syscall.LOCK_SH
	if exclusive {
		operation = syscall.LOCK_EX
	}
	return syscall.Flock(int(file.Fd()), operation)
}
