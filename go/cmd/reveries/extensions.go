package main

import "github.com/reveries-gallery/reveries/go/internal/plugins"

func newExtensionRegistry() *plugins.ExtensionRegistry {
	return plugins.NewExtensionRegistry()
}
