#!/usr/bin/env python3
"""The client's WDB runtime caches, parsed.

The 71427 client writes `<install>/Cache/WDB/<locale>/*.wdb` itself — the
receive-side capture needs no unpack (recon t_13f91124; the format notes
live in the skill `wow-data-mining` ->
`references/wdb-runtime-caches.md`). The container contract is stable:
a 24-byte header (reversed signature, client build, reversed locale,
max record size, record version, cache version) then length-prefixed
`(id u32, len u32, payload[len])` records to end-of-file or an `(0, 0)`
terminator, little-endian throughout.

This parser walks records **by the framing alone** — no field knowledge —
then decodes the payloads it knows: questcache record version 12,
creaturecache 4, gameobjectcache 4. The record layouts are ported from
the pinned polestar clone (`wow-sync/clones/polestar/rust/crates/
forge-gamedata/src/wdb.rs`, pinned in `vendor/MANIFEST.json`), which
carries the same record versions for the same era; polestar is the cited
prior art, not imported code. 71427's exact layout is UNCONFIRMED until
the first real flush is decoded and cross-checked against the oracle
world DB (t_dd6d2d18) — the decode-validation gate, a separate change.
Until then every decode is stamped as provisional by this docstring and
the gate refuses any record version other than the ones named above.

Determinism: no clock, no random, no set iteration; the same bytes give
byte-identical JSON. Every structural fault is refused BY NAME (see
`Refused.code`) — a planted defect that dies quietly is the bug this file
exists to prevent.

Exit codes: 0 clean; 1 refused (the first refusal is named on stderr and
the full JSON, with per-record refusal entries, still goes to stdout so
the operator sees everything that was readable).

Usage:
  wdb_parse.py FILE... [--expect-build N] [--kind quest|creature|...]
                 [--out PATH]
"""
import argparse
import json
import struct
import sys
from pathlib import Path

# The build the oracle pin tracks (docs/data-precedence.md, the oracle pin).
DEFAULT_BUILD = 71427

# kind -> (canonical signature, on-disk signature (reversed), file name,
# record version the decoder knows or None). Magic bytes and record
# versions from the pinned polestar wdb.rs; file names from the recon.
KINDS = {
    "quest": ("WQST", b"TSQW", "questcache.wdb", 12),
    "creature": ("WMOB", b"BOMW", "creaturecache.wdb", 4),
    "gameobject": ("WGOB", b"BOGW", "gameobjectcache.wdb", 4),
    "npc": ("WNPC", b"CPNW", "npccache.wdb", None),
    "pagetext": ("WPTX", b"XTPW", "pagetextcache.wdb", None),
    "petition": ("WPTN", b"NTPW", "petitioncache.wdb", None),
}
BY_DISK_MAGIC = {disk: k for k, (_, disk, _, _) in KINDS.items()}

HEADER_SIZE = 24


class Refused(Exception):
    """A named refusal: `.code` is the stable name, `.detail` the evidence."""

    def __init__(self, code, detail):
        super().__init__(f"{code}: {detail}")
        self.code = code
        self.detail = detail


class RecordRefused(Refused):
    """A payload decode refusal; carried per record, never silent."""


def f32_str(raw):
    """The shortest decimal that round-trips to the same f32 bytes."""
    value = struct.unpack("<f", raw)[0]
    if value != value or value in (float("inf"), float("-inf")):
        return repr(value)  # NaN/inf never round-trip through a decimal
    for precision in range(1, 10):
        candidate = f"{value:.{precision}g}"
        if struct.pack("<f", float(candidate)) == raw:
            return candidate
    return repr(value)


class Reader:
    """A little-endian byte reader with an MSB-first bit reader over the
    same bytes (the server's WriteBits order). Byte reads leave the bit
    state alone; `flush()` drops the rest of a partly read byte."""

    def __init__(self, data, what):
        self.data = data
        self.pos = 0
        self._bits_left = 0
        self._cur = 0
        self.what = what  # "quest record 1234" — names every refusal

    def _take(self, n):
        end = self.pos + n
        if end > len(self.data):
            raise RecordRefused(
                "overruns-record",
                f"{self.what}: {n} bytes at {self.pos} overrun the record "
                f"({len(self.data)} bytes)")
        chunk = self.data[self.pos:end]
        self.pos = end
        return chunk

    def remaining(self):
        return len(self.data) - self.pos

    def u8(self):
        return self._take(1)[0]

    def i8(self):
        return struct.unpack("<b", self._take(1))[0]

    def u32(self):
        return struct.unpack("<I", self._take(4))[0]

    def i32(self):
        return struct.unpack("<i", self._take(4))[0]

    def i64(self):
        return struct.unpack("<q", self._take(8))[0]

    def f32_raw(self):
        return self._take(4)

    def count(self, what):
        value = self.i32()
        if value < 0:
            raise RecordRefused(
                "negative-count", f"{self.what}: {what} is {value}")
        return value

    def bits(self, n):
        value = 0
        for _ in range(n):
            if self._bits_left == 0:
                self._cur = self.u8()
                self._bits_left = 8
            self._bits_left -= 1
            value = (value << 1) | ((self._cur >> self._bits_left) & 1)
        return value

    def flush(self):
        self._bits_left = 0

    def raw(self, n):
        return self._take(n)

    def text(self, n):
        return self._take(n).decode("utf-8", "replace")

    def cstr(self):
        rest = self.data[self.pos:]
        end = rest.find(b"\x00")
        if end < 0:
            raise RecordRefused(
                "unterminated-string",
                f"{self.what}: no NUL after byte {self.pos}")
        value = rest[:end].decode("utf-8", "replace")
        self.pos += end + 1
        return value

    def finish(self):
        if self.remaining():
            raise RecordRefused(
                "leftover-bytes",
                f"{self.what}: {self.remaining()} bytes left over after "
                f"{self.pos} of {len(self.data)}")


# ---------------------------------------------------------------------------
# The container: header + framed records.
# ---------------------------------------------------------------------------

def parse_header(data):
    """The 24-byte header as a dict; refuses by name on every fault."""
    if len(data) < HEADER_SIZE:
        raise Refused(
            "short-header",
            f"{len(data)} bytes, shorter than the {HEADER_SIZE}-byte header")
    magic, build, raw_locale, max_record, record_version, cache_version = \
        struct.unpack_from("<4sI4sIII", data, 0)
    kind = BY_DISK_MAGIC.get(magic)
    if kind is None:
        raise Refused(
            "bad-signature",
            f"magic {magic!r} matches none of "
            f"{sorted(disk.decode('ascii') for disk in BY_DISK_MAGIC)}")
    return {
        "signature": KINDS[kind][0],
        "disk_magic": magic.decode("ascii"),
        "kind": kind,
        "file_name": KINDS[kind][2],
        "build": build,
        "locale": raw_locale[::-1].decode("ascii", "replace"),
        "max_record_size": max_record,
        "record_version": record_version,
        "cache_version": cache_version,
    }


def walk_records(data):
    """The framed records as (id, payload-bytes) in file order, by the
    length prefix alone. Refuses by name: a record header or payload that
    overruns the file, a zero-length record that is not the `(0, 0)`
    terminator, and bytes after the terminator."""
    offset = HEADER_SIZE
    records = []
    while offset < len(data):
        if offset + 8 > len(data):
            raise Refused(
                "record-header-overruns",
                f"record header at {offset} overruns the file "
                f"({len(data)} bytes)")
        record_id, length = struct.unpack_from("<II", data, offset)
        offset += 8
        if record_id == 0 and length == 0:
            if offset != len(data):
                raise Refused(
                    "trailing-bytes",
                    f"{len(data) - offset} bytes after the (0, 0) "
                    f"terminator at {offset - 8}")
            return records
        if length == 0:
            raise Refused(
                "zero-length-record",
                f"record {record_id} at {offset - 8} has length 0 mid-file "
                "(only the (0, 0) terminator may be zero-length)")
        end = offset + length
        if end > len(data):
            raise Refused(
                "record-overruns-file",
                f"record {record_id} at {offset - 8} claims {length} bytes "
                f"but only {len(data) - offset} remain")
        records.append((record_id, data[offset:end]))
        offset = end
    return records


# ---------------------------------------------------------------------------
# Payload decoders (provisional until the oracle cross-check; see the
# module docstring). Each decodes its record exactly: an overrun or bytes
# left over is a named refusal, never a silent truncation.
# ---------------------------------------------------------------------------

QUEST_TEXT_BITS = (9, 12, 12, 9, 10, 8, 10, 8, 11)
QUEST_TEXT_NAMES = (
    "LogTitle", "LogDescription", "QuestDescription", "AreaDescription",
    "PortraitGiverText", "PortraitGiverName", "PortraitTurnInText",
    "PortraitTurnInName", "QuestCompletionLog")
GAMEOBJECT_DATA = 35


def _bounded(what, n, each, reader):
    if n * each > reader.remaining():
        raise RecordRefused(
            "count-overruns-record",
            f"{reader.what}: {what} {n} entries of {each} bytes overrun "
            f"the record at {reader.pos}")
    return n


def decode_quest(payload, what):
    r = Reader(payload, what)
    fields = {}
    for name in (
            "QuestID", "QuestType", "QuestLevel", "ScalingFactionGroup",
            "MinLevel", "QuestPackageID", "QuestSortID", "QuestInfoID",
            "SuggestedGroupNum", "RewardNextQuest", "RewardXPDifficulty"):
        fields[name] = r.i32()
    fields["RewardXPMultiplier"] = f32_str(r.f32_raw())
    fields["RewardMoney"] = r.i32()
    fields["RewardMoneyDifficulty"] = r.i32()
    fields["RewardMoneyMultiplier"] = f32_str(r.f32_raw())
    fields["RewardBonusMoney"] = r.i32()
    fields["NumRewardDisplaySpell"] = _bounded("NumRewardDisplaySpell", r.count(
        "NumRewardDisplaySpell"), 12, r)
    fields["RewardSpell"] = r.i32()
    fields["RewardHonor"] = r.i32()
    fields["RewardKillHonor"] = f32_str(r.f32_raw())
    fields["RewardArtifactXPDifficulty"] = r.i32()
    fields["Unk21"] = r.i32()
    fields["RewardArtifactXPMultiplier"] = f32_str(r.f32_raw())
    fields["RewardArtifactCategoryID"] = r.i32()
    fields["StartItem"] = r.i32()
    fields["Flags"] = r.i32()
    fields["FlagsEx"] = r.i32()
    fields["FlagsEx2"] = r.i32()
    fields["FlagsEx3"] = r.i32()
    fields["RewardItems"] = [[r.i32() for _ in range(4)] for _ in range(4)]
    fields["RewardChoiceItems"] = [[r.i32() for _ in range(3)]
                                   for _ in range(6)]
    fields["POIContinent"] = r.i32()
    fields["POIx"] = f32_str(r.f32_raw())
    fields["POIy"] = f32_str(r.f32_raw())
    fields["POIPriority"] = r.i32()
    fields["RewardTitle"] = r.i32()
    fields["RewardArenaPoints"] = r.i32()
    fields["RewardSkillLineID"] = r.i32()
    fields["RewardNumSkillUps"] = r.i32()
    fields["PortraitGiver"] = r.i32()
    fields["PortraitGiverMount"] = r.i32()
    fields["PortraitTurnIn"] = r.i32()
    fields["Unk74"] = r.i32()
    fields["RewardFactions"] = [[r.i32() for _ in range(4)]
                                for _ in range(5)]
    fields["RewardFactionFlags"] = r.i32()
    fields["RewardCurrencies"] = [[r.i32() for _ in range(2)]
                                  for _ in range(4)]
    fields["AcceptedSoundKitID"] = r.i32()
    fields["CompleteSoundKitID"] = r.i32()
    fields["AreaGroupID"] = r.i32()
    fields["TimeAllowed"] = r.i32()
    fields["Unk108"] = r.i32()
    num_objectives = _bounded("NumObjectives", r.count("NumObjectives"),
                              43, r)
    fields["AllowableRaces"] = r.i64()
    num_treasure = _bounded("NumTreasurePickers", r.count(
        "NumTreasurePickers"), 4, r)
    fields["Expansion"] = r.i32()
    fields["Unk114"] = [r.i32() for _ in range(8)]
    fields["RewardDisplaySpells"] = [[r.i32() for _ in range(3)]
                                     for _ in range(
        fields["NumRewardDisplaySpell"])]
    objectives = []
    for _ in range(num_objectives):
        obj = {
            "ID": r.i32(),
            "Type": r.i32(),
            "StorageIndex": r.i8(),
            "ObjectID": r.i32(),
            "Amount": r.i32(),
            "Flags": r.u32(),
            "Flags2": r.u32(),
            "U25": r.i32(),
            "U29": r.i32(),
            "U33": r.i32(),
            "U37": r.i32(),
        }
        desc_len = r.bits(8)
        obj["Bit"] = r.bits(1)
        r.flush()
        obj["Description"] = r.text(desc_len)
        objectives.append(obj)
    fields["Objectives"] = objectives
    fields["TreasurePickers"] = [r.i32() for _ in range(num_treasure)]
    lens = [r.bits(width) for width in QUEST_TEXT_BITS]
    fields["ReadyForTranslation"] = r.bits(1)
    r.flush()
    for name, length in zip(QUEST_TEXT_NAMES, lens):
        fields[name] = r.text(length)
    r.finish()
    return fields


def decode_creature(payload, what):
    r = Reader(payload, what)
    title_len = r.bits(11)
    title_alt_len = r.bits(11)
    cursor_len = r.bits(6)
    fields = {"Leader": r.bits(1)}
    name_lens = [(r.bits(11), r.bits(11)) for _ in range(4)]
    r.flush()
    names, names_alt = [], []
    for has, has_alt in name_lens:
        names.append(r.cstr() if has else "")
        names_alt.append(r.cstr() if has_alt else "")
    fields["Name"] = names
    fields["NameAlt"] = names_alt
    fields["Flags"] = [r.u32(), r.u32()]
    fields["Unk8"] = r.u32()
    fields["CreatureType"] = r.u8()
    fields["CreatureFamily"] = r.i32()
    fields["Classification"] = r.i32()
    fields["Unk21"] = r.i32()
    fields["Unk25"] = r.u8()
    num_displays = _bounded("NumDisplays", r.count("NumDisplays"), 12, r)
    fields["TotalProbability"] = f32_str(r.f32_raw())
    displays = []
    for _ in range(num_displays):
        displays.append([
            r.i32(),
            f32_str(r.f32_raw()),
            f32_str(r.f32_raw()),
        ])
    fields["Displays"] = displays
    fields["HpMulti"] = f32_str(r.f32_raw())
    fields["EnergyMulti"] = f32_str(r.f32_raw())
    num_items = r.count("NumQuestItems")
    num_currencies = r.count("NumQuestCurrencies")
    _bounded("quest items + currencies", num_items + num_currencies, 4, r)
    fields["MovementInfoID"] = r.i32()
    fields["HealthScalingExpansion"] = r.i32()
    fields["RequiredExpansion"] = r.i32()
    fields["VignetteID"] = r.i32()
    fields["Class"] = r.i32()
    fields["CreatureDifficultyID"] = r.i32()
    fields["WidgetSetID"] = r.i32()
    fields["WidgetSetUnitConditionID"] = r.i32()
    fields["Title"] = r.cstr() if title_len else ""
    fields["TitleAlt"] = r.cstr() if title_alt_len else ""
    fields["CursorName"] = r.cstr() if cursor_len else ""
    fields["QuestItems"] = [r.i32() for _ in range(num_items)]
    fields["QuestCurrencies"] = [r.i32() for _ in range(num_currencies)]
    r.finish()
    return fields


def decode_gameobject(payload, what):
    r = Reader(payload, what)
    fields = {
        "Type": r.u32(),
        "DisplayID": r.u32(),
        "Name": [r.cstr() for _ in range(4)],
        "IconName": r.cstr(),
        "CastBarCaption": r.cstr(),
        "UnkString": r.cstr(),
    }
    fields["Data"] = [r.i32() for _ in range(GAMEOBJECT_DATA)]
    fields["Size"] = f32_str(r.f32_raw())
    num_items = r.u8()
    _bounded("QuestItems", num_items, 4, r)
    fields["QuestItems"] = [r.i32() for _ in range(num_items)]
    fields["ContentTuningID"] = r.i32()
    fields["Unk"] = r.i32()
    r.finish()
    return fields


DECODERS = {
    "quest": decode_quest,
    "creature": decode_creature,
    "gameobject": decode_gameobject,
}


def parse_file(data, expect_build=DEFAULT_BUILD, expect_kind=None):
    """Parse one cache file into the output document (header + records
    with decoded payloads or per-record refusal entries). Raises Refused
    for header/framing faults; payload faults become per-record entries
    and set the document's `refusals` count."""
    header = parse_header(data)
    if header["build"] != expect_build:
        raise Refused(
            "build-mismatch",
            f"header says build {header['build']}, expected {expect_build}")
    if expect_kind and header["kind"] != expect_kind:
        raise Refused(
            "kind-mismatch",
            f"file is a {header['kind']} cache, expected {expect_kind}")
    decoder = DECODERS.get(header["kind"])
    known_version = KINDS[header["kind"]][3]
    if decoder is not None and header["record_version"] != known_version:
        raise Refused(
            "record-version",
            f"{header['file_name']}: record version "
            f"{header['record_version']}, the decoder knows version "
            f"{known_version} only")
    if decoder is None:
        raise Refused(
            "format-not-decoded",
            f"{header['file_name']}: no payload decoder for this kind yet")
    doc = {"header": header, "records": [], "refused_records": 0}
    for record_id, payload in walk_records(data):
        what = f"{header['file_name']} record {record_id}"
        entry = {"id": record_id}
        try:
            entry[header["kind"]] = decoder(payload, what)
        except RecordRefused as refused_exc:
            entry["refused"] = {"code": refused_exc.code,
                                "detail": refused_exc.detail}
            doc["refused_records"] += 1
        doc["records"].append(entry)
    return doc


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("files", nargs="+", help="*.wdb files to parse")
    ap.add_argument("--expect-build", type=int, default=DEFAULT_BUILD,
                    help="the client build the cache must carry "
                         f"(default {DEFAULT_BUILD})")
    ap.add_argument("--kind", choices=sorted(KINDS),
                    help="refuse a file that is not this kind")
    ap.add_argument("--out", help="write the JSON documents here instead "
                                  "of stdout (one file per input, "
                                  "<stem>.json beside --out's directory "
                                  "layout)")
    args = ap.parse_args(argv)

    docs = []
    refused = False
    for name in args.files:
        data = Path(name).read_bytes()
        try:
            doc = parse_file(data, args.expect_build, args.kind)
        except Refused as refused_exc:
            print(f"wdb_parse: refused {refused_exc.code}: "
                  f"{name}: {refused_exc.detail}", file=sys.stderr)
            doc = {"file": Path(name).name,
                   "refused": {"code": refused_exc.code,
                               "detail": refused_exc.detail}}
            refused = True
        doc["file"] = doc.get("file") or Path(name).name
        record_refusals = doc.get("refused_records") or 0
        if record_refusals:
            first = next(r for r in doc.get("records", [])
                         if "refused" in r)
            print(f"wdb_parse: refused {first['refused']['code']}: {name}: "
                  f"record {first['id']}: "
                  f"{first['refused']['detail']}", file=sys.stderr)
            refused = True
        docs.append(doc)
    text = "".join(json.dumps(doc, ensure_ascii=False,
                              separators=(",", ":")) + "\n" for doc in docs)
    if args.out:
        Path(args.out).write_text(text, encoding="utf-8")
    else:
        sys.stdout.write(text)
    if refused:
        print("wdb_parse: refused (see stderr)", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
