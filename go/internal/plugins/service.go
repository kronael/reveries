package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

const RemoteAPIVersion = "1.0"

type RemoteField struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type RemoteCapability struct {
	Name        string        `json:"name"`
	Hooks       []string      `json:"hooks"`
	EntrySuffix string        `json:"entrySuffix"`
	MediaTypes  []string      `json:"mediaTypes"`
	Fields      []RemoteField `json:"fields"`
}

type RemoteDescriptor struct {
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	APIVersion   string             `json:"apiVersion"`
	Requires     []string           `json:"requires,omitempty"`
	Capabilities []RemoteCapability `json:"capabilities"`
}

type ServiceStatus struct {
	Name         string             `json:"name,omitempty"`
	Version      string             `json:"version,omitempty"`
	URL          string             `json:"url"`
	APIVersion   string             `json:"apiVersion,omitempty"`
	Ready        bool               `json:"ready"`
	Error        string             `json:"error,omitempty"`
	Capabilities []RemoteCapability `json:"capabilities,omitempty"`
}

type ServiceOptions struct {
	Timeout   time.Duration
	ReadyTTL  time.Duration
	MaxBody   int64
	CacheFile string
	Client    *http.Client
	Now       func() time.Time
}

type Services struct {
	mu       sync.Mutex
	services []*RemoteService
	failed   []ServiceStatus
	options  ServiceOptions
}

type RemoteService struct {
	URL        string
	Descriptor RemoteDescriptor
	Schemas    map[string]map[string]any
	Ready      bool
	Error      string

	client     *http.Client
	timeout    time.Duration
	maxBody    int64
	readyTTL   time.Duration
	now        func() time.Time
	readyUntil time.Time
	mu         sync.Mutex
}

type serviceCache struct {
	Services []cachedService `json:"services"`
}

type cachedService struct {
	URL        string                    `json:"url"`
	Descriptor RemoteDescriptor          `json:"descriptor"`
	Schemas    map[string]map[string]any `json:"schemas"`
}

func LoadServices(ctx context.Context, urls []string, options ServiceOptions) (*Services, error) {
	options = serviceDefaults(options)
	registry := &Services{options: options}
	cached, err := readServiceCache(options.CacheFile)
	if err != nil {
		return nil, err
	}
	cacheByURL := map[string]cachedService{}
	for _, service := range cached.Services {
		cacheByURL[service.URL] = service
	}
	seenNames := map[string]bool{}
	for _, address := range urls {
		address = strings.TrimRight(address, "/")
		service, loadErr := loadRemoteService(ctx, address, options)
		if loadErr != nil {
			if value, ok := cacheByURL[address]; ok {
				service = cachedRemoteService(value, options)
				service.Error = loadErr.Error()
				service.Ready = false
			} else {
				registry.failed = append(registry.failed, ServiceStatus{
					URL: address, Error: loadErr.Error(),
				})
				continue
			}
		}
		if seenNames[service.Descriptor.Name] {
			registry.failed = append(registry.failed, ServiceStatus{
				Name: service.Descriptor.Name, URL: address,
				Error: "duplicate plugin name " + service.Descriptor.Name,
			})
			continue
		}
		seenNames[service.Descriptor.Name] = true
		registry.services = append(registry.services, service)
	}
	if err := registry.resolveDependencies(); err != nil {
		return nil, err
	}
	if options.CacheFile != "" {
		if err := registry.writeCache(); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func (registry *Services) Status() []ServiceStatus {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	result := make([]ServiceStatus, 0, len(registry.services)+len(registry.failed))
	for _, service := range registry.services {
		service.mu.Lock()
		result = append(result, ServiceStatus{
			Name: service.Descriptor.Name, Version: service.Descriptor.Version,
			URL: service.URL, APIVersion: service.Descriptor.APIVersion,
			Ready: service.Ready, Error: service.Error,
			Capabilities: append([]RemoteCapability{}, service.Descriptor.Capabilities...),
		})
		service.mu.Unlock()
	}
	result = append(result, registry.failed...)
	return result
}

func (registry *Services) Service(name string) (*RemoteService, bool) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, service := range registry.services {
		if service.Descriptor.Name == name {
			return service, true
		}
	}
	return nil, false
}

func (service *RemoteService) Probe(ctx context.Context) error {
	service.mu.Lock()
	defer service.mu.Unlock()
	current := service.now()
	if service.Ready && current.Before(service.readyUntil) {
		return nil
	}
	var body any
	if err := service.requestJSON(ctx, http.MethodGet, "/ready", nil, &body); err != nil {
		service.Ready = false
		service.Error = err.Error()
		service.readyUntil = time.Time{}
		return err
	}
	service.Ready = true
	service.Error = ""
	service.readyUntil = current.Add(service.readyTTL)
	return nil
}

func (service *RemoteService) Extract(
	ctx context.Context,
	capability string,
	preview []byte,
) (any, error) {
	if err := service.Probe(ctx); err != nil {
		return nil, err
	}
	schema, ok := service.Schemas[capability]
	if !ok {
		return nil, fmt.Errorf("plugin %s has no capability %s", service.Descriptor.Name, capability)
	}
	path := "/extract?capability=" + url.QueryEscape(capability)
	var result any
	if err := service.requestJSON(ctx, http.MethodPost, path, preview, &result); err != nil {
		service.mu.Lock()
		service.Ready = false
		service.Error = err.Error()
		service.readyUntil = time.Time{}
		service.mu.Unlock()
		return nil, err
	}
	if err := ValidateJSONSchema(result, schema, "$"); err != nil {
		return nil, fmt.Errorf("validate %s.%s response: %w", service.Descriptor.Name, capability, err)
	}
	return result, nil
}

func FoldFields(artifact any, fields []RemoteField, media map[string]any) error {
	for _, field := range fields {
		value, found := readRemotePath(artifact, field.From)
		if !found {
			continue
		}
		if err := writeRemotePath(media, field.To, value); err != nil {
			return err
		}
	}
	return nil
}

func loadRemoteService(
	ctx context.Context,
	address string,
	options ServiceOptions,
) (*RemoteService, error) {
	service := &RemoteService{
		URL: address, Schemas: map[string]map[string]any{},
		client: options.Client, maxBody: options.MaxBody,
		timeout: options.Timeout, readyTTL: options.ReadyTTL, now: options.Now,
	}
	if err := service.requestJSON(ctx, http.MethodGet, "/plugin.json", nil, &service.Descriptor); err != nil {
		return nil, err
	}
	if err := validateDescriptor(service.Descriptor, address); err != nil {
		return nil, err
	}
	for _, capability := range service.Descriptor.Capabilities {
		if !containsString(capability.Hooks, "extractor") {
			continue
		}
		path := "/extract.schema.json?capability=" + url.QueryEscape(capability.Name)
		var schema map[string]any
		if err := service.requestJSON(ctx, http.MethodGet, path, nil, &schema); err != nil {
			return nil, err
		}
		if err := AssertSupportedJSONSchema(schema, "$"); err != nil {
			return nil, fmt.Errorf("plugin %s capability %s: %w", service.Descriptor.Name, capability.Name, err)
		}
		service.Schemas[capability.Name] = schema
	}
	if err := service.Probe(ctx); err != nil {
		return nil, err
	}
	return service, nil
}

func (service *RemoteService) requestJSON(
	ctx context.Context,
	method string,
	path string,
	body []byte,
	target any,
) error {
	requestContext, cancel := context.WithTimeout(ctx, service.timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, method, service.URL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "image/jpeg")
	}
	response, err := service.client.Do(request)
	if err != nil {
		return fmt.Errorf("request to %s failed: %w", request.URL, err)
	}
	limited := io.LimitReader(response.Body, service.maxBody+1)
	data, readErr := io.ReadAll(limited)
	closeErr := response.Body.Close()
	err = errors.Join(readErr, closeErr)
	if err != nil {
		return fmt.Errorf("read %s: %w", request.URL, err)
	}
	if int64(len(data)) > service.maxBody {
		return fmt.Errorf("response from %s exceeds %d bytes", request.URL, service.maxBody)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("request to %s failed: HTTP %d", request.URL, response.StatusCode)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", request.URL, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode %s: trailing JSON value", request.URL)
	}
	return nil
}

func validateDescriptor(descriptor RemoteDescriptor, address string) error {
	if descriptor.Name == "" || descriptor.Version == "" || descriptor.APIVersion == "" {
		return fmt.Errorf("invalid plugin descriptor from %s: name, version and apiVersion are required", address)
	}
	if len(descriptor.Capabilities) == 0 {
		return fmt.Errorf("invalid plugin descriptor from %s: capabilities are required", address)
	}
	if !NewSemVer(RemoteAPIVersion).Matches(NewSemVer(descriptor.APIVersion)) {
		return fmt.Errorf(
			"plugin %s from %s speaks apiVersion %s, gallery speaks %s",
			descriptor.Name, address, descriptor.APIVersion, RemoteAPIVersion,
		)
	}
	names := map[string]bool{}
	for _, capability := range descriptor.Capabilities {
		if capability.Name == "" || len(capability.Hooks) == 0 ||
			len(capability.MediaTypes) == 0 || capability.EntrySuffix == "" {
			return fmt.Errorf("plugin %s has an incomplete capability", descriptor.Name)
		}
		if names[capability.Name] {
			return fmt.Errorf("plugin %s declares capability %s twice", descriptor.Name, capability.Name)
		}
		names[capability.Name] = true
		if !strings.HasSuffix(capability.EntrySuffix, ".json") ||
			strings.ContainsAny(capability.EntrySuffix, `/\\`) ||
			capability.EntrySuffix == ".json" {
			return fmt.Errorf("plugin %s capability %s has unsafe entrySuffix %q", descriptor.Name, capability.Name, capability.EntrySuffix)
		}
		for _, hook := range capability.Hooks {
			if hook != "extractor" && hook != "database" {
				return fmt.Errorf("plugin %s capability %s has unsupported hook %s", descriptor.Name, capability.Name, hook)
			}
		}
		for _, field := range capability.Fields {
			if !safeRemotePath(field.From) || !safeRemotePath(field.To) ||
				(field.To != "plugin" && !strings.HasPrefix(field.To, "plugin.")) {
				return fmt.Errorf("plugin %s capability %s has unsafe field mapping %s to %s", descriptor.Name, capability.Name, field.From, field.To)
			}
		}
	}
	return nil
}

func AssertSupportedJSONSchema(schema map[string]any, path string) error {
	if schema == nil {
		return fmt.Errorf("schema at %s is not an object", path)
	}
	allowed := map[string]bool{
		"type": true, "required": true, "properties": true, "items": true,
		"minItems": true, "maxItems": true, "enum": true, "$schema": true,
		"title": true, "description": true,
	}
	for keyword := range schema {
		if !allowed[keyword] {
			return fmt.Errorf("schema at %s uses unsupported keyword %s", path, keyword)
		}
	}
	if declared, present := schema["type"]; present {
		value, ok := declared.(string)
		if !ok {
			return fmt.Errorf("schema at %s uses unsupported type %v", path, declared)
		}
		types := map[string]bool{
			"object": true, "array": true, "string": true, "number": true,
			"integer": true, "boolean": true, "null": true,
		}
		if !types[value] {
			return fmt.Errorf("schema at %s uses unsupported type %s", path, value)
		}
	}
	if properties, present := schema["properties"]; present {
		object, ok := properties.(map[string]any)
		if !ok {
			return fmt.Errorf("schema at %s.properties is not an object", path)
		}
		for name, child := range object {
			nested, ok := child.(map[string]any)
			if !ok {
				return fmt.Errorf("schema at %s.%s is not an object", path, name)
			}
			if err := AssertSupportedJSONSchema(nested, path+"."+name); err != nil {
				return err
			}
		}
	}
	if child, present := schema["items"]; present {
		nested, ok := child.(map[string]any)
		if !ok {
			return fmt.Errorf("schema at %s[] is not an object", path)
		}
		return AssertSupportedJSONSchema(nested, path+"[]")
	}
	return nil
}

func ValidateJSONSchema(value any, schema map[string]any, path string) error {
	if err := validateJSONType(value, schema["type"], path); err != nil {
		return err
	}
	if allowed, ok := schema["enum"].([]any); ok {
		matched := false
		for _, candidate := range allowed {
			left, leftNumber := numberFloat(candidate)
			right, rightNumber := numberFloat(value)
			if leftNumber && rightNumber && left == right || reflect.DeepEqual(candidate, value) {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("%s is not one of the allowed values", path)
		}
	}
	if array, ok := value.([]any); ok {
		minimum, _ := numberInt(schema["minItems"])
		maximum, hasMaximum := numberInt(schema["maxItems"])
		if minimum > 0 && len(array) < minimum {
			return fmt.Errorf("%s has %d items, at least %d required", path, len(array), minimum)
		}
		if hasMaximum && len(array) > maximum {
			return fmt.Errorf("%s has %d items, at most %d allowed", path, len(array), maximum)
		}
		if itemSchema, ok := schema["items"].(map[string]any); ok {
			for index, item := range array {
				if err := ValidateJSONSchema(item, itemSchema, fmt.Sprintf("%s[%d]", path, index)); err != nil {
					return err
				}
			}
		}
	}
	if object, ok := value.(map[string]any); ok {
		if required, ok := schema["required"].([]any); ok {
			for _, item := range required {
				name, _ := item.(string)
				if _, present := object[name]; !present {
					return fmt.Errorf("%s.%s is required", path, name)
				}
			}
		}
		if properties, ok := schema["properties"].(map[string]any); ok {
			for name, child := range properties {
				property, present := object[name]
				if !present {
					continue
				}
				if nested, ok := child.(map[string]any); ok {
					if err := ValidateJSONSchema(property, nested, path+"."+name); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func validateJSONType(value, expected any, path string) error {
	name, _ := expected.(string)
	if name == "" {
		return nil
	}
	valid := false
	switch name {
	case "object":
		_, valid = value.(map[string]any)
	case "array":
		_, valid = value.([]any)
	case "string":
		_, valid = value.(string)
	case "number":
		valid = finiteNumber(value)
	case "integer":
		if number, ok := numberFloat(value); ok {
			valid = math.Trunc(number) == number
		}
	case "boolean":
		_, valid = value.(bool)
	case "null":
		valid = value == nil
	}
	if !valid {
		return fmt.Errorf("%s is not a %s", path, name)
	}
	return nil
}

func finiteNumber(value any) bool {
	number, ok := numberFloat(value)
	return ok && !math.IsNaN(number) && !math.IsInf(number, 0)
}

func numberFloat(value any) (float64, bool) {
	switch number := value.(type) {
	case json.Number:
		value, err := number.Float64()
		return value, err == nil
	case float64:
		return number, true
	case float32:
		return float64(number), true
	case int:
		return float64(number), true
	case int64:
		return float64(number), true
	default:
		return 0, false
	}
}

func numberInt(value any) (int, bool) {
	number, ok := numberFloat(value)
	return int(number), ok
}

func safeRemotePath(path string) bool {
	if path == "" {
		return false
	}
	for _, segment := range strings.Split(path, ".") {
		if segment == "" || segment == "__proto__" || segment == "prototype" || segment == "constructor" {
			return false
		}
	}
	return true
}

func readRemotePath(source any, path string) (any, bool) {
	current := source
	for _, name := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[name]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func writeRemotePath(target map[string]any, path string, value any) error {
	if !safeRemotePath(path) || (path != "plugin" && !strings.HasPrefix(path, "plugin.")) {
		return fmt.Errorf("unsafe plugin field path %q", path)
	}
	parts := strings.Split(path, ".")
	current := target
	for _, name := range parts[:len(parts)-1] {
		child, exists := current[name]
		if !exists {
			nested := map[string]any{}
			current[name] = nested
			current = nested
			continue
		}
		nested, ok := child.(map[string]any)
		if !ok {
			return fmt.Errorf("plugin field path %q crosses a non-object", path)
		}
		current = nested
	}
	current[parts[len(parts)-1]] = value
	return nil
}

func (registry *Services) resolveDependencies() error {
	contexts := make([]*PluginContext, len(registry.services))
	byName := map[string]*RemoteService{}
	for index, service := range registry.services {
		contexts[index] = &PluginContext{Plugin: &Plugin{
			Name: service.Descriptor.Name, Version: service.Descriptor.Version,
			Requires: service.Descriptor.Requires, Environments: []string{"server"},
		}}
		byName[service.Descriptor.Name] = service
	}
	ordered, err := Resolve(contexts)
	if err != nil {
		return err
	}
	services := make([]*RemoteService, len(ordered))
	for index, item := range ordered {
		services[index] = byName[item.Plugin.Name]
	}
	registry.services = services
	return nil
}

func (registry *Services) writeCache() error {
	cache := serviceCache{}
	for _, service := range registry.services {
		cache.Services = append(cache.Services, cachedService{
			URL: service.URL, Descriptor: service.Descriptor, Schemas: service.Schemas,
		})
	}
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	return writeServiceCache(registry.options.CacheFile, data)
}

func readServiceCache(filename string) (serviceCache, error) {
	if filename == "" {
		return serviceCache{}, nil
	}
	data, err := os.ReadFile(filename)
	if os.IsNotExist(err) {
		return serviceCache{}, nil
	}
	if err != nil {
		return serviceCache{}, fmt.Errorf("read plugin cache %s: %w", filename, err)
	}
	var cache serviceCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return serviceCache{}, fmt.Errorf("decode plugin cache %s: %w", filename, err)
	}
	return cache, nil
}

func writeServiceCache(filename string, data []byte) (resultErr error) {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	handle, err := os.CreateTemp(dir, ".plugins-*")
	if err != nil {
		return err
	}
	temporary := handle.Name()
	succeeded := false
	defer func() {
		if !succeeded {
			resultErr = errors.Join(resultErr, os.Remove(temporary))
		}
	}()
	if _, err := handle.Write(data); err != nil {
		return errors.Join(err, handle.Close())
	}
	if err := handle.Sync(); err != nil {
		return errors.Join(err, handle.Close())
	}
	if err := handle.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, filename); err != nil {
		return err
	}
	succeeded = true
	return nil
}

func cachedRemoteService(value cachedService, options ServiceOptions) *RemoteService {
	return &RemoteService{
		URL: value.URL, Descriptor: value.Descriptor, Schemas: value.Schemas,
		client: options.Client, maxBody: options.MaxBody,
		timeout: options.Timeout, readyTTL: options.ReadyTTL, now: options.Now,
	}
}

func serviceDefaults(options ServiceOptions) ServiceOptions {
	if options.Timeout <= 0 {
		options.Timeout = 30 * time.Second
	}
	if options.ReadyTTL <= 0 {
		options.ReadyTTL = 5 * time.Second
	}
	if options.MaxBody <= 0 {
		options.MaxBody = 8 << 20
	}
	if options.Client == nil {
		options.Client = &http.Client{Timeout: options.Timeout}
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return options
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
