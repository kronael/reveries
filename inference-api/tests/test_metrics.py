import pytest

from tests.models.metrics import measure


def test_quality_metrics_count_relevant_photos_and_all_cutoff_predictions() -> None:
    metrics = measure([0.9, 0.8, 0.7, 0.6, 0.5, 0.4, 0.3, 0.2, 0.1, 0.0], {0, 9}, 0.5)
    assert metrics.recall5 == 0.5
    assert metrics.top1
    assert metrics.f1 == pytest.approx(2 / 7)
    assert metrics.top5 == [0, 1, 2, 3, 4]
