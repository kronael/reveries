from pathlib import Path
from threading import Lock

import torch
from PIL import Image
from transformers import AutoImageProcessor, AutoModelForObjectDetection

from config import Settings
from model_utils import map_object_detections


class Objects:
    model_name = "cocossd"
    version = "mobilenet_v2"

    def __init__(
        self,
        model: AutoModelForObjectDetection,
        processor: AutoImageProcessor,
        runtime_model: str,
        runtime_version: str,
    ) -> None:
        self.model = model
        self.processor = processor
        self.runtime_model = runtime_model
        self.runtime_version = runtime_version
        self._lock = Lock()

    @classmethod
    def load(cls, settings: Settings) -> "Objects":
        path = Path(settings.model_dir, "objects")
        processor = AutoImageProcessor.from_pretrained(
            path,
            local_files_only=True,
        )
        model = AutoModelForObjectDetection.from_pretrained(
            path,
            local_files_only=True,
        )
        model.eval()
        return cls(
            model,
            processor,
            settings.object_model,
            settings.object_revision,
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
            return map_object_detections(
                result["scores"],
                result["labels"],
                result["boxes"],
                self.model.config.id2label,
            )
