import io
import json
import math
import resource
from pathlib import Path

from conftest import load_jpeg, verify_model
from fastapi.testclient import TestClient
from PIL import Image, ImageDraw, ImageFont

from config import (
    FACE_DETECTOR_REVISION,
    FACE_RECOGNIZER_MODEL,
    FACE_RECOGNIZER_REVISION,
    OBJECT_REVISION,
    TEXT_DETECTOR_REVISION,
    TEXT_RECOGNIZER_REVISION,
    Settings,
)
from main import create_app
from services import VISION_SERVICE


def test_pinned_vision_routes_detect_real_subjects_and_preserve_empty_results(
    settings: Settings, corpus: tuple[Path, dict]
) -> None:
    verify_model(settings.model_dir / "objects", OBJECT_REVISION, "model.safetensors")
    verify_model(
        settings.model_dir / "face-detector",
        FACE_DETECTOR_REVISION,
        "face_detection_yunet_2023mar.onnx",
    )
    verify_model(
        settings.model_dir / "face-recognizer",
        FACE_RECOGNIZER_REVISION,
        "face_recognition_sface_2021dec.onnx",
    )
    verify_model(
        settings.model_dir / "text-detector",
        TEXT_DETECTOR_REVISION,
        "inference.onnx",
    )
    verify_model(
        settings.model_dir / "text-recognizer",
        TEXT_RECOGNIZER_REVISION,
        "inference.onnx",
    )
    root, manifest = corpus
    output = io.BytesIO()
    Image.new("RGB", (320, 320), "black").save(output, format="JPEG")
    headers = {"content-type": "image/jpeg"}
    with TestClient(create_app(settings, service=VISION_SERVICE)) as client:
        assert client.get("/ready").json() == {"ready": "OK"}
        objects = client.post(
            "/objects",
            content=load_jpeg(root / manifest["positive_object"]),
            headers=headers,
        )
        assert objects.status_code == 200, objects.text
        detections = objects.json()
        assert detections["runtimeVersion"] == OBJECT_REVISION
        assert any(
            item["class"] == "cat" and item["score"] > 0.6
            for item in detections["data"]
        )
        empty_objects = client.post(
            "/objects", content=output.getvalue(), headers=headers
        )
        assert empty_objects.status_code == 200, empty_objects.text
        assert empty_objects.json()["data"] == []
        with Image.open(root / manifest["positive_face"]) as image:
            face = image.convert("RGB").crop(tuple(manifest["face_crop"]))
            face = face.resize((face.width * 2, face.height * 2))
            face_body = io.BytesIO()
            face.save(face_body, format="JPEG")
        faces = client.post("/faces", content=face_body.getvalue(), headers=headers)
        assert faces.status_code == 200, faces.text
        face_data = faces.json()
        assert (
            face_data["descriptorModel"]
            == f"{FACE_RECOGNIZER_MODEL}@{FACE_RECOGNIZER_REVISION}"
        )
        assert any(item["alignedRect"]["score"] >= 0.7 for item in face_data["data"])
        for item in face_data["data"]:
            vector = item["descriptor"]
            assert len(vector) == 128
            assert all(math.isfinite(value) for value in vector)
            assert math.isclose(
                sum(value * value for value in vector), 1.0, abs_tol=1e-5
            )
            assert not {
                "age",
                "gender",
                "genderProbability",
                "expressions",
            }.intersection(item)
        empty_faces = client.post("/faces", content=output.getvalue(), headers=headers)
        assert empty_faces.status_code == 200, empty_faces.text
        assert empty_faces.json()["data"] == []
        contract = client.post(
            "/extract?capability=faces", content=output.getvalue(), headers=headers
        )
        assert contract.status_code == 200, contract.text
        assert contract.json()["data"] == []
        sign = Image.new("RGB", (900, 300), "white")
        draw = ImageDraw.Draw(sign)
        font = ImageFont.load_default(64)
        draw.text((40, 40), "HLAVNI NADRAZI", fill="black", font=font)
        draw.text((40, 160), "Total 249,50", fill="black", font=font)
        sign_body = io.BytesIO()
        sign.save(sign_body, format="JPEG")
        text = client.post(
            "/extract?capability=text", content=sign_body.getvalue(), headers=headers
        )
        assert text.status_code == 200, text.text
        assert text.json()["data"] == "HLAVNI NADRAZI\nTotal 249,50"
        empty_text = client.post(
            "/extract?capability=text", content=output.getvalue(), headers=headers
        )
        assert empty_text.status_code == 200, empty_text.text
        assert empty_text.json()["data"] == ""
    print(
        json.dumps(
            {
                "adapter": "vision",
                "objects": len(detections["data"]),
                "faces": len(face_data["data"]),
                "peak_rss_kib": resource.getrusage(resource.RUSAGE_SELF).ru_maxrss,
            }
        )
    )
