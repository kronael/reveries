package cli

import (
	"fmt"
	"os"

	"github.com/kronael/reveries/go/internal/common"
)

// ValidateLogSink receives the warning an empty source list produces.
type ValidateLogSink interface {
	Warn(message string)
}

// PathInfo reports what a configured path is. A stat that fails reports that
// the path does not exist rather than an error, matching the caught stat.
type PathInfo interface {
	Stat(path string) (exists bool, isDir bool, isFile bool)
}

// osPaths reads the real filesystem.
type osPaths struct{}

func (osPaths) Stat(path string) (bool, bool, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return false, false, false
	}
	return true, info.IsDir(), info.Mode().IsRegular()
}

// OSPaths reads the real filesystem.
func OSPaths() PathInfo {
	return osPaths{}
}

// ValidateConfig checks that every configured source directory exists and no
// two sources share an index.
func ValidateConfig(config map[string]any, paths PathInfo, log ValidateLogSink) error {
	sources := objectList(config["sources"])
	if len(sources) == 0 {
		if log != nil {
			log.Warn("Sources list is empty")
		}
		return nil
	}

	for _, source := range sources {
		dir := jsStringValue(common.JSProperty(source, "dir"))
		exists, isDir, _ := paths.Stat(dir)
		if !exists {
			//lint:ignore ST1005 This error is part of the configuration contract.
			return fmt.Errorf(
				"Source directory '%s' does not exists and is required for an online source.",
				dir,
			)
		}
		if !isDir {
			//lint:ignore ST1005 This error is part of the configuration contract.
			return fmt.Errorf("Source directory '%s' is not a directory", dir)
		}
	}

	seen := map[string]bool{}
	unique := 0
	for _, source := range sources {
		index := jsStringValue(common.JSProperty(source, "index"))
		if !seen[index] {
			seen[index] = true
			unique++
		}
	}
	if unique != len(sources) {
		//lint:ignore ST1005 This error is part of the configuration contract.
		return fmt.Errorf("Source index files are not unique")
	}
	return nil
}
