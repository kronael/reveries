package extractor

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
