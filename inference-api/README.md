# Reveries inference API

Python 3.13 FastAPI service for SigLIP image/text embeddings, object detection,
and face annotations. The Node gallery calls it over HTTP; model files are
included in the production image and runtime downloads are disabled.

```sh
make prepare
make test
uv run uvicorn main:app --host 127.0.0.1 --port 3001
```

The service preserves the gallery's existing endpoints:

- `GET /health` — process liveness
- `GET /ready` — model readiness
- `POST /embeddings` — raw `image/jpeg`
- `POST /text-embed` — JSON `{"text":"sunset at beach"}`
- `POST /objects` — raw `image/jpeg`
- `POST /faces` — raw `image/jpeg`

The object and face adapters retain the legacy response identities expected by
the gallery (`cocossd`/`mobilenet_v2` and `face-api`). Their implementations
use pinned DETR, YuNet, and SFace assets downloaded while the image is built.
