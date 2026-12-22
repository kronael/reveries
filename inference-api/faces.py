from pathlib import Path
from threading import Lock
from typing import cast

import cv2
import numpy as np
import numpy.typing as npt
from PIL import Image

from config import Settings

type ImageArray = npt.NDArray[np.uint8]
type FaceArray = npt.NDArray[np.float32]

# YuNet memory grows with the input area; 1280 px keeps a request near 0.5 GB.
MAX_DETECT_SIDE = 1280
PORTRAIT_DETECT_SIDE = 600

# Match the face score cutoff in go/internal/database/build.go.
MIN_FACE_SCORE = 0.7


class Faces:
    model_name = "face-api"

    def __init__(
        self,
        detector: cv2.FaceDetectorYN,
        recognizer: cv2.FaceRecognizerSF,
        version: str,
        runtime_model: str,
        runtime_version: str,
        descriptor_model: str,
    ) -> None:
        self.detector = detector
        self.recognizer = recognizer
        self.version = version
        self.runtime_model = runtime_model
        self.runtime_version = runtime_version
        self.descriptor_model = descriptor_model
        self._lock = Lock()

    @classmethod
    def load(cls, settings: Settings) -> "Faces":
        detector_path = cls._find_onnx(Path(settings.model_dir, "face-detector"))
        recognizer_path = cls._find_onnx(Path(settings.model_dir, "face-recognizer"))
        detector = cv2.FaceDetectorYN.create(
            str(detector_path),
            "",
            (320, 320),
            score_threshold=0.1,
            nms_threshold=0.3,
        )
        recognizer = cv2.FaceRecognizerSF.create(str(recognizer_path), "")
        return cls(
            detector,
            recognizer,
            "yunet-sface",
            f"{settings.face_detector_model}+{settings.face_recognizer_model}",
            f"detector/2:{settings.face_detector_revision}+{settings.face_recognizer_revision}",
            f"{settings.face_recognizer_model}@{settings.face_recognizer_revision}",
        )

    @staticmethod
    def _find_onnx(path: Path) -> Path:
        models = list(path.rglob("*.onnx"))
        if len(models) != 1:
            raise RuntimeError(f"expected one ONNX model below {path}")
        return models[0]

    def detect(self, image: Image.Image) -> list[dict[str, object]]:
        with self._lock:
            rgb = np.asarray(image, dtype=np.uint8)
            bgr = cast(ImageArray, cv2.cvtColor(rgb, cv2.COLOR_RGB2BGR))
            faces = self._detect_at_size(bgr, MAX_DETECT_SIDE)
            if not faces and max(image.size) > PORTRAIT_DETECT_SIDE:
                faces = self._detect_at_size(bgr, PORTRAIT_DETECT_SIDE)
            return faces

    def _detect_at_size(
        self, image: ImageArray, max_side: int
    ) -> list[dict[str, object]]:
        height, width = image.shape[:2]
        scale = min(1.0, max_side / max(height, width))
        small = image
        if scale < 1.0:
            size = (max(1, round(width * scale)), max(1, round(height * scale)))
            small = cv2.resize(image, size, interpolation=cv2.INTER_AREA)
        self.detector.setInputSize((small.shape[1], small.shape[0]))
        _, detected = self.detector.detect(small)
        faces = cast(FaceArray | None, detected)
        if faces is None:
            return []
        faces[:, :-1] /= scale
        return [
            self._map_face(image, face)
            for face in faces
            if float(face[-1]) >= MIN_FACE_SCORE
        ]

    def _map_face(
        self,
        image: ImageArray,
        face: FaceArray,
    ) -> dict[str, object]:
        aligned = cast(ImageArray, self.recognizer.alignCrop(image, face))
        features = cast(FaceArray, self.recognizer.feature(aligned))
        descriptor = features.flatten()
        norm = float(np.linalg.norm(descriptor))
        if norm:
            descriptor = descriptor / norm
        x = float(face[0])
        y = float(face[1])
        width = float(face[2])
        height = float(face[3])
        score = float(face[-1])
        points = [
            {"x": float(face[index]), "y": float(face[index + 1])}
            for index in range(4, 14, 2)
        ]
        return {
            "alignedRect": {
                "box": {
                    "x": x,
                    "y": y,
                    "width": width,
                    "height": height,
                },
                "score": score,
            },
            "landmarks": {
                "positions": points,
                "leftEye": points[:1],
                "leftEyeBrow": [],
                "rightEye": points[1:2],
                "rightEyeBrow": [],
                "mouth": points[3:5],
                "nose": points[2:3],
                "jawOutline": [],
                "refPointsForAlignment": points,
            },
            "descriptor": [float(value) for value in descriptor],
        }
