import json
import os
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.request
from contextlib import contextmanager
from dataclasses import asdict, dataclass
from pathlib import Path
from typing import Self


@dataclass(frozen=True, slots=True)
class ProcessResult:
    argv: list[str]
    pid: int
    exit_code: int | None
    signal: int | None
    peak_rss_kib: int
    elapsed_seconds: float
    stdout: str
    stderr: str


class ProcessFailed(RuntimeError):
    pass


class OwnedProcess:
    def __init__(
        self,
        argv: list[str],
        env: dict[str, str],
        stdout: Path,
        stderr: Path,
        pass_fds: tuple[int, ...] = (),
    ) -> None:
        self.argv = argv
        self.env = env
        self.stdout = stdout
        self.stderr = stderr
        self.pass_fds = pass_fds
        self.pid: int | None = None
        self.started = 0.0
        self.starts = 0
        self.result: ProcessResult | None = None
        self._popen: subprocess.Popen[bytes] | None = None

    def start(self) -> Self:
        if self.starts != 0:
            raise ProcessFailed(f"process already started: {self.argv}")
        self.stdout.parent.mkdir(parents=True, exist_ok=True)
        with (
            self.stdout.open("wb") as stdout_stream,
            self.stderr.open("wb") as stderr_stream,
        ):
            self.started = time.monotonic()
            self._popen = subprocess.Popen(
                self.argv,
                stdin=subprocess.DEVNULL,
                stdout=stdout_stream,
                stderr=stderr_stream,
                env=self.env,
                pass_fds=self.pass_fds,
                start_new_session=True,
            )
            self.pid = self._popen.pid
            self.starts = 1
        return self

    def poll(self) -> ProcessResult | None:
        if self.result is not None:
            return self.result
        if self.pid is None:
            raise ProcessFailed(f"process did not start: {self.argv}")
        pid, status, usage = os.wait4(self.pid, os.WNOHANG)
        if pid == 0:
            return None
        exit_code = os.waitstatus_to_exitcode(status)
        if self._popen is not None:
            self._popen.returncode = exit_code
        self.result = ProcessResult(
            argv=list(self.argv),
            pid=self.pid,
            exit_code=exit_code if exit_code >= 0 else None,
            signal=-exit_code if exit_code < 0 else None,
            peak_rss_kib=usage.ru_maxrss,
            elapsed_seconds=time.monotonic() - self.started,
            stdout=self.stdout.read_text(errors="replace"),
            stderr=self.stderr.read_text(errors="replace"),
        )
        report = self.stdout.with_suffix(".result.json")
        report.write_text(json.dumps(asdict(self.result), indent=2))
        return self.result

    def wait(
        self,
        timeout: float,
        watched: tuple["OwnedProcess", ...] = (),
    ) -> ProcessResult:
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            result = self.poll()
            if result is not None:
                return result
            for process in watched:
                watched_result = process.poll()
                if watched_result is None:
                    continue
                stopped = self._stop(5.0)
                raise ProcessFailed(
                    self._failure_message(
                        f"watched process {process.argv} stopped as "
                        f"{describe_status(watched_result)}; stopped command as "
                        f"{describe_status(stopped)}"
                    )
                )
            time.sleep(min(0.05, max(0.0, deadline - time.monotonic())))
        stopped = self._stop(5.0)
        raise TimeoutError(
            self._failure_message(
                f"process exceeded {timeout:.3f}s and stopped as "
                f"{describe_status(stopped)}"
            )
        )

    def require_running(self) -> None:
        result = self.poll()
        if result is not None:
            raise ProcessFailed(
                self._failure_message(
                    f"process stopped before cleanup as {describe_status(result)}"
                )
            )

    def stop_deliberately(self, timeout: float) -> ProcessResult:
        self.require_running()
        result = self._signal_and_wait(signal.SIGTERM, timeout)
        if result.signal != signal.SIGTERM:
            raise ProcessFailed(
                self._failure_message(
                    f"deliberate SIGTERM cleanup ended as {describe_status(result)}"
                )
            )
        return result

    def _stop(self, timeout: float) -> ProcessResult:
        result = self.poll()
        if result is not None:
            return result
        result = self._signal_and_wait(signal.SIGTERM, timeout)
        if result is not None:
            return result
        return self._signal_and_wait(signal.SIGKILL, timeout)

    def _signal_and_wait(
        self,
        process_signal: signal.Signals,
        timeout: float,
    ) -> ProcessResult:
        if self.pid is None:
            raise ProcessFailed(f"process did not start: {self.argv}")
        result = self.poll()
        if result is not None:
            return result
        try:
            group = os.getpgid(self.pid)
            if group != self.pid:
                raise ProcessFailed(
                    f"refusing to signal non-owned process group {group} for {self.pid}"
                )
            os.killpg(group, process_signal)
        except ProcessLookupError:
            result = self.poll()
            if result is not None:
                return result
            raise
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            result = self.poll()
            if result is not None:
                return result
            time.sleep(min(0.05, max(0.0, deadline - time.monotonic())))
        if process_signal is signal.SIGKILL:
            raise ProcessFailed(f"process {self.pid} survived SIGKILL")
        return self._signal_and_wait(signal.SIGKILL, timeout)

    def _failure_message(self, message: str) -> str:
        stdout = self.stdout.read_text(errors="replace")
        stderr = self.stderr.read_text(errors="replace")
        return f"{message}\nstdout:\n{stdout}\nstderr:\n{stderr}"


class UvicornService:
    def __init__(
        self,
        name: str,
        app: str,
        python: Path,
        env: dict[str, str],
        logs: Path,
    ) -> None:
        self.name = name
        self.app = app
        self.python = python
        self.env = env
        self.logs = logs
        self.process: OwnedProcess | None = None
        self.url = ""
        self.stop_result: ProcessResult | None = None

    def start(self) -> Self:
        listener = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        listener.bind(("127.0.0.1", 0))
        listener.listen()
        listener.set_inheritable(True)
        port = listener.getsockname()[1]
        argv = [
            str(self.python),
            "-m",
            "uvicorn",
            self.app,
            "--fd",
            str(listener.fileno()),
            "--lifespan",
            "on",
            "--timeout-graceful-shutdown",
            "30",
        ]
        process = OwnedProcess(
            argv,
            self.env,
            self.logs / f"{self.name}.stdout.log",
            self.logs / f"{self.name}.stderr.log",
            pass_fds=(listener.fileno(),),
        )
        try:
            self.process = process.start()
        finally:
            listener.close()
        self.url = f"http://127.0.0.1:{port}"
        return self

    def wait_ready(self, timeout: float) -> dict[str, object]:
        if self.process is None:
            raise ProcessFailed(f"service {self.name} did not start")
        deadline = time.monotonic() + timeout
        last_error = "no request attempted"
        while time.monotonic() < deadline:
            result = self.process.poll()
            if result is not None:
                raise ProcessFailed(
                    self.process._failure_message(
                        f"service {self.name} stopped during readiness as "
                        f"{describe_status(result)}"
                    )
                )
            remaining = deadline - time.monotonic()
            try:
                ready = read_json(f"{self.url}/ready", min(2.0, remaining))
                if ready != {"ready": "OK"}:
                    raise ProcessFailed(f"service {self.name} returned {ready}")
                descriptor = read_json(
                    f"{self.url}/plugin.json",
                    min(2.0, remaining),
                )
                return descriptor
            except (OSError, ValueError, urllib.error.URLError) as exc:
                last_error = str(exc)
                time.sleep(min(0.1, max(0.0, deadline - time.monotonic())))
        raise TimeoutError(
            self.process._failure_message(
                f"service {self.name} readiness exceeded {timeout:.3f}s: {last_error}"
            )
        )

    def stop(self, timeout: float) -> ProcessResult:
        if self.process is None:
            raise ProcessFailed(f"service {self.name} did not start")
        self.stop_result = self.process.stop_deliberately(timeout)
        return self.stop_result


@contextmanager
def running_service(
    service: UvicornService,
    cleanup_timeout: float,
):
    service.start()
    try:
        yield service
    except BaseException as body_error:
        try:
            service.stop(cleanup_timeout)
        except BaseException as cleanup_error:
            raise BaseExceptionGroup(
                f"service {service.name} failed and cleanup failed",
                [body_error, cleanup_error],
            ) from None
        raise
    else:
        service.stop(cleanup_timeout)


def run_process(
    argv: list[str],
    env: dict[str, str],
    logs: Path,
    name: str,
    timeout: float,
    watched: tuple[OwnedProcess, ...] = (),
) -> ProcessResult:
    process = OwnedProcess(
        argv,
        env,
        logs / f"{name}.stdout.log",
        logs / f"{name}.stderr.log",
    ).start()
    try:
        result = process.wait(timeout, watched)
        if result.exit_code != 0:
            raise ProcessFailed(
                process._failure_message(
                    f"command stopped as {describe_status(result)}: {argv}"
                )
            )
        return result
    except BaseException as body_error:
        try:
            process._stop(5.0)
        except BaseException as cleanup_error:
            raise BaseExceptionGroup(
                f"command {argv} failed and cleanup failed",
                [body_error, cleanup_error],
            ) from None
        raise


def read_json(url: str, timeout: float) -> dict[str, object]:
    with urllib.request.urlopen(url, timeout=timeout) as response:
        if response.status != 200:
            raise ValueError(f"{url} returned HTTP {response.status}")
        value = json.load(response)
    if not isinstance(value, dict):
        raise ValueError(f"{url} did not return a JSON object")
    return value


def merge_service_catalogs(inputs: list[Path], output: Path) -> dict[str, object]:
    services: list[object] = []
    urls: set[str] = set()
    names: set[str] = set()
    for path in inputs:
        document = json.loads(path.read_bytes())
        items = document.get("services")
        if not isinstance(items, list) or len(items) != 1:
            raise ValueError(f"{path} must contain exactly one cached service")
        service = items[0]
        if not isinstance(service, dict):
            raise ValueError(f"{path} contains an invalid cached service")
        url = service.get("url")
        descriptor = service.get("descriptor")
        name = descriptor.get("name") if isinstance(descriptor, dict) else None
        if not isinstance(url, str) or not isinstance(name, str):
            raise ValueError(f"{path} has no service URL or name")
        if url in urls or name in names:
            raise ValueError(f"{path} duplicates service {name} at {url}")
        urls.add(url)
        names.add(name)
        services.append(service)
    result = {"services": services}
    output.write_text(json.dumps(result, separators=(",", ":")))
    return result


def describe_status(result: ProcessResult) -> str:
    if result.exit_code is not None:
        return f"exit {result.exit_code}"
    return f"signal {result.signal}"
