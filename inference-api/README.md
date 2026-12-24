# Reveries inference API

Python 3.13 FastAPI app provides SigLIP image/text embeddings, object
detection, and face descriptors to the Go backend over HTTP. One process mounts
the `embeddings` sub-app at `/embeddings` and the `vision` (objects plus faces)
sub-app at `/vision`. `INFERENCE_APPS` (default `embeddings,vision`) selects the
mounted sub-apps; a sub-app that is not named is not mounted and answers 404.
The Linux image uses glibc to reclaim unused CPU inference buffers between
object requests. The image limits OpenMP and MKL to two CPU threads. OpenBLAS
and NumExpr use one.

Pinned model files are included in the production image. Runtime downloads
are disabled. Model source notices and licenses are listed in [NOTICE](NOTICE).
Image builds reuse the Hugging Face cache in `models/`. An empty cache downloads
the pinned assets during the model build stage.

```sh
make prepare
make test
uv run uvicorn main:app --host 127.0.0.1 --port 49180
```

The root serves `GET /health` (process liveness) and `GET /ready` (every
mounted sub-app has loaded its models). Each sub-app, below its prefix, exposes
the plugin service contract:

- `GET /health` — process liveness
- `GET /ready` — model readiness
- `GET /plugin.json` — capabilities, model identity, and field paths
- `POST /extract?capability=semanticEmbeddings` — raw `image/jpeg`, `/embeddings`
- `POST /extract?capability=objects` — raw `image/jpeg`, `/vision`
- `POST /extract?capability=faces` — raw `image/jpeg`, `/vision`
- `POST /extract?capability=text` — raw `image/jpeg`, `/vision`; declared only when the text models are installed
- `POST /text-embed` — JSON `{"text":"sunset at beach"}`, `/embeddings`

A route whose model belongs to the other sub-app answers 503
`capability_not_served`.

The adapters use pinned SigLIP, DETR, YuNet, and SFace assets. Extraction preserves
the HomeGallery artifact formats. SFace produces identity descriptors without
age, expression, or gender measurements.
