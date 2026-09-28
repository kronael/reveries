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
