package database

import (
	"reflect"
	"strings"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

func object(pairs ...any) *common.JSObject {
	properties := make([]common.Property, 0, len(pairs)/2)
	for index := 0; index+1 < len(pairs); index += 2 {
		properties = append(properties, common.Property{
			Name:  pairs[index].(string),
			Value: pairs[index+1],
		})
	}
	return &common.JSObject{Properties: properties}
}

type recordingLog struct {
	messages []string
}

func (log *recordingLog) Debug(message string) {
	log.messages = append(log.messages, "debug: "+message)
}

func (log *recordingLog) Info(message string) {
	log.messages = append(log.messages, "info: "+message)
}

func TestDatabaseFileTypeTracksTheHighestMigration(t *testing.T) {
	fileType := DatabaseFileType()
	if got := fileType.String(); got != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want home-gallery/database@1.3.0", got)
	}
	if got := fileType.MinSemVer.String(); got != "1.0.0" {
		t.Errorf("min version = %q, want 1.0.0", got)
	}
}

func TestMigrationsForSelectsNewerVersions(t *testing.T) {
	tests := []struct {
		base string
		want []string
	}{
		{base: "1.0.0", want: []string{"1.3.0"}},
		{base: "1.2.9", want: []string{"1.3.0"}},
		{base: "1.3.0", want: []string{}},
		{base: "1.3.1", want: []string{}},
		{base: "1.4.0", want: []string{}},
		{base: "2.0.0", want: []string{}},
		{base: "0.9.0", want: []string{"1.3.0"}},
	}

	for _, test := range tests {
		versions := []string{}
		for _, migration := range MigrationsFor(common.NewSemVer(test.base), Migrations()) {
			versions = append(versions, migration.Version)
		}
		if !reflect.DeepEqual(versions, test.want) {
			t.Errorf("MigrationsFor(%q) = %v, want %v", test.base, versions, test.want)
		}
	}
}

func TestMigrationsForOrdersByVersion(t *testing.T) {
	noop := func(*common.JSObject) error { return nil }
	migrations := []Migration{
		{Version: "1.5.0", Migrate: noop},
		{Version: "1.4.0", Migrate: noop},
		{Version: "2.0.0", Migrate: noop},
	}

	versions := []string{}
	for _, migration := range MigrationsFor(common.NewSemVer("1.3.0"), migrations) {
		versions = append(versions, migration.Version)
	}
	want := []string{"1.4.0", "1.5.0", "2.0.0"}
	if !reflect.DeepEqual(versions, want) {
		t.Errorf("order = %v, want %v", versions, want)
	}
}

func TestMigrateRejectsBadTypes(t *testing.T) {
	tests := []struct {
		label string
		data  *Database
		want  string
	}{
		{
			label: "missing database",
			want:  "Unknown data type. Missing type property",
		},
		{
			label: "missing type",
			data:  &Database{},
			want:  "Unknown data type. Missing type property",
		},
		{
			label: "newer major version",
			data:  &Database{Type: "home-gallery/database@2.0"},
			want: "Incompatible data type: home-gallery/database@2.0. " +
				"Expected type is home-gallery/database@1.3.0",
		},
		{
			label: "foreign type",
			data:  &Database{Type: "home-gallery/events@1.0"},
			want: "Incompatible data type: home-gallery/events@1.0. " +
				"Expected type is home-gallery/database@1.3.0",
		},
	}

	for _, test := range tests {
		err := Migrate(test.data, nil)
		if err == nil {
			t.Errorf("%s: no error, want %q", test.label, test.want)
			continue
		}
		if err.Error() != test.want {
			t.Errorf("%s: error = %q, want %q", test.label, err.Error(), test.want)
		}
	}
}

func TestMigrateAddsHashesAndUpdatesTheType(t *testing.T) {
	entry := object("id", "abc", "type", "image")
	data := &Database{
		Type: "home-gallery/database@1.0",
		Data: []*common.JSObject{entry},
	}
	log := &recordingLog{}

	if err := Migrate(data, log); err != nil {
		t.Fatalf("Migrate returned %v", err)
	}

	if data.Type != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q", data.Type)
	}
	if len(entry.Properties) != 3 || entry.Properties[2].Name != "hash" {
		t.Fatalf("properties = %v, want a trailing hash", entry.Properties)
	}
	hash, _ := entry.Properties[2].Value.(string)
	if len(hash) != 40 {
		t.Errorf("hash = %q, want a sha1 hex digest", hash)
	}

	want := []string{
		"debug: Migrating database from 1.0",
		"debug: Migrate to 1.3.0: Add hash property",
		"info: Database migrated",
	}
	if !reflect.DeepEqual(log.messages, want) {
		t.Errorf("messages = %v, want %v", log.messages, want)
	}
}

func TestMigrateLeavesACurrentDatabaseAlone(t *testing.T) {
	entry := object("id", "abc")
	data := &Database{
		Type: "home-gallery/database@1.3.0",
		Data: []*common.JSObject{entry},
	}
	log := &recordingLog{}

	if err := Migrate(data, log); err != nil {
		t.Fatalf("Migrate returned %v", err)
	}
	if len(entry.Properties) != 1 {
		t.Errorf("properties = %v, want the entry untouched", entry.Properties)
	}
	if data.Type != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want it unchanged", data.Type)
	}
	if len(log.messages) != 0 {
		t.Errorf("messages = %v, want none", log.messages)
	}
}

func TestMigrateExcludesAppliedEventIdsFromTheHash(t *testing.T) {
	withEvents := object("id", "abc", "appliedEventIds", []any{"one"})
	withOtherEvents := object("id", "abc", "appliedEventIds", []any{"two"})

	for _, entry := range []*common.JSObject{withEvents, withOtherEvents} {
		data := &Database{
			Type: "home-gallery/database@1.0",
			Data: []*common.JSObject{entry},
		}
		if err := Migrate(data, nil); err != nil {
			t.Fatalf("Migrate returned %v", err)
		}
	}

	first := withEvents.Properties[len(withEvents.Properties)-1].Value
	second := withOtherEvents.Properties[len(withOtherEvents.Properties)-1].Value
	if first != second {
		t.Errorf("hashes differ (%v vs %v) although only the events differ", first, second)
	}
}

func TestMigrateKeepsAnExistingHashPosition(t *testing.T) {
	entry := object("id", "abc", "hash", "stale", "type", "image")
	data := &Database{
		Type: "home-gallery/database@1.0",
		Data: []*common.JSObject{entry},
	}

	if err := Migrate(data, nil); err != nil {
		t.Fatalf("Migrate returned %v", err)
	}

	if len(entry.Properties) != 3 {
		t.Fatalf("properties = %v, want no new property", entry.Properties)
	}
	if entry.Properties[1].Name != "hash" {
		t.Errorf("hash moved to position of %q", entry.Properties[1].Name)
	}
	if entry.Properties[1].Value == "stale" {
		t.Error("hash was not recomputed")
	}
}

// The serializer sorts property names, so two entries that differ only in
// property order hash identically.
func TestMigrateHashesIgnorePropertyOrder(t *testing.T) {
	first := object("a", "1", "b", "2")
	second := object("b", "2", "a", "1")

	for _, entry := range []*common.JSObject{first, second} {
		data := &Database{
			Type: "home-gallery/database@1.0",
			Data: []*common.JSObject{entry},
		}
		if err := Migrate(data, nil); err != nil {
			t.Fatalf("Migrate returned %v", err)
		}
	}

	if first.Properties[2].Value != second.Properties[2].Value {
		t.Errorf("reordered properties hashed differently: %v vs %v",
			first.Properties[2].Value, second.Properties[2].Value)
	}
}

func TestMigrateReportsEveryEntry(t *testing.T) {
	entries := []*common.JSObject{
		object("id", "a"),
		object("id", "b"),
		object("id", "c"),
	}
	data := &Database{Type: "home-gallery/database@1.0", Data: entries}

	if err := Migrate(data, nil); err != nil {
		t.Fatalf("Migrate returned %v", err)
	}
	for index, entry := range entries {
		last := entry.Properties[len(entry.Properties)-1]
		if last.Name != "hash" {
			t.Errorf("entry %d missing a hash", index)
			continue
		}
		if hash, _ := last.Value.(string); !strings.ContainsAny(hash, "0123456789abcdef") {
			t.Errorf("entry %d hash = %q", index, last.Value)
		}
	}
}

func TestMigrateAcceptsAnEmptyDatabase(t *testing.T) {
	data := &Database{Type: "home-gallery/database@1.0"}
	if err := Migrate(data, nil); err != nil {
		t.Fatalf("Migrate returned %v", err)
	}
	if data.Type != "home-gallery/database@1.3.0" {
		t.Errorf("type = %q, want the current file type", data.Type)
	}
}
