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

// The watcher sees the server's own append to events.db and runs the full
// reload, which re-reads the database and broadcasts databaseReloaded,
// although acceptEvent has already re-projected the events.
func TestAnAcceptedEventDoesNotReloadTheDatabase(t *testing.T) {
	t.Skip("RV110: the watcher reloads the database on the server's own event append")
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"first","files":[]}`),
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		defer func() {
			cancel()
			synctest.Wait()
			<-done
		}()
		synctest.Wait()
		listener := make(chan []byte, 8)
		remove := gallery.streams.add(listener)
		defer remove()
		event := events.Event{
			Type: "userAction", ID: "posted", TargetIDs: []string{stateEntryID},
			Actions: []events.Action{{Action: "addTag", Value: "red"}},
		}
		if _, err := gallery.acceptEvent(event); err != nil {
			t.Fatal(err)
		}
		time.Sleep(3 * reloadInterval)
		synctest.Wait()
		for {
			select {
			case message := <-listener:
				if string(message) == string(databaseReloadMessage) {
					t.Fatal("the server's own event append broadcast a database reload")
				}
			default:
				return
			}
		}
	})
}
