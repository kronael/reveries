from collections.abc import Callable

from huggingface_hub import snapshot_download

from config import Settings, get_settings

type Download = Callable[..., object]


def download_models(
    settings: Settings,
    download_fn: Download | None = None,
) -> None:
    download_fn = download_fn or snapshot_download
    downloads = [
        (
            settings.siglip_model,
            settings.siglip_revision,
            settings.model_dir / "siglip",
            None,
        ),
        (
            settings.object_model,
            settings.object_revision,
            settings.model_dir / "objects",
            None,
        ),
        (
            settings.face_detector_model,
            settings.face_detector_revision,
            settings.model_dir / "face-detector",
            ["face_detection_yunet_2023mar.onnx"],
        ),
        (
            settings.face_recognizer_model,
            settings.face_recognizer_revision,
            settings.model_dir / "face-recognizer",
            ["face_recognition_sface_2021dec.onnx"],
        ),
        (
            settings.text_detector_model,
            settings.text_detector_revision,
            settings.model_dir / "text-detector",
            ["inference.onnx"],
        ),
        (
            settings.text_recognizer_model,
            settings.text_recognizer_revision,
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
