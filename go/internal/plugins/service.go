package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kronael/reveries/go/internal/atomicfile"
	"github.com/kronael/reveries/go/internal/common"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const RemoteAPIVersion = "1.0"

const discoveryTimeout = 5 * time.Second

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
	PreviewSize int           `json:"previewSize,omitempty"`
}

type RemoteDescriptor struct {
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	APIVersion   string             `json:"apiVersion"`
	Capabilities []RemoteCapability `json:"capabilities"`
}

type ServiceStatus struct {
	RegistrationFailed bool `json:"-"`

	Kind         string             `json:"kind"`
	Name         string             `json:"name,omitempty"`
	Version      string             `json:"version,omitempty"`
	URL          string             `json:"url"`
	APIVersion   string             `json:"apiVersion,omitempty"`
	Ready        bool               `json:"ready"`
	Cached       bool               `json:"cached,omitempty"`
	Error        string             `json:"error,omitempty"`
	HealthError  string             `json:"healthError,omitempty"`
	Warning      string             `json:"warning,omitempty"`
	Capabilities []RemoteCapability `json:"capabilities,omitempty"`
	Extensions   []ExtensionStatus  `json:"extensions,omitempty"`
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
	registry *ExtensionRegistry
	options  ServiceOptions
}

type RemoteService struct {
	URL        string
	Descriptor RemoteDescriptor
	Schemas    map[string]map[string]any
	Ready      bool
	Error      string
	Cached     bool

	compiled       map[string]*jsonschema.Schema
	discoveryError string
	client         *http.Client
	timeout        time.Duration
	maxBody        int64
	readyTTL       time.Duration
	now            func() time.Time
	readyUntil     time.Time
	probing        chan struct{}
	mu             sync.RWMutex
}

type serviceCache struct {
	Services []cachedService `json:"services"`
}

var errInvalidServiceCache = errors.New("invalid plugin descriptor cache")

type cachedService struct {
	URL        string                    `json:"url"`
	Descriptor RemoteDescriptor          `json:"descriptor"`
	Schemas    map[string]map[string]any `json:"schemas"`

	compiled map[string]*jsonschema.Schema
}

type registryContextKey struct{}

func WithRegistry(ctx context.Context, registry *ExtensionRegistry) context.Context {
	if registry == nil {
		return ctx
	}
	return context.WithValue(ctx, registryContextKey{}, registry)
}

func registryFromContext(ctx context.Context) *ExtensionRegistry {
	registry, _ := ctx.Value(registryContextKey{}).(*ExtensionRegistry)
	return registry
}

// RegistryFromContext returns the process registry installed by WithRegistry.
func RegistryFromContext(ctx context.Context) *ExtensionRegistry { return registryFromContext(ctx) }

func LoadServices(ctx context.Context, urls []string, options ServiceOptions) (*Services, error) {
	registry := registryFromContext(ctx)
	if registry == nil {
		registry = NewExtensionRegistry()
	}
	return LoadServicesInto(ctx, registry, urls, options)
}

func LoadServicesInto(
	ctx context.Context,
	registry *ExtensionRegistry,
	urls []string,
	options ServiceOptions,
) (*Services, error) {
	options = serviceDefaults(options)
	if registry == nil {
		return nil, errors.New("plugin registry is nil")
	}
	services := &Services{registry: registry, options: options}
	cached, err := readServiceCache(options.CacheFile)
	rebuild := errors.Is(err, errInvalidServiceCache)
	if err != nil && !rebuild {
		return nil, err
	}
	cacheByURL := map[string]cachedService{}
	for _, service := range cached.Services {
		cacheByURL[service.URL] = service
	}
	type discovery struct {
		address string
		service *RemoteService
		err     error
	}
	discovered := make([]discovery, len(urls))
	checkServices(len(urls), func(index int) {
		address := strings.TrimRight(urls[index], "/")
		service, err := loadRemoteService(ctx, address, options)
		discovered[index] = discovery{address, service, err}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, result := range discovered {
		address, service, loadErr := result.address, result.service, result.err
		if loadErr != nil {
			if value, ok := cacheByURL[address]; ok {
				service = cachedRemoteService(value, options)
				service.discoveryError = loadErr.Error()
			} else {
				registry.mu.Lock()
				registry.recordFailureLocked("service", nil, address, loadErr)
				registry.mu.Unlock()
				continue
			}
		}
		plugin := &Plugin{
			Name: service.Descriptor.Name, Version: service.Descriptor.Version,
			Environments: []string{"server"},
		}
		registry.mu.Lock()
		registerErr := registry.validateCapabilitiesLocked(service)
		if registerErr == nil {
			registerErr = registry.registerPluginLocked(plugin, "service", service)
		}
		if registerErr != nil {
			registry.recordFailureLocked("service", plugin, address, registerErr)
		}
		registry.mu.Unlock()
	}
	if options.CacheFile != "" {
		if err := services.writeCache(rebuild); err != nil {
			return nil, err
		}
	}
	return services, nil
}

// Stale lists the service URLs that run on a cached descriptor because the
// service did not answer. It may offer more by now.
func (registry *Services) Stale() []string {
	registry.registry.mu.RLock()
	defer registry.registry.mu.RUnlock()
	var stale []string
	for _, service := range registry.registry.services {
		if service.discoveryError != "" {
			stale = append(stale, service.URL)
		}
	}
	return stale
}

// Answering counts the services that have a fresh descriptor and are ready.
func (registry *Services) Answering(ctx context.Context) int {
	registry.registry.mu.RLock()
	services := slices.Clone(registry.registry.services)
	registry.registry.mu.RUnlock()
	count := 0
	for _, service := range services {
		if service.discoveryError == "" && service.Probe(ctx) == nil {
			count++
		}
	}
	return count
}

// Retry discovers again only the services that have no fresh descriptor yet.
func (registry *Services) Retry(ctx context.Context) error {
	pending := append(registry.registry.PendingServices(), registry.Stale()...)
	if len(pending) == 0 {
		return nil
	}
	_, err := LoadServicesInto(ctx, registry.registry, pending, registry.options)
	return err
}

// Pending lists the service URLs that still have no descriptor.
func (registry *Services) Pending() []string {
	return registry.registry.PendingServices()
}

func checkServices(count int, check func(int)) {
	var workers sync.WaitGroup
	width := min(count, 8)
	for worker := range width {
		workers.Go(func() {
			for index := worker; index < count; index += width {
				check(index)
			}
		})
	}
	workers.Wait()
}

func (registry *Services) Status() []ServiceStatus {
	registry.registry.mu.RLock()
	services := append([]*RemoteService(nil), registry.registry.services...)
	failed := append([]ServiceStatus(nil), registry.registry.failed...)
	registry.registry.mu.RUnlock()
	result := make([]ServiceStatus, 0, len(services)+len(failed))
	for _, service := range services {
		result = append(result, statusForService(service))
	}
	for _, status := range failed {
		if status.Kind == "service" {
			result = append(result, status)
		}
	}
	return result
}

func statusForService(service *RemoteService) ServiceStatus {
	service.mu.RLock()
	defer service.mu.RUnlock()
	return ServiceStatus{
		Kind: "service",
		Name: service.Descriptor.Name, Version: service.Descriptor.Version,
		URL: service.URL, APIVersion: service.Descriptor.APIVersion,
		Ready: service.Ready, Cached: service.Cached,
		HealthError: service.Error, Warning: service.discoveryError,
		Capabilities: append([]RemoteCapability{}, service.Descriptor.Capabilities...),
	}
}

func (registry *Services) Service(name string) (*RemoteService, bool) {
	registry.registry.mu.RLock()
	defer registry.registry.mu.RUnlock()
	for _, service := range registry.registry.services {
		if service.Descriptor.Name == name {
			return service, true
		}
	}
	return nil, false
}

func (service *RemoteService) Probe(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		service.mu.Lock()
		if service.now().Before(service.readyUntil) {
			ready, message := service.Ready, service.Error
			service.mu.Unlock()
			if !ready {
				return errors.New(message)
			}
			return nil
		}
		if service.probing == nil {
			service.probing = make(chan struct{})
			service.mu.Unlock()
			break
		}
		probing := service.probing
		service.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-probing:
		}
	}
	probeContext, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()
	var body any
	err := service.requestJSON(probeContext, http.MethodGet, "/ready", nil, &body)
	service.mu.Lock()
	defer service.mu.Unlock()
	close(service.probing)
	service.probing = nil
	if ctx.Err() != nil {
		return ctx.Err()
	}
	service.readyUntil = service.now().Add(service.readyTTL)
	if err != nil {
		service.Ready = false
		service.Error = err.Error()
		return err
	}
	service.Ready = true
	service.Error = ""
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
	schema, ok := service.compiled[capability]
	if !ok {
		return nil, fmt.Errorf("plugin %s has no capability %s", service.Descriptor.Name, capability)
	}
	path := "/extract?capability=" + url.QueryEscape(capability)
	var result any
	if err := service.requestJSON(ctx, http.MethodPost, path, preview, &result); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		service.mu.Lock()
		service.Ready = false
		service.Error = err.Error()
		service.readyUntil = time.Time{}
		service.mu.Unlock()
		return nil, err
	}
	if err := schema.Validate(result); err != nil {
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
	discoveryContext, cancel := context.WithTimeout(ctx, min(options.Timeout, discoveryTimeout))
	defer cancel()
	service := &RemoteService{
		URL: address, Schemas: map[string]map[string]any{},
		compiled: map[string]*jsonschema.Schema{},
		client:   options.Client, maxBody: options.MaxBody,
		timeout: options.Timeout, readyTTL: options.ReadyTTL, now: options.Now,
	}
	if err := service.requestJSON(discoveryContext, http.MethodGet, "/plugin.json", nil, &service.Descriptor); err != nil {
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
		if err := service.requestJSON(discoveryContext, http.MethodGet, path, nil, &schema); err != nil {
			return nil, err
		}
		compiled, err := compileSchema(schema)
		if err != nil {
			return nil, fmt.Errorf("plugin %s capability %s: %w", service.Descriptor.Name, capability.Name, err)
		}
		service.Schemas[capability.Name] = schema
		service.compiled[capability.Name] = compiled
	}
	// The descriptor remains registered when its health check fails.
	_ = service.Probe(discoveryContext)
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
	address, err := url.Parse(service.URL)
	if err != nil {
		return err
	}
	endpoint, err := url.Parse(path)
	if err != nil {
		return err
	}
	address = address.JoinPath(endpoint.Path)
	if endpoint.RawQuery != "" {
		if address.RawQuery != "" {
			address.RawQuery += "&"
		}
		address.RawQuery += endpoint.RawQuery
	}
	request, err := http.NewRequestWithContext(requestContext, method, address.String(), bytes.NewReader(body))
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
	if !compatibleAPIVersion(descriptor.APIVersion) {
		return fmt.Errorf(
			"plugin %s from %s speaks apiVersion %s, gallery speaks %s",
			descriptor.Name, address, descriptor.APIVersion, RemoteAPIVersion,
		)
	}
	names := map[string]bool{}
	suffixes := map[string]string{}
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
		if isReservedSuffix(capability.EntrySuffix) {
			return fmt.Errorf("plugin %s capability %s entrySuffix %s is reserved for the gallery", descriptor.Name, capability.Name, capability.EntrySuffix)
		}
		if owner, exists := suffixes[metaKey(capability.EntrySuffix)]; exists {
			return fmt.Errorf(
				"plugin %s capabilities %s and %s declare entrySuffix %s",
				descriptor.Name, owner, capability.Name, capability.EntrySuffix,
			)
		}
		suffixes[metaKey(capability.EntrySuffix)] = capability.Name
		hooks := map[string]bool{}
		for _, hook := range capability.Hooks {
			if hook != "extractor" && hook != "database" {
				return fmt.Errorf("plugin %s capability %s has unsupported hook %s", descriptor.Name, capability.Name, hook)
			}
			if hooks[hook] {
				return fmt.Errorf("plugin %s capability %s declares hook %s twice", descriptor.Name, capability.Name, hook)
			}
			hooks[hook] = true
		}
		mediaTypes := map[string]bool{}
		for _, mediaType := range capability.MediaTypes {
			if mediaType == "" {
				return fmt.Errorf("plugin %s capability %s has an empty media type", descriptor.Name, capability.Name)
			}
			if mediaTypes[mediaType] {
				return fmt.Errorf("plugin %s capability %s declares media type %s twice", descriptor.Name, capability.Name, mediaType)
			}
			mediaTypes[mediaType] = true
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

func (registry *ExtensionRegistry) validateCapabilitiesLocked(service *RemoteService) error {
	for _, registered := range registry.plugins {
		if registered.Plugin.Name == service.Descriptor.Name {
			replacing := false
			for _, current := range registry.services {
				if current.Descriptor.Name == service.Descriptor.Name && current.URL == service.URL {
					replacing = true
					break
				}
			}
			if replacing {
				break
			}
			return nil
		}
	}
	names := map[string]string{}
	suffixes := map[string]string{}
	fields := registry.databaseFieldsLocked(service)
	for _, registered := range registry.services {
		if registered.Descriptor.Name == service.Descriptor.Name && registered.URL == service.URL {
			continue
		}
		for _, capability := range registered.Descriptor.Capabilities {
			owner := registered.Descriptor.Name + "." + capability.Name
			names[capability.Name] = owner
			suffixes[metaKey(capability.EntrySuffix)] = owner
		}
	}
	for _, capability := range service.Descriptor.Capabilities {
		if owner, exists := names[capability.Name]; exists {
			return fmt.Errorf(
				"plugin %s capability %s is already declared by %s",
				service.Descriptor.Name, capability.Name, owner,
			)
		}
		if owner, exists := suffixes[metaKey(capability.EntrySuffix)]; exists {
			return fmt.Errorf(
				"plugin %s capability %s entrySuffix %s is already owned by %s",
				service.Descriptor.Name, capability.Name, capability.EntrySuffix, owner,
			)
		}
		if containsString(capability.Hooks, "database") {
			owner := service.Descriptor.Name + "." + capability.Name
			for _, field := range capability.Fields {
				claim := fieldOwner{strings.Split(field.To, "."), owner}
				if err := checkFieldOwner(fields, claim); err != nil {
					return err
				}
				fields = append(fields, claim)
			}
		}
	}
	return nil
}

type fieldOwner struct {
	path  []string
	owner string
}

func (registry *ExtensionRegistry) databaseFieldsLocked(replaced *RemoteService) []fieldOwner {
	var fields []fieldOwner
	for _, extension := range registry.extensions {
		if extension.kind == "database" && serverEnvironment(extension.plugin) {
			fields = append(fields, fieldOwner{
				[]string{"plugin", extension.name}, extension.plugin.Name + "." + extension.name,
			})
		}
	}
	for _, service := range registry.services {
		if replaced != nil && service.URL == replaced.URL &&
			service.Descriptor.Name == replaced.Descriptor.Name {
			continue
		}
		for _, capability := range service.Descriptor.Capabilities {
			if containsString(capability.Hooks, "database") {
				for _, field := range capability.Fields {
					fields = append(fields, fieldOwner{
						strings.Split(field.To, "."), service.Descriptor.Name + "." + capability.Name,
					})
				}
			}
		}
	}
	return fields
}

func checkFieldOwner(fields []fieldOwner, claim fieldOwner) error {
	for _, field := range fields {
		length := min(len(claim.path), len(field.path))
		if slices.Equal(claim.path[:length], field.path[:length]) {
			return fmt.Errorf("plugin %s field %s overlaps field %s owned by plugin %s",
				claim.owner, strings.Join(claim.path, "."), strings.Join(field.path, "."), field.owner)
		}
	}
	return nil
}

// noLoader keeps a plugin's schema from reading files and URLs.
type noLoader struct{}

func (noLoader) Load(address string) (any, error) {
	return nil, fmt.Errorf("a plugin schema may not load %s", address)
}

func compileSchema(schema map[string]any) (*jsonschema.Schema, error) {
	if schema == nil {
		return nil, errors.New("schema is not an object")
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(noLoader{})
	const address = "mem:///extract.schema.json"
	if err := compiler.AddResource(address, schema); err != nil {
		return nil, err
	}
	return compiler.Compile(address)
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

func compatibleAPIVersion(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) < 1 || len(parts) > 3 || parts[0] != "1" {
		return false
	}
	for _, part := range parts[1:] {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func (registry *Services) writeCache(rebuild bool) error {
	registry.registry.cacheMutex.Lock()
	defer registry.registry.cacheMutex.Unlock()
	cache := serviceCache{}
	registry.registry.mu.RLock()
	for _, service := range registry.registry.services {
		cache.Services = append(cache.Services, cachedService{
			URL: service.URL, Descriptor: service.Descriptor, Schemas: service.Schemas,
		})
	}
	registry.registry.mu.RUnlock()
	if len(cache.Services) == 0 && !rebuild {
		return nil
	}
	data, err := json.Marshal(cache)
	if err != nil {
		return err
	}
	if written, err := os.ReadFile(registry.options.CacheFile); err == nil && bytes.Equal(written, data) {
		return nil
	}
	return atomicfile.WriteFile(registry.options.CacheFile, data, 0o600)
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
		return serviceCache{}, errInvalidServiceCache
	}
	for index, entry := range cache.Services {
		if validateDescriptor(entry.Descriptor, entry.URL) != nil {
			return serviceCache{}, errInvalidServiceCache
		}
		compiled := map[string]*jsonschema.Schema{}
		for _, capability := range entry.Descriptor.Capabilities {
			if !containsString(capability.Hooks, "extractor") {
				continue
			}
			schema, err := compileSchema(entry.Schemas[capability.Name])
			if err != nil {
				return serviceCache{}, errInvalidServiceCache
			}
			compiled[capability.Name] = schema
		}
		cache.Services[index].compiled = compiled
	}
	return cache, nil
}

func cachedRemoteService(value cachedService, options ServiceOptions) *RemoteService {
	return &RemoteService{
		URL: value.URL, Descriptor: value.Descriptor, Schemas: value.Schemas,
		Cached: true, compiled: value.compiled,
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
		options.Client = common.LocalInferenceClient(options.Timeout)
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
