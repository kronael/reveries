import hashlib
import json
import math
import resource
from pathlib import Path
from statistics import fmean

from conftest import load_jpeg, verify_model
from fastapi.testclient import TestClient
from metrics import measure

from config import Settings
from main import create_app
from services import EMBEDDINGS_SERVICE


def test_pinned_siglip_retrieval_beats_chance_on_frozen_heldout_labels(
    settings: Settings, corpus: tuple[Path, dict]
) -> None:
    verify_model(
        settings.model_dir / "siglip", settings.siglip_revision, "model.safetensors"
    )
    root, manifest = corpus
    photos = manifest["photos"]
    names = [photo["file"] for photo in photos]
    vectors: list[list[float]] = []
    results: list[dict] = []
    scores_by_query: list[list[float]] = []
    identity = f"{settings.siglip_model}@{settings.siglip_revision}"
    with TestClient(create_app(settings, service=EMBEDDINGS_SERVICE)) as client:
        assert client.get("/ready").status_code == 200
        for index, photo in enumerate(photos):
            body = load_jpeg(root / photo["file"])
            response = client.post(
                "/embeddings", content=body, headers={"content-type": "image/jpeg"}
            )
            assert response.status_code == 200, response.text
            document = response.json()
            assert document["model"] == "siglip"
            assert document["version"] == identity
            assert document["srcSha1sum"] == hashlib.sha1(body).hexdigest()
            vector = document["data"]
            assert len(vector) == 768
            assert all(math.isfinite(value) for value in vector)
            assert math.isclose(
                sum(value * value for value in vector), 1.0, abs_tol=1e-5
            )
            vectors.append(vector)
            if (index + 1) % 20 == 0:
                print(f"embedded {index + 1}/{len(photos)} licensed photos", flush=True)
        for item in manifest["queries"]:
            response = client.post("/text-embed", json={"text": item["query"]})
            assert response.status_code == 200, response.text
            document = response.json()
            assert document["model"] == "siglip"
            assert document["version"] == identity
            vector = document["data"]
            assert len(vector) == 768
            assert math.isclose(
                sum(value * value for value in vector), 1.0, abs_tol=1e-5
            )
            scores = [
                sum(left * right for left, right in zip(image, vector, strict=True))
                for image in vectors
            ]
            scores_by_query.append(scores)
            relevant = {names.index(name) for name in item["relevant"]}
            metrics = measure(scores, relevant, manifest["cutoff"])
            results.append(
                {
                    "query": item["query"],
                    "split": item["split"],
                    "relevant_count": len(relevant),
                    "recall5": metrics.recall5,
                    "top1": metrics.top1,
                    "f1": metrics.f1,
                    "top5": [names[index] for index in metrics.top5],
                    "top5_ids": [
                        hashlib.sha1((root / names[index]).read_bytes()).hexdigest()
                        for index in metrics.top5
                    ],
                    "relevant_scores": [
                        score for index, score in enumerate(scores) if index in relevant
                    ],
                    "irrelevant_scores": [
                        score
                        for index, score in enumerate(scores)
                        if index not in relevant
                    ],
                }
            )
    tuning = [
        index
        for index, item in enumerate(manifest["queries"])
        if item["split"] == "tuning"
    ]
    candidates = sorted({score for index in tuning for score in scores_by_query[index]})
    optimal_cutoff = max(
        candidates,
        key=lambda cutoff: fmean(
            measure(
                scores_by_query[index],
                {names.index(name) for name in manifest["queries"][index]["relevant"]},
                cutoff,
            ).f1
            for index in tuning
        ),
    )
    heldout = [item for item in results if item["split"] == "heldout"]
    chance = min(5, len(photos)) / len(photos)
    report = {
        "adapter": "siglip",
        "identity": identity,
        "corpus_size": len(photos),
        "chance_recall5": chance,
        "heldout_recall5": fmean(item["recall5"] for item in heldout),
        "heldout_top1": fmean(item["top1"] for item in heldout),
        "heldout_f1": fmean(item["f1"] for item in heldout),
        "shipped_cutoff": manifest["cutoff"],
        "tuning_optimal_cutoff": optimal_cutoff,
        "queries": results,
        "peak_rss_kib": resource.getrusage(resource.RUSAGE_SELF).ru_maxrss,
    }
    print(json.dumps(report), flush=True)
    assert report["heldout_recall5"] > 3 * chance
    for item in results[:2]:
        assert item["top1"], item["query"]
