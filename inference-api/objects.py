import ctypes
from collections.abc import Mapping
from pathlib import Path
from threading import Lock
from typing import Protocol, Self, TypedDict, cast

import torch
from PIL import Image
from transformers import AutoImageProcessor, AutoModelForObjectDetection

from config import OBJECT_MODEL, OBJECT_REVISION, Settings
from model_utils import LocalModelClass, LocalModelFactory, map_object_detections


class ObjectDetectionOutput(Protocol):
    logits: torch.Tensor
    pred_boxes: torch.Tensor


class ObjectDetectionResult(TypedDict):
    scores: torch.Tensor
    labels: torch.Tensor
    boxes: torch.Tensor


class ObjectModelConfig(Protocol):
    id2label: Mapping[int, str]


class ObjectModel(Protocol):
    config: ObjectModelConfig

    def eval(self) -> Self: ...

    def __call__(self, **inputs: torch.Tensor) -> ObjectDetectionOutput: ...


class ObjectProcessor(Protocol):
    def __call__(
        self,
        *,
        images: Image.Image,
        return_tensors: str,
    ) -> Mapping[str, torch.Tensor]: ...

    def post_process_object_detection(
        self,
        outputs: ObjectDetectionOutput,
        *,
        threshold: float,
        target_sizes: torch.Tensor,
    ) -> list[ObjectDetectionResult]: ...


class ObjectModelFactory(Protocol):
    def __call__(
        self,
        pretrained_model_name_or_path: str | Path,
        *,
        local_files_only: bool,
        use_pretrained_backbone: bool,
    ) -> ObjectModel: ...


class ObjectModelClass(Protocol):
    from_pretrained: ObjectModelFactory


OBJECT_PROCESSOR_FACTORY = cast(
    LocalModelClass[ObjectProcessor],
    AutoImageProcessor,
).from_pretrained
OBJECT_MODEL_FACTORY = cast(
    ObjectModelClass,
    AutoModelForObjectDetection,
).from_pretrained


class Objects:
    model_name = "cocossd"
    version = "mobilenet_v2"

    def __init__(
        self,
        model: ObjectModel,
        processor: ObjectProcessor,
        runtime_model: str,
        runtime_version: str,
    ) -> None:
        self.model = model
        self.processor = processor
        self.runtime_model = runtime_model
        self.runtime_version = runtime_version
        self._lock = Lock()
        self._trim = ctypes.CDLL(None).malloc_trim
        self._trim.argtypes = [ctypes.c_size_t]
        self._trim.restype = ctypes.c_int

    @classmethod
    def load(
        cls,
        settings: Settings,
        processor_factory: LocalModelFactory[
            ObjectProcessor
        ] = OBJECT_PROCESSOR_FACTORY,
        model_factory: ObjectModelFactory = OBJECT_MODEL_FACTORY,
    ) -> "Objects":
        path = Path(settings.model_dir, "objects")
        processor = processor_factory(
            path,
            local_files_only=True,
        )
        model = model_factory(
            path,
            local_files_only=True,
            use_pretrained_backbone=False,
        )
        model.eval()
        return cls(
            model,
            processor,
            OBJECT_MODEL,
            OBJECT_REVISION,
        )

    def detect(self, image: Image.Image) -> list[dict[str, object]]:
        with self._lock:
            inputs = self.processor(images=image, return_tensors="pt")
            with torch.inference_mode():
                outputs = self.model(**inputs)
            size = torch.tensor([[image.height, image.width]])
            result = self.processor.post_process_object_detection(
                outputs,
                threshold=0.1,
                target_sizes=size,
            )[0]
            scores = [float(score) for score in result["scores"]]
            labels = [int(label) for label in result["labels"]]
            boxes = [
                [float(coordinate) for coordinate in box] for box in result["boxes"]
            ]
            detections = map_object_detections(
                scores,
                labels,
                boxes,
                self.model.config.id2label,
            )
            del inputs, outputs, size, result
            self._trim(0)
            return detections
