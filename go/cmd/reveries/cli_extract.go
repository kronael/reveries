package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	gallerycli "github.com/reveries-gallery/reveries/go/internal/cli"
	"github.com/reveries-gallery/reveries/go/internal/extractor"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
)

func runExtractCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	prepared, err := commandConfig(invocation, runtime, false)
	if err != nil {
		return err
	}
	if prepared.ConfigFile != "" {
		if _, err := decodeGalleryConfig(prepared.Config); err != nil {
			return err
		}
	}
	if err := gallerycli.ValidateConfig(
		prepared.Config, gallerycli.OSPaths(), nil,
	); err != nil {
		return err
	}
	if err := gallerycli.PrepareCommand(
		"extractor", prepared, invocation.values,
		gallerycli.CommandPreparation{},
	); err != nil {
		return err
	}
	config := &galleryConfig{}
	sections := []struct {
		path   string
		target any
	}{
		{"storage", &config.Storage},
		{"extractor.apiServer", &config.APIServer},
		{"pluginManager.plugins", &config.Plugins},
	}
	for _, section := range sections {
		if err := decodeSection(
			prepared.Config, section.path, section.target,
		); err != nil {
			return err
		}
	}
	if timeout := config.APIServer.Timeout; timeout != nil && *timeout < 0 {
		return fmt.Errorf("extractor.apiServer.timeout: %v is negative", *timeout)
	}
	fileIndex, _ := prepared.Config["fileIndex"].(map[string]any)
	extractorOptions, err := extractorOptionsFromConfig(prepared.Config)
	if err != nil {
		return err
	}
	extractorOptions.IndexFiles = stringValues(fileIndex["files"])
	extractorOptions.Journal = stringValue(fileIndex["journal"], "")
	extractorOptions.StorageDir = config.Storage.Dir

	serviceURLs := []string{}
	address, timeout := config.apiServer()
	if address != "" {
		serviceURLs = append(serviceURLs, address)
	}
	for _, plugin := range config.Plugins {
		if plugin.File != "" {
			return fmt.Errorf("backend JavaScript plugin %q is unsupported; migrate it to a compiled Go plugin or HTTP plugin service", plugin.File)
		}
		if plugin.URL != "" {
			serviceURLs = append(serviceURLs, plugin.URL)
		}
	}
	services, err := plugins.LoadServices(ctx, uniqueStrings(serviceURLs), plugins.ServiceOptions{
		Timeout: timeout, CacheFile: filepath.Join(config.Storage.Dir, "plugin-services.json"),
	})
	if err != nil {
		return err
	}
	for _, status := range services.Status() {
		if status.Error != "" {
			return fmt.Errorf("plugin service %s is unavailable: %s", firstNonempty(status.Name, status.URL), status.Error)
		}
	}
	extractorOptions.Services = services
	result, err := extractor.RunPipeline(ctx, extractorOptions)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "extracted %d entries\n", result.Processed)
	return err
}

func uniqueStrings(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

type configuredExtractor struct {
	Excludes        []string `json:"excludes"`
	ExcludeFromFile string   `json:"excludeFromFile"`
	UseNative       []string `json:"useNative"`
	Stream          struct {
		Concurrent float64 `json:"concurrent"`
		Skip       float64 `json:"skip"`
		Limit      float64 `json:"limit"`
		PrintEntry bool    `json:"printEntry"`
	} `json:"stream"`
	Image struct {
		PreviewSizes   []float64 `json:"previewSizes"`
		PreviewQuality float64   `json:"previewQuality"`
	} `json:"image"`
	Video struct {
		PreviewSize      float64  `json:"previewSize"`
		Extension        string   `json:"ext"`
		Scale            string   `json:"scale"`
		FrameRate        float64  `json:"frameRate"`
		MaxVideoBitRate  float64  `json:"maxVideoBitRate"`
		VideoEncoder     string   `json:"videoEncoder"`
		Preset           string   `json:"preset"`
		Profile          string   `json:"profile"`
		Level            string   `json:"level"`
		AddFFmpegArgs    []string `json:"addFfmpegArgs"`
		CustomFFmpegArgs []string `json:"customFfmpegArgs"`
	} `json:"video"`
	GeoReverse struct {
		URL             string `json:"url"`
		AddressLanguage any    `json:"addressLanguage"`
	} `json:"geoReverse"`
	APIServer struct {
		URL        string   `json:"url"`
		Timeout    float64  `json:"timeout"`
		Concurrent float64  `json:"concurrent"`
		Disable    []string `json:"disable"`
	} `json:"apiServer"`
}

func readExtractorOptions(filename string, env map[string]string) (extractor.PipelineOptions, error) {
	raw, err := gallerycli.ReadConfig(filename, env)
	if err != nil {
		return extractor.PipelineOptions{}, err
	}
	return extractorOptionsFromConfig(raw)
}

func extractorOptionsFromConfig(
	raw map[string]any,
) (extractor.PipelineOptions, error) {
	var configured configuredExtractor
	if err := decodeSection(raw, "extractor", &configured); err != nil {
		return extractor.PipelineOptions{}, err
	}
	fileIndex, _ := raw["fileIndex"].(map[string]any)
	minimumChecksumDate, _ := fileIndex["minChecksumDate"].(string)
	sizes := make([]int, 0, len(configured.Image.PreviewSizes))
	for _, size := range configured.Image.PreviewSizes {
		sizes = append(sizes, int(size))
	}
	languages := []string{}
	configuredLanguages := []string{}
	switch value := configured.GeoReverse.AddressLanguage.(type) {
	case string:
		configuredLanguages = strings.Split(value, ",")
	case []any:
		for _, item := range value {
			if language, ok := item.(string); ok {
				configuredLanguages = append(configuredLanguages, language)
			}
		}
	}
	for _, language := range configuredLanguages {
		if language = strings.TrimSpace(language); language != "" {
			languages = append(languages, language)
		}
	}
	return extractor.PipelineOptions{
		ChecksumFrom: minimumChecksumDate,
		Excludes:     configured.Excludes, ExcludeFromFile: configured.ExcludeFromFile,
		UseNative:  configured.UseNative,
		Concurrent: int(configured.Stream.Concurrent), Skip: int(configured.Stream.Skip), Limit: int(configured.Stream.Limit), PreviewSizes: sizes,
		PreviewQuality: int(configured.Image.PreviewQuality), VideoPreviewSize: int(configured.Video.PreviewSize),
		VideoExtension: configured.Video.Extension, VideoScale: configured.Video.Scale,
		VideoFrameRate: int(configured.Video.FrameRate), MaxVideoBitRate: int(configured.Video.MaxVideoBitRate),
		VideoEncoder: configured.Video.VideoEncoder, VideoPreset: configured.Video.Preset,
		VideoProfile: configured.Video.Profile, VideoLevel: configured.Video.Level,
		AddFFmpegArgs: configured.Video.AddFFmpegArgs, CustomFFmpegArgs: configured.Video.CustomFFmpegArgs,
		GeoURL: configured.GeoReverse.URL, GeoLanguages: languages,
		RemoteConcurrent: int(configured.APIServer.Concurrent), DisabledCapabilities: configured.APIServer.Disable,
	}, nil
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func numberValue(value any, fallback float64) float64 {
	if number, ok := value.(float64); ok {
		return number
	}
	return fallback
}
