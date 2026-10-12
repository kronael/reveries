import pytest

from model_utils import map_object_detections


def test_maps_detr_corners_to_legacy_cocossd_box() -> None:
    result = map_object_detections(
        [0.9],
        [1],
        [[2.0, 3.0, 12.0, 23.0]],
        {1: "cat"},
    )

    assert result == [
        {
            "bbox": [2.0, 3.0, 10.0, 20.0],
            "score": 0.9,
            "class": "cat",
        }
    ]


@pytest.mark.xfail(
    strict=True,
    reason="RV112: the 20-object cap keeps the first 20 DETR queries, in query "
    "order, not the 20 highest scores",
)
def test_object_cap_keeps_the_highest_scores() -> None:
    scores = [0.2] * 20 + [0.99]
    labels = [1] * 21
    boxes = [[0.0, 0.0, 1.0, 1.0]] * 21

    detections = map_object_detections(scores, labels, boxes, {1: "person"})

    assert len(detections) == 20
    assert 0.99 in [detection["score"] for detection in detections]
