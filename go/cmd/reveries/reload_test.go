package main

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/reveries-gallery/reveries/go/internal/events"
)

func TestDatabaseWatcherLoadsChangesBeforeStartup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"first","files":[]}`),
		})
		mustReplaceDatabase(t, gallery.DatabaseFile, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"second","files":[]}`),
		})
		event := events.Event{
			Type: "userAction", ID: "external", TargetIDs: []string{stateEntryID},
			Actions: []events.Action{{Action: "addTag", Value: "red"}},
		}
		if _, err := events.AcceptOne(gallery.EventsFile, event); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		defer func() {
			cancel()
			synctest.Wait()
			<-done
		}()
		synctest.Wait()
		time.Sleep(reloadInterval)
		synctest.Wait()
		entries := databaseResponse(t, gallery, "")
		if entries[0]["name"] != "second" {
			t.Fatalf("watcher generation = %v", entries)
		}
		assertEntryTags(t, entries, stateEntryID, []string{"red"}, []string{"external"})
	})
}
