import logging
import os
from collections.abc import AsyncIterator, Callable
from contextlib import AsyncExitStack, asynccontextmanager
from functools import partial
from http import HTTPStatus

from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from starlette.exceptions import HTTPException as StarletteHTTPException

from config import Settings, get_settings
from contract import build_contract_router
from routes import ApiError, Models, health, router
from services import SERVICES, Adapter, Service, get_installed

log = logging.getLogger(__name__)

type ModelLoader = Callable[[Settings], Models]

ALL_ADAPTERS = tuple(Adapter)


def load_models(settings: Settings, adapters: tuple[Adapter, ...]) -> Models:
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
    from faces import Faces
    from objects import Objects
    from siglip import Siglip
    from text import Text

    return Models(
        siglip=Siglip.load(settings) if Adapter.SIGLIP in adapters else None,
        objects=Objects.load(settings) if Adapter.OBJECTS in adapters else None,
        faces=Faces.load(settings) if Adapter.FACES in adapters else None,
        text=Text.load(settings) if Adapter.TEXT in adapters else None,
    )


def create_app(
    settings: Settings | None = None,
    model_loader: ModelLoader | None = None,
    service: Service | None = None,
) -> FastAPI:
    settings = settings or get_settings()
    adapters = service.adapters if service else ALL_ADAPTERS
    model_loader = model_loader or partial(load_models, adapters=adapters)

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        log.info("loading models")
        app.state.settings = settings
        app.state.models = model_loader(settings)
        log.info("models loaded")
        yield
        del app.state.models

    title = f"Reveries {service.name}" if service else "Reveries inference API"
    app = FastAPI(title=title, lifespan=lifespan)
    app.include_router(router)
    if service:
        app.include_router(
            build_contract_router(service.name, service.version, service.capabilities)
        )
    add_error_handlers(app)
    return app


def add_error_handlers(app: FastAPI) -> None:
    async def handle_api_error(
        _: Request,
        exc: ApiError,
    ) -> JSONResponse:
        return JSONResponse(
            status_code=exc.status,
            content={"error": {"code": exc.code, "message": exc.message}},
        )

    async def handle_http_error(
        _: Request,
        exc: StarletteHTTPException,
    ) -> JSONResponse:
        return JSONResponse(
            status_code=exc.status_code,
            content={
                "error": {
                    "code": HTTPStatus(exc.status_code).name.lower(),
                    "message": exc.detail,
                }
            },
            headers=exc.headers,
        )

    async def handle_validation_error(
        _: Request,
        __: RequestValidationError,
    ) -> JSONResponse:
        return JSONResponse(
            status_code=400,
            content={
                "error": {
                    "code": "invalid_request",
                    "message": "Request body is invalid",
                }
            },
        )

    async def handle_internal_error(
        _: Request,
        exc: Exception,
    ) -> JSONResponse:
        log.exception("request failed", exc_info=exc)
        return JSONResponse(
            status_code=500,
            content={
                "error": {
                    "code": "inference_failed",
                    "message": "Model inference failed",
                }
            },
        )

    app.exception_handler(ApiError)(handle_api_error)
    app.exception_handler(StarletteHTTPException)(handle_http_error)
    app.exception_handler(RequestValidationError)(handle_validation_error)
    app.exception_handler(Exception)(handle_internal_error)


def create_inference_app(sub_apps: dict[str, FastAPI]) -> FastAPI:
    @asynccontextmanager
    async def lifespan(_: FastAPI) -> AsyncIterator[None]:
        async with AsyncExitStack() as stack:
            for sub_app in sub_apps.values():
                lifespan = sub_app.router.lifespan_context(sub_app)
                await stack.enter_async_context(lifespan)
            yield

    async def ready() -> dict[str, str]:
        if not all(hasattr(sub.state, "models") for sub in sub_apps.values()):
            raise ApiError(503, "not_ready", "Models are not loaded")
        return {"ready": "OK"}

    app = FastAPI(title="Reveries inference", lifespan=lifespan)
    app.get("/health")(health)
    app.get("/ready")(ready)
    for name, sub_app in sub_apps.items():
        app.mount(f"/{name}", sub_app)
    add_error_handlers(app)
    return app


def build_app(settings: Settings | None = None) -> FastAPI:
    settings = settings or get_settings()
    unknown = [name for name in settings.apps if name not in SERVICES]
    if unknown:
        raise ValueError(f"unknown INFERENCE_APPS names: {', '.join(unknown)}")
    if not settings.apps:
        raise ValueError("INFERENCE_APPS names no sub-app")
    return create_inference_app(
        {
            name: create_app(
                settings, service=get_installed(service, settings.model_dir)
            )
            for name, service in SERVICES.items()
            if name in settings.apps
        }
    )


app = build_app()
