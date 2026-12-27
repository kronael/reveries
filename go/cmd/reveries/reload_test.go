package main

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kronael/reveries/go/internal/events"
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
		visit(t, gallery)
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

// acceptEvent re-projects the events itself, so the watcher takes the server's
// own append to events.db for a change it has already loaded.
func TestAnAcceptedEventDoesNotReloadTheDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gallery := stateTestGallery(t, []json.RawMessage{
			json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","name":"first","files":[]}`),
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := gallery.watch(ctx)
		visit(t, gallery)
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
				if string(message) == string(gallery.generationMessage("databaseReloaded")) {
					t.Fatal("the server's own event append broadcast a database reload")
				}
			default:
				return
			}
		}
	})
}

func TestAcceptEventRefreshesStreamsAfterAForeignAppend(t *testing.T) {
	for _, test := range []struct {
		name    string
		foreign bool
	}{
		{name: "local event only"},
		{name: "foreign append", foreign: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			gallery := stateTestGallery(t, []json.RawMessage{
				json.RawMessage(`{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","type":"image","files":[]}`),
			})
			event := events.Event{
				Type: "userAction", ID: "first", TargetIDs: []string{stateEntryID},
				Actions: []events.Action{{Action: "addTag", Value: "red"}},
			}
			if accepted, err := gallery.acceptEvent(event); err != nil || !accepted {
				t.Fatalf("first event accepted = %v, error = %v", accepted, err)
			}
			listener := make(chan []byte, 8)
			remove := gallery.streams.add(listener)
			defer remove()
			if test.foreign {
				event.ID = "foreign"
				if accepted, err := events.AcceptOne(gallery.EventsFile, event); err != nil || !accepted {
					t.Fatalf("foreign event accepted = %v, error = %v", accepted, err)
				}
			}
			event.ID = "posted"
			if accepted, err := gallery.acceptEvent(event); err != nil || !accepted {
				t.Fatalf("posted event accepted = %v, error = %v", accepted, err)
			}
			select {
			case message := <-listener:
				var received events.Event
				if err := json.Unmarshal(message, &received); err != nil {
					t.Fatal(err)
				}
				if received.Type != "userAction" || received.ID != "posted" {
					t.Fatalf("first stream message = %s, want posted event", message)
				}
			default:
				t.Fatal("stream did not receive the accepted event")
			}
			if test.foreign {
				select {
				case message := <-listener:
					if string(message) != string(gallery.generationMessage("databaseReloaded")) {
						t.Fatalf("second stream message = %s, want databaseReloaded", message)
					}
				default:
					t.Fatal("foreign append did not broadcast databaseReloaded")
				}
			}
			select {
			case message := <-listener:
				t.Fatalf("unexpected stream message: %s", message)
			default:
			}
		})
	}
}
