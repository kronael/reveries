# pyright: basic
import copy
import hashlib
import json
import os
import runpy
import subprocess
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler
from http.server import ThreadingHTTPServer
from pathlib import Path
from unittest.mock import patch

DOWNLOADER = runpy.run_path("scripts/download-corpus.py")
BUILDER = runpy.run_path("scripts/create-demo.py")
TEMPLATE = json.loads(Path("tests/fixtures/demo/manifest.json").read_text())


class Handler(BaseHTTPRequestHandler):
    requests = 0

    def log_message(self, *args):
        pass

    def do_GET(self):
        type(self).requests += 1
        if self.path == "/timeout":
            time.sleep(0.15)
            return
        if self.path == "/failure":
            self.send_error(503)
            return
        self.send_response(200)
        self.send_header("Content-Length", "100" if self.path == "/short" else "4")
        self.end_headers()
        self.wfile.write(b"data")


class DownloadTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever)
        self.thread.start()
        self.addCleanup(self.stop_server)
        Handler.requests = 0
        self.row = copy.deepcopy(TEMPLATE["sources"][0])
        self.row.update(
            file="source.jpg",
            bytes=4,
            sha256=hashlib.sha256(b"data").hexdigest(),
        )
        self.url = f"http://127.0.0.1:{self.server.server_port}"
        self.row["url"] = self.url + "/ok"

    def stop_server(self):
        self.server.shutdown()
        self.thread.join()
        self.server.server_close()

    def download(self, offline=False):
        DOWNLOADER["download_sources"]({"sources": [self.row]}, self.root, offline)

    def test_cold_warm_and_offline_make_one_request(self):
        self.download()
        self.assertEqual((self.root / "source.jpg").read_bytes(), b"data")
        before = (self.root / "source.jpg").stat().st_mtime_ns
        self.download()
        self.download(offline=True)
        self.assertEqual(Handler.requests, 1)
        self.assertEqual((self.root / "source.jpg").stat().st_mtime_ns, before)

    def test_failures_do_not_publish_or_keep_part_files(self):
        for path, size, digest in [
            ("/failure", 4, self.row["sha256"]),
            ("/short", 100, self.row["sha256"]),
            ("/ok", 4, "0" * 64),
            ("/ok", 3, self.row["sha256"]),
        ]:
            with self.subTest(path=path, size=size, digest=digest):
                self.row.update(url=self.url + path, bytes=size, sha256=digest)
                with self.assertRaisesRegex(ValueError, "source.jpg: File:"):
                    self.download()
                self.assertEqual(list(self.root.iterdir()), [])

    def test_timeout_makes_one_request(self):
        self.row["url"] = self.url + "/timeout"
        namespace = DOWNLOADER["download_sources"].__globals__
        with (
            patch.dict(namespace, TIMEOUT=0.03),
            self.assertRaisesRegex(ValueError, "timed out"),
        ):
            self.download()
        self.assertEqual(Handler.requests, 1)
        self.assertEqual(list(self.root.iterdir()), [])

    def test_corrupt_cache_and_missing_offline_use_zero_requests(self):
        with self.assertRaisesRegex(ValueError, "Missing offline source"):
            self.download(offline=True)
        (self.root / "source.jpg").write_bytes(b"oops")
        with self.assertRaisesRegex(ValueError, "size/hash mismatch"):
            self.download()
        self.assertEqual(Handler.requests, 0)

    def test_invalid_credits_paths_and_budgets_fail_before_network(self):
        for key, value in [
            ("author", ""),
            ("attribution_text", ""),
            ("license", "Unknown"),
            ("file", "../escape"),
            ("bytes", 16_000_001),
            ("license_url", "https://invalid.test/"),
        ]:
            with self.subTest(key=key):
                row = {**self.row, key: value}
                manifest = self.root / "manifest.json"
                manifest.write_text(json.dumps({"sources": [row]}))
                with self.assertRaises(ValueError):
                    DOWNLOADER["read_manifest"](manifest)
        rows = []
        for index in range(4):
            rows.append(
                {
                    **self.row,
                    "id": str(index),
                    "file": f"{index}.jpg",
                    "bytes": 13_000_000,
                }
            )
        manifest.write_text(json.dumps({"sources": rows}))
        with self.assertRaisesRegex(ValueError, "Source budget exceeded"):
            DOWNLOADER["read_manifest"](manifest)
        self.assertEqual(Handler.requests, 0)


class ConfigTest(unittest.TestCase):
    def test_attribution_retains_every_required_credit(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            outputs = [{**row, "sha256": "0" * 64} for row in TEMPLATE["placements"]]
            BUILDER["write_attribution"](root, TEMPLATE, outputs)
            text = (root / "ATTRIBUTION.md").read_text()
            for source in TEMPLATE["sources"]:
                self.assertIn("Required credit: " + source["attribution_text"], text)
            for credit in [
                "gileslaurent.com",
                "http://www.royan.com.ar",
                "julesvernex2.com",
                "Dietmar Rabich / Wikimedia Commons",
            ]:
                self.assertIn(credit, text)

    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        environment = patch.dict(
            os.environ, {"DEMO_GEO_URL": "http://127.0.0.1:49181"}, clear=True
        )
        environment.start()
        self.addCleanup(environment.stop)

    def test_paths_and_server_stay_in_the_demo_directory(self):
        config = BUILDER["demo_config"](self.root / "nested/../demo")
        root = self.root / "demo"
        paths = [
            config["baseDir"],
            config["configDir"],
            config["cacheDir"],
            config["sources"][0]["dir"],
            config["sources"][0]["index"],
            config["storage"]["dir"],
            config["database"]["file"],
            config["events"]["file"],
            config["logger"][1]["file"],
        ]
        for path in paths:
            self.assertTrue(Path(path).is_absolute())
            self.assertTrue(Path(path).is_relative_to(root))
        self.assertTrue(config["sources"][0]["downloadable"])
        self.assertEqual(config["configPrefix"], "")
        self.assertEqual(
            config["server"],
            {
                "host": "127.0.0.1",
                "port": 49189,
                "importSources": False,
                "watchSources": False,
            },
        )

    def test_services_and_port_accept_operator_values(self):
        with patch.dict(
            os.environ,
            DEMO_PORT="49200",
            DEMO_INFERENCE_URL="http://127.0.0.1:49201/inference/",
            DEMO_GEO_URL="https://geo.example.test/service/",
        ):
            config = BUILDER["demo_config"](self.root)
        self.assertEqual(config["server"]["port"], 49200)
        self.assertEqual(
            config["extractor"],
            {
                "apiServer": {"url": "http://127.0.0.1:49201/inference/embeddings"},
                "geoReverse": {"url": "https://geo.example.test/service"},
                "stream": {"concurrent": 1},
            },
        )
        self.assertEqual(
            config["pluginManager"]["plugins"],
            [{"url": "http://127.0.0.1:49201/inference/vision"}],
        )
        default = BUILDER["demo_config"](self.root)
        self.assertEqual(
            default["extractor"]["apiServer"]["url"],
            "http://127.0.0.1:49180/embeddings",
        )
        self.assertEqual(
            default["pluginManager"]["plugins"],
            [{"url": "http://127.0.0.1:49180/vision"}],
        )

    def test_missing_geo_invalid_urls_and_ports_fail(self):
        for name, values in [
            ("DEMO_GEO_URL", ["", "geo.example.test", "file:///tmp/geo"]),
            (
                "DEMO_INFERENCE_URL",
                [
                    "",
                    "http://",
                    "http://user:secret@host",
                    "http://host?q=1",
                    "http://host/#fragment",
                    "http://host:70000",
                    "http://a b",
                ],
            ),
            ("DEMO_PORT", ["", "invalid", "0", "65536", "-1"]),
        ]:
            for value in values:
                with (
                    self.subTest(name=name, value=value),
                    patch.dict(os.environ, {name: value}),
                    self.assertRaises(ValueError),
                ):
                    BUILDER["demo_config"](self.root)
        with (
            patch.dict(os.environ, {}, clear=True),
            self.assertRaisesRegex(ValueError, "DEMO_GEO_URL"),
        ):
            BUILDER["demo_config"](self.root)

    def test_rerun_preserves_config_and_refuses_operator_edits(self):
        config = BUILDER["demo_config"](self.root)
        path = BUILDER["write_config"](self.root, config)
        before = (path.read_bytes(), path.stat().st_mtime_ns)
        BUILDER["write_config"](self.root, config)
        self.assertEqual(before, (path.read_bytes(), path.stat().st_mtime_ns))
        config["server"]["port"] = 49200
        path.write_text(json.dumps(config))
        edited = path.read_bytes()
        with self.assertRaisesRegex(ValueError, "Configuration differs"):
            BUILDER["write_config"](self.root, BUILDER["demo_config"](self.root))
        self.assertEqual(path.read_bytes(), edited)


class MediaTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temp.cleanup)
        cls.root = Path(cls.temp.name)
        cls.cache = cls.root / "cache"
        cls.cache.mkdir()
        cls.photos = cls.root / "demo/photos"
        cls.manifest = copy.deepcopy(TEMPLATE)
        cls.manifest["sources"] = []
        cls.manifest["placements"] = []
        for name, width, height in [
            ("image", 1920, 1280),
            ("panorama", 8520, 4020),
        ]:
            subprocess.run(
                [
                    "vips",
                    "black",
                    str(cls.cache / f"{name}.jpg"),
                    str(width),
                    str(height),
                    "--bands",
                    "3",
                ],
                check=True,
            )
        subprocess.run(
            [
                "ffmpeg",
                "-v",
                "error",
                "-nostdin",
                "-f",
                "lavfi",
                "-i",
                "color=c=blue:s=1280x720:r=10:d=6",
                "-an",
                "-c:v",
                "libvpx-vp9",
                "-threads",
                "1",
                str(cls.cache / "video.webm"),
            ],
            check=True,
        )
        subprocess.run(
            [
                "exiftool",
                "-overwrite_original",
                "-Make=Demo Camera",
                "-Model=Demo Model",
                "-GPSDateStamp=1999:01:01",
                "-GPSTimeStamp=01:02:03",
                "-SubSecTimeOriginal=123",
                str(cls.cache / "image.jpg"),
            ],
            check=True,
            stdout=subprocess.DEVNULL,
        )
        for name, extension in [
            ("image", "jpg"),
            ("panorama", "jpg"),
            ("video", "webm"),
        ]:
            path = cls.cache / f"{name}.{extension}"
            cls.manifest["sources"].append(
                {
                    **TEMPLATE["sources"][0],
                    "id": name,
                    "file": path.name,
                    "bytes": path.stat().st_size,
                    "sha256": DOWNLOADER["sha256"](path),
                }
            )
        selected = [
            "trips/beach/st-kilda.jpg",
            "trips/beach/st-kilda-near.jpg",
            "trips/beach/st-kilda-bright.jpg",
            "family/beach/st-kilda-copy.jpg",
            "Undated/no-exif.jpg",
            "Undated/scan.jpg",
            "2023/Formats/coast.heic",
            "2021/Mountains/panorama.jpg",
            "2023/Video/waves-h264.mp4",
            "2023/Video/waves-vp9.webm",
        ]
        for name in selected:
            row = copy.deepcopy(
                next(
                    row for row in TEMPLATE["placements"] if row["destination"] == name
                )
            )
            row["source"] = "image"
            if "panorama" in name:
                row["source"] = "panorama"
            if "/Video/" in name:
                row["source"] = "video"
            cls.manifest["placements"].append(row)
        cls.path = cls.root / "input.json"
        cls.path.write_text(json.dumps(cls.manifest))
        cls.receipt = BUILDER["build_demo"](
            cls.path, cls.root / "demo", cls.cache, True
        )

    def metadata(self, name):
        data = subprocess.check_output(
            ["exiftool", "-j", "-n", "-s", str(self.photos / name)], text=True
        )
        return json.loads(data)[0]

    def test_transformed_images_keep_upright_orientation(self):
        for name in [
            "trips/beach/st-kilda-near.jpg",
            "trips/beach/st-kilda-bright.jpg",
            "2023/Formats/coast.heic",
        ]:
            with self.subTest(name=name):
                self.assertEqual(self.metadata(name)["Orientation"], 1)

    def test_dates_gps_camera_tags_and_metadata_removal(self):
        tags = self.metadata("trips/beach/st-kilda.jpg")
        self.assertEqual(tags["DateTimeOriginal"], "2023:06:15 12:00:00")
        self.assertEqual(tags["CreateDate"], "2023:06:15 12:00:00")
        self.assertAlmostEqual(tags["GPSLatitude"], -37.864)
        self.assertAlmostEqual(tags["GPSLongitude"], 144.974)
        self.assertEqual(tags["Make"], "Demo Camera")
        self.assertEqual(tags["Model"], "Demo Model")
        self.assertNotIn("GPSDateStamp", tags)
        self.assertNotIn("SubSecTimeOriginal", tags)
        self.assertEqual(tags["Subject"], ["beach", "holiday"])
        for name in ["Undated/no-exif.jpg", "Undated/scan.jpg"]:
            tags = self.metadata(name)
            self.assertNotIn("DateTimeOriginal", tags)
            self.assertNotIn("CreateDate", tags)
            self.assertNotIn("GPSLatitude", tags)
            self.assertNotIn("Make", tags)
        self.assertEqual(self.metadata("Undated/scan.jpg")["Subject"], "archive")
        self.assertNotIn("Subject", self.metadata("Undated/no-exif.jpg"))

    def test_formats_dimensions_duration_and_duplicate_bytes(self):
        tags = self.metadata("2021/Mountains/panorama.jpg")
        self.assertEqual((tags["ImageWidth"], tags["ImageHeight"]), (8520, 4020))
        subprocess.run(
            ["vips", "avg", str(self.photos / "2023/Formats/coast.heic")],
            check=True,
            stdout=subprocess.DEVNULL,
        )
        for codec, extension in [("h264", "mp4"), ("vp9", "webm")]:
            name = f"2023/Video/waves-{codec}.{extension}"
            probe = json.loads(
                subprocess.check_output(
                    [
                        "ffprobe",
                        "-v",
                        "error",
                        "-show_streams",
                        "-show_format",
                        "-of",
                        "json",
                        str(self.photos / name),
                    ],
                    text=True,
                )
            )
            stream = probe["streams"][0]
            self.assertEqual(stream["codec_name"], codec)
            self.assertLessEqual(stream["width"], 1280)
            self.assertLessEqual(stream["height"], 720)
            self.assertAlmostEqual(float(probe["format"]["duration"]), 5, places=1)
            tags = self.metadata(name)
            self.assertIn("2023", tags["DateTimeOriginal"])
            self.assertIn("video", tags["Subject"])
            self.assertTrue(tags["ImageDescription"])
        original = (self.photos / "trips/beach/st-kilda.jpg").read_bytes()
        self.assertEqual(
            original,
            (self.photos / "family/beach/st-kilda-copy.jpg").read_bytes(),
        )
        for name in ["near", "bright"]:
            self.assertNotEqual(
                original,
                (self.photos / f"trips/beach/st-kilda-{name}.jpg").read_bytes(),
            )

    def test_offline_repeat_and_changed_or_untracked_refusal(self):
        before = {
            path: path.stat().st_mtime_ns
            for path in self.photos.rglob("*")
            if path.is_file()
        }
        BUILDER["build_demo"](self.path, self.root / "demo", self.cache, True)
        self.assertEqual(before, {path: path.stat().st_mtime_ns for path in before})
        unexpected = self.photos / "unexpected.jpg"
        unexpected.write_bytes(b"unexpected")
        with self.assertRaisesRegex(ValueError, "Untracked output"):
            BUILDER["build_demo"](self.path, self.root / "demo", self.cache, True)
        unexpected.unlink()
        changed = self.photos / "trips/beach/st-kilda.jpg"
        original = changed.read_bytes()
        changed.write_bytes(b"changed")
        with self.assertRaisesRegex(ValueError, "Output changed"):
            BUILDER["build_demo"](self.path, self.root / "demo", self.cache, True)
        changed.write_bytes(original)

    def test_budget_failure_removes_only_the_incomplete_output(self):
        root = self.root / "budget"
        namespace = BUILDER["build_demo"].__globals__
        with (
            patch.dict(namespace, OUTPUT_LIMIT=1),
            self.assertRaisesRegex(ValueError, "Output budget exceeded"),
        ):
            BUILDER["build_demo"](self.path, root, self.cache, True)
        self.assertFalse((root / "manifest.json").exists())
        self.assertFalse(any(path.is_file() for path in (root / "photos").rglob("*")))
        result = BUILDER["build_demo"](self.path, root, self.cache, True)
        self.assertEqual(len(result["outputs"]), 10)

    def test_failed_run_keeps_verified_progress_without_completion(self):
        root = self.root / "partial"
        namespace = BUILDER["build_demo"].__globals__
        build_photo = namespace["build_photo"]

        def fail_second(path, source, placement, photos):
            if placement["destination"].endswith("-near.jpg"):
                path.write_bytes(b"incomplete transformation")
                raise ValueError("Injected build failure")
            build_photo(path, source, placement, photos)

        with (
            patch.dict(namespace, build_photo=fail_second),
            self.assertRaisesRegex(ValueError, "Injected build failure"),
        ):
            BUILDER["build_demo"](self.path, root, self.cache, True)
        self.assertFalse((root / "manifest.json").exists())
        receipt = json.loads((root / ".progress.json").read_text())
        self.assertEqual(len(receipt["outputs"]), 1)
        self.assertFalse((root / "photos/trips/beach/st-kilda-near.jpg").exists())
        original = root / "photos/trips/beach/st-kilda.jpg"
        before = original.stat().st_mtime_ns
        result = BUILDER["build_demo"](self.path, root, self.cache, True)
        self.assertEqual(len(result["outputs"]), 10)
        self.assertEqual(original.stat().st_mtime_ns, before)
        self.assertTrue((root / "manifest.json").exists())
        self.assertFalse((root / ".progress.json").exists())


if __name__ == "__main__":
    unittest.main()
