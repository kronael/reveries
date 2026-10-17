from pathlib import Path

from config import Settings
from download_models import download_models


def get_settings() -> Settings:
    return Settings(
        model_dir=Path("/models"),
        siglip_model="google/siglip",
        siglip_revision="siglip-revision",
        object_model="facebook/detr",
        object_revision="object-revision",
        face_detector_model="opencv/yunet",
        face_detector_revision="detector-revision",
        face_recognizer_model="opencv/sface",
        face_recognizer_revision="recognizer-revision",
        host="127.0.0.1",
        port=3001,
        max_bytes=1024,
        max_pixels=1024,
        apps=("embeddings", "vision"),
    )


def test_downloads_pinned_models_and_only_runtime_face_assets() -> None:
    calls: list[dict[str, object]] = []

    def record_download(**kwargs: object) -> None:
        calls.append(kwargs)

    download_models(get_settings(), record_download)

    assert calls == [
        {
            "repo_id": "google/siglip",
            "revision": "siglip-revision",
            "local_dir": Path("/models/siglip"),
            "allow_patterns": None,
        },
        {
            "repo_id": "facebook/detr",
            "revision": "object-revision",
            "local_dir": Path("/models/objects"),
            "allow_patterns": None,
        },
        {
            "repo_id": "opencv/yunet",
            "revision": "detector-revision",
            "local_dir": Path("/models/face-detector"),
            "allow_patterns": ["face_detection_yunet_2023mar.onnx"],
        },
        {
            "repo_id": "opencv/sface",
            "revision": "recognizer-revision",
            "local_dir": Path("/models/face-recognizer"),
            "allow_patterns": ["face_recognition_sface_2021dec.onnx"],
        },
    ]
