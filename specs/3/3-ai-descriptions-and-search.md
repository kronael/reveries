---
status: proposed
---

# AI descriptions and search

## Problem

The owner wants detailed VLM captions per photo, searchable by text, decided
captioning is a provider-abstracted backend inside the ML layer (not one
hardcoded vendor), and decided search must combine caption embeddings with
the gallery's existing SigLIP embeddings rather than fall back to literal
text search.

Three existing defects would recur if copied wholesale, now generalized
across providers: ml-api's SigLIP identity discards its pinned revision —
`ml-api/config.py:27-29` pins a full commit revision, but `ml-api/siglip.py:38`
(`version = settings.siglip_model.rsplit('/', 1)[-1]`) reports only the repo
basename, so two revisions of the same model report the same identity and
the compatibility check (`semanticQueryPlugin.ts:325-327`, `sameSpace`)
cannot tell them apart — any caption provider with a floating alias has the
same failure shape. Extraction never regenerates once an artifact file
exists (`extractor/.../api-server.js`'s `test()` skips whenever
`storage.hasFile(entry, entrySuffix)`), and silently disables itself after 5
failures with exit code 0 (RV32, `packages/cli/src/extractor.js:167`,
`api-server.js:11`). And RV34: nothing here has ever loaded real model
weights in a test — the semantic-search ranking claim rests on code review.
Fusing a new, unverified embedding space with an existing, unverified one
would be two unverified claims compounding into one feature.

A fourth fact bears directly on the search design: the semantic query
plugin that needs extending is registered **only** in the browser —
`packages/webapp/src/AppContext.tsx:10` registers `SemanticQueryPlugin` into
a `BrowserPluginManager` that exists solely under
`packages/webapp/src/plugin/`. The server's own query executor
(`packages/server/src/index.js:81-83`) never loads it, so
`GET /api/database.json?q=semantic:<text>` called directly — exactly what
spec 3/4's MCP server does — scores nothing today. Not a defect the caption
feature introduces; a gap it would otherwise inherit silently.

## Approach — captioning as a provider-abstracted backend

Captioning runs as `captioner`, a new HTTP microservice under spec 3/2's
contract, called from extraction alongside ml-api's siglip/objects/faces
calls. "Provider-abstracted, inside the ML layer" is about ownership and
interface, not process placement — see "Where captioner lives" below.

### Provider interface

```
caption(image_bytes, mime_type, prompt) -> {text, model} | ProviderError
ProviderError { transient: bool, message: string }
```

`model` is the concrete id the adapter actually used (see Model identity).
`transient` is the one axis every adapter reduces its vendor-specific error
taxonomy to — rate limit/5xx/network → `true`; invalid request, refusal,
content-policy, auth → `false` — so captioner's retry and manifest logic is
written once, not once per vendor.

Required adapters, each over the vendor's **official SDK**, no hand-rolled
HTTP: `anthropic` (Python `anthropic`), `openai` (Python `openai`), `google`
(Google's GenAI SDK), and `local` (documented, not built — see below).
Credentials are long-lived keys resolved by each SDK's own standard
environment variable (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`,
`GOOGLE_API_KEY`/`GEMINI_API_KEY`) — captioner invents no credential
mechanism of its own.

Config selects one active provider (not a fallback chain across vendors —
unrequested complexity the minimal/orthogonal constraint rules out):

```yaml
captioner:
  provider: anthropic        # anthropic | openai | google | local
  anthropic:
    model: claude-haiku-4-5-20251001
  concurrent: 5
```

**Provider-independent** (captioner's core, per spec 3/2's wire protocol):
the `/extract` contract, caption artifact format, identity shape,
invalidation, resumability, the failure manifest and its retry policy, the
concurrency knob. **Provider-specific** (invisible outside one adapter): SDK
client construction, the concrete model id, request shape, price/rate
limits, and the vendor's own error-to-`transient` mapping.

### Model identity — pinned, never floating

The owner's flag was exact: an alias that can silently repoint to different
weights contradicts an immutable-identity design. Resolution: **config
always pins a concrete, dated model id, for every provider — never a
floating alias.** Config validation (spec 3/1) rejects a non-dated model
string the same way it rejects any other malformed value. The identity
source of truth is the *configured* pin, recorded into `caption.json`
verbatim — not trusted to a provider's response, because not every vendor's
API is guaranteed to echo one back. Where a response *does* echo a concrete
id (Anthropic's `response.model` does), the adapter cross-checks it against
the pin and treats a mismatch as a hard error, making drift detectable
instead of silently trusted.

Anthropic, exact (`claude-api` skill, cached 2026-06-24): pinned id
`claude-haiku-4-5-20251001` (not the floating alias `claude-haiku-4-5`),
$1/$5 per MTok in/out, vision-capable, 200K context / 64K max output. For
OpenAI and Google, current cheapest vision-capable classes observed via a
live fetch on 2026-08-05 — `gpt-4o-mini` ($0.15/$0.60 per MTok) and
`gemini-3.5-flash-lite` ($0.30/$2.50 per MTok) — are illustrative only, not
verified with the same rigor; confirm at implementation time that the
configured string is each vendor's own pinned identifier, not a floating
alias.

### Where captioner lives: separate service, not an ml-api router

**Decision: `captioner` stays its own service.** "Inside the ML layer" is
ownership/topology grouping (spec 3/1 already lists them as siblings), not
process merging:

- ml-api's shape is "no egress, local weights baked in at build time"
  (specs/1: "runs with remote model access disabled"). Captioning's shape is
  the opposite. Merging them means one process answers `/ready` with two
  unrelated meanings ("models loaded" vs "credentials present").
- Spec 3/2 already draws the line at "own model/runtime/vendor dependency
  ships separately." Captioning has *three* vendor SDKs, each with its own
  credential/rate-limit/pricing profile — a stronger case for separateness
  than ml-api's single locally-run model set, not a weaker one.
- Independent scaling: captioner wants many lightweight concurrent HTTP
  calls and little memory; ml-api wants GPU/CPU and model memory
  (`docker-compose.yml` `mem_limit: 4g`). Given RV7's memory crisis on this
  host, adding captioning's provider-routing logic to the process that
  already OOM'd is the wrong direction.

### Model boundary trade-off

Given RV7 (~1.7GB free RAM, a prior model process already OOM-killed), a
local VLM is not built now — every required provider is hosted. `local`
stays a documented, swappable future adapter for when capacity or privacy
requirements change; building it now adds a fourth adapter to verify against
a host that cannot afford a third.

### Caption artifact and identity

One sidecar `caption.json` per entry, alongside `semantic-embeddings.json`,
`objects.json`, `faces.json`:

```json
{"schema": 1, "provider": "anthropic", "model": "claude-haiku-4-5-20251001",
"promptVersion": 1, "generatedAt": "<iso8601>", "language": "en",
"text": "<caption>"}
```

`{provider, model, promptVersion}` together are the identity: switching
provider, model, or prompt template each independently invalidates the
caption — the same rule as before, extended from one vendor to N.

### Generation lifecycle

- **Deterministic invalidation**: regeneration compares stored
  `{provider, model, promptVersion}` to the target identity, never file
  presence.
- **Resumable by construction**: extraction only enqueues entries whose
  stored identity mismatches the target.
- **Durable failure manifest**: transient errors retry with backoff
  (CLAUDE.md's retry-only-transient rule, the adapter's `transient` flag);
  non-transient failures (refusal, content-policy, invalid request) go once
  to `caption-failures.ndjson` (id, error, attempts, timestamp) and are not
  auto-retried. `gallery caption retry-failed` replays only manifest
  entries.
- **Exit status**: unresolved manifest entries fail the extraction command
  with a non-zero exit — RV32's pattern, fixed, restated as spec 3/1's
  general extraction-exit rule.

## Approach — search: caption embeddings composed with SigLIP

### Where the caption embedding comes from

Reuse ml-api's already-running SigLIP text tower — the same one
`/text-embed` exposes for query-time embedding (specs/1) — instead of a
second, incompatible space. After generating caption text, `captioner` calls
ml-api's `POST /text-embed` directly (a plain internal call, same shape as
`extractor.apiServer`; the browser-facing proxy is for same-origin browser
access only) and stores the result as `caption-embedding.json`, in the exact
shape `semantic-embeddings.json` already uses. The database mapper folds it
onto a new field, `media.captionEmbedding`, beside the existing
`media.semanticEmbedding` — no new embedding model, no new versioning
scheme, one more caller of an endpoint that already exists.

This artifact has its own identity, independent of the caption text's: an
ml-api SigLIP version change regenerates only `caption-embedding.json` (a
cheap `/text-embed` call), never re-triggering the expensive VLM call; a
caption-text regeneration (provider/model/prompt change) regenerates the
embedding from the new text. Each artifact is checked and resumed
independently, per the lifecycle above.

### The fusion rule

Both embeddings — image (`semanticEmbedding`) and caption
(`captionEmbedding`) — live in the same SigLIP space, produced by the same
text tower for the query and for the caption side. A query is embedded once
(as today); that vector is compared against **both** fields, independently,
via the existing `sameSpace` check (`semanticQueryPlugin.ts:321-327`) and
`cosineSimilarity`.

**Combined score = the higher of the two.** Extend
`getStoredEmbedding`/`scoreEntry` (`semanticQueryPlugin.ts:292-319`) to read
`entry.captionEmbedding` alongside `entry.semanticEmbedding`, validate each
independently, and take `Math.max(imageScore, captionScore)` over whichever
exist. Included/ordered exactly as today (`similarity >= MIN_SIMILARITY`),
just from up to two candidate vectors instead of one.

Max, not average or a weighted sum: the two signals answer different
questions ("does the image look like X" vs. "does its description say X"),
and a photo can score well on one without the other. Averaging drags down
an entry with one strong signal and one weak/absent one — wrong for a
recall-oriented photo search. A weighted sum needs a weight with no
principled way to pick one; max needs no tuning parameter and has one clear
meaning — surface the entry if *either* signal says it's relevant. Smallest
rule that has a justification; the spec commits to it.

### Rollout skew

A caption may not exist yet for an old entry (the common case), or an
embedding may be missing (rarer, symmetric). `imageScore`/`captionScore` are
simply absent — not zero — when their source field is missing, wrong-space,
or not yet generated. One present score scores the entry; neither present
excludes it from semantic ordering, exactly as today's single-embedding
behavior already treats a missing `semanticEmbedding`. No entry is
penalized for a rollout gap it hasn't reached yet.

### Where fusion actually runs

Fixing the registration gap from Problem is a precondition: the extended
plugin registers on **both** the browser (unchanged) and the server's own
`pluginManager` (`packages/server/src/index.js:81-83`) as one shared module,
not two implementations of the same scoring logic — this is what makes
`semantic:` work when called directly against `GET /api/database.json`
(spec 3/4's MCP server, and any future non-browser caller). No new network
call per search either way — the query's own embedding is fetched once (as
today), and both embedding fields already travel with the entries to
whichever caller holds them.

Literal bag-of-words search over caption text (extending `stringifyEntry`)
is unaffected and still free — bare keyword queries still match caption
text as one more field in that blob — but it is no longer the featured
mechanism; embedding fusion above is.

## Evidence gate and sequencing

RV34 carried forward, not dropped: the existing SigLIP ranking has never
been observed against real weights (`ml-api/tests/integration/` mocks the
model and processor). Hard prerequisite, sequenced before caption embeddings
ship (see the delivery plan):

1. A real-weights test verifies the *existing* SigLIP ranking first: known
   image, known query, sane ordering, no mocks.
2. Only then does caption-embedding fusion ship, with its own real-weights
   smoke test: caption 5 fixture images with the configured provider, embed
   them, and assert a caption-only match (weak on image embedding alone) is
   still found and ranked via `captionScore`.

Caption **text** generation has no dependency on this gate and can ship
independently — only the embedding half of search is gated on RV34.
