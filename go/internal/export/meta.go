// Package export writes local metadata sidecars.
package export

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/atomicfile"
	"github.com/reveries-gallery/reveries/go/internal/events"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
)

// MetaOptions selects a database, events, indices, change cutoff, and dry-run mode.
type MetaOptions struct {
	DatabaseFile string
	EventsFile   string
	IndexFiles   []string
	ChangesAfter string
	DryRun       bool
	Exiftool     string
}

// MetaResult reports XMP sidecars selected and written.
type MetaResult struct{ Selected, Written int }

var errExternalSidecar = errors.New("external sidecar")

// ExportMeta applies durable events and publishes tag changes to XMP sidecars.
func ExportMeta(options MetaOptions) (MetaResult, error) {
	roots, err := indexRoots(options.IndexFiles)
	if err != nil {
		return MetaResult{}, err
	}
	records, err := changedMetadata(options)
	if err != nil {
		return MetaResult{}, err
	}
	result := MetaResult{}
	for _, record := range records {
		if len(record.entry.Files) == 0 {
			continue
		}
		for _, primary := range record.entry.Files {
			if strings.EqualFold(filepath.Ext(primary.Filename), ".xmp") {
				continue
			}
			root := roots[primary.Index]
			if root == "" {
				continue
			}
			result.Selected++
			sidecar, exists, err := metadataSidecar(root, record.entry, primary)
			if errors.Is(err, errExternalSidecar) {
				continue
			}
			if err != nil {
				return result, err
			}
			if options.DryRun {
				continue
			}
			if !exists && len(record.taggable.TagsValue()) == 0 {
				continue
			}
			if err := writeMetadataSidecar(
				sidecar, record.taggable.TagsValue(), exists, options.Exiftool,
			); err != nil {
				return result, err
			}
			result.Written++
		}
	}
	return result, nil
}

type metadataDatabase struct {
	Type string            `json:"type"`
	Data []json.RawMessage `json:"data"`
}

type metadataEntry struct {
	ID    string         `json:"id"`
	Files []metadataFile `json:"files"`
}

type metadataFile struct {
	ID       string `json:"id"`
	Index    string `json:"index"`
	Filename string `json:"filename"`
}

type metadataRecord struct {
	entry    metadataEntry
	taggable *metadataTaggable
}

type metadataTaggable struct {
	events.Taggable
}

func (entry *metadataTaggable) TagsValue() []string {
	if entry.Tags == nil {
		return nil
	}
	return *entry.Tags
}

func indexRoots(files []string) (map[string]string, error) {
	roots := map[string]string{}
	for _, filename := range files {
		index, exists, err := galleryindex.Read(filename)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("index %s does not exist", filename)
		}
		name := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		roots[name] = index.Base
	}
	return roots, nil
}

func changedMetadata(options MetaOptions) ([]metadataRecord, error) {
	if options.EventsFile == "" {
		return nil, errors.New("metadata export requires an events file")
	}
	eventDatabase, err := events.Read(options.EventsFile)
	if errors.Is(err, os.ErrNotExist) {
		return []metadataRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(eventDatabase.Data) == 0 {
		return []metadataRecord{}, nil
	}
	document, err := readDatabase(options.DatabaseFile)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(document.Type, "home-gallery/database@1.") {
		return nil, fmt.Errorf("incompatible database type %q", document.Type)
	}
	records := make([]metadataRecord, len(document.Data))
	taggables := make([]*events.Taggable, len(document.Data))
	originalTags := make([][]string, len(document.Data))
	byTaggable := make(map[*events.Taggable]int, len(document.Data))
	for index, raw := range document.Data {
		if err := json.Unmarshal(raw, &records[index].entry); err != nil {
			return nil, fmt.Errorf("decode entry %d: %w", index, err)
		}
		taggable := &metadataTaggable{}
		if err := json.Unmarshal(raw, &taggable.Taggable); err != nil {
			return nil, fmt.Errorf("decode entry %d events: %w", index, err)
		}
		records[index].taggable = taggable
		taggables[index] = &taggable.Taggable
		originalTags[index] = append([]string(nil), taggable.TagsValue()...)
		byTaggable[&taggable.Taggable] = index
	}
	changed := events.Apply(taggables, eventDatabase.Data)
	cutoff, err := parseChangesAfter(options.ChangesAfter)
	if err != nil {
		return nil, err
	}
	selected := make([]metadataRecord, 0, len(changed))
	for _, taggable := range changed {
		index := byTaggable[taggable]
		record := records[index]
		if slices.Equal(originalTags[index], record.taggable.TagsValue()) {
			continue
		}
		if cutoff != "" && (taggable.Updated == nil || *taggable.Updated < cutoff) {
			continue
		}
		selected = append(selected, record)
	}
	return selected, nil
}

func parseChangesAfter(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", fmt.Errorf(
			"invalid changes-after %q: use an ISO 8601 timestamp: %w", value, err,
		)
	}
	return parsed.UTC().Format("2006-01-02T15:04:05.000Z"), nil
}

func metadataSidecar(
	root string,
	entry metadataEntry,
	primaryFile metadataFile,
) (string, bool, error) {
	primary, err := containedExisting(root, primaryFile.Filename)
	if err != nil {
		return "", false, err
	}
	directory := filepath.Dir(primary)
	names, err := os.ReadDir(directory)
	if err != nil {
		return "", false, err
	}
	files := make([]string, 0, len(names))
	for _, item := range names {
		if item.Type().IsRegular() || item.Type()&os.ModeSymlink != 0 {
			files = append(files, item.Name())
		}
	}
	sort.SliceStable(files, func(left, right int) bool {
		if len(files[left]) != len(files[right]) {
			return len(files[left]) < len(files[right])
		}
		return files[left] < files[right]
	})
	main := filepath.Base(primary)
	candidates := []string{main + ".xmp"}
	stem := strings.TrimSuffix(main, filepath.Ext(main))
	if stem != main {
		candidates = append(candidates, stem+".xmp")
	}
	selected := candidates[0]
	exists := false
	for _, candidate := range candidates {
		for _, name := range files {
			if strings.EqualFold(name, candidate) {
				selected = name
				exists = true
				break
			}
		}
		if exists {
			break
		}
	}
	relative, err := filepath.Rel(root, filepath.Join(directory, selected))
	if err != nil {
		return "", false, err
	}
	if !exists {
		path, err := containedDestination(root, relative)
		return path, false, err
	}
	path, err := containedExisting(root, relative)
	if err != nil {
		return "", false, err
	}
	indexed, checksum := indexedSidecar(entry.Files, primaryFile.Index, relative)
	if !indexed {
		return "", false, fmt.Errorf(
			"%w: sidecar %s is not indexed; import it before metadata export",
			errExternalSidecar, path,
		)
	}
	if checksum != "" {
		actual, err := sha1File(path)
		if err != nil {
			return "", false, err
		}
		if actual != checksum {
			return "", false, fmt.Errorf(
				"%w: sidecar %s changed: expected checksum %s but got %s",
				errExternalSidecar, path, checksum, actual,
			)
		}
	}
	return path, true, nil
}

func indexedSidecar(
	files []metadataFile,
	index string,
	relative string,
) (bool, string) {
	clean := filepath.Clean(relative)
	for _, file := range files[1:] {
		if file.Index == index &&
			filepath.Clean(filepath.FromSlash(file.Filename)) == clean {
			return true, file.ID
		}
	}
	return false, ""
}

func writeMetadataSidecar(
	filename string,
	tags []string,
	exists bool,
	exiftool string,
) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	temporary, err := atomicfile.Create(filename, ".xmp-")
	if err != nil {
		return err
	}
	name := temporary.Name()
	closed := false
	defer func() {
		if !closed {
			// The metadata error is more useful than a temporary close error.
			_ = temporary.Close()
		}
		// The metadata error is more useful than a temporary cleanup error.
		_ = os.Remove(name)
	}()
	if exists {
		input, err := os.Open(filename)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(temporary, input)
		err = errors.Join(copyErr, input.Close(), temporary.Sync(), temporary.Close())
		closed = true
		if err != nil {
			return err
		}
		if exiftool == "" {
			exiftool = "exiftool"
		}
		args := []string{"-overwrite_original"}
		for _, field := range []string{
			"XMP-dc:Subject", "XMP-digiKam:TagsList",
			"XMP-lr:HierarchicalSubject",
		} {
			if len(tags) == 0 {
				args = append(args, "-"+field+"=")
				continue
			}
			for _, tag := range tags {
				args = append(args, "-"+field+"="+tag)
			}
		}
		args = append(args, name)
		output, err := exec.CommandContext(context.Background(), exiftool, args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("update sidecar %s: %w: %s", filename, err, bytes.TrimSpace(output))
		}
		if err := os.Rename(name, filename); err != nil {
			return err
		}
		return nil
	}
	data, err := xmpTags(tags)
	if err != nil {
		return err
	}
	_, writeErr := temporary.Write(data)
	err = errors.Join(writeErr, temporary.Sync(), temporary.Close())
	closed = true
	if err != nil {
		return err
	}
	if err := os.Link(name, filename); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("sidecar %s appeared during export; refusing to overwrite it", filename)
		}
		return err
	}
	return nil
}

func readDatabase(filename string) (metadataDatabase, error) {
	file, err := os.Open(filename)
	if err != nil {
		return metadataDatabase{}, err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		// The gzip header error is the actionable failure.
		_ = file.Close()
		return metadataDatabase{}, err
	}
	data, readErr := io.ReadAll(reader)
	err = errors.Join(readErr, reader.Close(), file.Close())
	if err != nil {
		return metadataDatabase{}, err
	}
	var document metadataDatabase
	if err := json.Unmarshal(data, &document); err != nil {
		return metadataDatabase{}, err
	}
	return document, nil
}

func xmpTags(tags []string) ([]byte, error) {
	var output bytes.Buffer
	output.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	output.WriteString(`<x:xmpmeta xmlns:x="adobe:ns:meta/">`)
	output.WriteString(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">`)
	output.WriteString(`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:digiKam="http://www.digikam.org/" xmlns:lr="http://ns.adobe.com/lightroom/1.0/">`)
	for _, field := range []struct {
		name, container string
	}{
		{"dc:subject", "Bag"},
		{"digiKam:TagsList", "Seq"},
		{"lr:hierarchicalSubject", "Bag"},
	} {
		output.WriteString("<")
		output.WriteString(field.name)
		output.WriteString("><rdf:")
		output.WriteString(field.container)
		output.WriteString(">")
		for _, tag := range tags {
			output.WriteString("<rdf:li>")
			if err := xml.EscapeText(&output, []byte(tag)); err != nil {
				return nil, err
			}
			output.WriteString("</rdf:li>")
		}
		output.WriteString("</rdf:")
		output.WriteString(field.container)
		output.WriteString("></")
		output.WriteString(field.name)
		output.WriteString(">")
	}
	output.WriteString(`</rdf:Description></rdf:RDF></x:xmpmeta>` + "\n")
	return output.Bytes(), nil
}

func sha1File(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	hash := sha1.New()
	_, copyErr := io.Copy(hash, file)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func containedExisting(root, relative string) (string, error) {
	destination, err := containedDestination(root, relative)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(destination)
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if !pathContained(base, resolved) {
		return "", fmt.Errorf("path %q escapes source root %s", relative, root)
	}
	return resolved, nil
}

func containedDestination(root, relative string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe source path %q", relative)
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Join(root, filepath.Dir(clean)))
	if err != nil {
		return "", err
	}
	if !pathContained(base, parent) {
		return "", fmt.Errorf("path %q escapes source root %s", relative, root)
	}
	return filepath.Join(parent, filepath.Base(clean)), nil
}

func pathContained(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
