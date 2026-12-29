# Using and running Reveries

## User flows

### Browse

The gallery opens on [Photos](SCREENS.md#screens) with every photo you may see.
Open Browse to choose a category, scroll to a year and open
a card. People is one grid of faces over all years. Back in the bar, or
Escape, returns to the card you came from. Choose Photos to return to all your photos.

Years puts All of that year beside its folders and tags. A folder includes
its child folders. Places uses the city at the photo's GPS position. Trips
uses journey tags, including ones the gallery derives. A city or trip card
in a year opens just that year's photos. Counts include videos. A photo
in two groups counts once in the category total.

Choose Stories for a trip, event folder or month. Swipe along a row, open
a picture and step through the story. After the last photo, choose the next
story or a related one. Back returns to the last photo. Back again returns
to that picture in its row, or to the picture you opened if the last photo
isn't in the row. Choose Show as stories in Actions on a filtered list to follow just the matches.

### Find and sort

Open Search from the top bar or phone tabs. Type [a query](QUERIES.md)
or choose a suggestion. Plain words find names, tags, folders, places,
dates and pictures. Text matches come first. Submit an empty field for
All photos. A failed search leaves the input in place.

While you edit, the results below still belong to the last search. Clear
search returns to suggestions. Reopen Search to resume the draft and
results. Back restores your earlier search and position.

Use Sort by to pick a direction for Photo date, File name, File modified
or Date added. Date added uses the file's status change time, which can
reflect a move. Copy the URL to keep the order and filter. Automatic
clears the order. Custom order means the query sorts by another key.

Sort by waits for results from the current query. It replaces only the
final ordering clause and starts at the top. Removing the last clause of
an otherwise empty search opens All photos. The viewer and slideshow keep
the new order. To jump ahead, scroll a little and drag the thumb of the
slider at the right edge. With a mouse its bar is always there: drag it or
click its track.

Choose Similar in the viewer to look through other moments. Scroll down
between moments and across within one. For nearby photos choose Show on map
in Details or in Actions. Pan, zoom and open a cluster or marker.
The map uses OpenStreetMap tiles and shows up to 1,000 photos. Zoom in
when it asks. Show photos returns to the list.

### Play on a TV

On Photos or Browse, Tab to a photo or group and press Enter. Press `p` or the
remote's play key wherever Play appears. From a list the slideshow starts
with that list. From the viewer it starts at the current photo. Category
screens, empty lists, single-result viewers and public photo pages lack Play.

Use Left and Right to step. The play key pauses and resumes. So does Space,
unless a button or link has focus. Open takes you to the viewer in the same list.
Back or Escape leaves. To give a photo more time, add `favorite` in Edit
tags. For Stories, use arrows and Enter to open a story and Right to advance.
Press `?` for [other keys](SCREENS.md#settings-and-shortcuts).

### Tag, name and comment

Choose Select photos, mark the photos you want, open Edit tags and add or
remove tags. Choose Done to leave. Check the [target count and save status](SCREENS.md#selection-and-tag-editing)
before leaving the page. In Settings, choose Users and tick Show tags to
see someone's tags in Albums, Details and Edit tags.

The title of a person's list names them: Name this person adds `person/<name>`
to all their photos, and a tap on a name changes it on all of them. Other
photos of their face group inherit the name.
See [how names and merges work](ARCHITECTURE.md#names-and-merges).

Choose Comment under the photo, write in Add a comment and choose Post. The newest comment
appears first. An unsent draft stays with its photo until reload. To remove
your own comment, choose Delete and confirm.

To inspect detections, open Settings, expand Advanced and turn on Show
found faces and objects. Look for face and object boxes, classes, confidence, available
age and gender estimates and Open this person or Find photos with this face. This changes only the
display. It leaves extraction and permissions alone.

### Move, hide or delete

Admins can move originals on writable sources. Select a photo from an
event. Select event extends the selection both ways through loaded photos
as long as each gap is at most four hours.

Choose Move or delete and pick a folder with photos, or edit the suggested earliest
date and choose New folder. The bar confirms the count and destination.
You can select the next event immediately. A refusal keeps the selection
and explains the problem. See [which files move together](ARCHITECTURE.md#move-renames-originals-inside-one-source).

To hide photos from everyone except admins, add `hidden` in Edit tags.
This also hides them from album and public photo links. A member can add
the tag but loses sight of the photo. Ask an admin to remove it.

To delete photos, choose Move or delete, then Trash. Check the deletion date in
Details. After 180 days the server deletes them for good. To keep them or
download them, open Settings, choose Trash, select them and choose Put back to
return them to their original folders, or Move to pick another folder, before that date.

### Download originals

Choose Download as ZIP in Actions for the list, or Download for a selection.
Copy the password before downloading. Enter it when opening the ZIP. If
Windows cannot open it, try 7-Zip. The gallery forgets the password. If you
lose it, download again. See [encryption and missing files](ARCHITECTURE.md#album-downloads-stream-originals-under-the-users-filter).

### Share a photo

Open Share in the viewer and choose Create link. Anyone with this link can
see the photo, subject to [the creator's
access](ARCHITECTURE.md#public-photo-links). It works until you stop it. Copy
link, Share with an app where the device has it, WhatsApp, Facebook, X or Email
send it.

For an end, tap 1 year, 30 days or 7 days; For ever takes it away again. For an
address of your own, type over its last part and press Enter. Letters are added
after the name so that nobody can guess it, and the address you sent before
stops working. Confirm Stop sharing to end the link. Without a signed-in
account, Share offers the gallery address instead. The recipient needs access
to the gallery.

### Sign in and account

Choose a passkey, a provider or Sign in with a password. Sessions last
30 days at most and end on server restart. In Settings, open Account to
sign out, set a name or picture, add a passkey or change your password.
Enter your current password if you have one. Use as my picture in Details
opens Account with that photo selected.

### Manage access

Open Settings, then Admin. In Users choose Create user and either tick All
photos or enter a filter.
Open a user to edit access, set a password, unlink a provider or delete
the account. Changes apply on the next request. See [which changes end
sessions](ARCHITECTURE.md#users-live-in-one-file-the-server-owns).
Use Access to compare visible photos. Under Links you can open a shared
photo or stop sharing it.

**Invite a new member.** On a folder, album, tag, place, trip, year or named
person list, choose Invite people to these photos in Actions to open the form
with the filter filled in. Or open Invites and choose Create invite, then either
tick All photos or enter a filter. The form shows the
address of the invite. Its last part is random. You can type a name such as
`summer-2026` there, and letters follow it. Choose 7 days, 30 days, 1 year or
For ever. The invite is for one person unless you open For
more than one person. Copy the full address or choose Email this link. The
message includes the sign-in options and the end. The recipient enters
a name and creates a passkey or chooses a provider, then lands on the photos.
Check uses on the invite page. Stop link stops further joins.

**Give a member more photos.** Create an invite with the new album and send it.
A member who is signed in opens it and chooses Add to my account. Others choose
I have an account. Sign in and add this invite. They keep what they saw before,
and the new photos open at once (or Photos for an all-photos invite). To take access away, edit the
user and revoke an invite that still works.

**Replace a lost phone.** If someone stole it, unlink its passkey first. Open the user
and choose Create sign-in link. Send it to the account holder. They can add
a passkey or sign in with a provider and land on their photos, keeping their account, access and tags.
See [link lifetimes](ARCHITECTURE.md#invites-and-sign-in-links).

**Share an album.** Create a non-admin user with the album query as its
filter. Choose Create share link on that user's page and send the link.
Guests can view the album without registering. An unfiltered member who
opens it keeps their session. Remove share link invalidates the link and
ends its guest sessions.

## Operator flows

### Import source media

Run this once to update the catalogue and previews from configured sources.

```sh
reveries run import --config reveries.config.yml
```

Read the counts and exit status. Check a few previews, extraction files and
catalogue fields. See the [pipeline](ARCHITECTURE.md#native-data-pipeline)
for publication order, source journals and damaged files.

### Watch source changes

Enable `server.importSources` and `server.watchSources`. Start `reveries serve`,
then add, replace or remove a source file. After the [watcher](go/internal/pipeline/watch.go)
sees a quiet period and import finishes, check the browser for the database
reload event. If the replacement is corrupt, the [server](go/cmd/reveries/reload.go)
keeps the last good catalogue and fails readiness.

### Register and inspect a service plugin

Start the service at a private URL the server can reach. Check `/plugin.json`,
`/ready` and the extraction schemas. Put the base URL in `pluginManager.plugins`.
Run `reveries plugin list --long` and check live readiness. A cached
[descriptor](ARCHITECTURE.md#extension-model) can survive an outage.

Run `reveries run import`. Compare the files, failures and database fields
with the service's declarations.

### Add semantic artifacts

Set `extractor.apiServer.url` to the embeddings service and run
`reveries run import` to fill gaps. Keep `similarity-embeddings.json` and face
descriptors. Check `semanticEmbedding` in the catalogue. A different checkpoint
changes the version. Test plain words in search and `semantic:` in a database
query. Model readiness alone says nothing about coverage or [ranking quality](inference-api/README.md).

### Use MCP

Connect a Streamable HTTP client to `/mcp` under the gallery prefix. Supply
Basic credentials when required. List the [four tools](ARCHITECTURE.md#in-process-mcp).
Search, inspect a full ID and add a tag. Check the change through REST and
in the browser. Inspect the tool result for errors before retrying.

### Export or remove derived data

Use `reveries export meta --dry-run` to preview [XMP writes](go/internal/export/meta.go).
Add `--changes-after` with an RFC 3339 time to restrict events.
`reveries storage purge --dry-run` reports [orphaned files](go/internal/storage/purge_orphan_files.go).
Purge leaves source media alone. Review the output and backups before
removing `--dry-run`.

### Recover from a failed write or stale gallery

- **Missing photos.** Check the query and the user's filter, reload the page,
  and compare with what the API returns. Check the source mount and watcher
  logs. Run import and compare entry IDs.
- **Gallery `/ready` returns 503.** Inspect the database and event reload
  errors. Repair the named file and wait for reload.
- **Retry on a tag.** Read the alert and check the event API. If another
  browser missed the edit, compare the event log, SSE stream and fresh entry.
  Stop or control the writer and back up the event file before repair.
- **Semantic search fails.** Check the embeddings URL, `/ready` and response.
  For empty results check missing vectors, model identity and score thresholds.
- **API returns HTML.** Check the proxy, prefix, route and content type.
  The request may have reached the browser page.

### Browser checks

Browser tests exercise [categories, search and Advanced](packages/webapp/src/browse/browse.browser.test.tsx),
[grid layout and sort history](packages/webapp/src/gallery.browser.test.tsx),
[Technical details and the quick slider](packages/webapp/src/screens.browser.test.tsx),
[moving photos](packages/webapp/src/panels/move.browser.test.tsx) and
[photo links](packages/webapp/src/panels/share.browser.test.tsx). End-to-end tests exercise
[password sign-in](tests/e2e/specs/auth.spec.js), the [Admin console](tests/e2e/specs/admin.spec.js),
[moving photos](tests/e2e/specs/move.spec.js) and [Stories](tests/e2e/specs/stories.spec.js).

### Verify a release candidate

Follow the [release checks](ARCHITECTURE.md#source-contracts-and-recorded-evidence).
Run model and image checks separately. `make smoke` checks a deployment
without changing its data. See RV169 in [BUGS.md](BUGS.md) for the latency gap.
