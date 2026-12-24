---
status: partial
---

# Comments

A comment is a line of text a signed-in user writes under one photo, shown
with the author's name and the time to everyone whose filter shows that
photo, typed or dictated through a local Whisper model.

## Problem

The owner, 2026-10-17: "we'd want to have the ability to see and write
comments, ideally dictate a comment through Whisper, not through AI
necessarily, just through Whisper. Later perhaps some local trivial model."

Three mechanisms carry most of it. User changes are events in the events
file: the write boundary accepts `addTag` and `removeTag`
(`go/internal/events/accept.go:41-48`), the projection ignores an action it
does not know (`go/internal/events/apply.go:50-80`) and a stored line with an
unknown action survives read and append byte for byte
(`go/internal/events/history_test.go:12-45`). Details shows a
photo's description and its tags (`packages/webapp/src/single/Details.tsx:40`,
`packages/webapp/src/single/Details.tsx:45`) and the Tag panel writes events
(`packages/webapp/src/panels/TagPanel.tsx:16-22`). Model work sits behind
HTTP in one Python app that mounts sub-apps (`inference-api/main.py`), and the
server already forwards one browser request to a model service
(`go/internal/server/text_embed.go:59`, `go/cmd/reveries/routes.go`).

Nothing holds a comment, and nothing hears: a search of `go/`,
`packages/webapp/src` and `inference-api/*.py` for `comment`, `whisper`,
`speech`, `getUserMedia` and `MediaRecorder` finds no code at 12ab8904a4cd5cf9936ecfe733f6f2df26533bde.

## Approach

Four decisions.

**A comment is an event.** One `userAction` event with one target, one
action `comment` whose value is the text, and a `user` field the server
fills from the verified request (`go/internal/server/auth.go:222`). The
events file is the one durable record of user changes: one lock, one
idempotent append with conflict detection
(`go/internal/events/accept.go:104-164`), one reprojection and one SSE
publish per accepted event (`go/cmd/reveries/state.go:85-103`), and the
visibility rule on `POST /api/events`
([ARCHITECTURE.md](../../ARCHITECTURE.md#the-users-filter-is-the-permission-on-every-route))
covers comments with no second gate. A second file in the shape of `shares.jsonl`
([spec 2/1](1-share-links.md)) would need its own lock, reader, projection
and publish. A HomeGallery reader loses nothing: its events package parses
every line whole and applies only `addTag` and `removeTag`, marking the
event applied, the same as `go/internal/events/apply.go:3-43`; the Reveries
`export meta` reads tags through that projection
(`go/internal/export/meta.go:176`) and writes the comments to
`dc:description`. The one caveat is
the `user` field: it is the first key outside HomeGallery's event shape, so
the Go event type carries it on write and roundtrip, and only comment
events have it. A tag event keeps its bytes. A comment is removed by the
author with `removeComment` whose value is the comment's event id, because
an append-only log cannot forget and a dictated sentence saved by mistake
needs a way back; the file keeps both lines.

**The filter is the audience.** A user reads the comments of a photo their
filter shows and writes on a photo their filter shows, the rule tags follow.
The author is the request's username; a request without one, a whitelisted
address or a gallery without users, writes a comment with no `user`. The
gate names a user only after a session or the Basic credentials verify them,
so the author is never an unchecked name. A share link shows no
comments: the entry route under `/share/{token}/` omits them and the share
surface has editing disabled (`go/internal/server/social_meta_tags.go:154-170`).
A remark meant for the family is not part of a photo handed to a link, and a
named recipient of a share is a gallery user who reads comments through
their own filter.

**Comments live in Details.** Details, the column under the viewer photo, is
the one place a photo's text already is, so a comment is one key (`i`) or one
tool away. The entry route carries the comments the way it carries
`tagQueries` (`go/cmd/reveries/entry.go`); Details lists them
under the description and, when `editable`
(`packages/webapp/src/AppContext.tsx:201`), ends with a text field, Save and
Dictate. Save posts one event through `pushEvent`
(`packages/webapp/src/api/api.ts:31`) and waits: a failure keeps the text and
shows the error under the field. The pending-chip queue of
`packages/webapp/src/panels/useTagWrites.ts` is for tag edits sent across
many photos from a list; a comment is one form the person is looking at. A
separate Comments panel would add a panel id, a menu entry and a label for
the same slot.

**Dictation is a third inference sub-app, reached through the gallery.**
Python owns the models (ARCHITECTURE.md, Model work stays behind HTTP), so
Whisper joins `inference-api` as the `speech` sub-app at `/speech`, beside
`embeddings` and `vision`. It is off unless `INFERENCE_APPS` lists it; the
default is `embeddings,vision`. The gallery is configured with its base URL
alone, `server.speech.url` (`http://127.0.0.1:49180/speech`), as the embeddings
service is with `extractor.apiServer.url`. The browser never reaches the service: it posts the
recording to `POST /api/speech` inside the gate, and the server forwards it
with the proxy of `go/internal/server/text_embed.go:96`. The service is not
a plugin: it declares no extraction capability, so the gallery never fetches
its `/plugin.json`, and the audio is transcribed and dropped, never stored.
The model is `openai/whisper-small`, multilingual, 244 M parameters, pinned
by revision like the other weights (`inference-api/config.py`,
`inference-api/download_models.py`). The openai/whisper README's table gives
`small` ~2 GB of GPU memory and ~4x the speed of `large` on an A100, `base`
74 M at ~1 GB and ~7x, `medium` 769 M at ~5 GB and ~2x; in float32 the
`small` weights are 244 M × 4 bytes ≈ 0.98 GB. The one inference process is
limited to 3 GiB, and the real-model pipeline gate measures a 2.53 GiB peak
with `embeddings` and `vision`, so `small` does not fit beside them (an
inference from that sum, unverified). Enabling `speech` raises `mem_limit`
above 3g; the new value is unverified, and the image test's memory reading
with `speech` enabled is the gate. `medium` does not fit either. CPU memory
and CPU speed are unverified below. No model touches the text after Whisper: the person edits it in the
field before Save. The owner's "local trivial model" is deferred.

## The event (proposed)

A comment line in the events file:

```json
{"type":"userAction","id":"4c1a0a1e-9f3d-4b55-8a0e-7d2f1c3b9a10","date":"2026-10-17T18:04:11.000Z","targetIds":["0123456789abcdef0123456789abcdef01234567"],"actions":[{"action":"comment","value":"Grandpa's seventieth, the cake he baked himself."}],"user":"ana"}
```

| Rule | Behavior |
| --- | --- |
| `comment` | Exactly one target and one action; the value, trimmed, is 1 to 2,000 characters; `date` is set by the server when the body has none, UTC ISO 8601 with milliseconds, the form `get_created` writes (`inference-api/routes.py:80`); `user` is set by the server from the request and overwrites any value in the body; `user` is absent when the request has no username |
| `removeComment` | Exactly one target and one action; the value is the id of a `comment` event on that target; accepted only when the request's username equals that event's `user`, else 403; an unknown id is 404 |
| Mixed actions | An event with a comment action and any other action is 400 |
| Idempotent retry | `sameEvent` (`go/internal/events/accept.go:171`) compares `user` with the other fields |
| Wire order | `type`, `id`, `date`, `targetIds`, `actions`, `user`; tag events are byte for byte what they are |

The projection lives in `newGeneration` (`go/cmd/reveries/generation.go:27`),
which already receives the events: per entry an ordered list of comments,
oldest first, each `removeComment` dropping its id. `events.Taggable` and
`events.Apply` do not change, so HomeGallery tools see tags only; `export meta`
reads comments through `events.Comments`.

## Routes (proposed)

| Request | Behavior |
| --- | --- |
| `POST /api/events` | Accepts `comment` and `removeComment` under the table above; the route refuses a target the filter hides with 403 |
| `GET /api/entry/{id}` | Carries `comments`: `[{"id":"<event id>","user":"ana","date":"<date>","text":"<text>","own":true}]`, oldest first; `user` absent when the event has none; `own` is whether the request's username wrote it. Under `/share/{token}/` the field is absent |
| `POST /api/speech` | Body `audio/*`, at most 2 MiB; forwarded to `server.speech.url` + `/transcribe` with the same content type; the answer is passed through. No `server.speech.url` is 503 `speech_unconfigured`; an unreachable or late service is 502, as `/text-embed` answers |
| `server.speech.url`, `server.speech.timeout` | The service base URL and the forward timeout, default 60 seconds; both in `schema/server.schema.json` |

Without `server.speech.url` the server appends `dictate` to
`pages.mediaView.disabled` in the injected state
(`appendDisabled`, `go/internal/server/social_meta_tags.go:172`), and the
Dictate button is absent. The flag joins `MediaViewDisableFlags`
(`packages/webapp/webapp.schema.json:85-96`).

MCP reads comments for free: `get_entry` calls the entry route
(ARCHITECTURE.md, In-process MCP). Writing one through MCP is deferred.

## Browser (proposed)

In Details, after the description (`packages/webapp/src/single/Details.tsx:40`):
a Comments section, one line per comment with the author, the date in the
configured format and the text, a × on a comment whose `own` is true; absent
when there are none. When `editable` and not `route.shared`: a text field, Save
and, unless `disabled('dictate')`, Dictate. The event type of
`packages/webapp/src/api/models.ts:71` widens to the two actions.

Dictate asks for the microphone (`getUserMedia`, which browsers allow on
HTTPS and localhost only), records with `MediaRecorder`, reads Stop with the
elapsed seconds while recording, stops itself at 60 seconds, posts the
recording to `/api/speech` with the recorder's own MIME type and appends the
returned text to the field. The person edits and presses Save; nothing is
saved by the recorder. A denied microphone, a 503 or a 502 shows as an alert
under the field, the way the Tag panel shows a failed write
(`packages/webapp/src/panels/TagPanel.tsx:50`).

A new comment reaches
every open browser the way a tag does: the accepted event goes out on SSE,
the webapp refreshes on `userAction` (`packages/webapp/src/api/api.ts:41-49`)
and the viewer refetches the entry.

The bundle stands at 446,393 of 450,000 bytes
(`specs/2/5-server-owned-search.md:135`). The section, the recorder and the
API call are about 2 KB minified, unverified until built; the size check
(`scripts/webapp-size.sh:14-16`) is the gate.

## The speech sub-app (proposed)

| Item | Behavior |
| --- | --- |
| `speech` sub-app | A `"speech": SPEECH_SERVICE` entry in `SERVICES`, so `build_app` mounts it at `/speech` when `INFERENCE_APPS` lists it; `Adapter.SPEECH` and `SPEECH_SERVICE` with no capabilities in `inference-api/services.py:27-96` |
| A new `speech.py` in `inference-api/` | `Speech.load(settings)` builds the transformers automatic-speech-recognition pipeline from the `speech` directory under `MODEL_DIR`, one lock, `model_name = "whisper"`, `version = "<model>@<revision>"`; `transcribe(audio, language)` |
| `POST /speech/transcribe` | Content type `audio/*`, else 415; body at most `MAX_BYTES` (`inference-api/config.py:56`), else 413; answers `{"model","version","created","language","text"}`; on the other sub-apps, for example `/embeddings/transcribe`, 503 `capability_not_served` through `require_adapter` (`inference-api/routes.py:70`) |
| `SPEECH_MODEL`, `SPEECH_REVISION`, `SPEECH_LANGUAGE` | `openai/whisper-small`, its pinned revision, and the language code the model is told; empty means the model detects it |
| `ffmpeg` | Joins the runtime apt line (`inference-api/Dockerfile:27`): the pipeline decodes a browser recording, WebM/Opus or MP4/AAC, with the `ffmpeg` binary |
| `docker-compose.yml` and the Ansible role | The one `inference` service on port 49180 keeps its default apps. A deployment that wants dictation adds `speech` to `INFERENCE_APPS` (`reveries_inference_apps` in the role) and raises `mem_limit` above 3g (`reveries_inference_memory`); the value is unverified. A gallery without `server.speech.url` never calls `/speech` |
| Image test | `run_inference` (`scripts/image-test.sh:148-196`) with `INFERENCE_APPS=embeddings,vision,speech` and the raised memory limit, and one clip in `inference-api/tests/integration/test_image.py`; the `memory.peak` reading is the evidence for the raised limit |

Tests: `inference-api/tests/test_api.py` gains a fake speech adapter and the
415, 413, 503 and 200 cases; a new `test_speech.py` under
`inference-api/tests/models/` runs the real weights over two committed clips,
one Czech and one English,
at most five seconds each, 16 kHz mono WAV, and asserts the words they
contain; `make test-models` runs it in sequence with the other model gates.

## Decisions

| Decision | Why | Test |
| --- | --- | --- |
| A comment is an event with one target | One durable store, one lock, one SSE publish, one filter rule | `go/internal/events/accept_test.go`: a comment with two targets, an empty text or a mixed action list is rejected |
| The server sets `user` and `date` | The author is the verified request, never the body | `go/cmd/reveries/events_test.go`: a body with `"user":"owner"` is stored with the request's name; the line matches the wire order |
| `removeComment` by the author only | The log cannot forget; a mistaken save needs a way back | `go/cmd/reveries/events_test.go`: another user is 403, the author's removal drops the comment from the entry route |
| Comments never enter `events.Taggable`; `export meta` and the server write them to `dc:description` | HomeGallery tools keep their behavior; the photo's sidecar carries its comments as one line each, oldest first, `<user> <YYYY-MM-DD>: <text>`, and no element when none are live; the server writes the sidecar of each target after it accepts an event, over an unindexed or changed one, and logs a failed write | `go/internal/events/history_test.go`: a comment event changes no tag and is marked applied; `go/internal/export/meta_test.go`: the description lines, no element without comments |
| The entry route carries `comments` | The viewer already fetches the entry; the search item stays thin | `go/cmd/reveries/http_routes_test.go`: oldest first, `own` per request user, absent under the share prefix |
| Details shows and writes | One column, one key, no new panel | `packages/webapp/src/gallery.browser.test.tsx`: Save posts one event with the text; a failure keeps the text |
| Dictate fills the field, never saves | The owner edits before saving; the recorder is a typing aid | same test: a transcript lands in the field and no event is sent |
| `POST /api/speech` forwards through the gate | The service has no auth of its own and stays on a private address | `go/cmd/reveries/text_embed_test.go` shape: 503 without a URL, 502 on an unreachable service, the body and content type pass through |
| `speech` is a sub-app, not a plugin | It serves the browser, not extraction; `/speech/plugin.json` has nothing to declare | `inference-api/tests/test_api.py`: `/transcribe` on the embeddings sub-app is 503 `capability_not_served` |

## Deferred

- Editing a comment: a removal and a new comment.
- An admin removing another user's comment; replies and threads; mentions;
  notifications.
- A `comment:` query key, and comments in bare-text search.
- Comments on the slide of the slideshow.
- An MCP `comment` tool; a comment on a selection of many photos.
- The "local trivial model" that cleans dictated text, and any GPU.
- The browser's Web Speech API: Chrome sends the audio to Google; the owner
  asked for Whisper.

## Cost at library size

A comment line is about 200 bytes plus the text. The events file is read
whole at startup and after every accepted event, as now; the projection adds
one pass over comment events per generation. A recording is at most 2 MiB
in flight and nothing at rest. The `speech` sub-app holds its weights for as
long as it is mounted.

## What changes for an existing deployment

Nothing without `server.speech.url`: comments work typed, the Dictate
button is absent. A deployment that wants dictation adds `speech` to
`INFERENCE_APPS`, raises the memory limit, and sets the URL. HomeGallery tools reading the same events
file apply its tags and skip the comment lines.

## Acceptance

1. A signed-in user whose filter shows a photo saves a comment; the entry
   route returns it with the request's username and a server date; a second
   browser on the same photo shows it without a reload; the events file line
   is byte for byte the documented shape.
2. A body carrying `"user"` is stored with the request's username; a comment
   on a hidden entry is 403; two targets, a mixed action list, an empty text
   or 2,001 characters are 400.
3. The author's `removeComment` drops the comment from the entry route and
   `/api/entry/{id}` shows `own` only to the author; another user's is 403;
   the file keeps both lines; `export meta` writes the live comments to
   `dc:description`.
4. With the `speech` sub-app mounted and configured, a recording posted to
   `/api/speech` returns text that lands in the field unsaved; without
   `server.speech.url` the button is absent and the route is 503; with the
   service down the route is 502 and the alert shows it.
5. In `make image-test` with `speech` enabled the container stays under its
   raised memory limit and transcribes the Czech and the English clip with
   their expected words; the other two sub-apps answer 503 on `/transcribe`;
   `make test` passes with the fake adapter.
6. Under `/share/{token}/` the entry route carries no `comments` and the
   page shows no comment and no field.
7. The size check of spec 2/5 passes.

## Unverified

- Resident memory of `openai/whisper-small` in float32 under torch 2.8 CPU
  and transformers 4.55 beside `embeddings` and `vision`; the weights alone
  are about 0.98 GB, and `embeddings` plus `vision` peak at 2.53 GiB. Probe:
  the `memory.peak` reading of `scripts/image-test.sh:176-187` with `speech`
  enabled. If it
  fails, `SPEECH_MODEL=openai/whisper-base` is the configured fallback.
- Transcription time of a 30 second clip with `OMP_NUM_THREADS=2`
  (`inference-api/Dockerfile:46`) on the owner's host. Probe: the duration
  the model test prints.
- Czech accuracy of `small` on short dictation. Probe: the Czech clip.
- The size `ffmpeg` adds to the inference image. Probe: `docker image
  inspect` before and after.
- The recorder's MIME type per browser, and that `ffmpeg` decodes each.
  Probe: the Playwright flow on Chromium and WebKit.
- The bundle growth of about 2 KB. Probe: the size check after the build.

## Code pointers

- `go/internal/events/events.go` — `Event`: the `user` field.
- `go/internal/events/json.go` — the wire shape and the raw roundtrip the
  field joins.
- `go/internal/events/accept.go` — `Validate` and `sameEvent`: the two
  actions and their rules.
- `go/cmd/reveries/events.go` — `handlePushEvent`: sets `user` and `date`,
  checks `removeComment` authorship.
- `go/cmd/reveries/generation.go` — `entryMetadata`, `newGeneration`: the
  comment projection.
- `go/cmd/reveries/entry.go` — `handleEntry`: the `comments` field.
- `go/internal/server/text_embed.go` — `forward`: the proxy `/api/speech`
  reuses.
- `go/cmd/reveries/routes.go` — `routes()`: `/api/speech`.
- `go/cmd/reveries/webapp.go` — the webapp state and the `dictate` flag.
- `go/cmd/reveries/config.go`, `schema/server.schema.json` — `server.speech`.
- `go/internal/server/social_meta_tags.go` — `appendDisabled`; the share
  state the entry route checks.
- `packages/webapp/src/single/Details.tsx` — the Comments section and the
  form.
- `packages/webapp/src/api/api.ts`, `packages/webapp/src/api/models.ts` —
  `pushEvent`, the speech request, the event and comment types.
- `packages/webapp/webapp.schema.json` — `MediaViewDisableFlags`.
- `inference-api/main.py`, `inference-api/services.py`,
  `inference-api/routes.py`, `inference-api/config.py`,
  `inference-api/download_models.py`, `inference-api/Dockerfile`,
  `docker-compose.yml`, `scripts/image-test.sh` — the speech sub-app.
- `tests/e2e/specs/events.spec.js` — the durable tag flow a comment flow
  extends.
