# Reveries user and operator flows

User tasks below are target contracts, not deployment claims. Operator flows
retain their existing CLI/server boundary.

## User flows

Browse. From [Home](SCREENS.md#screens), choose a category, scroll to a year
and pick a group card. Open a photo in the group's grid. All photos or the phone's Photos
tab opens `/photos?q=` directly. On this day opens photos from today's date in an earlier
year. People groups faces automatically. Trips uses journey tags.
Years shows an All of <year> card in each year beside its folders and tags. Places groups
photos by the city of their GPS position. A group's count is the exact number of its
items, videos included. A city or trip card in a year opens that year's photos only, a
folder leaves out its child folders, and a photo in two groups counts once in its category.

Stories. Choose Stories on Home. Each lane is one trip, event folder or month, oldest first; swipe along it and
open a picture. Step through the story; after its last photo the end card offers the
next story and related ones. Back returns to the last photo, and again to the lanes, on
the picture of the photo seen last, or, where the row does not show that photo, on the
picture you opened. To see a search as stories, choose Stories on its
results or on a filtered list. The lanes and the viewer keep to the matches; the button
with the search and an × drops it.

Find. Open Search on Home or use the phone's Search tab. Type in the inline input or
choose a suggestion. The results appear below the input. If none match, the input
keeps your query and Edit search opens suggestions. An empty submission opens All photos.
Editing the input leaves the submitted results in place until the next search.
Plain words find names, tags, folders, places, dates and pictures, text matches first;
when pictures cannot be searched, a line says so. A failed search keeps the input, and a
reload keeps the submitted search, not an unsent draft. Clear search returns to the
categories and keeps the draft. Search on Home brings back the draft and the results.
Use Home to reach categories from results. Browser Back or viewer Escape restores the
prior query, draft and photo position. Browser Back from Home restores the photo and its query.

Sort and move through photos. Choose the Sort by icon on [Photos or search results](SCREENS.md#screens).
Pick a direction for Photo date, File name, File modified or Recently added. Recently added is the time the file arrived on the server or was last moved.
The URL keeps the order with the current filter. Automatic clears the explicit order.
On a phone, drag the right-edge slider after scrolling to reach a distant part of the list.
Tap a burst count to open its shots in the grid.

Slide: native vertical year scrolling and horizontal group scrolling settle at
discrete positions. Flings can pass intermediate stops. Viewport-step buttons
on a fine pointer reach distant groups without one-card traversal. Vertical
wheel over a rail moves years. Focus and history restoration preserve anchors,
numeric offsets and pixel deltas. No GPU or animation moves the rows.

Edit: Select photos, check loaded targets, Edit tags, Add/remove and Done. The
editor owns one count and one exit. Failed exact events remain retryable across
Home/panel changes. Browsing a group never activates selection.
Name this person on an Unnamed person list tags every loaded photo
`person/<name>`, and the group's other photos follow.

Move. An admin of a writable source opens Select photos and taps one photo of an event.
Same moment adds the loaded photos before and after it, with gaps of at most four hours.
Move lists the folders: choose one, or keep or change the proposed name and choose New
folder. The bar says "12 photos moved to Prague" and the selection is ready for the next
event. The photos appear in the folder when the import ends, with their tags and comments.
If the move is refused, the panel names the file and nothing has moved.

Download. Choose Download as ZIP in Actions, or select photos and choose Download. The
panel shows a new password: copy it, then choose Download. The computer asks for the
password when you open the ZIP. The gallery does not store it. If you lose it, download again.
If Windows cannot open the ZIP, use 7-Zip.

Hide. An admin selects the photos, chooses Edit tags and adds `hidden`. Everybody else stops
seeing them, album links and public photo links included. Remove the tag to show them again. A member can add the tag
too, but only an admin can take it off, because the photo is then gone for the member.

Delete. Choose Trash in the same list. The photos leave the gallery for everyone. An admin
finds them in Settings, Trash, and moves them to a folder to keep them. A photo there has no
Share, Edit tags, Similar, Download or new comments; move it out to download it. The server
deletes them after 180 days. The notice after the move, the Trash screen and Details say so.

Follow a user's tags. Open Settings, choose Users and tick Show tags on that user's row.
Their tags join Albums, Details and Edit tags.

Inspect. Open [Details](SCREENS.md#screens) below the photo for the date, location
and tags. Expand Technical details for dimensions, exposure, files and the photo ID.
In Settings, expand Debug and switch on Show annotations for diagnostic boxes and data.
Turning it off immediately removes them and persists the explicit off choice.
Default is off, and legacy true preferences do not grant consent. The diagnostics hold
the face and object boxes, classes, confidence, age and gender estimates and Find similar
face. The switch changes the display only, not extraction or what a user may see.

Comment. Open Details, write in Add a comment and choose Post. The newest comment
appears first with the author and date below its text. An unsent text stays with its
photo until the page reloads. If you choose Delete on your
own comment, confirm to remove it.

Share a photo. Open Share in the viewer. If you can create a public photo link, choose
how long it works, add a name if desired and choose Create link. Copy the address or
send it with the device share menu, WhatsApp, Facebook, X or Email. Anyone with a
public photo link can open that photo. Confirm Stop sharing to end it early.
The link also ends when its creator loses the photo or the account, and its name stays
with the user who made it.
If Share offers the gallery address, the recipient needs gallery access.

Find similar photos. Choose Similar in the viewer. Scroll down to another moment or
across to the photos in one moment. Open a photo, choose Open all for that group
or choose List for the flat result.

Map: choose Open map in Actions, or Show on map in a photo's Details. Pan, zoom and open a
marker or a cluster, or choose View photos to return to the same query. The map shows up
to 1,000 photos and asks you to zoom in when there are more. It loads its tiles from
OpenStreetMap.

Play: choose the Play icon in the bar, or press `p` or the remote's play key, on
Home, Photos, search results or the viewer. The slideshow plays that list on black, each photo for the
seconds the server sets, from 1 to 10, longer for a favorite or a face and
shorter for a near-duplicate of the photo before it. The bar offers Previous,
Pause or Play, Next, Home, Open, which opens the viewer in the same query, and Shortcuts. From the
viewer it starts at the viewed photo, and a category screen, a single-result viewer, an empty list or a shared page
has no Play icon, and `p` does nothing there. Browser Back or Escape leaves. To make a photo play longer, give it the tag `favorite` in
the viewer's Tag panel.

Watch on a TV: with a keyboard or remote alone, Tab to All photos or a group and
press Enter, press `p`, step with the arrow keys, pause with Space or the play
key, and leave with Escape. For Stories, walk with the arrow keys from Home to the category
strip, choose Stories with Enter, move with the arrow keys, open with Enter and step with
Right; Escape goes back. `?` lists the keys of
the current screen, and Escape closes the list.

Sign in. When address rules require credentials, choose Sign in with a passkey, choose a
configured provider, or open Sign in with a password and submit your credentials. The
password form is already visible when the gallery offers neither passkeys nor providers. After a password error, the form stays open for retry.
Privacy and Terms are available from the footer. The session lasts 30 days, and a server
restart ends it. Sign out is on the account page.

Account: Settings then Account opens `/auth/`. The user sets a name and a
picture, adds a passkey, and changes the password. In the viewer, Use as my picture opens that
page with the photo filled in. A password change needs the current password
when one is set.

Administer. Open Settings, then Admin at `/admin/`. Choose Users and Create user to
add a user with a filter. Open a user to edit access or the password, unlink a provider
or delete the user. The link above the title returns to the list. Use Access to compare
visible photos and scroll the table within its labelled region. Open Links, then a link,
to visit the photo or stop sharing.

Invite. Open Admin, choose Invites and create an invite. You can give it a name that
the recipient can type. Open the saved invite and use Email this invite to prepare a message.
The recipient opens the link. On the Join Reveries page they enter their name and choose
Create a passkey, or they sign in with a provider.
The first sign-in creates the gallery user and spends one use. The invite page shows
uses and offers Revoke invite.

Lost phone. Open the user in Admin, choose Create sign-in link and send it. The link works
once, for seven days. The person creates a new passkey or signs in with a provider, and has
the same account, access and tags. If the phone was stolen, unlink its passkey first.

A saved admin change holds on the next request. A user who is
deleted, or whose existing password, passkey or provider link changes, loses their sessions.

Share an album: an admin adds a user with the album's query as its filter,
then opens the user's page, chooses Create share link and sends the link. Opening the link signs the
recipient in and shows that album, read-only, without an account. Remove share
link ends the recipient's sessions and makes the link invalid.

Verification covers native keyboard/touch, paging beyond 1000, query/anchor
restoration, visibility, annotation opt-out and bounded memory. Focused-input and
visual-viewport browser checks name their limits; physical OS keyboard behavior
remains unverified without device access. A keyboard-only path, Home, Tab, Enter, `p`,
the arrow keys and Escape, works.

Browser tests exercise [categories, search and Debug](packages/webapp/src/browse/browse.browser.test.tsx),
[grid layout and sort history](packages/webapp/src/gallery.browser.test.tsx),
[Technical details and the phone slider](packages/webapp/src/screens.browser.test.tsx),
[moving photos](packages/webapp/src/panels/move.browser.test.tsx) and
[photo links](packages/webapp/src/panels/share.browser.test.tsx). End-to-end tests exercise
[password sign-in](tests/e2e/specs/auth.spec.js), the [Admin console](tests/e2e/specs/admin.spec.js),
[moving photos](tests/e2e/specs/move.spec.js) and [Stories](tests/e2e/specs/stories.spec.js).

## Operator flows

### Import source media

**Story:** An operator wants new files to appear with previews and metadata.

```sh
reveries run import --config reveries.config.yml
```

The command reads configured sources and runs index, extract, and database in
order. `--initial` processes progressively larger files. `--watch` keeps the
source fingerprint under observation. The server can own the same lifecycle
through `server.importSources` and `server.watchSources`. Sources:
[import command](go/cmd/reveries/cli_import.go),
[orchestrator](go/internal/pipeline/import.go), and
[server lifecycle](go/cmd/reveries/serve.go).

**Output:** The command updates indices and storage, then atomically publishes
the compressed catalogue. It applies each source journal after the database
publication succeeds.

**Check:** Inspect the command result, representative previews, expected
artifacts, and catalogue fields. A failed extraction stage returns a nonzero
result and records the failure.

### Watch source changes

**Story:** An operator wants adds, changes, and removals to reach open browsers.

1. Enable `server.importSources` and `server.watchSources`.
2. Start `reveries serve`.
3. Add, replace, or remove a source file.
4. Wait for the configured quiet period.
5. Confirm the browser receives the database reload event.

The watcher fingerprints file path, size, and modification time in sorted
order. It runs an import after the quiet delay or maximum delay. The server
file watcher loads the new database as one generation. Sources:
[source fingerprint](go/internal/pipeline/watch.go) and
[database watcher](go/cmd/reveries/reload.go).

**Failure:** The server logs a watched source import failure and keeps the import
pending for retry. A corrupt database replacement keeps the last valid
generation and makes readiness fail.

### Register and inspect a service plugin

**Story:** An operator wants optional extraction without adding its runtime to
the gallery executable.

1. Start the service on a private reachable URL.
2. Check `/plugin.json`, `/ready`, and its extraction schemas.
3. Add the base URL to `pluginManager.plugins`.
4. Run `reveries plugin list --long`.
5. Run extraction and rebuild the database.
6. Inspect artifacts, failures, and mapped fields.

Reveries fetches the descriptor and schemas from the base URL. The service
declares artifact suffixes and field paths. It never supplies executable mapper
code. Compiled Go extensions register in process and follow deterministic
dependency order. Sources: [service loader](go/internal/plugins/service.go),
[compiled extensions](go/internal/plugins/compiled.go), and
[catalog command](go/cmd/reveries/cli_plugin.go).

**Success:** The registry reports the service ready. Extraction writes valid
artifacts and database mapping writes the declared fields.

**Failure:** Registration and live readiness are distinct. Cached descriptors
can keep metadata available while readiness is false. Extraction fails when a
required service cannot run.

### Add semantic artifacts

**Story:** An operator wants semantic search over an existing library.

Set `extractor.apiServer.url` to the inference service and run
`reveries run import`; it adds the missing vectors. Preserve legacy
`similarity-embeddings.json` and face descriptors.

**Success:** Entries contain valid `semanticEmbedding` objects. Search-route bare
text and database-route explicit `semantic:` queries use compatible vectors.

**Failure:** Artifact counts do not prove ranking quality. `/ready` proves that
the service loaded its models. It does not prove that the catalogue contains
their output. A checkpoint change changes the native SigLIP version identity.

### Use MCP

**Story:** An agent wants to search and organize the gallery through the
server's normal access boundary.

1. Connect a Streamable HTTP MCP client to `/mcp`.
2. Supply Basic credentials when the gallery requires them.
3. List the four tools: `search`, `get_entry`, `tag`, and `plugins`.
4. Search or inspect entries.
5. Use `tag` for durable changes.

MCP calls the in-process REST routes. The same prefix, credentials, query
filters, validation, event log, and SSE publication therefore apply. Entry
results remove embedding arrays and face descriptor arrays. Source:
[MCP handler](go/cmd/reveries/mcp.go).

**Success:** The REST and browser views show accepted MCP mutations.

**Failure:** Tool errors return an MCP error result. Invalid full IDs,
actions, or gallery responses do not mutate state.

### Export or remove derived data

**Story:** An operator wants XMP sidecars or less storage.

`reveries export meta` writes sidecars and supports `--dry-run`.
`reveries storage purge --dry-run` reports orphaned storage.
Sources: [metadata export](go/internal/export/meta.go) and
[storage purge](go/internal/storage/purge_orphan_files.go).

Purging storage does not delete the source media. Review dry-run
output and backups before a destructive run.

### Recover from a failed write or stale gallery

| Symptom | Cause to check | Recovery check |
| --- | --- | --- |
| New files do not appear | Import is disabled, watcher failed, or source is offline | Run import, inspect logs, and compare entry IDs |
| `/ready` returns 503 | Database or event reload failed | Repair the named file and wait for reload |
| A tag chip shows Retry | The event request failed | Read the alert, check the event API, and retry |
| Another browser misses an edit | SSE disconnected or mutation failed | Check the stream, event log, and fresh API entry |
| Semantic search errors | Missing URL, unavailable models, or invalid response | Check the embeddings service `/ready` and entry vectors |
| Semantic search returns nothing | Missing, incompatible, or below-threshold vectors | Inspect artifacts and `semanticEmbedding` identity |
| An API returns HTML | A proxy or prefix sent the request to the browser route | Check the base URL, prefix, content type, and route |
| The gallery looks incomplete | Active query, user filter, failed page refresh, or partial import | Compare the raw API, logs, filters, and site data |

Back up the event file before repair. Event acceptance uses a file lock and
atomic replacements where a rewrite is required. Do not edit a live event file
without controlling its writer.

### Verify a release candidate

Use the [source contract table](ARCHITECTURE.md#source-contracts-and-recorded-evidence).
Root targets cover Go, Python, React, mounted components, and three disposable
whole flows. Real model and image gates need more memory and time.

Required checks cover Go packages under the race detector, model-free Python
tests, mounted component tests, and disposable whole flows. Real-model gates
use 176 licensed photos and require complete artifacts, compatible model
identity, and retrieval quality. `make image-test` verifies runtime behavior,
memory limits, and clean shutdown. `make smoke` checks the deployed gallery
without changing its data. RV169 in [BUGS.md](BUGS.md) records the remaining
latency gap.
