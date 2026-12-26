package main

import (
	"context"
	"fmt"
	"time"

	gallerycli "github.com/kronael/reveries/go/internal/cli"
	"github.com/kronael/reveries/go/internal/extractor"
	gallerypipeline "github.com/kronael/reveries/go/internal/pipeline"
	"github.com/kronael/reveries/go/internal/plugins"
)

type cliExitError struct {
	Code int
	Err  error
}

func (err *cliExitError) Error() string {
	return err.Err.Error()
}

func (err *cliExitError) Unwrap() error {
	return err.Err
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
	return extractor.PipelineOptions{
		Concurrent:           int(configured.Stream.Concurrent),
		GeoNames:             configured.GeoReverse.GeoNames,
		DisabledCapabilities: configured.APIServer.Disable,
	}, nil
}

func stringValue(value any, fallback string) string {
	if text, ok := value.(string); ok && text != "" {
		return text
	}
	return fallback
}

func boolValue(value any, fallback bool) bool {
	if boolean, ok := value.(bool); ok {
		return boolean
	}
	return fallback
}

func numberValue(value any, fallback float64) float64 {
	if number, ok := value.(float64); ok {
		return number
	}
	return fallback
}

func runImportCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	prepared, err := commandConfig(invocation, runtime, true)
	if err != nil {
		return err
	}
	if err := gallerycli.ValidateConfig(
		prepared.Config, gallerycli.OSPaths(), nil,
	); err != nil {
		return err
	}
	config, err := decodeGalleryConfig(prepared.Config)
	if err != nil {
		return err
	}
	extractorOptions, err := extractorOptionsFromConfig(prepared.Config)
	if err != nil {
		return err
	}
	sources := configuredPipelineSources(
		config, boolValue(invocation.values["smallFiles"], false),
	)
	services, err := loadConfiguredPluginServices(ctx, config, runtime.plugins)
	if err != nil {
		return err
	}
	options := configuredImportOptions(config, sources, extractorOptions, services)
	options.Logf = func(format string, values ...any) {
		// a closed stderr has nowhere left to report to
		_, _ = fmt.Fprintf(runtime.err, format+"\n", values...)
	}
	report := func(result gallerypipeline.ImportResult, runErr error) error {
		if runErr == nil {
			_, err := fmt.Fprintf(runtime.out, "imported %d files, extracted %d, database %d entries\n", result.Indexed, result.Extracted, result.Entries)
			return err
		}
		_, err := fmt.Fprintf(runtime.err, "import failed: %v\n", runErr)
		return err
	}
	if boolValue(invocation.values["watch"], false) {
		interval := time.Duration(numberValue(invocation.values["watchPollInterval"], 1) * float64(time.Second))
		if interval <= 0 {
			interval = time.Second
		}
		delay := time.Duration(numberValue(invocation.values["watchDelay"], 10) * float64(time.Second))
		maximum := time.Duration(numberValue(invocation.values["watchMaxDelay"], 600) * float64(time.Second))
		return gallerypipeline.Watch(ctx, options, gallerypipeline.WatchOptions{
			PollInterval: interval, Delay: min(delay, maximum), MaxDelay: maximum,
			ImportOnStart: boolValue(invocation.values["importOnStart"], true),
		}, report)
	}
	result, err := gallerypipeline.Import(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return report(result, nil)
}

func configuredPipelineSources(
	config *galleryConfig,
	smallFiles bool,
) []gallerypipeline.Source {
	sources := make([]gallerypipeline.Source, 0, len(config.Sources))
	for _, source := range config.Sources {
		maximum := source.MaxFileSize
		if smallFiles {
			maximum = "20M"
		}
		sources = append(sources, gallerypipeline.Source{
			Directory: source.Dir, IndexFile: source.Index,
			Excludes: source.Excludes, ExcludeFromFile: source.ExcludeFromFile,
			ExcludeIfPresent: source.ExcludeIfPresent,
			MaxFileSize:      maximum,
		})
	}
	return sources
}

func configuredImportOptions(
	config *galleryConfig,
	sources []gallerypipeline.Source,
	extractorOptions extractor.PipelineOptions,
	services *plugins.Services,
) gallerypipeline.ImportOptions {
	options := gallerypipeline.ImportOptions{
		Sources: sources, StorageDir: config.Storage.Dir,
		DatabaseFile: config.Database.File, Services: services,
		Extractor: extractorOptions,
	}
	return options
}
