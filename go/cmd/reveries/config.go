package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/common"
	"github.com/kronael/reveries/go/internal/server"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

type galleryConfig struct {
	Server    serverConfig
	Database  databaseConfig
	Events    eventsConfig
	Storage   storageConfig
	Sources   []sourceConfig
	Places    []placeConfig
	Webapp    *webappConfig
	APIServer apiServerConfig
	Plugins   []pluginEntry
	Logger    []loggerConfig
}

type serverConfig struct {
	API                *struct{}   `json:"api"`
	Port               *float64    `json:"port"`
	Host               string      `json:"host"`
	Key                string      `json:"key"`
	Cert               string      `json:"cert"`
	Prefix             string      `json:"prefix"`
	BasePath           string      `json:"basePath"`
	PublicURL          string      `json:"publicUrl"`
	OpenBrowser        *bool       `json:"openBrowser"`
	Auth               *authConfig `json:"auth"`
	ImportSources      *bool       `json:"importSources"`
	WatchSources       *bool       `json:"watchSources"`
	RemoteConsoleToken string      `json:"remoteConsoleToken"`
}

type authConfig struct {
	Public *publicAuthConfig `json:"public"`
	Users  []userConfig      `json:"users"`
	Rules  []ruleConfig      `json:"rules"`

	UsersFile string `json:"usersFile"`

	Google   *providerConfig `json:"google"`
	Facebook *providerConfig `json:"facebook"`
	OIDC     *providerConfig `json:"oidc"`

	TrustedProxies []string `json:"trustedProxies"`
}

type providerConfig struct {
	Issuer       string `json:"issuer"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

func (auth *authConfig) provider(name string) *providerConfig {
	var settings *providerConfig
	switch name {
	case "google":
		settings = auth.Google
	case "facebook":
		settings = auth.Facebook
	case "oidc":
		settings = auth.OIDC
	}
	if settings == nil || settings.ClientID == "" || settings.ClientSecret == "" {
		return nil
	}
	if name == "google" {
		return &providerConfig{Issuer: googleIssuer, ClientID: settings.ClientID, ClientSecret: settings.ClientSecret}
	}
	return settings
}

func (auth *authConfig) label(name string) string {
	if name != "oidc" {
		return providers[name]
	}
	// validated at load
	issuer, _ := url.Parse(auth.OIDC.Issuer)
	return issuer.Host
}

type publicAuthConfig struct {
	Filter *string `json:"filter"`
}

type userConfig struct {
	Username string  `json:"username" yaml:"username"`
	Password string  `json:"password" yaml:"password,omitempty"`
	Filter   *string `json:"filter" yaml:"filter,omitempty"`
	Admin    bool    `json:"admin" yaml:"admin,omitempty"`
	Name     string  `json:"name" yaml:"name,omitempty"`
	Picture  string  `json:"picture" yaml:"picture,omitempty"`
	Google   string  `json:"google" yaml:"google,omitempty"`
	Facebook string  `json:"facebook" yaml:"facebook,omitempty"`
	OIDC     string  `json:"oidc" yaml:"oidc,omitempty"`

	Passkeys []passkeyConfig `json:"passkeys" yaml:"passkeys,omitempty"`

	Invite  string   `json:"invite" yaml:"-"`
	Invited string   `json:"invited" yaml:"-"`
	Share   string   `json:"share" yaml:"share,omitempty"`
	Follows []string `json:"follows" yaml:"follows,omitempty"`
}

type ruleConfig struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type databaseConfig struct {
	File            string   `json:"file"`
	ExcludeFromFile string   `json:"excludeFromFile"`
	MaxMemory       *float64 `json:"maxMemory"`
	Excludes        []string `json:"excludes"`
	SupportedTypes  []string `json:"supportedTypes"`
}

type eventsConfig struct {
	File string `json:"file"`
}

type storageConfig struct {
	Dir string `json:"dir"`
}

type sourceConfig struct {
	Dir              string   `json:"dir"`
	Index            string   `json:"index"`
	ExcludeFromFile  string   `json:"excludeFromFile"`
	ExcludeIfPresent string   `json:"excludeIfPresent"`
	MaxFileSize      string   `json:"maxFileSize"`
	Matcher          string   `json:"matcher"`
	Excludes         []string `json:"excludes"`
	Offline          bool     `json:"offline"`
	Downloadable     bool     `json:"downloadable"`
}

func (source *sourceConfig) name() string {
	return strings.TrimSuffix(filepath.Base(source.Index), filepath.Ext(source.Index))
}

type webappConfig struct {
	Title    string         `json:"title"`
	Disabled []string       `json:"disabled"`
	Sources  []webappSource `json:"sources"`
	Pages    *pagesConfig   `json:"pages"`
	Format   *formatConfig  `json:"format"`
}

type webappSource struct {
	Downloadable bool   `json:"downloadable"`
	IndexName    string `json:"indexName"`
}

type pagesConfig struct {
	Disabled  []string         `json:"disabled,omitempty"`
	MediaView *mediaViewConfig `json:"mediaView,omitempty"`
}

type mediaViewConfig struct {
	Disabled []string `json:"disabled,omitempty"`
}

func (pages *pagesConfig) object() *common.JSObject {
	object := &common.JSObject{}
	if len(pages.Disabled) > 0 {
		object.Properties = append(object.Properties,
			common.Property{Name: "disabled", Value: pages.Disabled})
	}
	if pages.MediaView != nil {
		mediaView := &common.JSObject{}
		if len(pages.MediaView.Disabled) > 0 {
			mediaView.Properties = append(mediaView.Properties,
				common.Property{Name: "disabled", Value: pages.MediaView.Disabled})
		}
		object.Properties = append(object.Properties,
			common.Property{Name: "mediaView", Value: mediaView})
	}
	return object
}

type formatConfig struct {
	Date       *string `json:"date,omitempty"`
	MonthYear  *string `json:"monthYear,omitempty"`
	Year       *string `json:"year,omitempty"`
	Time       *string `json:"time,omitempty"`
	HourMinute *string `json:"hourMinute,omitempty"`
}

type apiServerConfig struct {
	URL        *string  `json:"url"`
	Timeout    *float64 `json:"timeout"`
	Concurrent *float64 `json:"concurrent"`
	Disable    []string `json:"disable"`
}

type pluginEntry struct {
	File string
	URL  string
}

type loggerConfig struct {
	Type   string `json:"type"`
	Level  string `json:"level"`
	Format string `json:"format"`
	File   string `json:"file"`
}

func (entry *pluginEntry) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		return json.Unmarshal(trimmed, &entry.File)
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("plugin must be a file name or an object with a url")
	}
	var object struct {
		URL string `json:"url"`
	}
	if err := decodeStrict(trimmed, &object); err != nil {
		return err
	}
	entry.URL = object.URL
	return nil
}

func readGalleryConfig(file string, env map[string]string) (*galleryConfig, error) {
	raw, err := cli.ReadConfig(file, env)
	if err != nil {
		return nil, err
	}
	return decodeGalleryConfig(raw)
}

func decodeGalleryConfig(raw map[string]any) (*galleryConfig, error) {
	if err := validateGallerySchema(raw); err != nil {
		return nil, err
	}
	config := &galleryConfig{}
	sections := []struct {
		path   string
		target any
	}{
		{"server", &config.Server},
		{"database", &config.Database},
		{"events", &config.Events},
		{"storage", &config.Storage},
		{"sources", &config.Sources},
		{"places", &config.Places},
		{"webapp", &config.Webapp},
		{"extractor.apiServer", &config.APIServer},
		{"pluginManager.plugins", &config.Plugins},
		{"logger", &config.Logger},
	}
	for _, section := range sections {
		if err := decodeSection(raw, section.path, section.target); err != nil {
			return nil, err
		}
	}
	if err := config.validate(); err != nil {
		return nil, err
	}
	return config, nil
}

var (
	gallerySchemaOnce sync.Once
	gallerySchema     *jsonschema.Schema
	gallerySchemaErr  error
)

func validateGallerySchema(config map[string]any) error {
	gallerySchemaOnce.Do(func() {
		file, err := findGalleryAsset("reveries.config.schema.json")
		if err != nil {
			gallerySchemaErr = err
			return
		}
		gallerySchema, gallerySchemaErr = jsonschema.NewCompiler().Compile(file)
	})
	if gallerySchemaErr != nil {
		return fmt.Errorf("load gallery configuration schema: %w", gallerySchemaErr)
	}
	if err := gallerySchema.Validate(config); err != nil {
		return fmt.Errorf("configuration does not match reveries.config.schema.json: %w", err)
	}
	return nil
}

func findGalleryAsset(name string) (string, error) {
	roots := []string{}
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(executable))
	}
	if workingDir, err := os.Getwd(); err == nil {
		roots = append(roots, workingDir)
	}
	seen := map[string]bool{}
	for _, root := range roots {
		for range 8 {
			candidate := filepath.Join(root, name)
			if !seen[candidate] {
				seen[candidate] = true
				if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
					return candidate, nil
				}
			}
			parent := filepath.Dir(root)
			if parent == root {
				break
			}
			root = parent
		}
	}
	return "", fmt.Errorf("%s was not found from the executable or working directory", name)
}

func resolveWebappDir(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	indexFile, err := findGalleryAsset(filepath.Join("public", "index.html"))
	if err != nil {
		return "", fmt.Errorf("find bundled webapp: %w", err)
	}
	return filepath.Dir(indexFile), nil
}

func decodeSection(config map[string]any, path string, target any) error {
	var value any = config
	walked := ""
	for _, name := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: not an object", walked)
		}
		value = object[name]
		walked = strings.TrimPrefix(walked+"."+name, ".")
	}
	if value == nil {
		return nil
	}

	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := decodeStrict(data, target); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func (config *galleryConfig) validate() error {
	prefix := server.RouterPrefix(config.Server.Prefix)
	if prefix != "/" && (!strings.HasPrefix(prefix, "/") || path.Clean(prefix) != prefix) {
		return fmt.Errorf("server.prefix %q is not a clean URL path", config.Server.Prefix)
	}
	port := config.Server.Port
	if port == nil {
		return errors.New("server.port: must be a number")
	}
	if *port != math.Trunc(*port) || *port < 0 || *port > 65535 {
		return fmt.Errorf("server.port: %v is not a port from 0 to 65535", *port)
	}

	if _, err := server.PublicOrigin(config.Server.PublicURL); err != nil {
		return fmt.Errorf("server.publicUrl: %w", err)
	}

	if err := config.validateAuth(); err != nil {
		return err
	}
	for _, place := range config.Places {
		if _, err := suggestionQuery("tag:", place.Name); err != nil {
			return fmt.Errorf("places: %q cannot be a tag name: %w", place.Name, err)
		}
	}

	if timeout := config.APIServer.Timeout; timeout != nil && *timeout < 0 {
		return fmt.Errorf("extractor.apiServer.timeout: %v is negative", *timeout)
	}
	return nil
}

func (config *galleryConfig) validateAuth() error {
	auth := config.Server.Auth
	if auth == nil {
		return nil
	}
	for index, rule := range auth.Rules {
		if rule.Type != "allow" && rule.Type != "deny" {
			return fmt.Errorf(
				"server.auth.rules[%d].type: %q is not allow or deny",
				index, rule.Type,
			)
		}
	}
	for index, network := range auth.TrustedProxies {
		if network == "all" || !server.IsRuleValue(network) {
			return fmt.Errorf(
				"server.auth.trustedProxies[%d] %q is not localhost or an IPv4 network",
				index, network,
			)
		}
	}
	for name := range providers {
		if auth.provider(name) == nil {
			continue
		}
		if config.Server.PublicURL == "" {
			return fmt.Errorf("server.publicUrl is required with server.auth.%s", name)
		}
		if !strings.HasPrefix(strings.ToLower(config.Server.PublicURL), "https://") {
			return fmt.Errorf("server.publicUrl must be https with server.auth.%s: its cookies are Secure", name)
		}
	}
	if auth.provider("oidc") != nil {
		if issuer, err := url.Parse(auth.OIDC.Issuer); err != nil || issuer.Scheme != "https" || issuer.Host == "" {
			return fmt.Errorf("server.auth.oidc.issuer %q is not an https URL", auth.OIDC.Issuer)
		}
	}
	if len(auth.Users) > 0 && auth.UsersFile != "" {
		return errors.New(
			"server.auth.users and server.auth.usersFile are both set: use one",
		)
	}
	if len(auth.Users) == 0 && auth.UsersFile == "" {
		if len(auth.Rules) > 0 || auth.Google != nil || auth.Facebook != nil || auth.OIDC != nil {
			return errors.New("server.auth has rules or a sign-in provider but no users," +
				" so the gallery would be open to everyone: set server.auth.usersFile")
		}
		return nil
	}
	for index, user := range auth.Users {
		if user.Username == "" {
			return fmt.Errorf("server.auth.users[%d] needs a username", index)
		}
	}
	for index, rule := range auth.Rules {
		if !server.IsRuleValue(rule.Value) {
			return fmt.Errorf(
				"server.auth.rules[%d].value %q is not all, localhost or an IPv4 network",
				index, rule.Value,
			)
		}
	}
	return nil
}

func (config *galleryConfig) apiServer() (string, time.Duration) {
	api := config.APIServer
	var url string
	if api.URL != nil {
		url = *api.URL
	}
	var timeout time.Duration
	if api.Timeout != nil {
		timeout = time.Duration(*api.Timeout * float64(time.Second))
	}
	return url, timeout
}

func serverUsers(configured []userConfig) []server.User {
	users := make([]server.User, len(configured))
	for index, user := range configured {
		users[index] = server.User{
			Username: user.Username, Password: user.Password, Filter: user.Filter, Admin: user.Admin,
		}
	}
	return users
}

func (config *galleryConfig) inlineUsers() []userConfig {
	if config.Server.Auth == nil {
		return nil
	}
	return config.Server.Auth.Users
}

func (config *galleryConfig) usersFile() string {
	if config.Server.Auth == nil {
		return ""
	}
	return config.Server.Auth.UsersFile
}

func (config *galleryConfig) publicFilter() *string {
	auth := config.Server.Auth
	if auth == nil || auth.Public == nil {
		return nil
	}
	return auth.Public.Filter
}

func (config *galleryConfig) authRules() []server.Rule {
	auth := config.Server.Auth
	if auth == nil || auth.Rules == nil {
		return nil
	}
	rules := make([]server.Rule, len(auth.Rules))
	for index, rule := range auth.Rules {
		rules[index] = server.Rule{Type: rule.Type, Value: rule.Value}
	}
	return rules
}

func (config *galleryConfig) trustedProxies() []string {
	auth := config.Server.Auth
	if auth == nil {
		return nil
	}
	return auth.TrustedProxies
}

func (config *galleryConfig) indexFiles() []string {
	var files []string
	for _, source := range config.Sources {
		if !source.Offline {
			files = append(files, source.Index)
		}
	}
	return files
}

// writableSources lists the sources in which the server's user may rename files.
func (config *galleryConfig) writableSources() []*sourceConfig {
	const canWrite = 2
	var sources []*sourceConfig
	for index := range config.Sources {
		source := &config.Sources[index]
		if !source.Offline && syscall.Access(source.Dir, canWrite) == nil {
			sources = append(sources, source)
		}
	}
	return sources
}

func (config *galleryConfig) writableSource(name string) *sourceConfig {
	for _, source := range config.writableSources() {
		if source.name() == name {
			return source
		}
	}
	return nil
}

func (config *galleryConfig) downloadableSources() []server.DownloadableSource {
	sources := make([]server.Source, len(config.Sources))
	for index, source := range config.Sources {
		sources[index] = server.Source{
			Index:        source.Index,
			Dir:          source.Dir,
			Offline:      source.Offline,
			Downloadable: source.Downloadable,
		}
	}
	return server.DownloadableSources(sources)
}

func (webapp *webappConfig) object() *common.JSObject {
	object := &common.JSObject{}
	if webapp == nil {
		return object
	}
	add := func(name string, value any) {
		object.Properties = append(object.Properties, common.Property{
			Name: name, Value: value,
		})
	}
	if webapp.Title != "" {
		add("title", webapp.Title)
	}
	if webapp.Disabled != nil {
		add("disabled", webapp.Disabled)
	}
	if webapp.Sources != nil {
		add("sources", webapp.Sources)
	}
	if webapp.Pages != nil {
		add("pages", webapp.Pages.object())
	}
	if webapp.Format != nil {
		add("format", webapp.Format)
	}
	return object
}
