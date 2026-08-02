package server

import "github.com/reveries-gallery/reveries/go/internal/common"

// EventsLogModule is the @home-gallery/logger module name the events route
// logs under.
const EventsLogModule = "server.api.events"

// IsValidServerEvent reports whether a pushed event is accepted.
//
// Any event with a type is accepted; only a user action additionally needs
// both a non empty target list and a non empty action list. The emptiness
// tests read the length property, so a non empty string passes as readily as a
// populated array.
func IsValidServerEvent(event map[string]any) bool {
	if !common.JSTruthy(common.JSProperty(event, "type")) {
		return false
	}
	if text, ok := common.JSProperty(event, "type").(string); !ok || text != "userAction" {
		return true
	}

	return hasLength(common.JSProperty(event, "targetIds")) &&
		hasLength(common.JSProperty(event, "actions"))
}

// hasLength mirrors `!value || !value.length`: a value without a length
// property fails, and so does one whose length is zero.
func hasLength(value any) bool {
	if !common.JSTruthy(value) {
		return false
	}
	length, ok := common.JSLength(value)
	return ok && length > 0
}

// EventStreamHeaders are the response headers of the server sent event
// stream. The stream must not be cached or re-encoded, and the connection is
// kept open for the lifetime of the client.
func EventStreamHeaders() [][2]string {
	return [][2]string{
		{"Content-Type", "text/event-stream"},
		{"Connection", "keep-alive"},
		{"Cache-Control", "no-cache"},
		{"Content-Encoding", "none"},
	}
}
