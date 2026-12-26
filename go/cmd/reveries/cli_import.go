package main

import (
	"context"
	"fmt"
	"strings"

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

func runImportCLI(ctx context.Context, args []string, runtime cliRuntime) error {
	flags := newFlagSet("reveries run import", runtime.out)
	var configFile string
	flags.StringVar(&configFile, "config", "", "Configuration file")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	prepared, err := loadCommandConfig(configFile, runtime)
	if err != nil {
		return err
	}
	if err := gallerycli.ValidateConfig(prepared.Config); err != nil {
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
	sources := configuredPipelineSources(config)
	services, err := loadConfiguredPluginServices(ctx, config, runtime.plugins)
	if err != nil {
		return err
	}
	options := configuredImportOptions(config, sources, extractorOptions, services)
	options.Logf = func(format string, values ...any) {
		// a closed stderr has nowhere left to report to
		_, _ = fmt.Fprintf(runtime.err, format+"\n", values...)
	}
	result, err := gallerypipeline.Import(ctx, options)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	_, err = fmt.Fprintf(runtime.out, "imported %d files, extracted %d, database %d entries\n", result.Indexed, result.Extracted, result.Entries)
	if err == nil && len(result.Unreadable) > 0 {
		return &cliExitError{Code: 1, Err: fmt.Errorf(
			"cannot read %d files: %s", len(result.Unreadable), strings.Join(result.Unreadable, ", "),
		)}
	}
	return err
}

func configuredPipelineSources(config *galleryConfig) []gallerypipeline.Source {
	sources := make([]gallerypipeline.Source, 0, len(config.Sources))
	for _, source := range config.Sources {
		sources = append(sources, gallerypipeline.Source{
			Directory: source.Dir, IndexFile: source.Index,
			Excludes: source.Excludes, ExcludeFromFile: source.ExcludeFromFile,
			ExcludeIfPresent: source.ExcludeIfPresent,
			MaxFileSize:      source.MaxFileSize,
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
