"""The pinned offline inference image serves real normalized results."""

import hashlib
import io
import json
import math
import os
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any

from PIL import Image, ImageDraw, ImageFont, ImageOps

BASE_URL = "http://127.0.0.1:49180"
SIGLIP_MODEL = "google/siglip-base-patch16-256"
SIGLIP_REVISION = "b078df89e446d623010d890864d4207fe6399f61"
OBJECT_MODEL = "facebook/detr-resnet-50"
OBJECT_REVISION = "1d5f47bd3bdd2c4bbfa585418ffe6da5028b4c0b"
FACE_DETECTOR_MODEL = "opencv/face_detection_yunet"
FACE_DETECTOR_REVISION = "3cc26e7f1014a5ee5d74a42acee58bafc9d0a310"
FACE_RECOGNIZER_MODEL = "opencv/face_recognition_sface"
FACE_RECOGNIZER_REVISION = "3d7082438a6e4551e840c9b2bb60b71e8da4b524"
TEXT_DETECTOR_MODEL = "PaddlePaddle/PP-OCRv6_tiny_det_onnx"
TEXT_DETECTOR_REVISION = "2ba1506c0380b8f0b03dd142459aac66d4421f6c"
TEXT_RECOGNIZER_MODEL = "PaddlePaddle/latin_PP-OCRv5_mobile_rec_onnx"
TEXT_RECOGNIZER_REVISION = "89d3a50e2c27e2e7cceeab0e944c25c807d5db4f"


def get_json(
    path: str,
    body: bytes | None = None,
    content_type: str | None = None,
) -> dict[str, Any]:
    headers = {"content-type": content_type} if content_type else {}
    method = "POST" if body is not None else "GET"
    request = urllib.request.Request(
        f"{BASE_URL}{path}",
        data=body,
        headers=headers,
        method=method,
    )
    timeout = int(os.environ.get("IMAGE_TEST_TIMEOUT_SECONDS", "120"))
    with urllib.request.urlopen(request, timeout=timeout) as response:
        assert response.status == 200, f"{path} returned {response.status}"
        document = json.load(response)
    assert isinstance(document, dict), f"{path} did not return an object"
    return document


def seconds_since_container_start() -> float:
    """Age of PID 1, the container's init process, from /proc."""
    stat = Path("/proc/1/stat").read_text()
    started = int(stat.rsplit(")", 1)[1].split()[19]) / os.sysconf("SC_CLK_TCK")
    return float(Path("/proc/uptime").read_text().split()[0]) - started


def wait_ready() -> float:
    timeout = int(os.environ.get("IMAGE_TEST_TIMEOUT_SECONDS", "120"))
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            assert get_json("/ready") == {"ready": "OK"}
            return seconds_since_container_start()
        except (AssertionError, OSError, urllib.error.URLError):
            time.sleep(0.5)
    raise AssertionError("readiness timed out")


def verify_asset(path: Path, revision: str, filename: str, checksum: str) -> None:
    metadata = path / ".cache/huggingface/download" / f"{filename}.metadata"
    commit, *_ = metadata.read_text().splitlines()
    assert commit == revision, f"wrong model revision below {path}"
    with (path / filename).open("rb") as asset:
        actual = hashlib.file_digest(asset, "sha256").hexdigest()
    assert actual == checksum, f"wrong model checksum below {path}"


def verify_runtime_assets() -> None:
    assert os.geteuid() != 0
    assert os.environ["HF_HUB_OFFLINE"] == "1"
    assert os.environ["TRANSFORMERS_OFFLINE"] == "1"
    notice = Path("NOTICE").read_text()
    assert Path("LICENSE").stat().st_size > 0
    assert Path("licenses/models-Apache-2.0.txt").stat().st_size > 0
    assert Path("licenses/yunet-MIT.txt").stat().st_size > 0
    verify_asset(
        Path("/models/siglip"),
        SIGLIP_REVISION,
        "model.safetensors",
        "f0cee7c815135c44a515eff72ab3040499744920442bc25567cd04efc93f8f65",
    )
    verify_asset(
        Path("/models/objects"),
        OBJECT_REVISION,
        "model.safetensors",
        "830f5e2eeaada8c8c8281779dcc8ab12833972eb8514ed0a35be6c1d4420ad81",
    )
    verify_asset(
        Path("/models/face-detector"),
        FACE_DETECTOR_REVISION,
        "face_detection_yunet_2023mar.onnx",
        "8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4",
    )
    verify_asset(
        Path("/models/face-recognizer"),
        FACE_RECOGNIZER_REVISION,
        "face_recognition_sface_2021dec.onnx",
        "0ba9fbfa01b5270c96627c4ef784da859931e02f04419c829e83484087c34e79",
    )
    verify_asset(
        Path("/models/text-detector"),
        TEXT_DETECTOR_REVISION,
        "inference.onnx",
        "193bab7a04fca699a6c82e6abb5b81bdb28177f0abd4062552b04908dafb19f8",
    )
    verify_asset(
        Path("/models/text-recognizer"),
        TEXT_RECOGNIZER_REVISION,
        "inference.onnx",
        "7888113072263cb471b93f66dd5e2ad70548dc526fa1ace760d0d973dd121498",
    )
    for revision in (
        SIGLIP_REVISION,
        OBJECT_REVISION,
        FACE_DETECTOR_REVISION,
        FACE_RECOGNIZER_REVISION,
        TEXT_DETECTOR_REVISION,
        TEXT_RECOGNIZER_REVISION,
    ):
        assert revision in notice


def load_manifest() -> tuple[Path, dict[str, Any]]:
    corpus = Path("/work/corpus")
    manifest = json.loads(Path("/work/corpus.json").read_text())
    assert len(manifest["photos"]) == 176
    return corpus, manifest


def load_photo(
    corpus: Path,
    manifest: dict[str, Any],
    name: str,
    crop: list[int] | None = None,
) -> bytes:
    photo = next(item for item in manifest["photos"] if item["file"] == name)
    path = corpus / name
    data = path.read_bytes()
    assert hashlib.sha256(data).hexdigest() == photo["sha256"]
    with Image.open(io.BytesIO(data)) as source:
        image = ImageOps.exif_transpose(source).convert("RGB")
        if crop is None:
            image.thumbnail((800, 800))
        else:
            assert len(crop) == 4
            left = crop[0]
            upper = crop[1]
            right = crop[2]
            lower = crop[3]
            image = image.crop((left, upper, right, lower))
            image = image.resize((image.width * 2, image.height * 2))
        output = io.BytesIO()
        image.save(output, format="JPEG", quality=85)
    return output.getvalue()


def get_empty_photo() -> bytes:
    output = io.BytesIO()
    Image.new("RGB", (320, 320), "black").save(output, format="JPEG")
    return output.getvalue()


def get_sign_photo() -> bytes:
    image = Image.new("RGB", (900, 300), "white")
    draw = ImageDraw.Draw(image)
    font = ImageFont.load_default(64)
    draw.text((40, 40), "HLAVNI NADRAZI", fill="black", font=font)
    draw.text((40, 160), "Total 249,50", fill="black", font=font)
    output = io.BytesIO()
    image.save(output, format="JPEG", quality=85)
    return output.getvalue()


def assert_vector(vector: object, dimensions: int) -> None:
    assert isinstance(vector, list)
    assert len(vector) == dimensions
    assert all(
        isinstance(value, int | float)
        and not isinstance(value, bool)
        and math.isfinite(value)
        for value in vector
    )
    norm = math.fsum(float(value) * float(value) for value in vector)
    assert math.isclose(norm, 1.0, abs_tol=1e-5)


def verify_embeddings(corpus: Path, manifest: dict[str, Any]) -> dict[str, object]:
    descriptor = get_json("/embeddings/plugin.json")
    assert descriptor["name"] == "inferenceEmbeddings"
    assert descriptor["version"] == "1.0.0"
    assert descriptor["apiVersion"] == "1.0"
    capabilities = descriptor["capabilities"]
    assert isinstance(capabilities, list)
    assert [item["name"] for item in capabilities] == ["semanticEmbeddings"]
    assert [item["entrySuffix"] for item in capabilities] == [
        "semantic-embeddings.json"
    ]
    name = manifest["positive_object"]
    body = load_photo(corpus, manifest, name)
    document = get_json(
        "/embeddings/extract?capability=semanticEmbeddings",
        body,
        "image/jpeg",
    )
    identity = f"{SIGLIP_MODEL}@{SIGLIP_REVISION}"
    assert document["srcSha1sum"] == hashlib.sha1(body).hexdigest()
    assert document["model"] == "siglip"
    assert document["version"] == identity
    assert_vector(document["data"], 768)
    text = json.dumps({"text": " cat "}).encode()
    prepared = get_json("/embeddings/text-embed", text, "application/json")
    assert prepared["text"] == "cat"
    assert prepared["model"] == "siglip"
    assert prepared["version"] == identity
    assert_vector(prepared["data"], 768)
    return {"image": name, "dimensions": 768}


def verify_vision(corpus: Path, manifest: dict[str, Any]) -> dict[str, object]:
    descriptor = get_json("/vision/plugin.json")
    assert descriptor["name"] == "inferenceVision"
    assert descriptor["version"] == "1.3.0"
    assert descriptor["apiVersion"] == "1.0"
    capabilities = descriptor["capabilities"]
    assert isinstance(capabilities, list)
    assert [item["name"] for item in capabilities] == [
        "objects",
        "faces",
        "text",
    ]
    assert [item["entrySuffix"] for item in capabilities] == [
        "objects.json",
        "faces.json",
        "text.json",
    ]
    cat_name = manifest["positive_object"]
    cat = load_photo(corpus, manifest, cat_name)
    objects = get_json("/vision/extract?capability=objects", cat, "image/jpeg")
    assert objects["srcSha1sum"] == hashlib.sha1(cat).hexdigest()
    assert objects["model"] == "cocossd"
    assert objects["version"] == "mobilenet_v2"
    assert objects["runtimeModel"] == OBJECT_MODEL
    assert objects["runtimeVersion"] == OBJECT_REVISION
    detections = objects["data"]
    assert isinstance(detections, list)
    cats = [
        item for item in detections if item["class"] == "cat" and item["score"] > 0.6
    ]
    assert cats, "the pinned object model did not find the known cat"
    empty = get_empty_photo()
    empty_objects = get_json(
        "/vision/extract?capability=objects",
        empty,
        "image/jpeg",
    )
    assert empty_objects["data"] == []
    face_name = manifest["positive_face"]
    face = load_photo(corpus, manifest, face_name, manifest["face_crop"])
    faces = get_json("/vision/extract?capability=faces", face, "image/jpeg")
    assert faces["srcSha1sum"] == hashlib.sha1(face).hexdigest()
    runtime_model = f"{FACE_DETECTOR_MODEL}+{FACE_RECOGNIZER_MODEL}"
    runtime_version = f"detector/3:{FACE_DETECTOR_REVISION}+{FACE_RECOGNIZER_REVISION}"
    descriptor_model = f"{FACE_RECOGNIZER_MODEL}@{FACE_RECOGNIZER_REVISION}"
    assert faces["model"] == "face-api"
    assert "version" not in faces
    assert faces["runtimeModel"] == runtime_model
    assert faces["runtimeVersion"] == runtime_version
    assert faces["descriptorModel"] == descriptor_model
    face_data = faces["data"]
    assert isinstance(face_data, list)
    assert any(item["alignedRect"]["score"] >= 0.7 for item in face_data)
    demographics = {"age", "gender", "genderProbability", "expressions"}
    for item in face_data:
        assert_vector(item["descriptor"], 128)
        assert not demographics.intersection(item)
    empty_faces = get_json(
        "/vision/extract?capability=faces",
        empty,
        "image/jpeg",
    )
    assert empty_faces["data"] == []
    sign = get_sign_photo()
    text = get_json("/vision/extract?capability=text", sign, "image/jpeg")
    assert text["srcSha1sum"] == hashlib.sha1(sign).hexdigest()
    assert text["model"] == "pp-ocr"
    assert text["version"] == (
        f"{TEXT_DETECTOR_MODEL}@{TEXT_DETECTOR_REVISION}"
        f"+{TEXT_RECOGNIZER_MODEL}@{TEXT_RECOGNIZER_REVISION}"
    )
    assert text["data"] == "HLAVNI NADRAZI\nTotal 249,50"
    empty_text = get_json("/vision/extract?capability=text", empty, "image/jpeg")
    assert empty_text["data"] == ""
    return {
        "cat": cat_name,
        "cat_score": max(item["score"] for item in cats),
        "face": face_name,
        "faces": len(face_data),
        "descriptor_dimensions": 128,
    }


def main() -> None:
    verify_runtime_assets()
    corpus, manifest = load_manifest()
    ready_seconds = wait_ready()
    assert get_json("/health")["health"] == "OK"
    assert get_json("/embeddings/ready") == {"ready": "OK"}
    assert get_json("/vision/ready") == {"ready": "OK"}
    result = {
        "ready_seconds": round(ready_seconds, 1),
        "embeddings": verify_embeddings(corpus, manifest),
        "vision": verify_vision(corpus, manifest),
    }
    print(json.dumps(result, sort_keys=True), flush=True)


if __name__ == "__main__":
    main()
