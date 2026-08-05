from pathlib import Path
from threading import Lock

import torch
from PIL import Image
from transformers import (
    PreTrainedTokenizerFast,
    SiglipImageProcessor,
    SiglipModel,
    SiglipProcessor,
)

from config import Settings
from model_utils import normalize_vector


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
    def load(cls, settings: Settings) -> "Siglip":
        path = Path(settings.model_dir, "siglip")
        # The two halves of the processor are built separately so each avoids
        # a dependency this service does not carry. SigLIP's own tokenizer
        # class needs SentencePiece, which publishes no wheel for this Python,
        # so the generic fast tokenizer reads the checkpoint's tokenizer.json
        # instead — it is generated from the same vocabulary. The fast image
        # processor needs Torchvision, so the slow one is used there.
        tokenizer = PreTrainedTokenizerFast.from_pretrained(
            path,
            local_files_only=True,
        )
        image_processor = SiglipImageProcessor.from_pretrained(
            path,
            local_files_only=True,
        )
        processor = SiglipProcessor(
            image_processor=image_processor,
            tokenizer=tokenizer,
        )
        model = SiglipModel.from_pretrained(
            path,
            local_files_only=True,
        )
        model.eval()
        version = settings.siglip_model.rsplit("/", maxsplit=1)[-1]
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
        vector = features[0].detach().cpu().to(torch.float32).tolist()
        return normalize_vector(vector)
