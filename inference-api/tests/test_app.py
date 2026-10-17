from collections.abc import Callable
from dataclasses import replace

import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from test_api import get_settings
from test_contract import (
    get_embeddings_models,
    get_jpeg,
    get_vision_models,
)

from config import Settings, get_apps
from config import get_settings as get_env_settings
from contract import describe
from main import build_app, create_app, create_inference_app
from routes import Models
from services import EMBEDDINGS_SERVICE, VISION_SERVICE

IMAGE = {"content-type": "image/jpeg"}


class CountingLoader:
    def __init__(self, load: Callable[[Settings], Models]) -> None:
        self.load = load
        self.calls = 0

    def __call__(self, settings: Settings) -> Models:
        self.calls += 1
        return self.load(settings)


def build_root(
    embeddings: CountingLoader | None = None,
    vision: CountingLoader | None = None,
) -> FastAPI:
    embeddings = embeddings or CountingLoader(get_embeddings_models)
    vision = vision or CountingLoader(get_vision_models)
    settings = get_settings()
    return create_inference_app(
        {
            "embeddings": create_app(settings, embeddings, EMBEDDINGS_SERVICE),
            "vision": create_app(settings, vision, VISION_SERVICE),
        }
    )


def test_each_sub_app_serves_its_descriptor_below_its_prefix() -> None:
    with TestClient(build_root()) as client:
        embeddings = client.get("/embeddings/plugin.json").json()
        vision = client.get("/vision/plugin.json").json()

    assert embeddings["name"] == "inferenceEmbeddings"
    assert embeddings == describe(
        EMBEDDINGS_SERVICE.name,
        EMBEDDINGS_SERVICE.version,
        EMBEDDINGS_SERVICE.capabilities,
    )
    assert vision["name"] == "inferenceVision"
    assert vision == describe(
        VISION_SERVICE.name, VISION_SERVICE.version, VISION_SERVICE.capabilities
    )


def test_sub_app_routes_answer_below_their_prefix() -> None:
    image = get_jpeg()
    with TestClient(build_root()) as client:
        extract = client.post("/embeddings/extract", content=image, headers=IMAGE)
        text = client.post("/embeddings/text-embed", json={"text": "a cat"})
        objects = client.post(
            "/vision/extract?capability=objects", content=image, headers=IMAGE
        )

    assert extract.status_code == 200
    assert extract.json()["data"] == [0.6, 0.8]
    assert text.status_code == 200
    assert text.json()["data"] == [0.6, 0.8]
    assert objects.status_code == 200
    assert objects.json()["data"][0]["class"] == "cat"


def test_health_and_readiness_cover_the_root_and_every_sub_app() -> None:
    root = build_root()
    assert TestClient(root).get("/ready").status_code == 503
    assert TestClient(root).get("/ready").json()["error"]["code"] == "not_ready"

    with TestClient(root) as client:
        assert client.get("/health").json()["health"] == "OK"
        assert client.get("/ready").json() == {"ready": "OK"}
        assert client.get("/embeddings/ready").json() == {"ready": "OK"}
        assert client.get("/vision/ready").json() == {"ready": "OK"}


def test_an_unmounted_sub_app_answers_404() -> None:
    root = create_inference_app(
        {
            "embeddings": create_app(
                get_settings(), get_embeddings_models, EMBEDDINGS_SERVICE
            )
        }
    )

    with TestClient(root) as client:
        assert client.get("/vision/plugin.json").status_code == 404
        assert client.get("/ready").json() == {"ready": "OK"}


def test_each_enabled_loader_runs_once_per_startup() -> None:
    embeddings = CountingLoader(get_embeddings_models)
    vision = CountingLoader(get_vision_models)
    root = build_root(embeddings, vision)

    with TestClient(root) as client:
        client.get("/embeddings/ready")
        client.get("/vision/ready")
    assert (embeddings.calls, vision.calls) == (1, 1)

    with TestClient(root):
        pass
    assert (embeddings.calls, vision.calls) == (2, 2)


def test_a_failing_loader_stops_startup() -> None:
    def fail(_: Settings) -> Models:
        raise RuntimeError("missing models")

    root = build_root(vision=CountingLoader(fail))
    with pytest.raises(RuntimeError, match="missing models"), TestClient(root):
        raise AssertionError("startup unexpectedly succeeded")


def test_a_sub_app_refuses_a_capability_it_has_no_model_for() -> None:
    with TestClient(build_root()) as client:
        response = client.post("/vision/text-embed", json={"text": "a cat"})

    assert response.status_code == 503
    assert response.json()["error"]["code"] == "capability_not_served"


def test_build_app_rejects_unknown_names_and_an_empty_list() -> None:
    with pytest.raises(ValueError, match="speech"):
        build_app(replace(get_settings(), apps=("embeddings", "speech")))
    with pytest.raises(ValueError, match="no sub-app"):
        build_app(replace(get_settings(), apps=()))


def test_build_app_mounts_in_service_order_whatever_the_setting_order() -> None:
    both = build_app(replace(get_settings(), apps=("vision", "embeddings")))
    one = build_app(replace(get_settings(), apps=("vision",)))

    paths = [route.path for route in both.routes]
    assert paths.index("/embeddings") < paths.index("/vision")
    assert "/embeddings" not in [route.path for route in one.routes]
    assert TestClient(one).get("/embeddings/plugin.json").status_code == 404


def test_settings_read_the_app_names_from_the_environment(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    monkeypatch.delenv("INFERENCE_APPS", raising=False)
    assert get_env_settings().apps == ("embeddings", "vision")

    monkeypatch.setenv("INFERENCE_APPS", " vision, ,embeddings")
    assert get_env_settings().apps == ("vision", "embeddings")
    assert get_apps(" , ") == ()
