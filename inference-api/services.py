"""The inference services and what each declares to the gallery.

One process serves them all. Each service is a sub-app mounted under its name
(`/embeddings`, `/vision`), `INFERENCE_APPS` chooses which are mounted, and a
sub-app loads only its own weights. Each answers `/ready` for its own weights.

Every capability writes the storage suffix the gallery already uses for that
data, so a conforming service replaces the hard-coded extractor path without
moving any file.
"""

from dataclasses import dataclass
from enum import Enum

from contract import (
    EMBEDDINGS_SCHEMA,
    FACES_SCHEMA,
    IMAGE_MEDIA_TYPES,
    OBJECTS_SCHEMA,
    Capability,
    FieldPath,
    Hook,
)
from routes import embeddings, faces, objects


class Adapter(str, Enum):
    SIGLIP = "siglip"
    OBJECTS = "objects"
    FACES = "faces"


@dataclass(frozen=True, slots=True)
class Service:
    name: str
    version: str
    adapters: tuple[Adapter, ...]
    capabilities: tuple[Capability, ...]


EXTRACT_AND_MAP = (Hook.EXTRACTOR, Hook.DATABASE)

SEMANTIC_EMBEDDINGS = Capability(
    name="semanticEmbeddings",
    hooks=EXTRACT_AND_MAP,
    entry_suffix="semantic-embeddings.json",
    media_types=IMAGE_MEDIA_TYPES,
    fields=(
        FieldPath("model", "plugin.inferenceEmbeddings.model"),
        FieldPath("version", "plugin.inferenceEmbeddings.version"),
    ),
    schema=EMBEDDINGS_SCHEMA,
    extract=embeddings,
)

OBJECT_DETECTION = Capability(
    name="objects",
    hooks=EXTRACT_AND_MAP,
    entry_suffix="objects.json",
    media_types=IMAGE_MEDIA_TYPES,
    fields=(
        FieldPath("model", "plugin.inferenceVision.objects.model"),
        FieldPath("data", "plugin.inferenceVision.objects.data"),
    ),
    schema=OBJECTS_SCHEMA,
    extract=objects,
)

FACE_DETECTION = Capability(
    name="faces",
    hooks=EXTRACT_AND_MAP,
    entry_suffix="faces.json",
    media_types=IMAGE_MEDIA_TYPES,
    fields=(
        FieldPath("descriptorModel", "plugin.inferenceVision.faces.descriptorModel"),
        FieldPath("data", "plugin.inferenceVision.faces.data"),
    ),
    schema=FACES_SCHEMA,
    extract=faces,
)

EMBEDDINGS_SERVICE = Service(
    name="inferenceEmbeddings",
    version="1.0.0",
    adapters=(Adapter.SIGLIP,),
    capabilities=(SEMANTIC_EMBEDDINGS,),
)

VISION_SERVICE = Service(
    name="inferenceVision",
    version="1.0.0",
    adapters=(Adapter.OBJECTS, Adapter.FACES),
    capabilities=(OBJECT_DETECTION, FACE_DETECTION),
)

SERVICES = {"embeddings": EMBEDDINGS_SERVICE, "vision": VISION_SERVICE}
