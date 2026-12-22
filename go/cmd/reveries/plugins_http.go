package main

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/kronael/reveries/go/internal/plugins"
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
	Cached       bool                      `json:"cached,omitempty"`
	Warning      string                    `json:"warning,omitempty"`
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
	request *http.Request,
) {
	data := []pluginAPIDescriptor{}
	admin := gallery.isAdmin(request)
	if gallery.plugins != nil {
		gallery.plugins.RefreshHealth(request.Context())
		for _, status := range gallery.plugins.Catalog() {
			address := publicPluginURL(status.URL)
			name := status.Name
			if name == "" {
				name = firstNonempty(address, "Plugin service")
			}
			state := "registered"
			if status.RegistrationFailed {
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
			registrationError := pluginMessage(admin, status.Error,
				"Plugin registration failed. Check the service descriptor and plugin list.")
			healthError := pluginMessage(admin, status.HealthError, "Plugin health check failed.")
			warning := pluginMessage(admin, status.Warning,
				"Live plugin discovery failed. Using the cached descriptor.")
			data = append(data, pluginAPIDescriptor{
				Name: name, Version: version, Kind: status.Kind, State: state,
				URL: address, APIVersion: apiVersion, Error: registrationError,
				Ready: status.Ready, Cached: status.Cached, HealthError: healthError, Warning: warning,
				Requires: requires, Capabilities: capabilities,
				Extensions: append([]plugins.ExtensionStatus{}, status.Extensions...),
			})
		}
	}
	writer.Header().Set("Cache-Control", "no-store")
	writeJSON(writer, http.StatusOK, pluginAPIResponse{Data: data})
}

func publicPluginURL(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: parsed.Path, RawPath: parsed.RawPath}).String()
}

var messageURL = regexp.MustCompile(`https?://[^\s"']+`)

func pluginMessage(admin bool, message, generic string) string {
	if message == "" {
		return ""
	}
	if !admin {
		return generic
	}
	return messageURL.ReplaceAllStringFunc(message, func(address string) string {
		return firstNonempty(publicPluginURL(address), "<plugin URL>")
	})
}
