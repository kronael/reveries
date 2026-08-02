package extractor

import "fmt"

// RawPreviewExifLogModule is the @home-gallery/logger module name the raw
// preview exif extractor logs under.
const RawPreviewExifLogModule = "extractor.image.rawPreview"

// RawPreviewExifSuffix is the storage suffix of the exif data read from that
// preview.
const RawPreviewExifSuffix = "raw-preview-exif.json"

// RawPreviewExifTest reports whether an entry has a raw preview whose exif
// data has not been read yet.
//
// The entry type is not consulted: a raw preview only exists where one was
// extracted, which is test enough.
func RawPreviewExifTest(storage Storage, entry *Entry) bool {
	return storage.HasFile(entry, RawPreviewSuffix) &&
		!storage.HasFile(entry, RawPreviewExifSuffix)
}

// LocalFile is a storage file made available on disk for a command to read.
type LocalFile interface {
	// File is the path the command reads.
	File() string
	// Release drops the local copy.
	Release() error
}

// LocalFileStorage hands out local copies of stored files.
type LocalFileStorage interface {
	Storage
	CreateLocalFile(entry *Entry, suffix string) (LocalFile, error)
}

// ExifReader reads the exif data of a file on disk.
type ExifReader interface {
	Read(file string) (any, error)
}

// RawPreviewExifTask reads the exif data of an entry's raw preview and stores
// it.
//
// The local copy is released whether the read succeeds or not. A failed read
// is reported: the oracle logs a warning and then calls an undefined callback,
// so its own error path throws. See BUGS.md RV30.
func RawPreviewExifTask(
	storage LocalFileStorage,
	exifReader ExifReader,
	entry *Entry,
) error {
	previewFile, err := storage.CreateLocalFile(entry, RawPreviewSuffix)
	if err != nil {
		return fmt.Errorf("create local raw preview of %s: %w", entry.Filename, err)
	}
	defer previewFile.Release()

	tags, err := exifReader.Read(previewFile.File())
	if err != nil {
		return fmt.Errorf(
			"could not extract raw preview image of %s: %w", entry.Filename, err,
		)
	}
	return storage.WriteFile(entry, RawPreviewExifSuffix, tags)
}

// MetaExtractorPluginName is the plugin the metadata extractors are registered
// through.
const MetaExtractorPluginName = "metaExtractor"

// MetaExtractorNames are the metadata extractors that plugin registers, in the
// order it registers them.
var MetaExtractorNames = []string{"exif", "ffprobe", "rawPreviewExif"}
