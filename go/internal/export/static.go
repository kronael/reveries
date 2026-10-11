package export

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/reveries-gallery/reveries/go/internal/database"
	"github.com/reveries-gallery/reveries/go/internal/events"
)

// StaticOptions selects the source gallery and standalone output form.
type StaticOptions struct {
	DatabaseFile string
	EventsFile   string
	StorageDir   string
	WebappDir    string
	OutputDir    string
	ArchiveFile  string
	BasePath     string
	Query        string
	Edit         bool
	KeepDir      bool
}

// StaticResult reports the directory and optional archive published.
type StaticResult struct {
	Directory, Archive string
	Entries            int
}

// ExportStatic builds a server-free gallery and optionally ZIPs or TAR.GZs it.
func ExportStatic(ctx context.Context, options StaticOptions) (StaticResult, error) {
	if options.OutputDir == "" {
		return StaticResult{}, errors.New("static export requires an output directory")
	}
	if _, err := os.Stat(options.OutputDir); err == nil {
		return StaticResult{}, fmt.Errorf("output directory %s already exists", options.OutputDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return StaticResult{}, err
	}
	if options.ArchiveFile != "" {
		if err := validateArchiveName(options.ArchiveFile); err != nil {
			return StaticResult{}, err
		}
		if _, err := os.Stat(options.ArchiveFile); err == nil {
			return StaticResult{}, fmt.Errorf(
				"archive %s already exists", options.ArchiveFile,
			)
		} else if !errors.Is(err, os.ErrNotExist) {
			return StaticResult{}, err
		}
	}
	base, err := safeBase(options.BasePath)
	if err != nil {
		return StaticResult{}, err
	}
	parent := filepath.Dir(options.OutputDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return StaticResult{}, err
	}
	temporary, err := os.MkdirTemp(parent, ".gallery-export-*")
	if err != nil {
		return StaticResult{}, err
	}
	published := false
	defer func() {
		if !published {
			// A primary export error takes precedence over temporary cleanup.
			_ = os.RemoveAll(temporary)
		}
	}()
	databaseJSON, err := decompressFile(options.DatabaseFile)
	if err != nil {
		return StaticResult{}, err
	}
	document, collections, err := projectStaticDatabase(databaseJSON, options.EventsFile)
	if err != nil {
		return StaticResult{}, err
	}
	if options.Query != "" {
		document.Data, err = database.Select(
			ctx, document.Data, options.Query, true, nil,
		)
		if err != nil {
			return StaticResult{}, err
		}
	}
	for index, raw := range document.Data {
		raw, err = rewriteJSONProperty(raw, "appliedEventIds", nil)
		if err != nil {
			return StaticResult{}, fmt.Errorf("clean entry %d: %w", index, err)
		}
		raw, err = rewriteJSONProperty(raw, "textCache", nil)
		if err != nil {
			return StaticResult{}, fmt.Errorf("clean entry %d: %w", index, err)
		}
		document.Data[index] = raw
	}
	databaseJSON, err = json.Marshal(document)
	if err != nil {
		return StaticResult{}, err
	}
	target := filepath.Join(temporary, base)
	if err := copyTree(options.WebappDir, target); err != nil {
		return StaticResult{}, err
	}
	apiDir := filepath.Join(target, "api")
	if err := os.MkdirAll(apiDir, 0o755); err != nil {
		return StaticResult{}, err
	}
	if err := os.WriteFile(filepath.Join(apiDir, "database.json"), databaseJSON, 0o644); err != nil {
		return StaticResult{}, err
	}
	collectionsJSON, err := json.Marshal(collections)
	if err != nil {
		return StaticResult{}, err
	}
	if err := os.WriteFile(filepath.Join(apiDir, "collections.json"), collectionsJSON, 0o644); err != nil {
		return StaticResult{}, err
	}
	emptyEvents, err := json.Marshal(struct {
		Type    string         `json:"type"`
		Created string         `json:"created"`
		Data    []events.Event `json:"data"`
	}{Type: events.HeaderType, Created: document.Created, Data: []events.Event{}})
	if err != nil {
		return StaticResult{}, err
	}
	if err := os.WriteFile(filepath.Join(apiDir, "events.json"), emptyEvents, 0o644); err != nil {
		return StaticResult{}, err
	}
	for index, raw := range document.Data {
		var entry struct {
			Previews []string `json:"previews"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return StaticResult{}, fmt.Errorf("decode entry %d: %w", index, err)
		}
		for _, preview := range entry.Previews {
			if err := ctx.Err(); err != nil {
				return StaticResult{}, err
			}
			destination, err := containedJoin(filepath.Join(target, "files"), preview)
			if err != nil {
				return StaticResult{}, err
			}
			source, err := containedExisting(options.StorageDir, preview)
			if err != nil {
				return StaticResult{}, err
			}
			if err := copyFile(source, destination); err != nil {
				return StaticResult{}, err
			}
		}
	}
	if err := rewriteStaticIndex(filepath.Join(target, "index.html"), base, options.Edit, document.Data); err != nil {
		return StaticResult{}, err
	}
	result := StaticResult{Entries: len(document.Data)}
	archiveTemporary := ""
	if options.ArchiveFile != "" {
		archiveParent := filepath.Dir(options.ArchiveFile)
		if err := os.MkdirAll(archiveParent, 0o755); err != nil {
			return StaticResult{}, err
		}
		archive, err := os.CreateTemp(archiveParent, ".gallery-archive-*")
		if err != nil {
			return StaticResult{}, err
		}
		archiveTemporary = archive.Name()
		if err := archive.Close(); err != nil {
			return StaticResult{}, err
		}
		defer func() {
			// Publication or archive creation reports the actionable error.
			_ = os.Remove(archiveTemporary)
		}()
		if err := archiveDirectory(temporary, archiveTemporary, options.ArchiveFile); err != nil {
			return StaticResult{}, err
		}
	}
	if options.ArchiveFile == "" || options.KeepDir {
		if err := publishDirectoryExclusive(temporary, options.OutputDir); err != nil {
			return StaticResult{}, err
		}
		published = true
		result.Directory = options.OutputDir
	}
	if options.ArchiveFile != "" {
		if err := publishFileExclusive(archiveTemporary, options.ArchiveFile); err != nil {
			if published {
				if rollbackErr := os.Rename(options.OutputDir, temporary); rollbackErr == nil {
					published = false
				}
			}
			return StaticResult{}, err
		}
		result.Archive = options.ArchiveFile
	}
	return result, nil
}

type staticDocument struct {
	Type    string            `json:"type"`
	Created string            `json:"created"`
	Data    []json.RawMessage `json:"data"`
}

func projectStaticDatabase(
	data []byte,
	eventsFile string,
) (staticDocument, []events.Collection, error) {
	var document staticDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return staticDocument{}, nil, err
	}
	if !strings.HasPrefix(document.Type, "home-gallery/database@1.") {
		return staticDocument{}, nil, fmt.Errorf(
			"incompatible database type %q", document.Type,
		)
	}
	collections := []events.Collection{}
	if eventsFile == "" {
		return document, collections, nil
	}
	eventDatabase, err := events.Read(eventsFile)
	if errors.Is(err, os.ErrNotExist) {
		return document, collections, nil
	}
	if err != nil {
		return staticDocument{}, nil, err
	}
	collections, err = events.ProjectCollections(eventDatabase.Data)
	if err != nil {
		return staticDocument{}, nil, err
	}
	taggables := make([]*events.Taggable, len(document.Data))
	positions := make(map[*events.Taggable]int, len(document.Data))
	for index, raw := range document.Data {
		entry := &events.Taggable{}
		if err := json.Unmarshal(raw, entry); err != nil {
			return staticDocument{}, nil, fmt.Errorf(
				"decode entry %d events: %w", index, err,
			)
		}
		taggables[index] = entry
		positions[entry] = index
	}
	for _, entry := range events.Apply(taggables, eventDatabase.Data) {
		index := positions[entry]
		raw := document.Data[index]
		if entry.Tags != nil {
			value, err := json.Marshal(*entry.Tags)
			if err != nil {
				return staticDocument{}, nil, err
			}
			raw, err = rewriteJSONProperty(raw, "tags", value)
			if err != nil {
				return staticDocument{}, nil, err
			}
		}
		if entry.Updated != nil {
			value, err := json.Marshal(*entry.Updated)
			if err != nil {
				return staticDocument{}, nil, err
			}
			raw, err = rewriteJSONProperty(raw, "updated", value)
			if err != nil {
				return staticDocument{}, nil, err
			}
		}
		document.Data[index] = raw
	}
	return document, collections, nil
}

type jsonMember struct {
	name                   string
	start, valueStart, end int
}

func rewriteJSONProperty(
	data json.RawMessage,
	name string,
	value json.RawMessage,
) (json.RawMessage, error) {
	members, closeOffset, err := jsonMembers(data)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	output.WriteByte('{')
	written := 0
	found := false
	for _, member := range members {
		if member.name == name {
			found = true
			if value == nil {
				continue
			}
		}
		if written > 0 {
			output.WriteByte(',')
		}
		if member.name == name {
			output.Write(data[member.start:member.valueStart])
			output.Write(value)
		} else {
			output.Write(data[member.start:member.end])
		}
		written++
	}
	if !found && value != nil {
		if written > 0 {
			output.WriteByte(',')
		}
		encodedName, err := json.Marshal(name)
		if err != nil {
			return nil, err
		}
		output.Write(encodedName)
		output.WriteByte(':')
		output.Write(value)
	}
	output.Write(data[closeOffset:])
	return output.Bytes(), nil
}

func jsonMembers(data []byte) ([]jsonMember, int, error) {
	offset := skipJSONSpace(data, 0)
	if offset >= len(data) || data[offset] != '{' {
		return nil, 0, errors.New("database entry is not an object")
	}
	offset++
	members := []jsonMember{}
	for {
		offset = skipJSONSpace(data, offset)
		if offset >= len(data) {
			return nil, 0, errors.New("unterminated database entry")
		}
		if data[offset] == '}' {
			return members, offset, nil
		}
		start := offset
		nameEnd, err := scanJSONString(data, offset)
		if err != nil {
			return nil, 0, err
		}
		var name string
		if err := json.Unmarshal(data[offset:nameEnd], &name); err != nil {
			return nil, 0, err
		}
		offset = skipJSONSpace(data, nameEnd)
		if offset >= len(data) || data[offset] != ':' {
			return nil, 0, errors.New("database entry property has no colon")
		}
		offset = skipJSONSpace(data, offset+1)
		valueStart := offset
		end, err := scanJSONValue(data, offset)
		if err != nil {
			return nil, 0, err
		}
		members = append(members, jsonMember{
			name: name, start: start, valueStart: valueStart, end: end,
		})
		offset = skipJSONSpace(data, end)
		if offset < len(data) && data[offset] == ',' {
			offset++
			continue
		}
		if offset >= len(data) || data[offset] != '}' {
			return nil, 0, errors.New("database entry property is not terminated")
		}
	}
}

func scanJSONString(data []byte, offset int) (int, error) {
	if offset >= len(data) || data[offset] != '"' {
		return 0, errors.New("database entry property name is not a string")
	}
	for offset++; offset < len(data); offset++ {
		switch data[offset] {
		case '\\':
			offset++
		case '"':
			return offset + 1, nil
		}
	}
	return 0, errors.New("unterminated database entry string")
}

func scanJSONValue(data []byte, offset int) (int, error) {
	if offset >= len(data) {
		return 0, errors.New("database entry property has no value")
	}
	if data[offset] == '"' {
		return scanJSONString(data, offset)
	}
	depth := 0
	for index := offset; index < len(data); index++ {
		switch data[index] {
		case '"':
			end, err := scanJSONString(data, index)
			if err != nil {
				return 0, err
			}
			index = end - 1
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return index, nil
			}
			depth--
		case ',':
			if depth == 0 {
				return index, nil
			}
		}
	}
	return 0, errors.New("unterminated database entry value")
}

func skipJSONSpace(data []byte, offset int) int {
	for offset < len(data) && unicode.IsSpace(rune(data[offset])) {
		offset++
	}
	return offset
}

func safeBase(value string) (string, error) {
	value = strings.Trim(value, "/\\")
	if value == "" {
		return "", nil
	}
	clean := filepath.Clean(filepath.FromSlash(value))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
		return "", fmt.Errorf("unsafe base path %q", value)
	}
	return clean, nil
}

func containedJoin(root, relative string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(relative))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
		return "", fmt.Errorf("unsafe export path %q", relative)
	}
	return filepath.Join(root, clean), nil
}

func copyFile(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		// The directory creation error is the actionable failure.
		_ = input.Close()
		return err
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		// The destination open error is the actionable failure.
		_ = input.Close()
		return err
	}
	_, copyErr := io.Copy(output, input)
	return errors.Join(copyErr, output.Close(), input.Close())
}

func copyTree(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("webapp contains symlink %s", path)
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

func decompressFile(filename string) ([]byte, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		// The gzip header error is the actionable failure.
		_ = file.Close()
		return nil, err
	}
	data, readErr := io.ReadAll(reader)
	return data, errors.Join(readErr, reader.Close(), file.Close())
}

func rewriteStaticIndex(filename, base string, edit bool, entries any) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	prefix := "/"
	if base != "" {
		prefix = "/" + filepath.ToSlash(base) + "/"
	}
	all, ok := entries.([]json.RawMessage)
	if !ok {
		return errors.New("static entries have an invalid type")
	}
	injected := all
	if len(injected) > 50 {
		injected = injected[:50]
	}
	state, err := json.Marshal(map[string]any{"disabled": disabledStatic(edit), "entries": injected})
	if err != nil {
		return err
	}
	text := strings.Replace(string(data), "window.__homeGallery={}", "window.__homeGallery="+string(state), 1)
	start := strings.Index(text, "<base ")
	if start < 0 {
		return errors.New("webapp index has no base element")
	}
	end := strings.Index(text[start:], ">")
	if end < 0 {
		return errors.New("webapp base element is not terminated")
	}
	text = text[:start] + `<base href="` + prefix + `">` + text[start+end+1:]
	return os.WriteFile(filename, []byte(text), 0o644)
}

func disabledStatic(edit bool) []string {
	result := []string{"offlineDatabase"}
	if !edit {
		result = append(result, "edit")
	}
	return append(result, "serverEvents")
}

func validateArchiveName(filename string) error {
	lower := strings.ToLower(filename)
	if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".tar.gz") {
		return fmt.Errorf("archive filename %s must end with .zip or .tar.gz", filename)
	}
	return nil
}

func archiveDirectory(directory, temporary, requested string) error {
	if strings.HasSuffix(strings.ToLower(requested), ".zip") {
		return zipDirectory(directory, temporary)
	}
	return tarDirectory(directory, temporary)
}

func publishFileExclusive(source, destination string) error {
	if err := os.Link(source, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("archive %s already exists", destination)
		}
		return err
	}
	return os.Remove(source)
}

func zipDirectory(directory, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	writer := zip.NewWriter(file)
	walkErr := filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		part, err := writer.Create(filepath.ToSlash(relative))
		if err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(part, input)
		return errors.Join(copyErr, input.Close())
	})
	return errors.Join(walkErr, writer.Close(), file.Close())
}

func tarDirectory(directory, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	gzipWriter := gzip.NewWriter(file)
	writer := tar.NewWriter(gzipWriter)
	walkErr := filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relative)
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, input)
		return errors.Join(copyErr, input.Close())
	})
	return errors.Join(walkErr, writer.Close(), gzipWriter.Close(), file.Close())
}
