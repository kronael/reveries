import hashlib
import io
import json
import os
from pathlib import Path

import pytest
import torch
from PIL import Image, ImageOps

from config import Settings, get_settings


@pytest.fixture(scope="session")
def settings() -> Settings:
    assert "MODEL_DIR" in os.environ, "MODEL_DIR must name pinned local weights"
    settings = get_settings()
    assert settings.model_dir.is_dir(), f"missing models: {settings.model_dir}"
    torch.set_num_threads(2)
    torch.set_num_interop_threads(1)
    return settings


@pytest.fixture(scope="session")
def corpus() -> tuple[Path, dict]:
    assert "CORPUS_DIR" in os.environ, "CORPUS_DIR must name the licensed corpus"
    root = Path(os.environ["CORPUS_DIR"])
    manifest = json.loads(Path("tests/models/corpus.json").read_text())
    assert len(manifest["photos"]) == 176
    for photo in manifest["photos"]:
        data = (root / photo["file"]).read_bytes()
        assert hashlib.sha256(data).hexdigest() == photo["sha256"], photo["file"]
    return root, manifest


def verify_model(path: Path, revision: str, filename: str) -> None:
    metadata = path / ".cache/huggingface/download" / f"{filename}.metadata"
    commit, expected, *_ = metadata.read_text().splitlines()
    assert commit == revision, f"wrong model revision below {path}"
    with (path / filename).open("rb") as stream:
        actual = hashlib.file_digest(stream, "sha256").hexdigest()
    assert actual == expected, f"wrong weight bytes below {path}"


def load_jpeg(path: Path) -> bytes:
    with Image.open(path) as image:
        preview = ImageOps.exif_transpose(image).convert("RGB")
        preview.thumbnail((800, 800))
        body = io.BytesIO()
        preview.save(body, format="JPEG", quality=85)
    return body.getvalue()
