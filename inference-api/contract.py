"""The plugin contract this service serves to the gallery.

The gallery is configured with this service's base URL and nothing else, so
every registration detail lives here: the plugin name and version, the wire
version, and per capability the storage suffix, the media types it handles and
the database field paths the gallery folds onto an entry. Nothing here knows
what the gallery does with the result.

`/extract` and `/extract.schema.json` take an optional `capability` query
parameter. A service that declares one capability may ignore it.
"""

from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from enum import Enum
from typing import Any

from fastapi import APIRouter, Request

from routes import ApiError

API_VERSION = "1.0"

type ExtractHandler = Callable[[Request], Awaitable[dict[str, object]]]


class Hook(str, Enum):
    EXTRACTOR = "extractor"
    DATABASE = "database"
    QUERY = "query"
    UI = "ui"


@dataclass(frozen=True, slots=True)
class FieldPath:
    source: str
    target: str


@dataclass(frozen=True, slots=True)
class Capability:
    name: str
    hooks: tuple[Hook, ...]
    entry_suffix: str
    media_types: tuple[str, ...]
    fields: tuple[FieldPath, ...]
    schema: dict[str, Any]
    extract: ExtractHandler
    preview_size: int


IMAGE_MEDIA_TYPES = ("image", "rawImage")

_IDENTITY_PROPERTIES = {
    "srcSha1sum": {"type": "string"},
    "model": {"type": "string"},
    "created": {"type": "string"},
}

EMBEDDINGS_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": ["srcSha1sum", "model", "version", "created", "data"],
    "properties": {
        **_IDENTITY_PROPERTIES,
        "version": {"type": "string"},
        "data": {"type": "array", "minItems": 1, "items": {"type": "number"}},
    },
}

OBJECTS_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": [
        "srcSha1sum",
        "model",
        "version",
        "runtimeModel",
        "runtimeVersion",
        "created",
        "width",
        "height",
        "data",
    ],
    "properties": {
        **_IDENTITY_PROPERTIES,
        "version": {"type": "string"},
        "runtimeModel": {"type": "string"},
        "runtimeVersion": {"type": "string"},
        "width": {"type": "integer"},
        "height": {"type": "integer"},
        "data": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["bbox", "score", "class"],
                "properties": {
                    "bbox": {
                        "type": "array",
                        "minItems": 4,
                        "maxItems": 4,
                        "items": {"type": "number"},
                    },
                    "score": {"type": "number"},
                    "class": {"type": "string"},
                },
            },
        },
    },
}

FACES_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": [
        "srcSha1sum",
        "model",
        "runtimeModel",
        "runtimeVersion",
        "descriptorModel",
        "created",
        "width",
        "height",
        "data",
    ],
    "properties": {
        **_IDENTITY_PROPERTIES,
        "runtimeModel": {"type": "string"},
        "runtimeVersion": {"type": "string"},
        "descriptorModel": {"type": "string"},
        "width": {"type": "integer"},
        "height": {"type": "integer"},
        "data": {
            "type": "array",
            "items": {
                "type": "object",
                "required": ["alignedRect", "descriptor"],
                "properties": {
                    "descriptor": {"type": "array", "items": {"type": "number"}},
                },
            },
        },
    },
}


TEXT_SCHEMA: dict[str, Any] = {
    "type": "object",
    "required": ["srcSha1sum", "model", "version", "created", "data"],
    "properties": {
        **_IDENTITY_PROPERTIES,
        "version": {"type": "string"},
        "data": {"type": "string"},
    },
}


def _select(by_name: dict[str, Capability], capability: str | None) -> Capability:
    if capability is None:
        if len(by_name) == 1:
            return next(iter(by_name.values()))
        raise ApiError(
            400,
            "capability_required",
            "This service declares more than one capability",
        )
    selected = by_name.get(capability)
    if selected is None:
        raise ApiError(404, "unknown_capability", f"No capability {capability}")
    return selected


def describe(
    name: str,
    version: str,
    capabilities: tuple[Capability, ...],
) -> dict[str, object]:
    return {
        "name": name,
        "version": version,
        "apiVersion": API_VERSION,
        "capabilities": [
            {
                "name": capability.name,
                "hooks": [hook.value for hook in capability.hooks],
                "entrySuffix": capability.entry_suffix,
                "mediaTypes": list(capability.media_types),
                "fields": [
                    {"from": field.source, "to": field.target}
                    for field in capability.fields
                ],
                "previewSize": capability.preview_size,
            }
            for capability in capabilities
        ],
    }


def build_contract_router(
    name: str,
    version: str,
    capabilities: tuple[Capability, ...],
) -> APIRouter:
    by_name = {capability.name: capability for capability in capabilities}
    router = APIRouter()

    async def plugin_json() -> dict[str, object]:
        return describe(name, version, capabilities)

    async def extract_schema(capability: str | None = None) -> dict[str, Any]:
        return _select(by_name, capability).schema

    async def extract(
        request: Request,
        capability: str | None = None,
    ) -> dict[str, object]:
        return await _select(by_name, capability).extract(request)

    router.add_api_route("/plugin.json", plugin_json, methods=["GET"])
    router.add_api_route(
        "/extract.schema.json",
        extract_schema,
        methods=["GET"],
    )
    router.add_api_route("/extract", extract, methods=["POST"])
    return router
