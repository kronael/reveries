package extractor

import "runtime"

// FFmpegLogModule is the @home-gallery/logger module name the ffmpeg path
// helpers log under.
const FFmpegLogModule = "extractor.ffmpeg"

// IsWindows reports whether the native command needs an executable suffix.
func IsWindows() bool {
	return runtime.GOOS == "windows"
}

// NativeCommandFor names a system command on a given platform.
func NativeCommandFor(command string, windows bool) string {
	if windows {
		return command + ".exe"
	}
	return command
}

// NativeCommand names a system command on the running platform.
func NativeCommand(command string) string {
	return NativeCommandFor(command, IsWindows())
}

// UsesNativeCommand reports whether a tool is configured to run from the
// system rather than from a bundled build.
func UsesNativeCommand(useNative []string, tool string) bool {
	for _, configured := range useNative {
		if configured == tool {
			return true
		}
	}
	return false
}
