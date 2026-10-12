import io
import re
import warnings
from dataclasses import dataclass, replace
from pathlib import Path

import pytest
from fastapi.testclient import TestClient
from PIL import Image

from config import Settings
from main import create_app
from routes import Models


@dataclass
class FakeSiglip:
    model_name: str = "siglip"
    version: str = "test-space"

    def embed_image(self, _: Image.Image) -> list[float]:
        return [0.6, 0.8]

    def embed_text(self, text: str) -> list[float]:
        if text == "explode":
            raise RuntimeError("model failed")
        return [0.6, 0.8]


@dataclass
class FakeDetector:
    model_name: str
    version: str
    result: list[dict[str, object]]
    runtime_model: str = "runtime/model"
    runtime_version: str = "runtime-revision"
    descriptor_model: str = "runtime/descriptor@descriptor-revision"

    def detect(self, _: Image.Image) -> list[dict[str, object]]:
        return self.result


def get_settings() -> Settings:
    return Settings(
        model_dir=Path("/unused"),
        siglip_model="test/siglip",
        siglip_revision="revision",
        object_model="test/objects",
        object_revision="revision",
        face_detector_model="test/detector",
        face_detector_revision="revision",
        face_recognizer_model="test/recognizer",
        face_recognizer_revision="revision",
        host="127.0.0.1",
        port=3001,
        max_bytes=1024 * 1024,
        max_pixels=1024 * 1024,
    )


def get_models(_: Settings) -> Models:
    return Models(
        siglip=FakeSiglip(),
        objects=FakeDetector(
            "cocossd",
            "mobilenet_v2",
            [{"bbox": [1.0, 2.0, 3.0, 4.0], "score": 0.9, "class": "cat"}],
        ),
        faces=FakeDetector(
            "face-api",
            "unused",
            [
                {
                    "alignedRect": {
                        "box": {"x": 1.0, "y": 2.0, "width": 3.0, "height": 4.0},
                        "score": 0.9,
                    },
                    "gender": "unknown",
                    "genderProbability": 0.0,
                    "age": 0.0,
                    "expressions": {"neutral": 1.0},
                    "descriptor": [0.6, 0.8],
                }
            ],
        ),
    )


def get_jpeg() -> bytes:
    output = io.BytesIO()
    Image.new("RGB", (8, 6), color="red").save(output, format="JPEG")
    return output.getvalue()


def get_png() -> bytes:
    output = io.BytesIO()
    Image.new("RGB", (8, 6), color="red").save(output, format="PNG")
    return output.getvalue()


def test_health_and_readiness() -> None:
    with TestClient(create_app(get_settings(), get_models)) as client:
        health = client.get("/health").json()
        assert health["health"] == "OK"
        assert isinstance(health["uptime"], int)
        assert client.get("/ready").json() == {"ready": "OK"}


def test_image_endpoints_preserve_legacy_shapes() -> None:
    image = get_jpeg()
    with TestClient(create_app(get_settings(), get_models)) as client:
        embeddings = client.post(
            "/embeddings",
            content=image,
            headers={"content-type": "image/jpeg"},
        )
        objects = client.post(
            "/objects",
            content=image,
            headers={"content-type": "image/jpeg"},
        )
        faces = client.post(
            "/faces",
            content=image,
            headers={"content-type": "image/jpeg"},
        )

    assert embeddings.status_code == 200
    assert embeddings.json()["data"] == [0.6, 0.8]
    assert embeddings.json()["model"] == "siglip"
    assert objects.json()["model"] == "cocossd"
    assert objects.json()["version"] == "mobilenet_v2"
    assert objects.json()["runtimeModel"] == "runtime/model"
    assert objects.json()["runtimeVersion"] == "runtime-revision"
    assert objects.json()["data"][0]["class"] == "cat"
    assert objects.json()["width"] == 8
    assert faces.json()["model"] == "face-api"
    assert "version" not in faces.json()
    assert faces.json()["runtimeModel"] == "runtime/model"
    assert faces.json()["runtimeVersion"] == "runtime-revision"
    assert faces.json()["descriptorModel"] == ("runtime/descriptor@descriptor-revision")
    assert faces.json()["data"][0]["alignedRect"]["score"] == 0.9
    assert faces.json()["height"] == 6


def test_text_embedding_shares_siglip_identity() -> None:
    with TestClient(create_app(get_settings(), get_models)) as client:
        response = client.post("/text-embed", json={"text": " red fox "})

    assert response.status_code == 200
    assert response.json() == {
        "model": "siglip",
        "version": "test-space",
        "created": response.json()["created"],
        "text": "red fox",
        "data": [0.6, 0.8],
    }
    assert re.fullmatch(
        r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z",
        response.json()["created"],
    )


def test_invalid_requests_have_stable_errors() -> None:
    with TestClient(create_app(get_settings(), get_models)) as client:
        text = client.post("/text-embed", json={"text": " "})
        image = client.post(
            "/embeddings",
            content=b"not-jpeg",
            headers={"content-type": "image/jpeg"},
        )
        disguised_png = client.post(
            "/embeddings",
            content=get_png(),
            headers={"content-type": "image/jpeg"},
        )
        media = client.post(
            "/embeddings",
            content=get_jpeg(),
            headers={"content-type": "image/png"},
        )

    assert text.status_code == 400
    assert text.json()["error"]["code"] == "invalid_request"
    assert image.status_code == 400
    assert image.json()["error"]["code"] == "invalid_image"
    assert disguised_png.status_code == 400
    assert disguised_png.json()["error"]["code"] == "invalid_image"
    assert media.status_code == 415
    assert media.json()["error"]["code"] == "unsupported_media_type"


def test_rejects_encoded_images_above_decoded_pixel_limit() -> None:
    settings = replace(get_settings(), max_pixels=40)
    with TestClient(create_app(settings, get_models)) as client:
        response = client.post(
            "/embeddings",
            content=get_jpeg(),
            headers={"content-type": "image/jpeg"},
        )

    assert response.status_code == 413
    assert response.json()["error"]["code"] == "image_too_large"


@pytest.mark.parametrize("dimension", [10000, 20000])
def test_rejects_jpeg_decompression_bombs(dimension: int) -> None:
    body = bytearray(get_jpeg())
    marker = body.index(b"\xff\xc0")
    body[marker + 5 : marker + 9] = dimension.to_bytes(2, "big") * 2
    with warnings.catch_warnings():
        warnings.simplefilter("error", Image.DecompressionBombWarning)
        with TestClient(
            create_app(get_settings(), get_models),
            raise_server_exceptions=False,
        ) as client:
            response = client.post(
                "/embeddings",
                content=bytes(body),
                headers={"content-type": "image/jpeg"},
            )

    assert response.status_code == 413
    assert response.json()["error"]["code"] == "image_too_large"


def test_rejects_a_jpeg_that_fails_during_decode() -> None:
    with TestClient(create_app(get_settings(), get_models)) as client:
        response = client.post(
            "/embeddings",
            content=get_jpeg()[:-2],
            headers={"content-type": "image/jpeg"},
        )

    assert response.status_code == 400
    assert response.json()["error"]["code"] == "invalid_image"


def test_inference_failures_do_not_leak_details() -> None:
    with TestClient(
        create_app(get_settings(), get_models),
        raise_server_exceptions=False,
    ) as client:
        response = client.post("/text-embed", json={"text": "explode"})

    assert response.status_code == 500
    assert response.json() == {
        "error": {
            "code": "inference_failed",
            "message": "Model inference failed",
        }
    }


def test_startup_failure_propagates() -> None:
    def fail(_: Settings) -> Models:
        raise RuntimeError("missing models")

    try:
        with TestClient(create_app(get_settings(), fail)):
            raise AssertionError("startup unexpectedly succeeded")
    except RuntimeError as exc:
        assert str(exc) == "missing models"
