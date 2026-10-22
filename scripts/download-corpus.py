import argparse
import datetime
import hashlib
import json
import os
import re
from pathlib import Path
from pathlib import PurePosixPath
from urllib.parse import urlencode
from urllib.request import Request
from urllib.request import urlopen

USER_AGENT = (
    "ReveriesCI/1.0 (https://github.com/kronael/reveries; licensed test corpus)"
)
TIMEOUT = 60
SOURCE_LIMIT = 50_000_000
TEMPORARY_LIMIT = 16_000_000
LICENSES = {
    "CC BY 2.0": "/licenses/by/2.0",
    "CC BY 3.0": "/licenses/by/3.0",
    "CC BY 4.0": "/licenses/by/4.0",
    "CC BY-SA 3.0": "/licenses/by-sa/3.0",
    "CC BY-SA 4.0": "/licenses/by-sa/4.0",
    "CC BY-SA 2.5 ca": "/licenses/by-sa/2.5/ca/deed.en",
    "Public domain": "/publicdomain/mark/1.0/",
}


def download(url: str) -> bytes:
    request = Request(url, headers={"User-Agent": USER_AGENT})
    with urlopen(request, timeout=TIMEOUT) as response:
        return response.read()


def get_urls(titles: list[str]) -> dict[str, str]:
    urls = {}
    for start in range(0, len(titles), 50):
        batch = titles[start : start + 50]
        query = urlencode(
            {
                "action": "query",
                "format": "json",
                "formatversion": "2",
                "titles": "|".join(batch),
                "prop": "imageinfo",
                "iiprop": "url",
                "iiurlwidth": 1600,
            }
        )
        result = json.loads(
            download("https://commons.wikimedia.org/w/api.php?" + query)
        )["query"]
        normalized = {
            item["from"]: item["to"] for item in result.get("normalized", [])
        }
        pages = {page["title"]: page for page in result["pages"]}
        for title in batch:
            page = pages[normalized.get(title, title)]
            urls[title] = page["imageinfo"][0]["thumburl"]
    return urls


def checked_path(root: Path, name: str) -> Path:
    path = PurePosixPath(name)
    if (
        not name
        or path.is_absolute()
        or ".." in path.parts
        or str(path) != name
        or "\\" in name
        or any(ord(char) < 32 or ord(char) == 127 for char in name)
    ):
        raise ValueError(f"Unsafe path: {name}")
    result = root / name
    for parent in [result, *result.parents]:
        if parent.is_symlink():
            raise ValueError(f"Symlink is not allowed: {parent}")
    return result


def sha256(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def read_manifest(path: Path) -> dict:
    manifest = json.loads(path.read_text())
    sources = manifest["sources"]
    files = set()
    ids = set()
    total = 0
    for row in sources:
        label = f"{row.get('file')}: {row.get('title')}"
        required = (
            "id",
            "file",
            "title",
            "url",
            "source",
            "author",
            "attribution_text",
            "license",
            "license_url",
            "revision",
            "sha256",
        )
        if any(
            not isinstance(row.get(key), str) or not row[key].strip()
            for key in required
        ):
            raise ValueError(f"Missing source credit: {label}")
        attribution = row.get("attribution", {})
        if (
            row["license"] not in LICENSES
            or not row["license_url"].startswith(
                "https://creativecommons.org" + LICENSES[row["license"]]
            )
            or not row["source"].startswith(
                "https://commons.wikimedia.org/wiki/File:"
            )
            or not all(
                attribution.get(key) is True
                for key in ("link_source", "link_license", "indicate_changes")
            )
            or attribution.get("credit_author")
            != (row["license"] != "Public domain")
            or attribution.get("share_alike") != ("BY-SA" in row["license"])
        ):
            raise ValueError(f"Invalid source credit: {label}")
        datetime.datetime.fromisoformat(row["revision"])
        if not row["title"].startswith("File:"):
            raise ValueError(f"Invalid source title: {label}")
        checked_path(Path("."), row["file"])
        if row["file"] in files or row["id"] in ids:
            raise ValueError(f"Repeated source: {label}")
        files.add(row["file"])
        ids.add(row["id"])
        size = row.get("bytes")
        if (
            type(size) is not int
            or not 0 < size <= TEMPORARY_LIMIT
            or not re.fullmatch("[0-9a-f]{64}", row["sha256"])
        ):
            raise ValueError(f"Invalid source size/hash: {label}")
        total += size
    if total > SOURCE_LIMIT:
        raise ValueError(f"Source budget exceeded: {total} > {SOURCE_LIMIT}")
    return manifest


def verify_source(path: Path, row: dict) -> None:
    if path.stat().st_size != row["bytes"] or sha256(path) != row["sha256"]:
        raise ValueError(
            f"Source size/hash mismatch: {row['file']}: {row['title']}"
        )


def download_sources(manifest: dict, cache: Path, offline: bool) -> None:
    missing = []
    for row in manifest["sources"]:
        path = checked_path(cache, row["file"])
        if path.exists():
            verify_source(path, row)
        else:
            missing.append(row)
    if offline and missing:
        row = missing[0]
        raise ValueError(
            f"Missing offline source: {row['file']}: {row['title']}"
        )
    for row in missing:
        path = checked_path(cache, row["file"])
        part = checked_path(cache, row["file"] + ".part")
        path.parent.mkdir(parents=True, exist_ok=True)
        request = Request(row["url"], headers={"User-Agent": USER_AGENT})
        try:
            with (
                urlopen(request, timeout=TIMEOUT) as response,
                part.open("wb") as stream,
            ):
                size = 0
                while data := response.read(65536):
                    size += len(data)
                    if size > row["bytes"]:
                        raise ValueError("Download exceeds expected size")
                    stream.write(data)
            verify_source(part, row)
            part.replace(path)
        except Exception as exc:
            part.unlink(missing_ok=True)
            raise ValueError(
                f"Download failed: {row['file']}: {row['title']}: {exc}"
            ) from exc
        print(f"verified {row['file']}", flush=True)


def download_corpus(root: Path) -> None:
    manifest = json.loads(
        Path("inference-api/tests/models/corpus.json").read_text()
    )
    missing = [
        "File:" + photo["credit"]["title"]
        for photo in manifest["photos"]
        if photo["credit"]["source"] and not (root / photo["file"]).exists()
    ]
    urls = get_urls(missing)
    for photo in manifest["photos"]:
        path = root / photo["file"]
        if path.exists():
            data = path.read_bytes()
        elif not photo["credit"]["source"]:
            data = (
                Path("scripts/fixtures/corpus") / photo["file"]
            ).read_bytes()
        else:
            data = download(urls["File:" + photo["credit"]["title"]])
        actual = hashlib.sha256(data).hexdigest()
        if actual != photo["sha256"]:
            raise ValueError(f"Corpus SHA256 mismatch: {photo['file']}")
        if not path.exists():
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        print(f"verified {photo['file']}", flush=True)


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--manifest", type=Path)
    parser.add_argument("--cache", type=Path)
    parser.add_argument("--offline", action="store_true")
    args = parser.parse_args()
    if args.manifest:
        cache = args.cache or Path(
            os.environ.get(
                "DEMO_CACHE",
                str(
                    Path(
                        os.environ.get(
                            "XDG_CACHE_HOME", str(Path.home() / ".cache")
                        )
                    )
                    / "reveries/demo"
                ),
            )
        )
        download_sources(read_manifest(args.manifest), cache, args.offline)
    else:
        if args.cache or args.offline:
            parser.error("--cache and --offline require --manifest")
        download_corpus(Path(os.environ["CORPUS_DIR"]))


if __name__ == "__main__":
    main()
