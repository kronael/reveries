//go:build !linux

package export

import (
	"fmt"
	"runtime"
)

func publishDirectoryExclusive(source, target string) error {
	return fmt.Errorf(
		"cannot publish %s to %s: exclusive directory publication is unsupported on %s",
		source, target, runtime.GOOS,
	)
}
