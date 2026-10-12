// Package cli ports the gallery command line contracts, starting with the
// configuration defaults its environment variables override.
package cli

import (
	"regexp"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

var (
	upperCasePattern    = regexp.MustCompile(`[A-Z]`)
	nonNamePattern      = regexp.MustCompile(`[^_A-Z]`)
	environmentVariable = "REVERIES_"
)

// EnvName reports the environment variable that overrides a config key.
//
// Every upper case letter gains a leading underscore before the whole name is
// upper cased, and any remaining character that is not a letter or underscore,
// digits included, becomes an underscore.
func EnvName(key string) string {
	underscored := upperCasePattern.ReplaceAllString(key, "_$0")
	upper := strings.ToUpper(underscored)
	return environmentVariable + nonNamePattern.ReplaceAllString(upper, "_")
}

// ResolveEnv reports the environment variable holding a config key, if it is
// set to a non empty value.
func ResolveEnv(env map[string]string, key string) (string, bool) {
	name := EnvName(key)
	if env[name] == "" {
		return "", false
	}
	return name, true
}

// EnvDefault reports the environment value of a key or the given default. An
// empty variable is treated as unset.
func EnvDefault(env map[string]string, key, defaultValue string) string {
	if value := env[EnvName(key)]; value != "" {
		return value
	}
	return defaultValue
}

// UseEnvDefaults overrides each configured value with its environment
// variable, keeping the order of the configuration keys.
func UseEnvDefaults(keys []string, config map[string]string, env map[string]string) {
	for _, key := range keys {
		config[key] = EnvDefault(env, key, config[key])
	}
}

// jsNumberOrDefault renders a decoded number the way string interpolation
// would; every other value has no meaningful rendering here.
func jsNumberOrDefault(value any) string {
	if number, ok := value.(float64); ok {
		return common.JSNumberToString(number)
	}
	return "undefined"
}
