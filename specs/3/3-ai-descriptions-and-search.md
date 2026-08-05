---
status: proposed
---

# AI descriptions and search

## Problem

The owner wants detailed VLM captions per photo, searchable by text. Two
existing defects would recur if copied wholesale: ml-api's SigLIP identity
discards the pinned revision — `ml-api/config.py:27-29` pins a full commit
revision, but `ml-api/siglip.py:38`
(`version = settings.siglip_model.rsplit('/', 1)[-1]`) reports only the repo
basename as `version`, so two different revisions of the same model report
the same identity and the webapp's stored-vs-query compatibility check
(`semanticQueryPlugin.ts:326`, `stored.version == query.version`) cannot tell
them apart. Extraction never regenerates once an artifact file exists
(`extractor/.../api-server.js`'s `test()` skips whenever
`storage.hasFile(entry, entrySuffix)`), and the stage silently disables
itself after 5 failures with exit code 0 (BUGS.md RV32,
`packages/cli/src/extractor.js:167`, `api-server.js:11`). Separately, RV34:
nothing in this repository has ever loaded real model weights in a test —
the semantic-search ranking claim rests on code review, not evidence. A new
captioning feature must not become a second unverified AI claim stacked on
an already-unverified one.

## Approach

Captioning runs as `captioner`, a new HTTP microservice under spec 3/2's
contract, called from the extraction phase alongside ml-api's
siglip/objects/faces calls.

### Model boundary

Primary: Claude Haiku 4.5 (`claude-haiku-4-5`) over the Anthropic API —
vision-capable, $1/$5 per MTok, no local GPU or model host to run. Trade-off:
photos leave the local network per caption request. Given RV7 (host has
~1.7GB free RAM and has already OOM-killed a model process running SigLIP
alone; BUGS.md RV7), adding a second local vision model now competes for
memory this host does not have — a hosted API is the only option that
doesn't. A local VLM stays a documented, swappable future backend behind the
same `/extract` contract if capacity or privacy requirements change later;
it is not built now. For an existing library's initial backfill, use the
Message Batches API (50% cost, up to 100k requests per batch, 24h turnaround)
instead of per-image synchronous calls; incremental captioning of newly
imported photos reuses the extractor's existing concurrent-HTTP-client shape
(a new `captioner.concurrent` config knob, same pattern as
`extractor.apiServer.concurrent`). A caption is never re-fetched once its
stored identity matches the target identity — the artifact *is* the cache.

### Caption artifact and identity

One sidecar `caption.json` per entry, alongside `semantic-embeddings.json`,
`objects.json`, and `faces.json` in the existing storage convention:

```json
{"schema": 1, "provider": "anthropic", "model": "<dated id from the API
response>", "promptVersion": 1, "generatedAt": "<iso8601>",
"language": "en", "text": "<caption>"}
```

`model` is captured from the API **response**, never the requested alias —
Anthropic aliases resolve to a concrete snapshot server-side, and recording
the alias would repeat the ml-api identity bug above. `promptVersion` is a
second, independent identity axis: changing the prompt template invalidates
cached captions exactly like changing the model does.

### Generation lifecycle

- **Deterministic invalidation**: the regeneration check compares stored
  `{model, promptVersion}` to the target identity, never mere file presence
  — this is the direct fix for the never-regenerates defect above.
- **Resumable by construction**: the extraction stream only enqueues entries
  whose stored identity doesn't match the target identity, so interrupting
  and re-running resumes with no separate checkpoint file.
- **Durable failure manifest**: transient errors (429/5xx/network) retry
  with backoff up to N attempts, per CLAUDE.md's retry-only-transient rule;
  `stop_reason: "refusal"` and any other non-transient failure are recorded
  once to `caption-failures.ndjson` (id, error, attempts, timestamp) and not
  retried automatically. `gallery caption retry-failed` replays only
  manifest entries.
- **Exit status**: any manifest entries left unresolved at the end of an
  extraction run fail the command with a non-zero exit — the direct fix for
  RV32's pattern, restated as the general extraction-exit rule in
  spec 3/1's persistence contract.

### Search

Recommend literal/token text search over a dedicated caption-embedding
service or a model-in-the-loop search feature, and commit to it: extend
`stringifyEntry` (`packages/query/src/stringify-entry.js:4-24`) to fold
`media.caption.text` into the bag-of-words blob it already builds from
`description`/tags/objects/face-expressions — captions get free-text search
for the cost of one field addition, zero new query-engine code. Optionally
add a `caption:` field predicate for precision matches (one more
`compareRules` entry, `CompareLowerText` kind —
`go/internal/query/cmp_table.go:60-63`). Do not build a caption-embedding
service: it would duplicate what literal search and MCP-agent reasoning
(spec 3/4) already cover, and per RV34 the repository has no evidence its
*existing* SigLIP embedding ranking even works — a second unverified
embedding path is the wrong thing to add before the first is verified.
"Having Sonnet or Haiku do the search" is realized as the MCP agent itself:
captions are exposed as plain text through spec 3/4's resources, and
whatever model is driving the agent does compound or fuzzy reasoning
directly over that text — Reveries makes no separate model call for search.

## Evidence gate

Before this ships as user-facing:

1. A real-weights smoke test captions 5 fixture images with the actual
   Haiku API and asserts expected keywords per image — not mocked, closing
   RV34 for captions specifically.
2. The existing SigLIP embedding-ranking claim (semantic search) passes the
   same kind of real-weights test first (`ml-api/tests/integration/`
   currently mocks the model and processor per RV34) — captions do not
   launch on top of an AI-search claim that has never been observed working.
