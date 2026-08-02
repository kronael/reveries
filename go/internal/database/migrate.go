// Package database ports the gallery database contract: its file type, the
// entry migrations, and the values they derive.
package database

import (
	"fmt"
	"sort"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

// MigrationLogModule is the @home-gallery/logger module name the migration
// logs under.
const MigrationLogModule = "database.migration"

// LogSink receives the messages the TypeScript module writes through
// @home-gallery/logger. A nil sink drops them.
type LogSink interface {
	Debug(message string)
	Info(message string)
}

// MigrationFunction mutates one entry in place.
type MigrationFunction func(entry *common.JSObject) error

// Migration is one versioned entry transformation.
type Migration struct {
	Version     string
	Description string
	Migrate     MigrationFunction
}

// Database is the decoded database file. Entries keep their property order so
// derived hashes match the ones the TypeScript writer stores.
type Database struct {
	Type string
	Data []*common.JSObject
}

// databaseMigrations lists every entry migration in declaration order.
var databaseMigrations = []Migration{
	{
		Version:     "1.3.0",
		Description: "Add hash property",
		Migrate:     addHashProperty,
	},
}

// Migrations reports the known migrations.
func Migrations() []Migration {
	return databaseMigrations
}

// DatabaseFileType reports the file type the current code writes, whose
// version is the highest migration version.
func DatabaseFileType() *common.GalleryFileType {
	maximum := common.NewSemVer(databaseMigrations[0].Version)
	for _, migration := range databaseMigrations[1:] {
		semVer := common.NewSemVer(migration.Version)
		if semVer.GreaterThan(maximum) {
			maximum = semVer
		}
	}

	minVersion := "1.0.0"
	return common.NewGalleryFileType(
		"home-gallery/database@"+maximum.String(), &minVersion,
	)
}

// Migrate brings a database up to the current file type.
//
// The database is mutated in place and returned, as the TypeScript function
// does, and an untyped or incompatible database is rejected before any entry
// is touched.
func Migrate(database *Database, log LogSink) error {
	databaseFileType := DatabaseFileType()
	if database == nil || database.Type == "" {
		//lint:ignore ST1005 This error is part of the database file contract.
		return fmt.Errorf("Unknown data type. Missing type property")
	}
	if !databaseFileType.IsCompatibleType(database.Type) {
		//lint:ignore ST1005 This error is part of the database file contract.
		return fmt.Errorf(
			"Incompatible data type: %s. Expected type is %s",
			database.Type, databaseFileType,
		)
	}

	fileType := common.NewGalleryFileType(database.Type, nil)
	required := MigrationsFor(fileType.SemVer, databaseMigrations)
	if len(required) == 0 {
		return nil
	}

	if log != nil {
		log.Debug(fmt.Sprintf("Migrating database from %s", fileType.SemVer))
		for _, migration := range required {
			log.Debug(fmt.Sprintf(
				"Migrate to %s: %s", migration.Version, migration.Description,
			))
		}
	}

	mapper := MigrationMapper(required)
	for _, entry := range database.Data {
		if err := mapper(entry); err != nil {
			return err
		}
	}
	database.Type = databaseFileType.String()

	if log != nil {
		log.Info("Database migrated")
	}
	return nil
}

// MigrationsFor reports the migrations newer than a database version, ordered
// by version.
//
// The TypeScript comparator never reports equality: equal versions compare as
// greater, so a stable sort moves the earlier one behind the later one.
func MigrationsFor(baseSemVer *common.SemVer, migrations []Migration) []Migration {
	required := []Migration{}
	for _, migration := range migrations {
		if common.NewSemVer(migration.Version).GreaterThan(baseSemVer) {
			required = append(required, migration)
		}
	}

	sort.SliceStable(required, func(left, right int) bool {
		leftSemVer := common.NewSemVer(required[left].Version)
		rightSemVer := common.NewSemVer(required[right].Version)
		return !leftSemVer.GreaterThanOrEqual(rightSemVer)
	})
	return required
}

// MigrationMapper applies every migration to an entry in order.
func MigrationMapper(migrations []Migration) MigrationFunction {
	return func(entry *common.JSObject) error {
		for _, migration := range migrations {
			if err := migration.Migrate(entry); err != nil {
				return err
			}
		}
		return nil
	}
}

// addHashProperty derives the entry hash from its serialization without the
// applied event ids. An entry that already carries a hash keeps its property
// position, and its previous value is part of the serialized input.
func addHashProperty(entry *common.JSObject) error {
	serialized, err := common.Serialize(*entry, "appliedEventIds")
	if err != nil {
		return err
	}
	setProperty(entry, "hash", common.CreateHash(serialized))
	return nil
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
