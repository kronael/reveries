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
			label:   "unscoped dependency with a major version",
			plugins: []*PluginContext{plugin("a", "1.0.0", "b@1"), plugin("b", "1.5.0")},
			want:    []string{"b", "a"},
		},
		{
			label:   "scoped dependency",
			plugins: []*PluginContext{plugin("a", "1.0.0", "@scope/b"), plugin("@scope/b", "1.0.0")},
			want:    []string{"@scope/b", "a"},
		},
		{
			label:   "scoped dependency with a version",
			plugins: []*PluginContext{plugin("a", "1.0.0", "@scope/b@1.2"), plugin("@scope/b", "1.2.3")},
			want:    []string{"@scope/b", "a"},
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
			label:      "scoped version requirement is not met",
			plugins:    []*PluginContext{plugin("a", "1.0.0", "@scope/b@2"), plugin("@scope/b", "1.0.0")},
			name:       "a",
			missingDep: "@scope/b@2",
		},
		{
			label:      "empty dependency",
			plugins:    []*PluginContext{plugin("a", "1.0.0", ""), plugin("b", "1.0.0")},
			name:       "a",
			missingDep: "",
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
