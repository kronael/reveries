import io
from pathlib import Path

from fastapi.testclient import TestClient
from PIL import Image
from test_api import FakeDetector, FakeSiglip, FakeText, get_settings

from main import create_app
from routes import Models
from services import EMBEDDINGS_SERVICE, VISION_SERVICE, Adapter, get_installed


def get_embeddings_models(_: object) -> Models:
    return Models(siglip=FakeSiglip())


def get_vision_models(_: object) -> Models:
    return Models(
        objects=FakeDetector(
            "cocossd",
            "mobilenet_v2",
            [{"bbox": [1.0, 2.0, 3.0, 4.0], "score": 0.9, "class": "cat"}],
        ),
        faces=FakeDetector("face-api", "unused", []),
        text=FakeText(),
    )


def get_jpeg() -> bytes:
    output = io.BytesIO()
    Image.new("RGB", (8, 6), color="red").save(output, format="JPEG")
    return output.getvalue()


def embeddings_client() -> TestClient:
    return TestClient(
        create_app(get_settings(), get_embeddings_models, EMBEDDINGS_SERVICE)
    )


def vision_client() -> TestClient:
    return TestClient(create_app(get_settings(), get_vision_models, VISION_SERVICE))


def test_descriptor_carries_every_registration_detail() -> None:
    with embeddings_client() as client:
        descriptor = client.get("/plugin.json").json()

    assert descriptor["name"] == "inferenceEmbeddings"
    assert descriptor["version"] == "1.0.0"
    assert descriptor["apiVersion"] == "1.0"
    capability = descriptor["capabilities"][0]
    assert capability["name"] == "semanticEmbeddings"
    assert capability["hooks"] == ["extractor", "database"]
    assert capability["entrySuffix"] == "semantic-embeddings.json"
    assert capability["mediaTypes"] == ["image", "rawImage"]
    assert capability["fields"][0] == {
        "from": "model",
        "to": "plugin.inferenceEmbeddings.model",
    }


def test_vision_declares_three_capabilities() -> None:
    with vision_client() as client:
        descriptor = client.get("/plugin.json").json()

    assert descriptor["name"] == "inferenceVision"
    assert descriptor["version"] == "1.3.0"
    assert [c["name"] for c in descriptor["capabilities"]] == [
        "objects",
        "faces",
        "text",
    ]
    assert [c["entrySuffix"] for c in descriptor["capabilities"]] == [
        "objects.json",
        "faces.json",
        "text.json",
    ]
    assert [c["previewSize"] for c in descriptor["capabilities"]] == [800, 1280, 1920]


def test_vision_without_text_models_declares_what_it_declared_before(
    tmp_path: Path,
) -> None:
    service = get_installed(VISION_SERVICE, tmp_path)

    assert service.adapters == (Adapter.OBJECTS, Adapter.FACES)
    assert [c.name for c in service.capabilities] == ["objects", "faces"]

    Path(tmp_path, "text-recognizer").mkdir()
    assert get_installed(VISION_SERVICE, tmp_path) == VISION_SERVICE
    assert get_installed(EMBEDDINGS_SERVICE, tmp_path) == EMBEDDINGS_SERVICE


def test_extract_selects_the_named_capability() -> None:
    image = get_jpeg()
    with vision_client() as client:
        objects = client.post(
            "/extract?capability=objects",
            content=image,
            headers={"content-type": "image/jpeg"},
        )
        faces = client.post(
            "/extract?capability=faces",
            content=image,
            headers={"content-type": "image/jpeg"},
        )

        text = client.post(
            "/extract?capability=text",
            content=image,
            headers={"content-type": "image/jpeg"},
        )

    assert text.json()["model"] == "pp-ocr"
    assert text.json()["version"] == "test-text"
    assert text.json()["data"] == "PRAHA\nHLAVNÍ NÁDRAŽÍ"
    assert objects.json()["model"] == "cocossd"
    assert objects.json()["data"][0]["class"] == "cat"
    assert faces.json()["model"] == "face-api"


def test_a_single_capability_service_ignores_the_parameter() -> None:
    with embeddings_client() as client:
        response = client.post(
            "/extract",
            content=get_jpeg(),
            headers={"content-type": "image/jpeg"},
        )
        schema = client.get("/extract.schema.json").json()

    assert response.json()["data"] == [0.6, 0.8]
    assert schema["required"] == ["srcSha1sum", "model", "version", "created", "data"]


def test_a_multi_capability_service_requires_the_parameter() -> None:
    with vision_client() as client:
        missing = client.get("/extract.schema.json")
        unknown = client.get("/extract.schema.json?capability=colour")
        objects = client.get("/extract.schema.json?capability=objects")

    assert missing.status_code == 400
    assert missing.json()["error"]["code"] == "capability_required"
    assert unknown.status_code == 404
    assert unknown.json()["error"]["code"] == "unknown_capability"
    assert objects.json()["properties"]["width"] == {"type": "integer"}


def test_a_service_refuses_a_capability_it_has_no_model_for() -> None:
    with embeddings_client() as client:
        response = client.post(
            "/objects",
            content=get_jpeg(),
            headers={"content-type": "image/jpeg"},
        )

    assert response.status_code == 503
    assert response.json()["error"]["code"] == "capability_not_served"
