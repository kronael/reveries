package main

import (
	"net/http"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

type pluginAPIResponse struct {
	Data []pluginAPIDescriptor `json:"data"`
}

type pluginAPIDescriptor struct {
	Name         string                    `json:"name"`
	Version      *string                   `json:"version"`
	Kind         string                    `json:"kind"`
	State        string                    `json:"state"`
	URL          string                    `json:"url"`
	APIVersion   *string                   `json:"apiVersion"`
	Error        string                    `json:"error,omitempty"`
	Ready        bool                      `json:"ready"`
	HealthError  string                    `json:"healthError,omitempty"`
	Requires     []string                  `json:"requires"`
	Capabilities []pluginAPICapability     `json:"capabilities"`
	Extensions   []plugins.ExtensionStatus `json:"extensions"`
}

type pluginAPICapability struct {
	Name        string   `json:"name"`
	Hooks       []string `json:"hooks"`
	EntrySuffix string   `json:"entrySuffix"`
	MediaTypes  []string `json:"mediaTypes"`
	EntryFields []string `json:"entryFields"`
}

func (gallery *Gallery) handlePlugins(
	writer http.ResponseWriter,
	_ *http.Request,
) {
	data := []pluginAPIDescriptor{}
	if gallery.plugins != nil {
		for _, status := range gallery.plugins.Catalog() {
			name := status.Name
			if name == "" {
				name = status.URL
			}
			state := "registered"
			if status.Error != "" && !status.Cached {
				state = "failed"
			}
			var version *string
			if status.Version != "" {
				version = &status.Version
			}
			var apiVersion *string
			if status.APIVersion != "" {
				apiVersion = &status.APIVersion
			}
			requires := append([]string{}, status.Requires...)
			capabilities := make(
				[]pluginAPICapability, len(status.Capabilities),
			)
			for index, capability := range status.Capabilities {
				fields := make([]string, len(capability.Fields))
				for fieldIndex, field := range capability.Fields {
					fields[fieldIndex] = field.To
				}
				capabilities[index] = pluginAPICapability{
					Name: capability.Name, Hooks: capability.Hooks,
					EntrySuffix: capability.EntrySuffix,
					MediaTypes:  capability.MediaTypes, EntryFields: fields,
				}
			}
			healthError := ""
			if !status.Ready {
				healthError = status.Error
				if healthError == "" {
					healthError = status.Warning
				}
			}
			data = append(data, pluginAPIDescriptor{
				Name: name, Version: version, Kind: status.Kind, State: state,
				URL: status.URL, APIVersion: apiVersion, Error: status.Error,
				Ready: status.Ready, HealthError: healthError,
				Requires: requires, Capabilities: capabilities,
				Extensions: append([]plugins.ExtensionStatus{}, status.Extensions...),
			})
		}
	}
	writeJSON(writer, http.StatusOK, pluginAPIResponse{Data: data})
}
