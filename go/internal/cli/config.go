package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// NoConfigMessage is reported when a command requires a configuration and none is found.
const NoConfigMessage = "No configuration could be found. " +
	"Please initialize a configuration via reveries run init"

var configFilenames = []string{"reveries.config.yml", "reveries.config.json"}

var unreadVariables = map[string]string{
	"REVERIES_ADD_LIMITS":            "",
	"REVERIES_API_SERVER":            "write extractor.apiServer.url",
	"REVERIES_API_SERVER_CONCURRENT": "",
	"REVERIES_API_SERVER_TIMEOUT":    "write extractor.apiServer.timeout",
	"REVERIES_AUTO_CONFIG":           "name the file with --config or REVERIES_CONFIG",
	"REVERIES_CERT":                  "serve HTTPS with a reverse proxy",
	"REVERIES_CHANGES_AFTER":         "pass --changes-after",
	"REVERIES_CHECKSUM":              "",
	"REVERIES_CHECKSUM_FROM":         "",
	"REVERIES_CONCURRENT":            "write extractor.stream.concurrent",
	"REVERIES_DATABASE":              "write database.file",
	"REVERIES_DIRECTORY":             "write sources[].dir",
	"REVERIES_DRY_RUN":               "pass --dry-run",
	"REVERIES_EVENTS":                "write events.file",
	"REVERIES_EXCLUDE":               "write sources[].excludes",
	"REVERIES_EXCLUDE_FROM_FILE":     "write sources[].excludeFromFile",
	"REVERIES_EXCLUDE_IF_PRESENT":    "write sources[].excludeIfPresent",
	"REVERIES_FORCE":                 "pass --force",
	"REVERIES_FULL_VERSION":          "pass --full-version",
	"REVERIES_IMPORT_ON_START":       "",
	"REVERIES_IMPORT_SOURCES":        "write server.importSources",
	"REVERIES_INDEX":                 "write sources[].index",
	"REVERIES_INITIAL":               "",
	"REVERIES_IP_WHITELIST_RULE":     "write the rule in server.auth.rules",
	"REVERIES_JOURNAL":               "",
	"REVERIES_JSON":                  "",
	"REVERIES_KEEP":                  "",
	"REVERIES_KEEP_KNOWN":            "",
	"REVERIES_KEY":                   "serve HTTPS with a reverse proxy",
	"REVERIES_LIMIT":                 "",
	"REVERIES_LOG_FILE":              "read the log from the console",
	"REVERIES_LOG_FILE_LEVEL":        "read the log from the console",
	"REVERIES_LOG_JSON_FORMAT":       "write logger[].format",
	"REVERIES_LOG_LEVEL":             "write logger[].level",
	"REVERIES_LONG":                  "pass --long",
	"REVERIES_MAX_FILESIZE":          "write sources[].maxFileSize",
	"REVERIES_PREFIX":                "write server.prefix or pass --prefix",
	"REVERIES_PRINT_PORT":            "",
	"REVERIES_REMOVE":                "",
	"REVERIES_SKIP":                  "",
	"REVERIES_SMALL_FILES":           "",
	"REVERIES_SOURCE":                "pass --source",
	"REVERIES_STORAGE":               "write storage.dir",
	"REVERIES_UPDATE":                "",
	"REVERIES_USER":                  "list the users in server.auth.usersFile",
	"REVERIES_WATCH":                 "run reveries serve, which watches the sources",
	"REVERIES_WATCH_DELAY":           "",
	"REVERIES_WATCH_MAX_DELAY":       "",
	"REVERIES_WATCH_POLL_INTERVAL":   "",
	"REVERIES_WATCH_SOURCES":         "write server.watchSources",
}

// CheckEnvironment refuses a set variable that nothing reads.
func CheckEnvironment(env map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(unreadVariables)) {
		if env[name] == "" {
			continue
		}
		if instead := unreadVariables[name]; instead != "" {
			return fmt.Errorf("%s is not read: unset it and %s", name, instead)
		}
		return fmt.Errorf("%s is not read: unset it", name)
	}
	return nil
}

// ConfigLookup describes where the configuration search happens.
type ConfigLookup struct {
	ConfigDir  string
	WorkingDir string
	HomeDir    string
}

// PreparedCommand holds the loaded configuration and its file path.
type PreparedCommand struct {
	ConfigFile string
	Config     map[string]any
}

// FindConfig returns the first existing config file in search order:
// REVERIES_CONFIG_DIR, working directory, ~/.config/reveries.
func FindConfig(lookup ConfigLookup, exists func(string) bool) (string, bool) {
	dirs := []string{}
	if lookup.ConfigDir != "" {
		dirs = append(dirs, lookup.ConfigDir)
	}
	if lookup.WorkingDir != "" {
		dirs = append(dirs, lookup.WorkingDir)
	}
	if lookup.HomeDir != "" {
		dirs = append(dirs, filepath.Join(lookup.HomeDir, ".config", "reveries"))
	}
	for _, dir := range dirs {
		for _, name := range configFilenames {
			candidate := filepath.Join(dir, name)
			if exists(candidate) {
				return candidate, true
			}
		}
	}
	return "", false
}

// LoadConfig reads the named file, or without a name the first one the search
// finds. A named file is never replaced by another.
func LoadConfig(file string, lookup ConfigLookup, env map[string]string) (PreparedCommand, error) {
	if file == "" {
		found, ok := FindConfig(lookup, func(candidate string) bool {
			info, err := os.Stat(candidate)
			return err == nil && !info.IsDir()
		})
		if !ok {
			return PreparedCommand{}, fmt.Errorf("%s", NoConfigMessage)
		}
		file = found
	}
	config, err := ReadConfig(file, env)
	if err != nil {
		return PreparedCommand{}, err
	}
	return PreparedCommand{ConfigFile: file, Config: config}, nil
}

// ReadConfig parses a YAML or JSON configuration file, applies defaults,
// expands shorthand auth rules/users, and resolves path variables.
func ReadConfig(configFile string, env map[string]string) (map[string]any, error) {
	ext := strings.ToLower(filepath.Ext(configFile))
	if ext != ".yml" && ext != ".yaml" && ext != ".json" {
		return nil, fmt.Errorf("unsupported configuration format for %s; use .yml, .yaml, or .json", configFile)
	}
	data, err := os.ReadFile(configFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read configuration %s, check --config and REVERIES_CONFIG: %w", configFile, err)
	}
	unmarshal := unmarshalYAML
	if ext == ".json" {
		unmarshal = unmarshalJSON
	}
	var raw any
	if err := unmarshal(data, &raw); err != nil {
		// these two parser errors quote the value, which may be a password
		if text := err.Error(); strings.Contains(text, "unknown anchor") || strings.Contains(text, "`") {
			err = errors.New("write a value that starts with * or ! in quotes")
		}
		return nil, fmt.Errorf("parse configuration %s: %w", configFile, err)
	}
	normalized := normalizeYAML(raw)
	config, ok := normalized.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("configuration %s is not an object", configFile)
	}
	if err := checkTypes(config); err != nil {
		return nil, err
	}
	expandDefaults(config, env)
	if err := resolvePaths(config, filepath.Dir(configFile), env); err != nil {
		return nil, err
	}
	return config, nil
}

func unmarshalYAML(data []byte, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(value); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	switch err := decoder.Decode(new(any)); {
	case errors.Is(err, io.EOF):
		return nil
	case err != nil:
		return err
	}
	return errors.New("a second document follows ---: keep one")
}

func unmarshalJSON(data []byte, value any) error {
	if err := json.Unmarshal(data, value); err != nil {
		return err
	}
	return checkKeys(json.NewDecoder(bytes.NewReader(data)))
}

// checkKeys walks the next value of valid JSON.
func checkKeys(decoder *json.Decoder) error {
	opening, err := decoder.Token()
	if _, ok := opening.(json.Delim); err != nil || !ok {
		return err
	}
	seen := map[any]bool{}
	for decoder.More() {
		if opening == json.Delim('{') {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			if seen[key] {
				return fmt.Errorf("the key %q is written twice: keep one", key)
			}
			seen[key] = true
		}
		if err := checkKeys(decoder); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

func checkTypes(config map[string]any) error {
	extractor, _ := config["extractor"].(map[string]any)
	sections := []struct {
		name  string
		value any
	}{
		{"server", config["server"]},
		{"storage", config["storage"]},
		{"database", config["database"]},
		{"events", config["events"]},
		{"extractor", config["extractor"]},
		{"extractor.stream", extractor["stream"]},
		{"extractor.geoReverse", extractor["geoReverse"]},
		{"extractor.apiServer", extractor["apiServer"]},
		{"pluginManager", config["pluginManager"]},
	}
	for _, section := range sections {
		if _, ok := section.value.(map[string]any); section.value != nil && !ok {
			return fmt.Errorf("%s is not a section: write its keys indented below it, or remove it", section.name)
		}
	}
	for _, name := range []string{"baseDir", "configDir", "configPrefix", "cacheDir"} {
		if _, ok := config[name].(string); config[name] != nil && !ok {
			return fmt.Errorf("%s is not text: write it in quotes, or remove it", name)
		}
	}
	if _, ok := config["sources"].([]any); config["sources"] != nil && !ok {
		return errors.New("sources is not a list: start each source with a - below it")
	}
	server, _ := config["server"].(map[string]any)
	auth, present := server["auth"]
	if section, ok := auth.(map[string]any); present && (auth == nil || ok && len(section) == 0) {
		return errors.New("server.auth is empty, so the gallery would be open to everyone:" +
			" set server.auth.usersFile, or remove server.auth")
	}
	return nil
}

// ValidateConfig checks that every configured source directory exists.
func ValidateConfig(config map[string]any) error {
	sources, _ := config["sources"].([]any)
	seenIndices := map[string]bool{}
	for position, entry := range sources {
		source, _ := entry.(map[string]any)
		dir, _ := source["dir"].(string)
		if dir == "" {
			return fmt.Errorf("sources[%d].dir is empty: write the folder of the photos", position)
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("sources[%d].dir %s is not a folder: write an existing folder", position, dir)
		}
		index, _ := source["index"].(string)
		if seenIndices[index] {
			return fmt.Errorf("source index files are not unique: give sources[%d].index its own file, not %q",
				position, index)
		}
		seenIndices[index] = true
	}
	return nil
}

func normalizeYAML(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[key] = normalizeYAML(item)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			out[fmt.Sprint(key)] = normalizeYAML(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = normalizeYAML(item)
		}
		return out
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case uint64:
		return float64(typed)
	default:
		return typed
	}
}

func expandDefaults(config map[string]any, env map[string]string) {
	config["baseDir"] = cmp.Or(env["REVERIES_BASE_DIR"], strOf(config["baseDir"]), "~")
	config["configDir"] = cmp.Or(env["REVERIES_CONFIG_DIR"], strOf(config["configDir"]), "{baseDir}/.config/reveries")
	config["configPrefix"] = cmp.Or(env["REVERIES_CONFIG_PREFIX"], strOf(config["configPrefix"]))
	config["cacheDir"] = cmp.Or(env["REVERIES_CACHE_DIR"], strOf(config["cacheDir"]), "{baseDir}/.cache/reveries")

	sources, _ := config["sources"].([]any)
	expandedSources := make([]any, 0, len(sources))
	for _, entry := range sources {
		source, ok := entry.(map[string]any)
		if !ok {
			if dir, isString := entry.(string); isString {
				source = map[string]any{"dir": dir}
			} else {
				source = map[string]any{"dir": entry}
			}
		}
		expandedSources = append(expandedSources, withDefaults(source, map[string]any{
			"index":            "{configDir}/{configPrefix}{basename(dir)}.idx",
			"downloadable":     true,
			"excludeIfPresent": ".galleryignore",
		}))
	}
	config["sources"] = expandedSources

	config["storage"] = withDefaults(config["storage"], map[string]any{
		"dir": "{cacheDir}/storage",
	})
	config["database"] = withDefaults(config["database"], map[string]any{
		"file": "{configDir}/{configPrefix}database.db",
	})
	config["events"] = withDefaults(config["events"], map[string]any{
		"file": "{configDir}/{configPrefix}events.db",
	})

	extractor, _ := config["extractor"].(map[string]any)
	expandedExtractor := copyMap(extractor)
	expandedExtractor["stream"] = withDefaults(extractor["stream"], map[string]any{
		"concurrent": float64(0),
	})
	expandedExtractor["geoReverse"] = withDefaults(extractor["geoReverse"], map[string]any{
		"geonames": "{configDir}/geonames",
	})
	expandedExtractor["apiServer"] = withDefaults(extractor["apiServer"], map[string]any{
		"url":     "http://127.0.0.1:3001",
		"timeout": float64(30),
	})
	config["extractor"] = expandedExtractor

	if loggers, ok := config["logger"].([]any); !ok || len(loggers) == 0 {
		config["logger"] = []any{map[string]any{"type": "console", "level": "info"}}
	}

	config["server"] = withDefaults(config["server"], map[string]any{
		"host":          "0.0.0.0",
		"port":          float64(3000),
		"importSources": true,
		"watchSources":  true,
	})

	pluginManager, _ := config["pluginManager"].(map[string]any)
	plugins := copyMap(pluginManager)
	switch typed := pluginManager["plugins"].(type) {
	case nil:
		plugins["plugins"] = []any{}
	case []any:
		plugins["plugins"] = typed
	default:
		plugins["plugins"] = []any{typed}
	}
	config["pluginManager"] = plugins

	expandPairList(config, "server", "auth", "users", "username", "password")
	expandPairList(config, "server", "auth", "rules", "type", "value")
}

func resolvePaths(config map[string]any, configFileDir string, env map[string]string) error {
	home := env["HOME"]
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	expandTilde := func(value string) string {
		if value == "~" {
			return home
		}
		if strings.HasPrefix(value, "~/") {
			return filepath.Join(home, value[2:])
		}
		return value
	}

	inConfigDir := func(value string) string {
		if value == "." || strings.HasPrefix(value, "./") {
			return filepath.Join(configFileDir, value)
		}
		return value
	}

	baseDir := inConfigDir(expandTilde(strOf(config["baseDir"])))
	configPrefix := strOf(config["configPrefix"])

	replaceVars := func(value string, configDir, cacheDir string) string {
		replacer := strings.NewReplacer(
			"{baseDir}", baseDir,
			"{configDir}", configDir,
			"{cacheDir}", cacheDir,
			"{configPrefix}", configPrefix,
		)
		return expandTilde(replacer.Replace(value))
	}

	configDir := replaceVars(strOf(config["configDir"]), "{configDir}", "{cacheDir}")
	cacheDir := replaceVars(strOf(config["cacheDir"]), configDir, "{cacheDir}")
	configDir = inConfigDir(configDir)
	cacheDir = inConfigDir(cacheDir)
	config["baseDir"] = baseDir
	config["configDir"] = configDir
	config["cacheDir"] = cacheDir

	resolveOne := func(value string) string {
		return inConfigDir(replaceVars(value, configDir, cacheDir))
	}
	resolveKnown := func(key, value string) (string, error) {
		resolved := resolveOne(value)
		if strings.Contains(resolved, "{") {
			return "", fmt.Errorf("%s %q has an unknown placeholder: write {baseDir}, {configDir}, "+
				"{cacheDir}, {configPrefix} or the path itself", key, resolved)
		}
		return resolved, nil
	}

	if sources, ok := config["sources"].([]any); ok {
		for position, entry := range sources {
			source, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			if dir, ok := source["dir"].(string); ok {
				dir = resolveOne(dir)
				source["dir"] = dir
			}
			if file, ok := source["excludeFromFile"].(string); ok && file != "" {
				resolved, err := resolveKnown(fmt.Sprintf("sources[%d].excludeFromFile", position), file)
				if err != nil {
					return err
				}
				source["excludeFromFile"] = resolved
			}
			if idx, ok := source["index"].(string); ok {
				// the photo folder's own name may hold braces
				key := fmt.Sprintf("sources[%d].index", position)
				if _, err := resolveKnown(key, strings.ReplaceAll(idx, "{basename(dir)}", "x")); err != nil {
					return err
				}
				name := filepath.Base(strOf(source["dir"]))
				source["index"] = resolveOne(strings.ReplaceAll(idx, "{basename(dir)}", name))
			}
		}
	}
	for _, key := range []string{
		"storage.dir", "database.file", "events.file",
		"extractor.geoReverse.geonames", "server.auth.usersFile",
	} {
		if err := resolveNestedPath(config, resolveKnown, key); err != nil {
			return err
		}
	}
	return nil
}

func resolveNestedPath(
	config map[string]any, resolve func(key, value string) (string, error), key string,
) error {
	names := strings.Split(key, ".")
	current := config
	for _, name := range names[:len(names)-1] {
		next, ok := current[name].(map[string]any)
		if !ok {
			return nil
		}
		current = next
	}
	last := names[len(names)-1]
	value, ok := current[last].(string)
	if !ok || value == "" {
		return nil
	}
	resolved, err := resolve(key, value)
	if err != nil {
		return err
	}
	current[last] = resolved
	return nil
}

func expandPairList(config map[string]any, section, sub, field, leftName, rightName string) {
	sec, ok := config[section].(map[string]any)
	if !ok {
		return
	}
	subMap, ok := sec[sub].(map[string]any)
	if !ok {
		return
	}
	items, ok := subMap[field].([]any)
	if !ok {
		return
	}
	out := make([]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok || len(m) != 1 {
			out = append(out, item)
			continue
		}
		for key, value := range m {
			out = append(out, map[string]any{leftName: key, rightName: value})
		}
	}
	subMap[field] = out
}

func withDefaults(configured any, defaults map[string]any) map[string]any {
	out := copyMap(defaults)
	if m, ok := configured.(map[string]any); ok {
		for key, value := range m {
			out[key] = value
		}
	}
	return out
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for key, value := range m {
		out[key] = value
	}
	return out
}

func strOf(value any) string {
	text, _ := value.(string)
	return text
}
