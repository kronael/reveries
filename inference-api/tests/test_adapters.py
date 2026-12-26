from dataclasses import replace
from pathlib import Path
from typing import cast
from unittest.mock import Mock, call

import cv2
import numpy as np
import pytest
import torch
from PIL import Image
from test_api import get_settings

from config import (
    FACE_DETECTOR_REVISION,
    FACE_RECOGNIZER_MODEL,
    FACE_RECOGNIZER_REVISION,
    OBJECT_MODEL,
    OBJECT_REVISION,
    SIGLIP_MODEL,
    SIGLIP_REVISION,
)
from faces import Faces
from objects import Objects
from siglip import Siglip


def test_siglip_adapter_uses_shared_projection_space() -> None:
    processor = Mock()
    processor.side_effect = [
        {"pixel_values": torch.tensor([[1]])},
        {
            "input_ids": torch.tensor([[1]]),
            "attention_mask": torch.tensor([[1]]),
        },
    ]
    model = Mock()
    model.get_image_features.return_value = torch.tensor([[3.0, 4.0]])
    model.get_text_features.return_value = torch.tensor([[3.0, 4.0]])
    adapter = Siglip(model, processor, "test/model@revision")

    image_vector = adapter.embed_image(Image.new("RGB", (2, 2)))
    text_vector = adapter.embed_text("cat")

    assert image_vector == [0.6, 0.8]
    assert text_vector == [0.6, 0.8]
    assert torch.equal(
        model.get_image_features.call_args.kwargs["pixel_values"],
        torch.tensor([[1]]),
    )
    assert torch.equal(
        model.get_text_features.call_args.kwargs["input_ids"],
        torch.tensor([[1]]),
    )
    assert torch.equal(
        model.get_text_features.call_args.kwargs["attention_mask"],
        torch.tensor([[1]]),
    )


def test_siglip_load_keeps_the_pinned_revision_in_its_identity() -> None:
    settings = get_settings()
    tokenizer = Mock()
    image_processor = Mock()
    processor = Mock()
    model = Mock()
    tokenizer_factory = Mock(return_value=tokenizer)
    image_processor_factory = Mock(return_value=image_processor)
    processor_factory = Mock(return_value=processor)
    model_factory = Mock(return_value=model)

    adapter = Siglip.load(
        settings,
        tokenizer_factory,
        image_processor_factory,
        processor_factory,
        model_factory,
    )

    path = Path(settings.model_dir, "siglip")
    tokenizer_factory.assert_called_once_with(path, local_files_only=True)
    image_processor_factory.assert_called_once_with(path, local_files_only=True)
    processor_factory.assert_called_once_with(
        image_processor=image_processor,
        tokenizer=tokenizer,
    )
    model_factory.assert_called_once_with(path, local_files_only=True)
    model.eval.assert_called_once_with()
    assert adapter.version == f"{SIGLIP_MODEL}@{SIGLIP_REVISION}"


def test_object_adapter_runs_the_auto_model_contract() -> None:
    processor = Mock()
    processor.return_value = {"pixel_values": torch.tensor([[1]])}
    processor.post_process_object_detection.return_value = [
        {
            "scores": torch.tensor([0.9]),
            "labels": torch.tensor([1]),
            "boxes": torch.tensor([[2.0, 3.0, 12.0, 23.0]]),
        }
    ]
    outputs = Mock()
    model = Mock(return_value=outputs)
    model.config.id2label = {1: "cat"}
    adapter = Objects(model, processor, "facebook/detr", "revision")
    image = Image.new("RGB", (20, 10))

    detections = adapter.detect(image)

    processor.assert_called_once_with(
        images=image,
        return_tensors="pt",
    )
    assert torch.equal(
        model.call_args.kwargs["pixel_values"],
        torch.tensor([[1]]),
    )
    post_process_call = processor.post_process_object_detection.call_args
    assert post_process_call.args == (outputs,)
    assert post_process_call.kwargs["threshold"] == 0.1
    assert torch.equal(
        post_process_call.kwargs["target_sizes"],
        torch.tensor([[10, 20]]),
    )
    assert detections == [
        {
            "bbox": [2.0, 3.0, 10.0, 20.0],
            "score": pytest.approx(0.9),
            "class": "cat",
        }
    ]


def test_object_load_uses_local_auto_model_factories() -> None:
    settings = get_settings()
    processor = Mock()
    model = Mock()
    processor_factory = Mock(return_value=processor)
    model_factory = Mock(return_value=model)

    adapter = Objects.load(settings, processor_factory, model_factory)

    path = Path(settings.model_dir, "objects")
    assert processor_factory.call_args_list == [call(path, local_files_only=True)]
    assert model_factory.call_args_list == [
        call(path, local_files_only=True, use_pretrained_backbone=False)
    ]
    model.eval.assert_called_once_with()
    assert adapter.runtime_model == OBJECT_MODEL
    assert adapter.runtime_version == OBJECT_REVISION


def test_face_adapter_returns_an_empty_result_when_none_are_detected() -> None:
    detector = Mock()
    detector.detect.return_value = (1, None)
    recognizer = Mock()
    adapter = Faces(
        detector,
        recognizer,
        "yunet-sface",
        "detector+recognizer",
        "detector-revision+recognizer-revision",
        "recognizer@revision",
    )

    result = adapter.detect(Image.new("RGB", (20, 10)))

    assert detector.setInputSize.call_args_list == [call((1600, 800)), call((20, 10))]
    assert detector.detect.call_count == 2
    recognizer.alignCrop.assert_not_called()
    assert result == []


def test_face_adapter_normalizes_the_sface_descriptor() -> None:
    face = np.array(
        [[2, 3, 10, 20, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 0.9]],
        dtype=np.float32,
    )
    detector = Mock()
    detector.detect.side_effect = [(1, None), (1, face)]
    recognizer = Mock()
    recognizer.alignCrop.return_value = np.zeros((2, 2, 3), dtype=np.uint8)
    recognizer.feature.return_value = np.array([[3.0, 4.0]], dtype=np.float32)
    adapter = Faces(
        detector,
        recognizer,
        "yunet-sface",
        "detector+recognizer",
        "detector-revision+recognizer-revision",
        "recognizer@revision",
    )

    result = adapter.detect(Image.new("RGB", (20, 10)))

    assert result[0]["alignedRect"] == {
        "box": {"x": 2.0, "y": 3.0, "width": 10.0, "height": 20.0},
        "score": pytest.approx(0.9),
    }
    assert result[0]["descriptor"] == pytest.approx([0.6, 0.8])
    assert not {"age", "gender", "genderProbability", "expressions"}.intersection(
        result[0]
    )


def test_face_adapter_describes_only_faces_the_database_keeps() -> None:
    faces = np.array(
        [
            [2, 3, 10, 20, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 0.9],
            [2, 3, 10, 20, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 0.3],
        ],
        dtype=np.float32,
    )
    detector = Mock()
    detector.detect.side_effect = [(1, None), (1, faces)]
    recognizer = Mock()
    recognizer.alignCrop.return_value = np.zeros((2, 2, 3), dtype=np.uint8)
    recognizer.feature.return_value = np.array([[3.0, 4.0]], dtype=np.float32)
    adapter = Faces(
        detector,
        recognizer,
        "yunet-sface",
        "detector+recognizer",
        "detector-revision+recognizer-revision",
        "recognizer@revision",
    )

    result = adapter.detect(Image.new("RGB", (20, 10)))

    assert len(result) == 1
    assert result[0]["alignedRect"] == {
        "box": {"x": 2.0, "y": 3.0, "width": 10.0, "height": 20.0},
        "score": pytest.approx(0.9),
    }
    recognizer.alignCrop.assert_called_once()
    recognizer.feature.assert_called_once()


def test_face_load_keeps_every_yunet_candidate_for_nms(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    for name in "face-detector", "face-recognizer":
        Path(tmp_path, name).mkdir()
        Path(tmp_path, name, "model.onnx").touch()
    options: dict[str, float] = {}

    def create_detector(*_: object, **kwargs: float) -> Mock:
        options.update(kwargs)
        return Mock()

    monkeypatch.setattr(cv2.FaceDetectorYN, "create", create_detector)
    monkeypatch.setattr(cv2.FaceRecognizerSF, "create", Mock())

    settings = replace(get_settings(), model_dir=tmp_path)
    model = Faces.load(settings)
    assert model.runtime_version == (
        f"detector/3:{FACE_DETECTOR_REVISION}+{FACE_RECOGNIZER_REVISION}"
    )
    assert model.descriptor_model == (
        f"{FACE_RECOGNIZER_MODEL}@{FACE_RECOGNIZER_REVISION}"
    )

    # OpenCV's default keeps the 5000 best candidates before NMS
    assert options.get("top_k", 5000) >= 5000


def test_face_detection_bounds_the_input_size_handed_to_yunet() -> None:
    detector = Mock()
    detector.detect.return_value = (1, None)
    adapter = Faces(
        detector,
        Mock(),
        "yunet-sface",
        "detector+recognizer",
        "detector-revision+recognizer-revision",
        "recognizer@revision",
    )

    adapter.detect(Image.new("RGB", (6000, 6000)))

    (size,) = detector.setInputSize.call_args.args
    assert max(size) <= 2048


def test_face_detection_scales_a_large_image_result_back_to_its_pixels() -> None:
    face = np.array(
        [[10, 20, 30, 40, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0.9]],
        dtype=np.float32,
    )
    detector = Mock()
    detector.detect.side_effect = [(1, face), (1, None)]
    recognizer = Mock()
    recognizer.alignCrop.return_value = np.zeros((2, 2, 3), dtype=np.uint8)
    recognizer.feature.return_value = np.array([[3.0, 4.0]], dtype=np.float32)
    adapter = Faces(
        detector,
        recognizer,
        "yunet-sface",
        "detector+recognizer",
        "detector-revision+recognizer-revision",
        "recognizer@revision",
    )

    result = adapter.detect(Image.new("RGB", (3200, 1600)))

    assert detector.setInputSize.call_args_list == [
        call((1600, 800)),
        call((600, 300)),
    ]
    assert detector.detect.call_args_list[0].args[0].shape == (800, 1600, 3)
    assert recognizer.alignCrop.call_args.args[0].shape == (1600, 3200, 3)
    assert result[0]["alignedRect"] == {
        "box": {"x": 20.0, "y": 40.0, "width": 60.0, "height": 80.0},
        "score": pytest.approx(0.9),
    }
    landmarks = cast(dict[str, list[dict[str, float]]], result[0]["landmarks"])
    assert landmarks["positions"][0] == {"x": 2.0, "y": 4.0}
    assert landmarks["positions"][4] == {"x": 18.0, "y": 20.0}


def test_face_found_only_on_the_small_picture_is_kept() -> None:
    low = np.zeros((1, 15), dtype=np.float32)
    portrait = np.array(
        [[30, 60, 90, 120, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0.9]], dtype=np.float32
    )
    detector = Mock()
    detector.detect.side_effect = [(1, low), (1, portrait)]
    recognizer = Mock()
    recognizer.feature.return_value = np.array([[1.0, 0.0]], dtype=np.float32)
    adapter = Faces(detector, recognizer, "", "", "", "")

    result = adapter.detect(Image.new("RGB", (800, 400)))

    assert [call.args[0] for call in detector.setInputSize.call_args_list] == [
        (1600, 800),
        (600, 300),
    ]
    assert result[0]["alignedRect"] == {
        "box": {"x": 40.0, "y": 80.0, "width": 120.0, "height": 160.0},
        "score": pytest.approx(0.9),
    }
    recognizer.feature.assert_called_once()


def get_yunet_face(x: float, y: float, side: float, score: float) -> list[float]:
    return [x, y, side, side, *[0.0] * 10, score]


def detect_passes(
    size: tuple[int, int], *passes: list[list[float]]
) -> tuple[Mock, list[dict[str, object]]]:
    detector = Mock()
    detector.detect.side_effect = [
        (1, np.array(faces, dtype=np.float32) if faces else None) for faces in passes
    ]
    recognizer = Mock()
    recognizer.feature.return_value = np.array([[1.0, 0.0]], dtype=np.float32)
    adapter = Faces(detector, recognizer, "", "", "", "")
    return detector, adapter.detect(Image.new("RGB", size))


def get_boxes(result: list[dict[str, object]]) -> list[object]:
    return [cast(dict[str, object], face["alignedRect"])["box"] for face in result]


def test_face_found_only_on_the_large_picture_is_kept() -> None:
    _, result = detect_passes((800, 400), [get_yunet_face(20, 40, 30, 0.9)], [])

    assert get_boxes(result) == [{"x": 10.0, "y": 20.0, "width": 15.0, "height": 15.0}]


def test_face_found_on_both_pictures_counts_once_with_its_best_score() -> None:
    _, result = detect_passes(
        (800, 400),
        [get_yunet_face(200, 200, 100, 0.8), get_yunet_face(800, 200, 100, 0.8)],
        [get_yunet_face(76, 76, 36, 0.95)],
    )

    assert [box["x"] for box in cast(list[dict[str, float]], get_boxes(result))] == [
        pytest.approx(76 / 0.75),
        400.0,
    ]


def test_face_detection_never_scales_up_the_small_picture() -> None:
    detector, result = detect_passes((400, 200), [], [get_yunet_face(1, 2, 30, 0.9)])

    assert detector.setInputSize.call_args_list == [call((1600, 800)), call((400, 200))]
    assert get_boxes(result) == [{"x": 1.0, "y": 2.0, "width": 30.0, "height": 30.0}]
