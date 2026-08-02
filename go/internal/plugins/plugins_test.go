package plugins

import (
	"math"
	"reflect"
	"testing"
)

func TestSemVerParsesLeadingDigits(t *testing.T) {
	tests := []struct {
		version  string
		major    float64
		minor    float64
		patch    float64
		hasMinor bool
		hasPatch bool
	}{
		{version: "", major: 1},
		{version: "abc", major: 1},
		{version: "v1.2", major: 1},
		{version: ".1", major: 1},
		{version: "1", major: 1},
		{version: "0.0.0", hasMinor: true, hasPatch: true},
		{version: "1.2", major: 1, minor: 2, hasMinor: true},
		{version: "1.2.3", major: 1, minor: 2, patch: 3, hasMinor: true, hasPatch: true},
		{version: "01.02.03", major: 1, minor: 2, patch: 3, hasMinor: true, hasPatch: true},
		{version: "1.2.3-beta", major: 1, minor: 2, patch: 3, hasMinor: true, hasPatch: true},
		{version: "1.2.3.4", major: 1, minor: 2, patch: 3, hasMinor: true, hasPatch: true},
		{version: "1.", major: 1},
		{version: "1e3", major: 1},
		{version: "10.0.0", major: 10, hasMinor: true, hasPatch: true},
	}

	for _, test := range tests {
		version := NewSemVer(test.version)
		if version.Major != test.major || version.Minor != test.minor ||
			version.Patch != test.patch {
			t.Errorf(
				"NewSemVer(%q) = %v.%v.%v, want %v.%v.%v",
				test.version, version.Major, version.Minor, version.Patch,
				test.major, test.minor, test.patch,
			)
		}
		if version.HasMinor != test.hasMinor || version.HasPatch != test.hasPatch {
			t.Errorf(
				"NewSemVer(%q) precision = %v/%v, want %v/%v",
				test.version, version.HasMinor, version.HasPatch,
				test.hasMinor, test.hasPatch,
			)
		}
	}
}

func TestSemVerParsesBeyondSafeInteger(t *testing.T) {
	version := NewSemVer("9007199254740993.1.1")
	if version.Major != math.Float64frombits(0x4340000000000000) {
		t.Errorf("major = %v, want the float64 rounding of 9007199254740993", version.Major)
	}
}

func TestSemVerMatchesIgnoresMissingPrecision(t *testing.T) {
	tests := []struct {
		version string
		other   string
		want    bool
	}{
		{version: "1.2.3", other: "1.2.3", want: true},
		{version: "1.2.3", other: "1.2.1", want: true},
		{version: "1.2.3", other: "1.2.9"},
		{version: "1.2.3", other: "1.3.0"},
		{version: "1.3.0", other: "1.2.9", want: true},
		{version: "1.2.3", other: "2.0.0"},
		{version: "2.0.0", other: "1.0.0"},
		{version: "1.2.3", other: "1", want: true},
		{version: "1", other: "1.2.3", want: true},
		{version: "1.2", other: "1.2.3", want: true},
		{version: "1.2.3", other: "1.2", want: true},
		{version: "abc", other: "1.0.0", want: true},
	}

	for _, test := range tests {
		got := NewSemVer(test.version).Matches(NewSemVer(test.other))
		if got != test.want {
			t.Errorf(
				"NewSemVer(%q).Matches(%q) = %v, want %v",
				test.version, test.other, got, test.want,
			)
		}
	}
}

func plugin(name, version string, requires ...string) *PluginContext {
	return &PluginContext{Plugin: &Plugin{
		Name:     name,
		Version:  version,
		Requires: requires,
	}}
}

func names(contexts []*PluginContext) []string {
	result := make([]string, len(contexts))
	for index, context := range contexts {
		result[index] = context.Plugin.Name
	}
	return result
}

func TestResolveOrdersDependenciesFirst(t *testing.T) {
	tests := []struct {
		label   string
		plugins []*PluginContext
		want    []string
	}{
		{label: "empty", plugins: nil, want: []string{}},
		{
			label:   "independent plugins keep input order",
			plugins: []*PluginContext{plugin("a", "1.0.0"), plugin("b", "1.0.0")},
			want:    []string{"a", "b"},
		},
		{
			label:   "dependency moves ahead",
			plugins: []*PluginContext{plugin("a", "1.0.0", "b"), plugin("b", "1.0.0")},
			want:    []string{"b", "a"},
		},
		{
			label: "chain resolves back to front",
			plugins: []*PluginContext{
				plugin("a", "1.0.0", "b"),
				plugin("b", "1.0.0", "c"),
				plugin("c", "1.0.0"),
			},
			want: []string{"c", "b", "a"},
		},
		{
			label: "swap order follows the input list",
			plugins: []*PluginContext{
				plugin("a", "1.0.0", "c"),
				plugin("b", "1.0.0", "a"),
				plugin("c", "1.0.0"),
			},
			want: []string{"c", "a", "b"},
		},
		{
			label:   "satisfied version requirement",
			plugins: []*PluginContext{plugin("a", "1.0.0", "b@1.0"), plugin("b", "1.2.3")},
			want:    []string{"b", "a"},
		},
		{
			label:   "an empty dependency name is satisfied",
			plugins: []*PluginContext{plugin("a", "1.0.0", ""), plugin("b", "1.0.0")},
			want:    []string{"a", "b"},
		},
		{
			label:   "only the first version segment is required",
			plugins: []*PluginContext{plugin("a", "1.0.0", "b@1@9"), plugin("b", "1.5.0")},
			want:    []string{"b", "a"},
		},
	}

	for _, test := range tests {
		ordered, err := Resolve(test.plugins)
		if err != nil {
			t.Errorf("%s: unexpected error %v", test.label, err)
			continue
		}
		if got := names(ordered); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: order = %v, want %v", test.label, got, test.want)
		}
	}
}

func TestResolveReportsTheBlockedPlugin(t *testing.T) {
	tests := []struct {
		label      string
		plugins    []*PluginContext
		name       string
		missingDep string
	}{
		{
			label:      "unknown dependency",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "zzz")},
			name:       "a",
			missingDep: "zzz",
		},
		{
			label:      "cycle blocks the second plugin",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "b"), plugin("b", "1.0.0", "a")},
			name:       "b",
			missingDep: "a",
		},
		{
			label:      "self dependency",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "a")},
			name:       "a",
			missingDep: "a",
		},
		{
			label:      "version requirement is not met",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "b@2.0"), plugin("b", "1.2.3")},
			name:       "a",
			missingDep: "b@2.0",
		},
		{
			label:      "patch requirement is not met",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "b@1.2.9"), plugin("b", "1.2.3")},
			name:       "a",
			missingDep: "b@1.2.9",
		},
		{
			// "@scope/name" splits on its leading @ into an empty name.
			label:      "scoped dependency never resolves",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "@scope/b"), plugin("@scope/b", "1.0.0")},
			name:       "a",
			missingDep: "@scope/b",
		},
	}

	for _, test := range tests {
		_, err := Resolve(test.plugins)
		resolveErr, ok := err.(*ResolveError)
		if !ok {
			t.Errorf("%s: error = %v, want a ResolveError", test.label, err)
			continue
		}
		if resolveErr.Name != test.name || resolveErr.MissingDep != test.missingDep {
			t.Errorf(
				"%s: error = %s/%s, want %s/%s",
				test.label, resolveErr.Name, resolveErr.MissingDep,
				test.name, test.missingDep,
			)
		}
		want := "Could not resolve dependency of " + test.name +
			". Missing required dependency " + test.missingDep
		if resolveErr.Error() != want {
			t.Errorf("%s: message = %q, want %q", test.label, resolveErr.Error(), want)
		}
	}
}

type recordingLog struct {
	messages []string
}

func (log *recordingLog) Info(message string) {
	log.messages = append(log.messages, "info: "+message)
}

func (log *recordingLog) Warn(message string) {
	log.messages = append(log.messages, "warn: "+message)
}

func TestResolveValidDropsBlockedPlugins(t *testing.T) {
	log := &recordingLog{}
	ordered := ResolveValid([]*PluginContext{
		plugin("a", "1.0.0"),
		plugin("b", "1.0.0", "zzz"),
		plugin("c", "1.0.0", "a"),
	}, log)

	if got := names(ordered); !reflect.DeepEqual(got, []string{"a", "c"}) {
		t.Errorf("order = %v, want [a c]", got)
	}
	want := "warn: Failed to resolve plugin dependency. Plugin b requires " +
		"missing dependency zzz. Skip plugin"
	if !reflect.DeepEqual(log.messages, []string{want}) {
		t.Errorf("messages = %v, want [%q]", log.messages, want)
	}
}

func TestResolveValidDropsEveryUnresolvablePlugin(t *testing.T) {
	log := &recordingLog{}
	ordered := ResolveValid([]*PluginContext{
		plugin("a", "1.0.0", "b"),
		plugin("b", "1.0.0", "a"),
	}, log)

	if len(ordered) != 0 {
		t.Errorf("order = %v, want no plugins", names(ordered))
	}
	if len(log.messages) != 2 {
		t.Errorf("messages = %v, want two warnings", log.messages)
	}
}

func TestResolveValidToleratesAMissingLog(t *testing.T) {
	ordered := ResolveValid([]*PluginContext{plugin("a", "1.0.0", "zzz")}, nil)
	if len(ordered) != 0 {
		t.Errorf("order = %v, want no plugins", names(ordered))
	}
}

func TestResolvePackageEntryPrefersExports(t *testing.T) {
	tests := []struct {
		label   string
		pkg     map[string]any
		node    any
		browser any
	}{
		{
			label: "main only",
			pkg:   map[string]any{"main": "lib/main.js"},
			node:  "lib/main.js",
		},
		{
			label: "exports string wins over main",
			pkg:   map[string]any{"exports": "./e.js", "main": "m.js"},
			node:  "./e.js",
		},
		{
			label: "exports module",
			pkg:   map[string]any{"exports": map[string]any{"module": "./m.js"}},
			node:  "./m.js",
		},
		{
			label: "quoted dot path",
			pkg: map[string]any{"exports": map[string]any{
				".": map[string]any{"node": map[string]any{"module": "./dnm.js"}},
			}},
			node: "./dnm.js",
		},
		{
			label:   "browser entry",
			pkg:     map[string]any{"browser": "./b.js"},
			browser: "./b.js",
		},
		{
			label:   "exports browser wins over the browser field",
			pkg:     map[string]any{"exports": map[string]any{"browser": "./eb.js"}, "browser": "./b.js"},
			browser: "./eb.js",
		},
		{
			label: "an array export falls through to main",
			pkg:   map[string]any{"exports": []any{"./a.js"}, "main": "./m.js"},
			node:  "./m.js",
		},
		{
			label: "a null export falls through to main",
			pkg:   map[string]any{"exports": nil, "main": "./m.js"},
			node:  "./m.js",
		},
		{
			label: "a non-string main has no entry",
			pkg:   map[string]any{"main": float64(5)},
		},
		{
			label: "an empty main is still a string entry",
			pkg:   map[string]any{"main": ""},
			node:  "",
		},
		{
			label: "no entry at all",
			pkg:   map[string]any{"version": "1"},
		},
	}

	for _, test := range tests {
		node, hasNode := ResolvePackageEntry(test.pkg)
		if !matchesOptional(node, hasNode, test.node) {
			t.Errorf("%s: node entry = %q/%v, want %v", test.label, node, hasNode, test.node)
		}
		browser, hasBrowser := ResolveBrowserEntry(test.pkg)
		if !matchesOptional(browser, hasBrowser, test.browser) {
			t.Errorf("%s: browser entry = %q/%v, want %v", test.label, browser, hasBrowser, test.browser)
		}
	}
}

func matchesOptional(value string, present bool, want any) bool {
	if want == nil {
		return !present
	}
	return present && value == want.(string)
}

func TestSchemaValidateReportsTheFirstFailure(t *testing.T) {
	fn := Func{}
	tests := []struct {
		label  string
		schema *Schema
		value  map[string]any
		want   string
	}{
		{
			label:  "plugin reports the last field first",
			schema: PluginSchema,
			value:  map[string]any{},
			want:   "initialize is a required field",
		},
		{
			label:  "plugin accepts a complete definition",
			schema: PluginSchema,
			value:  map[string]any{"name": "a", "version": "1", "initialize": fn},
		},
		{
			label:  "plugin rejects a non function initialize",
			schema: PluginSchema,
			value:  map[string]any{"name": "a", "version": "1", "initialize": "x"},
			want:   "initialize must be a function",
		},
		{
			label:  "plugin rejects an unknown environment",
			schema: PluginSchema,
			value: map[string]any{
				"name": "a", "version": "1", "initialize": fn,
				"environments": []any{"browser", "bogus"},
			},
			want: "environments[1] must be one of the following values: server, browser",
		},
		{
			label:  "plugin rejects a non array requires",
			schema: PluginSchema,
			value: map[string]any{
				"name": "a", "version": "1", "initialize": fn, "requires": "b",
			},
			want: "requires must be a `array` type, but the final value was: `\"b\"`.",
		},
		{
			label:  "plugin rejects a null requires",
			schema: PluginSchema,
			value: map[string]any{
				"name": "a", "version": "1", "initialize": fn, "requires": nil,
			},
			want: "requires cannot be null",
		},
		{
			label:  "plugin casts a numeric name",
			schema: PluginSchema,
			value:  map[string]any{"name": float64(1), "version": "1", "initialize": fn},
		},
		{
			label:  "plugin rejects an empty version",
			schema: PluginSchema,
			value:  map[string]any{"name": "", "version": "", "initialize": fn},
			want:   "version is a required field",
		},
		{
			label:  "extractor requires create",
			schema: ExtractorSchema,
			value:  map[string]any{"name": "e"},
			want:   "create is a required field",
		},
		{
			label:  "extractor reports tearDown before create",
			schema: ExtractorSchema,
			value:  map[string]any{"name": "e", "create": "x", "tearDown": "y"},
			want:   "tearDown must be a function",
		},
		{
			label:  "extractor rejects an unknown phase",
			schema: ExtractorSchema,
			value:  map[string]any{"name": "e", "create": fn, "phase": "bogus"},
			want:   "phase must be one of the following values: meta, raw, file",
		},
		{
			label:  "extractor rejects a null phase",
			schema: ExtractorSchema,
			value:  map[string]any{"name": "e", "create": fn, "phase": nil},
			want:   "phase cannot be null",
		},
		{
			label:  "extractor accepts every phase",
			schema: ExtractorSchema,
			value:  map[string]any{"name": "e", "create": fn, "phase": "meta"},
		},
		{
			label:  "database requires mapEntry",
			schema: DatabaseSchema,
			value:  map[string]any{"name": "d", "order": "x"},
			want:   "mapEntry is a required field",
		},
		{
			label:  "database rejects an uncastable order",
			schema: DatabaseSchema,
			value:  map[string]any{"name": "d", "mapEntry": fn, "order": "x"},
			want: "order must be a `number` type, but the final value was: " +
				"`NaN` (cast from the value `\"x\"`).",
		},
		{
			label:  "database rejects an empty order",
			schema: DatabaseSchema,
			value:  map[string]any{"name": "d", "mapEntry": fn, "order": ""},
			want: "order must be a `number` type, but the final value was: " +
				"`NaN` (cast from the value `\"\"`).",
		},
		{
			label:  "database casts a numeric string order",
			schema: DatabaseSchema,
			value:  map[string]any{"name": "d", "mapEntry": fn, "order": "1e3"},
		},
		{
			label:  "query needs one capability",
			schema: QuerySchema,
			value:  map[string]any{"name": "q"},
			want:   "At lease on property must be set",
		},
		{
			label:  "query accepts a text function",
			schema: QuerySchema,
			value:  map[string]any{"name": "q", "textFn": fn},
		},
		{
			label:  "query rejects empty transform rules",
			schema: QuerySchema,
			value:  map[string]any{"name": "q", "transformRules": []any{}},
			want:   "At lease on property must be set",
		},
		{
			label:  "query counts any non empty transform rules",
			schema: QuerySchema,
			value:  map[string]any{"name": "q", "transformRules": []any{float64(1)}},
		},
		{
			// A string has a length, so it passes the capability test and
			// then fails the array type check.
			label:  "query reads the length of a string rule set",
			schema: QuerySchema,
			value:  map[string]any{"name": "q", "transformRules": "x"},
			want:   "transformRules must be a `array` type, but the final value was: `\"x\"`.",
		},
		{
			label:  "query requires a name once a capability is set",
			schema: QuerySchema,
			value:  map[string]any{"textFn": fn},
			want:   "name is a required field",
		},
	}

	for _, test := range tests {
		err := test.schema.Validate(test.value)
		if test.want == "" {
			if err != nil {
				t.Errorf("%s: unexpected error %v", test.label, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: no error, want %q", test.label, test.want)
			continue
		}
		if err.Error() != test.want {
			t.Errorf("%s: error = %q, want %q", test.label, err.Error(), test.want)
		}
	}
}

func TestValidationErrorStringsLikeJavaScript(t *testing.T) {
	err := &ValidationError{Message: "name is a required field"}
	if err.String() != "ValidationError: name is a required field" {
		t.Errorf("String() = %q", err.String())
	}
}

func testRegistry(disabled []string, log LogSink) *ExtensionRegistry {
	return NewExtensionRegistry([]SchemaBinding{
		{Type: "extractor", Schema: ExtractorSchema},
		{Type: "database", Schema: DatabaseSchema},
		{Type: "query", Schema: QuerySchema},
	}, disabled, log)
}

func TestRegisterRejectsUnnamedExtensions(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	for _, extension := range []map[string]any{
		nil,
		{"create": Func{}},
		{"name": "", "create": Func{}},
		{"name": nil, "create": Func{}},
	} {
		err := registry.Register(source, "extractor", extension)
		want := "Plugin extension of type extractor has no name of plugin p"
		if err == nil || err.Error() != want {
			t.Errorf("Register(%v) error = %v, want %q", extension, err, want)
		}
	}
	if len(registry.GetExtensions()) != 0 {
		t.Errorf("entries = %v, want none", registry.GetExtensions())
	}
}

func TestRegisterRejectsUnsupportedTypes(t *testing.T) {
	registry := NewExtensionRegistry(
		[]SchemaBinding{{Type: "extractor", Schema: ExtractorSchema}}, nil, nil,
	)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	err := registry.Register(source, "database", map[string]any{
		"name": "d", "mapEntry": Func{},
	})
	want := "Registration error for plugin p: Unsupported extension type: database"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestRegisterWrapsValidationErrors(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	err := registry.Register(source, "extractor", map[string]any{"name": "e"})
	want := "Registration error for plugin p: ValidationError: create is a required field"
	if err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestRegisterSkipsDisabledExtensions(t *testing.T) {
	log := &recordingLog{}
	registry := testRegistry([]string{"p.e"}, log)
	source := &Plugin{Name: "p", Version: "1.0.0"}
	other := &Plugin{Name: "o", Version: "1.0.0"}

	if err := registry.Register(source, "extractor", map[string]any{
		"name": "e", "create": Func{},
	}); err != nil {
		t.Fatalf("disabled registration returned %v", err)
	}
	if len(registry.GetExtensions()) != 0 {
		t.Errorf("entries = %v, want none", registry.GetExtensions())
	}
	want := "info: Plugin extension p.e is disabled. Skip extension registration"
	if !reflect.DeepEqual(log.messages, []string{want}) {
		t.Errorf("messages = %v, want [%q]", log.messages, want)
	}

	if err := registry.Register(other, "extractor", map[string]any{
		"name": "e", "create": Func{},
	}); err != nil {
		t.Fatalf("other plugin registration returned %v", err)
	}
	if len(registry.GetExtensions()) != 1 {
		t.Errorf("entries = %v, want the other plugin's extension", registry.GetExtensions())
	}
}

func TestRegisterSkipsDisabledBeforeValidating(t *testing.T) {
	registry := testRegistry([]string{"p.e"}, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	if err := registry.Register(source, "unknown", map[string]any{"name": "e"}); err != nil {
		t.Errorf("error = %v, want the disabled extension to be skipped", err)
	}
}

func TestRegisterKeepsTheCallersExtension(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}
	extension := map[string]any{"name": "e", "create": Func{}}

	if err := registry.Register(source, "extractor", extension); err != nil {
		t.Fatalf("Register returned %v", err)
	}

	entries := registry.GetExtensions()
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want one", entries)
	}
	if entries[0].Plugin != source {
		t.Error("entry does not carry the registering plugin")
	}
	if _, defaulted := entries[0].Extension["phase"]; defaulted {
		t.Error("schema default phase leaked into the stored extension")
	}
	extension["name"] = "renamed"
	if entries[0].Extension["name"] != "renamed" {
		t.Error("entry stores a copy instead of the caller's extension")
	}
}

func TestRegisterLegacyFactoryOrdersCapabilities(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	err := registry.RegisterLegacyFactory(source, &LegacyFactory{
		GetQueryPlugins: func() []map[string]any {
			return []map[string]any{{"name": "q1", "textFn": Func{}}}
		},
		GetExtractors: func() []map[string]any {
			return []map[string]any{
				{"name": "e1", "create": Func{}},
				{"name": "e2", "create": Func{}},
			}
		},
		GetDatabaseMappers: func() []map[string]any {
			return []map[string]any{{"name": "d1", "mapEntry": Func{}}}
		},
	})
	if err != nil {
		t.Fatalf("RegisterLegacyFactory returned %v", err)
	}

	want := []string{"extractor:e1", "extractor:e2", "database:d1", "query:q1"}
	got := []string{}
	for _, entry := range registry.GetExtensions() {
		got = append(got, entry.Type+":"+entry.Extension["name"].(string))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
}

func TestRegisterLegacyFactoryStopsAtTheFirstFailure(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	err := registry.RegisterLegacyFactory(source, &LegacyFactory{
		GetExtractors: func() []map[string]any {
			return []map[string]any{
				{"name": "e1", "create": Func{}},
				{"name": "bad"},
				{"name": "e3", "create": Func{}},
			}
		},
		GetDatabaseMappers: func() []map[string]any {
			return []map[string]any{{"name": "d1", "mapEntry": Func{}}}
		},
	})
	if err == nil {
		t.Fatal("RegisterLegacyFactory accepted an invalid extension")
	}
	if len(registry.GetExtensions()) != 1 {
		t.Errorf("entries = %v, want only the extension before the failure",
			registry.GetExtensions())
	}
}

func TestRegisterLegacyFactoryIgnoresAbsentMethods(t *testing.T) {
	registry := testRegistry(nil, nil)
	source := &Plugin{Name: "p", Version: "1.0.0"}

	if err := registry.RegisterLegacyFactory(source, &LegacyFactory{}); err != nil {
		t.Fatalf("empty factory returned %v", err)
	}
	if err := registry.RegisterLegacyFactory(source, nil); err != nil {
		t.Fatalf("missing factory returned %v", err)
	}
	if len(registry.GetExtensions()) != 0 {
		t.Errorf("entries = %v, want none", registry.GetExtensions())
	}
}

func TestGetSupportedExtensionTypesKeepsBindingOrder(t *testing.T) {
	registry := NewExtensionRegistry([]SchemaBinding{
		{Type: "query", Schema: QuerySchema},
		{Type: "extractor", Schema: ExtractorSchema},
		{Type: "database", Schema: DatabaseSchema},
	}, nil, nil)

	want := []string{"query", "extractor", "database"}
	if got := registry.GetSupportedExtensionTypes(); !reflect.DeepEqual(got, want) {
		t.Errorf("types = %v, want %v", got, want)
	}
}

// TestResolvedPluginsRegisterInDependencyOrder walks the whole gate: plugins
// with dependencies are ordered, each contributes its extensions, one plugin is
// unresolvable and one extension is disabled.
func TestResolvedPluginsRegisterInDependencyOrder(t *testing.T) {
	log := &recordingLog{}
	contexts := []*PluginContext{
		plugin("app", "1.0.0", "core@1.2", "media"),
		plugin("broken", "1.0.0", "absent"),
		plugin("media", "2.0.0", "core"),
		plugin("core", "1.2.5"),
	}

	ordered := ResolveValid(contexts, log)
	if got := names(ordered); !reflect.DeepEqual(got, []string{"core", "media", "app"}) {
		t.Fatalf("order = %v, want [core media app]", got)
	}

	registry := testRegistry([]string{"media.thumbnail"}, log)
	extensions := map[string][]struct {
		extensionType string
		extension     map[string]any
	}{
		"core": {
			{"extractor", map[string]any{"name": "meta", "create": Func{}, "phase": "meta"}},
			{"database", map[string]any{"name": "base", "mapEntry": Func{}}},
		},
		"media": {
			{"extractor", map[string]any{"name": "thumbnail", "create": Func{}}},
			{"extractor", map[string]any{"name": "video", "create": Func{}}},
		},
		"app": {
			{"query", map[string]any{"name": "search", "textFn": Func{}}},
		},
	}

	for _, context := range ordered {
		for _, contribution := range extensions[context.Plugin.Name] {
			err := registry.Register(
				context.Plugin, contribution.extensionType, contribution.extension,
			)
			if err != nil {
				t.Fatalf("%s registration failed: %v", context.Plugin.Name, err)
			}
		}
		context.Initialized = true
	}

	want := []string{
		"core/extractor:meta",
		"core/database:base",
		"media/extractor:video",
		"app/query:search",
	}
	got := []string{}
	for _, entry := range registry.GetExtensions() {
		got = append(got, entry.Plugin.Name+"/"+entry.Type+":"+
			entry.Extension["name"].(string))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("extensions = %v, want %v", got, want)
	}

	wantLogs := []string{
		"warn: Failed to resolve plugin dependency. Plugin broken requires " +
			"missing dependency absent. Skip plugin",
		"info: Plugin extension media.thumbnail is disabled. Skip extension registration",
	}
	if !reflect.DeepEqual(log.messages, wantLogs) {
		t.Errorf("messages = %v, want %v", log.messages, wantLogs)
	}
}

func TestQueryExecutorSortsPluginsByOrder(t *testing.T) {
	executor := NewQueryExecutor([]string{"rule:a"})
	executor.AddQueryPlugins([]QueryPlugin{
		{Name: "third", Order: 30},
		{Name: "first", Order: 10},
		{Name: "second", Order: 20},
	})

	names := []string{}
	for _, plugin := range executor.Plugins() {
		names = append(names, plugin.Name)
	}
	if !reflect.DeepEqual(names, []string{"first", "second", "third"}) {
		t.Errorf("order = %v", names)
	}
}

// An unordered plugin sorts with the defaults, which are order one.
func TestQueryExecutorTreatsMissingOrderAsOne(t *testing.T) {
	executor := NewQueryExecutor(nil)
	executor.AddQueryPlugins([]QueryPlugin{
		{Name: "ordered", Order: 5},
		{Name: "plain"},
	})

	if executor.Plugins()[0].Name != "plain" {
		t.Errorf("order = %v, want the unordered plugin first",
			executor.Plugins()[0].Name)
	}
}

// The comparator reports equal orders as already ordered in both directions,
// so plugins of the same order end up reversed. See BUGS.md RV16.
func TestQueryExecutorReversesEqualOrders(t *testing.T) {
	executor := NewQueryExecutor(nil)
	executor.AddQueryPlugins([]QueryPlugin{
		{Name: "a", Order: 10},
		{Name: "b", Order: 10},
		{Name: "c", Order: 10},
	})

	names := []string{}
	for _, plugin := range executor.Plugins() {
		names = append(names, plugin.Name)
	}
	if !reflect.DeepEqual(names, []string{"c", "b", "a"}) {
		t.Errorf("order = %v, want the reversed registration order", names)
	}
}

func TestQueryExecutorComposesText(t *testing.T) {
	executor := NewQueryExecutor(nil)
	executor.AddQueryPlugins([]QueryPlugin{
		{Name: "late", Order: 20, HasTextFn: true, TextValue: "late"},
		{Name: "early", Order: 10, HasTextFn: true, TextValue: "early"},
		{Name: "quiet", Order: 15},
	})

	if got := executor.ComposeText("base"); got != "base early late" {
		t.Errorf("text = %q", got)
	}

	// The separator is added even when no plugin contributes.
	bare := NewQueryExecutor(nil)
	if got := bare.ComposeText("base"); got != "base " {
		t.Errorf("bare text = %q", got)
	}
}

func TestQueryExecutorAppendsTransformRules(t *testing.T) {
	executor := NewQueryExecutor([]string{"rule:a", "rule:b"})
	executor.AddQueryPlugins([]QueryPlugin{
		{Name: "b", Order: 20, TransformRules: []string{"rule:d", "rule:e"}},
		{Name: "a", Order: 10, TransformRules: []string{"rule:c"}},
	})

	want := []string{"rule:a", "rule:b", "rule:c", "rule:d", "rule:e"}
	if got := executor.TransformRules(); !reflect.DeepEqual(got, want) {
		t.Errorf("rules = %v, want %v", got, want)
	}
}

func TestQueryExecutorHandlesErrors(t *testing.T) {
	claiming := NewQueryExecutor(nil)
	claiming.AddQueryPlugins([]QueryPlugin{
		{Name: "handler", HasHandler: true, HandlerResult: true},
	})
	if !claiming.HandleQueryError(false) {
		t.Error("a claiming plugin handler was ignored")
	}

	declining := NewQueryExecutor(nil)
	declining.AddQueryPlugins([]QueryPlugin{
		{Name: "handler", HasHandler: true, HandlerResult: false},
	})
	if declining.HandleQueryError(false) {
		t.Error("a declining handler claimed the error")
	}
	// The context handler decides when no plugin claims it.
	if !declining.HandleQueryError(true) {
		t.Error("the context handler was ignored")
	}
}
