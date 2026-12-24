import asyncio
import hashlib
import io
from dataclasses import dataclass, field
from datetime import UTC, datetime
from functools import partial
from time import monotonic
from typing import Protocol

from fastapi import APIRouter, Request
from PIL import Image, UnidentifiedImageError
from pydantic import BaseModel, ConfigDict, field_validator
from starlette.concurrency import run_in_threadpool


class SiglipAdapter(Protocol):
    model_name: str
    version: str

    def embed_image(self, image: Image.Image) -> list[float]: ...

    def embed_text(self, text: str) -> list[float]: ...


class ObjectAdapter(Protocol):
    model_name: str
    version: str
    runtime_model: str
    runtime_version: str

    def detect(self, image: Image.Image) -> list[dict[str, object]]: ...


class FaceAdapter(Protocol):
    model_name: str
    version: str
    runtime_model: str
    runtime_version: str
    descriptor_model: str

    def detect(self, image: Image.Image) -> list[dict[str, object]]: ...


class TextAdapter(Protocol):
    model_name: str
    version: str

    def read(self, image: Image.Image) -> str: ...


new_slot = partial(asyncio.Semaphore, 1)


@dataclass(frozen=True, slots=True)
class Models:
    siglip: SiglipAdapter | None = None
    objects: ObjectAdapter | None = None
    faces: FaceAdapter | None = None
    text: TextAdapter | None = None
    siglip_slot: asyncio.Semaphore = field(default_factory=new_slot)
    objects_slot: asyncio.Semaphore = field(default_factory=new_slot)
    faces_slot: asyncio.Semaphore = field(default_factory=new_slot)
    text_slot: asyncio.Semaphore = field(default_factory=new_slot)


class TextRequest(BaseModel):
    model_config = ConfigDict(extra="forbid")

    text: str

    @field_validator("text")
    @classmethod
    def validate_text(cls, text: str) -> str:
        text = text.strip()
        if not text:
            raise ValueError("text must not be empty")
        if len(text) > 1000:
            raise ValueError("text must contain at most 1000 characters")
        return text


def get_models(request: Request) -> Models:
    models: Models = request.app.state.models
    return models


def require_adapter[T](adapter: T | None, capability: str) -> T:
    if adapter is None:
        raise ApiError(
            503,
            "capability_not_served",
            f"This service does not serve {capability}",
        )
    return adapter


def get_created() -> str:
    return datetime.now(UTC).isoformat(timespec="milliseconds").replace("+00:00", "Z")


def decode_image(body: bytes, max_pixels: int) -> Image.Image:
    try:
        image = Image.open(io.BytesIO(body))
        if image.format not in {"JPEG", "MPO"}:
            raise ApiError(400, "invalid_image", "Body is not a valid JPEG")
        if image.width * image.height > max_pixels:
            raise ApiError(413, "image_too_large", "JPEG exceeds MAX_PIXELS")
        return image.convert("RGB")
    except (Image.DecompressionBombError, Image.DecompressionBombWarning) as exc:
        raise ApiError(413, "image_too_large", "JPEG exceeds MAX_PIXELS") from exc
    except (UnidentifiedImageError, OSError) as exc:
        raise ApiError(400, "invalid_image", "Body is not a valid JPEG") from exc


async def read_image(request: Request) -> tuple[bytes, Image.Image]:
    content_type = request.headers.get("content-type", "").split(";")[0].strip().lower()
    if content_type != "image/jpeg":
        raise ApiError(415, "unsupported_media_type", "Expected image/jpeg")
    chunks: list[bytes] = []
    body_size = 0
    max_bytes: int = request.app.state.settings.max_bytes
    async for chunk in request.stream():
        body_size += len(chunk)
        if body_size > max_bytes:
            raise ApiError(413, "image_too_large", "JPEG body exceeds MAX_BYTES")
        chunks.append(chunk)
    body = b"".join(chunks)
    if not body:
        raise ApiError(400, "invalid_image", "JPEG body must not be empty")
    max_pixels: int = request.app.state.settings.max_pixels
    return body, await run_in_threadpool(decode_image, body, max_pixels)


class ApiError(Exception):
    def __init__(self, status: int, code: str, message: str) -> None:
        super().__init__(message)
        self.status = status
        self.code = code
        self.message = message


router = APIRouter()
started = monotonic()


@router.get("/health")
async def health() -> dict[str, str | int]:
    return {"health": "OK", "uptime": int((monotonic() - started) * 1000)}


@router.get("/ready")
async def ready(request: Request) -> dict[str, str]:
    if not hasattr(request.app.state, "models"):
        raise ApiError(503, "not_ready", "Models are not loaded")
    return {"ready": "OK"}


@router.post("/embeddings")
async def embeddings(request: Request) -> dict[str, object]:
    models = get_models(request)
    model = require_adapter(models.siglip, "embeddings")
    async with models.siglip_slot:
        body, image = await read_image(request)
        data = await run_in_threadpool(model.embed_image, image)
    return {
        "srcSha1sum": hashlib.sha1(body).hexdigest(),
        "model": model.model_name,
        "version": model.version,
        "created": get_created(),
        "data": data,
    }


@router.post("/text-embed")
async def text_embed(
    payload: TextRequest,
    request: Request,
) -> dict[str, object]:
    model = require_adapter(get_models(request).siglip, "text-embed")
    return {
        "model": model.model_name,
        "version": model.version,
        "created": get_created(),
        "text": payload.text,
        "data": await run_in_threadpool(model.embed_text, payload.text),
    }


@router.post("/objects")
async def objects(request: Request) -> dict[str, object]:
    models = get_models(request)
    model = require_adapter(models.objects, "objects")
    async with models.objects_slot:
        body, image = await read_image(request)
        data = await run_in_threadpool(model.detect, image)
    return {
        "srcSha1sum": hashlib.sha1(body).hexdigest(),
        "model": model.model_name,
        "version": model.version,
        "runtimeModel": model.runtime_model,
        "runtimeVersion": model.runtime_version,
        "created": get_created(),
        "width": image.width,
        "height": image.height,
        "data": data,
    }


@router.post("/faces")
async def faces(request: Request) -> dict[str, object]:
    models = get_models(request)
    model = require_adapter(models.faces, "faces")
    async with models.faces_slot:
        body, image = await read_image(request)
        data = await run_in_threadpool(model.detect, image)
    return {
        "srcSha1sum": hashlib.sha1(body).hexdigest(),
        "model": model.model_name,
        "runtimeModel": model.runtime_model,
        "runtimeVersion": model.runtime_version,
        "descriptorModel": model.descriptor_model,
        "created": get_created(),
        "width": image.width,
        "height": image.height,
        "data": data,
    }


@router.post("/text")
async def text(request: Request) -> dict[str, object]:
    models = get_models(request)
    model = require_adapter(models.text, "text")
    async with models.text_slot:
        body, image = await read_image(request)
        data = await run_in_threadpool(model.read, image)
    return {
        "srcSha1sum": hashlib.sha1(body).hexdigest(),
        "model": model.model_name,
        "version": model.version,
        "created": get_created(),
        "data": data,
    }
