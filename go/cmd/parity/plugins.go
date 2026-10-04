package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

type pluginsRequest struct {
	Operation string `json:"operation"`

	Version string `json:"version"`
	Other   string `json:"other"`

	Plugins []pluginsPluginRequest `json:"plugins"`

	Pkg any `json:"pkg"`

	Schema string         `json:"schema"`
	Value  map[string]any `json:"value"`

	Schemas  []string              `json:"schemas"`
	Disabled []string              `json:"disabled"`
	Steps    []pluginsRegistryStep `json:"steps"`

	Requests []pluginsRequest `json:"requests"`

	BaseRules      []string `json:"baseRules"`
	BaseText       string   `json:"baseText"`
	ContextHandler bool     `json:"contextHandler"`
	QueryPlugins   []struct {
		Name           string   `json:"name"`
		Order          float64  `json:"order"`
		TextValue      string   `json:"textValue"`
		Prepare        bool     `json:"prepare"`
		Handler        bool     `json:"handler"`
		HandlerResult  bool     `json:"handlerResult"`
		TransformRules []string `json:"transformRules"`
	} `json:"queryPlugins"`
}

type pluginsPluginRequest struct {
	Name         string    `json:"name"`
	Version      string    `json:"version"`
	Requires     *[]string `json:"requires"`
	Environments *[]string `json:"environments"`
}

type pluginsRegistryStep struct {
	Kind      string               `json:"kind"`
	Plugin    pluginsPluginRequest `json:"plugin"`
	Type      string               `json:"type"`
	Extension map[string]any       `json:"extension"`
	Factory   *pluginsFactoryStep  `json:"factory"`
}

type pluginsFactoryStep struct {
	Extractors      *[]map[string]any `json:"extractors"`
	DatabaseMappers *[]map[string]any `json:"databaseMappers"`
	QueryPlugins    *[]map[string]any `json:"queryPlugins"`
}

type pluginsSemVerSnapshot struct {
	Major    any  `json:"major"`
	Minor    any  `json:"minor"`
	Patch    any  `json:"patch"`
	HasMinor bool `json:"hasMinor"`
	HasPatch bool `json:"hasPatch"`
}

type pluginsEntrySnapshot struct {
	Plugin string `json:"plugin"`
	Type   string `json:"type"`
	Name   any    `json:"name"`
	Phase  any    `json:"phase"`
	Order  any    `json:"order"`
}

// captureLog collects the messages the ported modules send to
// @home-gallery/logger, tagged with the module the oracle logs under.
type captureLog struct {
	module   string
	messages []map[string]string
}

func (log *captureLog) Info(message string) {
	log.append("info", message)
}

func (log *captureLog) Warn(message string) {
	log.append("warn", message)
}

// append records a message. The module name is deliberately not compared with
// the oracle: @home-gallery/logger binds a module only for loggers created
// after the first one, so the oracle's module field depends on import order.
func (log *captureLog) append(level, message string) {
	log.messages = append(log.messages, map[string]string{
		"level": level,
		"msg":   message,
	})
}

func handlePlugins(decoder *json.Decoder) (any, error) {
	var request pluginsRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode plugins request: %w", err)
	}

	return runPlugins(request)
}

func runPlugins(request pluginsRequest) (any, error) {
	switch request.Operation {
	case "batch":
		results := make([]any, len(request.Requests))
		for index, nested := range request.Requests {
			result, err := runPlugins(nested)
			if err != nil {
				return nil, err
			}
			results[index] = result
		}
		return map[string]any{"results": results}, nil
	case "semver.inspect":
		version := plugins.NewSemVer(request.Version)
		return pluginsSemVerSnapshot{
			Major:    wireNumber(version.Major),
			Minor:    wireNumber(version.Minor),
			Patch:    wireNumber(version.Patch),
			HasMinor: version.HasMinor,
			HasPatch: version.HasPatch,
		}, nil
	case "semver.matches":
		matches := plugins.NewSemVer(request.Version).
			Matches(plugins.NewSemVer(request.Other))
		return map[string]bool{"matches": matches}, nil
	case "resolve", "resolveValid":
		return handlePluginsResolve(request)
	case "pkg.entry":
		node, hasNode := plugins.ResolvePackageEntry(jsValue(request.Pkg))
		browser, hasBrowser := plugins.ResolveBrowserEntry(jsValue(request.Pkg))
		return map[string]any{
			"node":    optionalString(node, hasNode),
			"browser": optionalString(browser, hasBrowser),
		}, nil
	case "schema.validate":
		return handlePluginsSchema(request)
	case "registry":
		return handlePluginsRegistry(request)
	case "queryExecutor":
		return handlePluginsQueryExecutor(request)
	default:
		return nil, fmt.Errorf("unknown plugins operation %q", request.Operation)
	}
}

func handlePluginsResolve(request pluginsRequest) (any, error) {
	contexts := make([]*plugins.PluginContext, len(request.Plugins))
	for index, plugin := range request.Plugins {
		contexts[index] = &plugins.PluginContext{Plugin: toPlugin(plugin)}
	}

	log := &captureLog{module: plugins.ResolveLogModule}
	if request.Operation == "resolveValid" {
		ordered := plugins.ResolveValid(contexts, log)
		return map[string]any{
			"names": pluginNames(ordered),
			"logs":  messages(log),
		}, nil
	}

	ordered, err := plugins.Resolve(contexts)
	if err != nil {
		resolveErr, ok := err.(*plugins.ResolveError)
		if !ok {
			return nil, err
		}
		return map[string]any{
			"error": map[string]any{
				"message":    resolveErr.Error(),
				"name":       resolveErr.Name,
				"missingDep": resolveErr.MissingDep,
			},
		}, nil
	}
	return map[string]any{"names": pluginNames(ordered)}, nil
}

func handlePluginsSchema(request pluginsRequest) (any, error) {
	schema, err := pluginsSchema(request.Schema)
	if err != nil {
		return nil, err
	}

	object, _ := jsValue(request.Value).(map[string]any)
	if err := schema.Validate(object); err != nil {
		validationErr, ok := err.(*plugins.ValidationError)
		if !ok {
			return nil, err
		}
		return map[string]any{"valid": false, "error": validationErr.String()}, nil
	}
	return map[string]any{"valid": true, "error": nil}, nil
}

type fixtureQueryPlugin struct {
	name  string
	order float64
}

func (plugin fixtureQueryPlugin) Name() string   { return plugin.name }
func (plugin fixtureQueryPlugin) Order() float64 { return plugin.order }

type fixtureTexter struct {
	fixtureQueryPlugin
	text string
}

func (plugin fixtureTexter) QueryText(*query.Entry) string { return plugin.text }

type fixtureTransformer struct {
	fixtureQueryPlugin
	names []string
}

func (plugin fixtureTransformer) QueryTransformRules() []query.TransformRule {
	return make([]query.TransformRule, len(plugin.names))
}

type fixturePreparer struct{ fixtureQueryPlugin }

func (fixturePreparer) PrepareQuery(context.Context, *query.Node, *query.Context) error {
	return nil
}

type fixtureHandler struct {
	fixtureQueryPlugin
	result bool
}

func (plugin fixtureHandler) HandleQuery(
	*query.Node, *query.Context, string,
) (bool, error) {
	return plugin.result, nil
}

func handlePluginsQueryExecutor(request pluginsRequest) (any, error) {
	executor := plugins.NewQueryExecutor()

	queryPlugins := make([]plugins.QueryPlugin, len(request.QueryPlugins))
	for index, plugin := range request.QueryPlugins {
		base := fixtureQueryPlugin{name: plugin.Name, order: plugin.Order}
		switch {
		case plugin.TextValue != "":
			queryPlugins[index] = fixtureTexter{base, plugin.TextValue}
		case plugin.Prepare:
			queryPlugins[index] = fixturePreparer{base}
		case plugin.Handler:
			queryPlugins[index] = fixtureHandler{base, plugin.HandlerResult}
		case len(plugin.TransformRules) > 0:
			queryPlugins[index] = fixtureTransformer{base, plugin.TransformRules}
		default:
			queryPlugins[index] = base
		}
	}
	executor.AddQueryPlugins(queryPlugins)

	names := []string{}
	preparers := []string{}
	rules := append([]string{}, request.BaseRules...)
	for _, plugin := range executor.Plugins() {
		names = append(names, plugin.Name())
		if _, ok := plugin.(plugins.QueryPreparer); ok {
			preparers = append(preparers, plugin.Name())
		}
		if transformer, ok := plugin.(fixtureTransformer); ok {
			rules = append(rules, transformer.names...)
		}
	}

	contributed := len(executor.TransformRules()) - len(query.TransformRules)
	if contributed != len(rules)-len(request.BaseRules) {
		return nil, fmt.Errorf("executor contributed %d rules, fixture named %d",
			contributed, len(rules)-len(request.BaseRules))
	}

	handled, err := executor.HandleQueryError(
		&query.Node{},
		&query.Context{HandleError: func(*query.Node, *query.Context, string) (bool, error) {
			return request.ContextHandler, nil
		}},
		"reason",
	)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"order":     names,
		"rules":     rules,
		"text":      executor.ComposeText(request.BaseText, nil),
		"preparers": preparers,
		"handled":   handled,
	}, nil
}

func handlePluginsRegistry(request pluginsRequest) (any, error) {
	bindings := make([]plugins.SchemaBinding, len(request.Schemas))
	for index, name := range request.Schemas {
		schema, err := pluginsSchema(name)
		if err != nil {
			return nil, err
		}
		bindings[index] = plugins.SchemaBinding{Type: name, Schema: schema}
	}

	log := &captureLog{module: plugins.RegistryLogModule}
	registry := plugins.NewExtensionRegistry(bindings, request.Disabled, log)

	errors := []any{}
	for _, step := range request.Steps {
		plugin := toPlugin(step.Plugin)
		var err error
		switch step.Kind {
		case "legacy":
			err = registry.RegisterLegacyFactory(plugin, toLegacyFactory(step.Factory))
		default:
			extension, _ := jsValue(step.Extension).(map[string]any)
			err = registry.Register(plugin, step.Type, extension)
		}
		if err != nil {
			errors = append(errors, err.Error())
			continue
		}
		errors = append(errors, nil)
	}

	entries := []pluginsEntrySnapshot{}
	for _, entry := range registry.GetExtensions() {
		entries = append(entries, pluginsEntrySnapshot{
			Plugin: entry.Plugin.Name,
			Type:   entry.Type,
			Name:   wirePluginValue(entry.Extension["name"]),
			Phase:  wirePluginValue(entry.Extension["phase"]),
			Order:  wirePluginValue(entry.Extension["order"]),
		})
	}

	return map[string]any{
		"errors":  errors,
		"entries": entries,
		"types":   registry.GetSupportedExtensionTypes(),
		"logs":    messages(log),
	}, nil
}

func pluginsSchema(name string) (*plugins.Schema, error) {
	switch name {
	case "plugin":
		return plugins.PluginSchema, nil
	case "extractor":
		return plugins.ExtractorSchema, nil
	case "database":
		return plugins.DatabaseSchema, nil
	case "query":
		return plugins.QuerySchema, nil
	default:
		return nil, fmt.Errorf("unknown plugin schema %q", name)
	}
}

func toPlugin(request pluginsPluginRequest) *plugins.Plugin {
	plugin := &plugins.Plugin{Name: request.Name, Version: request.Version}
	if request.Requires != nil {
		plugin.Requires = *request.Requires
	}
	if request.Environments != nil {
		plugin.Environments = *request.Environments
	}
	return plugin
}

func toLegacyFactory(step *pluginsFactoryStep) *plugins.LegacyFactory {
	if step == nil {
		return nil
	}

	factory := &plugins.LegacyFactory{}
	if step.Extractors != nil {
		extensions := jsExtensions(*step.Extractors)
		factory.GetExtractors = func() []map[string]any { return extensions }
	}
	if step.DatabaseMappers != nil {
		extensions := jsExtensions(*step.DatabaseMappers)
		factory.GetDatabaseMappers = func() []map[string]any { return extensions }
	}
	if step.QueryPlugins != nil {
		extensions := jsExtensions(*step.QueryPlugins)
		factory.GetQueryPlugins = func() []map[string]any { return extensions }
	}
	return factory
}

func jsExtensions(raw []map[string]any) []map[string]any {
	extensions := make([]map[string]any, len(raw))
	for index, extension := range raw {
		extensions[index], _ = jsValue(extension).(map[string]any)
	}
	return extensions
}

// jsValue rebuilds the decoded JavaScript value model: {"__fn": true} marks a
// function, which JSON cannot carry.
func jsValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		if marker, ok := typed["__fn"].(bool); ok && marker && len(typed) == 1 {
			return plugins.Func{}
		}
		result := make(map[string]any, len(typed))
		for key, nested := range typed {
			result[key] = jsValue(nested)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, nested := range typed {
			result[index] = jsValue(nested)
		}
		return result
	default:
		return value
	}
}

func wirePluginValue(value any) any {
	switch typed := value.(type) {
	case plugins.Func:
		return "[fn]"
	case float64:
		return wireNumber(typed)
	case nil:
		return nil
	default:
		return typed
	}
}

func optionalString(value string, present bool) any {
	if !present {
		return nil
	}
	return value
}

func pluginNames(contexts []*plugins.PluginContext) []string {
	names := make([]string, len(contexts))
	for index, context := range contexts {
		names[index] = context.Plugin.Name
	}
	return names
}

func messages(log *captureLog) []map[string]string {
	if log.messages == nil {
		return []map[string]string{}
	}
	return log.messages
}
