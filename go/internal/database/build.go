// Package database ports the gallery database contract: its file type and the
// values its entries derive.
package database

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kronael/reveries/go/internal/atomicfile"
	"github.com/kronael/reveries/go/internal/common"
	galleryindex "github.com/kronael/reveries/go/internal/index"
	"github.com/kronael/reveries/go/internal/plugins"
	"github.com/kronael/reveries/go/internal/storage"
)

// DatabaseFileType reports the file type the current code writes.
func DatabaseFileType() *common.GalleryFileType {
	minVersion := "1.0.0"
	return common.NewGalleryFileType(
		"home-gallery/database@1.3.0", &minVersion,
	)
}

// BuildOptions identifies the indices, storage, output, and remote mappings.
type BuildOptions struct {
	IndexFiles        []string
	Journal           string
	JournalIndexFiles []string
	StorageDir        string
	DatabaseFile      string
	Excludes          []string
	ExcludeFromFile   string
	SupportedTypes    []string
	Services          *plugins.Services
	Registry          *plugins.ExtensionRegistry
	Now               func() time.Time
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
	if options.Registry == nil {
		options.Registry = plugins.RegistryFromContext(ctx)
	}
	var mappers []plugins.DatabaseMapper
	if options.Registry != nil {
		var err error
		mappers, err = options.Registry.DatabaseMappers()
		if err != nil {
			return BuildResult{}, fmt.Errorf("resolve compiled database mappers: %w", err)
		}
	}
	excludes, err := databaseExcludes(options.Excludes, options.ExcludeFromFile)
	if err != nil {
		return BuildResult{}, err
	}
	supported := options.SupportedTypes
	if len(supported) == 0 {
		supported = []string{"image", "rawImage", "video"}
	}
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
		if options.Journal != "" && usesJournal(indexFile, options.JournalIndexFiles) {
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
		filtered := make([]galleryindex.Entry, 0, len(items))
		for _, item := range items {
			if !excludes.Excluded(filepath.ToSlash(item.Filename), false) {
				filtered = append(filtered, item)
			}
		}
		groups, err := groupIndexEntries(filtered)
		if err != nil {
			return BuildResult{}, fmt.Errorf("group sidecars in %s: %w", indexFile, err)
		}
		for _, group := range groups {
			item := group.item
			if !item.IsFile || item.SHA1Sum == "" || item.Size <= 0 {
				continue
			}
			mediaType := mediaTypeByName(item.Filename)
			if mediaType == "" || !stringIncluded(supported, mediaType) {
				continue
			}
			fileValue := orderedFile(item, indexName, mediaType)
			if existing := byID[item.SHA1Sum]; existing != nil {
				appendFile(existing, fileValue)
				for _, sidecar := range group.sidecars {
					appendFile(existing, orderedFile(sidecar.item, indexName, mediaTypeByName(sidecar.item.Filename)))
				}
				continue
			}
			entryUpdated := item.Created
			if entryUpdated == "" {
				entryUpdated = item.Mtime
			}
			entry, err := mapEntry(ctx, group, indexName, mediaType, entryUpdated, options.StorageDir, options.Services, mappers)
			if err != nil {
				return BuildResult{}, fmt.Errorf("map %s:%s: %w", indexName, item.Filename, err)
			}
			byID[item.SHA1Sum] = entry
			order = append(order, item.SHA1Sum)
		}
	}
	entries := make([]*common.JSObject, 0, len(order))
	mediaCaches := map[string][]*storage.Media{}
	for _, id := range order {
		entry := byID[id]
		serialized, err := common.Serialize(entry, "hash")
		if err != nil {
			return BuildResult{}, fmt.Errorf("hash entry %s: %w", id, err)
		}
		setProperty(entry, "hash", common.CreateHash(serialized))
		entries = append(entries, entry)
		data, err := json.Marshal(entry)
		if err != nil {
			return BuildResult{}, fmt.Errorf("serialize media cache entry %s: %w", id, err)
		}
		media, err := storage.NewMedia(data)
		if err != nil {
			return BuildResult{}, fmt.Errorf("create media cache entry %s: %w", id, err)
		}
		cacheFile, err := storage.GetMediaCacheFilename(media)
		if err != nil {
			return BuildResult{}, fmt.Errorf("locate media cache entry %s: %w", id, err)
		}
		mediaCaches[cacheFile] = append(mediaCaches[cacheFile], media)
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
	cacheFiles := make([]string, 0, len(mediaCaches))
	for cacheFile := range mediaCaches {
		cacheFiles = append(cacheFiles, cacheFile)
	}
	sort.Strings(cacheFiles)
	for _, cacheFile := range cacheFiles {
		if _, err := storage.UpdateMediaCache(options.StorageDir, cacheFile, mediaCaches[cacheFile], storage.Clock(options.Now)); err != nil {
			return BuildResult{}, fmt.Errorf("update media cache %s: %w", cacheFile, err)
		}
	}
	if err := writeCompressedAtomic(options.DatabaseFile, data); err != nil {
		return BuildResult{}, err
	}
	validated, err := readCompressed(options.DatabaseFile)
	if err != nil {
		return BuildResult{}, fmt.Errorf("validate database publication: %w", err)
	}
	if !bytes.Equal(validated, data) {
		return BuildResult{}, errors.New("validate database publication: content mismatch")
	}
	return BuildResult{Entries: len(entries), Changed: true}, nil
}

func databaseExcludes(configured []string, filename string) (*galleryindex.IgnoreMatcher, error) {
	patterns := append([]string(nil), configured...)
	if filename != "" {
		data, err := os.ReadFile(filename)
		if err != nil {
			return nil, fmt.Errorf("read database excludes %s: %w", filename, err)
		}
		patterns = append(patterns, strings.Split(string(data), "\n")...)
	}
	return galleryindex.NewIgnoreMatcher(patterns)
}

func stringIncluded(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func usesJournal(indexFile string, selected []string) bool {
	if selected == nil {
		return true
	}
	for _, filename := range selected {
		if filename == indexFile {
			return true
		}
	}
	return false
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

type groupedIndexEntry struct {
	item     galleryindex.Entry
	sidecars []*groupedIndexEntry
}

func (entry *groupedIndexEntry) SidecarFilename() string { return entry.item.Filename }
func (entry *groupedIndexEntry) SidecarSize() float64    { return float64(entry.item.Size) }
func (entry *groupedIndexEntry) SetSidecarList(sidecars *[]*groupedIndexEntry) {
	if sidecars == nil {
		entry.sidecars = nil
		return
	}
	entry.sidecars = *sidecars
}

func groupIndexEntries(items []galleryindex.Entry) ([]*groupedIndexEntry, error) {
	byDirectory := map[string][]*groupedIndexEntry{}
	directories := []string{}
	for _, item := range items {
		if !item.IsFile || item.SHA1Sum == "" || item.Size <= 0 {
			continue
		}
		directory := filepath.ToSlash(filepath.Dir(item.Filename))
		if _, exists := byDirectory[directory]; !exists {
			directories = append(directories, directory)
		}
		byDirectory[directory] = append(byDirectory[directory], &groupedIndexEntry{item: item})
	}
	sort.Strings(directories)
	result := []*groupedIndexEntry{}
	for _, directory := range directories {
		groups, err := common.GroupSidecarFiles(byDirectory[directory])
		if err != nil {
			return nil, err
		}
		result = append(result, groups...)
	}
	return result, nil
}

func mapEntry(ctx context.Context, group *groupedIndexEntry, indexName, mediaType, updated, storageDir string, services *plugins.Services, mappers []plugins.DatabaseMapper) (*common.JSObject, error) {
	item := group.item
	date := item.Mtime
	metadata := map[string]any{}
	metadataEntries := []map[string]any{}
	files := []*common.JSObject{orderedFile(item, indexName, mediaType)}
	storedEntries := []storage.EntryFiles{}
	all := append([]*groupedIndexEntry{group}, group.sidecars...)
	for _, source := range all {
		stored, err := storage.ReadEntryFiles(storage.Entry{IndexName: indexName, Filename: source.item.Filename, SHA1Sum: source.item.SHA1Sum}, storageDir)
		if err != nil {
			return nil, fmt.Errorf("read storage for %s: %w", source.item.Filename, err)
		}
		storedEntries = append(storedEntries, stored)
		if source != group {
			files = append(files, orderedFile(source.item, indexName, mediaTypeByName(source.item.Filename)))
		}
		sourceMetadata := map[string]any{}
		for _, name := range stored.Meta.Names() {
			raw, _ := stored.Meta.Get(name)
			var value any
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			if err := decoder.Decode(&value); err != nil {
				return nil, fmt.Errorf("decode metadata %s for %s: %w", name, source.item.Filename, err)
			}
			sourceMetadata[name] = value
			if _, exists := metadata[name]; !exists {
				metadata[name] = value
			}
		}
		metadataEntries = append(metadataEntries, sourceMetadata)
	}
	orderedMetadata := metadataByPrecedence(group, metadataEntries)
	for _, sourceMetadata := range orderedMetadata {
		if exif, ok := sourceMetadata["exif"].(map[string]any); ok {
			mapped := firstExifDate(exif, "")
			if mapped != "" {
				date = mapped
				break
			}
		}
	}
	previews := []string{}
	for _, stored := range storedEntries {
		for _, name := range stored.Files {
			if strings.Contains(filepath.Base(name), "-preview") {
				previews = append(previews, filepath.ToSlash(name))
			}
		}
	}
	sort.Strings(previews)
	entry := &common.JSObject{Properties: []common.Property{
		{Name: "id", Value: item.SHA1Sum}, {Name: "hash", Value: ""},
		{Name: "type", Value: mediaType}, {Name: "date", Value: date},
		{Name: "updated", Value: updated},
		{Name: "files", Value: files},
		{Name: "previews", Value: previews}, {Name: "plugin", Value: map[string]any{}},
		{Name: "groupIds", Value: []string{}},
	}}
	mapKnownMetadata(entry, metadata)
	mapCombinedMetadata(entry, orderedMetadata)
	if services != nil {
		media := map[string]any{"plugin": map[string]any{}}
		for _, status := range services.Status() {
			service, found := services.Service(status.Name)
			if !found {
				continue
			}
			for _, capability := range service.Descriptor.Capabilities {
				if !slices.Contains(capability.Hooks, "database") {
					continue
				}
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
	pluginValues, _ := propertyValue(entry, "plugin").(map[string]any)
	if pluginValues == nil {
		pluginValues = map[string]any{}
	}
	for _, mapper := range mappers {
		value, err := mapper.MapEntry(ctx, plugins.DatabaseInput{
			EntryID: item.SHA1Sum, Filename: item.Filename, MediaType: mediaType,
			Metadata: metadata,
		})
		if err != nil {
			return nil, fmt.Errorf("compiled database mapper %s: %w", mapper.Name(), err)
		}
		pluginValues[mapper.Name()] = value
	}
	setProperty(entry, "plugin", pluginValues)
	return entry, nil
}

func metadataByPrecedence(group *groupedIndexEntry, entries []map[string]any) []map[string]any {
	result := []map[string]any{}
	for position, sidecar := range group.sidecars {
		if mediaTypeByName(sidecar.item.Filename) == "meta" && position+1 < len(entries) {
			result = append(result, entries[position+1])
		}
	}
	return append(result, entries...)
}

func mapCombinedMetadata(entry *common.JSObject, entries []map[string]any) {
	seen := map[string]bool{}
	tags := []string{}
	for _, metadata := range entries {
		exif, _ := metadata["exif"].(map[string]any)
		for _, key := range []string{"TagList", "HierarchicalSubject", "Keywords", "Subject"} {
			for _, value := range values(exif[key]) {
				text := fmt.Sprint(value)
				if !seen[text] {
					seen[text] = true
					tags = append(tags, text)
				}
			}
		}
	}
	sort.Strings(tags)
	setProperty(entry, "tags", tags)
	for _, metadata := range entries {
		exif, _ := metadata["exif"].(map[string]any)
		if description, ok := exif["ImageDescription"].(string); ok && strings.TrimSpace(description) != "" {
			setProperty(entry, "description", strings.TrimSpace(description))
			break
		}
	}
	for _, metadata := range entries {
		exif, _ := metadata["exif"].(map[string]any)
		latitude, latOK := number(exif["GPSLatitude"])
		longitude, lonOK := number(exif["GPSLongitude"])
		if latOK && lonOK && latitude != 0 && longitude != 0 {
			mapGeo(entry, exif)
			break
		}
	}
	for _, metadata := range entries {
		value, _ := metadata["geoReverse"].(map[string]any)
		if address, _ := value["address"].(map[string]any); address != nil {
			mapAddress(entry, value)
			break
		}
	}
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
		if width == nil && height == nil {
			width, height = float64(1280), float64(1280)
		} else if width == nil {
			width = height
		} else if height == nil {
			height = width
		}
		setProperty(entry, "width", width)
		setProperty(entry, "height", height)
		setProperty(entry, "orientation", firstValue(exif["Orientation"], float64(1)))
		setProperty(entry, "duration", firstValue(exif["MediaDuration"], exif["Duration"], float64(0)))
		setProperty(entry, "make", firstValue(exif["Make"], "unknown"))
		setProperty(entry, "model", firstValue(exif["Model"], "unknown"))
		copyProperties(entry, exif, map[string]string{
			"tz": "tz", "ISO": "iso", "ExposureMode": "exposureMode", "WhiteBalance": "whiteBalance",
		})
		if aperture := firstValue(exif["ApertureValue"], exif["Aperture"]); aperture != nil {
			setProperty(entry, "aperture", aperture)
		}
		mapFraction(entry, exif, "ExposerTime")
		mapFraction(entry, exif, "ShutterSpeed")
		mapFocalLength(entry, exif, "FocalLength", "focalLength")
		mapFocalLength(entry, exif, "FocalLengthIn35mmFormat", "focalLength33mm")
		mapTags(entry, exif)
		mapDescription(entry, exif)
		mapGeo(entry, exif)
	}
	if ffprobe, ok := metadata["ffprobe"].(map[string]any); ok {
		mapVideo(entry, ffprobe)
	}
	if value, ok := metadata["vibrant"].(map[string]any); ok {
		setProperty(entry, "vibrantColors", vibrantColors(value))
	}
	mapAddress(entry, metadata["geoReverse"])
	setProperty(entry, "objects", normalizeObjects(metadata["objects"]))
	setProperty(entry, "faces", normalizeFaces(metadata["faces"]))
	if hash := similarityHash(firstValue(metadata["similarityEmbeddings"], metadata["semanticEmbeddings"])); hash != "" {
		setProperty(entry, "similarityHash", hash)
	}
	if value, ok := metadata["semanticEmbeddings"].(map[string]any); ok {
		data, dataOK := finiteNumbers(value["data"])
		model, modelOK := value["model"].(string)
		version, versionOK := value["version"].(string)
		if dataOK && len(data) > 0 && modelOK && model == "siglip" && versionOK {
			mapped := map[string]any{
				"schema": 1, "model": model, "version": version,
				"dimensions": len(data), "encoding": "float32", "data": data,
			}
			if revision, ok := value["revision"].(string); ok && revision != "" {
				mapped["revision"] = revision
			}
			setProperty(entry, "semanticEmbedding", mapped)
		}
	}
}

func firstValue(values ...any) any {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func copyProperties(entry *common.JSObject, source map[string]any, names map[string]string) {
	keys := []string{"tz", "ISO", "ApertureValue", "ExposureMode", "WhiteBalance"}
	for _, key := range keys {
		if value := source[key]; value != nil {
			setProperty(entry, names[key], value)
		}
	}
}

func mapFraction(entry *common.JSObject, exif map[string]any, name string) {
	value := exif[name]
	if value == nil {
		return
	}
	setProperty(entry, name+"Raw", value)
	text := fmt.Sprint(value)
	parts := strings.Split(text, "/")
	if len(parts) == 2 {
		numerator, oneErr := strconv.ParseFloat(parts[0], 64)
		divider, twoErr := strconv.ParseFloat(parts[1], 64)
		if oneErr == nil && twoErr == nil && divider != 0 {
			setProperty(entry, name+"Value", numerator/divider)
			setProperty(entry, name+"Numerator", numerator)
			setProperty(entry, name+"Divider", divider)
			return
		}
	}
	if value, ok := number(value); ok {
		setProperty(entry, name+"Value", value)
	}
}

func mapFocalLength(entry *common.JSObject, exif map[string]any, source, target string) {
	value := float64(-1)
	if raw := exif[source]; raw != nil {
		parsed, err := strconv.ParseFloat(strings.TrimSuffix(fmt.Sprint(raw), " mm"), 64)
		if err == nil {
			value = parsed
		}
	}
	setProperty(entry, target, value)
}

func mapTags(entry *common.JSObject, exif map[string]any) {
	seen := map[string]bool{}
	tags := []string{}
	for _, key := range []string{"TagList", "HierarchicalSubject", "Keywords", "Subject"} {
		for _, value := range values(exif[key]) {
			text := fmt.Sprint(value)
			if !seen[text] {
				seen[text] = true
				tags = append(tags, text)
			}
		}
	}
	sort.Strings(tags)
	setProperty(entry, "tags", tags)
}

func values(value any) []any {
	if list, ok := value.([]any); ok {
		return list
	}
	if value == nil {
		return nil
	}
	return []any{value}
}

func mapDescription(entry *common.JSObject, exif map[string]any) {
	if description, ok := exif["ImageDescription"].(string); ok && strings.TrimSpace(description) != "" {
		setProperty(entry, "description", strings.TrimSpace(description))
	}
}

func mapGeo(entry *common.JSObject, exif map[string]any) {
	latitude, latOK := number(exif["GPSLatitude"])
	longitude, lonOK := number(exif["GPSLongitude"])
	if !latOK || !lonOK || latitude == 0 || longitude == 0 {
		return
	}
	setProperty(entry, "latitude", round(latitude, 5))
	setProperty(entry, "longitude", round(longitude, 5))
	altitude, _ := number(exif["GPSAltitude"])
	setProperty(entry, "altitude", round(altitude, 2))
}

func mapVideo(entry *common.JSObject, ffprobe map[string]any) {
	streams, _ := ffprobe["streams"].([]any)
	for _, raw := range streams {
		stream, _ := raw.(map[string]any)
		if stream["codec_type"] != "video" {
			continue
		}
		if duration, ok := number(stream["duration"]); ok && duration != 0 {
			setProperty(entry, "duration", math.Round(duration))
		}
		width, widthOK := number(stream["width"])
		height, heightOK := number(stream["height"])
		if widthOK && heightOK && width > 0 && height > 0 {
			if videoRotated(stream) {
				width, height = height, width
			}
			setProperty(entry, "width", width)
			setProperty(entry, "height", height)
		}
		return
	}
}

func videoRotated(stream map[string]any) bool {
	list, _ := stream["side_data_list"].([]any)
	for _, raw := range list {
		data, _ := raw.(map[string]any)
		rotation, _ := number(data["rotation"])
		if data["side_data_type"] == "Display Matrix" && (rotation == -90 || rotation == 90) {
			return true
		}
	}
	return false
}

func vibrantColors(value map[string]any) []string {
	result := []string{}
	for _, name := range []string{"Vibrant", "Muted"} {
		color, _ := value[name].(map[string]any)
		rgb, ok := finiteNumbers(color["rgb"])
		if !ok || len(rgb) < 3 {
			continue
		}
		result = append(result, fmt.Sprintf("#%02X%02X%02X", clampByte(rgb[0]), clampByte(rgb[1]), clampByte(rgb[2])))
	}
	return result
}

func clampByte(value float64) int {
	return int(math.Max(0, math.Min(255, math.Round(value))))
}

func mapAddress(entry *common.JSObject, raw any) {
	value, _ := raw.(map[string]any)
	address, _ := value["address"].(map[string]any)
	if address == nil {
		return
	}
	if addresstype := value["addresstype"]; addresstype != nil {
		setProperty(entry, "addresstype", addresstype)
	}
	for _, name := range []string{"country", "state", "hamlet", "village", "town", "city", "road", "house_number"} {
		if address[name] == nil {
			continue
		}
		target := name
		if name == "hamlet" || name == "village" || name == "town" {
			target = "city"
		}
		setProperty(entry, target, address[name])
	}
}

func normalizeObjects(raw any) []map[string]any {
	value, _ := raw.(map[string]any)
	width, widthOK := number(value["width"])
	height, heightOK := number(value["height"])
	data, _ := value["data"].([]any)
	if !widthOK || !heightOK || width == 0 || height == 0 {
		return []map[string]any{}
	}
	result := []map[string]any{}
	for _, rawObject := range data {
		object, _ := rawObject.(map[string]any)
		score, _ := number(object["score"])
		box, ok := finiteNumbers(object["bbox"])
		if score <= 0.6 || !ok || len(box) < 4 {
			continue
		}
		result = append(result, map[string]any{"x": round(box[0]/width, 3), "y": round(box[1]/height, 3), "width": round(box[2]/width, 2), "height": round(box[3]/height, 2), "score": round(score, 2), "class": object["class"]})
	}
	return result
}

func normalizeFaces(raw any) []map[string]any {
	value, _ := raw.(map[string]any)
	width, widthOK := number(value["width"])
	height, heightOK := number(value["height"])
	data, _ := value["data"].([]any)
	model, _ := value["descriptorModel"].(string)
	if model == "" {
		model = "face-api"
	}
	if !widthOK || !heightOK || width == 0 || height == 0 {
		return []map[string]any{}
	}
	result := []map[string]any{}
	for _, rawFace := range data {
		face, _ := rawFace.(map[string]any)
		aligned, _ := face["alignedRect"].(map[string]any)
		score, _ := number(aligned["score"])
		box, _ := aligned["box"].(map[string]any)
		if score < 0.7 || box == nil {
			continue
		}
		x, _ := number(box["x"])
		y, _ := number(box["y"])
		boxWidth, _ := number(box["width"])
		boxHeight, _ := number(box["height"])
		genderScore, _ := number(face["genderProbability"])
		gender := "unknown"
		if genderScore > 0.7 {
			gender, _ = face["gender"].(string)
		}
		mapped := map[string]any{
			"gender": gender, "x": round(x/width, 3), "y": round(y/height, 3),
			"width": round(boxWidth/width, 2), "height": round(boxHeight/height, 2),
			"descriptorModel": model, "descriptor": descriptorValues(face["descriptor"]),
		}
		if age, ok := number(face["age"]); ok {
			mapped["age"] = round(age, 1)
		}
		if expressions, ok := face["expressions"]; ok {
			mapped["expressions"] = topExpressions(expressions)
		}
		result = append(result, mapped)
	}
	return result
}

func topExpressions(raw any) []string {
	values, _ := raw.(map[string]any)
	type expression struct {
		name  string
		score float64
	}
	items := []expression{}
	for name, rawScore := range values {
		if score, ok := number(rawScore); ok && score > 0.3 {
			items = append(items, expression{name, score})
		}
	}
	sort.Slice(items, func(left, right int) bool {
		if items[left].score != items[right].score {
			return items[left].score > items[right].score
		}
		return items[left].name < items[right].name
	})
	result := []string{}
	for _, item := range items[:min(2, len(items))] {
		result = append(result, item.name)
	}
	return result
}

func descriptorValues(raw any) []float64 {
	result := []float64{}
	switch value := raw.(type) {
	case []any:
		for _, item := range value {
			if number, ok := number(item); ok {
				result = append(result, round(number, 4))
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			one, oneErr := strconv.Atoi(keys[left])
			two, twoErr := strconv.Atoi(keys[right])
			if oneErr == nil && twoErr == nil {
				return one < two
			}
			return keys[left] < keys[right]
		})
		for _, key := range keys {
			if number, ok := number(value[key]); ok {
				result = append(result, round(number, 4))
			}
		}
	}
	return result
}

func similarityHash(raw any) string {
	value, _ := raw.(map[string]any)
	if value == nil || value["model"] == "siglip" {
		return ""
	}
	data, ok := finiteNumbers(value["data"])
	if !ok || len(data) == 0 {
		return ""
	}
	quantized := make([]byte, 0, (len(data)+11)/12)
	for offset := 0; offset < len(data); offset += 12 {
		var packed byte
		for index := 0; index < 4; index++ {
			position := offset + index*3
			if position >= len(data) {
				break
			}
			normalized := math.Round(3 * math.Sqrt(math.Min(1, math.Max(0, data[position]/2.875))))
			packed ^= byte(int(normalized)&3) << (6 - index*2)
		}
		quantized = append(quantized, packed)
	}
	return base64.StdEncoding.EncodeToString(quantized)
}

func finiteNumbers(raw any) ([]float64, bool) {
	list, ok := raw.([]any)
	if !ok {
		return nil, false
	}
	result := make([]float64, 0, len(list))
	for _, rawValue := range list {
		value, ok := number(rawValue)
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, false
		}
		result = append(result, value)
	}
	return result, true
}

func round(value float64, digits int) float64 {
	result, err := strconv.ParseFloat(common.ToFixed(value, digits), 64)
	if err != nil {
		return value
	}
	return result
}

func orderedFile(item galleryindex.Entry, indexName, mediaType string) *common.JSObject {
	file := &common.JSObject{Properties: []common.Property{
		{Name: "id", Value: item.SHA1Sum}, {Name: "index", Value: indexName},
		{Name: "type", Value: mediaType}, {Name: "size", Value: item.Size},
		{Name: "filename", Value: filepath.ToSlash(item.Filename)},
		{Name: "mtimeMs", Value: item.MtimeMs},
	}}
	if item.CtimeMs != 0 {
		setProperty(file, "ctimeMs", item.CtimeMs)
	}
	return file
}

func appendFile(entry *common.JSObject, file *common.JSObject) {
	for index := range entry.Properties {
		if entry.Properties[index].Name == "files" {
			entry.Properties[index].Value = append(entry.Properties[index].Value.([]*common.JSObject), file)
		}
	}
}

func setProperty(entry *common.JSObject, name string, value any) {
	for index, property := range entry.Properties {
		if property.Name == name {
			entry.Properties[index].Value = value
			return
		}
	}
	entry.Properties = append(entry.Properties, common.Property{
		Name:  name,
		Value: value,
	})
}

func propertyString(entry *common.JSObject, name string) string {
	value, _ := propertyValue(entry, name).(string)
	return value
}

func propertyValue(entry *common.JSObject, name string) any {
	for _, property := range entry.Properties {
		if property.Name == name {
			return property.Value
		}
	}
	return nil
}

var exifDatePattern = regexp.MustCompile(`^(\d{4}).(\d{2}).(\d{2}).(\d{2}).(\d{2}).(\d{2})(\.\d+)?(([-+](\d{2}:\d{2}|\d{4}))|Z)?\s*$`)

func firstExifDate(exif map[string]any, fallback string) string {
	for _, key := range []string{"GPSDateTime", "SubSecDateTimeOriginal", "DateTimeOriginal", "CreateDate"} {
		value, offset, ok := exifDate(exif[key])
		if !ok || len(value) < 10 || strings.HasPrefix(value, "0000") {
			continue
		}
		match := exifDatePattern.FindStringSubmatch(value)
		if match == nil {
			continue
		}
		normalized := fmt.Sprintf("%s-%s-%sT%s:%s:%s%s", match[1], match[2], match[3], match[4], match[5], match[6], match[7])
		zone := match[8]
		if zone == "" && offset != 0 {
			absolute := math.Abs(offset)
			hour := int(math.Round(absolute / 60))
			minute := int(absolute) % 60
			sign := "+"
			if offset < 0 {
				sign = "-"
			}
			zone = fmt.Sprintf("%s%02d:%02d", sign, hour, minute)
		} else if len(zone) == 5 && (zone[0] == '+' || zone[0] == '-') {
			zone = zone[:3] + ":" + zone[3:]
		}
		normalized += zone
		layout := "2006-01-02T15:04:05.999999999"
		if zone != "" {
			layout += "Z07:00"
		}
		if parsed, err := time.Parse(layout, normalized); err == nil {
			return isoTime(parsed.UTC())
		}
	}
	return fallback
}

func exifDate(raw any) (string, float64, bool) {
	if value, ok := raw.(string); ok {
		return value, 0, true
	}
	value, ok := raw.(map[string]any)
	if !ok {
		return "", 0, false
	}
	text, ok := value["rawValue"].(string)
	offset, _ := number(value["tzoffsetMinutes"])
	return text, offset, ok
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
	typeName := common.GetFileTypeByExtension(filename)
	switch typeName {
	case common.FileTypeImage, common.FileTypeRawImage, common.FileTypeVideo, common.FileTypeMeta:
		return string(typeName)
	default:
		return ""
	}
}

func isoTime(value time.Time) string { return value.UTC().Format("2006-01-02T15:04:05.000Z") }

func writeCompressedAtomic(filename string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	temporary, err := atomicfile.Create(filename, ".database-")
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
	validated, err := readCompressed(name)
	if err != nil {
		return fmt.Errorf("validate database candidate: %w", err)
	}
	if !bytes.Equal(validated, data) {
		return errors.New("validate database candidate: content mismatch")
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
