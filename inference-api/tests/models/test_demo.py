# pyright: basic
import gzip
import hashlib
import json
import math
import os
import urllib.error
import urllib.parse
import urllib.request
import uuid
from pathlib import Path

from conftest import verify_model

from config import (
    FACE_DETECTOR_REVISION,
    FACE_RECOGNIZER_MODEL,
    FACE_RECOGNIZER_REVISION,
    OBJECT_REVISION,
    SIGLIP_MODEL,
    SIGLIP_REVISION,
)


def get_json(path, **params):
    url = os.environ["DEMO_URL"] + path
    if params:
        url += "?" + urllib.parse.urlencode(params)
    with urllib.request.urlopen(url, timeout=60) as response:
        assert response.status == 200
        return json.load(response)


def search(query):
    return get_json("api/search.json", q=query, limit=1000)


def people_groups():
    sections = get_json("api/suggest.json", browse="people", limit=48)
    assert len(sections["sections"]) == sections["total"]
    groups = []
    for section in sections["sections"]:
        page = get_json(
            "api/suggest.json", browse="people", section=section["key"], limit=48
        )
        assert len(page["groups"]) == page["total"]
        groups.extend(page["groups"])
    return groups


def assert_vector(vector, dimensions, tolerance=0.002):
    assert len(vector) == dimensions
    assert all(math.isfinite(value) for value in vector)
    assert math.isclose(sum(value * value for value in vector), 1, abs_tol=tolerance)


def test_demo_import_models_queries_and_artifacts(settings):
    root = Path(os.environ["DEMO_DIR"])
    manifest = json.loads(Path("tests/fixtures/demo/manifest.json").read_text())
    placements = manifest["placements"]
    photos = root / "photos"
    ids = {
        item["destination"]: hashlib.sha1(
            (photos / item["destination"]).read_bytes()
        ).hexdigest()
        for item in placements
    }
    assert len(list(path for path in photos.rglob("*") if path.is_file())) == len(ids)
    catalog = json.loads(gzip.decompress((root / "database.db").read_bytes()))
    entries = {entry["id"]: entry for entry in catalog["data"]}
    assert set(entries) == set(ids.values())
    assert len(entries) == len(ids) - 1
    indexed = json.loads(gzip.decompress((root / "photos.idx").read_bytes()))
    assert {
        item["filename"]: item["sha1sum"] for item in indexed["data"] if item["isFile"]
    } == ids
    expected_models = [
        ("siglip", SIGLIP_REVISION, "model.safetensors"),
        ("objects", OBJECT_REVISION, "model.safetensors"),
        (
            "face-detector",
            FACE_DETECTOR_REVISION,
            "face_detection_yunet_2023mar.onnx",
        ),
        (
            "face-recognizer",
            FACE_RECOGNIZER_REVISION,
            "face_recognition_sface_2021dec.onnx",
        ),
    ]
    for directory, revision, filename in expected_models:
        verify_model(settings.model_dir / directory, revision, filename)
    identity = f"{SIGLIP_MODEL}@{SIGLIP_REVISION}"
    descriptor = f"{FACE_RECOGNIZER_MODEL}@{FACE_RECOGNIZER_REVISION}"
    supported = set()
    for app in "embeddings", "vision":
        url = os.environ["DEMO_INFERENCE_URL"] + f"/{app}/plugin.json"
        with urllib.request.urlopen(url, timeout=5) as response:
            declared = json.load(response)
        for capability in declared["capabilities"]:
            assert set(capability["mediaTypes"]) == {"image", "rawImage"}
            supported.update(capability["mediaTypes"])
    for entry in entries.values():
        if entry["type"] in supported:
            embedding = entry["semanticEmbedding"]
            assert embedding["model"] == "siglip"
            assert embedding["version"] == identity
            assert embedding["dimensions"] == 768
            assert_vector(embedding["data"], 768)
        for face in entry.get("faces", []):
            assert face["descriptorModel"] == descriptor
            assert_vector(face["descriptor"], 128)
        entry_id = entry["id"]
        directory = root / "storage" / entry_id[:2] / entry_id[2:4]
        artifacts = list(directory.glob(entry_id[4:] + "-image-preview-*.jpg"))
        assert artifacts, entry["files"]
        for artifact in artifacts:
            assert artifact.read_bytes().startswith(b"\xff\xd8\xff")
        if entry["type"] == "video":
            assert "semanticEmbedding" not in entry
            assert not entry["faces"] and not entry["objects"]
            transcode = directory / (entry_id[4:] + "-video-preview-720.mp4")
            assert transcode.stat().st_size > 1000
    for item in placements:
        entry = entries[ids[item["destination"]]]
        date = item["metadata"]["date"]
        if date:
            assert entry["date"][:10] == date[:10], item["destination"]
        else:
            assert item["status"] == "blocked"
            assert entry["date"], "Normal import retains the mtime fallback"
    assert {
        item["metadata"]["date"][:4] for item in placements if item["metadata"]["date"]
    } == {"2019", "2021", "2022", "2023"}
    assert len(entries[ids["trips/beach/st-kilda.jpg"]]["files"]) == 2
    assert {item["id"] for item in search("type:video")["items"]} == {
        ids["2023/Video/waves-h264.mp4"],
        ids["2023/Video/waves-vp9.webm"],
    }
    assert ids["2023/Formats/coast.heic"] in {
        item["id"] for item in search("type:rawImage")["items"]
    }
    assert ids["2021/Mountains/panorama.jpg"] in {
        item["id"] for item in search("width > 8000 ratio:panorama")["items"]
    }
    for folder, count in ("trips/beach", 3), ("family/beach", 2):
        expected = {ids[name] for name in ids if str(Path(name).parent) == folder}
        result = search(f'path:"{folder}"')
        assert result["total"] == count
        assert {item["id"] for item in result["items"]} == expected
        groups = get_json(
            "api/suggest.json", browse="albums", section="2023", limit=48
        )["groups"]
        group = next(group for group in groups if group["key"] == f"folder:{folder}")
        assert group["title"] == folder
        assert group["count"] == count
        assert group["query"] == f'(year:2023) (path:"{folder}")'
        assert {item["id"] for item in search(group["query"])["items"]} == expected
    beach = search('tag:"beach"')
    assert beach["total"] > 3
    assert ids["2023/Formats/coast.heic"] in {item["id"] for item in beach["items"]}
    group = next(group for group in groups if group["key"] == "tag:beach")
    assert group["kind"] == "tag" and group["title"] == "beach"
    assert group["query"] == '(year:2023) (tag:"beach")'
    expected = {
        ids[item["destination"]]
        for item in placements
        if "beach" in item["metadata"]["tags"]
    }
    assert group["count"] == len(expected)
    assert {item["id"] for item in search(group["query"])["items"]} == expected
    people = get_json("api/suggest.json", browse="people", section="2021")["groups"]
    for title in "Demo A", "Demo B":
        group = next(group for group in people if group["title"] == title)
        expected = {
            ids[item["destination"]]
            for item in placements
            if f"person/{title}" in item["metadata"]["tags"]
        }
        assert group["count"] == len(expected)
        assert {item["id"] for item in search(group["query"])["items"]} == expected
    journey = search('tag:"journey/demo/Paris"')
    expected = {
        ids[item["destination"]]
        for item in placements
        if "journey/demo/Paris" in item["metadata"]["tags"]
    }
    assert {item["id"] for item in journey["items"]} == expected
    assert {item["date"][:4] for item in journey["items"]} == {"2019", "2023"}
    places = get_json("api/suggest.json", browse="places")["sections"]
    assert places
    cities = {entry.get("city") for entry in entries.values() if entry.get("city")}
    assert cities == {"Paris", "Melbourne", "Wenduine"}
    for item in placements:
        gps = item["metadata"]["gps"]
        if gps:
            located = search(f"id:{ids[item['destination']]}")["items"][0]
            assert math.isclose(located["lat"], gps["latitude"], abs_tol=0.0001)
            assert math.isclose(located["lng"], gps["longitude"], abs_tol=0.0001)
    for name, label in (
        ("2019/Animals/dog-1.jpg", "dog"),
        ("2023/Animals/cat-2.jpg", "cat"),
        ("2023/Objects/car.jpg", "car"),
        ("2023/Objects/bird.jpg", "bird"),
    ):
        assert any(
            obj["class"] == label and obj["score"] >= 0.6
            for obj in entries[ids[name]]["objects"]
        ), name
        assert ids[name] in {item["id"] for item in search(f"object:{label}")["items"]}
    for case in manifest["semantic_cases"]:
        result = search(f'semantic:"{case["query"]}"')
        positives = {ids[name] for name in case["positives"]}
        ranked = [item["id"] for item in result["items"]]
        assert ranked[0] in positives, (case["query"], ranked[:5])
        assert positives <= set(ranked[:5]), (case["query"], ranked[:5])
    variants = [
        "trips/beach/st-kilda.jpg",
        "trips/beach/st-kilda-near.jpg",
        "trips/beach/st-kilda-bright.jpg",
    ]
    result = search(f"similar:{ids[variants[0]]} order by similar desc")
    assert {ids[name] for name in variants} <= {
        item["id"] for item in result["items"][:5]
    }
    result = search('path:"trips/beach" order by date asc')
    assert [item["id"] for item in result["items"]] == [ids[name] for name in variants]
    assert result["items"][0]["play"] == 4
    for before, current in zip(result["items"], result["items"][1:], strict=False):
        left = entries[before["id"]]["semanticEmbedding"]["data"]
        right = entries[current["id"]]["semanticEmbedding"]["data"]
        assert sum(a * b for a, b in zip(left, right, strict=False)) >= 0.9
        assert current["play"] == 1
    assert search(f"id:{ids['2021/Food/pizza.jpg']}")["items"][0]["play"] == 8
    faces = manifest["face_cases"]
    joint = entries[ids[faces["joint"]]]
    assert len(joint["faces"]) >= 2
    seed = faces["same_person"][0]
    assert len(entries[ids[seed]]["faces"]) == 1
    seed_id = ids[seed]
    artifact = (
        root / "storage" / seed_id[:2] / seed_id[2:4] / (seed_id[4:] + "-faces.json")
    )
    assert (
        json.loads(artifact.read_text())["data"][0]["alignedRect"]["score"]
        >= faces["minimum_score"]
    )
    result = search(f"face:{ids[seed]}.0")
    matched = {item["id"] for item in result["items"]}
    assert {ids[name] for name in faces["same_person"]} | {joint["id"]} <= matched
    assert ids[faces["other_person"]] not in matched
    for name in [faces["joint"], *faces["same_person"], faces["other_person"]]:
        assert search(f"id:{ids[name]}")["items"][0]["play"] == 6
    cases = manifest["people_cases"]
    identities = {slug: set(names) for slug, names in cases["identities"].items()}
    identities["michael-collins"].add(cases["close_copy"])
    paths = {entry_id: name for name, entry_id in ids.items()}
    cards = {slug: [] for slug in identities}
    for group in people_groups():
        if group["title"] != "Unnamed person":
            continue
        result = search(group["query"])
        assert group["count"] == result["total"] == len(result["items"])
        members = {paths[item["id"]] for item in result["items"]}
        portraits = members - {cases["together"]}
        owners = [slug for slug, names in identities.items() if portraits & names]
        if len(owners) != 1 or not portraits <= identities[owners[0]]:
            seed_id, index = group["key"].removeprefix("face:").split(".")
            seed_face = entries[seed_id]["faces"][int(index)]
            for name in sorted(members):
                for index, face in enumerate(entries[ids[name]]["faces"]):
                    if face["descriptorModel"] == seed_face["descriptorModel"]:
                        distance = math.dist(
                            seed_face["descriptor"], face["descriptor"]
                        )
                        print(
                            f"{group['key']} -> {name}.{index}: {distance:.6f}",
                            flush=True,
                        )
        assert len(owners) == 1, (group, sorted(members))
        slug = owners[0]
        assert portraits <= identities[slug], (slug, sorted(members))
        assert not members & set(cases["strangers"]), sorted(members)
        if cases["together"] in members:
            assert slug in cases["together_identities"], (slug, sorted(members))
        cards[slug].append((group, portraits))
    largest = {}
    for slug, matches in cards.items():
        if not matches:
            print(f"{slug}: no card", flush=True)
            continue
        largest[slug] = max(matches, key=lambda match: len(match[1]))
        print(
            f"{slug}: largest card covers {len(largest[slug][1])}/"
            f"{len(identities[slug])} portraits",
            flush=True,
        )
    # Four portraits decades apart do not always carry a card; a mixed card is worse.
    assert largest, "Missing automatic People identity"
    assert all(
        entries[ids[name]].get("faces")
        for names in identities.values()
        for name in names
    )
    named = max(largest, key=lambda slug: len(largest[slug][1]))
    group, portraits = largest[named]
    assert len(portraits) >= 2, (named, portraits)
    target, another = sorted(portraits)[:2]
    try:
        before = get_json("api/events.json")["data"]
    except urllib.error.HTTPError as error:
        if error.code != 404:
            raise
        before = []
    event = {
        "type": "userAction",
        "id": str(uuid.uuid4()),
        "targetIds": [ids[target]],
        "actions": [{"action": "addTag", "value": f"person/{named}"}],
    }
    request = urllib.request.Request(
        os.environ["DEMO_URL"] + "api/events",
        data=json.dumps(event).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(request, timeout=60) as response:
        assert response.status == 201
    groups = people_groups()
    named_cards = [card for card in groups if card["title"] == named]
    assert named_cards
    assert max(card["count"] for card in named_cards) >= group["count"]
    for card in groups:
        if card["title"] == "Unnamed person":
            members = {paths[item["id"]] for item in search(card["query"])["items"]}
            assert not members & identities[named], (card, sorted(members))
    assert f"person/{named}" in get_json(f"api/entry/{ids[another]}")["tags"]
    after = get_json("api/events.json")["data"]
    assert len(after) == len(before) + 1
    assert [item for item in after if item["id"] != event["id"]] == before
    assert next(item for item in after if item["id"] == event["id"]) == event
    (root / "expected.json").write_text(
        json.dumps({"ids": ids, "count": len(entries), "people": {"named": named}})
    )
