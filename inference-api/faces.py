from pathlib import Path
from threading import Lock

import cv2
import numpy as np
from PIL import Image

from config import Settings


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
            top_k=10,
        )
        recognizer = cv2.FaceRecognizerSF.create(str(recognizer_path), "")
        return cls(
            detector,
            recognizer,
            "yunet-sface",
            f"{settings.face_detector_model}+{settings.face_recognizer_model}",
            f"{settings.face_detector_revision}+{settings.face_recognizer_revision}",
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
            bgr = cv2.cvtColor(rgb, cv2.COLOR_RGB2BGR)
            self.detector.setInputSize((image.width, image.height))
            _, faces = self.detector.detect(bgr)
            if faces is None:
                return []
            return [self._map_face(bgr, face) for face in faces]

    def _map_face(
        self,
        image: np.ndarray,
        face: np.ndarray,
    ) -> dict[str, object]:
        aligned = self.recognizer.alignCrop(image, face)
        descriptor = self.recognizer.feature(aligned).flatten()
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
            "gender": "unknown",
            "genderProbability": 0.0,
            "age": 0.0,
            "expressions": {
                "neutral": 1.0,
                "happy": 0.0,
                "sad": 0.0,
                "angry": 0.0,
                "fearful": 0.0,
                "disgusted": 0.0,
                "surprised": 0.0,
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
            "descriptor": descriptor.tolist(),
        }
