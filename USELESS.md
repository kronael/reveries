# USELESS.md — the case against Reveries

This file argues Reveries is spending its scarcest resource — one person's
engineering time — on the wrong problem. It is kept in-repo on purpose: read
it before believing README.md's "differential Go parity" framing. Method:
does each capability already exist, done better, somewhere with more people
working on it; and does the project's own architecture manufacture defects
that an independent bug list wouldn't contain. Process note, for honesty: this
is a single-agent research pass (repo audit + internet research), not
arizuko's three-parallel-critic adversarial review — no second independent
critic checked this file. Numbers verified against the repo and cited sources
on **2026-08-05**; anything not independently confirmed is marked unverified.

The honest headline is **not** "delivers nothing new" — the semantic search
plugin, the ML boundary, and the parity method are real, working ideas (see
§6). The true indictment is sharper: **the single feature that could
differentiate Reveries has never worked for anyone but the browser, has never
been measured, and while it sat broken, most of the last month's engineering
effort went into porting the surrounding plumbing to a second language.**
Rewriting a working backend in Go is real work with a real method behind it —
but it is not the work that determines whether this project matters.

## 1. Someone already does each piece — often better, with less

**Semantic search.** Reveries' differentiator is local text→image search via
SigLIP. [Immich](https://github.com/immich-app/immich) (109.8k stars, 10,711
commits, accessed 2026-08-05) ships the same category of feature today, in
production, for actual users: CLIP embeddings over pgvector, "search entirely
on your hardware," combined with face clustering and OCR into what reviewers
call "the closest open-source equivalent to Google Photos"
([contabo.com](https://contabo.com/blog/immich-vs-photoprism-vs-ente/),
accessed 2026-08-05). Reveries' equivalent feature is registered **only in
the browser's plugin manager** — the server's own plugin manager never loads
it, and the query engine has no `semantic` key, so a direct API call
(`GET /api/database.json?q=semantic:dog`) returns the entire library,
unranked, indistinguishable from a working search (`BUGS.md` RV35,
`packages/webapp/src/AppContext.tsx:10`, `packages/server/src/index.js:81`).
And nothing in the repository has ever loaded real SigLIP weights in a test —
`ml-api/tests/integration/test_adapters.py` mocks the model and processor
entirely (RV34). The claim "semantic search works real well," which the
owner made a product condition on (`specs/3/3-semantic-search-quality.md`),
has never been observed, only reviewed as code.

**Face recognition.** Immich uses InsightFace's `buffalo_l` model with DBSCAN
clustering to group and name people automatically
([localtonet.com](https://localtonet.com/blog/how-to-self-host-immich-and-access-your-photo-library-from-anywhere),
accessed 2026-08-05). Reveries' `ml-api` uses OpenCV Zoo's YuNet detector and
SFace recognizer (`ml-api/config.py:35,42`) — no clustering, no naming, and
the adapter hardcodes `gender: "unknown"`, `genderProbability: 0`, `age: 0`
because SFace/YuNet cannot estimate them, yet the webapp renders those fields
unconditionally beside every face, as if they were measurements (RV33,
`ml-api/faces.py:99`). Independent literature describes SFace variants as
reaching "much inferior accuracy" against contemporaries on standard
benchmarks (search result, unverified against a specific SFace variant, see
§below on model clocks) — Reveries did not evaluate this choice; it inherited
whatever OpenCV Zoo shipped.

**Object detection.** `ml-api/config.py:30` pins `facebook/detr-resnet-50`
— a model whose Hugging Face repository's initial commit is dated June 2021.
DETR itself is now described in the current literature as "no longer
considered state-of-the-art," superseded by RT-DETR (2024) and RF-DETR, "the
first real-time model past 60 mAP on COCO" in 2026
([roboflow.com](https://blog.roboflow.com/rf-detr/), accessed 2026-08-05).
This isn't a future risk — the object tagger is already five years stale
today.

**Mobile capture and backup.** Immich and Ente both ship native mobile apps
with background auto-upload — the actual on-ramp most competitors treat as
table stakes for a "Google Photos replacement." Reveries/HomeGallery has none
of this; it indexes files already on a filesystem. This is a scope
difference the project may not want to close (see §6), but it is a capability
gap, not a nuance.

**Agent control (MCP).** This is the sharpest one. `specs/3/4-mcp-gallery-server.md`
proposes a new `mcp-gallery` process with five tool categories (search,
get_entry, tag, collections) — currently `status: proposed`, zero lines of
code. Searching for prior art turns up **multiple existing, working MCP
servers for Immich already**: `drolosoft/immich-photo-manager` ("search,
curate geographic albums, clean up libraries, publish galleries") and
`barryw/ImmichMCP`, which "exposes 74 typed tools across 16 domains" against
a production photo library two orders of magnitude larger than Reveries'
(search results, accessed 2026-08-05, individual server maturity not
independently verified beyond their published descriptions). The pattern
Reveries is betting on as differentiation — "MCP server for a photo
gallery" — is not an open field; it is already occupied by community
tooling built against a competitor with 110k stars, and that tooling ships
more tools today than Reveries has designed. By the time `mcp-gallery` clears
its own precondition (RV35, still open), the idea it is meant to
differentiate on will likely have several more mature implementations
elsewhere.

**Concession.** Reveries/HomeGallery's storage is flat files and a
newline-delimited JSON database — no Postgres, no Redis, no vector-index
server to operate. Immich's stack bundles Postgres (with pgvector/VectorChord
compiled in), Redis, and a separate ML microservice. For a single archive one
person controls, that is a genuinely lighter footprint, and it's the one
place the comparison favors Reveries outright (credited again in §6).

## 2. Defects the architecture manufactures for itself

Distinguishing bugs that are *incidental* (would happen to anyone) from bugs
the project's own structure *produces*:

- **The frozen oracle froze a broken product.** `CLAUDE.md` mandates keeping
  `packages/*` as a pinned behavior oracle "except for deterministic
  instrumentation or a proven bug fix." But the oracle's entry point could
  not start at all: `gallery.js:14` imports `@home-gallery/logger` as its
  first statement, and root `package.json` omitted both `logger` and `types`
  from its workspace dependency list — `node gallery.js --help` failed with
  `ERR_MODULE_NOT_FOUND` (`specs/3/1-product-architecture.md`, RV31/fixed
  256af8a). The thing being preserved as ground truth for a Go port was not
  itself a working program. Freezing-for-parity and shipping-a-working-tool
  turned out to be different goals, and the project pursued the first while
  the second sat broken.
- **The same feature, registered twice, wired once.** RV35 above isn't a
  typo — it's what happens when a query plugin lives under
  `packages/webapp/src/plugin/` and only the browser's bootstrap
  (`AppContext.tsx`) imports it, while the server builds an entirely separate
  plugin manager (`packages/server/src/index.js:81`) that nobody wired to the
  same module. Two runtimes needing independent registration of the same
  logic is exactly the failure class the browser/server split invites, and it
  is the specific bug blocking both "works well" and "agent-controllable."
- **The config schema disagrees with its own defaults.** `specs/3/1` records
  that `gallery.config.schema.json` documents API concurrency 30 while
  `expand-defaults.js` defaults to 5 — two generated representations of one
  fact, drifted apart, in a codebase whose own CLAUDE.md rule is "no
  duplication — amend the original." This is the same violation-of-its-own-
  rule pattern as any project accumulating parallel copies of one concept;
  here it's config defaults instead of a database table, but the mechanism
  (two sources of truth, one drifts) is identical.
- **Two runtimes writing the same files, on purpose, as a transition plan.**
  `specs/3/1`'s "interim topology" has Go take the read/tag surface while
  Node keeps performing index/extract/database-build against the *same*
  on-disk files, justified as "safe because Go only reads (plus one write
  path)." That's a real, load-bearing assumption about two independent
  processes and an event log that, by the same spec's own account, still
  needs a fail-closed atomic-append fix (`append-event.ts`'s stat-then-append
  race) to be true. A single-runtime competitor never has to reason about
  this at all — it is a hazard invented by choosing to run two backends
  during migration, not one inherited from upstream.
- **The ML boundary's isolation is also isolation from ever being tested.**
  Putting SigLIP/DETR/SFace behind an HTTP service (`ml-api`) is a sound
  design for swapping models later (§6) — but it also means every existing
  test can mock across that boundary and never load real weights (RV34).
  The architecture that was supposed to make the ML layer easy to verify in
  isolation is the same one that made it easy to never verify at all.
- **The image that was never buildable.** Both Dockerfile stages pinned
  `node:22.23.2-alpine3.22`, a tag `docker manifest inspect` reports as
  unpublished — the gallery image had never once built successfully from
  this file (RV36, fixed 2026-08-05, f0d44a5). Not architecturally caused,
  but it is the clearest opportunity-cost marker in the repo: the deployment
  path sat broken and unexercised while the differential-parity apparatus
  around it grew to 104 files.

## 3. The dependency and model clocks, dated

| Item | State as of 2026-08-05 | Forcing point | What it forces |
|---|---|---|---|
| Node 22 (pinned `22.23.2` exactly, `package.json:8`) | Active LTS ended Oct 2025; in Maintenance | EOL **2027-04-30** ([nodejs.org/en/about/eol](https://nodejs.org/en/about/eol), accessed 2026-08-05) | Whichever runtime is production (Go or Node) at that date needs a bump; the Go port's Gate A/B has no target date against this clock |
| Python 3.13 (`ml-api/pyproject.toml: requires-python = ">=3.13"`) | Feature support ending | Security-fix-only phase begins **Oct 2026**, EOL **2029-10-31** | Low urgency; ml-api has ~3 years of runway |
| FastAPI (`==0.116.1` pinned) | Pre-1.0, no LTS guarantee; latest FastAPI has already dropped Python 3.9 support | No fixed date | Any minor bump is a live risk of breaking change; pin discipline (already followed) is the only mitigation |
| SigLIP (`google/siglip-base-patch16-256`) | Already one generation and one size tier behind: SigLIP 2 (Feb 2025) "outperforms the original SigLIP at every model scale" ([huggingface.co/blog/siglip2](https://huggingface.co/blog/siglip2), accessed 2026-08-05) | Already true today, not a future date | The model choice needs re-justifying now, not "eventually" — and RV34 means nobody has even measured how far behind it is |
| DETR-resnet-50 | ~5 years old (initial HF commit June 2021); RT-DETR/RF-DETR are the 2026 real-time SOTA | Already stale today | Same as above: an unmeasured, dated choice, not a ticking clock |
| SFace/YuNet face pipeline | OpenCV Zoo vintage (~2021); no naming/clustering; placeholder age/gender shown as real data (RV33) | Already stale and, per RV33, actively misleading users today | Fix RV33 immediately regardless of model choice; re-evaluate the model against InsightFace-class alternatives |
| sharp/libvips (transitive, via `packages/*`) | Recurring prebuilt-binary gaps on Linux/macOS/Windows ARM64 (multiple open `lovell/sharp` issues, accessed 2026-08-05) | No fixed date; recurs on every Node major or libvips release | A standing tax on any ARM deployment (the Raspberry Pi audience HomeGallery itself targets) |
| Tailwind CSS 4 / Vite 7 / React 19 (`^4.1.12` / `^7.1.2` / `^19.1.1`) | Already adopted; v4/v7/19 are current majors | No near-term forcing date | Low risk now; ordinary yearly major-version churn going forward |
| Upstream HomeGallery | 1,146 commits, 1.2k stars, self-described "private pet/spare time project," last visible commit **2026-06-22**, effectively one author (`xemle`) plus dependabot and occasional external PRs ([github.com/xemle/home-gallery](https://github.com/xemle/home-gallery), accessed 2026-08-05) | No date; structural | The base this is forked from moves slowly and is itself a bus-factor-1 project — Reveries inherits that fragility on top of its own |
| Reveries itself | Effectively one active author (`Ondrej Vostal`) since the fork began; git history's only other name is the inherited upstream author | No date; structural | Bus factor 1, twice over (fork author, upstream author) |

## 4. Validation, honestly

I found no evidence of external installs, and the project's own scope — a
personal archive under `/srv/data/reveries/`, on a host that OOM-kills at
1.7GB free RAM (RV7) — reads as built for one household, not a public
audience. That's an inference from context, not a confirmed count; unlike
arizuko's memory-backed "three instances, all operated by the author," I
have no direct telemetry here and mark this explicitly unverified. If true,
though, it means the competitive comparisons in §1 are aspirational rather
than lived: nobody has yet had to choose Reveries over Immich for a real
reason.

## 5. Where the critique fails

**The parity method is real engineering discipline, not busywork.** ~104
files under `go/parity` (differential fixtures plus their oracles) checking
Go output against the frozen Node oracle byte-for-byte is a rigorous
technique that most funded rewrites skip in favor of "rewrite and hope."
If Go replaces Node, this method is why it's likely to do so without a wave
of regressions — that's a genuine, uncommon strength, independent of
whether the rewrite itself is the right priority.

**The fail-closed audit is not cosmetic.** 37 recorded, specific defects in
`BUGS.md`, several with concrete fixes already shipped (RV1–RV5, RV36), and
a design spec (`specs/3/1`) that explicitly commits to failing loud on
config, event, and database-write errors instead of silently degrading. Most
hobby forks do not audit themselves this hard against their own rules.

**The ML-boundary-as-HTTP-service design is sound, once actually exercised.**
Model swaps (SigLIP → SigLIP 2, DETR → RF-DETR, SFace → InsightFace-class)
are configuration changes at this boundary, not rewrites — `CLAUDE.md`'s own
rule ("compare embeddings only when model, revision, and dimensions match")
is exactly the compatibility gate a real model upgrade would need, already
built. The isolation that let tests avoid ever loading real weights (§2) is
the same isolation that makes fixing that oversight cheap once someone
decides to.

**The MCP design, if it ships, is structurally deeper than a wrapper.**
Reveries' proposal treats collections as a second projection over the
existing append-only event log (`specs/3/4`), not a bolt-on schema next to
someone else's REST API. That's a more integrated design than "call an
external tool against whatever the app already exposes" — genuinely a
better foundation, even though (§1) it is not a foundation anyone is waiting
for.

**Local-first and filesystem-native is a real, defensible scope choice.**
For one archive, one owner, one set of files under version-controlled
formats, not needing Postgres/Redis/a vector database server to operate is
not a downgrade from Immich's stack — it's the correct trade for that
audience. The critique in §1 is fair against a "compete with Immich"
framing; it is much weaker against a "durable personal archive I fully
understand and control" framing.

## 6. What survives

1. **The differential parity method** (`go/parity`, ~104 fixture files) —
   keep it regardless of what happens to the Go rewrite's priority; it is the
   one piece of this project that would be expensive to reproduce elsewhere
   and cheap to lose here.
2. **The fail-closed persistence contract** (`specs/3/1`) — config
   validation, atomic event appends, non-zero exit on real failure. Ship it
   in Node first, as already planned; it fixes real, dated defects (RV31,
   RV32, RV37) independent of Go.
3. **The ML-as-HTTP-boundary design and its compatibility gate** — sound;
   the model choices behind it (SigLIP-base, DETR-resnet-50, SFace) are not,
   and swapping them is now a config change away, not a redesign.
4. **The legacy-format discipline** — never breaking `similarityHash` or
   face-api descriptors, comparing embeddings only when model+revision+
   dimensions match. Real upgrade hygiene, worth keeping as a standing rule.

**Verdict: not useless — misallocated.** The engineering that exists is
disciplined; the priority order is backwards. Prove RV34/RV35 first — make
semantic search reachable outside the browser and measure whether it's
actually good, per `specs/3/3`'s own evidence gate — before spending another
hour on the Go port, because a faithfully-ported binary that reproduces an
unverified, browser-only, five-year-stale-model feature does not compete
with anything. If the audience is genuinely "one household's archive," say
that plainly, stop scoring this project against Immich's checklist, and the
Go rewrite becomes a legitimate, if optional, engineering exercise on its own
terms. If the audience is meant to be broader, the Go rewrite and the MCP
server are both the wrong next thing to build — Immich's community already
ships more agent-control surface than this project has designed, running
against a materially better semantic-search and face pipeline, for free.
