from pathlib import Path
from threading import Lock
from typing import cast

import cv2
import numpy as np
import numpy.typing as npt
from PIL import Image

from config import (
    FACE_DETECTOR_MODEL,
    FACE_DETECTOR_REVISION,
    FACE_RECOGNIZER_MODEL,
    FACE_RECOGNIZER_REVISION,
    Settings,
)

type ImageArray = npt.NDArray[np.uint8]
type FaceArray = npt.NDArray[np.float32]

# With a 1280 px preview a faces request takes the vision app to 0.85 GB; its
# object and text requests peak higher, at 1.3 GB.

# YuNet misses small faces on a small picture and large faces on a large one.
LARGE_DETECT_SIDE = 1600
SMALL_DETECT_SIDE = 600

MIN_FACE_SCORE = 0.75
MAX_FACE_OVERLAP = 0.3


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
            f"{FACE_DETECTOR_MODEL}+{FACE_RECOGNIZER_MODEL}",
            f"detector/3:{FACE_DETECTOR_REVISION}+{FACE_RECOGNIZER_REVISION}",
            f"{FACE_RECOGNIZER_MODEL}@{FACE_RECOGNIZER_REVISION}",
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
            faces = self._join_faces(
                np.concatenate(
                    [
                        self._detect_at_size(bgr, LARGE_DETECT_SIDE),
                        self._detect_at_size(
                            bgr, min(SMALL_DETECT_SIDE, max(image.size))
                        ),
                    ]
                )
            )
            return [self._map_face(bgr, face) for face in faces]

    def _detect_at_size(self, image: ImageArray, side: int) -> FaceArray:
        height, width = image.shape[:2]
        scale = side / max(height, width)
        resized = image
        if scale != 1.0:
            size = (max(1, round(width * scale)), max(1, round(height * scale)))
            method = cv2.INTER_AREA if scale < 1.0 else cv2.INTER_LINEAR
            resized = cv2.resize(image, size, interpolation=method)
        self.detector.setInputSize((resized.shape[1], resized.shape[0]))
        _, detected = self.detector.detect(resized)
        faces = cast(FaceArray | None, detected)
        if faces is None:
            return np.empty((0, 15), dtype=np.float32)
        faces[:, :-1] /= scale
        return faces[faces[:, -1] >= MIN_FACE_SCORE]

    def _join_faces(self, faces: FaceArray) -> FaceArray:
        if not len(faces):
            return faces
        kept = cv2.dnn.NMSBoxes(
            faces[:, :4].tolist(), faces[:, -1].tolist(), 0.0, MAX_FACE_OVERLAP
        )
        return faces[np.asarray(kept).ravel()]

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
