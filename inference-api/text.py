from collections.abc import Mapping, Sequence
from pathlib import Path
from threading import Lock
from time import monotonic
from typing import Protocol, cast

import cv2
import numpy as np
import numpy.typing as npt
import onnxruntime  # pyright: ignore[reportMissingTypeStubs]
import yaml
from PIL import Image

from config import (
    TEXT_DETECTOR_MODEL,
    TEXT_DETECTOR_REVISION,
    TEXT_RECOGNIZER_MODEL,
    TEXT_RECOGNIZER_REVISION,
    Settings,
)

type ImageArray = npt.NDArray[np.uint8]
type FloatArray = npt.NDArray[np.float32]

# The image limits OpenMP to two threads; ONNX Runtime has its own pool.
THREADS = 2
MAX_DETECT_SIDE = 1280
# The gallery allows 30 seconds for one request.
MAX_READ_SECONDS = 15.0

PIXEL_THRESHOLD = 0.3
MIN_LINE_SCORE = 0.6
UNCLIP_RATIO = 1.5
LINE_HEIGHT = 48
MAX_LINE_WIDTH = 3200
MIN_TEXT_SCORE = 0.7

DETECTOR_MEAN = np.array([0.485, 0.456, 0.406], dtype=np.float32)
DETECTOR_STD = np.array([0.229, 0.224, 0.225], dtype=np.float32)


class SessionInput(Protocol):
    @property
    def name(self) -> str: ...


class Session(Protocol):
    def get_inputs(self) -> Sequence[SessionInput]: ...

    def run(
        self, output_names: None, input_feed: Mapping[str, FloatArray]
    ) -> Sequence[FloatArray]: ...


class SessionOptions(Protocol):
    intra_op_num_threads: int
    enable_cpu_mem_arena: bool
    log_severity_level: int

    def add_session_config_entry(self, name: str, value: str) -> None: ...


def load_session(path: Path) -> Session:
    options = cast(
        SessionOptions,
        onnxruntime.SessionOptions(),  # pyright: ignore[reportUnknownMemberType]
    )
    options.intra_op_num_threads = THREADS
    options.enable_cpu_mem_arena = False
    options.log_severity_level = 3
    options.add_session_config_entry("session.intra_op.allow_spinning", "0")
    return cast(
        Session,
        onnxruntime.InferenceSession(path, options, providers=["CPUExecutionProvider"]),
    )


def load_characters(path: Path) -> list[str]:
    config = yaml.load(path.read_text(encoding="utf-8"), Loader=yaml.BaseLoader)
    return ["", *config["PostProcess"]["character_dict"], " "]


class Text:
    model_name = "pp-ocr"

    def __init__(
        self,
        detector: Session,
        recognizer: Session,
        characters: list[str],
        version: str,
    ) -> None:
        self.detector = detector
        self.recognizer = recognizer
        self.characters = characters
        self.version = version
        self._lock = Lock()

    @classmethod
    def load(cls, settings: Settings) -> "Text":
        recognizer = Path(settings.model_dir, "text-recognizer")
        return cls(
            load_session(Path(settings.model_dir, "text-detector", "inference.onnx")),
            load_session(recognizer / "inference.onnx"),
            load_characters(recognizer / "inference.yml"),
            f"{TEXT_DETECTOR_MODEL}@{TEXT_DETECTOR_REVISION}"
            f"+{TEXT_RECOGNIZER_MODEL}@{TEXT_RECOGNIZER_REVISION}",
        )

    def read(self, image: Image.Image) -> str:
        with self._lock:
            deadline = monotonic() + MAX_READ_SECONDS
            rgb = np.asarray(image, dtype=np.uint8)
            bgr = cast(ImageArray, cv2.cvtColor(rgb, cv2.COLOR_RGB2BGR))
            lines: list[str] = []
            for row in group_rows(self._detect(bgr)):
                if monotonic() > deadline:
                    break
                parts = [self._recognize(crop_line(bgr, box)) for box in row]
                line = " ".join(part for part in parts if part)
                if line:
                    lines.append(line)
            return "\n".join(lines)

    def _detect(self, image: ImageArray) -> list[FloatArray]:
        height, width = image.shape[:2]
        scale = min(1.0, MAX_DETECT_SIDE / max(height, width))
        size = tuple(max(32, round(side * scale / 32) * 32) for side in (width, height))
        pixels = cv2.resize(image, size).astype(np.float32) / 255
        pixels = (pixels - DETECTOR_MEAN) / DETECTOR_STD
        scores = run_model(self.detector, pixels)[0, 0]
        ratio = np.array([width / size[0], height / size[1]], dtype=np.float32)
        return [box * ratio for box in find_boxes(scores)]

    def _recognize(self, line: ImageArray) -> str:
        height, width = line.shape[:2]
        width = round(LINE_HEIGHT * width / height)
        width = min(MAX_LINE_WIDTH, max(LINE_HEIGHT, width))
        pixels = cv2.resize(line, (width, LINE_HEIGHT)).astype(np.float32)
        scores = run_model(self.recognizer, pixels / 127.5 - 1)[0]
        return decode_line(scores, self.characters)


def run_model(
    session: Session, pixels: npt.NDArray[np.float32 | np.float64]
) -> FloatArray:
    name = session.get_inputs()[0].name
    batch = pixels.transpose(2, 0, 1)[np.newaxis].astype(np.float32)
    return session.run(None, {name: batch})[0]


def find_boxes(scores: FloatArray) -> list[FloatArray]:
    mask = (scores > PIXEL_THRESHOLD).astype(np.uint8)
    contours, _ = cv2.findContours(mask, cv2.RETR_LIST, cv2.CHAIN_APPROX_SIMPLE)
    boxes: list[FloatArray] = []
    for contour in contours:
        center, (width, height), angle = cv2.minAreaRect(contour)
        if min(width, height) < 3:
            continue
        x, y, columns, rows = cv2.boundingRect(contour)
        inside = np.zeros((rows, columns), dtype=np.uint8)
        cv2.fillPoly(inside, [contour - [x, y]], 1)
        score = scores[y : y + rows, x : x + columns][inside == 1].mean()
        if score < MIN_LINE_SCORE:
            continue
        margin = width * height * UNCLIP_RATIO / (width + height)
        corners = cv2.boxPoints((center, (width + margin, height + margin), angle))
        boxes.append(order_corners(corners.astype(np.float32)))
    return boxes


def order_corners(corners: FloatArray) -> FloatArray:
    by_x = corners[np.argsort(corners[:, 0], kind="stable")]
    left = by_x[:2][np.argsort(by_x[:2, 1])]
    right = by_x[2:][np.argsort(by_x[2:, 1])]
    return np.array([left[0], right[0], right[1], left[1]], dtype=np.float32)


def group_rows(boxes: list[FloatArray]) -> list[list[FloatArray]]:
    rows: list[list[FloatArray]] = []
    for box in sorted(boxes, key=lambda box: float(box[:, 1].mean())):
        if rows:
            last = rows[-1][-1]
            distance = float(box[:, 1].mean() - last[:, 1].mean())
            if distance < float(last[3, 1] - last[0, 1]) / 2:
                rows[-1].append(box)
                continue
        rows.append([box])
    return [sorted(row, key=lambda box: float(box[0, 0])) for row in rows]


def crop_line(image: ImageArray, box: FloatArray) -> ImageArray:
    width = max(1, round(float(np.linalg.norm(box[1] - box[0]))))
    height = max(1, round(float(np.linalg.norm(box[3] - box[0]))))
    target = np.array(
        [[0, 0], [width, 0], [width, height], [0, height]], dtype=np.float32
    )
    line = cv2.warpPerspective(
        image,
        cv2.getPerspectiveTransform(box, target),
        (width, height),
        flags=cv2.INTER_CUBIC,
        borderMode=cv2.BORDER_REPLICATE,
    )
    if height >= 1.5 * width:
        line = cv2.rotate(line, cv2.ROTATE_90_COUNTERCLOCKWISE)
    return cast(ImageArray, line)


def decode_line(scores: FloatArray, characters: list[str]) -> str:
    indexes = scores.argmax(axis=1)
    is_new = np.concatenate(([True], indexes[1:] != indexes[:-1]))
    keep = (indexes != 0) & is_new
    labels = indexes[keep]
    if not labels.size or scores[keep, labels].mean() < MIN_TEXT_SCORE:
        return ""
    line = "".join(
        characters[index] for index in cast(list[int], labels.tolist())
    ).strip()
    return line if any(character.isalnum() for character in line) else ""
