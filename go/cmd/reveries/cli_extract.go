package main

import (
	"cmp"
	"context"
	"fmt"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/extractor"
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

	services, err := loadConfiguredPluginServices(ctx, config, runtime.plugins)
	if err != nil {
		return err
	}
	for _, status := range services.Status() {
		if status.Error != "" {
			return fmt.Errorf("plugin service %s is unavailable: %s", cmp.Or(status.Name, status.URL), status.Error)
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
	Stream struct {
		Concurrent float64 `json:"concurrent"`
	} `json:"stream"`
	GeoReverse struct {
		GeoNames string `json:"geonames"`
	} `json:"geoReverse"`
	APIServer struct {
		URL     string   `json:"url"`
		Timeout float64  `json:"timeout"`
		Disable []string `json:"disable"`
	} `json:"apiServer"`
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
	return extractor.PipelineOptions{
		ChecksumFrom:         minimumChecksumDate,
		Concurrent:           int(configured.Stream.Concurrent),
		GeoNames:             configured.GeoReverse.GeoNames,
		DisabledCapabilities: configured.APIServer.Disable,
	}, nil
}

func numberValue(value any, fallback float64) float64 {
	if number, ok := value.(float64); ok {
		return number
	}
	return fallback
}
