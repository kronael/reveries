package plugins

import (
	"fmt"
	"strings"
)

// Plugin is the resolved plugin metadata the dependency order works on.
type Plugin struct {
	Name         string
	Version      string
	Requires     []string
	Environments []string
}

// PluginContext mirrors TPluginContext. File and PublicDir are empty when the
// plugin was added from source or is a single file.
type PluginContext struct {
	Plugin      *Plugin
	File        string
	PublicDir   string
	Initialized bool
}

// ResolveLogModule is the @home-gallery/logger module name the dependency
// resolver logs under.
const ResolveLogModule = "plugin.resolve"

// LogSink receives the messages the TypeScript modules write through
// @home-gallery/logger. A nil sink drops them.
type LogSink interface {
	Info(message string)
	Warn(message string)
}

// ResolveError reports the plugin whose dependency could not be satisfied.
type ResolveError struct {
	Name       string
	MissingDep string
	Blocked    map[string]string
}

func (err *ResolveError) Error() string {
	return fmt.Sprintf(
		"Could not resolve dependency of %s. Missing required dependency %s",
		err.Name, err.MissingDep,
	)
}

// Resolve orders plugins so that every dependency precedes its dependent.
//
// The TypeScript implementation walks the name list and swaps the blocked
// entry with later candidates until one resolves, so the resulting order
// depends on the input order, not only on the dependency graph.
func Resolve(plugins []*PluginContext) ([]*PluginContext, error) {
	nameToPlugin := mapName(plugins)
	names := make([]string, len(plugins))
	for index, context := range plugins {
		names[index] = context.Plugin.Name
	}

	orderedNames := []string{}
	position := 0
	swappedPosition := 1
	for position < len(names) {
		name := names[position]
		dependencies := nameToPlugin[name].Plugin.Requires

		missingDep, missing := findMissingDep(dependencies, orderedNames, nameToPlugin)
		if !missing {
			orderedNames = append(orderedNames, name)
			position++
			swappedPosition = position + 1
			continue
		}
		if swappedPosition == len(names) {
			blocked := make(map[string]string, len(names)-position)
			for _, pending := range names[position:] {
				dependency, _ := findMissingDep(
					nameToPlugin[pending].Plugin.Requires, orderedNames, nameToPlugin,
				)
				blocked[pending] = dependency
			}
			return nil, &ResolveError{Name: name, MissingDep: missingDep, Blocked: blocked}
		}

		names[position], names[swappedPosition] = names[swappedPosition], names[position]
		swappedPosition++
	}

	orderedPlugins := make([]*PluginContext, len(orderedNames))
	for index, name := range orderedNames {
		orderedPlugins[index] = nameToPlugin[name]
	}
	return orderedPlugins, nil
}

// ResolveValid drops each plugin with an unsatisfiable dependency and resolves
// the remainder.
func ResolveValid(plugins []*PluginContext, log LogSink) []*PluginContext {
	ordered, err := Resolve(plugins)
	if err == nil {
		return ordered
	}

	resolveErr, ok := err.(*ResolveError)
	if !ok {
		return nil
	}

	if log != nil {
		log.Warn(fmt.Sprintf(
			"Failed to resolve plugin dependency. Plugin %s requires missing "+
				"dependency %s. Skip plugin",
			resolveErr.Name, resolveErr.MissingDep,
		))
	}

	remaining := make([]*PluginContext, 0, len(plugins))
	for _, context := range plugins {
		if context.Plugin.Name != resolveErr.Name {
			remaining = append(remaining, context)
		}
	}
	return ResolveValid(remaining, log)
}

func mapName(plugins []*PluginContext) map[string]*PluginContext {
	result := make(map[string]*PluginContext, len(plugins))
	for _, context := range plugins {
		result[context.Plugin.Name] = context
	}
	return result
}

// findMissingDep returns the first dependency that is neither already ordered
// nor satisfied by the ordered plugin's version. An empty dependency is
// missing.
func findMissingDep(
	dependencies []string,
	names []string,
	nameToPlugin map[string]*PluginContext,
) (string, bool) {
	for _, nameValue := range dependencies {
		name, requiredVersion := splitDependency(nameValue)
		if !contains(names, name) {
			return nameValue, true
		}
		if requiredVersion != "" {
			pluginVersion := nameToPlugin[name].Plugin.Version
			if !NewSemVer(pluginVersion).Matches(NewSemVer(requiredVersion)) {
				return nameValue, true
			}
		}
	}
	return "", false
}

// splitDependency splits name@version at the last @ after the first character,
// so a scoped name keeps its leading @.
func splitDependency(dependency string) (string, string) {
	at := strings.LastIndex(dependency, "@")
	if at < 1 {
		return dependency, ""
	}
	return dependency[:at], dependency[at+1:]
}

func contains(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}
