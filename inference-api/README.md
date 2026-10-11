# Reveries inference API

The Python 3.13 FastAPI codebase computes image/text embeddings, object detections, and face descriptors.
It receives JPEG previews and text over HTTP. It does not own gallery files, tags, browser routes, or query ranking.
The main-checkout baseline and runtime split are documented in [ARCHITECTURE.md](../ARCHITECTURE.md).

## Apps and deployment

[main.py](main.py) exports three ASGI applications:

| App | Loaded models | Plugin contract |
| --- | --- | --- |
| `main:embeddings_app` | SigLIP only | `inferenceEmbeddings`, capability `semanticEmbeddings` |
| `main:vision_app` | DETR, YuNet, SFace | `inferenceVision`, capabilities `objects` and `faces` |
| `main:app` | All adapters | No `/plugin.json` or generic `/extract` contract |

All apps mount the endpoint router. A request for an adapter that the selected app does not load returns `503 capability_not_served`.
Starting two apps does not make one app forward requests to the other.
[services.py](services.py) defines the split and [routes.py](routes.py) enforces capability availability.

The [Dockerfile](Dockerfile) builds one image containing all model assets.
The [root Compose file](../docker-compose.yml) starts that image twice with separate app commands.
The root Compose gallery service uses the limited Go server. Those inference containers do not supply its missing `/text-embed` proxy.
[Inference configuration](../INSTALL.md#configure-inference) enables Node batch extraction and the reference query path.
The Go product server requires its missing proxy before browser semantic text search can work.

## Local development

Run from `inference-api/` with uv and Python 3.13 available:

```sh
make prepare
make test
```

Model loading requires downloaded assets. The fast suite does not provide those assets or load real weights.
Use a directory with enough storage and download capacity:

```sh
export MODEL_DIR="$PWD/models"
uv run python download_models.py
uv run uvicorn main:embeddings_app --host 127.0.0.1 --port 3001
```

Start vision in a separate terminal with the same `MODEL_DIR`:

```sh
export MODEL_DIR="$PWD/models"
uv run uvicorn main:vision_app --host 127.0.0.1 --port 3002
```

The [downloader](download_models.py) uses pinned repositories and revisions from [config.py](config.py).
The adapters load assets from local paths. Production sets `HF_HUB_OFFLINE=1` and `TRANSFORMERS_OFFLINE=1`.
Changing a model environment variable does not download replacement weights at runtime.
Uvicorn's `--host` and `--port` select the listening socket. The settings object's `HOST` and `PORT` do not override those CLI arguments.

## Endpoint reference

| Method and path | Request | Response or purpose |
| --- | --- | --- |
| `GET /health` | None | `{"health":"OK","uptime":<milliseconds>}` |
| `GET /ready` | None | `{"ready":"OK"}` after lifespan model loading |
| `POST /embeddings` | Raw JPEG bytes, `Content-Type: image/jpeg` | Image embedding with source hash |
| `POST /text-embed` | JSON `{"text":"sunset at beach"}` | Text embedding with normalized request text |
| `POST /objects` | Raw JPEG bytes | Object boxes, class names, scores, and runtime identity |
| `POST /faces` | Raw JPEG bytes | Face rectangles, descriptors, and runtime identity |
| `GET /plugin.json` | Split apps only | Plugin name/version, API version, capabilities, hooks, suffixes, and field paths |
| `GET /extract.schema.json?capability=<name>` | Split apps only | JSON schema for that capability's artifact |
| `POST /extract?capability=<name>` | Split apps only, raw JPEG bytes | The selected capability's inference response |

[contract.py](contract.py) permits omission of `capability` only when the service declares one capability.
Vision requires a selection. Missing selection returns 400; an unknown capability returns 404.
The plugin contract uses `apiVersion: "1.0"` and service version `1.0.0`.
These versions are distinct from model identity.

Readiness checks that the app has loaded its model container. It does not exercise inference on a sample image.
Model loading occurs during FastAPI lifespan startup. A loader exception can prevent the service from accepting requests at all.
The inference service has no gallery Basic-auth middleware. Its intended boundary is a private network.

## Requests and validation

Image endpoints require the JPEG media type even if another decoder could read the bytes.
The code verifies JPEG format, loads the image, and converts it to RGB.
The default body limit is 2 MiB, controlled by `MAX_BYTES`.
The default image area limit is 40,000,000 pixels, controlled by `MAX_PIXELS`.

Text must be a string. The route strips surrounding whitespace and accepts 1 through 1000 characters.
Extra JSON properties are rejected. The SigLIP tokenizer pads/truncates to 64 tokens for inference.
The character limit and token limit serve different purposes.
Sources: [request validation](routes.py), [SigLIP text processing](siglip.py).

Examples for a running embeddings app:

```sh
curl --fail http://127.0.0.1:3001/ready
curl --fail http://127.0.0.1:3001/plugin.json
curl --fail -H 'Content-Type: application/json' \
  -d '{"text":"sunset at beach"}' http://127.0.0.1:3001/text-embed
```

To submit an image, use `--data-binary @<existing-jpeg-file>` with `Content-Type: image/jpeg` against `/embeddings` or `/extract`.
The source hash in the response identifies the submitted JPEG bytes, usually a gallery preview, not necessarily the original photo.

## Response data and compatibility

Image embeddings include `srcSha1sum`, `model`, `version`, `created`, and `data`.
Text embeddings include `model`, `version`, `created`, `text`, and `data`.
`created` is a UTC timestamp with millisecond precision.
SigLIP returns normalized numeric vectors with `model: "siglip"`.
The [database mapper](../packages/database/src/media/similarity.js) wraps image vectors with schema, encoding, and dimensions.

The configured default SigLIP model is `google/siglip-base-patch16-256`.
The current [adapter](siglip.py) reports the last segment of that name as `version`.
It does not include the pinned `SIGLIP_REVISION` in the response identity.
Gallery queries check model, version, and dimensions. Keep checkpoint revisions aligned separately.
Do not mix rebuilt text weights with stale image vectors solely because those fields still match.

Object responses retain `model: "cocossd"` and `version: "mobilenet_v2"` for the gallery's data contract.
`runtimeModel` and `runtimeVersion` identify the actual DETR model and revision.
Each detection has `bbox`, `score`, and `class`. The box uses image pixel coordinates.
The response also includes preview width and height.
[Object mapping](../packages/database/src/media/objects.js) filters scores and converts boxes to relative browser coordinates.

Face responses retain `model: "face-api"`, with actual detector/recognizer identity in `runtimeModel`, `runtimeVersion`, and `descriptorModel`.
YuNet detects faces and SFace computes descriptors.
Age, gender, and expression fields are compatibility placeholders in the current adapter.
They do not provide age, gender, or expression inference.
[Face mapping](../packages/database/src/media/faces.js) retains descriptor identity and normalizes rectangles.
The browser must keep legacy `face-api` descriptors separate from SFace descriptors.

## Plugin artifacts and gallery configuration

[Service descriptors](services.py) declare these artifact suffixes:

| Capability | Artifact suffix | Declared target fields |
| --- | --- | --- |
| `semanticEmbeddings` | `semantic-embeddings.json` | `plugin.inferenceEmbeddings.model`, `.version` |
| `objects` | `objects.json` | `plugin.inferenceVision.objects.model`, `.data` |
| `faces` | `faces.json` | `plugin.inferenceVision.faces.descriptorModel`, `.data` |

The descriptors declare field paths. They do not supply executable mapper modules.
Built-in gallery mappers separately create the top-level browser fields from these same artifacts.
The Node loader validates declared schemas using its [supported schema subset](../packages/plugin/src/manager/remote/jsonSchema.ts).

For split services, register both base URLs and disable duplicate built-in inference stages.
Keep `extractor.apiServer.url` pointed at embeddings for text queries.
The complete YAML is in [INSTALL.md](../INSTALL.md#configure-inference).
For a combined `main:app`, enable built-in extraction and point its single API URL at that service.
Do not register the combined app as a descriptor-based service.

## Failure outcomes

Errors use `{"error":{"code":"...","message":"..."}}` through [main.py](main.py) and [routes.py](routes.py).

| Status | Code | Cause |
| --- | --- | --- |
| 400 | `invalid_request` | Invalid text body or request validation |
| 400 | `invalid_image` | Empty, undecodable, or non-JPEG body |
| 400 | `capability_required` | Multiple capabilities without a selection |
| 404 | `unknown_capability` | Requested capability is not declared |
| 413 | `image_too_large` | Body or pixel limit exceeded |
| 415 | `unsupported_media_type` | Content type is not `image/jpeg` |
| 503 | `not_ready` | Model container is absent |
| 503 | `capability_not_served` | Selected app does not load the required adapter |
| 500 | `inference_failed` | Unhandled inference exception |

The Node `/text-embed` proxy adds its own 503 `ml_api_unconfigured` and 502 `ml_api_unavailable` responses.
A service failure does not imply that the gallery extractor exits nonzero.
Inspect Node logs, plugin status, failure manifests, and artifact contents before rebuilding the database.

## Verification

[Makefile](Makefile) defines `make test`, `make test-all`, `make check`, `make right`, and `make image`.
The fast test target excludes `tests/integration`.
The integration adapter tests still use mocks, so `make test-all` is not a real-weight quality test.
Model startup, representative JPEG extraction, text embedding, matching dimensions, and fixed-corpus ranking need separate release evidence.
See [verification gates](../ARCHITECTURE.md#verification-gates) and recorded limitations in [BUGS.md](../BUGS.md).
This documentation batch did not download models, build images, or measure memory or ranking quality.
