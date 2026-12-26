import os
from dataclasses import dataclass
from pathlib import Path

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


@dataclass(frozen=True, slots=True)
class Settings:
    model_dir: Path
    host: str
    port: int
    max_bytes: int
    max_pixels: int


def get_settings() -> Settings:
    return Settings(
        model_dir=Path(os.environ.get("MODEL_DIR", "/models")),
        host=os.environ.get("HOST", "0.0.0.0"),
        port=int(os.environ.get("PORT", "3001")),
        max_bytes=int(os.environ.get("MAX_BYTES", str(8 * 1024 * 1024))),
        max_pixels=int(os.environ.get("MAX_PIXELS", "40000000")),
    )
