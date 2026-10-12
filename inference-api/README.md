# Reveries inference API

Python 3.13 FastAPI services provide SigLIP image/text embeddings, object
detection, and face descriptors to the Go backend over HTTP. One image serves
two profiles: embeddings, and objects plus faces. The Linux image uses glibc
to reclaim unused CPU inference buffers between object requests.
The image limits OpenMP and MKL to two CPU threads. OpenBLAS and NumExpr use one.

Pinned model files are included in the production image. Runtime downloads
are disabled. Model source notices and licenses are listed in [NOTICE](NOTICE).
Image builds reuse the Hugging Face cache in `models/`. An empty cache downloads
the pinned assets during the model build stage.

```sh
make prepare
make test
uv run uvicorn main:embeddings_app --host 127.0.0.1 --port 49180
uv run uvicorn main:vision_app --host 127.0.0.1 --port 49181
```

Each profile exposes the plugin service contract:

- `GET /health` — process liveness
- `GET /ready` — model readiness
- `GET /plugin.json` — capabilities, model identity, and field paths
- `POST /extract?capability=semanticEmbeddings` — raw `image/jpeg`, embeddings profile
- `POST /extract?capability=objects` — raw `image/jpeg`, vision profile
- `POST /extract?capability=faces` — raw `image/jpeg`, vision profile
- `POST /text-embed` — JSON `{"text":"sunset at beach"}`, embeddings profile

The adapters use pinned SigLIP, DETR, YuNet, and SFace assets. Extraction preserves
the HomeGallery artifact formats. SFace produces identity descriptors without
age, expression, or gender measurements.
