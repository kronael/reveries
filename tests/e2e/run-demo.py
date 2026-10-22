import json
import os
import signal
import socket
import sys
import tempfile
import threading
import time
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler
from http.server import ThreadingHTTPServer
from pathlib import Path

from config import get_settings
from tests.pipeline_harness import OwnedProcess
from tests.pipeline_harness import UvicornService
from tests.pipeline_harness import run_process
from tests.pipeline_harness import running_service


class Geocoder(BaseHTTPRequestHandler):
    def do_GET(self):
        query = urllib.parse.parse_qs(urllib.parse.urlsplit(self.path).query)
        latitude = float(query["lat"][0])
        city = "Melbourne" if latitude < 0 else "Wenduine" if latitude > 50 else "Paris"
        country = {"Paris": "France", "Melbourne": "Australia", "Wenduine": "Belgium"}[
            city
        ]
        body = json.dumps(
            {
                "addresstype": "road",
                "address": {
                    "city": city,
                    "country": country,
                    "road": "Demo road",
                },
            }
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_args):
        pass


def free_port():
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def stop_gallery(process):
    result = process._stop(10)
    assert result.exit_code == 0, result
    assert result.peak_rss_kib < 512 * 1024, result
    print(f"gallery peak RSS: {result.peak_rss_kib} KiB", flush=True)


def wait_gallery(process, url):
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        process.require_running()
        try:
            with urllib.request.urlopen(url + "/ready", timeout=1) as response:
                if response.status == 200:
                    return
        except OSError:
            time.sleep(0.1)
    raise TimeoutError("Gallery did not become ready")


def main():
    def terminate(_signal, _frame):
        raise SystemExit(130)

    signal.signal(signal.SIGTERM, terminate)
    signal.signal(signal.SIGINT, terminate)
    root = Path.cwd()
    settings = get_settings()
    assert "MODEL_DIR" in os.environ, "MODEL_DIR must name prepared local weights"
    assert settings.model_dir.is_dir(), settings.model_dir
    gallery = Path(
        os.environ.get("REVERIES_BIN") or root / "go/dist/reveries"
    ).resolve()
    webapp = Path(
        os.environ.get("REVERIES_WEBAPP_DIR") or root / "packages/webapp/dist"
    ).resolve()
    playwright = Path(
        os.environ.get("PLAYWRIGHT_BIN")
        or root / "tests/e2e/node_modules/.bin/playwright"
    )
    if not playwright.is_absolute():
        playwright = root / "tests/e2e" / playwright
    assert gallery.is_file() and os.access(gallery, os.X_OK), gallery
    assert (webapp / "index.html").is_file(), webapp
    assert playwright.is_file(), playwright
    manifest = json.loads((root / "tests/fixtures/demo/manifest.json").read_text())
    count = sum(
        item["transform"]["kind"] != "duplicate" for item in manifest["placements"]
    )
    work = Path(tempfile.mkdtemp(prefix="reveries-demo-gate-"))
    print(f"disposable demo and logs: {work}", flush=True)
    env = dict(os.environ)
    env.update(
        {
            "PYTHONPATH": str(root / "inference-api"),
            "MODEL_DIR": str(settings.model_dir.resolve()),
            "HF_HOME": str(settings.model_dir.resolve() / "hf"),
            "HF_HUB_OFFLINE": "1",
            "TRANSFORMERS_OFFLINE": "1",
            "TOKENIZERS_PARALLELISM": "false",
            "OMP_NUM_THREADS": "2",
            "MKL_NUM_THREADS": "2",
            "OPENBLAS_NUM_THREADS": "1",
            "NUMEXPR_NUM_THREADS": "1",
            "VECLIB_MAXIMUM_THREADS": "1",
            "REVERIES_WEBAPP_DIR": str(webapp),
            "DEMO_DIR": str(work),
            "DEMO_OFFLINE": "1",
            "FORBID_SKIPS": "1",
        }
    )
    geocoder = ThreadingHTTPServer(("127.0.0.1", 0), Geocoder)
    thread = threading.Thread(target=geocoder.serve_forever, daemon=True)
    thread.start()
    env["DEMO_GEO_URL"] = f"http://127.0.0.1:{geocoder.server_port}"
    env["DEMO_PORT"] = str(free_port())
    env["REVERIES_URL"] = f"http://127.0.0.1:{env['DEMO_PORT']}/"
    env["DEMO_URL"] = env["REVERIES_URL"]
    inference = UvicornService("inference", "main:app", Path(sys.executable), env, work)
    try:
        with running_service(inference, 45):
            inference.wait_ready(300)
            env["DEMO_INFERENCE_URL"] = inference.url
            generated = run_process(
                [sys.executable, "scripts/create-demo.py", "--offline"],
                env,
                work,
                "generate",
                600,
                watched=(inference.process,),
            )
            print(generated.stdout, flush=True)
            config = work / "reveries.config.json"
            command = [str(gallery), "run", "import", "--config", str(config)]
            for number in 1, 2:
                result = run_process(
                    command,
                    env,
                    work,
                    f"import-{number}",
                    2400,
                    watched=(inference.process,),
                )
                assert result.peak_rss_kib < 512 * 1024, result
                print(
                    f"import {number}: {result.stdout.strip()}; peak RSS "
                    f"{result.peak_rss_kib} KiB",
                    flush=True,
                )
                assert f"database {count} entries" in result.stdout, result.stdout
                if number == 2:
                    assert "extracted 0," in result.stdout, result.stdout
            failures = work / "storage/extraction-failures.ndjson"
            assert not failures.exists() or not failures.read_text().strip(), failures
            for phase in "fresh", "restart":
                process = OwnedProcess(
                    [
                        str(gallery),
                        "serve",
                        "--config",
                        str(config),
                        "--no-import-sources",
                        "--no-watch-sources",
                    ],
                    env,
                    work / f"gallery-{phase}.stdout.log",
                    work / f"gallery-{phase}.stderr.log",
                ).start()
                try:
                    wait_gallery(process, env["DEMO_URL"].rstrip("/"))
                    env["DEMO_PHASE"] = phase
                    if phase == "fresh":
                        checked = run_process(
                            [
                                sys.executable,
                                "-X",
                                "dev",
                                "-W",
                                "error",
                                "-m",
                                "pytest",
                                "-s",
                                "inference-api/tests/models/test_demo.py",
                            ],
                            env,
                            work,
                            "models",
                            600,
                            watched=(inference.process, process),
                        )
                        print(checked.stdout, flush=True)
                    checked = run_process(
                        [
                            str(playwright),
                            "test",
                            "specs/demo.spec.js",
                            "--config",
                            str(root / "tests/e2e/playwright.config.js"),
                            "--output",
                            str(work / f"browser-{phase}"),
                        ],
                        env,
                        work,
                        f"browser-{phase}",
                        260,
                        watched=(inference.process, process),
                    )
                    print(checked.stdout, flush=True)
                finally:
                    stop_gallery(process)
    finally:
        geocoder.shutdown()
        geocoder.server_close()
        thread.join(5)
    result = inference.stop_result
    assert result is not None
    assert result.peak_rss_kib < 3 * 1024 * 1024, result
    print(f"inference peak RSS: {result.peak_rss_kib} KiB", flush=True)
    print("demo gate passed", flush=True)


if __name__ == "__main__":
    main()
