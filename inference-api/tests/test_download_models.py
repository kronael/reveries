from pathlib import Path

from config import (
    FACE_DETECTOR_MODEL,
    FACE_DETECTOR_REVISION,
    FACE_RECOGNIZER_MODEL,
    FACE_RECOGNIZER_REVISION,
    OBJECT_MODEL,
    OBJECT_REVISION,
    SIGLIP_MODEL,
    SIGLIP_REVISION,
    TEXT_DETECTOR_MODEL,
    TEXT_DETECTOR_REVISION,
    TEXT_RECOGNIZER_MODEL,
    TEXT_RECOGNIZER_REVISION,
    Settings,
)
from download_models import download_models


def get_settings() -> Settings:
    return Settings(
        model_dir=Path("/models"),
        host="127.0.0.1",
        port=3001,
        max_bytes=1024,
        max_pixels=1024,
    )


def test_downloads_pinned_models_and_only_runtime_assets() -> None:
    calls: list[dict[str, object]] = []

    def record_download(**kwargs: object) -> None:
        calls.append(kwargs)

    download_models(get_settings(), record_download)

    assert calls == [
        {
            "repo_id": SIGLIP_MODEL,
            "revision": SIGLIP_REVISION,
            "local_dir": Path("/models/siglip"),
            "allow_patterns": None,
        },
        {
            "repo_id": OBJECT_MODEL,
            "revision": OBJECT_REVISION,
            "local_dir": Path("/models/objects"),
            "allow_patterns": None,
        },
        {
            "repo_id": FACE_DETECTOR_MODEL,
            "revision": FACE_DETECTOR_REVISION,
            "local_dir": Path("/models/face-detector"),
            "allow_patterns": ["face_detection_yunet_2023mar.onnx"],
        },
        {
            "repo_id": FACE_RECOGNIZER_MODEL,
            "revision": FACE_RECOGNIZER_REVISION,
            "local_dir": Path("/models/face-recognizer"),
            "allow_patterns": ["face_recognition_sface_2021dec.onnx"],
        },
        {
            "repo_id": TEXT_DETECTOR_MODEL,
            "revision": TEXT_DETECTOR_REVISION,
            "local_dir": Path("/models/text-detector"),
            "allow_patterns": ["inference.onnx"],
        },
        {
            "repo_id": TEXT_RECOGNIZER_MODEL,
            "revision": TEXT_RECOGNIZER_REVISION,
            "local_dir": Path("/models/text-recognizer"),
            "allow_patterns": ["inference.onnx", "inference.yml"],
        },
    ]
