from collections.abc import Callable

from huggingface_hub import snapshot_download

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
    get_settings,
)

type Download = Callable[..., object]


def download_models(
    settings: Settings,
    download_fn: Download | None = None,
) -> None:
    download_fn = download_fn or snapshot_download
    downloads = [
        (
            SIGLIP_MODEL,
            SIGLIP_REVISION,
            settings.model_dir / "siglip",
            None,
        ),
        (
            OBJECT_MODEL,
            OBJECT_REVISION,
            settings.model_dir / "objects",
            None,
        ),
        (
            FACE_DETECTOR_MODEL,
            FACE_DETECTOR_REVISION,
            settings.model_dir / "face-detector",
            ["face_detection_yunet_2023mar.onnx"],
        ),
        (
            FACE_RECOGNIZER_MODEL,
            FACE_RECOGNIZER_REVISION,
            settings.model_dir / "face-recognizer",
            ["face_recognition_sface_2021dec.onnx"],
        ),
        (
            TEXT_DETECTOR_MODEL,
            TEXT_DETECTOR_REVISION,
            settings.model_dir / "text-detector",
            ["inference.onnx"],
        ),
        (
            TEXT_RECOGNIZER_MODEL,
            TEXT_RECOGNIZER_REVISION,
            settings.model_dir / "text-recognizer",
            ["inference.onnx", "inference.yml"],
        ),
    ]
    for repo, revision, path, allow_patterns in downloads:
        download_fn(
            repo_id=repo,
            revision=revision,
            local_dir=path,
            allow_patterns=allow_patterns,
        )


def main() -> None:
    settings = get_settings()
    download_models(settings)


if __name__ == "__main__":
    main()
