from unittest.mock import Mock

import numpy as np
import pytest
from PIL import Image

import text
from text import Text, decode_line, find_boxes, group_rows

CHARACTERS = ["", "a", "ž", "!", " "]


def get_scores(indexes: list[int], score: float = 0.9) -> np.ndarray:
    scores = np.zeros((len(indexes), len(CHARACTERS)), dtype=np.float32)
    scores[np.arange(len(indexes)), indexes] = score
    return scores


def get_box(left: float, top: float, width: float, height: float) -> np.ndarray:
    right, bottom = left + width, top + height
    return np.array(
        [[left, top], [right, top], [right, bottom], [left, bottom]],
        dtype=np.float32,
    )


@pytest.mark.parametrize(
    ("indexes", "score", "line"),
    [
        ([1, 1, 0, 1, 4, 2, 2], 0.9, "aa ž"),
        ([0, 0, 0], 0.9, ""),
        ([1, 2], 0.6, ""),
        ([3, 4, 3], 0.9, ""),
    ],
)
def test_a_line_needs_letters_and_a_confident_score(
    indexes: list[int], score: float, line: str
) -> None:
    assert decode_line(get_scores(indexes, score), CHARACTERS) == line


def test_a_box_covers_the_whole_line_around_its_core() -> None:
    scores = np.zeros((64, 128), dtype=np.float32)
    scores[20:31, 10:111] = 0.9
    scores[50:61, 10:111] = 0.4

    (box,) = find_boxes(scores)

    assert box[0].tolist() == pytest.approx([3.2, 13.2], abs=0.5)
    assert box[2].tolist() == pytest.approx([116.8, 36.8], abs=0.5)


def test_lines_read_from_the_top_and_from_the_left_inside_a_row() -> None:
    price, item = get_box(300, 98, 40, 20), get_box(10, 101, 80, 20)
    title, total = get_box(50, 10, 90, 40), get_box(10, 130, 60, 20)

    rows = group_rows([total, price, item, title])

    assert [[box[0].tolist() for box in row] for row in rows] == [
        [title[0].tolist()],
        [item[0].tolist(), price[0].tolist()],
        [total[0].tolist()],
    ]


def test_reading_stops_at_the_deadline_with_the_lines_read_so_far(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    def get_session(output: np.ndarray) -> Mock:
        return Mock(
            get_inputs=Mock(return_value=[Mock()]), run=Mock(return_value=[output])
        )

    detected = np.zeros((1, 1, 128, 128), dtype=np.float32)
    detected[0, 0, 20:31, 10:111] = 0.9
    detected[0, 0, 60:71, 10:111] = 0.9
    recognizer = get_session(get_scores([1])[np.newaxis])
    model = Text(get_session(detected), recognizer, CHARACTERS, "version")
    image = Image.new("RGB", (128, 128))

    assert model.read(image) == "a\na"

    monkeypatch.setattr(text, "monotonic", Mock(side_effect=[0, 1, 16]))
    assert model.read(image) == "a"
