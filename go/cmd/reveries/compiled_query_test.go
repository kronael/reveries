package main

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/reveries-gallery/reveries/go/internal/plugins"
	"github.com/reveries-gallery/reveries/go/internal/query"
)

type compiledCaption struct{}

func (compiledCaption) Name() string   { return "caption" }
func (compiledCaption) Order() float64 { return 1 }
func (compiledCaption) QueryText(entry *query.Entry) string {
	if entry.Fields["id"] == "4fe24e1a255936f2c307194bd57e5f6a38cacda3" {
		return "compiled-search-token"
	}
	return ""
}

func TestHTTPQueryExecutesTheSharedCompiledRegistry(t *testing.T) {
	fixture, err := filepath.Abs("../../../tests/fixtures/gallery")
	if err != nil {
		t.Fatal(err)
	}
	webapp := t.TempDir()
	if err := os.WriteFile(filepath.Join(webapp, "index.html"),
		[]byte(indexPage), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVERIES_WEBAPP_DIR", webapp)
	filename := writeConfig(t,
		"database: {file: "+filepath.Join(fixture, "database.db")+"}\n"+
			"storage: {dir: "+t.TempDir()+"}\n"+
			"events: {file: "+filepath.Join(t.TempDir(), "events.db")+"}\n")
	config, err := readGalleryConfig(filename, environment())
	if err != nil {
		t.Fatal(err)
	}
	registry := plugins.NewExtensionRegistry(nil, nil, nil)
	if err := registry.RegisterQueryPlugin(
		&plugins.Plugin{Name: "fixture", Version: "1.0.0"},
		compiledCaption{},
	); err != nil {
		t.Fatal(err)
	}
	gallery, err := loadConfiguredGallery(filename, config, registry)
	if err != nil {
		t.Fatal(err)
	}
	body := readDatabaseBody(t,
		databaseCall("q="+url.QueryEscape("compiled-search-token"), nil).
			serve(gallery.routes()))
	if len(body.Data) != 1 ||
		body.Data[0].ID != "4fe24e1a255936f2c307194bd57e5f6a38cacda3" {
		t.Fatalf("compiled HTTP query = %+v", body.Data)
	}
}
