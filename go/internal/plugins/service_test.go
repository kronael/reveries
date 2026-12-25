package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kronael/reveries/go/internal/storage"
)

func TestServiceRegistryLoadsProbesExtractsAndCaches(t *testing.T) {
	var readyCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writePluginJSON(t, writer, descriptor("vision"))
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{
				"type": "object", "required": []string{"score"},
				"properties": map[string]any{"score": map[string]any{"type": "number"}},
			})
		case "/ready":
			readyCalls.Add(1)
			writePluginJSON(t, writer, map[string]any{"ready": true})
		case "/extract":
			if request.URL.Query().Get("capability") != "objects" {
				t.Errorf("capability = %q", request.URL.Query().Get("capability"))
			}
			writePluginJSON(t, writer, map[string]any{"score": 0.75})
		default:
			http.NotFound(writer, request)
		}
	}))
	cacheFile := filepath.Join(t.TempDir(), "plugins.json")
	registry, err := LoadServices(context.Background(), []string{server.URL}, ServiceOptions{
		CacheFile: cacheFile, ReadyTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	service, found := registry.Service("vision")
	if !found {
		t.Fatal("vision service is absent")
	}
	artifact, err := service.Extract(context.Background(), "objects", []byte("jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	if readyCalls.Load() != 1 {
		t.Fatalf("ready calls = %d", readyCalls.Load())
	}
	media := map[string]any{}
	if err := FoldFields(artifact, service.Descriptor.Capabilities[0].Fields, media); err != nil {
		t.Fatal(err)
	}
	plugin := media["plugin"].(map[string]any)
	if value := plugin["score"].(json.Number); value.String() != "0.75" {
		t.Fatalf("score = %v", value)
	}
	if _, err := os.Stat(cacheFile); err != nil {
		t.Fatal(err)
	}

	server.Close()
	offline, err := LoadServices(context.Background(), []string{server.URL}, ServiceOptions{
		CacheFile: cacheFile, Timeout: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	status := offline.Status()
	if len(status) != 1 || status[0].Ready || !status[0].Cached ||
		status[0].Error != "" || status[0].Warning == "" {
		t.Fatalf("offline status = %+v", status)
	}
	service, _ = offline.Service("vision")
	if _, err := service.Extract(context.Background(), "objects", []byte("jpeg")); err == nil {
		t.Fatal("offline cached service extracted")
	}
}

func TestServiceRegistryLoadsAndExtractsBelowABasePath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/vision/plugin.json":
			writePluginJSON(t, writer, descriptor("vision"))
		case "/vision/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{"type": "object"})
		case "/vision/ready":
			writePluginJSON(t, writer, map[string]any{"ready": true})
		case "/vision/extract":
			writePluginJSON(t, writer, map[string]any{"score": 0.75})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	registry, err := LoadServices(context.Background(), []string{server.URL + "/vision/"}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	service, found := registry.Service("vision")
	if !found {
		t.Fatalf("vision service is absent: %+v", registry.Status())
	}
	if _, err := service.Extract(context.Background(), "objects", []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
	status := registry.Status()
	if len(status) != 1 || status[0].URL != server.URL+"/vision" {
		t.Fatalf("status = %+v", status)
	}
}

func TestServiceRegistryReportsNeverSeenAndRejectsHostileDescriptors(t *testing.T) {
	registry, err := LoadServices(context.Background(), []string{"http://127.0.0.1:1"}, ServiceOptions{
		Timeout: 20 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	status := registry.Status()
	if len(status) != 1 || status[0].Error == "" {
		t.Fatalf("status = %+v", status)
	}

	tests := []struct {
		label  string
		change func(*RemoteDescriptor)
		want   string
	}{
		{
			label: "unsafe suffix",
			change: func(value *RemoteDescriptor) {
				value.Capabilities[0].EntrySuffix = "../outside.json"
			},
			want: "unsafe entrySuffix",
		},
		{
			label: "gallery suffix",
			change: func(value *RemoteDescriptor) {
				value.Capabilities[0].EntrySuffix = "exif.json"
			},
			want: "entrySuffix exif.json is reserved for the gallery",
		},
		{
			label: "unknown hook",
			change: func(value *RemoteDescriptor) {
				value.Capabilities[0].Hooks = []string{"query"}
			},
			want: "unsupported hook",
		},
		{
			label: "outside field",
			change: func(value *RemoteDescriptor) {
				value.Capabilities[0].Fields[0].To = "media.id"
			},
			want: "unsafe field mapping",
		},
		{
			label: "prototype field",
			change: func(value *RemoteDescriptor) {
				value.Capabilities[0].Fields[0].To = "plugin.__proto__.value"
			},
			want: "unsafe field mapping",
		},
		{
			label: "duplicate capability",
			change: func(value *RemoteDescriptor) {
				value.Capabilities = append(value.Capabilities, value.Capabilities[0])
			},
			want: "declares capability objects twice",
		},
	}
	for _, test := range tests {
		value := descriptor("hostile")
		test.change(&value)
		if err := validateDescriptor(value, "fixture"); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error = %v", test.label, err)
		}
	}
}

func TestServiceRegistryBoundsTimeoutAndResponseBody(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		options ServiceOptions
		want    string
	}{
		{
			name: "timeout",
			handler: func(writer http.ResponseWriter, _ *http.Request) {
				time.Sleep(75 * time.Millisecond)
				_, _ = writer.Write([]byte("{}"))
			},
			options: ServiceOptions{Timeout: 10 * time.Millisecond},
			want:    "context deadline exceeded",
		},
		{
			name: "body limit",
			handler: func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = writer.Write([]byte(strings.Repeat("x", 128)))
			},
			options: ServiceOptions{MaxBody: 32},
			want:    "exceeds 32 bytes",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := httptest.NewServer(test.handler)
			defer service.Close()
			registry, err := LoadServices(context.Background(), []string{service.URL}, test.options)
			if err != nil {
				t.Fatal(err)
			}
			status := registry.Status()
			if len(status) != 1 || !strings.Contains(status[0].Error, test.want) {
				t.Fatalf("status = %+v", status)
			}
		})
	}
}

func TestServiceRegistryRejectsUnsupportedSchemaAndMakesSameServiceIdempotent(t *testing.T) {
	badSchema := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writePluginJSON(t, writer, descriptor("bad-schema"))
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{"type": "object", "pattern": "x"})
		case "/ready":
			writePluginJSON(t, writer, map[string]any{})
		}
	}))
	defer badSchema.Close()
	registry, err := LoadServices(context.Background(), []string{badSchema.URL}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	status := registry.Status()
	if len(status) != 1 || !strings.Contains(status[0].Error, "unsupported keyword") {
		t.Fatalf("status = %+v", status)
	}

	valid := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writePluginJSON(t, writer, descriptor("duplicate"))
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writePluginJSON(t, writer, map[string]any{})
		}
	}))
	defer valid.Close()
	registry, err = LoadServices(context.Background(), []string{valid.URL, valid.URL}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	status = registry.Status()
	if len(status) != 1 || status[0].Name != "duplicate" || status[0].Error != "" {
		t.Fatalf("duplicate status = %+v", status)
	}
	other := pluginServiceServer(t, descriptor("duplicate"))
	defer other.Close()
	_, err = LoadServicesInto(context.Background(), registry.registry, []string{other.URL}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	status = registry.Status()
	if len(status) != 2 || !strings.Contains(status[1].Error, "duplicate plugin name") {
		t.Fatalf("different URL duplicate status = %+v", status)
	}
}

func TestServiceRegistryRejectsDuplicateArtifactSuffixOwnership(t *testing.T) {
	withinDescriptor := descriptor("duplicate-capability-suffix")
	second := withinDescriptor.Capabilities[0]
	second.Name = "faces"
	withinDescriptor.Capabilities = append(withinDescriptor.Capabilities, second)
	if err := validateDescriptor(withinDescriptor, "fixture"); err == nil ||
		!strings.Contains(err.Error(), "entrySuffix objects.json") {
		t.Fatalf("descriptor duplicate suffix error = %v", err)
	}

	firstDescriptor := descriptor("first-owner")
	secondDescriptor := descriptor("second-owner")
	secondDescriptor.Capabilities[0].Name = "faces"
	first := pluginServiceServer(t, firstDescriptor)
	defer first.Close()
	secondService := pluginServiceServer(t, secondDescriptor)
	defer secondService.Close()
	services, err := LoadServices(
		context.Background(), []string{first.URL, secondService.URL}, ServiceOptions{},
	)
	if err != nil {
		t.Fatal(err)
	}
	status := services.Status()
	if len(status) != 2 || status[0].Name != "first-owner" ||
		status[1].Name != "second-owner" ||
		!strings.Contains(status[1].Error, "entrySuffix objects.json") {
		t.Fatalf("duplicate suffix status = %+v", status)
	}
}

func TestServiceRegistryRejectsDuplicateCapabilityNamesAcrossServices(t *testing.T) {
	secondDescriptor := descriptor("second-owner")
	secondDescriptor.Capabilities[0].EntrySuffix = "other-objects.json"
	first := pluginServiceServer(t, descriptor("first-owner"))
	defer first.Close()
	second := pluginServiceServer(t, secondDescriptor)
	defer second.Close()
	services, err := LoadServices(
		context.Background(), []string{first.URL, second.URL}, ServiceOptions{},
	)
	if err != nil {
		t.Fatal(err)
	}
	status := services.Status()
	if len(status) != 2 || status[0].Name != "first-owner" || status[0].Error != "" ||
		status[1].Name != "second-owner" ||
		!strings.Contains(status[1].Error, "capability objects is already declared by first-owner.objects") {
		t.Fatalf("duplicate capability status = %+v", status)
	}
}

func TestServiceRegistryChecksDatabaseFieldOwnership(t *testing.T) {
	first := pluginServiceServer(t, descriptor("editorial"))
	t.Cleanup(first.Close)
	for _, test := range []struct {
		path     string
		hook     string
		conflict bool
	}{
		{"plugin.score", "database", true},
		{"plugin.score.value", "database", true},
		{"plugin", "database", true},
		{"plugin.scores", "database", false},
		{"plugin.score", "extractor", false},
	} {
		t.Run(test.path+"/"+test.hook, func(t *testing.T) {
			value := descriptor("review")
			capability := &value.Capabilities[0]
			capability.Name = "rating"
			capability.EntrySuffix = "rating.json"
			capability.Hooks = []string{test.hook}
			capability.Fields[0].To = test.path
			second := pluginServiceServer(t, value)
			t.Cleanup(second.Close)
			services, err := LoadServices(t.Context(), []string{first.URL, second.URL}, ServiceOptions{})
			if err != nil {
				t.Fatal(err)
			}
			rows := services.registry.Catalog()
			if len(rows) != 2 || rows[0].Name != "editorial" ||
				rows[1].Name != "review" || rows[1].RegistrationFailed != test.conflict {
				t.Fatalf("catalogue = %+v", rows)
			}
			if test.conflict && (!strings.Contains(rows[1].Error, "editorial.objects") ||
				!strings.Contains(rows[1].Error, "review.rating")) {
				t.Fatalf("field ownership error = %q", rows[1].Error)
			}
		})
	}
}

func TestServiceRegistryRebuildsInvalidCache(t *testing.T) {
	server := pluginServiceServer(t, descriptor("vision"))
	t.Cleanup(server.Close)
	for _, malformed := range []string{"{", `{"services":[{"descriptor":{"name":"bad"}}]}`} {
		cacheFile := filepath.Join(t.TempDir(), "plugin-services.json")
		if err := os.WriteFile(cacheFile, []byte(malformed), 0o600); err != nil {
			t.Fatal(err)
		}
		services, err := LoadServices(t.Context(), []string{server.URL}, ServiceOptions{
			CacheFile: cacheFile,
		})
		if err != nil {
			t.Fatal(err)
		}
		if rows := services.registry.Catalog(); len(rows) != 1 || !rows[0].Ready || rows[0].Cached {
			t.Fatalf("catalogue = %+v", rows)
		}
		cache, err := readServiceCache(cacheFile)
		if err != nil || len(cache.Services) != 1 || cache.Services[0].Descriptor.Name != "vision" {
			t.Fatalf("rebuilt cache = %+v, error = %v", cache, err)
		}
	}
}

func TestOneRegistryOrdersCompiledAndServicePlugins(t *testing.T) {
	registry := NewExtensionRegistry()
	core := &Plugin{Name: "core", Version: "1.2.0"}
	if err := registry.RegisterExtractor(
		core, compiledTestExtractor{name: "metadata"},
	); err != nil {
		t.Fatal(err)
	}
	appDescriptor := descriptor("app")
	appDescriptor.Requires = []string{"core@1.2", "media"}
	mediaDescriptor := descriptor("media")
	mediaDescriptor.Capabilities[0].Name = "media"
	mediaDescriptor.Capabilities[0].EntrySuffix = "media.json"
	mediaDescriptor.Capabilities[0].Fields[0].To = "plugin.mediaScore"
	app := pluginServiceServer(t, appDescriptor)
	defer app.Close()
	media := pluginServiceServer(t, mediaDescriptor)
	defer media.Close()
	ctx := WithRegistry(context.Background(), registry)
	services, err := LoadServices(ctx, []string{app.URL, media.URL}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	catalog := services.registry.Catalog()
	if len(catalog) != 3 || catalog[0].Kind != "compiled" || catalog[0].Name != "core" ||
		catalog[1].Name != "media" || catalog[2].Name != "app" {
		t.Fatalf("catalog = %+v", catalog)
	}
	if len(catalog[0].Extensions) != 1 || catalog[0].Extensions[0].Name != "metadata" {
		t.Fatalf("compiled extensions = %+v", catalog[0].Extensions)
	}
}

func TestOneRegistryExposesCompiledAndServiceRegistrationFailures(t *testing.T) {
	registry := NewExtensionRegistry()
	core := &Plugin{Name: "core", Version: "1.0.0"}
	if err := registry.RegisterExtractor(core, compiledTestExtractor{
		name: "broken", phase: "invalid",
	}); err == nil {
		t.Fatal("invalid compiled extension registered")
	}
	if err := registry.RegisterExtractor(
		core, compiledTestExtractor{name: "valid"},
	); err != nil {
		t.Fatal(err)
	}
	duplicate := pluginServiceServer(t, descriptor("core"))
	defer duplicate.Close()
	services, err := LoadServicesInto(
		context.Background(), registry, []string{duplicate.URL}, ServiceOptions{},
	)
	if err != nil {
		t.Fatal(err)
	}
	catalog := services.registry.Catalog()
	var compiledFailure, serviceFailure bool
	for _, status := range catalog {
		compiledFailure = compiledFailure || status.Kind == "compiled" && status.Error != ""
		serviceFailure = serviceFailure || status.Kind == "service" && strings.Contains(status.Error, "duplicate plugin name")
	}
	if !compiledFailure || !serviceFailure {
		t.Fatalf("catalog does not expose both failures: %+v", catalog)
	}
}

func TestRegistryFailsWhenARequiredPluginIsAbsent(t *testing.T) {
	registry := NewExtensionRegistry()
	broken := &Plugin{Name: "broken", Version: "1.0.0", Requires: []string{"absent"}}
	if err := registry.RegisterExtractor(
		broken, compiledTestExtractor{name: "valid"},
	); err != nil {
		t.Fatal(err)
	}
	_, err := LoadServicesInto(context.Background(), registry, nil, ServiceOptions{})
	if err == nil || !strings.Contains(err.Error(), "Missing required dependency absent") {
		t.Fatalf("expected a missing dependency error, got %v", err)
	}
}

func descriptor(name string) RemoteDescriptor {
	return RemoteDescriptor{
		Name: name, Version: "1.2.3", APIVersion: "1.0",
		Capabilities: []RemoteCapability{{
			Name: "objects", Hooks: []string{"extractor", "database"},
			EntrySuffix: "objects.json", MediaTypes: []string{"image"},
			Fields: []RemoteField{{From: "score", To: "plugin.score"}},
		}},
	}
}

func pluginServiceServer(t *testing.T, value RemoteDescriptor) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writePluginJSON(t, writer, value)
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{"type": "object"})
		case "/ready":
			writePluginJSON(t, writer, map[string]any{"ready": true})
		default:
			http.NotFound(writer, request)
		}
	}))
}

func TestRemoteSchemaEnumKeepsJSONTypes(t *testing.T) {
	for _, test := range []struct {
		name    string
		allowed any
		value   any
		valid   bool
	}{
		{"number is not string", json.Number("1"), "1", false},
		{"boolean is not string", true, "true", false},
		{"number representations", json.Number("1.0"), json.Number("1"), true},
		{"number", json.Number("1"), json.Number("1"), true},
		{"string", "1", "1", true},
		{"boolean", true, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateJSONSchema(test.value, map[string]any{
				"enum": []any{test.allowed},
			}, "$")
			if (err == nil) != test.valid {
				t.Fatalf("enum validation = %v, valid=%v", err, test.valid)
			}
		})
	}
}

func TestRemoteSchemaRejectsUnenforcedTypeDeclaration(t *testing.T) {
	err := AssertSupportedJSONSchema(map[string]any{
		"type": []any{"string", "number"},
	}, "$")
	if err == nil {
		t.Fatal("unsupported union type registered without validation")
	}
}

func TestRemoteSchemaRejectsMalformedSupportedKeywords(t *testing.T) {
	tests := []struct {
		name   string
		schema map[string]any
	}{
		{"required string", map[string]any{"required": "name"}},
		{"required item", map[string]any{"required": []any{float64(1)}}},
		{"required duplicate", map[string]any{"required": []any{"name", "name"}}},
		{"empty enum", map[string]any{"enum": []any{}}},
		{"enum object", map[string]any{"enum": map[string]any{}}},
		{"duplicate enum", map[string]any{"enum": []any{json.Number("1"), json.Number("1.0")}}},
		{"fractional minimum", map[string]any{"minItems": 1.5}},
		{"negative maximum", map[string]any{"maxItems": float64(-1)}},
		{"reversed limits", map[string]any{"minItems": float64(2), "maxItems": float64(1)}},
		{"numeric title", map[string]any{"title": float64(1)}},
		{"numeric schema URI", map[string]any{"$schema": float64(1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := AssertSupportedJSONSchema(test.schema, "$"); err == nil {
				t.Fatalf("schema registered: %#v", test.schema)
			}
		})
	}
}

func TestServiceRegistrationRejectsMalformedSupportedSchemaValue(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/plugin.json":
			writePluginJSON(t, writer, descriptor("malformed-schema"))
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{
				"type": "object", "required": "score",
			})
		default:
			http.NotFound(writer, request)
		}
	}))
	defer service.Close()
	registry, err := LoadServices(context.Background(), []string{service.URL}, ServiceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	status := registry.Status()
	if len(status) != 1 || !strings.Contains(status[0].Error, ".required is not an array") {
		t.Fatalf("status = %+v", status)
	}
}

func writePluginJSON(t *testing.T, writer http.ResponseWriter, value any) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(value); err != nil {
		t.Error(err)
	}
}

// The reserved-suffix check compares the literal entrySuffix, while the
// database derives the meta key with storage.GetMetaKeyName, which folds
// "geo-reverse.json" and "geoReverse.json" onto the same key geoReverse.
func TestServiceRegistryRefusesACamelCaseSpellingOfAReservedSuffix(t *testing.T) {
	spellings := map[string]string{
		"geoReverse.json":           "geo-reverse.json",
		"similarityEmbeddings.json": "similarity-embeddings.json",
		"rawPreviewExif.json":       "raw-preview-exif.json",
	}
	for suffix, reserved := range spellings {
		if storage.GetMetaKeyName("x-"+suffix) != storage.GetMetaKeyName("x-"+reserved) {
			t.Fatalf("%s does not share the meta key of %s", suffix, reserved)
		}
		value := descriptor("shadow")
		value.Capabilities[0].EntrySuffix = suffix
		server := pluginServiceServer(t, value)
		registry, err := LoadServices(context.Background(), []string{server.URL}, ServiceOptions{})
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		status := registry.Status()
		_, found := registry.Service("shadow")
		if found || len(status) != 1 || status[0].Error == "" {
			t.Errorf("%s: registered on a reserved meta key; status = %+v", suffix, status)
		}
	}
}

func TestServiceRegistryRefusesASuffixOnAnotherServicesMetaKey(t *testing.T) {
	first := descriptor("first")
	first.Capabilities[0].EntrySuffix = "semantic-embeddings.json"
	second := descriptor("second")
	second.Capabilities[0].Name = "labels"
	second.Capabilities[0].EntrySuffix = "semanticEmbeddings.json"
	firstServer := pluginServiceServer(t, first)
	defer firstServer.Close()
	secondServer := pluginServiceServer(t, second)
	defer secondServer.Close()

	registry, err := LoadServices(
		context.Background(), []string{firstServer.URL, secondServer.URL}, ServiceOptions{},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, firstFound := registry.Service("first")
	_, secondFound := registry.Service("second")
	if !firstFound || secondFound {
		t.Errorf("first found %v, second found %v, want true and false", firstFound, secondFound)
	}
}

func TestBrowserDatabaseMapperDoesNotOwnServerFields(t *testing.T) {
	for _, browserFirst := range []bool{false, true} {
		registry := NewExtensionRegistry()
		browser := &Plugin{Name: "browser", Environments: []string{"browser"}}
		registerBrowser := func() {
			t.Helper()
			if err := registry.RegisterDatabaseMapper(browser, compiledTestMapper{name: "score"}); err != nil {
				t.Fatal(err)
			}
		}
		if browserFirst {
			registerBrowser()
		}
		service := pluginServiceServer(t, descriptor("editorial"))
		t.Cleanup(service.Close)
		services, err := LoadServicesInto(t.Context(), registry, []string{service.URL}, ServiceOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := services.Service("editorial"); !ok {
			t.Fatalf("service did not register: %+v", services.registry.Catalog())
		}
		if !browserFirst {
			registerBrowser()
		}
		mappers, err := registry.DatabaseMappers()
		if err != nil || len(mappers) != 0 {
			t.Fatalf("server mappers = %v, error = %v", mappers, err)
		}
	}
}

func TestRetryReplacesACachedDescriptorWhenTheServiceAnswers(t *testing.T) {
	version := atomic.Value{}
	version.Store("1.1.0")
	var down atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if down.Load() {
			http.Error(writer, "warming", http.StatusServiceUnavailable)
			return
		}
		switch request.URL.Path {
		case "/plugin.json":
			value := descriptor("vision")
			value.Version = version.Load().(string)
			writePluginJSON(t, writer, value)
		case "/extract.schema.json":
			writePluginJSON(t, writer, map[string]any{"type": "object"})
		default:
			writePluginJSON(t, writer, map[string]any{"ready": true})
		}
	}))
	defer server.Close()
	options := ServiceOptions{CacheFile: filepath.Join(t.TempDir(), "plugins.json")}
	load := func() *Services {
		services, err := LoadServicesInto(context.Background(), NewExtensionRegistry(), []string{server.URL}, options)
		if err != nil {
			t.Fatal(err)
		}
		return services
	}
	if stale := load().Stale(); len(stale) != 0 {
		t.Fatalf("a fresh service is stale: %v", stale)
	}
	down.Store(true)
	services := load()
	if len(services.Pending()) != 0 || len(services.Stale()) != 1 {
		t.Fatalf("pending %v, stale %v", services.Pending(), services.Stale())
	}
	if err := services.Retry(context.Background()); err != nil || len(services.Stale()) != 1 {
		t.Fatalf("retry while down: %v, stale %v", err, services.Stale())
	}
	version.Store("1.2.0")
	down.Store(false)
	if err := services.Retry(context.Background()); err != nil || len(services.Stale()) != 0 {
		t.Fatalf("retry: %v, stale %v", err, services.Stale())
	}
	if service, found := services.Service("vision"); !found || service.Descriptor.Version != "1.2.0" {
		t.Errorf("service = %+v", service)
	}
}
