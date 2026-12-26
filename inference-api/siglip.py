from pathlib import Path
from threading import Lock
from typing import Protocol, cast

import torch
from PIL import Image
from transformers import (
    PreTrainedTokenizerFast,
    SiglipImageProcessor,
    SiglipModel,
    SiglipProcessor,
)

from config import SIGLIP_MODEL, SIGLIP_REVISION, Settings
from model_utils import LocalModelClass, LocalModelFactory, normalize_vector


class ProcessorFactory(Protocol):
    def __call__(
        self,
        *,
        image_processor: SiglipImageProcessor,
        tokenizer: PreTrainedTokenizerFast,
    ) -> SiglipProcessor: ...


TOKENIZER_FACTORY = cast(
    LocalModelClass[PreTrainedTokenizerFast],
    PreTrainedTokenizerFast,
).from_pretrained
IMAGE_PROCESSOR_FACTORY = cast(
    LocalModelClass[SiglipImageProcessor],
    SiglipImageProcessor,
).from_pretrained
PROCESSOR_FACTORY = cast(ProcessorFactory, SiglipProcessor)
SIGLIP_MODEL_FACTORY = cast(
    LocalModelClass[SiglipModel],
    SiglipModel,
).from_pretrained


class Siglip:
    model_name = "siglip"

    def __init__(
        self,
        model: SiglipModel,
        processor: SiglipProcessor,
        version: str,
    ) -> None:
        self.model = model
        self.processor = processor
        self.version = version
        self._lock = Lock()

    @classmethod
    def load(
        cls,
        settings: Settings,
        tokenizer_factory: LocalModelFactory[
            PreTrainedTokenizerFast
        ] = TOKENIZER_FACTORY,
        image_processor_factory: LocalModelFactory[
            SiglipImageProcessor
        ] = IMAGE_PROCESSOR_FACTORY,
        processor_factory: ProcessorFactory = PROCESSOR_FACTORY,
        model_factory: LocalModelFactory[SiglipModel] = SIGLIP_MODEL_FACTORY,
    ) -> "Siglip":
        path = Path(settings.model_dir, "siglip")
        tokenizer = tokenizer_factory(
            path,
            local_files_only=True,
        )
        image_processor = image_processor_factory(
            path,
            local_files_only=True,
        )
        processor = processor_factory(
            image_processor=image_processor,
            tokenizer=tokenizer,
        )
        model = model_factory(
            path,
            local_files_only=True,
        )
        model.eval()
        version = f"{SIGLIP_MODEL}@{SIGLIP_REVISION}"
        return cls(model, processor, version)

    def embed_image(self, image: Image.Image) -> list[float]:
        with self._lock:
            inputs = self.processor(images=image, return_tensors="pt")
            with torch.inference_mode():
                features = self.model.get_image_features(**inputs)
            return self._normalize(features)

    def embed_text(self, text: str) -> list[float]:
        with self._lock:
            inputs = self.processor(
                text=[text],
                padding="max_length",
                max_length=64,
                truncation=True,
                return_tensors="pt",
            )
            with torch.inference_mode():
                features = self.model.get_text_features(**inputs)
            return self._normalize(features)

    @staticmethod
    def _normalize(features: torch.Tensor) -> list[float]:
        tensor = features[0].detach().cpu().to(torch.float32)
        vector = [float(value) for value in tensor]
        return normalize_vector(vector)
