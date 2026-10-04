package common

// JSError renders an error the way a JavaScript template literal renders an
// Error instance, which is how a failure message embeds its cause.
func JSError(err error) string {
	return "Error: " + err.Error()
}
