package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/common"
	galleryindex "github.com/reveries-gallery/reveries/go/internal/index"
	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/storage"
)

// BuildOptions identifies the indices, storage, output, and remote mappings.
type BuildOptions struct {
	IndexFiles   []string
	Journal      string
	StorageDir   string
	DatabaseFile string
	Services     *plugins.Services
	Now          func() time.Time
}

// BuildResult reports the entries written by Build.
type BuildResult struct {
	Entries int
	Changed bool
}

// Build maps index and extraction data and atomically publishes a database.
func Build(ctx context.Context, options BuildOptions) (BuildResult, error) {
	if len(options.IndexFiles) == 0 || options.StorageDir == "" || options.DatabaseFile == "" {
		return BuildResult{}, errors.New("database build requires indices, storage, and output")
	}
	current := time.Now().UTC()
	if options.Now != nil {
		current = options.Now().UTC()
	}
	updated := isoTime(current)
	byID := map[string]*common.JSObject{}
	order := []string{}
	for _, indexFile := range options.IndexFiles {
		if err := ctx.Err(); err != nil {
			return BuildResult{}, err
		}
		file, exists, err := galleryindex.Read(indexFile)
		if err != nil {
			return BuildResult{}, err
		}
		if !exists {
			return BuildResult{}, fmt.Errorf("index %s does not exist", indexFile)
		}
		items := file.Data
		if options.Journal != "" {
			journal, err := galleryindex.ReadJournal(indexFile, options.Journal)
			if err != nil {
				return BuildResult{}, err
			}
			if journal.IndexCreated != file.Created {
				return BuildResult{}, fmt.Errorf("journal is for index %s, current index was created %s", journal.IndexCreated, file.Created)
			}
			items = applyJournalEntries(items, journal.Data)
		}
		indexName := strings.TrimSuffix(filepath.Base(indexFile), filepath.Ext(indexFile))
		for _, item := range items {
			if !item.IsFile || item.SHA1Sum == "" || item.Size <= 0 {
				continue
			}
			mediaType := mediaTypeByName(item.Filename)
			if mediaType == "" || mediaType == "meta" {
				continue
			}
			fileValue := orderedFile(item, indexName, mediaType)
			if existing := byID[item.SHA1Sum]; existing != nil {
				appendFile(existing, fileValue)
				continue
			}
			entry, err := mapEntry(item, indexName, mediaType, updated, options.StorageDir, options.Services)
			if err != nil {
				return BuildResult{}, fmt.Errorf("map %s:%s: %w", indexName, item.Filename, err)
			}
			byID[item.SHA1Sum] = entry
			order = append(order, item.SHA1Sum)
		}
	}
	entries := make([]*common.JSObject, 0, len(order))
	for _, id := range order {
		entry := byID[id]
		serialized, err := common.Serialize(entry, "hash")
		if err != nil {
			return BuildResult{}, fmt.Errorf("hash entry %s: %w", id, err)
		}
		setProperty(entry, "hash", common.CreateHash(serialized))
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(left, right int) bool {
		return propertyString(entries[left], "date") > propertyString(entries[right], "date")
	})
	document := struct {
		Type    string             `json:"type"`
		Created string             `json:"created"`
		Data    []*common.JSObject `json:"data"`
	}{Type: DatabaseFileType().String(), Created: updated, Data: entries}
	data, err := json.Marshal(document)
	if err != nil {
		return BuildResult{}, err
	}
	previous, readErr := readCompressed(options.DatabaseFile)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return BuildResult{}, fmt.Errorf("read existing database: %w", readErr)
	}
	unchanged, err := sameDatabaseEntries(previous, entries)
	if err != nil {
		return BuildResult{}, fmt.Errorf("validate existing database: %w", err)
	}
	if unchanged {
		return BuildResult{Entries: len(entries), Changed: false}, nil
	}
	if err := writeCompressedAtomic(options.DatabaseFile, data); err != nil {
		return BuildResult{}, err
	}
	validated, err := readCompressed(options.DatabaseFile)
	if err != nil || !bytes.Equal(validated, data) {
		return BuildResult{}, fmt.Errorf("validate database publication: %w", err)
	}
	return BuildResult{Entries: len(entries), Changed: true}, nil
}

func sameDatabaseEntries(previous []byte, entries []*common.JSObject) (bool, error) {
	if len(previous) == 0 {
		return false, nil
	}
	var document struct {
		Type string            `json:"type"`
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(previous, &document); err != nil {
		return false, err
	}
	if !DatabaseFileType().IsCompatibleType(document.Type) {
		return false, fmt.Errorf("incompatible database type %q", document.Type)
	}
	want, err := json.Marshal(entries)
	if err != nil {
		return false, err
	}
	got, err := json.Marshal(document.Data)
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, want), nil
}

func mapEntry(item galleryindex.Entry, indexName, mediaType, updated, storageDir string, services *plugins.Services) (*common.JSObject, error) {
	stored, err := storage.ReadEntryFiles(storage.Entry{
		IndexName: indexName, Filename: item.Filename, SHA1Sum: item.SHA1Sum,
	}, storageDir)
	if err != nil {
		return nil, err
	}
	date := item.Mtime
	metadata := map[string]any{}
	for _, name := range stored.Meta.Names() {
		raw, _ := stored.Meta.Get(name)
		var value any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("decode metadata %s: %w", name, err)
		}
		metadata[name] = value
	}
	if exif, ok := metadata["exif"].(map[string]any); ok {
		date = firstExifDate(exif, date)
	}
	previews := []string{}
	for _, name := range stored.Files {
		if strings.Contains(filepath.Base(name), "-preview") || strings.HasSuffix(name, "-video-poster.jpg") {
			previews = append(previews, filepath.ToSlash(name))
		}
	}
	sort.Strings(previews)
	entry := &common.JSObject{Properties: []common.Property{
		{Name: "id", Value: item.SHA1Sum}, {Name: "hash", Value: ""},
		{Name: "type", Value: mediaType}, {Name: "date", Value: date},
		{Name: "updated", Value: updated},
		{Name: "files", Value: []*common.JSObject{orderedFile(item, indexName, mediaType)}},
		{Name: "previews", Value: previews}, {Name: "plugin", Value: map[string]any{}},
	}}
	mapKnownMetadata(entry, metadata)
	if services != nil {
		media := map[string]any{"plugin": map[string]any{}}
		for _, status := range services.Status() {
			service, found := services.Service(status.Name)
			if !found {
				continue
			}
			for _, capability := range service.Descriptor.Capabilities {
				key := storage.GetMetaKeyName(item.SHA1Sum + "-" + capability.EntrySuffix)
				value, found := metadata[key]
				if found {
					if err := plugins.FoldFields(value, capability.Fields, media); err != nil {
						return nil, err
					}
				}
			}
		}
		setProperty(entry, "plugin", media["plugin"])
	}
	return entry, nil
}

func applyJournalEntries(current []galleryindex.Entry, changes galleryindex.Changes) []galleryindex.Entry {
	byName := make(map[string]galleryindex.Entry, len(current)+len(changes.Adds))
	for _, entry := range current {
		byName[entry.Filename] = entry
	}
	for _, entry := range changes.Removes {
		delete(byName, entry.Filename)
	}
	for _, entry := range changes.Changes {
		byName[entry.Filename] = entry
	}
	for _, entry := range changes.Adds {
		byName[entry.Filename] = entry
	}
	result := make([]galleryindex.Entry, 0, len(byName))
	for _, entry := range byName {
		result = append(result, entry)
	}
	sort.Slice(result, func(left, right int) bool { return result[left].Filename < result[right].Filename })
	return result
}

func mapKnownMetadata(entry *common.JSObject, metadata map[string]any) {
	if exif, ok := metadata["exif"].(map[string]any); ok {
		width, height := exif["ImageWidth"], exif["ImageHeight"]
		if orientation, ok := number(exif["Orientation"]); ok && orientation >= 5 {
			width, height = height, width
		}
		if width != nil {
			setProperty(entry, "width", width)
		}
		if height != nil {
			setProperty(entry, "height", height)
		}
		if orientation := exif["Orientation"]; orientation != nil {
			setProperty(entry, "orientation", orientation)
		}
	}
	for _, name := range []string{"vibrantColors", "objects", "faces"} {
		if value, ok := metadata[name]; ok {
			setProperty(entry, name, value)
		}
	}
	if value, ok := metadata["similarityEmbeddings"]; ok {
		setProperty(entry, "similarityEmbeddings", value)
	}
	if value, ok := metadata["semanticEmbeddings"].(map[string]any); ok {
		data, dataOK := value["data"].([]any)
		model, modelOK := value["model"].(string)
		version, versionOK := value["version"].(string)
		if dataOK && len(data) > 0 && modelOK && model == "siglip" && versionOK {
			setProperty(entry, "semanticEmbedding", map[string]any{
				"schema": 1, "model": model, "version": version,
				"dimensions": len(data), "encoding": "float32", "data": data,
			})
		}
	}
}

func orderedFile(item galleryindex.Entry, indexName, mediaType string) *common.JSObject {
	return &common.JSObject{Properties: []common.Property{
		{Name: "id", Value: item.SHA1Sum}, {Name: "index", Value: indexName},
		{Name: "type", Value: mediaType}, {Name: "size", Value: item.Size},
		{Name: "filename", Value: filepath.ToSlash(item.Filename)},
	}}
}

func appendFile(entry *common.JSObject, file *common.JSObject) {
	for index := range entry.Properties {
		if entry.Properties[index].Name == "files" {
			entry.Properties[index].Value = append(entry.Properties[index].Value.([]*common.JSObject), file)
		}
	}
}

func propertyString(entry *common.JSObject, name string) string {
	for _, property := range entry.Properties {
		if property.Name == name {
			value, _ := property.Value.(string)
			return value
		}
	}
	return ""
}

func firstExifDate(exif map[string]any, fallback string) string {
	for _, key := range []string{"GPSDateTime", "SubSecDateTimeOriginal", "DateTimeOriginal", "CreateDate"} {
		value, ok := exif[key].(string)
		if !ok || len(value) < 19 || strings.HasPrefix(value, "0000") {
			continue
		}
		normalized := value[:4] + "-" + value[5:7] + "-" + value[8:10] + "T" + value[11:]
		if parsed, err := time.Parse("2006-01-02T15:04:05", normalized); err == nil {
			return isoTime(parsed)
		}
	}
	return fallback
}

func number(value any) (float64, bool) {
	switch value := value.(type) {
	case json.Number:
		result, err := value.Float64()
		return result, err == nil
	case float64:
		return value, true
	default:
		return 0, false
	}
}

func mediaTypeByName(filename string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), ".")) {
	case "jpg", "jpeg", "png", "gif", "webp", "tif", "tiff", "heic", "heif", "avif":
		return "image"
	case "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "raf":
		return "rawImage"
	case "mp4", "mov", "m4v", "avi", "mkv", "webm":
		return "video"
	case "xmp", "json":
		return "meta"
	default:
		return ""
	}
}

func isoTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000Z") }

func writeCompressedAtomic(filename string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(filename), ".database-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	written := false
	defer func() {
		if !written {
			_ = os.Remove(name)
		}
	}()
	writer := gzip.NewWriter(temporary)
	writer.Header.OS = 3
	_, writeErr := writer.Write(data)
	err = errors.Join(writeErr, writer.Close(), temporary.Sync(), temporary.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(name, filename); err != nil {
		return err
	}
	written = true
	return nil
}

func readCompressed(filename string) ([]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	var output bytes.Buffer
	_, copyErr := output.ReadFrom(reader)
	err = errors.Join(copyErr, reader.Close(), file.Close())
	return output.Bytes(), err
}
