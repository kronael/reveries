package index

import (
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/kronael/reveries/go/internal/atomicfile"
	"github.com/kronael/reveries/go/internal/common"
)

const Type = "home-gallery/fileindex@1.0"

const JournalType = "home-gallery/file-index-journal@1.2"

type Entry struct {
	Dev            uint64  `json:"dev"`
	Mode           uint32  `json:"mode"`
	Nlink          uint64  `json:"nlink"`
	UID            uint32  `json:"uid"`
	GID            uint32  `json:"gid"`
	Rdev           uint64  `json:"rdev"`
	Blksize        int64   `json:"blksize"`
	Ino            uint64  `json:"ino"`
	Size           int64   `json:"size"`
	Blocks         int64   `json:"blocks"`
	AtimeMs        float64 `json:"atimeMs"`
	MtimeMs        float64 `json:"mtimeMs"`
	CtimeMs        float64 `json:"ctimeMs"`
	BirthtimeMs    float64 `json:"birthtimeMs"`
	Created        string  `json:"created"`
	Filename       string  `json:"filename"`
	SHA1Sum        string  `json:"sha1sum"`
	SHA1SumDate    *string `json:"sha1sumDate"`
	PrevSHA1Sum    string  `json:"prevSha1sum,omitempty"`
	IsDirectory    bool    `json:"isDirectory"`
	IsFile         bool    `json:"isFile"`
	IsSymbolicLink bool    `json:"isSymbolicLink"`
	IsOther        bool    `json:"isOther"`
	FileType       string  `json:"fileType"`
	Mtime          string  `json:"-"`
}

func (entry Entry) SidecarFilename() string {
	return entry.Filename
}

func (entry Entry) SidecarSize() float64 {
	return float64(entry.Size)
}

type File struct {
	Type    string  `json:"type"`
	Created string  `json:"created"`
	Base    string  `json:"base"`
	Data    []Entry `json:"data"`
}

type Changes struct {
	Adds    []Entry `json:"adds"`
	Changes []Entry `json:"changes"`
	Removes []Entry `json:"removes"`
}

type Journal struct {
	Type         string  `json:"type"`
	Created      string  `json:"created"`
	Base         string  `json:"base"`
	IndexCreated string  `json:"indexCreated"`
	Data         Changes `json:"data"`
}

type Options struct {
	Checksum         bool
	Journal          string
	Excludes         []string
	ExcludeFromFile  string
	ExcludeIfPresent string
	MaxFileSize      string
	KeepKnown        bool
	AddLimits        string
	Now              func() time.Time
	Logf             func(string, ...any)
}

type Result struct {
	Index         File
	Journal       *Journal
	LimitExceeded bool
	// Kept says that the source is away or holds nothing and its entries stay.
	Kept bool
}

func Update(ctx context.Context, directory, filename string, options Options) (Result, error) {
	base, err := filepath.Abs(directory)
	if err != nil {
		return Result{}, fmt.Errorf("resolve source %s: %w", directory, err)
	}
	current, exists, err := Read(filename)
	if err != nil {
		return Result{}, err
	}
	patterns, err := readPatterns(options.Excludes, options.ExcludeFromFile)
	if err != nil {
		return Result{}, err
	}
	ignore, err := NewIgnoreMatcher(patterns)
	if err != nil {
		return Result{}, err
	}
	maximum, err := parseFileSize(options.MaxFileSize)
	if err != nil {
		return Result{}, err
	}
	known := make(map[string]Entry, len(current.Data))
	for _, entry := range current.Data {
		known[entry.Filename] = entry
	}
	limit := newLimit(len(current.Data), options.AddLimits)
	root, err := filepath.EvalSymlinks(base)
	// A folder that is not there, such as a disk that is not mounted, keeps its
	// entries and stops no other source. The database needs an index of each.
	if options.KeepKnown && errors.Is(err, fs.ErrNotExist) {
		if !exists {
			current = File{Type: Type, Created: common.ISOTime(now(options)), Base: base, Data: []Entry{}}
			err = Write(filename, current)
		} else {
			err = nil
		}
		return Result{Index: current, Kept: true}, err
	}
	if err != nil {
		return Result{}, fmt.Errorf("resolve source %s: %w", directory, err)
	}
	entries, exceeded, invalid, err := walk(ctx, root, known, ignore, maximum, options, limit)
	if err != nil {
		return Result{}, err
	}
	if len(invalid) > 0 {
		message := fmt.Sprintf("Skipped %d names that are not valid UTF-8, first %q", len(invalid), invalid[0])
		if options.Logf != nil {
			options.Logf("%s", message)
		} else {
			fmt.Fprintln(os.Stderr, message)
		}
	}
	kept, err := unmounted(root, entries, current.Data)
	if err != nil {
		return Result{}, fmt.Errorf("read source %s: %w", directory, err)
	}
	if kept {
		entries = current.Data
	}
	entries, changes := merge(current.Data, entries)
	if options.Checksum {
		if err := checksumEntries(ctx, base, entries, now(options)); err != nil {
			return Result{}, err
		}
		changes = checksumChanges(current.Data, entries, changes)
	}
	// Files are skipped as deleted when their disk goes away while it is read.
	if !kept {
		gone, err := unmounted(root, nil, current.Data)
		if err != nil || gone {
			return Result{}, fmt.Errorf("source %s went away while it was read: %w", directory, cmp.Or(err, fs.ErrNotExist))
		}
	}
	unchanged := exists && current.Base == base && emptyChanges(changes)
	if options.Journal != "" {
		// Nothing to apply: no journal is written and Result.Journal stays nil.
		if unchanged {
			return Result{Index: current, LimitExceeded: exceeded, Kept: kept}, nil
		}
		changes, err = addAffectedSidecars(entries, changes)
		if err != nil {
			return Result{}, err
		}
		if !exists {
			current = File{Type: Type, Created: common.ISOTime(now(options)), Base: base, Data: []Entry{}}
			if err := Write(filename, current); err != nil {
				return Result{}, err
			}
		}
		journal := Journal{
			Type: JournalType, Created: common.ISOTime(now(options)), Base: base,
			IndexCreated: current.Created, Data: changes,
		}
		if err := writeJSONGzip(JournalFilename(filename, options.Journal), journal); err != nil {
			return Result{}, err
		}
		return Result{Index: current, Journal: &journal, LimitExceeded: exceeded, Kept: kept}, nil
	}
	if unchanged {
		return Result{Index: current, LimitExceeded: exceeded, Kept: kept}, nil
	}
	result := File{Type: Type, Created: common.ISOTime(now(options)), Base: base, Data: entries}
	if err := Write(filename, result); err != nil {
		return Result{}, err
	}
	return Result{Index: result, LimitExceeded: exceeded, Kept: kept}, nil
}

// unmounted says whether the folder of a source holds nothing at all while its
// index lists files. A disk that is not mounted looks like this.
func unmounted(root string, found, known []Entry) (bool, error) {
	if len(found) > 0 || !slices.ContainsFunc(known, func(entry Entry) bool { return entry.IsFile }) {
		return false, nil
	}
	items, err := os.ReadDir(root)
	return err == nil && len(items) == 0, err
}

func Read(filename string) (File, bool, error) {
	handle, err := os.Open(filename)
	if os.IsNotExist(err) {
		return File{Data: []Entry{}}, false, nil
	}
	if err != nil {
		return File{}, false, fmt.Errorf("open index %s: %w", filename, err)
	}
	defer handle.Close()
	data, err := readJSONGzip(handle)
	if err != nil {
		return File{}, false, fmt.Errorf("read index %s: %w", filename, err)
	}
	var index File
	if err := json.Unmarshal(data, &index); err != nil {
		return File{}, false, fmt.Errorf("decode index %s: %w", filename, err)
	}
	if index.Type != Type {
		return File{}, false, fmt.Errorf("unknown file index format %q", index.Type)
	}
	if index.Data == nil {
		return File{}, false, fmt.Errorf("index %s has no data array", filename)
	}
	hydrateEntries(index.Data)
	return index, true, nil
}

func Write(filename string, index File) error {
	sortEntries(index.Data)
	return writeJSONGzip(filename, index)
}

func JournalFilename(indexFilename, journal string) string {
	return indexFilename + "." + journal + ".journal"
}

func ReadJournal(indexFilename, journal string) (Journal, error) {
	filename := JournalFilename(indexFilename, journal)
	handle, err := os.Open(filename)
	if err != nil {
		return Journal{}, fmt.Errorf("open journal %s: %w", filename, err)
	}
	defer handle.Close()
	data, err := readJSONGzip(handle)
	if err != nil {
		return Journal{}, fmt.Errorf("read journal %s: %w", filename, err)
	}
	var result Journal
	if err := json.Unmarshal(data, &result); err != nil {
		return Journal{}, fmt.Errorf("decode journal %s: %w", filename, err)
	}
	if result.Type != JournalType {
		return Journal{}, fmt.Errorf("invalid journal type %q", result.Type)
	}
	if result.Base == "" || result.IndexCreated == "" || result.Data.Adds == nil ||
		result.Data.Changes == nil || result.Data.Removes == nil {
		return Journal{}, fmt.Errorf("journal %s is incomplete", filename)
	}
	hydrateEntries(result.Data.Adds)
	hydrateEntries(result.Data.Changes)
	hydrateEntries(result.Data.Removes)
	return result, nil
}

func hydrateEntries(entries []Entry) {
	for entryIndex := range entries {
		entries[entryIndex].Mtime = common.ISOTime(millisTime(entries[entryIndex].MtimeMs))
	}
}

func readJSONGzip(handle *os.File) ([]byte, error) {
	reader, err := gzip.NewReader(handle)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, err
	}
	return data, nil
}

func ApplyJournal(indexFilename, journal string, keep, dryRun bool) (File, error) {
	if journal == "" {
		return File{}, errors.New("journal id is empty")
	}
	change, err := ReadJournal(indexFilename, journal)
	if err != nil {
		return File{}, err
	}
	index, exists, err := Read(indexFilename)
	if err != nil {
		return File{}, err
	}
	if exists && change.IndexCreated != index.Created {
		return File{}, fmt.Errorf(
			"journal is for index %s, current index was created %s",
			change.IndexCreated, index.Created,
		)
	}
	if !exists {
		index = File{Type: Type, Created: common.ISOTime(time.Now()), Base: change.Base, Data: []Entry{}}
	}
	// A source that moved to another folder keeps its entries under the new base.
	if exists && change.Base == index.Base && emptyChanges(change.Data) {
		if !dryRun && !keep {
			if err := os.Remove(JournalFilename(indexFilename, journal)); err != nil {
				return File{}, fmt.Errorf("remove journal: %w", err)
			}
		}
		return index, nil
	}
	entries := applyChanges(index, change)
	result := File{Type: Type, Created: common.ISOTime(time.Now()), Base: change.Base, Data: entries}
	if !dryRun {
		if err := Write(indexFilename, result); err != nil {
			return File{}, err
		}
		if !keep {
			if err := os.Remove(JournalFilename(indexFilename, journal)); err != nil {
				return File{}, fmt.Errorf("remove journal: %w", err)
			}
		}
	}
	return result, nil
}

func RemoveJournal(indexFilename, journal string, dryRun bool) error {
	filename := JournalFilename(indexFilename, journal)
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if dryRun {
		return nil
	}
	if err := os.Remove(filename); err != nil {
		return fmt.Errorf("remove journal %s: %w", filename, err)
	}
	return nil
}

// SkipVanished skips a missing child during a directory walk, preserving root errors.
func SkipVanished(root, filename string, err error) error {
	if filename != root && errors.Is(err, fs.ErrNotExist) {
		return filepath.SkipDir
	}
	return err
}

func walk(
	ctx context.Context,
	base string,
	known map[string]Entry,
	ignore *IgnoreMatcher,
	maximum int64,
	options Options,
	limit *entryLimit,
) ([]Entry, bool, []string, error) {
	entries := []Entry{}
	invalid := []string{}
	err := Walk(base, func(filename string, item os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if folder, denied := DeniedFolder(base, filename, item, walkErr); denied {
				entries = append(entries, knownBelow(known, folder)...)
				if _, said := saidSkipped.LoadOrStore(filename, true); !said && options.Logf != nil {
					options.Logf("Skipped the folder %s, it cannot be read: %v", filename, walkErr)
				}
				return nil
			}
			return SkipVanished(base, filename, walkErr)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if filename == base {
			return nil
		}
		relative, err := filepath.Rel(base, filename)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if ignore.Excluded(relative, item.IsDir()) {
			if item.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !utf8.ValidString(relative) {
			invalid = append(invalid, relative)
			if item.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if item.Type()&fs.ModeSymlink != 0 {
			if _, said := saidSkipped.LoadOrStore(filename, true); !said && options.Logf != nil {
				options.Logf("The linked folder %s is away or empty. Photos of it that the gallery knows stay", filename)
			}
			if previous, exists := known[relative]; exists {
				entries = append(append(entries, previous), knownBelow(known, relative)...)
				return nil
			}
		}
		info, err := item.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stat %s: %w", filename, err)
		}
		if !item.IsDir() && maximum > 0 && info.Size() > maximum {
			previous, exists := known[relative]
			if !options.KeepKnown || !exists || previous.Size != info.Size() {
				return nil
			}
		}
		if _, exists := known[relative]; !exists && !limit.allow() {
			if item.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entries = append(entries, statEntry(relative, filename, info, now(options)))
		if item.IsDir() && options.ExcludeIfPresent != "" {
			marker := filepath.Join(filename, options.ExcludeIfPresent)
			markerInfo, markerErr := os.Stat(marker)
			if markerErr == nil {
				markerRelative := filepath.ToSlash(filepath.Join(relative, options.ExcludeIfPresent))
				if !ignore.Excluded(markerRelative, markerInfo.IsDir()) {
					knownMarker, knownExists := known[markerRelative]
					withinMaximum := maximum <= 0 || markerInfo.Size() <= maximum ||
						options.KeepKnown && knownExists && knownMarker.Size == markerInfo.Size()
					if withinMaximum && (knownExists || limit.allow()) {
						entries = append(entries, statEntry(
							markerRelative, marker, markerInfo, now(options),
						))
					}
				}
				return filepath.SkipDir
			}
			if !os.IsNotExist(markerErr) && !os.IsPermission(markerErr) {
				return markerErr
			}
		}
		return nil
	}, func(filename string) {
		if _, said := saidSkipped.LoadOrStore(filename, true); !said && options.Logf != nil {
			options.Logf("Skipped the link %s: only a source, or a folder directly in it, may be a link", filename)
		}
	})
	if err != nil {
		return nil, limit.exceeded, nil, fmt.Errorf("walk source %s: %w", base, err)
	}
	return entries, limit.exceeded, invalid, nil
}

// saidSkipped holds the unreadable folders and the links already logged by this process.
var saidSkipped sync.Map

// DeniedFolder says whether a walk error is a folder below base that may not be
// read, such as the lost+found of a disk, and names it relative to base. The
// walk goes on without it.
func DeniedFolder(base, filename string, item fs.DirEntry, walkErr error) (string, bool) {
	if filename == base || item == nil || !item.IsDir() || !errors.Is(walkErr, fs.ErrPermission) {
		return "", false
	}
	relative, err := filepath.Rel(base, filename)
	return filepath.ToSlash(relative), err == nil
}

// knownBelow keeps what the index holds of a folder that cannot be read, so
// that no photo leaves the gallery for it.
func knownBelow(known map[string]Entry, folder string) []Entry {
	below := []Entry{}
	for name, entry := range known {
		if strings.HasPrefix(name, folder+"/") {
			below = append(below, entry)
		}
	}
	return below
}

func statEntry(relative, filename string, info os.FileInfo, created time.Time) Entry {
	entry := Entry{
		Mode: uint32(info.Mode()), Size: info.Size(), Created: common.ISOTime(created),
		Filename: relative, IsDirectory: info.IsDir(), IsFile: info.Mode().IsRegular(),
		IsSymbolicLink: info.Mode()&os.ModeSymlink != 0,
	}
	entry.IsOther = !entry.IsDirectory && !entry.IsFile && !entry.IsSymbolicLink
	switch {
	case entry.IsDirectory:
		entry.FileType = "d"
	case entry.IsFile:
		entry.FileType = "f"
	case entry.IsSymbolicLink:
		entry.FileType = "l"
	default:
		entry.FileType = "o"
	}
	entry.Mtime = common.ISOTime(info.ModTime())
	entry.MtimeMs = unixMillis(info.ModTime())
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		entry.Dev = uint64(stat.Dev)
		entry.Mode = stat.Mode
		entry.Nlink = uint64(stat.Nlink)
		entry.UID = stat.Uid
		entry.GID = stat.Gid
		entry.Rdev = uint64(stat.Rdev)
		entry.Blksize = int64(stat.Blksize)
		entry.Ino = stat.Ino
		entry.Blocks = stat.Blocks
		atime := time.Unix(stat.Atim.Unix())
		ctime := time.Unix(stat.Ctim.Unix())
		entry.AtimeMs = unixMillis(atime)
		entry.CtimeMs = unixMillis(ctime)
	}
	entry.BirthtimeMs = entry.CtimeMs
	return entry
}

func unixMillis(value time.Time) float64 {
	return float64(value.Unix())*1000 + float64(value.Nanosecond())/1e6
}

func millisTime(value float64) time.Time {
	seconds := int64(value / 1000)
	nanoseconds := int64((value - float64(seconds)*1000) * 1e6)
	return time.Unix(seconds, nanoseconds)
}

func checksumEntries(ctx context.Context, base string, entries []Entry, stamp time.Time) error {
	date := common.ISOTime(stamp)
	for index := range entries {
		entry := &entries[index]
		if !entry.IsFile || entry.SHA1Sum != "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		handle, err := os.Open(filepath.Join(base, filepath.FromSlash(entry.Filename)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("open %s for checksum: %w", entry.Filename, err)
		}
		digest := sha1.New()
		_, copyErr := io.Copy(digest, handle)
		closeErr := handle.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return fmt.Errorf("checksum %s: %w", entry.Filename, err)
		}
		entry.SHA1Sum = hex.EncodeToString(digest.Sum(nil))
		entry.SHA1SumDate = &date
	}
	return nil
}

func merge(oldEntries, newEntries []Entry) ([]Entry, Changes) {
	oldByName := make(map[string]Entry, len(oldEntries))
	newByName := make(map[string]Entry, len(newEntries))
	for _, entry := range oldEntries {
		oldByName[entry.Filename] = entry
	}
	for _, entry := range newEntries {
		newByName[entry.Filename] = entry
	}
	result := make([]Entry, 0, len(newEntries))
	changes := Changes{Adds: []Entry{}, Changes: []Entry{}, Removes: []Entry{}}
	for _, entry := range newEntries {
		old, exists := oldByName[entry.Filename]
		if !exists {
			result = append(result, entry)
			changes.Adds = append(changes.Adds, entry)
			continue
		}
		if matches(old, entry) {
			result = append(result, old)
			continue
		}
		entry.PrevSHA1Sum = old.SHA1Sum
		result = append(result, entry)
		changes.Changes = append(changes.Changes, entry)
	}
	for _, entry := range oldEntries {
		if _, exists := newByName[entry.Filename]; !exists {
			changes.Removes = append(changes.Removes, entry)
		}
	}
	sortEntries(result)
	return result, changes
}

func checksumChanges(oldEntries, entries []Entry, changes Changes) Changes {
	oldByName := make(map[string]Entry, len(oldEntries))
	entryByName := make(map[string]Entry, len(entries))
	for _, entry := range oldEntries {
		oldByName[entry.Filename] = entry
	}
	for _, entry := range entries {
		entryByName[entry.Filename] = entry
	}
	listed := map[string]bool{}
	for index := range changes.Adds {
		changes.Adds[index] = entryByName[changes.Adds[index].Filename]
		listed[changes.Adds[index].Filename] = true
	}
	for index := range changes.Changes {
		entry := entryByName[changes.Changes[index].Filename]
		entry.PrevSHA1Sum = changes.Changes[index].PrevSHA1Sum
		changes.Changes[index] = entry
		listed[entry.Filename] = true
	}
	for _, entry := range entries {
		old, exists := oldByName[entry.Filename]
		if !listed[entry.Filename] && exists && old.SHA1Sum != entry.SHA1Sum {
			changes.Changes = append(changes.Changes, entry)
		}
	}
	sort.Slice(changes.Changes, func(one, other int) bool {
		return changes.Changes[one].Filename < changes.Changes[other].Filename
	})
	return changes
}

func addAffectedSidecars(entries []Entry, changes Changes) (Changes, error) {
	entriesByDirectory := map[string][]Entry{}
	allEntries := make([]Entry, 0, len(entries)+len(changes.Removes))
	allEntries = append(allEntries, entries...)
	allEntries = append(allEntries, changes.Removes...)
	for _, entry := range allEntries {
		if entry.FileType != "f" {
			continue
		}
		directory := path.Dir(entry.Filename)
		entriesByDirectory[directory] = append(entriesByDirectory[directory], entry)
	}
	changesByDirectory := map[string][]Entry{}
	journalEntries := make([]Entry, 0,
		len(changes.Adds)+len(changes.Changes)+len(changes.Removes))
	journalEntries = append(journalEntries, changes.Adds...)
	journalEntries = append(journalEntries, changes.Changes...)
	journalEntries = append(journalEntries, changes.Removes...)
	for _, entry := range journalEntries {
		if entry.FileType != "f" {
			continue
		}
		directory := path.Dir(entry.Filename)
		changesByDirectory[directory] = append(changesByDirectory[directory], entry)
	}
	removed := map[string]bool{}
	for _, entry := range changes.Removes {
		removed[entry.Filename] = true
	}
	directories := make([]string, 0, len(changesByDirectory))
	for directory := range changesByDirectory {
		directories = append(directories, directory)
	}
	sort.Strings(directories)
	affected := []Entry{}
	for _, directory := range directories {
		groups, err := common.MapNameToSidecars(entriesByDirectory[directory])
		if err != nil {
			return Changes{}, fmt.Errorf("group sidecars in %s: %w", directory, err)
		}
		journalFilenames := map[string]bool{}
		for _, entry := range changesByDirectory[directory] {
			journalFilenames[entry.Filename] = true
		}
		for _, changed := range changesByDirectory[directory] {
			group, found, err := common.GetSidecarsByFilename(groups, changed.Filename)
			if err != nil {
				return Changes{}, fmt.Errorf("resolve sidecars for %s: %w", changed.Filename, err)
			}
			if !found {
				continue
			}
			for _, entry := range *group {
				if !journalFilenames[entry.Filename] && !removed[entry.Filename] {
					affected = append(affected, entry)
				}
			}
		}
	}
	changes.Changes = append(changes.Changes, affected...)
	sort.Slice(changes.Changes, func(one, other int) bool {
		return changes.Changes[one].Filename < changes.Changes[other].Filename
	})
	return changes, nil
}

func matches(one, other Entry) bool {
	return one.Size == other.Size &&
		one.FileType == other.FileType &&
		one.CtimeMs == other.CtimeMs &&
		one.Ino == other.Ino
}

// applyChanges goes by the names below the source, which stay when it moves.
func applyChanges(index File, journal Journal) []Entry {
	removed := map[string]bool{}
	for _, entry := range append(slices.Clone(journal.Data.Changes), journal.Data.Removes...) {
		removed[entry.Filename] = true
	}
	result := []Entry{}
	for _, entry := range index.Data {
		if !removed[entry.Filename] {
			result = append(result, entry)
		}
	}
	for _, entry := range append(journal.Data.Changes, journal.Data.Adds...) {
		entry.PrevSHA1Sum = ""
		result = append(result, entry)
	}
	sortEntries(result)
	return result
}

func emptyChanges(changes Changes) bool {
	return len(changes.Adds) == 0 && len(changes.Changes) == 0 && len(changes.Removes) == 0
}

func sortEntries(entries []Entry) {
	sort.SliceStable(entries, func(one, other int) bool {
		oneParts := strings.Split(entries[one].Filename, "/")
		otherParts := strings.Split(entries[other].Filename, "/")
		count := min(len(oneParts), len(otherParts))
		for index := 0; index < count; index++ {
			oneDirectory := index < len(oneParts)-1 || entries[one].IsDirectory
			otherDirectory := index < len(otherParts)-1 || entries[other].IsDirectory
			if oneParts[index] == otherParts[index] && oneDirectory && otherDirectory {
				continue
			}
			if oneDirectory != otherDirectory {
				return oneDirectory
			}
			if oneParts[index] != otherParts[index] {
				if oneDirectory {
					return oneParts[index] > otherParts[index]
				}
				return oneParts[index] < otherParts[index]
			}
		}
		return len(oneParts) < len(otherParts)
	})
}

// Ignored returns the matcher of a source's excludes, as Update reads them.
func Ignored(excludes []string, excludeFromFile string) (*IgnoreMatcher, error) {
	patterns, err := readPatterns(excludes, excludeFromFile)
	if err != nil {
		return nil, err
	}
	return NewIgnoreMatcher(patterns)
}

func readPatterns(configured []string, filename string) ([]string, error) {
	patterns := append([]string{}, configured...)
	if filename == "" {
		return patterns, nil
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("read excludes %s: %w", filename, err)
	}
	patterns = append(patterns, strings.Split(string(data), "\n")...)
	return patterns, nil
}

func parseFileSize(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	upper := strings.ToUpper(strings.TrimSpace(value))
	units := map[byte]float64{'K': 1 << 10, 'M': 1 << 20, 'G': 1 << 30, 'T': 1 << 40, 'P': 1 << 50}
	factor := float64(1)
	upper = strings.TrimSuffix(upper, "B")
	if len(upper) > 0 {
		if unit, ok := units[upper[len(upper)-1]]; ok {
			factor = unit
			upper = upper[:len(upper)-1]
		}
	}
	number, err := strconv.ParseFloat(upper, 64)
	if err != nil || number < 0 {
		return 0, fmt.Errorf("invalid max filesize %q", value)
	}
	return int64(number * factor), nil
}

type entryLimit struct {
	maximum  int
	seen     int
	exceeded bool
}

func newLimit(entryCount int, value string) *entryLimit {
	if value == "" {
		return &entryLimit{maximum: -1}
	}
	parts := strings.Split(value, ",")
	numbers := []float64{200, 500, 1, 8000}
	for index := range min(len(parts), len(numbers)) {
		if parsed, err := strconv.ParseFloat(parts[index], 64); err == nil && parsed != 0 {
			numbers[index] = parsed
		}
	}
	maximum := int(numbers[0])
	if entryCount > 0 {
		factor := max(1, numbers[2]) - 1
		maximum = min(int(numbers[3]), max(int(numbers[1]), int(float64(entryCount)*factor)))
	}
	return &entryLimit{maximum: maximum}
}

func (limit *entryLimit) allow() bool {
	if limit.maximum < 0 {
		return true
	}
	limit.seen++
	if limit.seen >= limit.maximum {
		limit.exceeded = true
	}
	if limit.seen > limit.maximum {
		return false
	}
	return true
}

func now(options Options) time.Time {
	if options.Now != nil {
		return options.Now()
	}
	return time.Now()
}

func writeJSONGzip(filename string, value any) (resultErr error) {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	handle, err := atomicfile.Create(filename, ".index-")
	if err != nil {
		return err
	}
	temporary := handle.Name()
	succeeded := false
	defer func() {
		if !succeeded {
			resultErr = errors.Join(resultErr, os.Remove(temporary))
		}
	}()
	writer := gzip.NewWriter(handle)
	if _, err := writer.Write(data); err != nil {
		return errors.Join(err, writer.Close(), handle.Close())
	}
	if err := writer.Close(); err != nil {
		return errors.Join(err, handle.Close())
	}
	if err := handle.Sync(); err != nil {
		return errors.Join(err, handle.Close())
	}
	if err := handle.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, filename); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := errors.Join(directory.Sync(), directory.Close()); err != nil {
		return err
	}
	succeeded = true
	return nil
}
