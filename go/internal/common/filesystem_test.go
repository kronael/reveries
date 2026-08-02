package common

import (
	"errors"
	"reflect"
	"testing"
)

type filesystemEntry struct {
	id       string
	filename string
	size     float64
	sidecars *[]*filesystemEntry
}

func (entry *filesystemEntry) SidecarFilename() string {
	return entry.filename
}

func (entry *filesystemEntry) SidecarSize() float64 {
	return entry.size
}

func (entry *filesystemEntry) SidecarList() *[]*filesystemEntry {
	return entry.sidecars
}

func (entry *filesystemEntry) SetSidecarList(sidecars *[]*filesystemEntry) {
	entry.sidecars = sidecars
}

func TestGetFileTypeByExtension(t *testing.T) {
	t.Parallel()

	cases := map[string]FileType{
		"a.jpg":          FileTypeImage,
		"A.JPEG":         FileTypeImage,
		"a.txt":          FileTypeText,
		"a.md":           FileTypeText,
		"a.thm":          FileTypeImage,
		"a.xmp":          FileTypeMeta,
		"a.gz":           FileTypeArchive,
		".jpg":           FileTypeImage,
		"dir.name/x.CR3": FileTypeRawImage,
		`C:\dir\x.MP4`:   FileTypeVideo,
		"x.tar.gz":       FileTypeArchive,
		"a.jpg?x":        FileTypeUnknown,
		"a.abcde":        FileTypeUnknown,
		"a.éé":           FileTypeUnknown,
		"x.":             FileTypeUnknown,
		"x":              FileTypeUnknown,
	}
	for filename, expected := range cases {
		if actual := GetFileTypeByExtension(filename); actual != expected {
			t.Errorf("GetFileTypeByExtension(%q) = %q, want %q", filename, actual, expected)
		}
	}
}

func TestFileTypeSpecsAreOrderedCopies(t *testing.T) {
	t.Parallel()

	specs := FileTypeSpecs()
	types := make([]FileType, len(specs))
	for index, spec := range specs {
		types[index] = spec.Type
	}
	want := []FileType{
		FileTypeImage, FileTypeBinImage, FileTypeRawImage, FileTypeVideo,
		FileTypeSound, FileTypeGPS, FileTypeText, FileTypeMeta,
		FileTypeDocument, FileTypeArchive, FileTypeBin,
	}
	if !reflect.DeepEqual(types, want) {
		t.Fatalf("types = %#v, want %#v", types, want)
	}
	specs[0].Extensions[0] = "changed"
	if FileTypeSpecs()[0].Extensions[0] != "ico" {
		t.Fatal("FileTypeSpecs exposed its backing extension catalog")
	}
}

func TestMapNameToSidecarsMutatesAndPreservesListIdentity(t *testing.T) {
	t.Parallel()

	image := newFilesystemEntry("image", "IMG.jpg", 100)
	xmp := newFilesystemEntry("xmp", "IMG.jpg.xmp", 3)
	plain := newFilesystemEntry("plain", "IMG.xmp", 2)
	entries := []*filesystemEntry{plain, image, xmp}
	groups, err := MapNameToSidecars(entries)
	if err != nil {
		t.Fatal(err)
	}
	assertEntryIDs(t, entries, "image", "xmp", "plain")

	first, found, err := GetSidecarsByFilename(groups, "IMG.jpg")
	if err != nil || !found {
		t.Fatalf("first lookup = %v, %v, %v", first, found, err)
	}
	second, found, err := GetSidecarsByFilename(groups, "IMG.xmp")
	if err != nil || !found {
		t.Fatalf("second lookup = %v, %v, %v", second, found, err)
	}
	if first != second {
		t.Fatal("lookups did not preserve the shared sidecar list identity")
	}
	assertEntryIDs(t, *first, "image", "xmp", "plain")
}

func TestMapNameToSidecarsMatchesJavaScriptOrdering(t *testing.T) {
	t.Parallel()

	equal := []*filesystemEntry{
		newFilesystemEntry("A", "A.jpg", 10),
		newFilesystemEntry("B", "B.jpg", 10),
		newFilesystemEntry("C", "C.jpg", 10),
	}
	groups, err := MapNameToSidecars(equal)
	if err != nil {
		t.Fatal(err)
	}
	assertEntryIDs(t, equal, "C", "B", "A")
	if !reflect.DeepEqual(groups.Keys(), []string{"C", "B", "A"}) {
		t.Fatalf("equal-size keys = %#v", groups.Keys())
	}

	numeric := []*filesystemEntry{
		newFilesystemEntry("ten", "10.jpg", 30),
		newFilesystemEntry("two", "2.jpg", 20),
		newFilesystemEntry("a", "a.jpg", 10),
	}
	numericGroups, err := MapNameToSidecars(numeric)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(numericGroups.Keys(), []string{"2", "10", "a"}) {
		t.Fatalf("numeric keys = %#v", numericGroups.Keys())
	}
}

func TestGroupAndUngroupSidecarFiles(t *testing.T) {
	t.Parallel()

	entries := []*filesystemEntry{
		newFilesystemEntry("unicode-high", "｡.jpg", 30),
		newFilesystemEntry("astral", "𐀀.jpg", 20),
		newFilesystemEntry("ascii", "z.jpg", 10),
	}
	grouped, err := GroupSidecarFiles(entries)
	if err != nil {
		t.Fatal(err)
	}
	assertEntryIDs(t, grouped, "ascii", "astral", "unicode-high")

	primary := newFilesystemEntry("primary", "IMG.jpg", 100)
	sidecars := []*filesystemEntry{
		newFilesystemEntry("xmp", "IMG.jpg.xmp", 2),
	}
	primary.sidecars = &sidecars
	alias := primary.sidecars
	ungrouped := UngroupSidecarFiles(primary)
	assertEntryIDs(t, ungrouped, "primary", "xmp")
	if alias != primary.sidecars || len(*alias) != 0 {
		t.Fatal("ungroup did not clear the aliased sidecar list")
	}
}

func TestPrototypeNamedGroupsFailLoudly(t *testing.T) {
	t.Parallel()

	for _, property := range []string{"__proto__", "constructor", "toString"} {
		entries := []*filesystemEntry{
			newFilesystemEntry(property, property+".jpg", 1),
		}
		_, err := MapNameToSidecars(entries)
		var prototypeError *PrototypeGroupError
		if !errors.As(err, &prototypeError) || prototypeError.Property != property {
			t.Errorf("MapNameToSidecars(%q) error = %v", property, err)
		}
	}

	groups, err := MapNameToSidecars([]*filesystemEntry{
		newFilesystemEntry("ordinary", "ordinary.jpg", 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = GetSidecarsByFilename(groups, "constructor.jpg")
	var prototypeError *PrototypeGroupError
	if !errors.As(err, &prototypeError) {
		t.Fatalf("prototype lookup error = %v", err)
	}
}

func TestSHA1Hex(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"":            "da39a3ee5e6b4b0d3255bfef95601890afd80709",
		"HomeGallery": "6f0cb378270c4aad9772e77e9f742e28624b94a6",
		"idx:dir":     "65dc80f1b736aaf13b0c6af63b410415bef1e3a3",
		"ä/🌌":         "70b625cf31071d6146efa457e8c30f55ecd985f7",
		"�":           "9bdb77276c1852e1fb067820472812fcf6084024",
	}
	for value, expected := range cases {
		if actual := SHA1Hex(value); actual != expected {
			t.Errorf("SHA1Hex(%q) = %q, want %q", value, actual, expected)
		}
	}
}

func newFilesystemEntry(id string, filename string, size float64) *filesystemEntry {
	return &filesystemEntry{id: id, filename: filename, size: size}
}

func assertEntryIDs(t *testing.T, entries []*filesystemEntry, expected ...string) {
	t.Helper()
	actual := make([]string, len(entries))
	for index, entry := range entries {
		actual[index] = entry.id
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("entry IDs = %#v, want %#v", actual, expected)
	}
}
