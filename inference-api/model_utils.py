import math
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Protocol


class LocalModelFactory[T](Protocol):
    def __call__(
        self,
        pretrained_model_name_or_path: str | Path,
        *,
        local_files_only: bool,
    ) -> T: ...


class LocalModelClass[T](Protocol):
    from_pretrained: LocalModelFactory[T]


def normalize_vector(values: Sequence[float]) -> list[float]:
    vector = [float(value) for value in values]
    norm = math.sqrt(sum(value * value for value in vector))
    if not math.isfinite(norm) or norm == 0:
        raise RuntimeError("model returned an invalid embedding")
    return [value / norm for value in vector]


def map_object_detections(
    scores: Sequence[float],
    labels: Sequence[int],
    boxes: Sequence[Sequence[float]],
    label_names: Mapping[int, str],
) -> list[dict[str, object]]:
    detections: list[dict[str, object]] = []
    ranked = sorted(
        zip(scores, labels, boxes, strict=True),
        key=lambda item: item[0],
        reverse=True,
    )
    for score, label, box in ranked[:20]:
        x_min = float(box[0])
        y_min = float(box[1])
        detections.append(
            {
                "bbox": [
                    x_min,
                    y_min,
                    float(box[2]) - x_min,
                    float(box[3]) - y_min,
                ],
                "score": float(score),
                "class": label_names[int(label)],
            }
        )
    return detections
