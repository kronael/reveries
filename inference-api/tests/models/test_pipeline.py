import gzip
import hashlib
import json
import math
import os
import shutil
import sys
import urllib.request
from pathlib import Path
from statistics import fmean

from conftest import verify_model
from metrics import measure

from config import Settings
from tests.pipeline_harness import (
    OwnedProcess,
    ProcessResult,
    UvicornService,
    merge_service_catalogs,
    read_json,
    run_process,
    running_service,
)

CORPUS_MANIFEST_SHA256 = (
    "4fd691fca01d9a650c95665290218b23cda67b4f191f73f09b90c7441a1e0512"
)
DEFAULT_REVERIES_BIN = Path(__file__).resolve().parents[3] / "go/dist/reveries"
DEFAULT_INFERENCE_PYTHON = Path(sys.executable)
EMBEDDING_DIMENSIONS = 768
FACE_DIMENSIONS = 128


def _seconds(name: str, default: float) -> float:
    value = float(os.environ.get(name, str(default)))
    assert value > 0, f"{name} must be positive"
    return value


def _require_executable(name: str, fallback: Path) -> Path:
    path = Path(os.environ.get(name, str(fallback)))
    assert path.is_file(), f"missing executable: {path}"
    assert os.access(path, os.X_OK), f"executable is not runnable: {path}"
    return path


def _copy_corpus(
    source: Path,
    destination: Path,
    manifest: dict,
) -> dict[str, str]:
    expected = {item["file"] for item in manifest["photos"]}
    assert len(expected) == 176
    sha1_by_name: dict[str, str] = {}
    for item in manifest["photos"]:
        relative = Path(item["file"])
        assert not relative.is_absolute() and ".." not in relative.parts
        source_file = source / relative
        destination_file = destination / relative
        destination_file.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source_file, destination_file)
        data = destination_file.read_bytes()
        assert hashlib.sha256(data).hexdigest() == item["sha256"]
        assert os.access(destination_file, os.W_OK)
        sha1_by_name[item["file"]] = hashlib.sha1(data).hexdigest()
    copied = {
        path.relative_to(destination).as_posix()
        for path in destination.rglob("*")
        if path.is_file()
    }
    assert copied == expected
    assert len(set(sha1_by_name.values())) == 176
    return sha1_by_name


def _write_config(
    path: Path,
    photos: Path,
    index: Path,
    storage: Path,
    database: Path,
    services: list[str],
) -> None:
    document = {
        "baseDir": str(path.parent),
        "configDir": str(path.parent / "config"),
        "cacheDir": str(path.parent / "cache"),
        "sources": [
            {
                "dir": str(photos),
                "index": str(index),
                "matcher": "size-ctime",
            }
        ],
        "storage": {"dir": str(storage)},
        "database": {"file": str(database), "supportedTypes": ["image"]},
        "extractor": {
            "apiServer": {"url": "", "timeout": 30, "concurrent": 1},
            "geoReverse": {"url": "", "geonames": ""},
            "stream": {"concurrent": 1, "skip": 0, "limit": 0},
        },
        "pluginManager": {"plugins": [{"url": url} for url in services]},
    }
    path.write_text(json.dumps(document, indent=2))


def _environment() -> dict[str, str]:
    names = {"PATH", "HOME", "LANG", "LC_ALL", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR"}
    return {name: value for name, value in os.environ.items() if name in names}


def _service_env(root: Path, settings: Settings) -> dict[str, str]:
    env = _environment()
    env.update(
        {
            "MODEL_DIR": str(settings.model_dir),
            "HF_HOME": os.environ.get(
                "HF_HOME",
                str(settings.model_dir / "hf"),
            ),
            "HF_HUB_OFFLINE": "1",
            "TRANSFORMERS_OFFLINE": "1",
            "TOKENIZERS_PARALLELISM": "false",
            "OMP_NUM_THREADS": "2",
            "MKL_NUM_THREADS": "2",
            "OPENBLAS_NUM_THREADS": "1",
            "NUMEXPR_NUM_THREADS": "1",
            "VECLIB_MAXIMUM_THREADS": "1",
            "PYTHONPATH": str(root),
        }
    )
    return env


def _gallery_env() -> dict[str, str]:
    return _environment()


def _assert_descriptor(
    descriptor: dict[str, object],
    name: str,
    version: str,
    capabilities: dict[str, str],
) -> None:
    assert descriptor["name"] == name
    assert descriptor["version"] == version
    assert descriptor["apiVersion"] == "1.0"
    declared = descriptor["capabilities"]
    assert isinstance(declared, list)
    assert {
        item["name"]: item["entrySuffix"] for item in declared if isinstance(item, dict)
    } == capabilities


def _service_process(service: UvicornService) -> OwnedProcess:
    assert service.process is not None
    return service.process


def _artifact_path(storage: Path, sha1sum: str, suffix: str) -> Path:
    return storage / sha1sum[:2] / sha1sum[2:4] / f"{sha1sum[4:]}-{suffix}"


def _artifact_documents(
    storage: Path,
    sha1_by_name: dict[str, str],
    suffix: str,
) -> tuple[dict[str, dict], dict[str, object]]:
    expected = {
        _artifact_path(storage, sha1sum, suffix) for sha1sum in sha1_by_name.values()
    }
    actual = set(storage.rglob(f"*-{suffix}"))
    assert actual == expected
    documents: dict[str, dict] = {}
    records: list[str] = []
    total_bytes = 0
    for name, sha1sum in sorted(sha1_by_name.items()):
        path = _artifact_path(storage, sha1sum, suffix)
        data = path.read_bytes()
        assert data
        document = json.loads(data)
        assert isinstance(document, dict)
        documents[name] = document
        total_bytes += len(data)
        relative = path.relative_to(storage).as_posix()
        records.append(f"{relative}\0{len(data)}\0{hashlib.sha256(data).hexdigest()}")
    digest = hashlib.sha256("\n".join(records).encode()).hexdigest()
    return documents, {
        "count": len(documents),
        "bytes": total_bytes,
        "manifest_sha256": digest,
    }


def _assert_preview_source(
    storage: Path,
    sha1sum: str,
    document: dict,
) -> None:
    expected = document["srcSha1sum"]
    directory = storage / sha1sum[:2] / sha1sum[2:4]
    prefix = sha1sum[4:]
    previews = list(directory.glob(f"{prefix}-image-preview-*.jpg"))
    assert previews
    assert expected in {
        hashlib.sha1(preview.read_bytes()).hexdigest() for preview in previews
    }


def _finite_vector(
    value: object,
    dimensions: int,
    tolerance: float = 1e-5,
) -> list[float]:
    assert isinstance(value, list)
    assert len(value) == dimensions
    vector = [float(item) for item in value]
    assert all(math.isfinite(item) for item in vector)
    assert math.isclose(
        sum(item * item for item in vector),
        1.0,
        abs_tol=tolerance,
    )
    return vector


def _verify_semantic_artifacts(
    documents: dict[str, dict],
    storage: Path,
    sha1_by_name: dict[str, str],
    settings: Settings,
) -> None:
    identity = f"{settings.siglip_model}@{settings.siglip_revision}"
    for name, document in documents.items():
        assert document["model"] == "siglip"
        assert document["version"] == identity
        assert isinstance(document["created"], str) and document["created"]
        _finite_vector(document["data"], EMBEDDING_DIMENSIONS)
        _assert_preview_source(storage, sha1_by_name[name], document)


def _native_retrieval_metrics(
    storage: Path,
    sha1_by_name: dict[str, str],
    manifest: dict,
    embeddings_url: str,
    settings: Settings,
) -> dict[str, object]:
    documents, _ = _artifact_documents(
        storage, sha1_by_name, "semantic-embeddings.json"
    )
    _verify_semantic_artifacts(documents, storage, sha1_by_name, settings)
    names = [photo["file"] for photo in manifest["photos"]]
    vectors = [documents[name]["data"] for name in names]
    rows = []
    for item in manifest["queries"]:
        request = urllib.request.Request(
            f"{embeddings_url}/text-embed",
            data=json.dumps({"text": item["query"]}).encode(),
            headers={"Content-Type": "application/json"},
        )
        with urllib.request.urlopen(request, timeout=30) as response:
            assert response.status == 200
            document = json.load(response)
        assert document["model"] == "siglip"
        assert (
            document["version"] == f"{settings.siglip_model}@{settings.siglip_revision}"
        )
        vector = _finite_vector(document["data"], EMBEDDING_DIMENSIONS)
        scores = [
            sum(left * right for left, right in zip(image, vector, strict=True))
            for image in vectors
        ]
        relevant = {names.index(name) for name in item["relevant"]}
        metrics = measure(scores, relevant, manifest["cutoff"])
        rows.append(
            {
                "query": item["query"],
                "split": item["split"],
                "recall5": metrics.recall5,
                "top1": metrics.top1,
                "f1": metrics.f1,
                "top5": [names[index] for index in metrics.top5],
                "top5_ids": [sha1_by_name[names[index]] for index in metrics.top5],
            }
        )
    heldout = [row for row in rows if row["split"] == "heldout"]
    chance = min(5, len(names)) / len(names)
    recall5 = fmean(row["recall5"] for row in heldout)
    assert recall5 > 3 * chance
    assert all(row["top1"] for row in rows[:2])
    return {
        "corpus_size": len(names),
        "chance_recall5": chance,
        "heldout_recall5": recall5,
        "heldout_top1": fmean(row["top1"] for row in heldout),
        "heldout_f1": fmean(row["f1"] for row in heldout),
        "cutoff": manifest["cutoff"],
        "queries": rows,
    }


def _verify_object_artifacts(
    documents: dict[str, dict],
    storage: Path,
    sha1_by_name: dict[str, str],
    settings: Settings,
    positive_object: str,
) -> int:
    detections = 0
    for name, document in documents.items():
        assert document["model"] == "cocossd"
        assert document["version"] == "mobilenet_v2"
        assert document["runtimeModel"] == settings.object_model
        assert document["runtimeVersion"] == settings.object_revision
        assert document["width"] > 0 and document["height"] > 0
        data = document["data"]
        assert isinstance(data, list)
        detections += len(data)
        for item in data:
            assert isinstance(item["class"], str) and item["class"]
            assert math.isfinite(float(item["score"]))
            bbox = item["bbox"]
            assert len(bbox) == 4
            assert all(math.isfinite(float(value)) for value in bbox)
        _assert_preview_source(storage, sha1_by_name[name], document)
    positive = documents[positive_object]["data"]
    assert any(item["class"] == "cat" and item["score"] > 0.6 for item in positive)
    assert detections > 0
    return detections


def _verify_face_artifacts(
    documents: dict[str, dict],
    storage: Path,
    sha1_by_name: dict[str, str],
    settings: Settings,
) -> int:
    runtime_model = f"{settings.face_detector_model}+{settings.face_recognizer_model}"
    runtime_version = (
        f"detector/2:{settings.face_detector_revision}+"
        f"{settings.face_recognizer_revision}"
    )
    descriptor_model = (
        f"{settings.face_recognizer_model}@{settings.face_recognizer_revision}"
    )
    detections = 0
    omitted = {"age", "gender", "genderProbability", "expressions"}
    for name, document in documents.items():
        assert document["model"] == "face-api"
        assert document["runtimeModel"] == runtime_model
        assert document["runtimeVersion"] == runtime_version
        assert document["descriptorModel"] == descriptor_model
        assert document["width"] > 0 and document["height"] > 0
        data = document["data"]
        assert isinstance(data, list)
        detections += len(data)
        for item in data:
            assert not omitted.intersection(item)
            _finite_vector(item["descriptor"], FACE_DIMENSIONS)
            assert math.isfinite(float(item["alignedRect"]["score"]))
        _assert_preview_source(storage, sha1_by_name[name], document)
    assert detections > 0
    return detections


def _verify_text_artifacts(documents: dict[str, dict], settings: Settings) -> None:
    version = (
        f"{settings.text_detector_model}@{settings.text_detector_revision}"
        f"+{settings.text_recognizer_model}@{settings.text_recognizer_revision}"
    )
    for document in documents.values():
        assert document["model"] == "pp-ocr"
        assert document["version"] == version
        assert isinstance(document["data"], str)
    assert any(document["data"] for document in documents.values())


def _verify_database(
    database: Path,
    sha1_by_name: dict[str, str],
    settings: Settings,
) -> dict[str, object]:
    with gzip.open(database, "rb") as stream:
        raw = stream.read()
    document = json.loads(raw)
    assert document["type"] == "home-gallery/database@1.3.0"
    entries = document["data"]
    assert len(entries) == 176
    assert {entry["id"] for entry in entries} == set(sha1_by_name.values())
    siglip_identity = f"{settings.siglip_model}@{settings.siglip_revision}"
    descriptor_model = (
        f"{settings.face_recognizer_model}@{settings.face_recognizer_revision}"
    )
    object_detections = 0
    face_detections = 0
    omitted = {"age", "genderProbability", "expressions"}
    for entry in entries:
        semantic = entry["semanticEmbedding"]
        assert semantic["model"] == "siglip"
        assert semantic["version"] == siglip_identity
        assert semantic["dimensions"] == EMBEDDING_DIMENSIONS
        _finite_vector(semantic["data"], EMBEDDING_DIMENSIONS)
        assert "similarityHash" not in entry
        objects = entry["objects"]
        faces = entry["faces"]
        assert isinstance(objects, list)
        assert isinstance(faces, list)
        object_detections += len(objects)
        face_detections += len(faces)
        for face in faces:
            assert face["descriptorModel"] == descriptor_model
            assert face["gender"] == "unknown"
            assert not omitted.intersection(face)
            tolerance = (
                2 * math.sqrt(FACE_DIMENSIONS) * 0.00005 + FACE_DIMENSIONS * 0.00005**2
            )
            _finite_vector(face["descriptor"], FACE_DIMENSIONS, tolerance)
        plugin = entry["plugin"]
        embeddings = plugin["inferenceEmbeddings"]
        vision = plugin["inferenceVision"]
        assert embeddings == {"model": "siglip", "version": siglip_identity}
        assert vision["objects"]["model"] == "cocossd"
        assert isinstance(vision["objects"]["data"], list)
        assert vision["faces"]["descriptorModel"] == descriptor_model
        assert isinstance(vision["faces"]["data"], list)
        assert vision["text"]["model"] == "pp-ocr"
        assert isinstance(vision["text"]["data"], str)
    assert object_detections > 0
    assert face_detections > 0
    return {
        "entries": len(entries),
        "uncompressed_bytes": len(raw),
        "sha256": hashlib.sha256(raw).hexdigest(),
        "object_detections": object_detections,
        "face_detections": face_detections,
    }


def _process_evidence(
    result: ProcessResult,
    stdout: Path,
    stderr: Path,
    root: Path,
) -> dict[str, object]:
    return {
        "pid": result.pid,
        "exit_code": result.exit_code,
        "signal": result.signal,
        "peak_rss_kib": result.peak_rss_kib,
        "elapsed_seconds": result.elapsed_seconds,
        "stdout": stdout.relative_to(root).as_posix(),
        "stdout_sha256": hashlib.sha256(result.stdout.encode()).hexdigest(),
        "stderr": stderr.relative_to(root).as_posix(),
        "stderr_sha256": hashlib.sha256(result.stderr.encode()).hexdigest(),
    }


def test_native_pipeline_creates_all_real_model_artifacts_and_database_entries(
    tmp_path: Path,
    settings: Settings,
    corpus: tuple[Path, dict],
) -> None:
    manifest_path = Path(__file__).with_name("corpus.json")
    assert hashlib.sha256(manifest_path.read_bytes()).hexdigest() == (
        CORPUS_MANIFEST_SHA256
    )
    verify_model(
        settings.model_dir / "siglip",
        settings.siglip_revision,
        "model.safetensors",
    )
    verify_model(
        settings.model_dir / "objects",
        settings.object_revision,
        "model.safetensors",
    )
    verify_model(
        settings.model_dir / "face-detector",
        settings.face_detector_revision,
        "face_detection_yunet_2023mar.onnx",
    )
    verify_model(
        settings.model_dir / "face-recognizer",
        settings.face_recognizer_revision,
        "face_recognition_sface_2021dec.onnx",
    )

    inference_root = Path(__file__).parents[2]
    gallery = _require_executable("REVERIES_BIN", DEFAULT_REVERIES_BIN)
    python = _require_executable(
        "INFERENCE_PYTHON",
        DEFAULT_INFERENCE_PYTHON,
    )
    original_corpus, manifest = corpus
    photos = tmp_path / "photos"
    storage = tmp_path / "storage"
    logs = tmp_path / "logs"
    index = tmp_path / "photos.idx"
    database = tmp_path / "database.db"
    sha1_by_name = _copy_corpus(original_corpus, photos, manifest)
    service_env = _service_env(inference_root, settings)
    gallery_env = _gallery_env()
    ready_timeout = _seconds("PIPELINE_READY_TIMEOUT_SECONDS", 300)
    embeddings_timeout = _seconds(
        "PIPELINE_EMBEDDINGS_TIMEOUT_SECONDS",
        900,
    )
    vision_timeout = _seconds("PIPELINE_VISION_TIMEOUT_SECONDS", 2400)
    database_timeout = _seconds("PIPELINE_DATABASE_TIMEOUT_SECONDS", 180)
    cleanup_timeout = _seconds("PIPELINE_CLEANUP_TIMEOUT_SECONDS", 45)
    commands: dict[str, ProcessResult] = {}

    inference = UvicornService(
        "inference",
        "main:app",
        python,
        service_env,
        logs,
    )
    embeddings_config = tmp_path / "embeddings.config.json"
    embeddings_cache = tmp_path / "plugin-services-embeddings.json"
    vision_config = tmp_path / "vision.config.json"
    vision_cache = tmp_path / "plugin-services-vision.json"
    with running_service(inference, cleanup_timeout):
        inference.wait_ready(ready_timeout)
        embeddings_url = f"{inference.url}/embeddings"
        vision_url = f"{inference.url}/vision"
        _assert_descriptor(
            read_json(f"{embeddings_url}/plugin.json", 2.0),
            "inferenceEmbeddings",
            "1.0.0",
            {"semanticEmbeddings": "semantic-embeddings.json"},
        )
        _assert_descriptor(
            read_json(f"{vision_url}/plugin.json", 2.0),
            "inferenceVision",
            "1.2.0",
            {"objects": "objects.json", "faces": "faces.json", "text": "text.json"},
        )
        _write_config(
            embeddings_config,
            photos,
            index,
            storage,
            database,
            [embeddings_url],
        )
        commands["embeddings_import"] = run_process(
            [str(gallery), "run", "import", "--config", str(embeddings_config)],
            gallery_env,
            logs,
            "embeddings-import",
            embeddings_timeout,
            watched=(_service_process(inference),),
        )
        indexed = json.loads(gzip.decompress(index.read_bytes()))["data"]
        indexed_files = {
            item["filename"]: item["sha1sum"] for item in indexed if item["isFile"]
        }
        assert indexed_files == sha1_by_name
        directories = {
            parent.as_posix()
            for name in sha1_by_name
            for parent in Path(name).parents
            if parent != Path(".")
        }
        assert {
            item["filename"] for item in indexed if item["isDirectory"]
        } == directories
        assert len(indexed) == len(sha1_by_name) + len(directories)
        assert (
            f"imported {len(indexed)} files, extracted 176, database 176 entries"
            in commands["embeddings_import"].stdout
        )
        quality = _native_retrieval_metrics(
            storage,
            sha1_by_name,
            manifest,
            embeddings_url,
            settings,
        )
        _service_process(inference).require_running()
        shutil.copyfile(storage / "plugin-services.json", embeddings_cache)
        _write_config(
            vision_config,
            photos,
            index,
            storage,
            database,
            [vision_url],
        )
        commands["vision_extract"] = run_process(
            [
                str(gallery),
                "extract",
                "--config",
                str(vision_config),
                "--api-server-timeout",
                "30",
            ],
            gallery_env,
            logs,
            "vision-extract",
            vision_timeout,
            watched=(_service_process(inference),),
        )
        assert "extracted 176 entries" in commands["vision_extract"].stdout
        _service_process(inference).require_running()
        shutil.copyfile(storage / "plugin-services.json", vision_cache)
    assert inference.stop_result is not None
    # One process holds the embeddings, object and face models.
    assert inference.stop_result.peak_rss_kib < 3 * 1024 * 1024
    inference_log = inference.stop_result.stdout + inference.stop_result.stderr
    assert (
        inference_log.count(
            'POST /embeddings/extract?capability=semanticEmbeddings HTTP/1.1" 200 OK'
        )
        == 176
    )
    assert (
        inference_log.count('POST /vision/extract?capability=objects HTTP/1.1" 200 OK')
        == 176
    )
    assert (
        inference_log.count('POST /vision/extract?capability=faces HTTP/1.1" 200 OK')
        == 176
    )

    merged = merge_service_catalogs(
        [embeddings_cache, vision_cache],
        storage / "plugin-services.json",
    )
    assert {
        service["descriptor"]["name"]
        for service in merged["services"]
        if isinstance(service, dict)
    } == {"inferenceEmbeddings", "inferenceVision"}
    final_config = tmp_path / "final.config.json"
    _write_config(
        final_config,
        photos,
        index,
        storage,
        database,
        [embeddings_url, vision_url],
    )
    commands["database_create"] = run_process(
        [str(gallery), "database", "create", "--config", str(final_config)],
        gallery_env,
        logs,
        "database-create",
        database_timeout,
    )
    assert "created database" in commands["database_create"].stdout
    assert "with 176 entries" in commands["database_create"].stdout
    for name, result in commands.items():
        assert result.peak_rss_kib < 512 * 1024, (
            f"{name} peak RSS exceeds 512 MiB: {result.peak_rss_kib} KiB"
        )

    semantic, semantic_evidence = _artifact_documents(
        storage,
        sha1_by_name,
        "semantic-embeddings.json",
    )
    objects, object_evidence = _artifact_documents(
        storage,
        sha1_by_name,
        "objects.json",
    )
    faces, face_evidence = _artifact_documents(
        storage,
        sha1_by_name,
        "faces.json",
    )
    texts, text_evidence = _artifact_documents(
        storage,
        sha1_by_name,
        "text.json",
    )
    _verify_semantic_artifacts(semantic, storage, sha1_by_name, settings)
    object_detections = _verify_object_artifacts(
        objects,
        storage,
        sha1_by_name,
        settings,
        manifest["positive_object"],
    )
    face_detections = _verify_face_artifacts(
        faces,
        storage,
        sha1_by_name,
        settings,
    )
    _verify_text_artifacts(texts, settings)
    database_evidence = _verify_database(database, sha1_by_name, settings)
    failure_manifest = storage / "extraction-failures.ndjson"
    assert failure_manifest.is_file()
    assert failure_manifest.read_bytes() == b""

    evidence = {
        "corpus": {
            "count": len(sha1_by_name),
            "manifest_sha256": CORPUS_MANIFEST_SHA256,
        },
        "artifacts": {
            "semantic-embeddings.json": semantic_evidence,
            "objects.json": object_evidence,
            "faces.json": face_evidence,
            "text.json": text_evidence,
            "object_detections": object_detections,
            "face_detections": face_detections,
        },
        "database": database_evidence,
        "native_retrieval_quality": quality,
        "failure_manifest_bytes": failure_manifest.stat().st_size,
        "services": {
            "inference": {
                "starts": _service_process(inference).starts,
                **_process_evidence(
                    inference.stop_result,
                    logs / "inference.stdout.log",
                    logs / "inference.stderr.log",
                    tmp_path,
                ),
            },
        },
        "commands": {
            name: _process_evidence(
                result,
                logs / f"{name.replace('_', '-')}.stdout.log",
                logs / f"{name.replace('_', '-')}.stderr.log",
                tmp_path,
            )
            for name, result in commands.items()
        },
    }
    evidence_path = tmp_path / "model-pipeline-evidence.json"
    evidence_path.write_text(json.dumps(evidence, indent=2, sort_keys=True))
    print(json.dumps({"evidence": str(evidence_path), **evidence}), flush=True)
