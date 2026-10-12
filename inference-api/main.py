import logging
from collections.abc import AsyncIterator, Callable
from contextlib import asynccontextmanager
from functools import partial

from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from config import Settings, get_settings
from contract import build_contract_router
from routes import ApiError, Models, router
from services import EMBEDDINGS_SERVICE, VISION_SERVICE, Adapter, Service

log = logging.getLogger(__name__)

type ModelLoader = Callable[[Settings], Models]

ALL_ADAPTERS = (Adapter.SIGLIP, Adapter.OBJECTS, Adapter.FACES)


def load_models(settings: Settings, adapters: tuple[Adapter, ...]) -> Models:
    from faces import Faces
    from objects import Objects
    from siglip import Siglip

    return Models(
        siglip=Siglip.load(settings) if Adapter.SIGLIP in adapters else None,
        objects=Objects.load(settings) if Adapter.OBJECTS in adapters else None,
        faces=Faces.load(settings) if Adapter.FACES in adapters else None,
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

    async def handle_api_error(
        _: Request,
        exc: ApiError,
    ) -> JSONResponse:
        return JSONResponse(
            status_code=exc.status,
            content={"error": {"code": exc.code, "message": exc.message}},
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
    app.exception_handler(RequestValidationError)(handle_validation_error)
    app.exception_handler(Exception)(handle_internal_error)
    return app


app = create_app()
embeddings_app = create_app(service=EMBEDDINGS_SERVICE)
vision_app = create_app(service=VISION_SERVICE)
