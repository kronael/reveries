import logging
from collections.abc import AsyncIterator, Callable
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse

from config import Settings, get_settings
from routes import ApiError, Models, router

log = logging.getLogger(__name__)

type ModelLoader = Callable[[Settings], Models]


def load_models(settings: Settings) -> Models:
    from faces import Faces
    from objects import Objects
    from siglip import Siglip

    return Models(
        siglip=Siglip.load(settings),
        objects=Objects.load(settings),
        faces=Faces.load(settings),
    )


def create_app(
    settings: Settings | None = None,
    model_loader: ModelLoader | None = None,
) -> FastAPI:
    settings = settings or get_settings()
    model_loader = model_loader or load_models

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        log.info("loading models")
        app.state.settings = settings
        app.state.models = model_loader(settings)
        log.info("models loaded")
        yield
        del app.state.models

    app = FastAPI(title="Reveries ML API", lifespan=lifespan)
    app.include_router(router)

    @app.exception_handler(ApiError)
    async def handle_api_error(
        _: Request,
        exc: ApiError,
    ) -> JSONResponse:
        return JSONResponse(
            status_code=exc.status,
            content={"error": {"code": exc.code, "message": exc.message}},
        )

    @app.exception_handler(RequestValidationError)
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

    @app.exception_handler(Exception)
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

    return app


app = create_app()
