package plugins

import (
	"sort"
	"strings"
)

// QueryPlugin is a registered query extension. The zero order is treated as
// one, so an unordered plugin sorts with the defaults.
type QueryPlugin struct {
	Name           string
	Order          float64
	HasTextFn      bool
	HasPrepare     bool
	HasHandler     bool
	TransformRules []string
	// TextValue is what this plugin's text function contributes.
	TextValue string
	// HandlerResult is whether this plugin's error handler claims the error.
	HandlerResult bool
}

func pluginOrder(plugin QueryPlugin) float64 {
	if plugin.Order == 0 {
		return 1
	}
	return plugin.Order
}

// QueryExecutor composes the query behaviour of every registered plugin.
type QueryExecutor struct {
	plugins   []QueryPlugin
	baseRules []string
}

// NewQueryExecutor starts from the built in transform rules.
func NewQueryExecutor(baseRules []string) *QueryExecutor {
	return &QueryExecutor{baseRules: baseRules}
}

// AddQueryPlugins registers plugins and re-sorts every derived list. The sort
// is stable, so plugins of equal order keep their registration order.
func (executor *QueryExecutor) AddQueryPlugins(plugins []QueryPlugin) {
	executor.plugins = append(executor.plugins, plugins...)
	// The comparator claims "before" in both directions for equal orders,
	// which reverses plugins of the same order rather than keeping them in
	// registration order. See BUGS.md RV16.
	sort.SliceStable(executor.plugins, func(left, right int) bool {
		return pluginOrder(executor.plugins[left]) <= pluginOrder(executor.plugins[right])
	})
}

// Plugins reports the registered plugins in their sorted order.
func (executor *QueryExecutor) Plugins() []QueryPlugin {
	return executor.plugins
}

// TransformRules reports the built in rules followed by every plugin's rules
// in plugin order.
func (executor *QueryExecutor) TransformRules() []string {
	rules := make([]string, 0, len(executor.baseRules))
	rules = append(rules, executor.baseRules...)
	for _, plugin := range executor.plugins {
		rules = append(rules, plugin.TransformRules...)
	}
	return rules
}

// ComposeText renders the searchable text of an entry: the context text
// followed by every plugin's contribution, separated by spaces.
//
// The separator is added even when no plugin contributes, so the result of a
// bare executor ends with a space.
func (executor *QueryExecutor) ComposeText(base string) string {
	parts := []string{}
	for _, plugin := range executor.plugins {
		if plugin.HasTextFn {
			parts = append(parts, plugin.TextValue)
		}
	}
	return base + " " + strings.Join(parts, " ")
}

// HandleQueryError reports whether any handler claims the error. Plugin
// handlers are asked first, then the one the context supplied.
func (executor *QueryExecutor) HandleQueryError(contextHandler bool) bool {
	for _, plugin := range executor.plugins {
		if plugin.HasHandler && plugin.HandlerResult {
			return true
		}
	}
	return contextHandler
}

// QueryPreparers reports the plugins that prepare a query, in plugin order.
func (executor *QueryExecutor) QueryPreparers() []string {
	names := []string{}
	for _, plugin := range executor.plugins {
		if plugin.HasPrepare {
			names = append(names, plugin.Name)
		}
	}
	return names
}
