---
status: proposed
---

# Semantic search quality

## Problem

The owner's decision: "I don't need captions for now — if the semantic
search works real well." Captioning is out of the near-term product,
conditional on the *existing* SigLIP text→image search actually being good.
That condition currently cannot even be evaluated end-to-end, for two
verified reasons.

**RV35 (verified directly against the source and the pinned oracle fixture).**
`SemanticQueryPlugin` is registered only in the browser
(`packages/webapp/src/AppContext.tsx:10`, into a `BrowserPluginManager` that
exists solely under `packages/webapp/src/plugin/`). The server's own
`pluginManager` (`packages/server/src/index.js:81`) never loads it, and
`packages/query` has no `semantic` key at all —
`packages/query/src/query/cmp-filter.js`'s `cmpFilters` list (the full
key/operator table) does not mention it. When `cmpFilter` finds no matching
entry for a key, it does not fail: `ast.filter = () => true`, and reports
the miss only through `queryErrorHandler` — which defaults to
`ignoreUnknownExpressions` (`packages/query/src/index.js`) and, server-side,
is overridden to a plain `log.info` (`packages/server/src/api/database/queryContext.js`)
that never fails the request. This is not a hypothesis: it is a **pinned
parity fixture**. `go/parity/query_table.test.mjs`'s "an unusable comparison
matches everything" test asserts `oracle.matches = [true, true, true]` for
an unknown key against three fixture entries, and Go's port reproduces it
exactly. So `GET /api/database.json?q=semantic:dog`, called directly —
exactly what MCP (spec 3/4) does — returns the **entire database, unranked,
with no error**: indistinguishable from a successful search. Semantic search
is browser-only today, and it fails silently and wrongly for every other
caller.

**RV34 (verified, restated).** Nothing in this repository has ever loaded
real SigLIP weights in a test. `inference-api/tests/integration/test_adapters.py`
mocks the model and processor entirely (`Mock()` in place of both). The
"semantic search works well" claim the owner's condition rests on has never
been observed — only reviewed as code.

The two compound: RV35 is what makes semantic search reachable outside the
browser; RV34 is what tells you whether what's reachable is actually good.
Both must be resolved before the owner's condition can be evaluated at all.

## Approach — make semantic search reachable everywhere (RV35)

Register the same plugin module — not a second implementation of it — in
the server's `pluginManager` (`packages/server/src/index.js:81`) alongside
its existing browser registration. This is a location fix, not a rewrite:
`SemanticQueryPlugin` is already a standard `TQueryPlugin` using the shared
`@home-gallery/plugin` machinery (`manager.register('query', semanticQuery)`
in `semanticQueryPlugin.ts:41`); it happens to live under
`packages/webapp/src/plugin/` and is imported only from
`AppContext.tsx`. Move it (or its export point) somewhere both the browser
bootstrap and the server bootstrap can import, and register it in both.

### Position on the unknown-key behavior

The owner asked directly whether "matches everything" should survive at
all. Two cases, and they should not get the same answer:

- A **bare, unstructured word** with no key (ordinary keyword search) is
  correctly permissive — that's `stringifyEntry`'s bag-of-words match, and
  "matches everything" is the wrong description of it; it's a different
  code path entirely.
- An **explicit `key<op>value` comparison against an unknown key** — exactly
  the `semantic:dog` case — is a query the caller deliberately scoped, and
  silently ignoring that scope is worse than refusing it: it turns a missing
  plugin, a typo, or a disabled feature into wrong results that look
  correct. Recommendation: an unknown key used with an explicit comparison
  operator should be a **hard query error**, surfaced to the caller, not a
  silent full-table match — the same fail-closed instinct as spec 3/1's
  persistence contract, applied to queries.

This is a real behavior change to a pinned oracle fixture
(`query_table.test.mjs`'s own "an unusable comparison matches everything"
case would need to flip), with a blast radius wider than just `semantic:` —
any mistyped key changes behavior. Per CLAUDE.md's redesign rule, this needs
its own sign-off and `BUGS.md` entry before implementation touches it; it is
not something this spec unilaterally decides. What this spec **does**
decide unilaterally is the narrower fix: registering the plugin server-side
removes `semantic:` from the unsupported-key path entirely, which is
sufficient on its own to fix RV35 regardless of how the broader
unknown-key question is eventually resolved.

## Approach — the evidence gate: what "works real well" means

A fixture set does not exist today with the property RV34 needs: real
photos, real weights, a hand-labeled ground truth, and a computed metric.
The one real image in the repo (`go/parity/fixtures/photo.jpg`) exists for
format/byte-level parity, not content variety. Building the fixture set is
part of this gate, not a precondition assumed to already exist.

### Fixture set and query categories

A new, small (~30 photo), hand-picked set with genuinely diverse,
recognizable content, plus ~15–20 test queries spanning:

- **Concrete objects** — dog, bicycle, coffee cup, laptop.
- **Scenes** — beach, kitchen, city street at night, forest.
- **People-less descriptions** — empty road, stack of books, sunset over
  water — deliberately avoiding faces, since the model's usefulness for
  general photo content (not portraits) is exactly what's being tested.
- **Compound phrases** — "red car in the rain", "dog on a beach" — SigLIP is
  a single joint embedding, not compositional reasoning, so compound
  queries specifically probe a known weakness class rather than an
  easy case.

Each fixture photo gets a hand-authored relevance judgment against every
query (relevant / not relevant) — this is the ground truth the metric below
is computed against, and it does not exist without a person making that
call once, up front.

### Metric and threshold

**Recall@5, averaged across queries.** Chosen because it maps to what a
user actually experiences — does the photo they're looking for show up in
the first row of results — not to an abstract ranking-quality number nobody
can picture.

**Threshold: mean Recall@5 must exceed 3× the fixture set's own random-chance
Recall@5.** Chance level for a query is `min(5, relevant_count) / 30`
(fixture size), averaged the same way as the real score — so the bar scales
with the actual test data instead of being a fixed round number pulled from
nowhere. 3× is the justification, not the number itself: it means semantic
search is providing a meaningfully large lift over doing nothing, not a
lift within noise of doing nothing. If the real gate run shows the model
clearing chance by only a small margin, that is itself evidence the feature
isn't "working real well" even if technically above 1×.

### `MIN_SIMILARITY`, derived from the same run, not asserted

`MIN_SIMILARITY = 0.5` (`semanticQueryPlugin.ts:34`) is a hardcoded constant
nobody has validated against real output. Use the same fixture run to
derive it: compute cosine similarity for every (query, photo) pair, split by
the hand-labeled ground truth into relevant/irrelevant similarity
distributions, and pick the cutoff that maximizes F1 between them. Report
where `0.5` falls relative to that derived value — it may turn out to be
close, or it may turn out to be exactly why results feel wrong today.

### `sameSpace`, verified not tuned

`sameSpace` (`semanticQueryPlugin.ts:321-327`) has no threshold to derive —
it's exact-match identity, not a quality knob. What the real-weights run
must still check is that it never spuriously rejects a valid comparison in
practice: confirm that image embeddings (`/embeddings`) and text embeddings
(`/text-embed`) produced by the *same* running inference service always report
identical `{model, version, dimensions}`. This is a correctness check the
gate performs once, not a tunable.

## Approach — quality levers available without captions

- **Model size.** `google/siglip-base-patch16-256`
  (`inference-api/config.py:26`) is explicitly the *base* variant; larger SigLIP
  variants generally retrieve better at higher memory cost. Given RV7's
  memory crisis (~1.7GB free RAM, a prior model process already OOM-killed),
  upgrading model size is not viable on this host without freeing capacity
  first. Recommendation: run the evidence gate against the current base
  model first; only evaluate a larger variant (even off-host, temporarily,
  for comparison) if the base model's gate result is marginal — don't guess
  which one is worth the memory before measuring the gap.
- **Preview resolution fed to the model — not the bottleneck.** The
  extractor already filters previews to the largest at or under 800px
  (`apiServerPreviewSizeFilter`, `api-server.js:107`, applied against
  `previewSizes: [1920, 1280, 800, 320, 128]`, `expand-defaults.js:61`).
  SigLIP-base-patch16-256 operates natively at 256×256 —
  `inference-api/siglip.py:43,50`'s `self.processor(images=image, ...)` downsamples
  whatever it receives to that resolution regardless. Feeding anything
  above 256px provides zero additional information to this model; this
  dimension is not a lever worth tuning.
- **Preprocessing — worth checking, not yet checked.** `SiglipProcessor`'s
  default preprocessing (called with no custom arguments) may resize
  non-square photos without preserving aspect ratio. If the gate above
  shows systematically worse recall on landscape/portrait-oriented fixture
  photos than square ones, that is the concrete, testable explanation to
  check first, rather than reaching for a bigger model.

## Deferred: provider-abstracted captioning and embedding fusion

**Status: deferred.** Returns as an active plan item only if the evidence
gate above fails, and the quality levers (model size, preprocessing) still
don't clear the Recall@5 threshold after being tried — i.e., only once
semantic search alone is shown insufficient for the retrieval users
actually want. The design below is complete and should not be rebuilt from
scratch when that happens; it is parked, not lost.

### Captioning backend

`captioner`, a separate HTTP microservice under spec 3/2's contract (its own
process, not a router inside an inference service — their shape is "no egress, local
weights baked in at build time"; captioning's is the opposite, and merging
them means one process answers `/ready` with two unrelated meanings).
Provider-abstracted: `caption(image_bytes, mime_type, prompt) -> {text,
model} | ProviderError{transient}`, required adapters over each vendor's
**official SDK** (`anthropic`, `openai`, Google's GenAI SDK), plus a
documented, not-yet-built `local` adapter. One active provider per
deployment, selected in config; credentials via each SDK's own standard
environment variable (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`,
`GOOGLE_API_KEY`/`GEMINI_API_KEY`).

**Model identity is always a pinned, dated id — never a floating alias**,
for every provider: an alias that can silently repoint to different weights
contradicts an immutable-identity design. Anthropic, exact
(`claude-api` skill, cached 2026-06-24): `claude-haiku-4-5-20251001`
($1/$5 per MTok, vision-capable, 200K/64K). OpenAI/Google figures
(`gpt-4o-mini` at $0.15/$0.60, `gemini-3.5-flash-lite` at $0.30/$2.50 per
MTok, observed via live fetch 2026-08-05) are illustrative only; re-verify
at implementation time.

Given RV7, a local VLM is not built now regardless — every required
provider is hosted, which is its own trade-off (photos leave the network)
that resurfaces unchanged whenever this section is un-deferred.

### Caption artifact, identity, lifecycle

One sidecar `caption.json` per entry: `{schema, provider, model,
promptVersion, generatedAt, language, text}`. `{provider, model,
promptVersion}` together are the identity — any one changing invalidates
and regenerates. Regeneration compares stored identity to target identity,
never file presence; the extraction stream only enqueues mismatched entries
(resumable by construction); transient failures retry, non-transient
failures land once in `caption-failures.ndjson` and are not auto-retried;
unresolved manifest entries fail the extraction command with a non-zero
exit.

### The fusion rule (parked, not active)

If captioning returns, caption text gets embedded via the inference service's existing
`/text-embed` (same SigLIP text tower, same space as image embeddings — no
second, incompatible space), stored as `caption-embedding.json` in the same
shape as `semantic-embeddings.json`, mapped to `media.captionEmbedding`
beside the existing `media.semanticEmbedding`. Combined score =
`Math.max(imageScore, captionScore)` over whichever exist, extending
`getStoredEmbedding`/`scoreEntry` (`semanticQueryPlugin.ts:292-319`) — max,
not average or a weighted sum, because the two signals answer different
questions and a photo can score well on one without the other. A missing
artifact on either side simply means that score is absent, not zero. This
composition only becomes relevant once there is a second embedding space to
compose with the first — which is exactly the condition under which this
whole section un-defers.
