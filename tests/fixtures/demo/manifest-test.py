# pyright: basic
import datetime
import json
import unittest
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit

MANIFEST = Path("tests/fixtures/demo/manifest.json")
LICENSES = {
    "CC BY 2.0": "/licenses/by/2.0",
    "CC BY 3.0": "/licenses/by/3.0",
    "CC BY 4.0": "/licenses/by/4.0",
    "CC BY-SA 3.0": "/licenses/by-sa/3.0",
    "CC BY-SA 4.0": "/licenses/by-sa/4.0",
    "CC BY-SA 2.5 ca": "/licenses/by-sa/2.5/ca/deed.en",
    "Public domain": "/publicdomain/mark/1.0/",
}


class ManifestTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.manifest = json.loads(MANIFEST.read_text())
        cls.sources = {row["id"]: row for row in cls.manifest["sources"]}
        cls.placements = {
            row["destination"]: row for row in cls.manifest["placements"]
        }

    def test_sources_have_frozen_credits_and_approved_licenses(self):
        self.assertEqual(self.manifest["schema"], 1)
        self.assertEqual(len(self.sources), 39)
        self.assertEqual(len(self.sources), len(self.manifest["sources"]))
        files = []
        for row in self.sources.values():
            with self.subTest(source=row["id"]):
                files.append(row["file"])
                self.assertTrue(row["title"].startswith("File:"))
                self.assertTrue(row["author"].strip())
                self.assertTrue(row["attribution_text"].strip())
                self.assertNotRegex(row["author"], r"<[^>]+>")
                source = urlsplit(row["source"])
                self.assertEqual(source.scheme, "https")
                self.assertEqual(source.netloc, "commons.wikimedia.org")
                self.assertTrue(source.path.startswith("/wiki/File:"))
                url = urlsplit(row["url"])
                self.assertEqual(url.scheme, "https")
                self.assertIn(
                    url.netloc, {"upload.wikimedia.org", "thumb.wikimedia.org"}
                )
                license_url = urlsplit(row["license_url"])
                self.assertEqual(license_url.scheme, "https")
                self.assertEqual(license_url.netloc, "creativecommons.org")
                self.assertIn(row["license"], LICENSES)
                self.assertTrue(
                    license_url.path.startswith(LICENSES[row["license"]])
                )
                attribution = row["attribution"]
                self.assertTrue(attribution["link_source"])
                self.assertTrue(attribution["link_license"])
                self.assertTrue(attribution["indicate_changes"])
                self.assertEqual(
                    attribution["credit_author"],
                    row["license"] != "Public domain",
                )
                self.assertEqual(
                    attribution["share_alike"],
                    "BY-SA" in row["license"],
                )
                datetime.datetime.fromisoformat(row["revision"])
                self.assertRegex(row["sha256"], r"^[0-9a-f]{64}$")
                self.assertGreater(row["bytes"], 0)
                self.assertGreater(row["width"], 0)
                self.assertGreater(row["height"], 0)
        self.assertEqual(len(files), len(set(files)))

    def test_paths_are_safe_unique_and_all_sources_are_used(self):
        self.assertEqual(len(self.placements), 52)
        self.assertEqual(len(self.placements), len(self.manifest["placements"]))
        paths = [row["file"] for row in self.sources.values()]
        paths.extend(self.placements)
        for value in paths:
            path = PurePosixPath(value)
            self.assertFalse(path.is_absolute())
            self.assertNotIn("..", path.parts)
            self.assertEqual(str(path), value)
            self.assertNotIn("\\", value)
            self.assertNotRegex(value, r"[\x00-\x1f\x7f]")
        used = set()
        for row in self.placements.values():
            used.add(row["source"])
            self.assertIn(row["source"], self.sources)
            self.assertTrue(row["modifications"])
            self.assertTrue(row["metadata"]["caption"])
            self.assertIsInstance(row["metadata"]["tags"], list)
            self.assertIn(row["status"], {"ready", "blocked"})
            if row["metadata"]["date"]:
                datetime.datetime.fromisoformat(row["metadata"]["date"])
            gps = row["metadata"]["gps"]
            if gps:
                self.assertLessEqual(abs(gps["latitude"]), 90)
                self.assertLessEqual(abs(gps["longitude"]), 180)
        self.assertEqual(used, set(self.sources))

    def test_source_sizes_fit_the_download_and_temporary_budgets(self):
        budgets = self.manifest["budgets"]
        self.assertEqual(
            budgets,
            {
                "source_bytes": 50_000_000,
                "output_bytes": 65_000_000,
                "temporary_bytes": 16_000_000,
            },
        )
        self.assertLessEqual(
            sum(row["bytes"] for row in self.sources.values()),
            budgets["source_bytes"],
        )
        for row in self.sources.values():
            self.assertLessEqual(row["bytes"], budgets["temporary_bytes"])
            if row["mime"].startswith("video/"):
                self.assertLessEqual(row["bytes"], 5_000_000)

    def test_folders_years_journey_and_distant_map_markers_are_real(self):
        beach = self.placements["trips/beach/st-kilda.jpg"]
        family = self.placements["family/beach/wenduine.jpg"]
        self.assertEqual(beach["metadata"]["date"][:4], "2023")
        self.assertEqual(family["metadata"]["date"][:4], "2023")
        journey = []
        for row in self.placements.values():
            if "journey/demo/Paris" in row["metadata"]["tags"]:
                journey.append(row)
        self.assertEqual(len(journey), 5)
        self.assertEqual(
            {row["metadata"]["date"][:4] for row in journey},
            {"2019", "2023"},
        )
        for row in journey:
            self.assertEqual(
                PurePosixPath(row["destination"]).parent.name, "Paris"
            )
            self.assertAlmostEqual(
                row["metadata"]["gps"]["latitude"], 48.86, places=1
            )
        self.assertLess(beach["metadata"]["gps"]["latitude"], -30)
        self.assertGreater(family["metadata"]["gps"]["latitude"], 50)
        self.assertIn(
            "favorite",
            self.placements["2021/Food/pizza.jpg"]["metadata"]["tags"],
        )

    def test_duplicate_and_near_variants_share_a_source_and_keep_metadata(self):
        original = self.placements["trips/beach/st-kilda.jpg"]
        duplicate = self.placements["family/beach/st-kilda-copy.jpg"]
        self.assertEqual(
            duplicate["transform"],
            {"kind": "duplicate", "from": "trips/beach/st-kilda.jpg"},
        )
        self.assertEqual(duplicate["source"], original["source"])
        self.assertEqual(duplicate["metadata"], original["metadata"])
        for name, kind, second in [
            ("near", "crop", 1),
            ("bright", "exposure", 2),
        ]:
            row = self.placements[f"trips/beach/st-kilda-{name}.jpg"]
            self.assertEqual(row["source"], original["source"])
            self.assertEqual(row["transform"]["kind"], kind)
            self.assertEqual(
                row["metadata"]["gps"], original["metadata"]["gps"]
            )
            self.assertEqual(
                row["metadata"]["tags"], original["metadata"]["tags"]
            )
            date = datetime.datetime.fromisoformat(row["metadata"]["date"])
            self.assertEqual(date.second, second)

    def test_face_crops_fit_the_joint_source_and_preserve_people_membership(
        self,
    ):
        joint = self.placements["People/together.jpg"]
        self.assertEqual(
            set(joint["metadata"]["tags"]), {"person/Demo A", "person/Demo B"}
        )
        source = self.sources[joint["source"]]
        for name, tag in [
            ("person-a", "person/Demo A"),
            ("person-a-bright", "person/Demo A"),
            ("person-b", "person/Demo B"),
        ]:
            row = self.placements[f"People/{name}.jpg"]
            self.assertEqual(row["source"], joint["source"])
            self.assertEqual(row["metadata"]["tags"], [tag])
            transform = row["transform"]
            self.assertEqual(transform["kind"], "crop")
            self.assertGreaterEqual(transform["left"], 0)
            self.assertGreaterEqual(transform["top"], 0)
            self.assertGreater(transform["width"], 500)
            self.assertGreater(transform["height"], 500)
            self.assertLessEqual(
                transform["left"] + transform["width"], source["width"]
            )
            self.assertLessEqual(
                transform["top"] + transform["height"], source["height"]
            )
        bright = self.placements["People/person-a-bright.jpg"]
        self.assertEqual(bright["transform"]["brightness"], 0.06)

    def test_formats_panorama_and_unusual_name_have_concrete_inputs(self):
        panorama = self.placements["2021/Mountains/panorama.jpg"]
        source = self.sources[panorama["source"]]
        self.assertEqual((source["width"], source["height"]), (8520, 4020))
        self.assertEqual(panorama["transform"]["kind"], "copy")
        heic = self.placements["2023/Formats/coast.heic"]
        self.assertEqual(heic["transform"], {"kind": "heic", "quality": 70})
        self.assertIn("2023/Names/café 東京 [1] #?.jpg", self.placements)
        stems = set()
        for codec, extension in [("h264", "mp4"), ("vp9", "webm")]:
            name = f"2023/Video/waves-{codec}.{extension}"
            row = self.placements[name]
            stems.add(PurePosixPath(name).stem)
            self.assertEqual(
                row["transform"],
                {
                    "kind": "video",
                    "codec": codec,
                    "seconds": 5,
                    "max_width": 1280,
                    "max_height": 720,
                },
            )
            self.assertEqual(self.sources[row["source"]]["mime"], "video/webm")
        self.assertEqual(len(stems), 2)

    def test_stripped_dates_stay_explicitly_blocked(self):
        blocked = []
        for row in self.placements.values():
            if row["transform"]["kind"] == "strip":
                blocked.append(row)
                self.assertEqual(row["status"], "blocked")
                self.assertIn("filesystem mtime", row["blocked_reason"])
                self.assertIsNone(row["metadata"]["date"])
                self.assertIsNone(row["metadata"]["gps"])
        self.assertEqual(len(blocked), 2)
        self.assertEqual(
            self.placements["Undated/no-exif.jpg"]["metadata"]["tags"], []
        )
        self.assertEqual(
            self.placements["Undated/scan.jpg"]["metadata"]["tags"],
            ["archive"],
        )
        self.assertEqual(
            self.manifest["blocked_features"][0]["feature"], "undated"
        )

    def test_semantic_cases_name_existing_photos(self):
        self.assertEqual(len(self.manifest["semantic_cases"]), 5)
        for case in self.manifest["semantic_cases"]:
            self.assertTrue(case["query"].strip())
            self.assertTrue(case["positives"])
            self.assertLessEqual(set(case["positives"]), set(self.placements))

    def test_people_cases_have_recurring_untagged_identities_and_strangers(
        self,
    ):
        cases = self.manifest["people_cases"]
        identities = cases["identities"]
        self.assertEqual(len(identities), 3)
        self.assertEqual(len(set(cases["together_identities"])), 2)
        self.assertLessEqual(set(cases["together_identities"]), set(identities))
        self.assertEqual(cases["together"], "People/together-2.jpg")
        self.assertEqual(
            cases["strangers"],
            ["People/stranger-1.jpg", "People/stranger-2.jpg"],
        )
        copy = self.placements[cases["close_copy"]]
        self.assertIn(
            self.placements["People/michael-collins/1.jpg"]["source"], copy["source"]
        )
        self.assertEqual(copy["metadata"]["tags"], [])
        paths = [cases["together"], *cases["strangers"]]
        for name, photos in identities.items():
            self.assertGreaterEqual(len(photos), 4)
            for n, path in enumerate(photos, 1):
                self.assertEqual(path, f"People/{name}/{n}.jpg")
            paths.extend(photos)
        self.assertEqual(len(paths), len(set(paths)))
        sources = []
        for path in paths:
            with self.subTest(path=path):
                row = self.placements[path]
                self.assertEqual(row["transform"], {"kind": "copy"})
                self.assertEqual(row["status"], "ready")
                self.assertEqual(row["metadata"]["tags"], [])
                self.assertIsNone(row["metadata"]["gps"])
                date = datetime.datetime.fromisoformat(row["metadata"]["date"])
                self.assertEqual(date.year, 2022)
                sources.append(row["source"])
                self.assertEqual(
                    self.sources[row["source"]]["license"], "Public domain"
                )
        self.assertEqual(len(sources), len(set(sources)))


if __name__ == "__main__":
    unittest.main()
