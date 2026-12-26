# Reveries inference API

One [FastAPI process](main.py) runs two [services](services.py). The gallery asks `/embeddings` for
SigLIP vectors to compare photos and search text. It asks `/vision` for
objects, faces and text in photos. Keep both services private.

## Run locally

Use Python 3.13 and `uv`. From the repository root, set `MODEL_DIR` to a
writable directory (default `/models`) and run `make prepare-models`.
Keep the same environment and run these commands inside `inference-api`.
The fast tests supply their own adapters and need no weights.

```sh
make prepare
make test
uv run uvicorn main:app --host 127.0.0.1 --port 49180
```

Pinned model files are included in the production image. Runtime downloads
are disabled. Model source notices and licenses are listed in [NOTICE](NOTICE).
Image builds reuse the Hugging Face cache in `models/`. An empty cache downloads
the pinned assets during the model build stage.

The process loads models at startup. Each adapter has a lock to protect
model state. Worker threads run inference so the event loop can take other
requests. Each image route admits one image at a time per adapter.
The Linux image uses glibc to reclaim unused CPU inference buffers between
object requests. The image limits OpenMP and MKL to two CPU threads. OpenBLAS
and NumExpr use one.

## Requests

At the root or either prefix, `GET /health` returns `health: OK` and
`uptime` in milliseconds. `GET /ready` returns `ready: OK` once the models
load. Root readiness requires both services.

Under either prefix, `GET /plugin.json` lists [capabilities and field paths](../ARCHITECTURE.md#extension-model).
Use `GET /extract.schema.json?capability=faces` to check a response format.
Send raw `image/jpeg` to `POST /extract?capability=faces` under the same
prefix. Substitute the capability you need.

| Prefix | Capability | Preview (px) | Direct POST under prefix |
| --- | --- | ---: | --- |
| `/embeddings` | `semanticEmbeddings` | 800 | `/embeddings` |
| `/vision` | `objects` | 800 | `/objects` |
| `/vision` | `faces` | 1280 | `/faces` |
| `/vision` | `text` | 1920 | `/text` |

Vision declares `text` when `MODEL_DIR/text-recognizer` exists. Recognition
needs both text models. It returns lines separated by newlines and stops
starting new rows after 15 seconds.

Send `{"text":"sunset at beach"}` to `POST /embeddings/text-embed` as JSON.
Only `text` is allowed. After trimming it must contain 1 to 1,000 characters.
Image and text vectors have unit length. See [query rules](../QUERIES.md)
for model and revision matching.

The service checks `MAX_BYTES` (default 8 MiB) before decoding and
`MAX_PIXELS` (40,000,000) before loading pixels. Errors contain `error.code`
and `error.message`.

| HTTP | Code | Cause |
| --- | --- | --- |
| 400 | `invalid_image` | Empty or invalid JPEG |
| 400 | `invalid_request` | Invalid request body |
| 400 | `capability_required` | Missing choice on a service with several capabilities |
| 404 | `unknown_capability` | Name absent from the descriptor |
| 413 | `image_too_large` | Byte or pixel limit exceeded |
| 415 | `unsupported_media_type` | Wrong image content type |
| 500 | `inference_failed` | Model error |
| 503 | `not_ready` | Models still loading |
| 503 | `capability_not_served` | Direct route without its adapter |

## Results

[Responses](routes.py) include `model`, `created` in UTC with milliseconds and
`data`. Image results identify the submitted bytes by `srcSha1sum`. Text
embedding returns the trimmed `text`. All results except faces include
`version`. Objects and faces include `width`, `height`, `runtimeModel` and
`runtimeVersion`.

[DETR](objects.py) keeps HomeGallery's `cocossd` and `mobilenet_v2` labels.
It uses a 0.1 score threshold and returns up to 20 detections, highest score
first. Each has `class`, `score` and `bbox` in pixels as `[x, y, width, height]`.
The gallery keeps detections above 0.6 in its catalogue.

[YuNet](faces.py) looks twice so it can find small and large faces. It scales
the long side to 1600 px, then tries 600 px without enlarging. It keeps
scores of at least 0.75 and merges the runs by non-maximum suppression at
0.3 overlap. Results keep the `face-api` label and include `alignedRect`,
landmarks and a descriptor. `descriptorModel` distinguishes SFace from
legacy descriptors. SFace supplies no age, expression or gender estimates.

On 500 WIDER FACE validation event photos, the two passes found 68.4% of
faces at 95.6% precision. The 800 px `detector/2` found 55.2% at the same
precision. Both raised 84 false alarms on 359 Open Images photos including
animals and statues.

## Retrieval checks

From the repository root, `CORPUS_DIR=/path/to/photos make prepare-corpus`
downloads the licensed 176-photo corpus and verifies every SHA256 against
the checked-in manifest. Use an empty test directory. Cached files must
match too. The [manifest](tests/models/corpus.json) retains source credits.
Eight synthetic photos come from checked-in fixtures.

Use the fixed relevance labels. The [SigLIP test](tests/models/test_siglip.py)
uses eight queries to find the cutoff with the highest mean F1. It reports
that cutoff alongside the shipped one. Eight separate queries measure
held-out performance. Mean Recall@5 must exceed three times chance, where
chance is `min(5, N) / N` for N photos. The first two queries must each
rank a relevant photo first.

The report includes model identity, corpus size, peak memory, Recall@5,
top-1 and F1, scores and the top five names and IDs per query. The
[pipeline test](tests/models/test_pipeline.py) checks retrieval through
Go, verifies artifacts and catalogue entries and records failures, exit
status, signal, elapsed time and peak memory. Run model tests sequentially.
