import json
import os
import re
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import pytest

DOCKERFILE = (Path(__file__).parent.parent / "Dockerfile").read_text()


def command(instruction: str) -> list[str]:
    found = re.search(
        instruction + r" (\[.*?\])$",
        DOCKERFILE.replace("\\\n", ""),
        re.MULTILINE,
    )
    assert found
    return json.loads(found[1])


def test_the_server_writes_no_line_per_request() -> None:
    assert "--no-access-log" in command("ENTRYPOINT")


@pytest.mark.parametrize(("status", "healthy"), [(200, True), (503, False)])
def test_the_health_check_asks_ready_without_python(status: int, healthy: bool) -> None:
    asked: list[str] = []

    class Ready(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            asked.append(self.path)
            self.send_response(status)
            self.end_headers()

        def log_message(self, *args: object) -> None:
            pass

    check = command("CMD")
    assert check[0] == "bash"
    with ThreadingHTTPServer(("127.0.0.1", 0), Ready) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        environment = os.environ | {"UVICORN_PORT": str(server.server_port)}
        done = subprocess.run(check, env=environment, check=False, timeout=5)
        server.shutdown()
    assert (done.returncode == 0, asked) == (healthy, ["/ready"])
