package cli

import "path/filepath"

// FindConfigLogModule is the @home-gallery/logger module name the
// configuration lookup logs under.
const FindConfigLogModule = "cli.config.find"

// DefaultConfigFilename is the configuration a fresh install writes.
const DefaultConfigFilename = "reveries.config.yml"

// configFiles are the names looked for in every candidate directory.
var configFiles = []string{"reveries.config.yml", "reveries.config.json"}

// ConfigLookup is where the configuration search happens.
type ConfigLookup struct {
	// ConfigFile is the REVERIES_CONFIG variable, which wins outright.
	ConfigFile string
	// ConfigDir is the REVERIES_CONFIG_DIR variable.
	ConfigDir  string
	WorkingDir string
	GalleryDir string
	HomeDir    string
	Windows    bool
}

// DefaultConfigDir is where a configuration lives when none is configured.
func DefaultConfigDir(homeDir string, windows bool) string {
	if windows {
		return filepath.Join(homeDir, "reveries", "config")
	}
	return filepath.Join(homeDir, ".config", "reveries")
}

// DefaultCacheDir is where derived files live when none is configured.
func DefaultCacheDir(homeDir string, windows bool) string {
	if windows {
		return filepath.Join(homeDir, "reveries")
	}
	return filepath.Join(homeDir, ".cache", "reveries")
}

// expandFiles names every configuration file in a directory.
func expandFiles(dir, configPrefix string) []string {
	files := make([]string, len(configFiles))
	for index, file := range configFiles {
		files[index] = filepath.Join(dir, configPrefix+file)
	}
	return files
}

// ConfigLookupFiles reports every candidate in the order they are tried.
//
// The configured file wins, then the configured directory, then the working
// directory, the gallery installation, the default configuration directory,
// hidden files in the home directory, and finally the system directory, which
// only exists away from Windows.
func ConfigLookupFiles(lookup ConfigLookup) []string {
	files := []string{}
	if lookup.ConfigFile != "" {
		files = append(files, lookup.ConfigFile)
	}
	if lookup.ConfigDir != "" {
		files = append(files, expandFiles(lookup.ConfigDir, "")...)
	}
	files = append(files, expandFiles(lookup.WorkingDir, "")...)
	files = append(files, expandFiles(lookup.GalleryDir, "")...)
	files = append(files, expandFiles(DefaultConfigDir(lookup.HomeDir, lookup.Windows), "")...)
	files = append(files, expandFiles(lookup.HomeDir, ".")...)
	if !lookup.Windows {
		files = append(files, expandFiles(filepath.Join("/", "etc"), "")...)
	}
	return files
}

// FindConfig reports the first candidate that exists.
func FindConfig(lookup ConfigLookup, exists func(file string) bool) (string, bool) {
	for _, file := range ConfigLookupFiles(lookup) {
		if exists(file) {
			return file, true
		}
	}
	return "", false
}
