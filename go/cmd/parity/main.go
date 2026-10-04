package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

type toFixedRequest struct {
	Value  float64 `json:"value"`
	Digits int     `json:"digits"`
}

type semVerRequest struct {
	Operation string  `json:"operation"`
	Version   string  `json:"version"`
	Other     *string `json:"other"`
}

type galleryFileTypeRequest struct {
	Operation       string  `json:"operation"`
	Type            string  `json:"type"`
	MinVersion      *string `json:"minVersion"`
	OtherType       *string `json:"otherType"`
	OtherMinVersion *string `json:"otherMinVersion"`
	Candidate       *string `json:"candidate"`
}

type semVerSnapshot struct {
	Major        any    `json:"major"`
	Minor        any    `json:"minor"`
	Patch        any    `json:"patch"`
	VersionDepth int    `json:"versionDepth"`
	HasMinor     bool   `json:"hasMinor"`
	HasPatch     bool   `json:"hasPatch"`
	String       string `json:"string"`
}

type galleryFileTypeSnapshot struct {
	Name      string         `json:"name"`
	SemVer    semVerSnapshot `json:"semVer"`
	MinSemVer semVerSnapshot `json:"minSemVer"`
	String    string         `json:"string"`
}

type semVerComparison struct {
	GreaterThan        bool `json:"gt"`
	GreaterThanOrEqual bool `json:"ge"`
	Compatible         bool `json:"compatible"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Failed:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("expected one parity component")
	}

	handlers := map[string]func(*json.Decoder) (any, error){
		"cli.command-defaults":     handleCLICommandDefaults,
		"cli.defaults":             handleCLIDefaults,
		"cli.env":                  handleCLI,
		"cli.arg-mappings":         handleCLIArgMappings,
		"cli.find-config":          handleCLIFind,
		"cli.read":                 handleCLIRead,
		"cli.command":              handleCLICommand,
		"cli.options":              handleCLIOptions,
		"cli.resolve":              handleCLIResolve,
		"cli.resolve-config":       handleCLIConfig,
		"cli.map":                  handleCLIMap,
		"cli.transform":            handleCLITransform,
		"cli.validate":             handleCLIValidate,
		"common.filesystem":        handleFilesystem,
		"common.format":            handleFormat,
		"common.gallery-file-type": handleGalleryFileType,
		"common.hash":              handleHash,
		"common.js-sort":           handleJSSort,
		"common.lru":               handleLRU,
		"common.serialize":         handleSerialize,
		"common.semver":            handleSemVer,
		"common.tofixed":           handleToFixed,
		"database":                 handleDatabase,
		"events":                   handleEvents,
		"extractor":                handleExtractor,
		"extractor.exif":           handleExif,
		"extractor.exif-read":      handleExifRead,
		"extractor.ffprobe":        handleFFProbe,
		"extractor.ffprobe-read":   handleFFProbeRead,
		"extractor.frames":         handleFrames,
		"extractor.geo":            handleGeo,
		"extractor.poster":         handlePoster,
		"extractor.preview":        handlePreview,
		"extractor.raw-preview":    handleRawPreviewExif,
		"extractor.native":         handleNative,
		"logging.structured":       handleStructuredLogging,
		"logging.transport":        handleLogging,
		"parity.runtime":           handleParityRuntime,
		"process.manager":          handleProcess,
		"plugins":                  handlePlugins,
		"query.parser":             handleQuery,
		"query.compare":            handleQueryCompare,
		"query.table":              handleQueryTable,
		"query.filters":            handleQueryFilters,
		"query.order":              handleQueryOrder,
		"query.run":                handleQueryRun,
		"query.transform":          handleQueryTransform,
		"query.utils":              handleQueryUtils,
		"server":                   handleServer,
		"server.social":            handleSocial,
		"server.cache":             handleCache,
		"server.database-route":    handleDatabaseRoute,
		"server.first-entries":     handleFirstEntries,
		"server.query-context":     handleQueryContext,
		"server.error":             handleAPIError,
		"server.events":            handleServerEvents,
		"server.sanitize":          handleSanitize,
		"server.text-embed":        handleTextEmbed,
		"server.sources":           handleSources,
		"server.query-cache":       handleQueryCache,
		"server.webapp":            handleWebapp,
		"stream.json":              handleStreamJSON,
		"stream.sync":              handleStream,
		"storage.contracts":        handleStorage,
	}
	handler, ok := handlers[os.Args[1]]
	if !ok {
		return fmt.Errorf("unknown parity component %q", os.Args[1])
	}

	result, err := handler(json.NewDecoder(os.Stdin))
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func handleSemVer(decoder *json.Decoder) (any, error) {
	var request semVerRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode semver request: %w", err)
	}

	version := common.NewSemVer(request.Version)
	switch request.Operation {
	case "inspect":
		return snapshotSemVer(version), nil
	case "compare":
		if request.Other == nil {
			return nil, errors.New("compare requires other")
		}
		other := common.NewSemVer(*request.Other)
		return semVerComparison{
			GreaterThan:        version.GreaterThan(other),
			GreaterThanOrEqual: version.GreaterThanOrEqual(other),
			Compatible:         version.IsCompatible(other),
		}, nil
	default:
		return nil, fmt.Errorf("unknown semver operation %q", request.Operation)
	}
}

func handleToFixed(decoder *json.Decoder) (any, error) {
	var requests []toFixedRequest
	if err := decoder.Decode(&requests); err != nil {
		return nil, fmt.Errorf("decode toFixed request: %w", err)
	}

	results := make([]string, len(requests))
	for index, request := range requests {
		results[index] = common.ToFixed(request.Value, request.Digits)
	}
	return results, nil
}

func handleGalleryFileType(decoder *json.Decoder) (any, error) {
	var request galleryFileTypeRequest
	if err := decoder.Decode(&request); err != nil {
		return nil, fmt.Errorf("decode gallery file type request: %w", err)
	}

	fileType := common.NewGalleryFileType(request.Type, request.MinVersion)
	switch request.Operation {
	case "inspect":
		return snapshotGalleryFileType(fileType), nil
	case "isFileType":
		return map[string]bool{
			"valid": request.Candidate != nil &&
				common.IsGalleryFileType(*request.Candidate),
		}, nil
	case "compare":
		if request.OtherType == nil {
			return nil, errors.New("compare requires otherType")
		}
		other := common.NewGalleryFileType(
			*request.OtherType,
			request.OtherMinVersion,
		)
		return map[string]bool{"compatible": fileType.IsCompatible(other)}, nil
	case "compatibleType":
		return map[string]bool{
			"compatible": request.Candidate != nil &&
				fileType.IsCompatibleType(*request.Candidate),
		}, nil
	default:
		return nil, fmt.Errorf(
			"unknown gallery file type operation %q",
			request.Operation,
		)
	}
}

func snapshotSemVer(version *common.SemVer) semVerSnapshot {
	return semVerSnapshot{
		Major:        wireNumber(version.Major),
		Minor:        wireNumber(version.Minor),
		Patch:        wireNumber(version.Patch),
		VersionDepth: version.VersionDepth,
		HasMinor:     version.HasMinor(),
		HasPatch:     version.HasPatch(),
		String:       version.String(),
	}
}

func snapshotGalleryFileType(
	fileType *common.GalleryFileType,
) galleryFileTypeSnapshot {
	return galleryFileTypeSnapshot{
		Name:      fileType.Name,
		SemVer:    snapshotSemVer(fileType.SemVer),
		MinSemVer: snapshotSemVer(fileType.MinSemVer),
		String:    fileType.String(),
	}
}

func wireNumber(value float64) any {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case value == 0 && math.Signbit(value):
		return "-0"
	default:
		return value
	}
}
