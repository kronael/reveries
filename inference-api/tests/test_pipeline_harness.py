"""Owned subprocess scenarios report exact status and stop only their groups."""

import json
import os
import signal
import socket
import sys
import time
from pathlib import Path

import pytest

from tests.pipeline_harness import (
    OwnedProcess,
    ProcessFailed,
    merge_service_catalogs,
    run_process,
)


def test_successful_process_reports_exit_and_resource_evidence(tmp_path: Path) -> None:
    result = run_process(
        [sys.executable, "-c", "value = bytearray(1048576); print(len(value))"],
        dict(os.environ),
        tmp_path,
        "success",
        5.0,
    )

    assert result.exit_code == 0
    assert result.signal is None
    assert result.peak_rss_kib > 0
    assert result.stdout == "1048576\n"


def test_failed_process_surfaces_exact_exit_and_logs(tmp_path: Path) -> None:
    with pytest.raises(ProcessFailed, match="exit 7") as raised:
        run_process(
            [
                sys.executable,
                "-c",
                "import sys; print('failed-start', file=sys.stderr); "
                "raise SystemExit(7)",
            ],
            dict(os.environ),
            tmp_path,
            "failure",
            5.0,
        )

    assert "failed-start" in str(raised.value)


def test_timeout_stops_the_owned_process_group(tmp_path: Path) -> None:
    script = (
        "import subprocess,sys,time; "
        "child=subprocess.Popen([sys.executable,'-c','import time; time.sleep(30)']); "
        "print(child.pid, flush=True); time.sleep(30)"
    )
    process = OwnedProcess(
        [sys.executable, "-c", script],
        dict(os.environ),
        tmp_path / "timeout.stdout.log",
        tmp_path / "timeout.stderr.log",
    ).start()
    try:
        deadline = time.monotonic() + 5.0
        while not process.stdout.read_text().strip():
            process.require_running()
            if time.monotonic() >= deadline:
                pytest.fail("child process did not report its PID")
            time.sleep(0.02)
        with pytest.raises(TimeoutError, match="exceeded"):
            process.wait(0.2)
    finally:
        if process.poll() is None:
            process.stop_deliberately(2.0)

    child_pid = int((tmp_path / "timeout.stdout.log").read_text().strip())
    deadline = time.monotonic() + 2.0
    while Path(f"/proc/{child_pid}").exists() and time.monotonic() < deadline:
        time.sleep(0.02)
    assert not Path(f"/proc/{child_pid}").exists()


def test_watched_failure_stops_the_active_command(tmp_path: Path) -> None:
    watched = OwnedProcess(
        [sys.executable, "-c", "raise SystemExit(9)"],
        dict(os.environ),
        tmp_path / "watched.stdout.log",
        tmp_path / "watched.stderr.log",
    ).start()

    with pytest.raises(ProcessFailed, match="watched process.*exit 9"):
        run_process(
            [sys.executable, "-c", "import time; time.sleep(30)"],
            dict(os.environ),
            tmp_path,
            "active",
            5.0,
            watched=(watched,),
        )


def test_deliberate_cleanup_requires_sigterm_status(tmp_path: Path) -> None:
    process = OwnedProcess(
        [sys.executable, "-c", "import time; time.sleep(30)"],
        dict(os.environ),
        tmp_path / "service.stdout.log",
        tmp_path / "service.stderr.log",
    ).start()

    result = process.stop_deliberately(2.0)

    assert result.signal == signal.SIGTERM
    assert process.starts == 1


def test_owned_process_inherits_explicit_socket(tmp_path: Path) -> None:
    listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    listener.bind(("127.0.0.1", 0))
    listener.listen()
    script = (
        "import socket,sys; "
        "listener=socket.socket(fileno=int(sys.argv[1])); "
        "print(listener.getsockname()[1])"
    )
    try:
        result = (
            OwnedProcess(
                [sys.executable, "-c", script, str(listener.fileno())],
                dict(os.environ),
                tmp_path / "fd.stdout.log",
                tmp_path / "fd.stderr.log",
                pass_fds=(listener.fileno(),),
            )
            .start()
            .wait(5.0)
        )
    finally:
        listener.close()

    assert result.exit_code == 0
    assert int(result.stdout) > 0


def test_two_single_service_catalogs_merge_once(tmp_path: Path) -> None:
    inputs = []
    for name in "embeddings", "vision":
        path = tmp_path / f"{name}.json"
        path.write_text(
            json.dumps(
                {
                    "services": [
                        {
                            "url": f"http://127.0.0.1/{name}",
                            "descriptor": {"name": name},
                            "schemas": {},
                        }
                    ]
                }
            )
        )
        inputs.append(path)

    output = tmp_path / "plugin-services.json"
    merged = merge_service_catalogs(inputs, output)

    assert len(merged["services"]) == 2
    assert json.loads(output.read_bytes()) == merged
