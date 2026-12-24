"""Private importer for EG Link output (``eg-link-output-wowf``).

Reads the 27 JSON files of one pinned snapshot
(``data/wowf/1.60.1.71542/`` at commit
``36695d3301cdd49d4787ae2cca20547ae95e7a7e``) from an external directory —
never vendored into this repo — verifies the snapshot manifest sha256
(sorted ``name bytes sha256`` lines over the 27 files, no trailing newline)
and the ``index.json`` record counts, and writes a private SQLite database
outside the repo (``/home/ian/notthott-data/world-eglink-36695d33.sqlite``
by default). No EG Link data files and no built sqlite are ever committed
to git; see ``THIRD_PARTY-NOTICES.md`` (CC BY 4.0, attribution required).

Verbatim from ``docs/evidence/DEEP-SPIKE-EG-LINK.md`` §11/§7, EG Link is consumed as a
crowd-recorded *annotation layer*, never an oracle: ``world:eglink`` rows
never silently override client or ``world:questie`` values. The datasets
imported here are ``quests.enUS`` (+ ``quest_scan`` flags),
``creature_details.enUS``, ``object_details.enUS``, ``flights``, and the
sparse addon sets ruled in by the owner (PLAN §17 Q14: ``trainers``,
``vendors``, ``npcs``, ``loot``). ``hotfixes.enUS`` /
``item_hotfixes.enUS`` stay reference-only (our local DBCache layer is the
superset) and ``quest_prerequisites`` is ignored; the remaining files are
present for the manifest/index verification only.

Stdlib only (``json`` + ``sqlite3``), like ``world_polestar`` /
``world_questie``. Gates run before any write: all 27 files present,
manifest sha256 matches the pin, ``index.json`` lists 27 datasets and its
record counts match the imported files. A missing or malformed dataset
refuses the import naming the file. The output is built in a temp file
beside the target and atomically replaced, so a re-run on the same
snapshot (same ``retrieved_at``) produces the same logical database.

Provenance-first, per repo convention: every row carries
``source='world:eglink'``, ``source_version`` (short pin ``36695d33``),
``source_commit`` (full pin), ``target_build``, ``locale`` (from the
file ``meta``; NULL for datasets without one), ``collected_on_first`` /
``collected_on_last`` (file ``meta.collectedOn``), the per-row ``sources``
count (how many players' files contributed the record; NULL where the
dataset carries none, e.g. ``quest_scan`` noData rows) and
``retrieved_at``. Absent JSON fields import as SQL NULL ("no value from
this layer"), preserving empty-vs-missing (upstream omits a field rather
than nulling it). Nested structures are stored both flattened where the
Oracle needs them (``money``, typed ``objectives_json`` …) and verbatim
in ``raw_json`` — nothing is dropped or reshaped beyond JSON encoding.

Tables (stable names for downstream consumers such as the Oracle):

- ``quests`` — one row per ``quests.enUS`` record, keyed ``quest_id``.
- ``quest_scan`` — ``described`` rows (``status='described'``, title +
  factions) and ``noData`` rows (``status='noData'``), keyed ``quest_id``.
- ``creature_details`` / ``object_details`` — cache detail records.
- ``flight_masters`` (keyed by NPC id) and ``flights`` (routes keyed
  ``from_node``/``to_node``) — the two halves of ``flights.json``.
- ``trainers`` / ``vendors`` — sparse addon sets keyed by NPC id.
- ``npcs`` — the four ``npcs.json`` subcollections unified, keyed
  ``(kind, id)`` with ``kind`` in ``npcs|objects|approached|hidden``.
- ``loot_sources`` / ``loot_kills`` / ``loot_rolls`` — the three
  ``loot.json`` subcollections (``windows``/``kills`` counts kept as
  columns beside the verbatim payload).
- ``import_meta`` — pin, manifest sha256, index counts, per-dataset
  collected dates and row counts.
"""

from __future__ import annotations

import hashlib
import json
import os
import sqlite3
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

SOURCE = "world:eglink"
SOURCE_VERSION = "36695d33"
SOURCE_COMMIT = "36695d3301cdd49d4787ae2cca20547ae95e7a7e"
TARGET_BUILD = "1.60.1.71542"
MANIFEST_SHA256 = "b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc"
ATTRIBUTION = "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
DEFAULT_SRC_DIR = "/home/ian/notthott-external/eglink"
DEFAULT_OUT_PATH = "/home/ian/notthott-data/world-eglink-36695d33.sqlite"

# The 27 snapshot files, by dataset name (file stem + ".json"). The
# manifest is computed over exactly these files.
DATASET_FILES = {
    "broadcast_text.enUS": "broadcast_text.enUS.json",
    "character_stats": "character_stats.json",
    "creature_details.enUS": "creature_details.enUS.json",
    "creatures": "creatures.json",
    "durability": "durability.json",
    "encounters": "encounters.json",
    "flights": "flights.json",
    "game_rules": "game_rules.json",
    "hotfixes.enUS": "hotfixes.enUS.json",
    "item_hotfixes.enUS": "item_hotfixes.enUS.json",
    "item_uses": "item_uses.json",
    "loot": "loot.json",
    "npcs": "npcs.json",
    "object_details.enUS": "object_details.enUS.json",
    "objectives": "objectives.json",
    "probes": "probes.json",
    "quest_prerequisites": "quest_prerequisites.json",
    "quest_scan": "quest_scan.json",
    "quests.enUS": "quests.enUS.json",
    "rank_scan.enUS": "rank_scan.enUS.json",
    "stat_scan.enUS": "stat_scan.enUS.json",
    "talent_scan.enUS": "talent_scan.enUS.json",
    "texts.enUS": "texts.enUS.json",
    "tooltip_scan.enUS": "tooltip_scan.enUS.json",
    "trainers": "trainers.json",
    "turn_ins": "turn_ins.json",
    "vendors": "vendors.json",
}

# Datasets actually imported (see module docstring); the rest of the 27
# are verified (present, manifest, index) but not loaded.
IMPORTED_DATASETS = (
    "quests.enUS",
    "quest_scan",
    "creature_details.enUS",
    "object_details.enUS",
    "flights",
    "trainers",
    "vendors",
    "npcs",
    "loot",
)

# Output tables, in creation order.
TABLES = (
    "quests",
    "quest_scan",
    "creature_details",
    "object_details",
    "flight_masters",
    "flights",
    "trainers",
    "vendors",
    "npcs",
    "loot_sources",
    "loot_kills",
    "loot_rolls",
)

PROVENANCE_COLUMNS = (
    "source TEXT NOT NULL, source_version TEXT NOT NULL, "
    "source_commit TEXT NOT NULL, target_build TEXT NOT NULL, "
    "locale TEXT, collected_on_first TEXT, collected_on_last TEXT, "
    "retrieved_at TEXT NOT NULL"
)
PROVENANCE_NAMES = (
    "source",
    "source_version",
    "source_commit",
    "target_build",
    "locale",
    "collected_on_first",
    "collected_on_last",
    "retrieved_at",
)


class EglinkImportError(ValueError):
    """The snapshot failed a gate (missing/malformed file, manifest or
    index mismatch); import refused."""


# ---------------------------------------------------------------------------
# Snapshot loading / gates
# ---------------------------------------------------------------------------

def _load_json(path: Path) -> Any:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError as exc:
        raise EglinkImportError(f"EG Link dataset file missing: {path}") from exc
    except (OSError, json.JSONDecodeError) as exc:
        raise EglinkImportError(f"cannot read EG Link dataset {path}: {exc}") from exc


def _sha256_of(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def compute_manifest_sha256(src_dir: str | Path) -> str:
    """Manifest hash over the 27 files: sorted ``name bytes sha256`` lines
    joined by newlines (no trailing newline) — the pin definition."""
    src_dir = Path(src_dir)
    lines = []
    for filename in sorted(DATASET_FILES.values()):
        path = src_dir / filename
        if not path.exists():
            raise EglinkImportError(f"EG Link dataset file missing: {path}")
        lines.append(f"{filename} {path.stat().st_size} {_sha256_of(path)}")
    return hashlib.sha256("\n".join(lines).encode("utf-8")).hexdigest()


def _record_count(dataset: str, doc: Any, filename: str) -> int:
    """Record count of one imported dataset, per its documented shape."""

    def need(obj: Any, key: str) -> Any:
        if not isinstance(obj, dict) or key not in obj:
            raise EglinkImportError(
                f"{filename}: malformed {dataset} dataset (expected '{key}')"
            )
        return obj[key]

    def sized(value: Any, what: str) -> int:
        if not isinstance(value, (dict, list)):
            raise EglinkImportError(
                f"{filename}: malformed {dataset} dataset ('{what}' is not a collection)"
            )
        return len(value)

    if dataset == "quests.enUS":
        return sized(need(doc, "quests"), "quests")
    if dataset == "creature_details.enUS":
        return sized(need(doc, "creatures"), "creatures")
    if dataset == "object_details.enUS":
        return sized(need(doc, "objects"), "objects")
    if dataset == "quest_scan":
        return sized(need(doc, "described"), "described") + sized(
            need(doc, "noData"), "noData"
        )
    if dataset == "flights":
        return sized(need(doc, "masters"), "masters") + sized(
            need(doc, "routes"), "routes"
        )
    if dataset == "npcs":
        return sum(
            sized(need(doc, sub), sub)
            for sub in ("npcs", "objects", "approached", "hidden")
        )
    if dataset == "loot":
        return sum(
            sized(need(doc, sub), sub) for sub in ("sources", "kills", "rolls")
        )
    if dataset in ("trainers", "vendors"):
        return sized(need(doc, dataset), dataset)
    raise AssertionError(f"no record-count rule for {dataset}")


def load_snapshot(src_dir: str | Path, target_build: str = TARGET_BUILD) -> dict[str, Any]:
    """Load ``index.json`` + the imported datasets; return the descriptor
    with per-dataset meta and computed record counts. Raises
    ``EglinkImportError`` naming the offending file."""
    src_dir = Path(src_dir)
    if not src_dir.is_dir():
        raise EglinkImportError(f"EG Link source directory missing: {src_dir}")
    index = _load_json(src_dir / "index.json")
    try:
        products = index["products"]["wowf"][target_build]
    except (KeyError, TypeError) as exc:
        raise EglinkImportError(
            f"index.json: no wowf/{target_build} product entry"
        ) from exc
    if not isinstance(products, dict) or set(products) != set(DATASET_FILES):
        raise EglinkImportError(
            f"index.json: expected {len(DATASET_FILES)} wowf/{target_build} datasets, "
            f"found {len(products) if isinstance(products, dict) else 'non-object'}"
        )
    docs: dict[str, Any] = {}
    counts: dict[str, int] = {}
    for dataset in IMPORTED_DATASETS:
        filename = DATASET_FILES[dataset]
        doc = _load_json(src_dir / filename)
        computed = _record_count(dataset, doc, filename)
        indexed = products[dataset].get("records") if isinstance(products[dataset], dict) else None
        if indexed != computed:
            raise EglinkImportError(
                f"{filename}: index.json records={indexed!r} but the file holds "
                f"{computed} records for dataset {dataset}"
            )
        docs[dataset] = doc
        counts[dataset] = computed
    return {"dir": src_dir, "index": index, "products": products, "docs": docs, "counts": counts}


# ---------------------------------------------------------------------------
# SQLite import
# ---------------------------------------------------------------------------

def _repo_root() -> Path:
    # toolkit/notthott/world_eglink.py -> repo root is two levels up.
    return Path(__file__).resolve().parents[2]


def _refuse_repo_write(out_path: Path) -> None:
    resolved = out_path.resolve()
    repo = _repo_root()
    if resolved == repo or repo in resolved.parents:
        raise EglinkImportError(
            f"refusing to write the world:eglink sqlite into the repo ({resolved}); "
            f"the private world:eglink DB lives outside the repo "
            f"(e.g. {DEFAULT_OUT_PATH})"
        )
    # Also refuse inside any other git worktree (e.g. an installed checkout).
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise EglinkImportError(
                f"refusing to write the world:eglink sqlite into a git worktree "
                f"({resolved}); the private world:eglink DB lives outside the repo"
            )


def _quoted(name: str) -> str:
    return '"' + name.replace('"', '""') + '"'


def _json_text(value: Any) -> str | None:
    if value is None:
        return None
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def _int_id(key: Any, filename: str) -> int:
    try:
        return int(key)
    except (TypeError, ValueError) as exc:
        raise EglinkImportError(f"{filename}: non-integer record id {key!r}") from exc


def _meta_prov(doc: dict[str, Any], retrieved: str, commit: str, build: str) -> tuple[Any, ...]:
    meta = doc.get("meta") or {}
    collected = meta.get("collectedOn") or {}
    return (
        SOURCE,
        SOURCE_VERSION,
        commit,
        build,
        meta.get("locale"),
        collected.get("first"),
        collected.get("last"),
        retrieved,
    )


_SCHEMA = {
    "quests": (
        "quest_id INTEGER PRIMARY KEY, title TEXT, level INTEGER, min_level INTEGER, "
        "flags INTEGER, flags_ex_json TEXT, flags_ex2_json TEXT, quest_type INTEGER, "
        "race_mask TEXT, zone_area_id INTEGER, category_id INTEGER, next_quest_id INTEGER, "
        "start_item_id INTEGER, quest_info_id INTEGER, description TEXT, "
        "area_description TEXT, objectives_text TEXT, completion_text TEXT, "
        "conditional_descriptions_json TEXT, conditional_completion_texts_json TEXT, "
        "time_limit_seconds INTEGER, item_drops_json TEXT, treasure_picker_ids_json TEXT, "
        "objectives_json TEXT, rewards_json TEXT, xp_difficulty INTEGER, "
        "xp_multiplier REAL, money INTEGER, reward_spell_id INTEGER, sources INTEGER, "
        "raw_json TEXT"
    ),
    "quest_scan": (
        "quest_id INTEGER PRIMARY KEY, status TEXT NOT NULL, title TEXT, "
        "factions_json TEXT, no_data_factions_json TEXT, pushable_json TEXT, "
        "repeatable_json TEXT, sources INTEGER, raw_json TEXT"
    ),
    "creature_details": (
        "creature_id INTEGER PRIMARY KEY, name TEXT, title TEXT, type INTEGER, "
        "classification INTEGER, family INTEGER, displays_json TEXT, flags_json TEXT, "
        "hp_multiplier REAL, energy_multiplier REAL, unit_class INTEGER, "
        "creature_difficulty_id INTEGER, movement_info_id INTEGER, "
        "quest_items_json TEXT, quest_currencies_json TEXT, cursor INTEGER, "
        "proxy_creature_ids_json TEXT, other_names_json TEXT, "
        "total_probability REAL, sources INTEGER, raw_json TEXT"
    ),
    "object_details": (
        "object_id INTEGER PRIMARY KEY, name TEXT, type INTEGER, display_id INTEGER, "
        "size REAL, data_json TEXT, quest_items_json TEXT, sources INTEGER, raw_json TEXT"
    ),
    "flight_masters": (
        "npc_id INTEGER PRIMARY KEY, node INTEGER, name TEXT, sources INTEGER, raw_json TEXT"
    ),
    "flights": (
        "from_node INTEGER NOT NULL, to_node INTEGER NOT NULL, hops_json TEXT, "
        "costs_json TEXT, arrivals_json TEXT, seconds_json TEXT, sources INTEGER, "
        "raw_json TEXT"
    ),
    "trainers": (
        "npc_id INTEGER PRIMARY KEY, name TEXT, trainer_type INTEGER, tradeskill INTEGER, "
        "last_seen TEXT, positions_json TEXT, services_json TEXT, sources INTEGER, "
        "raw_json TEXT"
    ),
    "vendors": (
        "npc_id INTEGER PRIMARY KEY, name TEXT, repairs INTEGER, visits INTEGER, "
        "last_seen TEXT, positions_json TEXT, entries_json TEXT, sources INTEGER, "
        "raw_json TEXT"
    ),
    "npcs": (
        "kind TEXT NOT NULL, id INTEGER NOT NULL, name TEXT, last_seen TEXT, side TEXT, "
        "levels_json TEXT, windows INTEGER, times INTEGER, positions_json TEXT, "
        "interactions_json TEXT, offers_json TEXT, takes_json TEXT, options_json TEXT, "
        "sources INTEGER, raw_json TEXT"
    ),
    "loot_sources": (
        "source_key TEXT PRIMARY KEY, kind TEXT, source_id INTEGER, context TEXT, windows INTEGER, "
        "items_json TEXT, coins_json TEXT, copper INTEGER, copper_windows INTEGER, "
        "currencies_json TEXT, positions_json TEXT, quests_json TEXT, sources INTEGER, "
        "raw_json TEXT"
    ),
    "loot_kills": (
        "source_key TEXT PRIMARY KEY, kind TEXT, source_id INTEGER, context TEXT, deaths INTEGER, "
        "empty INTEGER, unknown INTEGER, levels_json TEXT, quests_json TEXT, "
        "sources INTEGER, raw_json TEXT"
    ),
    "loot_rolls": (
        "source_key TEXT PRIMARY KEY, kind TEXT, source_id INTEGER, context TEXT, kills INTEGER, "
        "unconfirmed INTEGER, names_json TEXT, items_json TEXT, sources INTEGER, "
        "raw_json TEXT"
    ),
}

_INDEXES = {
    "flights": ["to_node"],
    "npcs": ["id"],
    "loot_sources": ["kind"],
    "loot_kills": ["kind"],
    "loot_rolls": ["kind"],
}

# Composite keys declared after the provenance columns (a table constraint
# must follow every column definition).
_TABLE_PK_SUFFIX = {
    "flights": ", PRIMARY KEY (from_node, to_node)",
    "npcs": ", PRIMARY KEY (kind, id)",
}


def _split_loot_key(key: str) -> tuple[str, int | None, str | None]:
    kind, _, rest = str(key).partition(":")
    base, sep, ctx = rest.partition("|")
    context = ctx if (sep and ctx) else None
    try:
        return kind, int(base), context
    except ValueError:
        return kind, None, context


def import_eglink(
    src_dir: str | Path,
    out_path: str | Path,
    source_commit: str | None = None,
    target_build: str | None = None,
    manifest_sha256: str | None = None,
    retrieved_at: str | None = None,
) -> dict[str, Any]:
    """Verify + import an EG Link snapshot directory into ``out_path``.

    Writes atomically (temp file beside the target, then replace), so a
    failed import never leaves a partial DB and a re-run on the same
    snapshot produces the same logical DB. Raises ``EglinkImportError``
    (a ``ValueError``) naming the offending file on the first gate
    failure. ``manifest_sha256`` defaults to the pinned snapshot's hash;
    pass the pin explicitly when re-pinning a newer snapshot (PLAN §17
    Q13: re-pin only on build change or monthly — never track HEAD).
    """
    out_path = Path(out_path)
    _refuse_repo_write(out_path)
    build = target_build or TARGET_BUILD
    commit = source_commit or SOURCE_COMMIT
    expected_manifest = manifest_sha256 or MANIFEST_SHA256
    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()

    # Gates before any write: all 27 files present + manifest, then the
    # index counts against the imported datasets.
    actual_manifest = compute_manifest_sha256(src_dir)
    if actual_manifest != expected_manifest:
        raise EglinkImportError(
            f"EG Link manifest sha256 mismatch: expected {expected_manifest}, "
            f"source hashes to {actual_manifest} (wrong snapshot or corrupt file)"
        )
    snap = load_snapshot(src_dir, build)
    docs: dict[str, Any] = snap["docs"]
    counts: dict[str, int] = snap["counts"]

    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out_path.with_name(out_path.name + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()
    conn = sqlite3.connect(str(tmp_path))
    try:
        for name in TABLES:
            conn.execute(
                f"CREATE TABLE {_quoted(name)} ({_SCHEMA[name]}, {PROVENANCE_COLUMNS}"
                f"{_TABLE_PK_SUFFIX.get(name, '')})"
            )
        conn.execute(
            f"CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT, "
            f"source TEXT NOT NULL, source_version TEXT NOT NULL, "
            f"source_commit TEXT NOT NULL, target_build TEXT NOT NULL, "
            f"retrieved_at TEXT NOT NULL)"
        )
        prov_placeholders = ", ".join("?" * len(PROVENANCE_NAMES))
        prov_sql = ", ".join(PROVENANCE_NAMES)

        def insert(table: str, columns: tuple[str, ...], row: tuple[Any, ...], prov: tuple[Any, ...]) -> None:
            conn.execute(
                f"INSERT INTO {_quoted(table)} "
                f"({', '.join(_quoted(c) for c in columns)}, {prov_sql}) "
                f"VALUES ({', '.join('?' * (len(columns) + len(prov)))})",
                (*row, *prov),
            )

        # quests.enUS
        doc = docs["quests.enUS"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "quest_id", "title", "level", "min_level", "flags", "flags_ex_json",
            "flags_ex2_json", "quest_type", "race_mask", "zone_area_id",
            "category_id", "next_quest_id", "start_item_id", "quest_info_id",
            "description", "area_description", "objectives_text", "completion_text",
            "conditional_descriptions_json", "conditional_completion_texts_json",
            "time_limit_seconds", "item_drops_json", "treasure_picker_ids_json",
            "objectives_json", "rewards_json", "xp_difficulty", "xp_multiplier",
            "money", "reward_spell_id", "sources", "raw_json",
        )
        for key in sorted(doc["quests"], key=lambda k: _int_id(k, "quests.enUS.json")):
            r = doc["quests"][key]
            rewards = r.get("rewards") or {}
            insert("quests", cols, (
                _int_id(key, "quests.enUS.json"), r.get("title"), r.get("level"),
                r.get("minLevel"), r.get("flags"), _json_text(r.get("flagsEx")),
                _json_text(r.get("flagsEx2")), r.get("questType"), r.get("raceMask"),
                r.get("zoneAreaId"), r.get("categoryId"), r.get("nextQuestId"),
                r.get("startItemId"), r.get("questInfoId"), r.get("description"),
                r.get("areaDescription"), r.get("objectivesText"),
                r.get("completionText"), _json_text(r.get("conditionalDescriptions")),
                _json_text(r.get("conditionalCompletionTexts")),
                r.get("timeLimitSeconds"), _json_text(r.get("itemDrops")),
                _json_text(r.get("treasurePickerIds")), _json_text(r.get("objectives")),
                _json_text(rewards), rewards.get("xpDifficulty"),
                rewards.get("xpMultiplier"), rewards.get("money"),
                rewards.get("spellId"), r.get("sources"), _json_text(r),
            ), prov)

        # quest_scan (described + noData, with the disagreement counters)
        doc = docs["quest_scan"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "quest_id", "status", "title", "factions_json",
            "no_data_factions_json", "pushable_json", "repeatable_json",
            "sources", "raw_json",
        )
        pushable = doc.get("pushable") or {}
        repeatable = doc.get("repeatable") or {}
        scan_ids = sorted(
            {_int_id(k, "quest_scan.json") for k in doc["described"]}
            | {_int_id(k, "quest_scan.json") for k in doc["noData"]}
        )
        for qid in scan_ids:
            described = doc["described"].get(str(qid))
            if described is not None:
                row = (
                    qid, "described", described.get("title"),
                    _json_text(described.get("factions")),
                    _json_text(described.get("noDataFactions")),
                    _json_text(pushable.get(str(qid))),
                    _json_text(repeatable.get(str(qid)) if isinstance(repeatable, dict) else None),
                    described.get("sources"), _json_text(described),
                )
            else:
                row = (
                    qid, "noData", None, None, None,
                    _json_text(pushable.get(str(qid))),
                    _json_text(repeatable.get(str(qid)) if isinstance(repeatable, dict) else None),
                    None, _json_text({"noData": qid}),
                )
            insert("quest_scan", cols, row, prov)

        # creature_details.enUS
        doc = docs["creature_details.enUS"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "creature_id", "name", "title", "type", "classification", "family",
            "displays_json", "flags_json", "hp_multiplier", "energy_multiplier",
            "unit_class", "creature_difficulty_id", "movement_info_id",
            "quest_items_json", "quest_currencies_json", "cursor",
            "proxy_creature_ids_json", "other_names_json", "total_probability",
            "sources", "raw_json",
        )
        for key in sorted(doc["creatures"], key=lambda k: _int_id(k, "creature_details.enUS.json")):
            r = doc["creatures"][key]
            insert("creature_details", cols, (
                _int_id(key, "creature_details.enUS.json"), r.get("name"),
                r.get("title"), r.get("type"), r.get("classification"),
                r.get("family"), _json_text(r.get("displays")),
                _json_text(r.get("flags")), r.get("hpMultiplier"),
                r.get("energyMultiplier"), r.get("unitClass"),
                r.get("creatureDifficultyId"), r.get("movementInfoId"),
                _json_text(r.get("questItems")), _json_text(r.get("questCurrencies")),
                r.get("cursor"), _json_text(r.get("proxyCreatureIds")),
                _json_text(r.get("otherNames")), r.get("totalProbability"),
                r.get("sources"), _json_text(r),
            ), prov)

        # object_details.enUS
        doc = docs["object_details.enUS"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "object_id", "name", "type", "display_id", "size", "data_json",
            "quest_items_json", "sources", "raw_json",
        )
        for key in sorted(doc["objects"], key=lambda k: _int_id(k, "object_details.enUS.json")):
            r = doc["objects"][key]
            insert("object_details", cols, (
                _int_id(key, "object_details.enUS.json"), r.get("name"),
                r.get("type"), r.get("displayId"), r.get("size"),
                _json_text(r.get("data")), _json_text(r.get("questItems")),
                r.get("sources"), _json_text(r),
            ), prov)

        # flights (masters + routes)
        doc = docs["flights"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = ("npc_id", "node", "name", "sources", "raw_json")
        for key in sorted(doc["masters"], key=lambda k: _int_id(k, "flights.json")):
            r = doc["masters"][key]
            insert("flight_masters", cols, (
                _int_id(key, "flights.json"), r.get("node"), r.get("name"),
                r.get("sources"), _json_text(r),
            ), prov)
        cols = (
            "from_node", "to_node", "hops_json", "costs_json", "arrivals_json",
            "seconds_json", "sources", "raw_json",
        )
        for key in sorted(doc["routes"]):
            r = doc["routes"][key]
            from_s, sep, to_s = str(key).partition(">")
            if not sep:
                raise EglinkImportError(f"flights.json: malformed route key {key!r}")
            insert("flights", cols, (
                _int_id(from_s, "flights.json"), _int_id(to_s, "flights.json"),
                _json_text(r.get("hops")), _json_text(r.get("costs")),
                _json_text(r.get("arrivals")), _json_text(r.get("seconds")),
                r.get("sources"), _json_text(r),
            ), prov)

        # trainers (sparse, Q14)
        doc = docs["trainers"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "npc_id", "name", "trainer_type", "tradeskill", "last_seen",
            "positions_json", "services_json", "sources", "raw_json",
        )
        for key in sorted(doc["trainers"], key=lambda k: _int_id(k, "trainers.json")):
            r = doc["trainers"][key]
            insert("trainers", cols, (
                _int_id(key, "trainers.json"), r.get("name"), r.get("trainerType"),
                r.get("tradeskill"), r.get("lastSeen"),
                _json_text(r.get("positions")), _json_text(r.get("services")),
                r.get("sources"), _json_text(r),
            ), prov)

        # vendors (sparse, Q14)
        doc = docs["vendors"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "npc_id", "name", "repairs", "visits", "last_seen",
            "positions_json", "entries_json", "sources", "raw_json",
        )
        for key in sorted(doc["vendors"], key=lambda k: _int_id(k, "vendors.json")):
            r = doc["vendors"][key]
            repairs = r.get("repairs")
            insert("vendors", cols, (
                _int_id(key, "vendors.json"), r.get("name"),
                None if repairs is None else (1 if repairs else 0),
                r.get("visits"), r.get("lastSeen"),
                _json_text(r.get("positions")), _json_text(r.get("entries")),
                r.get("sources"), _json_text(r),
            ), prov)

        # npcs (four subcollections unified; sparse, Q14)
        doc = docs["npcs"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "kind", "id", "name", "last_seen", "side", "levels_json", "windows",
            "times", "positions_json", "interactions_json", "offers_json",
            "takes_json", "options_json", "sources", "raw_json",
        )
        for kind in ("npcs", "objects", "approached", "hidden"):
            for key in sorted(doc[kind], key=lambda k: _int_id(k, "npcs.json")):
                r = doc[kind][key]
                insert("npcs", cols, (
                    kind, _int_id(key, "npcs.json"), r.get("name"),
                    r.get("lastSeen"), r.get("side"), _json_text(r.get("levels")),
                    r.get("windows"), r.get("times"),
                    _json_text(r.get("positions")),
                    _json_text(r.get("interactions")), _json_text(r.get("offers")),
                    _json_text(r.get("takes")), _json_text(r.get("options")),
                    r.get("sources"), _json_text(r),
                ), prov)

        # loot (sources/kills/rolls; sparse, Q14)
        doc = docs["loot"]
        prov = _meta_prov(doc, retrieved, commit, build)
        cols = (
            "source_key", "kind", "source_id", "context", "windows", "items_json",
            "coins_json", "copper", "copper_windows", "currencies_json",
            "positions_json", "quests_json", "sources", "raw_json",
        )
        for key in sorted(doc["sources"]):
            r = doc["sources"][key]
            kind, source_id, context = _split_loot_key(key)
            insert("loot_sources", cols, (
                key, kind, source_id, context, r.get("windows"), _json_text(r.get("items")),
                _json_text(r.get("coins")), r.get("copper"),
                r.get("copperWindows"), _json_text(r.get("currencies")),
                _json_text(r.get("positions")), _json_text(r.get("quests")),
                r.get("sources"), _json_text(r),
            ), prov)
        cols = (
            "source_key", "kind", "source_id", "context", "deaths", "empty", "unknown",
            "levels_json", "quests_json", "sources", "raw_json",
        )
        for key in sorted(doc["kills"]):
            r = doc["kills"][key]
            kind, source_id, context = _split_loot_key(key)
            insert("loot_kills", cols, (
                key, kind, source_id, context, r.get("deaths"), r.get("empty"),
                r.get("unknown"), _json_text(r.get("levels")),
                _json_text(r.get("quests")), r.get("sources"), _json_text(r),
            ), prov)
        cols = (
            "source_key", "kind", "source_id", "context", "kills", "unconfirmed",
            "names_json", "items_json", "sources", "raw_json",
        )
        for key in sorted(doc["rolls"]):
            r = doc["rolls"][key]
            kind, source_id, context = _split_loot_key(key)
            insert("loot_rolls", cols, (
                key, kind, source_id, context, r.get("kills"), r.get("unconfirmed"),
                _json_text(r.get("names")), _json_text(r.get("items")),
                r.get("sources"), _json_text(r),
            ), prov)

        for table, columns in _INDEXES.items():
            for column in columns:
                conn.execute(
                    f"CREATE INDEX {_quoted('idx_' + table + '_' + column)} "
                    f"ON {_quoted(table)} ({_quoted(column)})"
                )

        meta_prov = (SOURCE, SOURCE_VERSION, commit, build, retrieved)
        meta_rows: list[tuple[str, str]] = [
            ("source", SOURCE),
            ("source_version", SOURCE_VERSION),
            ("source_commit", commit),
            ("target_build", build),
            ("retrieved_at", retrieved),
            ("license", str((snap["index"].get("license") or "CC BY 4.0"))),
            ("attribution", ATTRIBUTION),
            ("schemaVersion", str(snap["index"].get("schemaVersion", ""))),
            ("manifest_sha256", actual_manifest),
            ("expected_manifest_sha256", expected_manifest),
            ("datasets_present", str(len(DATASET_FILES))),
            ("index_datasets", str(len(snap["products"]))),
            ("tables", json.dumps(list(TABLES), ensure_ascii=False)),
            ("counts_json", json.dumps(counts, ensure_ascii=False, sort_keys=True)),
        ]
        for dataset in IMPORTED_DATASETS:
            entry = snap["products"][dataset]
            meta_rows.append((f"index_records:{dataset}", str(entry.get("records"))))
            meta_rows.append((f"index_last_collected_on:{dataset}", str(entry.get("lastCollectedOn"))))
            meta_rows.append((f"index_sources:{dataset}", str(entry.get("sources"))))
            collected = (docs[dataset].get("meta") or {}).get("collectedOn") or {}
            meta_rows.append((f"collected_on_first:{dataset}", str(collected.get("first"))))
            meta_rows.append((f"collected_on_last:{dataset}", str(collected.get("last"))))
            meta_rows.append((f"count:{dataset}", str(counts[dataset])))
        conn.executemany(
            f"INSERT INTO import_meta (key, value, {', '.join(_quoted(c) for c in ('source', 'source_version', 'source_commit', 'target_build', 'retrieved_at'))}) "
            f"VALUES (?, ?, {', '.join('?' * len(meta_prov))})",
            [(key, value, *meta_prov) for key, value in meta_rows],
        )
        conn.commit()
    except BaseException:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()
    os.replace(tmp_path, out_path)

    table_counts = {
        "quests": counts["quests.enUS"],
        "quest_scan": counts["quest_scan"],
        "creature_details": counts["creature_details.enUS"],
        "object_details": counts["object_details.enUS"],
        "flight_masters": len(docs["flights"]["masters"]),
        "flights": len(docs["flights"]["routes"]),
        "trainers": counts["trainers"],
        "vendors": counts["vendors"],
        "npcs": counts["npcs"],
        "loot_sources": len(docs["loot"]["sources"]),
        "loot_kills": len(docs["loot"]["kills"]),
        "loot_rolls": len(docs["loot"]["rolls"]),
    }
    return {
        "source": SOURCE,
        "source_version": SOURCE_VERSION,
        "source_commit": commit,
        "target_build": build,
        "retrieved_at": retrieved,
        "src_dir": str(snap["dir"]),
        "out_path": str(out_path),
        "manifest_sha256": actual_manifest,
        "datasets_present": len(DATASET_FILES),
        "counts": table_counts,
        "dataset_counts": counts,
    }


def default_out_path() -> Path:
    return Path(DEFAULT_OUT_PATH)
