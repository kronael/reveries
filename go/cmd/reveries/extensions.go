package main

import "github.com/kronael/reveries/go/internal/plugins"

func newExtensionRegistry() *plugins.ExtensionRegistry {
	return plugins.NewExtensionRegistry()
}
