"""Private importer for the cjber addon annotation layers.

Reads five pinned generated tables from local clones of
``cjber/skillup-forever`` and ``cjber/tweaks-forever`` (outside the repo),
verifies each file's sha256 against ``docs/evidence/DEEP-SPIKE-CJBER-ADDON-DATA.md``
Appendix A, loads the Lua tables with LuaJIT (stdlib ``subprocess``; each
``Data/*.lua`` file is a plain ``local _, ns = ...`` chunk), validates the
rows against the pinned client export (``wowf-1.60.1.71542.sqlite``), and
writes a private SQLite annotation database outside the repo
(``/home/ian/notthott-data/annot-cjber-<date>.sqlite`` by default). No cjber
data files and no built sqlite are ever committed to git; see
``THIRD_PARTY-NOTICES.md`` for the attribution paragraph.

This is an *annotation* layer (``annot:cjber``), never an oracle and never a
replacement for the client export (tier 0) (spike §9): only the five layers
the spike verdicts say to consume are imported —

1. SkillUp ``Thresholds`` (2,524 recipe spell IDs),
2. SkillUp ``Trainer`` (fees / trainer sets / ranks / rank quests / levels /
   abilities — CMaNGOS classic-db server-derived facts, labelled as such),
3. Tweaks ``ClassSpells`` (1,202 spells / 222 trainer NPCs — spell IDs and
   skill lines client-verified, fees/levels CMaNGOS server-derived),
4. Tweaks ``ZoneLevels`` (42 rows: 2 Forever zones client-derived exact,
   40 Warcraft Wiki CC BY-SA 4.0 facts),
5. Tweaks ``DungeonEntrances`` (25 instance entrances / 25 pins / 22 maps;
   curated zone choice stored and labelled).

Everything else in the two repos (``Recipes``/``Vendor``/``Tools``/
``Sources``/``PetFamilies``/``RecipeScout*``/``ForeverQuests``/``Overlays``/
``CampBenefits``/``DungeonMapArt``) is excluded, as is Legacy/Explore in
this card (its path depends on the owner/ForeverDB decision, spike §11.1).

Provenance-first, per repo convention: every row carries ``source_name``,
``source_commit``, ``source_build``, ``retrieved_at``, ``derivation``,
``confidence`` and ``label``. Thresholds additionally keep ``orange_source``
(``client`` only where orange > 1 equals the client's real
``MinSkillLineRank``; ``placeholder`` where both are the placeholder 1;
``derived`` where orange > 1 is generator-derived; ``dropped`` where orange
is 1 while the client minimum is real) so derived-orange rows are never
presented as client facts. Gates (per-file sha256, row counts, and the
client validators) run before any write; a failure refuses the import and
leaves no output file under strict validation. The output is built in a
temp file beside the target and atomically replaced, so a re-run on the
same inputs (same ``retrieved_at``) produces the same logical database.

Stdlib only, plus ``luajit`` on PATH as the spike's smallest slice uses.
"""

from __future__ import annotations

import hashlib
import json
import os
import sqlite3
import subprocess
import tempfile
from datetime import date, datetime, timezone
from pathlib import Path
from typing import Any

LAYER = "annot:cjber"
SOURCE_BUILD = "1.60.1.71542"
SKILLUP_NAME = "cjber/skillup-forever"
TWEAKS_NAME = "cjber/tweaks-forever"
SKILLUP_COMMIT = "feecf5ed6a482a13654ef7246588465832d4ce9a"
TWEAKS_COMMIT = "109698d4c5ecee59986edc5d12827778ea29ffdb"
SKILLUP_CLASSICDB_COMMIT = "22b51464f1625f6ef6275771de1f5466c6f5d19e"
TWEAKS_CLASSICDB_COMMIT = "ec4f596146be6467ea93c57397858e329e2db852"
WIKI_ATTRIBUTION = (
    "Warcraft Wiki CC BY-SA 4.0 (facts only) — "
    "https://warcraft.wiki.gg/wiki/Zones_by_level_(original)"
)
CLIENT_ATTRIBUTION = "AreaTable.ExplorationLevel min/max over subzones, build 1.60.1.71542"

DEFAULT_SRC_DIR = "/home/ian/notthott-external/cjber"
DEFAULT_CLIENT_DB = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"
DEFAULT_DATA_DIR = "/home/ian/notthott-data"

# repo-relative Data file -> (source_name, source_commit, sha256) per spike
# Appendix A. Only the five consumed layers' files are listed.
FILE_PINS: dict[str, tuple[str, str, str]] = {
    "skillup-forever/Data/Thresholds.lua": (
        SKILLUP_NAME,
        SKILLUP_COMMIT,
        "dc230d431df67c52c93f2ab01da487c03db7dfb6a754e36d36d383233c0d21d4",
    ),
    "skillup-forever/Data/Trainer.lua": (
        SKILLUP_NAME,
        SKILLUP_COMMIT,
        "f358c3d8e6d93abdf037458516cf76e492d5911ea6fab42c5f190344d36d2cb0",
    ),
    "tweaks-forever/Data/ClassSpells.lua": (
        TWEAKS_NAME,
        TWEAKS_COMMIT,
        "470b039e1c97294b74c1ba5b478a80e48737968574aa3fe33ef52c36eb9ce9ec",
    ),
    "tweaks-forever/Data/ZoneLevels.lua": (
        TWEAKS_NAME,
        TWEAKS_COMMIT,
        "f34c748d1efe57c9c7082b923ba6d9b06ea2961f62fe4a7777272b4de46f5c95",
    ),
    "tweaks-forever/Data/DungeonEntrances.lua": (
        TWEAKS_NAME,
        TWEAKS_COMMIT,
        "382f53efe4fb6faf0b02303c9375f9d36d27ec434f80a3b6390562f1b052d76e",
    ),
}

# The 40 original-game UiMaps whose range is the Warcraft Wiki published
# range (Tweaks gen_zonelevels.py PUBLISHED); every other ZoneLevels row
# (2521 Zephras Isle, 2548 Riverglades) is client-derived exact.
WIKI_ZONE_IDS = frozenset(
    {
        1411, 1412, 1413, 1416, 1417, 1418, 1419, 1420, 1421, 1422, 1423,
        1424, 1425, 1426, 1427, 1428, 1429, 1430, 1431, 1432, 1433, 1434,
        1435, 1436, 1437, 1438, 1439, 1440, 1441, 1442, 1443, 1444, 1445,
        1446, 1447, 1448, 1449, 1450, 1451, 1452,
    }
)
FOREVER_ZONE_IDS = frozenset({2521, 2548})

EXPECTED_COUNTS: dict[str, int] = {
    "thresholds": 2524,
    "dungeon_entrances": 25,
    "zone_levels": 42,
    "zone_levels_wiki": 40,
    "zone_levels_client": 2,
    "trainer_fees": 439,
    "recipe_trainer_sets": 439,
    "trainer_sets": 51,
    "class_spells": 1202,
    "class_trainer_npcs": 222,
}

PROVENANCE_COLUMNS = (
    "source_name TEXT NOT NULL, source_commit TEXT NOT NULL, "
    "source_build TEXT NOT NULL, retrieved_at TEXT NOT NULL, "
    "derivation TEXT NOT NULL, confidence TEXT NOT NULL, label TEXT NOT NULL"
)
PROVENANCE_NAMES = (
    "source_name",
    "source_commit",
    "source_build",
    "retrieved_at",
    "derivation",
    "confidence",
    "label",
)


class CjberImportError(ValueError):
    """A pin, shape or validator gate failed; import refused."""


# ---------------------------------------------------------------- Lua loading

_LUA_DUMP = r"""
local path, out = arg[1], arg[2]
local ns = {}
local chunk, err = loadfile(path)
if not chunk then io.stderr:write(tostring(err) .. "\n"); os.exit(1) end
chunk(nil, ns)
local function enc(v)
  local t = type(v)
  if t == "number" then
    if v == math.floor(v) and math.abs(v) < 1e15 then return string.format("%d", v) end
    return tostring(v)
  elseif t == "string" then
    return string.format("%q", v)
  elseif t == "boolean" then
    return tostring(v)
  elseif t == "table" then
    local n, isarr = 0, true
    for k in pairs(v) do
      n = n + 1
      if type(k) ~= "number" or k ~= math.floor(k) or k < 1 then isarr = false end
    end
    if isarr and n > 0 then
      local mx = 0
      for k in pairs(v) do if k > mx then mx = k end end
      if mx == n then
        local parts = {}
        for i = 1, n do parts[#parts + 1] = enc(v[i]) end
        return "[" .. table.concat(parts, ",") .. "]"
      end
    end
    local keys = {}
    for k in pairs(v) do keys[#keys + 1] = k end
    table.sort(keys, function(a, b) return tostring(a) < tostring(b) end)
    local parts = {}
    for _, k in ipairs(keys) do
      parts[#parts + 1] = string.format("%q:%s", tostring(k), enc(v[k]))
    end
    return "{" .. table.concat(parts, ",") .. "}"
  end
  return "null"
end
local keys = {}
for k in pairs(ns) do keys[#keys + 1] = k end
table.sort(keys, function(a, b) return tostring(a) < tostring(b) end)
local fh = assert(io.open(out, "w"))
for _, k in ipairs(keys) do
  fh:write(string.format("%q:%s\n", k, enc(ns[k])))
end
fh:close()
"""


def load_lua_tables(path: str | Path, *, luajit: str = "luajit") -> dict[str, Any]:
    """Load one cjber ``Data/*.lua`` chunk and return its namespace tables."""
    path = Path(path)
    if not path.is_file():
        raise CjberImportError(f"cjber Data file missing: {path}")
    with tempfile.TemporaryDirectory(prefix="cjber-lua-") as tmp:
        script = Path(tmp) / "dump.lua"
        out = Path(tmp) / "out.jsonl"
        script.write_text(_LUA_DUMP, encoding="utf-8")
        try:
            proc = subprocess.run(
                [luajit, str(script), str(path), str(out)],
                capture_output=True,
                text=True,
                timeout=120,
            )
        except FileNotFoundError as exc:
            raise CjberImportError(f"luajit not found ({luajit!r}): {exc}") from exc
        if proc.returncode != 0:
            raise CjberImportError(
                f"luajit failed on {path}: {proc.stderr.strip() or proc.stdout.strip()}"
            )
        tables: dict[str, Any] = {}
        for line in out.read_text(encoding="utf-8").splitlines():
            if not line.strip():
                continue
            key, _, raw = line.partition(":")
            tables[json.loads(key)] = json.loads(raw)
        return tables


def _sha256_of(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _repo_root() -> Path:
    return Path(__file__).resolve().parents[2]


def _refuse_repo_write(out_path: Path) -> None:
    resolved = out_path.resolve()
    repo = _repo_root()
    if resolved == repo or repo in resolved.parents:
        raise CjberImportError(
            f"refusing to write the annot:cjber sqlite into the repo ({resolved}); "
            f"the private annotation DB lives outside the repo "
            f"(e.g. {DEFAULT_DATA_DIR}/annot-cjber-<date>.sqlite)"
        )
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise CjberImportError(
                f"refusing to write the annot:cjber sqlite into a git worktree "
                f"({resolved}); the private annotation DB lives outside the repo"
            )


def _quoted(name: str) -> str:
    return '"' + name.replace('"', '""') + '"'


def _json_text(value: Any) -> str:
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def _int_keyed(table: Any, what: str) -> dict[int, Any]:
    if not isinstance(table, dict):
        raise CjberImportError(f"malformed cjber table {what}: expected an object")
    out: dict[int, Any] = {}
    for key, value in table.items():
        try:
            out[int(key)] = value
        except (TypeError, ValueError) as exc:
            raise CjberImportError(
                f"malformed cjber table {what}: non-integer key {key!r}"
            ) from exc
    return out


# ------------------------------------------------------------------ layer rows


def _threshold_rows(thresholds: dict[int, Any]) -> list[dict[str, Any]]:
    rows = []
    for spell_id in sorted(thresholds):
        vals = thresholds[spell_id]
        if not isinstance(vals, list) or len(vals) != 4:
            raise CjberImportError(
                f"malformed Thresholds row for spell {spell_id}: {vals!r}"
            )
        orange, yellow, green, grey = (int(v) for v in vals)
        rows.append(
            {
                "spell_id": spell_id,
                "orange": orange,
                "yellow": yellow,
                "green": green,
                "grey": grey,
            }
        )
    return rows


def _class_spell_parts(raw: Any) -> tuple[int, int, int, int, list | None, list | None]:
    """(spell, level, fee_copper, skill_line, needs, races) from one row."""
    if isinstance(raw, list):
        if len(raw) != 4:
            raise CjberImportError(f"malformed ClassSpells row: {raw!r}")
        return int(raw[0]), int(raw[1]), int(raw[2]), int(raw[3]), None, None
    if isinstance(raw, dict):
        try:
            return (
                int(raw["1"]),
                int(raw["2"]),
                int(raw["3"]),
                int(raw["4"]),
                raw.get("needs"),
                raw.get("races"),
            )
        except KeyError as exc:
            raise CjberImportError(f"malformed ClassSpells row: {raw!r}") from exc
    raise CjberImportError(f"malformed ClassSpells row: {raw!r}")


def orange_source_for(orange: int, client_min: int | None) -> str:
    """Classify one Thresholds orange value against the client minimum.

    ``client`` only where orange > 1 equals a real client
    ``MinSkillLineRank``; ``placeholder`` where both are 1; ``dropped``
    where orange is 1 while the client minimum is real; else ``derived``
    (generator-derived from pattern requirement / shifted stale minimum).
    Without a client row the class is ``derived``/``placeholder`` by value.
    """
    if client_min is None:
        return "placeholder" if orange <= 1 else "derived"
    if orange > 1 and orange == client_min:
        return "client"
    if orange <= 1 and client_min <= 1:
        return "placeholder"
    if orange <= 1 and client_min > 1:
        return "dropped"
    return "derived"


# ------------------------------------------------------------- client helpers


def _client_maps(client: sqlite3.Connection) -> dict[str, Any]:
    """The slices of the client export the validators need."""
    sla: dict[int, list[tuple[int, int, int]]] = {}
    spell_lines: dict[int, set[int]] = {}
    for spell, line, low, high, mn in client.execute(
        "SELECT Spell, SkillLine, TrivialSkillLineRankLow, "
        "TrivialSkillLineRankHigh, MinSkillLineRank FROM SkillLineAbility"
    ):
        spell, line = int(spell), int(line)
        sla.setdefault(spell, []).append((int(low), int(high), int(mn)))
        spell_lines.setdefault(spell, set()).add(line)
    spell_names = {
        int(r[0]) for r in client.execute("SELECT ID FROM SpellName")
    }
    ui_maps = {int(r[0]) for r in client.execute("SELECT ID FROM UiMap")}
    maps = {
        int(r[0]): (int(r[1]), float(r[2]), float(r[3]))
        for r in client.execute("SELECT ID, CorpseMapID, Corpse_0, Corpse_1 FROM Map")
    }
    assignments: dict[tuple[int, int], list[dict[str, float]]] = {}
    for r in client.execute(
        "SELECT UiMapID, MapID, Region_0, Region_1, Region_3, Region_4, "
        "UiMin_0, UiMax_0, UiMin_1, UiMax_1 FROM UiMapAssignment"
    ):
        keys = ("r0", "r1", "r3", "r4", "u0", "u1", "v0", "v1")
        assignments.setdefault((int(r[0]), int(r[1])), []).append(
            dict(zip(keys, (float(x) for x in r[2:])))
        )
    areas: dict[int, tuple[int, int]] = {}
    children: dict[int, list[int]] = {}
    for area_id, parent, level in client.execute(
        "SELECT ID, ParentAreaID, ExplorationLevel FROM AreaTable"
    ):
        areas[int(area_id)] = (int(parent), int(level))
        children.setdefault(int(parent), []).append(int(area_id))
    map_areas: dict[int, set[int]] = {}
    for ui_map, area_id in client.execute(
        "SELECT UiMapID, AreaID FROM UiMapAssignment WHERE AreaID != 0"
    ):
        map_areas.setdefault(int(ui_map), set()).add(int(area_id))
    return {
        "sla": sla,
        "spell_lines": spell_lines,
        "spell_names": spell_names,
        "ui_maps": ui_maps,
        "maps": maps,
        "assignments": assignments,
        "areas": areas,
        "children": children,
        "map_areas": map_areas,
    }


def _project(assignment: dict[str, float], x: float, y: float) -> tuple[float, float] | None:
    """Tweaks ``project()``: a world point as a map position, rounded 3dp."""
    r0, r1, r3, r4 = assignment["r0"], assignment["r1"], assignment["r3"], assignment["r4"]
    if not (r0 <= x <= r3 and r1 <= y <= r4):
        return None
    u0, u1, v0, v1 = assignment["u0"], assignment["u1"], assignment["v0"], assignment["v1"]
    px = u0 + (r4 - y) / (r4 - r1) * (u1 - u0)
    py = v0 + (r3 - x) / (r3 - r0) * (v1 - v0)
    if not (0 <= px <= 1 and 0 <= py <= 1):
        return None
    return round(px, 3), round(py, 3)


def _exploration_range(ui_map: int, client_maps: dict[str, Any]) -> tuple[int, int] | None:
    areas: dict[int, tuple[int, int]] = client_maps["areas"]
    children: dict[int, list[int]] = client_maps["children"]
    stack = list(client_maps["map_areas"].get(ui_map, set()))
    levels: list[int] = []
    seen: set[int] = set()
    while stack:
        area = stack.pop()
        if area in seen:
            continue
        seen.add(area)
        if area not in areas:
            raise CjberImportError(f"UiMapAssignment names unknown area {area}")
        level = areas[area][1]
        if level > 0:
            levels.append(level)
        stack.extend(children.get(area, ()))
    return (min(levels), max(levels)) if levels else None


# ---------------------------------------------------------------- validators


def validate_layers(
    layers: dict[str, Any],
    client_maps: dict[str, Any] | None,
    *,
    expected_counts: dict[str, int] | None = None,
) -> dict[str, Any]:
    """Validate loaded layers; return a report (never raises on mismatch).

    ``layers`` is the parsed payload from ``_load_layers``. ``client_maps``
    comes from ``_client_maps`` (None skips the client checks). Mismatches
    are collected in ``failures`` so tests can exercise the failure path.
    """
    expected = dict(EXPECTED_COUNTS if expected_counts is None else expected_counts)
    failures: list[str] = []
    report: dict[str, Any] = {"failures": failures, "expected_counts": expected}

    def check_count(name: str, actual: int) -> None:
        report[f"count_{name}"] = actual
        want = expected.get(name)
        if want is not None and actual != want:
            failures.append(f"{name}: expected {want} rows, got {actual}")

    # ---- Thresholds
    trows = layers["threshold_rows"]
    check_count("thresholds", len(trows))
    yellow_grey_ok = green_ok = 0
    missing_names: list[int] = []
    orange_breakdown: dict[str, int] = {}
    spell_lines = client_maps["spell_lines"] if client_maps else {}
    for row in trows:
        if row["green"] == (row["yellow"] + row["grey"]) // 2:
            green_ok += 1
        else:
            failures.append(
                f"thresholds spell {row['spell_id']}: green {row['green']} != "
                f"floor((yellow {row['yellow']} + grey {row['grey']})/2)"
            )
        client_min = row.get("client_min")
        orange_breakdown[row["orange_source"]] = (
            orange_breakdown.get(row["orange_source"], 0) + 1
        )
        if client_maps is not None:
            cands = client_maps["sla"].get(row["spell_id"], [])
            if any(low == row["yellow"] and high == row["grey"] for low, high, _ in cands):
                yellow_grey_ok += 1
            else:
                failures.append(
                    f"thresholds spell {row['spell_id']}: yellow/grey "
                    f"({row['yellow']},{row['grey']}) match no SkillLineAbility row"
                )
            if row["spell_id"] not in client_maps["spell_names"]:
                missing_names.append(row["spell_id"])
    report["thresholds_yellow_grey_match"] = yellow_grey_ok
    report["thresholds_green_match"] = green_ok
    report["thresholds_missing_spellnames"] = sorted(missing_names)
    report["thresholds_missing_spellname_count"] = len(missing_names)
    report["thresholds_orange_breakdown"] = orange_breakdown

    # ---- DungeonEntrances
    entrance_rows = layers["dungeon_entrance_rows"]
    check_count("dungeon_entrances", len(entrance_rows))
    check_count("dungeon_zones", len(layers["dungeon_zone_rows"]))
    check_count("dungeon_entrance_pin_maps", len(layers["dungeon_pin_rows_by_map"]))
    projected_ok = 0
    if client_maps is not None:
        for row in entrance_rows:
            inst = row["instance_map_id"]
            corpse = client_maps["maps"].get(inst)
            if corpse is None:
                failures.append(f"dungeon_entrances instance {inst}: not in client Map")
                continue
            corpse_map, cx, cy = corpse
            at = None
            for a in client_maps["assignments"].get((row["ui_map_id"], corpse_map), ()):
                at = _project(a, cx, cy)
                if at is not None:
                    break
            if at is not None and at == (row["x"], row["y"]):
                projected_ok += 1
            else:
                failures.append(
                    f"dungeon_entrances instance {inst}: stored pin "
                    f"({row['x']},{row['y']}) on map {row['ui_map_id']} != "
                    f"client projection {at}"
                )
    report["dungeon_projection_match"] = projected_ok

    # ---- ZoneLevels
    zrows = layers["zone_level_rows"]
    check_count("zone_levels", len(zrows))
    check_count(
        "zone_levels_wiki", sum(1 for r in zrows if r["derivation"] == "wiki_fact")
    )
    check_count(
        "zone_levels_client",
        sum(1 for r in zrows if r["derivation"] == "extracted_client"),
    )
    feasible_ok = 0
    if client_maps is not None:
        for row in zrows:
            if row["ui_map_id"] not in client_maps["ui_maps"]:
                failures.append(f"zone_levels ui_map {row['ui_map_id']}: not a client UiMap")
                continue
            if row["derivation"] == "extracted_client":
                derived = _exploration_range(row["ui_map_id"], client_maps)
                if derived == (row["min_level"], row["max_level"]):
                    feasible_ok += 1
                else:
                    failures.append(
                        f"zone_levels ui_map {row['ui_map_id']}: stored "
                        f"({row['min_level']},{row['max_level']}) != client "
                        f"exploration range {derived}"
                    )
            else:
                feasible_ok += 1
    report["zone_levels_client_exact"] = feasible_ok

    # ---- Trainer (server-derived; spell IDs client-checked)
    fees = layers["trainer_fee_rows"]
    check_count("trainer_fees", len(fees))
    check_count("recipe_trainer_sets", len(layers["recipe_trainer_set_rows"]))
    check_count("trainer_sets", len(layers["trainer_set_rows"]))
    threshold_ids = {r["spell_id"] for r in trows}
    trainer_spells_ok = 0
    for row in fees:
        if client_maps is not None and row["spell_id"] in spell_lines:
            trainer_spells_ok += 1
        elif client_maps is None and row["spell_id"] in threshold_ids:
            trainer_spells_ok += 1
        else:
            failures.append(
                f"trainer_fees spell {row['spell_id']}: no SkillLineAbility row"
            )
        if row["spell_id"] not in threshold_ids:
            failures.append(
                f"trainer_fees spell {row['spell_id']}: not in Thresholds"
            )
    report["trainer_fee_spells_match"] = trainer_spells_ok
    report["trainer_npc_count"] = layers["trainer_npc_count"]

    # ---- ClassSpells (ids/skill lines client-verified; fees server-derived)
    crows = layers["class_spell_rows"]
    check_count("class_spells", len(crows))
    check_count("class_trainer_npcs", layers["class_trainer_npc_count"])
    cs_ok = 0
    for row in crows:
        if client_maps is not None and row["skill_line"] in spell_lines.get(
            row["spell_id"], set()
        ):
            cs_ok += 1
        elif client_maps is not None:
            failures.append(
                f"class_spells {row['class_name']} spell {row['spell_id']}: "
                f"skill line {row['skill_line']} matches no SkillLineAbility row"
            )
    if client_maps is not None:
        report["class_spells_match"] = cs_ok

    report["ok"] = not failures
    return report


# -------------------------------------------------------------------- loading


def _load_layers(
    src_dir: Path,
    *,
    expected_sha256s: dict[str, str] | None,
    luajit: str,
    client_maps: dict[str, Any] | None,
) -> tuple[dict[str, Any], dict[str, str]]:
    """Verify pins, load the five files, and shape every layer's rows."""
    sha256s: dict[str, str] = {}
    loaded: dict[str, dict[str, Any]] = {}
    for rel, (source_name, _commit, pinned_sha) in FILE_PINS.items():
        path = src_dir / rel
        if not path.is_file():
            raise CjberImportError(f"cjber Data file missing: {path}")
        actual = _sha256_of(path)
        sha256s[rel] = actual
        expected = pinned_sha
        if expected_sha256s is not None:
            expected = expected_sha256s.get(rel, expected)
        if expected and actual != expected:
            raise CjberImportError(
                f"sha256 mismatch for {rel}: expected {expected}, file hashes to {actual}"
            )
        loaded[rel] = load_lua_tables(path, luajit=luajit)

    skillup_thresholds = _int_keyed(
        loaded["skillup-forever/Data/Thresholds.lua"].get("Thresholds"),
        "SkillUp Thresholds",
    )
    trainer_ns = loaded["skillup-forever/Data/Trainer.lua"]
    class_ns = loaded["tweaks-forever/Data/ClassSpells.lua"]
    zone_ns = loaded["tweaks-forever/Data/ZoneLevels.lua"]
    dungeon_ns = loaded["tweaks-forever/Data/DungeonEntrances.lua"]

    # Thresholds rows, with client minimum + orange_source when available.
    threshold_rows = _threshold_rows(skillup_thresholds)
    for row in threshold_rows:
        client_min = None
        if client_maps is not None:
            for low, high, mn in client_maps["sla"].get(row["spell_id"], []):
                if low == row["yellow"] and high == row["grey"]:
                    client_min = mn
                    break
            if client_min is None and client_maps["sla"].get(row["spell_id"]):
                client_min = client_maps["sla"][row["spell_id"]][0][2]
        row["client_min"] = client_min
        row["orange_source"] = orange_source_for(row["orange"], client_min)
        row["in_spellname"] = (
            None
            if client_maps is None
            else row["spell_id"] in client_maps["spell_names"]
        )

    # Trainer rows.
    trainer_fees = _int_keyed(trainer_ns.get("TrainerFees"), "TrainerFees")
    trainer_inferred = _int_keyed(trainer_ns.get("TrainerInferred") or {}, "TrainerInferred")
    trainer_levels = _int_keyed(trainer_ns.get("TrainerLevels") or {}, "TrainerLevels")
    trainer_fee_rows = []
    for spell_id in sorted(trainer_fees):
        vals = trainer_fees[spell_id]
        if not isinstance(vals, list) or len(vals) != 2:
            raise CjberImportError(f"malformed TrainerFees row {spell_id}: {vals!r}")
        trainer_fee_rows.append(
            {
                "spell_id": spell_id,
                "fee_copper": int(vals[0]),
                "required_base_skill": int(vals[1]),
                "required_level": int(trainer_levels.get(spell_id, 0)) or None,
                "classic_skill": (
                    int(trainer_inferred[spell_id])
                    if spell_id in trainer_inferred
                    else None
                ),
            }
        )
    trainer_level_rows = [
        {"spell_id": int(k), "required_level": int(v)}
        for k, v in sorted(trainer_levels.items())
    ]
    raw_sets = trainer_ns.get("TrainerSets") or []
    if not isinstance(raw_sets, list):
        raise CjberImportError("malformed TrainerSets: expected a list")
    trainer_set_rows: list[dict[str, Any]] = [
        {"set_id": i + 1, "npc_ids": [int(x) for x in npcs]}
        for i, npcs in enumerate(raw_sets)
    ]
    trainer_npc_count = len(
        {npc for row in trainer_set_rows for npc in row["npc_ids"]}
    )
    recipe_sets = _int_keyed(
        trainer_ns.get("RecipeTrainerSets") or {}, "RecipeTrainerSets"
    )
    recipe_trainer_set_rows = [
        {"spell_id": int(k), "trainer_set_id": int(v)}
        for k, v in sorted(recipe_sets.items())
    ]
    trainer_ranks = _int_keyed(trainer_ns.get("TrainerRanks") or {}, "TrainerRanks")
    trainer_rank_rows = []
    for skill_line in sorted(trainer_ranks):
        for idx, vals in enumerate(trainer_ranks[skill_line] or []):
            if not isinstance(vals, list) or len(vals) != 4:
                raise CjberImportError(
                    f"malformed TrainerRanks row {skill_line}[{idx}]: {vals!r}"
                )
            trainer_rank_rows.append(
                {
                    "skill_line": skill_line,
                    "rank_index": idx,
                    "cap": int(vals[0]),
                    "fee_copper": int(vals[1]),
                    "required_base_skill": int(vals[2]),
                    "required_level": int(vals[3]),
                }
            )
    rank_quests = _int_keyed(trainer_ns.get("RankQuests") or {}, "RankQuests")
    rank_quest_rows = []
    for skill_line in sorted(rank_quests):
        for idx, vals in enumerate(rank_quests[skill_line] or []):
            if not isinstance(vals, list) or len(vals) != 5:
                raise CjberImportError(
                    f"malformed RankQuests row {skill_line}[{idx}]: {vals!r}"
                )
            rank_quest_rows.append(
                {
                    "skill_line": skill_line,
                    "rank_index": idx,
                    "cap": int(vals[0]),
                    "quest_id": int(vals[1]),
                    "required_base_skill": int(vals[2]),
                    "required_level": int(vals[3]),
                    "side": str(vals[4]),
                }
            )
    trainer_abilities = _int_keyed(
        trainer_ns.get("TrainerAbilities") or {}, "TrainerAbilities"
    )
    trainer_ability_rows = [
        {"npc_id": int(k), "required_spell_id": int(v)}
        for k, v in sorted(trainer_abilities.items())
    ]

    # ClassSpells rows (PetFamilies in the same file is excluded).
    class_spells_ns = class_ns.get("ClassSpells")
    if not isinstance(class_spells_ns, dict):
        raise CjberImportError("malformed ClassSpells: 'ClassSpells' table missing")
    class_spell_rows: list[dict[str, Any]] = []
    class_trainer_rows: list[dict[str, Any]] = []
    class_trainer_npcs: set[int] = set()
    for class_name in sorted(class_spells_ns):
        node = class_spells_ns[class_name]
        if not isinstance(node, dict):
            raise CjberImportError(f"malformed ClassSpells[{class_name!r}]")
        for raw in node.get("spells") or []:
            spell_id, level, fee, skill_line, needs, races = _class_spell_parts(raw)
            class_spell_rows.append(
                {
                    "class_name": str(class_name),
                    "spell_id": spell_id,
                    "level": level,
                    "fee_copper": fee,
                    "skill_line": skill_line,
                    "needs_json": _json_text(needs) if needs is not None else None,
                    "races_json": _json_text(races) if races is not None else None,
                }
            )
        for idx, npc in enumerate(node.get("trainers") or []):
            npc_id = int(npc)
            class_trainer_npcs.add(npc_id)
            class_trainer_rows.append(
                {"class_name": str(class_name), "npc_id": npc_id, "trainer_index": idx}
            )

    # ZoneLevels rows.
    zone_ranges = _int_keyed(zone_ns.get("ZoneRanges"), "ZoneRanges")
    zone_level_rows = []
    for ui_map_id in sorted(zone_ranges):
        vals = zone_ranges[ui_map_id]
        if not isinstance(vals, list) or len(vals) != 2:
            raise CjberImportError(f"malformed ZoneRanges row {ui_map_id}: {vals!r}")
        if ui_map_id in FOREVER_ZONE_IDS and ui_map_id not in WIKI_ZONE_IDS:
            derivation = "extracted_client"
            attribution = CLIENT_ATTRIBUTION
        else:
            derivation = "wiki_fact"
            attribution = WIKI_ATTRIBUTION
        zone_level_rows.append(
            {
                "ui_map_id": ui_map_id,
                "min_level": int(vals[0]),
                "max_level": int(vals[1]),
                "derivation": derivation,
                "attribution": attribution,
            }
        )

    # DungeonEntrances rows.
    instance_entrances = _int_keyed(
        dungeon_ns.get("InstanceEntrances"), "InstanceEntrances"
    )
    dungeon_zones_ns = _int_keyed(dungeon_ns.get("DungeonZones") or {}, "DungeonZones")
    raid_instances = _int_keyed(dungeon_ns.get("RaidInstances") or {}, "RaidInstances")
    dungeon_entrance_rows = []
    for instance_id in sorted(instance_entrances):
        node = instance_entrances[instance_id]
        if not isinstance(node, dict) or not {"map", "x", "y"} <= set(node):
            raise CjberImportError(
                f"malformed InstanceEntrances row {instance_id}: {node!r}"
            )
        dungeon_entrance_rows.append(
            {
                "instance_map_id": instance_id,
                "ui_map_id": int(node["map"]),
                "x": float(node["x"]),
                "y": float(node["y"]),
                "is_raid": 1 if raid_instances.get(instance_id) else 0,
            }
        )
    dungeon_zone_rows = []
    for instance_id in sorted(dungeon_zones_ns):
        zones = dungeon_zones_ns[instance_id]
        if not isinstance(zones, list):
            raise CjberImportError(f"malformed DungeonZones row {instance_id}: {zones!r}")
        for idx, ui_map_id in enumerate(zones):
            dungeon_zone_rows.append(
                {
                    "instance_map_id": instance_id,
                    "zone_ui_map_id": int(ui_map_id),
                    "zone_index": idx,
                }
            )
    dungeon_pins_ns = dungeon_ns.get("DungeonEntrances") or {}
    if not isinstance(dungeon_pins_ns, dict):
        raise CjberImportError("malformed DungeonEntrances pins: expected an object")
    dungeon_pin_rows: list[dict[str, Any]] = []
    dungeon_pin_rows_by_map: dict[int, list[dict[str, Any]]] = {}
    for ui_map_raw in sorted(dungeon_pins_ns, key=lambda k: int(k)):
        ui_map_id = int(ui_map_raw)
        pins = []
        for idx, pin in enumerate(dungeon_pins_ns[ui_map_raw] or []):
            if not isinstance(pin, dict) or not {"instances", "x", "y"} <= set(pin):
                raise CjberImportError(f"malformed DungeonEntrances pin {pin!r}")
            row = {
                "ui_map_id": ui_map_id,
                "pin_index": idx,
                "instances_json": _json_text([int(x) for x in pin["instances"]]),
                "x": float(pin["x"]),
                "y": float(pin["y"]),
                "area_id": int(pin["area"]) if pin.get("area") is not None else None,
            }
            pins.append(row)
            dungeon_pin_rows.append(row)
        dungeon_pin_rows_by_map[ui_map_id] = pins

    layers: dict[str, Any] = {
        "threshold_rows": threshold_rows,
        "trainer_fee_rows": trainer_fee_rows,
        "trainer_level_rows": trainer_level_rows,
        "trainer_set_rows": trainer_set_rows,
        "trainer_npc_count": trainer_npc_count,
        "recipe_trainer_set_rows": recipe_trainer_set_rows,
        "trainer_rank_rows": trainer_rank_rows,
        "rank_quest_rows": rank_quest_rows,
        "trainer_ability_rows": trainer_ability_rows,
        "class_spell_rows": class_spell_rows,
        "class_trainer_rows": class_trainer_rows,
        "class_trainer_npc_count": len(class_trainer_npcs),
        "zone_level_rows": zone_level_rows,
        "dungeon_entrance_rows": dungeon_entrance_rows,
        "dungeon_zone_rows": dungeon_zone_rows,
        "dungeon_pin_rows": dungeon_pin_rows,
        "dungeon_pin_rows_by_map": dungeon_pin_rows_by_map,
    }
    return layers, sha256s


# ---------------------------------------------------------------------- writing

_SCHEMA: tuple[tuple[str, str], ...] = (
    (
        "thresholds",
        "spell_id INTEGER PRIMARY KEY, orange INTEGER NOT NULL, "
        "yellow INTEGER NOT NULL, green INTEGER NOT NULL, grey INTEGER NOT NULL, "
        "orange_source TEXT NOT NULL, client_min_skill_rank INTEGER, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "dungeon_entrances",
        "instance_map_id INTEGER PRIMARY KEY, ui_map_id INTEGER NOT NULL, "
        "x REAL NOT NULL, y REAL NOT NULL, is_raid INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "dungeon_zones",
        "instance_map_id INTEGER NOT NULL, zone_ui_map_id INTEGER NOT NULL, "
        "zone_index INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (instance_map_id, zone_ui_map_id)",
    ),
    (
        "dungeon_entrance_pins",
        "ui_map_id INTEGER NOT NULL, pin_index INTEGER NOT NULL, "
        "instances_json TEXT NOT NULL, x REAL NOT NULL, y REAL NOT NULL, "
        "area_id INTEGER, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (ui_map_id, pin_index)",
    ),
    (
        "zone_levels",
        "ui_map_id INTEGER PRIMARY KEY, min_level INTEGER NOT NULL, "
        "max_level INTEGER NOT NULL, attribution TEXT NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "trainer_fees",
        "spell_id INTEGER PRIMARY KEY, fee_copper INTEGER NOT NULL, "
        "required_base_skill INTEGER NOT NULL, required_level INTEGER, "
        "classic_skill INTEGER, inferred INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "trainer_sets",
        "set_id INTEGER PRIMARY KEY, npc_ids_json TEXT NOT NULL, "
        "npc_count INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "recipe_trainer_sets",
        "spell_id INTEGER PRIMARY KEY, trainer_set_id INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "trainer_ranks",
        "skill_line INTEGER NOT NULL, rank_index INTEGER NOT NULL, "
        "cap INTEGER NOT NULL, fee_copper INTEGER NOT NULL, "
        "required_base_skill INTEGER NOT NULL, required_level INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (skill_line, rank_index)",
    ),
    (
        "rank_quests",
        "skill_line INTEGER NOT NULL, rank_index INTEGER NOT NULL, "
        "cap INTEGER NOT NULL, quest_id INTEGER NOT NULL, "
        "required_base_skill INTEGER NOT NULL, required_level INTEGER NOT NULL, "
        "side TEXT NOT NULL, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (skill_line, rank_index)",
    ),
    (
        "trainer_levels",
        "spell_id INTEGER PRIMARY KEY, required_level INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "trainer_abilities",
        "npc_id INTEGER PRIMARY KEY, required_spell_id INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}",
    ),
    (
        "class_spells",
        "class_name TEXT NOT NULL, spell_id INTEGER NOT NULL, "
        "level INTEGER NOT NULL, fee_copper INTEGER NOT NULL, "
        "skill_line INTEGER NOT NULL, needs_json TEXT, races_json TEXT, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (class_name, spell_id, skill_line)",
    ),
    (
        "class_trainers",
        "class_name TEXT NOT NULL, npc_id INTEGER NOT NULL, "
        "trainer_index INTEGER NOT NULL, "
        f"{PROVENANCE_COLUMNS}, PRIMARY KEY (class_name, npc_id)",
    ),
    (
        "import_meta",
        "key TEXT PRIMARY KEY, value TEXT, "
        f"{PROVENANCE_COLUMNS}",
    ),
)

_PROV_SQL = ", ".join(PROVENANCE_NAMES)
_PROV_PH = ", ".join("?" * len(PROVENANCE_NAMES))


def _write_db(tmp_path: Path, layers: dict[str, Any], ctx: dict[str, Any]) -> dict[str, int]:
    retrieved = ctx["retrieved_at"]
    skillup_prov = (
        SKILLUP_NAME, SKILLUP_COMMIT, SOURCE_BUILD, retrieved,
    )
    tweaks_prov = (TWEAKS_NAME, TWEAKS_COMMIT, SOURCE_BUILD, retrieved)

    def prov(base: tuple[str, str, str, str], derivation: str, confidence: str, label: str):
        return (*base, derivation, confidence, label)

    conn = sqlite3.connect(str(tmp_path))
    counts: dict[str, int] = {}
    try:
        for name, cols in _SCHEMA:
            conn.execute(f"CREATE TABLE {_quoted(name)} ({cols})")

        def insert(table: str, columns: tuple[str, ...], rows: list[tuple]):
            if not rows:
                counts[table] = 0
                return
            sql = (
                f"INSERT INTO {_quoted(table)} ({', '.join(columns)}, {_PROV_SQL}) "
                f"VALUES ({', '.join('?' * len(columns))}, {_PROV_PH})"
            )
            conn.executemany(sql, rows)
            counts[table] = len(rows)

        # Thresholds: yellow/grey are client extracts; orange_source labels
        # the orange provenance row by row.
        insert(
            "thresholds",
            ("spell_id", "orange", "yellow", "green", "grey", "orange_source",
             "client_min_skill_rank"),
            [
                (
                    r["spell_id"], r["orange"], r["yellow"], r["green"], r["grey"],
                    r["orange_source"], r["client_min"],
                    *prov(skillup_prov, "extracted_client", "client_verified",
                          f"orange_{r['orange_source']}"),
                )
                for r in layers["threshold_rows"]
            ],
        )
        insert(
            "dungeon_entrances",
            ("instance_map_id", "ui_map_id", "x", "y", "is_raid"),
            [
                (
                    r["instance_map_id"], r["ui_map_id"], r["x"], r["y"], r["is_raid"],
                    *prov(tweaks_prov, "derived_client", "client_projection_verified",
                          "curated_zone_choice"),
                )
                for r in layers["dungeon_entrance_rows"]
            ],
        )
        insert(
            "dungeon_zones",
            ("instance_map_id", "zone_ui_map_id", "zone_index"),
            [
                (
                    r["instance_map_id"], r["zone_ui_map_id"], r["zone_index"],
                    *prov(tweaks_prov, "hand_curated", "curated",
                          "curated_zone_choice"),
                )
                for r in layers["dungeon_zone_rows"]
            ],
        )
        insert(
            "dungeon_entrance_pins",
            ("ui_map_id", "pin_index", "instances_json", "x", "y", "area_id"),
            [
                (
                    r["ui_map_id"], r["pin_index"], r["instances_json"], r["x"],
                    r["y"], r["area_id"],
                    *prov(tweaks_prov, "derived_client", "client_projection_verified",
                          "clustered_pin"),
                )
                for r in layers["dungeon_pin_rows"]
            ],
        )
        insert(
            "zone_levels",
            ("ui_map_id", "min_level", "max_level", "attribution"),
            [
                (
                    r["ui_map_id"], r["min_level"], r["max_level"], r["attribution"],
                    *prov(
                        tweaks_prov,
                        r["derivation"],
                        "exact_client" if r["derivation"] == "extracted_client"
                        else "wiki_fact_not_client",
                        "client_derived_exploration_levels"
                        if r["derivation"] == "extracted_client"
                        else "warcraft_wiki_curated",
                    ),
                )
                for r in layers["zone_level_rows"]
            ],
        )
        server_prov = lambda: prov(  # noqa: E731 - small local alias
            skillup_prov, "server_classicdb", "low_server_derived",
            "server_derived_cmangos_forever_adjusted",
        )
        insert(
            "trainer_fees",
            ("spell_id", "fee_copper", "required_base_skill", "required_level",
             "classic_skill", "inferred"),
            [
                (
                    r["spell_id"], r["fee_copper"], r["required_base_skill"],
                    r["required_level"], r["classic_skill"],
                    1 if r["classic_skill"] is not None else 0,
                    *server_prov(),
                )
                for r in layers["trainer_fee_rows"]
            ],
        )
        insert(
            "trainer_sets",
            ("set_id", "npc_ids_json", "npc_count"),
            [
                (
                    r["set_id"], _json_text(r["npc_ids"]), len(r["npc_ids"]),
                    *server_prov(),
                )
                for r in layers["trainer_set_rows"]
            ],
        )
        insert(
            "recipe_trainer_sets",
            ("spell_id", "trainer_set_id"),
            [
                (r["spell_id"], r["trainer_set_id"], *server_prov())
                for r in layers["recipe_trainer_set_rows"]
            ],
        )
        insert(
            "trainer_ranks",
            ("skill_line", "rank_index", "cap", "fee_copper",
             "required_base_skill", "required_level"),
            [
                (
                    r["skill_line"], r["rank_index"], r["cap"], r["fee_copper"],
                    r["required_base_skill"], r["required_level"], *server_prov(),
                )
                for r in layers["trainer_rank_rows"]
            ],
        )
        insert(
            "rank_quests",
            ("skill_line", "rank_index", "cap", "quest_id",
             "required_base_skill", "required_level", "side"),
            [
                (
                    r["skill_line"], r["rank_index"], r["cap"], r["quest_id"],
                    r["required_base_skill"], r["required_level"], r["side"],
                    *server_prov(),
                )
                for r in layers["rank_quest_rows"]
            ],
        )
        insert(
            "trainer_levels",
            ("spell_id", "required_level"),
            [
                (r["spell_id"], r["required_level"], *server_prov())
                for r in layers["trainer_level_rows"]
            ],
        )
        insert(
            "trainer_abilities",
            ("npc_id", "required_spell_id"),
            [
                (r["npc_id"], r["required_spell_id"], *server_prov())
                for r in layers["trainer_ability_rows"]
            ],
        )
        class_prov = prov(
            tweaks_prov, "server_classicdb", "mixed_server_derived_client_verified_ids",
            "server_derived_cmangos_client_verified_ids",
        )
        insert(
            "class_spells",
            ("class_name", "spell_id", "level", "fee_copper", "skill_line",
             "needs_json", "races_json"),
            [
                (
                    r["class_name"], r["spell_id"], r["level"], r["fee_copper"],
                    r["skill_line"], r["needs_json"], r["races_json"], *class_prov,
                )
                for r in layers["class_spell_rows"]
            ],
        )
        insert(
            "class_trainers",
            ("class_name", "npc_id", "trainer_index"),
            [
                (r["class_name"], r["npc_id"], r["trainer_index"], *class_prov)
                for r in layers["class_trainer_rows"]
            ],
        )

        meta_rows: list[tuple[str, str, tuple]] = []

        def meta(key: str, value: str, base, derivation="import_meta",
                 confidence="provenance", label="import_meta"):
            meta_rows.append(
                (key, value, (*base, derivation, confidence, label))
            )

        meta("layer", LAYER, skillup_prov)
        meta("source_build", SOURCE_BUILD, skillup_prov)
        meta("skillup_source_name", SKILLUP_NAME, skillup_prov)
        meta("skillup_source_commit", SKILLUP_COMMIT, skillup_prov)
        meta("skillup_classicdb_commit", SKILLUP_CLASSICDB_COMMIT, skillup_prov)
        meta("tweaks_source_name", TWEAKS_NAME, tweaks_prov)
        meta("tweaks_source_commit", TWEAKS_COMMIT, tweaks_prov)
        meta("tweaks_classicdb_commit", TWEAKS_CLASSICDB_COMMIT, tweaks_prov)
        meta("retrieved_at", retrieved, skillup_prov)
        meta("client_db_name", Path(ctx["client_db"]).name, skillup_prov)
        meta("sha256s_json", _json_text(ctx["sha256s"]), skillup_prov)
        meta("validator_json", _json_text(ctx["validator"]), skillup_prov,
             label="validator_report")
        meta("excluded_layers",
             "Recipes,Vendor,Tools,Sources,PetFamilies,RecipeScout*,"
             "ForeverQuests,Overlays,CampBenefits,DungeonMapArt,Legacy,Explore",
             skillup_prov, label="excluded_per_spike_verdicts")
        for name, count in sorted(counts.items()):
            meta(f"count:{name}", str(count), skillup_prov)
        for rel, sha in sorted(ctx["sha256s"].items()):
            meta(f"sha256:{rel}", sha, skillup_prov)
        insert(
            "import_meta",
            ("key", "value"),
            [(k, v, *p) for k, v, p in meta_rows],
        )
        conn.commit()
    except BaseException:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()
    return counts


# ---------------------------------------------------------------------- import


def default_out_path(data_dir: str = DEFAULT_DATA_DIR, *, today: date | None = None) -> Path:
    return Path(data_dir) / f"annot-cjber-{(today or date.today()).isoformat()}.sqlite"


def import_cjber(
    src_dir: str | Path = DEFAULT_SRC_DIR,
    out_path: str | Path | None = None,
    *,
    client_db: str | Path | None = DEFAULT_CLIENT_DB,
    expected_sha256s: dict[str, str] | None = None,
    expected_counts: dict[str, int] | None = None,
    retrieved_at: str | None = None,
    luajit: str = "luajit",
    strict: bool = True,
) -> dict[str, Any]:
    """Import the five cjber annotation layers into a private sqlite.

    ``src_dir`` holds the ``skillup-forever``/``tweaks-forever`` clones.
    ``expected_sha256s`` maps repo-relative Data paths to the sha256 to
    enforce (default: the Appendix A pins; pass a dict to override a pin,
    or map a path to ``""`` to skip that file's check in tests).
    ``expected_counts`` defaults to the measured pinned counts. Under
    ``strict`` (default) any validator failure refuses the import before
    any write; otherwise the report is returned with ``validator`` inside.
    """
    src = Path(src_dir)
    out = Path(out_path) if out_path is not None else default_out_path()
    _refuse_repo_write(out)

    client_maps: dict[str, Any] | None = None
    client_path: Path | None = None
    if client_db is not None:
        client_path = Path(client_db)
        if not client_path.is_file():
            raise CjberImportError(f"client export missing: {client_path}")
        conn = sqlite3.connect(f"file:{client_path}?mode=ro", uri=True)
        try:
            client_maps = _client_maps(conn)
        except sqlite3.Error as exc:
            raise CjberImportError(
                f"cannot read client export {client_path}: {exc}"
            ) from exc
        finally:
            conn.close()

    layers, sha256s = _load_layers(
        src, expected_sha256s=expected_sha256s, luajit=luajit,
        client_maps=client_maps,
    )
    validator = validate_layers(
        layers, client_maps, expected_counts=expected_counts
    )
    if strict and validator["failures"]:
        raise CjberImportError(
            "cjber validation failed: " + "; ".join(validator["failures"][:5])
            + (f" (+{len(validator['failures']) - 5} more)"
               if len(validator["failures"]) > 5 else "")
        )

    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()
    ctx = {
        "retrieved_at": retrieved,
        "sha256s": sha256s,
        "validator": validator,
        "client_db": str(client_path) if client_path else "",
    }
    out.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out.with_name(out.name + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()
    counts = _write_db(tmp_path, layers, ctx)
    os.replace(tmp_path, out)

    return {
        "layer": LAYER,
        "source_build": SOURCE_BUILD,
        "skillup_source_name": SKILLUP_NAME,
        "skillup_source_commit": SKILLUP_COMMIT,
        "tweaks_source_name": TWEAKS_NAME,
        "tweaks_source_commit": TWEAKS_COMMIT,
        "retrieved_at": retrieved,
        "src_dir": str(src),
        "client_db": str(client_path) if client_path else None,
        "out_path": str(out),
        "sha256s": sha256s,
        "counts": counts,
        "validator": validator,
    }
