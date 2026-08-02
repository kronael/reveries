from unittest.mock import Mock

import torch
from PIL import Image

from objects import Objects
from siglip import Siglip


def test_siglip_adapter_uses_shared_projection_space() -> None:
    processor = Mock()
    processor.return_value = {"pixel_values": torch.tensor([[1]])}
    model = Mock()
    model.get_image_features.return_value = torch.tensor([[3.0, 4.0]])
    adapter = Siglip(model, processor, "test")

    vector = adapter.embed_image(Image.new("RGB", (2, 2)))

    model.get_image_features.assert_called_once()
    assert vector == [0.6, 0.8]


def test_object_adapter_reports_runtime_identity() -> None:
    adapter = Objects(Mock(), Mock(), "facebook/detr", "revision")

    assert adapter.model_name == "cocossd"
    assert adapter.version == "mobilenet_v2"
    assert adapter.runtime_model == "facebook/detr"
    assert adapter.runtime_version == "revision"
