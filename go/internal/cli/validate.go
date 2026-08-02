package cli

import (
	"fmt"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// ValidateLogModule is the @home-gallery/logger module name the configuration
// validation logs under.
const ValidateLogModule = "cli.config.validate"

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

// ValidateConfig checks that every configured source can be read.
//
// An online source needs an existing directory, an offline source needs an
// existing index file, and no two sources may share an index.
func ValidateConfig(config map[string]any, paths PathInfo, log ValidateLogSink) error {
	sources := objectList(config["sources"])
	if len(sources) == 0 {
		if log != nil {
			log.Warn("Sources list is empty")
		}
		return nil
	}

	for _, source := range sources {
		if common.JSTruthy(common.JSProperty(source, "offline")) {
			continue
		}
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

	for _, source := range sources {
		if !common.JSTruthy(common.JSProperty(source, "offline")) {
			continue
		}
		dir := jsStringValue(common.JSProperty(source, "dir"))
		index := jsStringValue(common.JSProperty(source, "index"))
		exists, _, isFile := paths.Stat(index)
		if !exists {
			//lint:ignore ST1005 This error is part of the configuration contract.
			return fmt.Errorf(
				"Index file %s of offline source directory '%s' does not exists. "+
					"Offline sources require an index file and you should process "+
					"a source first before it can be marked offline",
				index, dir,
			)
		}
		if !isFile {
			//lint:ignore ST1005 This error is part of the configuration contract.
			return fmt.Errorf(
				"Index file %s of offline source directory '%s' is not a file",
				index, dir,
			)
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
