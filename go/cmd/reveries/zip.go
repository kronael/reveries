package main

import (
	"archive/zip"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/kronael/reveries/go/internal/server"
)

type zipMember struct {
	root     string
	filename string
	size     int64
	header   zip.FileHeader
}

// windowsNames replaces what Windows refuses in a file name.
var windowsNames = strings.NewReplacer("<", "_", ">", "_", ":", "_", `"`, "_", "|", "_", "?", "_", "*", "_", `\`, "_")

// windowsPath keeps the slashes of a path. Windows also refuses a part that
// ends in a dot or a space.
func windowsPath(name string) string {
	parts := strings.Split(windowsNames.Replace(name), "/")
	for index, part := range parts {
		parts[index] = strings.TrimRight(part, ". ")
	}
	return strings.Join(parts, "/")
}

func (gallery *Gallery) handleZip(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseForm(); err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	text, _, err := server.QueryText(request.Form["q"])
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	generation := gallery.snapshot()
	if generation == nil || generation.header == nil {
		writeError(writer, http.StatusServiceUnavailable, server.DatabaseNotLoadedMessage)
		return
	}
	result, err := gallery.executeQuery(request, generation.entries, text, true)
	if err != nil {
		writeError(writer, http.StatusBadRequest, server.ErrorChain(err))
		return
	}
	var members []zipMember
	var missing []string
	for _, entry := range result.Entries {
		files, _ := entry.Fields["files"].([]any)
		for _, value := range files {
			file, _ := value.(map[string]any)
			for _, source := range gallery.sources {
				if file["index"] != source.IndexName {
					continue
				}
				filename := stringValue(file["filename"], "")
				handle, info, err := server.OpenRegularFileInRoot(source.Dir, filename)
				if err == nil {
					err = handle.Close()
				}
				if err != nil {
					gallery.errorf("zip %s: %v", source.IndexName+"/"+filename, err)
					missing = append(missing, source.IndexName+"/"+filename)
					continue
				}
				members = append(members, zipMember{
					root: source.Dir, filename: filename, size: info.Size(),
					header: zip.FileHeader{
						Name:   windowsPath(source.IndexName + "/" + filename),
						Method: zip.Store, Modified: info.ModTime(),
					},
				})
			}
		}
	}
	if len(members) == 0 && len(missing) > 0 {
		writeError(writer, http.StatusInternalServerError, "The original files are missing on the server")
		return
	}
	if len(members) == 0 {
		writeError(writer, http.StatusNotFound, "No downloadable photos")
		return
	}
	writer.Header().Set("Content-Type", "application/zip")
	name := "photos"
	if request.Method == http.MethodGet {
		title, _, _ := listName(text)
		name = strings.ReplaceAll(windowsPath(title), "/", "_")
	}
	writer.Header().Set("Content-Disposition",
		mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
	writer.Header().Set("Cache-Control", gallery.cacheScope(request)+", no-store")
	note := ""
	if len(missing) > 0 {
		note = "These photos are missing on the server:\r\n" + strings.Join(missing, "\r\n") + "\r\n"
	}
	if size := zipSize(members, note); size < math.MaxUint32 {
		writer.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if err := writeZip(writer, members, note, writeZipMember); err != nil {
		gallery.errorf("zip response: %v", err)
		// The browser shows a failed download, not a finished broken file.
		panic(http.ErrAbortHandler)
	}
}

func writeZip(writer io.Writer, members []zipMember, note string, write func(io.Writer, zipMember) error) error {
	archive := zip.NewWriter(writer)
	for _, member := range members {
		file, err := archive.CreateHeader(&member.header)
		if err != nil {
			return err
		}
		if err := write(file, member); err != nil {
			return fmt.Errorf("%s: %w", member.header.Name, err)
		}
	}
	if note != "" {
		file, err := archive.Create("Missing photos.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(file, note); err != nil {
			return err
		}
	}
	return archive.Close()
}

type byteCount int64

func (count *byteCount) Write(data []byte) (int, error) {
	*count += byteCount(len(data))
	return len(data), nil
}

// zipSize is exact below 4 GiB, where every size field has its short form.
func zipSize(members []zipMember, note string) int64 {
	var total byteCount
	// A count never fails.
	_ = writeZip(&total, members, note, func(_ io.Writer, member zipMember) error {
		total += byteCount(member.size)
		return nil
	})
	return int64(total)
}

func writeZipMember(writer io.Writer, member zipMember) error {
	handle, _, err := server.OpenRegularFileInRoot(member.root, member.filename)
	if err != nil {
		return err
	}
	// Response completion makes a close error unactionable.
	defer handle.Close() //nolint:errcheck
	_, err = io.Copy(writer, handle)
	return err
}
