import hashlib
import json
import os
from pathlib import Path
from urllib.parse import urlencode
from urllib.request import Request
from urllib.request import urlopen


def download(url: str) -> bytes:
    request = Request(
        url,
        headers={
            "User-Agent": "ReveriesCI/1.0 "
            "(https://github.com/kronael/reveries; licensed test corpus)"
        },
    )
    with urlopen(request, timeout=60) as response:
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


def main() -> None:
    root = Path(os.environ["CORPUS_DIR"])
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
            data = (Path("scripts/fixtures/corpus") / photo["file"]).read_bytes()
        else:
            data = download(urls["File:" + photo["credit"]["title"]])
        actual = hashlib.sha256(data).hexdigest()
        if actual != photo["sha256"]:
            raise ValueError(f"Corpus SHA256 mismatch: {photo['file']}")
        if not path.exists():
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        print(f"verified {photo['file']}", flush=True)


if __name__ == "__main__":
    main()
