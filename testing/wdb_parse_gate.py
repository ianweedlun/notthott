#!/usr/bin/env python3
"""The WDB parser gate.

`data/importer/scripts/wdb_parse.py` walks the client's Cache/WDB runtime
caches by the length-prefix framing alone and decodes the quest/creature/
gameobject payloads (record versions 12/4/4, ported from the pinned
polestar clone). This gate holds two claims:

1. Every planted structural fault dies BY NAME — truncated record,
   zero-length marker mid-file, wrong signature, build mismatch, record
   version mismatch, payload leftover bytes, record header overrun, bytes
   after the (0, 0) terminator. A parse that survives a corrupt file is
   the silent-corruption bug this gate exists to refuse.
2. The decoders round-trip known bytes: plants are built from encoders
   that mirror the decoders' field order, and the decoded output must
   carry exactly the planted values (quest LogTitle/LogDescription/
   QuestDescription/objectives, creature Name0-3/Title/display data,
   gameobject names + data words). The encoder mirrors the decoder, so a
   shared misunderstanding cancels — the real validation is the oracle
   cross-check of the first actual flush (t_dd6d2d18, the decode-
   validation change; this gate is the parser-scope half).

Determinism: the same bytes parse byte-identically twice; no clock, no
random. Everything is hermetic — every file is built in a throwaway dir.

Usage:
  wdb_parse_gate.py

The gate is fully hermetic, so the plain run IS the self-test: the same
command CI runs is the one a person runs. Exits 0 green; non-zero names
the first failing case on stderr.
"""
import json
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "data/importer/scripts"))
import wdb_parse  # noqa: E402

PARSER = ROOT / "data/importer/scripts/wdb_parse.py"
BUILD = 71427
LOCALE = "enUS"

failures = []
passed = 0
CASES = []


def case(name):
    """Register a case; a raised/falsely-failed case turns the gate red
    by name."""
    def wrap(fn):
        CASES.append((name, fn))
        return fn
    return wrap


# ---------------------------------------------------------------------------
# Encoders mirroring the decoders (the plants' source of bytes).
# ---------------------------------------------------------------------------

class BitWriter:
    """MSB-first bit writer over packed LE scalar writes, mirroring
    wdb_parse.Reader."""

    def __init__(self):
        self.chunks = bytearray()
        self.cur = 0
        self.nbits = 0

    def bits(self, n, value):
        for shift in range(n - 1, -1, -1):
            self.cur = (self.cur << 1) | ((value >> shift) & 1)
            self.nbits += 1
            if self.nbits == 8:
                self.chunks.append(self.cur)
                self.cur = 0
                self.nbits = 0

    def flush(self):
        if self.nbits:
            self.chunks.append(self.cur << (8 - self.nbits))
            self.cur = 0
            self.nbits = 0

    def pack(self, fmt, *values):
        self.flush()
        self.chunks += struct.pack(fmt, *values)

    def cstr(self, text):
        self.pack("<")
        self.chunks += text.encode("utf-8") + b"\x00"

    def raw(self, data):
        self.flush()
        self.chunks += data

    def out(self):
        self.flush()
        return bytes(self.chunks)


def f32(value):
    return struct.pack("<f", value)


def header(disk_magic, build=BUILD, record_version=12, cache_version=99):
    return struct.pack("<4sI4sIII", disk_magic, build,
                       LOCALE.encode("ascii")[::-1], 4096, record_version,
                       cache_version)


def quest_record(q):
    """Quest payload bytes in decode_quest's exact field order."""
    w = BitWriter()
    w.pack("<11i", q["QuestID"], q["QuestType"], q["QuestLevel"],
           q["ScalingFactionGroup"], q["MinLevel"], q["QuestPackageID"],
           q["QuestSortID"], q["QuestInfoID"], q["SuggestedGroupNum"],
           q["RewardNextQuest"], q["RewardXPDifficulty"])
    w.raw(f32(q["RewardXPMultiplier"]))
    w.pack("<2i", q["RewardMoney"], q["RewardMoneyDifficulty"])
    w.raw(f32(q["RewardMoneyMultiplier"]))
    w.pack("<i", q["RewardBonusMoney"])
    w.pack("<i", len(q["RewardDisplaySpells"]))
    w.pack("<2i", q["RewardSpell"], q["RewardHonor"])
    w.raw(f32(q["RewardKillHonor"]))
    w.pack("<i", q["RewardArtifactXPDifficulty"])
    w.pack("<i", q["Unk21"])
    w.raw(f32(q["RewardArtifactXPMultiplier"]))
    w.pack("<i", q["RewardArtifactCategoryID"])
    w.pack("<i", q["StartItem"])
    w.pack("<4i", q["Flags"], q["FlagsEx"], q["FlagsEx2"], q["FlagsEx3"])
    for row in q["RewardItems"]:
        w.pack("<4i", *row)
    for row in q["RewardChoiceItems"]:
        w.pack("<3i", *row)
    w.pack("<i", q["POIContinent"])
    w.raw(f32(q["POIx"]))
    w.raw(f32(q["POIy"]))
    w.pack("<i", q["POIPriority"])
    w.pack("<4i", q["RewardTitle"], q["RewardArenaPoints"],
           q["RewardSkillLineID"], q["RewardNumSkillUps"])
    w.pack("<3i", q["PortraitGiver"], q["PortraitGiverMount"],
           q["PortraitTurnIn"])
    w.pack("<i", q["Unk74"])
    for row in q["RewardFactions"]:
        w.pack("<4i", *row)
    w.pack("<i", q["RewardFactionFlags"])
    for row in q["RewardCurrencies"]:
        w.pack("<2i", *row)
    w.pack("<5i", q["AcceptedSoundKitID"], q["CompleteSoundKitID"],
           q["AreaGroupID"], q["TimeAllowed"], q["Unk108"])
    w.pack("<i", len(q["Objectives"]))
    w.pack("<q", q["AllowableRaces"])
    w.pack("<i", len(q["TreasurePickers"]))
    w.pack("<i", q["Expansion"])
    w.pack("<8i", *q["Unk114"])
    for spell in q["RewardDisplaySpells"]:
        w.pack("<3i", *spell)
    for obj in q["Objectives"]:
        w.pack("<2i", obj["ID"], obj["Type"])
        w.pack("<b", obj["StorageIndex"])
        w.pack("<2i", obj["ObjectID"], obj["Amount"])
        w.pack("<2I", obj["Flags"], obj["Flags2"])
        w.pack("<2i", obj["U25"], obj["U29"])
        w.pack("<2i", obj["U33"], obj["U37"])
        desc = obj["Description"].encode("utf-8")
        w.bits(8, len(desc))
        w.bits(1, obj["Bit"])
        w.flush()
        w.raw(desc)
    for picker in q["TreasurePickers"]:
        w.pack("<i", picker)
    for text, width in zip(q["Texts"], wdb_parse.QUEST_TEXT_BITS):
        raw = text.encode("utf-8")
        assert len(raw) < (1 << width), f"text too long for {width} bits"
        w.bits(width, len(raw))
    w.bits(1, q["ReadyForTranslation"])
    w.flush()
    for text in q["Texts"]:
        w.raw(text.encode("utf-8"))
    return w.out()


def quest_plant(**over):
    """A known quest record; every field the golden case asserts is set
    explicitly, everything else is deterministic zeros/defaults."""
    q = {
        "QuestID": 1234, "QuestType": 2, "QuestLevel": 41,
        "ScalingFactionGroup": 0, "MinLevel": 38, "QuestPackageID": 0,
        "QuestSortID": -12, "QuestInfoID": 0, "SuggestedGroupNum": 3,
        "RewardNextQuest": 1301, "RewardXPDifficulty": 4,
        "RewardXPMultiplier": 1.5, "RewardMoney": 2300,
        "RewardMoneyDifficulty": 0, "RewardMoneyMultiplier": 1.0,
        "RewardBonusMoney": 0, "RewardDisplaySpells": [], "RewardSpell": 0,
        "RewardHonor": 10, "RewardKillHonor": 0.0,
        "RewardArtifactXPDifficulty": 0, "Unk21": 0,
        "RewardArtifactXPMultiplier": 0.0, "RewardArtifactCategoryID": 0,
        "StartItem": 71427, "Flags": 0x100, "FlagsEx": 0, "FlagsEx2": 0,
        "FlagsEx3": 0,
        "RewardItems": [[0] * 4, [0] * 4, [0] * 4, [0] * 4],
        "RewardChoiceItems": [[0] * 3 for _ in range(6)],
        "POIContinent": 0, "POIx": 0.0, "POIy": 0.0, "POIPriority": 0,
        "RewardTitle": 0, "RewardArenaPoints": 0, "RewardSkillLineID": 0,
        "RewardNumSkillUps": 0, "PortraitGiver": 0,
        "PortraitGiverMount": 0, "PortraitTurnIn": 0, "Unk74": 0,
        "RewardFactions": [[0] * 4 for _ in range(5)],
        "RewardFactionFlags": 0,
        "RewardCurrencies": [[0] * 2 for _ in range(4)],
        "AcceptedSoundKitID": 736, "CompleteSoundKitID": 735,
        "AreaGroupID": 0, "TimeAllowed": 0, "Unk108": 0,
        "Objectives": [], "TreasurePickers": [], "AllowableRaces": -1,
        "Expansion": 0, "Unk114": [0] * 8, "ReadyForTranslation": 1,
        "Texts": ["", "", "", "", "", "", "", "", ""],
    }
    q.update(over)
    return q


QUEST_GOLDEN = quest_plant(
    Objectives=[
        {"ID": 55601, "Type": 0, "StorageIndex": 0, "ObjectID": 3286,
         "Amount": 8, "Flags": 0, "Flags2": 0, "U25": 0, "U29": 0,
         "U33": 0, "U37": 0, "Bit": 0,
         "Description": "Sear's Whisker"},
        {"ID": 55602, "Type": 1, "StorageIndex": 1, "ObjectID": 71427,
         "Amount": 1, "Flags": 1, "Flags2": 2, "U25": 3, "U29": 4,
         "U33": 5, "U37": 6, "Bit": 1,
         "Description": "A rune etched at build 71427"},
    ],
    Texts=["Assault on the Stardust Spire",
           "The whiskers must come off. All of them.",
           "Sear, hungriest of the spire cats, guards the crest.",
           "The Stardust Spire", "", "", "", "", "Sear falls."],
)
QUEST_GOLDEN_FILE = (header(b"TSQW")
                     + struct.pack("<II", 1234, len(quest_record(
                         QUEST_GOLDEN)))
                     + quest_record(QUEST_GOLDEN)
                     + struct.pack("<II", 1301, len(quest_record(
                         quest_plant(QuestID=1301))))
                     + quest_record(quest_plant(QuestID=1301))
                     + b"\x00" * 8)


def creature_record(c):
    w = BitWriter()
    w.bits(11, len(c["Title"].encode("utf-8")))
    w.bits(11, len(c["TitleAlt"].encode("utf-8")))
    w.bits(6, len(c["CursorName"].encode("utf-8")))
    w.bits(1, c["Leader"])
    for name, alt in zip(c["Name"], c["NameAlt"]):
        w.bits(11, len(name.encode("utf-8")))
        w.bits(11, len(alt.encode("utf-8")))
    w.flush()
    for name, alt in zip(c["Name"], c["NameAlt"]):
        if name:
            w.cstr(name)
        if alt:
            w.cstr(alt)
    w.pack("<2I", *c["Flags"])
    w.pack("<I", c["Unk8"])
    w.pack("<B", c["CreatureType"])
    w.pack("<2i", c["CreatureFamily"], c["Classification"])
    w.pack("<i", c["Unk21"])
    w.pack("<B", c["Unk25"])
    w.pack("<i", len(c["Displays"]))
    w.raw(f32(c["TotalProbability"]))
    for display_id, scale, probability in c["Displays"]:
        w.pack("<i", display_id)
        w.raw(f32(scale) + f32(probability))
    w.raw(f32(c["HpMulti"]) + f32(c["EnergyMulti"]))
    w.pack("<i", len(c["QuestItems"]))
    w.pack("<i", len(c["QuestCurrencies"]))
    w.pack("<4i", c["MovementInfoID"], c["HealthScalingExpansion"],
           c["RequiredExpansion"], c["VignetteID"])
    w.pack("<4i", c["Class"], c["CreatureDifficultyID"], c["WidgetSetID"],
           c["WidgetSetUnitConditionID"])
    if c["Title"]:
        w.cstr(c["Title"])
    if c["TitleAlt"]:
        w.cstr(c["TitleAlt"])
    if c["CursorName"]:
        w.cstr(c["CursorName"])
    for item in c["QuestItems"]:
        w.pack("<i", item)
    for currency in c["QuestCurrencies"]:
        w.pack("<i", currency)
    return w.out()


CREATURE_GOLDEN = {
    "Leader": 1,
    "Name": ["Sear", "Sear", "", ""],
    "NameAlt": ["", "Sear Prime", "", ""],
    "Flags": [0x8, 0x10], "Unk8": 0, "CreatureType": 6,
    "CreatureFamily": 8, "Classification": 1, "Unk21": 0, "Unk25": 0,
    "TotalProbability": 1.0,
    "Displays": [[21135, 1.25, 0.5], [21136, 0.9, 0.5]],
    "HpMulti": 1.1, "EnergyMulti": 1.0,
    "QuestItems": [71427, 71428], "QuestCurrencies": [],
    "MovementInfoID": 0, "HealthScalingExpansion": 0,
    "RequiredExpansion": 0, "VignetteID": 4096, "Class": 0,
    "CreatureDifficultyID": 12, "WidgetSetID": 0,
    "WidgetSetUnitConditionID": 0,
    "Title": "<Spire Cat>", "TitleAlt": "<Prime Spire Cat>",
    "CursorName": "attack",
}
CREATURE_FILE = (header(b"BOMW", record_version=4)
                 + struct.pack("<II", 3286, len(creature_record(
                     CREATURE_GOLDEN)))
                 + creature_record(CREATURE_GOLDEN))


def gameobject_record(g):
    w = BitWriter()
    w.pack("<2I", g["Type"], g["DisplayID"])
    for name in g["Name"]:
        w.cstr(name)
    w.cstr(g["IconName"])
    w.cstr(g["CastBarCaption"])
    w.cstr(g["UnkString"])
    for value in g["Data"]:
        w.pack("<i", value)
    w.raw(f32(g["Size"]))
    w.pack("<B", len(g["QuestItems"]))
    for item in g["QuestItems"]:
        w.pack("<i", item)
    w.pack("<2i", g["ContentTuningID"], g["Unk"])
    return w.out()


GAMEOBJECT_GOLDEN = {
    "Type": 3, "DisplayID": 211,
    "Name": ["Stardust Chest", "", "", ""],
    "IconName": "chest", "CastBarCaption": "Opening", "UnkString": "",
    "Data": list(range(35)), "Size": 1.5,
    "QuestItems": [71427], "ContentTuningID": -1, "Unk": 0,
}
GAMEOBJECT_FILE = (header(b"BOGW", record_version=4)
                   + struct.pack("<II", 4096, len(gameobject_record(
                       GAMEOBJECT_GOLDEN)))
                   + gameobject_record(GAMEOBJECT_GOLDEN))


def write_plant(root, name, data):
    path = root / name
    path.write_bytes(data)
    return path


def run_parse(*paths, extra=()):
    return subprocess.run(
        [sys.executable, str(PARSER), *[str(p) for p in paths], *extra],
        capture_output=True, text=True)


def expect_refusal(name, data, code, build=None, kind=None):
    """A planted file dies by name: exit 1, stderr names the code, the
    stdout document names the same code."""
    extra = []
    if build is not None:
        extra += ["--expect-build", str(build)]
    if kind is not None:
        extra += ["--kind", kind]
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "plant.wdb", data)
        proc = run_parse(path, extra=extra)
        assert proc.returncode == 1, (
            f"{name}: rc={proc.returncode}, want 1; "
            f"stderr={proc.stderr.strip()[:200]!r}")
        assert proc.stderr.startswith(f"wdb_parse: refused {code}"), (
            f"{name}: stderr does not name {code}: "
            f"{proc.stderr.strip()[:200]!r}")
        doc = json.loads(proc.stdout)
        assert doc["refused"]["code"] == code, (
            f"{name}: stdout document names {doc['refused']['code']}, "
            f"want {code}")


# ---------------------------------------------------------------------------
# The cases.
# ---------------------------------------------------------------------------

@case("quest golden: planted fields survive the decode")
def quest_golden():
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "questcache.wdb", QUEST_GOLDEN_FILE)
        proc = run_parse(path)
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        doc = json.loads(proc.stdout)
        assert doc["header"]["signature"] == "WQST"
        assert doc["header"]["kind"] == "quest"
        assert doc["header"]["locale"] == LOCALE
        assert doc["header"]["build"] == BUILD
        assert doc["refused_records"] == 0
        first = doc["records"][0]["quest"]
        assert first["QuestID"] == 1234
        assert first["LogTitle"] == "Assault on the Stardust Spire"
        assert first["LogDescription"] == \
            "The whiskers must come off. All of them."
        assert first["QuestDescription"] == \
            "Sear, hungriest of the spire cats, guards the crest."
        assert first["AreaDescription"] == "The Stardust Spire"
        assert first["QuestCompletionLog"] == "Sear falls."
        assert first["ReadyForTranslation"] == 1
        assert first["SuggestedGroupNum"] == 3
        assert first["RewardXPMultiplier"] == "1.5"
        assert first["RewardMoney"] == 2300
        assert first["StartItem"] == 71427
        assert first["AllowableRaces"] == -1
        objectives = first["Objectives"]
        assert len(objectives) == 2
        assert objectives[0]["ObjectID"] == 3286
        assert objectives[0]["Amount"] == 8
        assert objectives[0]["Description"] == "Sear's Whisker"
        assert objectives[1]["ObjectID"] == 71427
        assert objectives[1]["Bit"] == 1
        assert objectives[1]["U37"] == 6
        second = doc["records"][1]["quest"]
        assert second["QuestID"] == 1301
        assert second["LogTitle"] == ""


@case("creature golden: names, title and display data survive")
def creature_golden():
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "creaturecache.wdb", CREATURE_FILE)
        proc = run_parse(path)
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        doc = json.loads(proc.stdout)
        assert doc["header"]["signature"] == "WMOB"
        record = doc["records"][0]["creature"]
        assert record["Name"] == ["Sear", "Sear", "", ""]
        assert record["NameAlt"] == ["", "Sear Prime", "", ""]
        assert record["Title"] == "<Spire Cat>"
        assert record["TitleAlt"] == "<Prime Spire Cat>"
        assert record["CursorName"] == "attack"
        assert record["Leader"] == 1
        assert record["CreatureType"] == 6
        assert record["CreatureFamily"] == 8
        assert record["Classification"] == 1
        assert record["Displays"] == [
            [21135, "1.25", "0.5"], [21136, "0.9", "0.5"]]
        assert record["HpMulti"] == "1.1"
        assert record["QuestItems"] == [71427, 71428]
        assert record["QuestCurrencies"] == []


@case("gameobject golden: names and the 35 data words survive")
def gameobject_golden():
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "gameobjectcache.wdb",
                           GAMEOBJECT_FILE)
        proc = run_parse(path)
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        doc = json.loads(proc.stdout)
        assert doc["header"]["signature"] == "WGOB"
        record = doc["records"][0]["gameobject"]
        assert record["Name"] == ["Stardust Chest", "", "", ""]
        assert record["Type"] == 3
        assert record["DisplayID"] == 211
        assert record["IconName"] == "chest"
        assert record["Data"] == list(range(35))
        assert record["Size"] == "1.5"
        assert record["QuestItems"] == [71427]
        assert record["ContentTuningID"] == -1


@case("plant: a truncated record dies as record-overruns-file")
def plant_truncated():
    # Cut into the second record's payload (drop the 8-byte terminator
    # and 5 payload bytes): the length prefix claims 500, fewer remain.
    body = QUEST_GOLDEN_FILE[:-13]
    expect_refusal("truncated", body, "record-overruns-file")


@case("plant: a zero-length marker mid-file dies as zero-length-record")
def plant_zero_length():
    body = (header(b"TSQW")
            + struct.pack("<II", 77, 0)  # len 0 with a non-zero id
            + struct.pack("<II", 1234, len(quest_record(QUEST_GOLDEN)))
            + quest_record(QUEST_GOLDEN))
    expect_refusal("zero-length", body, "zero-length-record")


@case("plant: an unknown signature dies as bad-signature")
def plant_signature():
    body = header(b"XXXX") + struct.pack("<II", 1, 0) + b"\x00" * 8
    expect_refusal("signature", body, "bad-signature")


@case("plant: build 71428 dies as build-mismatch against expect 71427")
def plant_build():
    body = header(b"TSQW", build=71428)
    expect_refusal("build", body, "build-mismatch", build=71427)
    # The same file parses when the expectation matches it: a header-only
    # cache (no records yet) walks zero records and exits clean.
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "questcache.wdb", body)
        proc = run_parse(path, extra=["--expect-build", "71428"])
        assert proc.returncode == 0, f"rc={proc.returncode}: {proc.stderr}"
        doc = json.loads(proc.stdout)
        assert doc["records"] == []


@case("plant: quest record version 11 dies as record-version")
def plant_version():
    body = (header(b"TSQW", record_version=11)
            + struct.pack("<II", 1234, 4) + b"\x00" * 4)
    expect_refusal("version", body, "record-version")


@case("plant: leftover payload bytes are named per record, exit 1")
def plant_leftover():
    body = (header(b"TSQW")
            + struct.pack("<II", 1234,
                          len(quest_record(QUEST_GOLDEN)) + 3)
            + quest_record(QUEST_GOLDEN) + b"\xde\xad\xbe")
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "questcache.wdb", body)
        proc = run_parse(path)
        assert proc.returncode == 1, f"rc={proc.returncode}"
        assert "refused leftover-bytes" in proc.stderr, proc.stderr[:200]
        doc = json.loads(proc.stdout)
        entry = doc["records"][0]
        assert entry["refused"]["code"] == "leftover-bytes"
        assert doc["refused_records"] == 1
        assert "quest" not in entry  # a refused payload is never decoded


@case("plant: a record header overrunning the file dies as "
      "record-header-overruns")
def plant_header_overrun():
    body = (header(b"TSQW")
            + struct.pack("<II", 1234, len(quest_record(QUEST_GOLDEN)))
            + quest_record(QUEST_GOLDEN)
            + b"\xd2\x04")  # 4-byte header claim, 2 bytes present
    expect_refusal("header-overrun", body, "record-header-overruns")


@case("plant: bytes after the (0, 0) terminator die as trailing-bytes")
def plant_trailing():
    body = header(b"TSQW") + b"\x00" * 8 + b"junk"
    expect_refusal("trailing", body, "trailing-bytes")


@case("plant: an npccache dies as format-not-decoded (no decoder yet)")
def plant_npccache():
    body = header(b"CPNW", record_version=4) + b"\x00" * 8
    expect_refusal("npccache", body, "format-not-decoded")


@case("plant: --kind refuses a mismatched cache by name")
def plant_kind_mismatch():
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "creaturecache.wdb", CREATURE_FILE)
        proc = run_parse(path, extra=["--kind", "quest"])
        assert proc.returncode == 1
        assert "refused kind-mismatch" in proc.stderr, proc.stderr[:200]


@case("determinism: the same bytes parse byte-identically twice")
def determinism():
    with tempfile.TemporaryDirectory() as tmp:
        path = write_plant(Path(tmp), "questcache.wdb", QUEST_GOLDEN_FILE)
        first = run_parse(path)
        second = run_parse(path)
        assert first.stdout == second.stdout
        assert first.returncode == second.returncode == 0


@case("f32 formatting: the shortest decimal that round-trips")
def f32_format():
    raw = f32(0.1)
    assert wdb_parse.f32_str(raw) == "0.1"
    assert struct.pack("<f", float(wdb_parse.f32_str(raw))) == raw
    assert wdb_parse.f32_str(f32(1.5)) == "1.5"
    assert wdb_parse.f32_str(f32(2.375)) == "2.375"


def run_all():
    global passed
    for name, fn in CASES:
        try:
            fn()
        except AssertionError as exc:
            failures.append(f"{name}: {exc}")
        except Exception as exc:  # noqa: BLE001 — name every crash too
            failures.append(f"{name}: crashed {type(exc).__name__}: {exc}")
        else:
            passed += 1


def main():
    run_all()
    if failures:
        for failure in failures:
            print(f"wdb_parse_gate: FAIL {failure}", file=sys.stderr)
        sys.exit(1)
    print(f"wdb_parse_gate: green ({passed} cases, all plants died by "
          "name)")


if __name__ == "__main__":
    main()
