---
status: shipped
---

# Zip export

A zip export streams one query result as a password-protected zip of downloadable originals under the requester's filter.

## Problem

The viewer downloads one original at a time from a downloadable source
(`go/cmd/reveries/sources.go:11-72`). The owner wants an album as one download,
including for the read-only user of an [album link](1-share-links.md).
The user's filter already gates file access (`go/cmd/reveries/sources.go:38-55`).

## Approach

Build the zip on request and write it while it streams, without keeping an
archive on disk. Use stored members without compression, because JPEG, HEIC
and MP4 do not shrink. Every member is an original the requester can download
individually; the zip grants no additional access.

## Route and members

`POST /api/zip` takes the form fields `password` and `q`, or `password` and one
`id` per selected photo, and sits inside the gate. Any signed-in user can use them, including a share user.
The complete query result runs through the requester's filter.

For each result entry, in query order, include each `files` item whose `index`
names a downloadable source. Each member is `<index>/<filename>`, stored
without compression, with its original bytes and modification time. The
characters `<>:"|?*\` become `_`, and a folder name loses its trailing dots and
spaces, because Windows refuses them. Names are UTF-8.

A missing original is left out and named in `Missing photos.txt` inside the
archive. No members returns 404 with "No downloadable photos"; every original
missing returns 500.

The response is named after the list title, or `photos.zip` for a selection. It
carries `Content-Length` below 4 GiB, so the browser shows progress. Above, the
archive is Zip64 and streams without a length. A read error aborts the
connection, so the browser reports a failed download.

## Password

Every archive is encrypted, so no open copy of the photos stays on a disk. The
route refuses a password shorter than 7 characters with 400. It reads the
password from the form only, because an address ends up in logs and history.

The Download panel makes the password: three syllables, one of `-+!?` and two
digits, such as `tokavi-47`. It leaves out l, y, z, 0 and 1, which people mix up.
Each opening of the panel makes a new password, and the gallery stores none.
A person who loses it downloads again.

The cipher is the classic ZIP encryption. AES is stronger, but fewer built-in
unzip tools open it. The classic cipher stops a person who finds the file, not
an expert. Microsoft names 7-Zip for encrypted archives on Windows 11 24H2, so
the panel names it too. Opening the archive in the Windows file explorer is not
tested. File names stay readable.

## Browser

Actions offers Download as ZIP on a photo list or search with results when a
source is downloadable. The selection bar offers Download for the selected
photos. Both open the Download panel, which shows the password with Copy
password and Download. Home, category pages, the map and the viewer do not offer it.

## Acceptance

1. A filtered user gets exactly the visible downloadable originals, in query
   order, with matching bytes.
2. An archive with Czech names, a name with `:` and a folder ending in dots
   passes `unzip -t`, `7z t` and Python's `zipfile` with its password, below and
   above 4 GiB, and none of them opens it without the password.
3. Sources are downloadable by default. With `downloadable: false` neither control shows.
