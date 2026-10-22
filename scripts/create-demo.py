import argparse
import json
import os
import resource
import runpy
import shutil
import subprocess
import sys
from pathlib import Path
from urllib.parse import urlsplit

DOWNLOADER = runpy.run_path("scripts/download-corpus.py")
checked_path = DOWNLOADER["checked_path"]
sha256 = DOWNLOADER["sha256"]
TEMPORARY_LIMIT = 16_000_000
OUTPUT_LIMIT = 65_000_000


def limit_file_size() -> None:
    resource.setrlimit(resource.RLIMIT_FSIZE, (TEMPORARY_LIMIT, TEMPORARY_LIMIT))


def run_process(args: list[str]) -> str:
    try:
        result = subprocess.run(
            args,
            check=True,
            text=True,
            capture_output=True,
            timeout=180,
            preexec_fn=limit_file_size,
        )
    except subprocess.CalledProcessError as exc:
        raise ValueError(f"{args[0]} failed: {exc.stderr[-2000:]}") from exc
    return result.stdout.strip()


def write_json(path: Path, value: dict) -> None:
    part = checked_path(path.parent, path.name + ".part")
    part.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n")
    part.replace(path)


def demo_url(name: str, default: str = "") -> str:
    value = os.environ.get(name, default).strip().rstrip("/")
    url = urlsplit(value)
    if (
        url.scheme not in {"http", "https"}
        or not url.hostname
        or url.username is not None
        or url.password is not None
        or url.query
        or url.fragment
        or any(character.isspace() for character in value)
    ):
        raise ValueError(f"{name} must be an HTTP(S) base URL")
    if url.port is not None and not 1 <= url.port <= 65535:
        raise ValueError(f"{name} must use a port from 1 to 65535")
    return value


def demo_config(root: Path) -> dict:
    root = root.resolve()
    port = int(os.environ.get("DEMO_PORT", "49189"))
    if not 1 <= port <= 65535:
        raise ValueError("DEMO_PORT must be from 1 to 65535")
    inference = demo_url("DEMO_INFERENCE_URL", "http://127.0.0.1:49180")
    geo = demo_url("DEMO_GEO_URL")
    return {
        "baseDir": str(root),
        "configDir": str(root),
        "configPrefix": "",
        "cacheDir": str(checked_path(root, "cache")),
        "sources": [
            {
                "dir": str(checked_path(root, "photos")),
                "index": str(checked_path(root, "photos.idx")),
                "downloadable": True,
            }
        ],
        "storage": {"dir": str(checked_path(root, "storage"))},
        "database": {"file": str(checked_path(root, "database.db"))},
        "events": {"file": str(checked_path(root, "events.db"))},
        "extractor": {
            "apiServer": {"url": inference + "/embeddings"},
            "geoReverse": {"url": geo},
            "stream": {"concurrent": 1},
        },
        "pluginManager": {"plugins": [{"url": inference + "/vision"}]},
        "server": {
            "host": "127.0.0.1",
            "port": port,
            "importSources": False,
            "watchSources": False,
        },
        "logger": [
            {"type": "console", "level": "info"},
            {
                "type": "file",
                "level": "debug",
                "file": str(checked_path(root, "reveries.log")),
            },
        ],
    }


def write_config(root: Path, config: dict) -> Path:
    path = checked_path(root, "reveries.config.json")
    if path.exists():
        if json.loads(path.read_text()) != config:
            raise ValueError(
                f"Configuration differs; preserve edits or use a new "
                f"demo directory: {path}"
            )
        return path
    root.mkdir(parents=True, exist_ok=True)
    write_json(path, config)
    return path


def write_metadata(path: Path, source: Path, placement: dict) -> None:
    metadata = placement["metadata"]
    kind = placement["transform"]["kind"]
    args = ["exiftool", "-overwrite_original", "-charset", "filename=UTF8"]
    if kind == "strip":
        args.append("-all=")
        if placement["transform"]["keep_tags"]:
            args.extend(f"-XMP-dc:Subject={tag}" for tag in metadata["tags"])
    else:
        if kind in {"crop", "exposure", "heic"}:
            args.extend(
                [
                    "-TagsFromFile",
                    str(source),
                    "-EXIF:all",
                    "-XMP:all",
                    "-IPTC:all",
                    "-ICC_Profile",
                    "-ThumbnailImage=",
                    "-ExifImageWidth=",
                    "-ExifImageHeight=",
                    "-Orientation#=1",
                ]
            )
        args.extend(
            [
                "-GPS:all=",
                "-XMP-exif:GPS*=",
                "-SubSecTime*=",
                "-XMP-exif:DateTimeOriginal=",
                "-XMP-xmp:CreateDate=",
                "-XMP-exif:DateTimeDigitized=",
                "-XMP-photoshop:DateCreated=",
                "-IPTC:DateCreated=",
                "-IPTC:TimeCreated=",
            ]
        )
        date = metadata["date"]
        if date:
            date = date.replace("-", ":", 2).replace("T", " ").removesuffix("Z")
            args.extend(
                [
                    f"-DateTimeOriginal={date}",
                    f"-CreateDate={date}",
                    f"-ModifyDate={date}",
                    "-OffsetTimeOriginal=+00:00",
                    "-OffsetTimeDigitized=+00:00",
                    "-OffsetTime=+00:00",
                ]
            )
        gps = metadata["gps"]
        if gps:
            latitude = gps["latitude"]
            longitude = gps["longitude"]
            args.extend(
                [
                    f"-GPSLatitude={abs(latitude)}",
                    f"-GPSLatitudeRef={'N' if latitude >= 0 else 'S'}",
                    f"-GPSLongitude={abs(longitude)}",
                    f"-GPSLongitudeRef={'E' if longitude >= 0 else 'W'}",
                ]
            )
        args.extend(
            [
                "-XMP-dc:Subject=",
                "-IPTC:Keywords=",
                "-XMP-lr:HierarchicalSubject=",
                f"-ImageDescription={metadata['caption']}",
                f"-XMP-dc:Description={metadata['caption']}",
            ]
        )
        for tag in metadata["tags"]:
            args.extend([f"-XMP-dc:Subject+={tag}", f"-IPTC:Keywords+={tag}"])
    args.append(str(path))
    run_process(args)


def build_photo(path: Path, source: Path, placement: dict, photos: Path) -> None:
    transform = placement["transform"]
    kind = transform["kind"]
    if kind == "duplicate":
        shutil.copyfile(checked_path(photos, transform["from"]), path)
        return
    if kind in {"copy", "strip"}:
        shutil.copyfile(source, path)
    elif kind in {"crop", "exposure"}:
        filters = []
        if kind == "crop":
            filters.append(
                f"crop={transform['width']}:{transform['height']}:"
                f"{transform['left']}:{transform['top']}"
            )
        if "brightness" in transform:
            filters.append(f"eq=brightness={transform['brightness']}")
        run_process(
            [
                "ffmpeg",
                "-v",
                "error",
                "-nostdin",
                "-i",
                str(source),
                "-vf",
                ",".join(filters),
                "-frames:v",
                "1",
                "-q:v",
                "2",
                "-threads",
                "1",
                str(path),
            ]
        )
    elif kind == "heic":
        run_process(
            [
                "vips",
                "heifsave",
                str(source),
                str(path),
                "--Q",
                str(transform["quality"]),
                "--compression",
                "hevc",
            ]
        )
    elif kind == "video":
        metadata = placement["metadata"]
        scale = (
            f"scale=w={transform['max_width']}:h={transform['max_height']}:"
            "force_original_aspect_ratio=decrease:force_divisible_by=2"
        )
        args = [
            "ffmpeg",
            "-v",
            "error",
            "-nostdin",
            "-i",
            str(source),
            "-t",
            str(transform["seconds"]),
            "-an",
            "-vf",
            scale,
            "-map_metadata",
            "-1",
            "-threads",
            "1",
        ]
        if transform["codec"] == "h264":
            args.extend(
                [
                    "-c:v",
                    "libx264",
                    "-preset",
                    "fast",
                    "-crf",
                    "27",
                    "-pix_fmt",
                    "yuv420p",
                    "-movflags",
                    "+faststart",
                ]
            )
        else:
            args.extend(
                [
                    "-c:v",
                    "libvpx-vp9",
                    "-crf",
                    "36",
                    "-b:v",
                    "0",
                    "-metadata",
                    f"DATE_TIME_ORIGINAL={metadata['date']}",
                    "-metadata",
                    "SUBJECT=" + metadata["tags"][0],
                    "-metadata",
                    "KEYWORDS=" + ",".join(metadata["tags"][1:]),
                    "-metadata",
                    "IMAGE_DESCRIPTION=" + metadata["caption"],
                ]
            )
        args.extend(
            [
                "-metadata",
                f"creation_time={metadata['date']}",
                str(path),
            ]
        )
        run_process(args)
        if transform["codec"] == "vp9":
            return
    else:
        raise ValueError(f"Unknown transformation: {kind}")
    write_metadata(path, source, placement)


def write_attribution(root: Path, manifest: dict, outputs: list[dict]) -> None:
    sources = {row["id"]: row for row in manifest["sources"]}
    lines = ["# Demo media attribution", ""]
    lines.extend(
        [
            "Each adaptation retains its source license.",
            "Dates, coordinates, tags and captions are demo metadata where stated.",
            "",
        ]
    )
    for output in outputs:
        source = sources[output["source"]]
        lines.extend(
            [
                "## " + output["destination"],
                "",
                "Title: " + source["title"],
                "",
                "Author: " + source["author"],
                "",
                "Required credit: " + source["attribution_text"],
                "",
                f"Source: [{source['title']}]({source['source']})",
                "",
                f"License: [{source['license']}]({source['license_url']})",
                "",
                "Modifications: " + " ".join(output["modifications"]),
                "",
                "Parent SHA-256: " + source["sha256"],
                "",
                "Output SHA-256: " + output["sha256"],
                "",
            ]
        )
    path = checked_path(root, "ATTRIBUTION.md")
    part = checked_path(root, "ATTRIBUTION.md.part")
    part.write_text("\n".join(lines))
    part.replace(path)


def build_demo(manifest_path: Path, root: Path, cache: Path, offline: bool) -> dict:
    manifest = DOWNLOADER["read_manifest"](manifest_path)
    fingerprint = sha256(manifest_path)
    sources = {row["id"]: row for row in manifest["sources"]}
    placements = manifest["placements"]
    names = set()
    for placement in placements:
        name = placement["destination"]
        checked_path(root / "photos", name)
        if name in names or placement["source"] not in sources:
            raise ValueError(f"Invalid placement: {name}")
        if (
            placement["transform"]["kind"] == "duplicate"
            and placement["transform"]["from"] not in names
        ):
            raise ValueError(f"Duplicate parent must precede output: {name}")
        names.add(name)
    receipt_path = checked_path(root, ".progress.json")
    completed_path = checked_path(root, "manifest.json")
    receipt = {}
    if completed_path.exists():
        receipt = json.loads(completed_path.read_text())
    elif receipt_path.exists():
        receipt = json.loads(receipt_path.read_text())
    if receipt and receipt.get("source_manifest_sha256") != fingerprint:
        raise ValueError("Source manifest changed; use a new demo directory")
    outputs = receipt.get("outputs", [])
    known = {row["destination"]: row for row in outputs}
    if len(known) != len(outputs) or not set(known) <= names:
        raise ValueError("Invalid output receipt")
    photos = checked_path(root, "photos")
    if photos.exists():
        for path in photos.rglob("*"):
            checked_path(photos, path.relative_to(photos).as_posix())
            if path.is_file() and path.relative_to(photos).as_posix() not in known:
                raise ValueError(f"Untracked output; use a new directory: {path}")
    for name, output in known.items():
        path = checked_path(photos, name)
        if (
            not path.is_file()
            or path.stat().st_size != output["bytes"]
            or sha256(path) != output["sha256"]
        ):
            raise ValueError(f"Output changed or missing: {path}")
    DOWNLOADER["download_sources"](manifest, cache, offline)
    if completed_path.exists():
        if set(known) != names:
            raise ValueError("Incomplete completion manifest")
        write_attribution(root, manifest, outputs)
        return receipt
    versions = {
        "exiftool": run_process(["exiftool", "-ver"]),
        "ffmpeg": run_process(["ffmpeg", "-version"]).splitlines()[0],
        "vips": run_process(["vips", "--version"]),
    }
    if receipt and receipt["tools"] != versions:
        raise ValueError("Tools changed; use a new demo directory")
    receipt = {
        "schema": 1,
        "source_manifest_sha256": fingerprint,
        "tools": versions,
        "blocked_features": manifest["blocked_features"],
        "outputs": outputs,
    }
    root.mkdir(parents=True, exist_ok=True)
    total = sum(row["bytes"] for row in outputs)
    for placement in placements:
        name = placement["destination"]
        if name in known:
            continue
        path = checked_path(photos, name)
        path.parent.mkdir(parents=True, exist_ok=True)
        source = sources[placement["source"]]
        try:
            build_photo(path, cache / source["file"], placement, photos)
            size = path.stat().st_size
            total += size
            if size > TEMPORARY_LIMIT or total > OUTPUT_LIMIT:
                raise ValueError(f"Output budget exceeded: {name}: {total}")
        except Exception as exc:
            path.unlink(missing_ok=True)
            raise ValueError(f"Build failed: {name}: {source['title']}: {exc}") from exc
        outputs.append(
            {
                **placement,
                "sha256": sha256(path),
                "bytes": size,
                "source_sha256": source["sha256"],
                "license": source["license"],
                "license_url": source["license_url"],
            }
        )
        write_json(receipt_path, receipt)
        print(f"built {name}", flush=True)
    write_attribution(root, manifest, outputs)
    write_json(completed_path, receipt)
    receipt_path.unlink(missing_ok=True)
    return receipt


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--manifest",
        type=Path,
        default=Path("tests/fixtures/demo/manifest.json"),
    )
    parser.add_argument(
        "--offline",
        action="store_true",
        default=os.environ.get("DEMO_OFFLINE") == "1",
    )
    args = parser.parse_args()
    root = Path(
        os.environ.get(
            "DEMO_DIR",
            str(
                Path(os.environ.get("XDG_DATA_HOME", str(Path.home() / ".local/share")))
                / "reveries/demo"
            ),
        )
    )
    cache = Path(
        os.environ.get(
            "DEMO_CACHE",
            str(
                Path(os.environ.get("XDG_CACHE_HOME", str(Path.home() / ".cache")))
                / "reveries/demo"
            ),
        )
    )
    try:
        root = root.resolve()
        config = demo_config(root)
        receipt = build_demo(args.manifest, root, cache, args.offline)
        config_path = write_config(root, config)
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        print(f"Demo failed: {exc}", file=sys.stderr)
        raise SystemExit(1) from exc
    total = sum(row["bytes"] for row in receipt["outputs"])
    print(f"verified {len(receipt['outputs'])} outputs, {total} bytes: {root}")
    print(f"configuration: {config_path}")


if __name__ == "__main__":
    main()
