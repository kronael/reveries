package main

import (
	"encoding/json"
	"net/http"

	"github.com/kronael/reveries/go/internal/server"
)

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}

func writeError(writer http.ResponseWriter, status int, message string) {
	server.WriteError(writer, status, message)
}
