import numpy as np

from model_utils import normalize_vector


def test_normalizes_model_vectors() -> None:
    assert np.allclose(normalize_vector([3.0, 4.0]), [0.6, 0.8])


def test_rejects_zero_model_vectors() -> None:
    try:
        normalize_vector([0.0, 0.0])
        raise AssertionError("zero vector unexpectedly normalized")
    except RuntimeError as exc:
        assert str(exc) == "model returned an invalid embedding"
