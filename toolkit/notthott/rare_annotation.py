"""Headless importer for the pinned ForeverDB ``rarenpc`` annotation layer.

Slice 1 of ``docs/evidence/RARE-LAYER-BRIEF.md`` §4: build the community annotation of
414 rare-NPC IDs into a private SQLite outside the repo, labelled
``community:foreverdb`` with the ForeverDB commit and the client build.
This module is data-only — no UI, no map pins, no badge, no Ask strings.
Later slices (pin layer, NPC record row) consume the tables written here.

The source is the pinned ``forever.json`` artifact (gzipped at
``/home/ian/notthott-external/forever.json.gz``, the same file
``annot_foreverdb`` imports), commit
``c739c0abd6a98f0e31c386e0c980b3390ca6abd8``, data hash
``0c26da723291724e``.  Entry shape per ID is
``{"r": <2|4>, "lv": [min, max], "z": {map_id: count}, "i": [...]}``;
the artifact documents no field semantics beyond the brief's table, so
``lv``/``z``/``i`` are stored losslessly (``lv_json``/``z_json``/
``i_json``) without invented meanings, and ``r`` is stored as a column.
Evidence JSON per row records only join facts (booleans, ranks, counts,
oracle zone) — never world-layer text (no NPC/zone names, §8.2).

Outputs (all outside the repo; a write into the repo or a git worktree
is refused):

- ``rare_npc`` — exactly the curated 414 IDs with
  ``source``/``source_commit``/``target_build``/``retrieved_at`` and
  evidence JSON on every row.  The 92 Polestar rank 2/4 IDs that are
  not curated are **not** added (brief §4.7: an open decision).
- ``npc_rare_status`` — one row per oracle NPC (15,829 on the pinned
  oracle): ``rare_status`` is ``listed`` (in the 414) or ``not_listed``
  (absence from a curated list, **not** a "not rare" verdict, §8.9),
  with ``rare_src``/``rare_build`` on every row.
- ``rare_manifest`` — pin metadata key/value rows (commit, hashes,
  counts, denominator table, discrepancies).

Counts are validated against ``EXPECTED_COUNTS`` **before** any write;
on drift the build refuses and writes nothing (no partial table,
§4.4).  ``--dry-run`` prints the denominator table and writes nothing.
A rebuild on the unchanged pin (same commit/build/artifact sha/counts)
is a no-op: the existing file is left untouched (§4.5).

Measured-count correction vs the brief §2.2: the brief's Polestar
spawn number (366/414, hence 393/414 either-spawn and 21/414 none)
comes from its appendix SQL, which joins ``spawn`` **without** a
``kind`` filter.  Four listed IDs (1720, 1849, 10082, 10203) have only
``kind='object'`` spawn rows, so the NPC-kind count is 362/414, the
either-spawn count 391/414 and the no-spawn count 23/414.  The oracle
itself keys Polestar spawns by kind (``oracle._spawn_payload``), so
this importer counts ``kind='npc'`` spawns as the headline numbers
and also records the any-kind number (366) so the brief's figure
remains reproducible and the discrepancy is explicit, not hidden.
Everything else in the brief's denominator table reproduces exactly.

No client data or asset bytes are written to git; the repo carries
only this module, its tests, and the JSON manifest metadata (pin,
counts, hashes, the 414 IDs) produced by ``--manifest``.
"""

from __future__ import annotations

import gzip
import hashlib
import json
import os
import sqlite3
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable

LAYER = "community:foreverdb"
SOURCE = LAYER
SOURCE_COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
# Annotation target = served build pin.  Re-measured 2026-12-23 at the
# 71619 re-pin (see REMEASURE_NOTE): every count below was re-derived
# against the 71619 client export / existing oracle+world layers and
# matched the 71542 values exactly, so EXPECTED_COUNTS is unchanged in
# value but is now the 71619 measurement, not a carried-forward one.
TARGET_BUILD = "1.60.1.71619"
PREVIOUS_TARGET_BUILD = "1.60.1.71542"
# sbuild.build inside the pinned forever.json artifact: the build the
# annotation was mined at.  The artifact has not been re-issued for
# 71619 (same commit/hash), so target and artifact builds now differ
# deliberately; both are recorded in the manifest rather than the
# gate silently passing on either.
ARTIFACT_BUILD = "1.60.1.71542"
DATA_HASH = "0c26da723291724e"
META_BUILD = "2026-12-22"
# sha256 of the pinned forever.json.gz (same pin as annot_foreverdb).
EXPECTED_SHA256 = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
DEFAULT_SRC = "/home/ian/notthott-external/forever.json.gz"
DEFAULT_DATA_DIR = "/home/ian/notthott-data"
DEFAULT_OUT_NAME = "rare-annotation-c739c0ab.sqlite"
DEFAULT_CLIENT_DB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
DEFAULT_QUESTIE_DB = "/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite"
DEFAULT_POLESTAR_DB = "/home/ian/notthott-data/world-polestar-2026.12.1.sqlite"
DEFAULT_ORACLE_DB = "/home/ian/notthott-data/oracle-v1-2026-12-22.sqlite"
TOOL = "notthott rare-annotation (rare_annotation.py)"

# The brief §2.2 denominator table as reproduced against the pinned
# artifact/export, with the one correction documented in the module
# docstring (Polestar spawns counted on kind='npc' rows: 362, not the
# any-kind 366; either-spawn 391 and none 23 follow arithmetically).
# Re-derived 2026-12-23 at TARGET_BUILD 1.60.1.71619 (see
# REMEASURE_NOTE): values unchanged vs the 71542 measurement.
EXPECTED_COUNTS = {
    "rarenpc_total": 414,
    "r2": 129,
    "r4": 285,
    "in_polestar": 414,
    "polestar_rank_match": 414,
    "polestar_rank24_total": 506,
    "polestar_rank24_not_curated": 92,
    "in_questie": 374,
    "questie_with_spawns": 344,
    "in_questie_no_spawns": 30,
    "not_in_questie": 40,
    "polestar_spawn_npc_kind": 362,
    "polestar_spawn_any_kind": 366,
    "spawn_either": 391,
    "spawn_none": 23,
    "in_client_creature": 0,
    "in_oracle": 414,
    "oracle_total": 15829,
    "oracle_listed": 414,
    "oracle_not_listed": 15415,
    "oracle_nonzero_zone": 341,
    "oracle_zone_missing": 73,
    "zone_12": 5,
    "zone_44": 8,
    "zone_17": 25,
    "zone_331": 11,
}

DISCREPANCY_NOTE = (
    "RARE-LAYER-BRIEF §2.2 Polestar spawn counts (366/414 any-kind, "
    "393/414 either, 21/414 none) reproduce only without a spawn.kind "
    "filter; counting kind='npc' rows (as the oracle does) gives "
    "362/414, 391/414 and 23/414. Both are recorded; the npc-kind "
    "numbers are the headline counts."
)

# Dated re-measure record for the 71619 re-pin (brief §4.5: rebuild on
# 71619 re-measures and records drift rather than silently reusing).
# Measured 2026-12-23: joins re-derived against wowf-1.60.1.71619
# (Creature ID set identical to 71542: 190 IDs, 0 overlap change) and
# the existing oracle/world layers (a 71619-client oracle probe gave
# identical NPC id/name/zone sets, 15,829 rows).  Result: no count
# moved vs the 71542 manifest (414 total, 374 in Questie, 362/366
# Polestar spawns, 391 either-spawn, 23 none, 0 in client Creature,
# zones 5/8/25/11); the ID list is unchanged.  The only drift is the
# pin itself: target_build 1.60.1.71542 -> 1.60.1.71619, while the
# pinned artifact's sbuild remains 1.60.1.71542 (ARTIFACT_BUILD).
REMEASURE_NOTE = (
    "2026-12-23 re-measure at 1.60.1.71619: all counts re-derived "
    "against the 71619 client export and the existing oracle/world "
    "layers; no count moved vs the 1.60.1.71542 manifest (414 total, "
    "129 r=2 / 285 r=4, 374 in Questie, 362 npc-kind / 366 any-kind "
    "Polestar spawns, 391 either-spawn, 23 none, 0 in client "
    "Creature, 341 non-zero oracle zone, zones 12/44/17/331 = "
    "5/8/25/11, oracle 15,829). Creature ID set is identical between "
    "the 71542 and 71619 exports (190 IDs) and a 71619-client oracle "
    "probe reproduced the same NPC id/name/zone sets. Drift vs the "
    "previous manifest is the pin only: target_build "
    "1.60.1.71542 -> 1.60.1.71619; the pinned artifact's "
    "sbuild.build remains 1.60.1.71542."
)


class RareAnnotationError(ValueError):
    """The artifact or a join failed a gate; the build is refused."""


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
        raise RareAnnotationError(
            f"refusing to write the rare annotation sqlite into the repo "
            f"({resolved}); the private annotation DB lives outside the "
            f"repo (e.g. {DEFAULT_DATA_DIR}/{DEFAULT_OUT_NAME})"
        )
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise RareAnnotationError(
                f"refusing to write the rare annotation sqlite into a git "
                f"worktree ({resolved}); the private annotation DB lives "
                f"outside the repo"
            )


def _ro(path: str | Path, what: str) -> sqlite3.Connection:
    p = Path(path)
    if not p.is_file():
        raise RareAnnotationError(f"{what} database missing: {p}")
    return sqlite3.connect(f"file:{p}?mode=ro", uri=True)


def _has_table(conn: sqlite3.Connection, name: str) -> bool:
    return conn.execute(
        "SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (name,)
    ).fetchone() is not None


def load_rarenpc(src: str | Path) -> tuple[dict[int, dict[str, Any]], dict[str, Any], str]:
    """Load and gate the pinned artifact; return (entries, meta, sha256).

    Accepts the gzipped artifact or a plain JSON file.  Gates before
    any join/write: ``meta.hash``/``meta.build``/``meta.counts.rarenpc``,
    ``sbuild.build`` equals the artifact build (:data:`ARTIFACT_BUILD`;
    the build the annotation was mined at, which may differ from the
    served :data:`TARGET_BUILD` after a re-pin — see
    :data:`REMEASURE_NOTE`), ``rarenpc`` entry shapes
    (``r`` in {2, 4}, ``lv`` a 2-list of ints, ``z`` an object,
    ``i`` a list), and unique positive integer IDs.
    """
    src_path = Path(src)
    if not src_path.is_file():
        raise RareAnnotationError(f"foreverdb artifact missing: {src_path}")
    file_sha256 = _sha256_of(src_path)
    try:
        if src_path.suffix == ".gz":
            with gzip.open(src_path, "rt", encoding="utf-8") as fh:
                payload = json.load(fh)
        else:
            payload = json.loads(src_path.read_text(encoding="utf-8"))
    except (OSError, EOFError, UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise RareAnnotationError(
            f"cannot read {src_path} as JSON: {exc}"
        ) from exc
    if not isinstance(payload, dict):
        raise RareAnnotationError(
            f"malformed foreverdb artifact {src_path}: top level is "
            f"{type(payload).__name__}, expected a JSON object"
        )
    meta = payload.get("meta")
    if not isinstance(meta, dict):
        raise RareAnnotationError(
            "malformed foreverdb artifact: 'meta' is missing or not an object"
        )
    if str(meta.get("hash", "")) != DATA_HASH:
        raise RareAnnotationError(
            f"meta.hash mismatch: expected {DATA_HASH}, "
            f"artifact says {meta.get('hash')!r}"
        )
    if str(meta.get("build", "")) != META_BUILD:
        raise RareAnnotationError(
            f"meta.build mismatch: expected {META_BUILD}, "
            f"artifact says {meta.get('build')!r}"
        )
    counts_meta = meta.get("counts") if isinstance(meta.get("counts"), dict) else {}
    declared = counts_meta.get("rarenpc")
    node = payload.get("rarenpc")
    if not isinstance(node, dict):
        raise RareAnnotationError(
            "malformed foreverdb artifact: 'rarenpc' is missing or not an object"
        )
    if declared != len(node):
        raise RareAnnotationError(
            f"meta.counts.rarenpc mismatch: artifact declares {declared!r}, "
            f"table holds {len(node)} entries"
        )
    sbuild = payload.get("sbuild") if isinstance(payload.get("sbuild"), dict) else {}
    if str(sbuild.get("build", "")) != ARTIFACT_BUILD:
        raise RareAnnotationError(
            f"sbuild.build mismatch: expected {ARTIFACT_BUILD}, "
            f"artifact says {sbuild.get('build')!r}"
        )
    entries: dict[int, dict[str, Any]] = {}
    for key, value in node.items():
        try:
            nid = int(key)
        except (TypeError, ValueError) as exc:
            raise RareAnnotationError(
                f"rarenpc key {key!r} is not an integer ID"
            ) from exc
        if nid <= 0 or nid in entries:
            raise RareAnnotationError(f"rarenpc key {key!r} is not a unique positive ID")
        if not isinstance(value, dict):
            raise RareAnnotationError(
                f"rarenpc entry {nid} is not an object: {type(value).__name__}"
            )
        r = value.get("r")
        if r not in (2, 4):
            raise RareAnnotationError(f"rarenpc entry {nid}: r={r!r}, expected 2 or 4")
        lv = value.get("lv")
        if not (isinstance(lv, list) and len(lv) == 2
                and all(isinstance(v, int) and not isinstance(v, bool) for v in lv)):
            raise RareAnnotationError(f"rarenpc entry {nid}: lv={lv!r}, expected [min, max] ints")
        # 'i'/'z' (and the rarer 'n'/'gap') are optional in the pinned
        # artifact (414 entries use six distinct shapes); when present
        # they must be a list/object, when absent they store empty.
        if "z" in value and not isinstance(value["z"], dict):
            raise RareAnnotationError(f"rarenpc entry {nid}: z is not an object")
        if "i" in value and not isinstance(value["i"], list):
            raise RareAnnotationError(f"rarenpc entry {nid}: i is not a list")
        entries[nid] = value
    return entries, meta, file_sha256


def compute_counts(
    entries: dict[int, dict[str, Any]],
    *,
    client_ids: Iterable[int],
    questie_has_spawns: dict[int, bool],
    questie_ids: Iterable[int],
    polestar_rank: dict[int, Any],
    polestar_spawn_npc_ids: Iterable[int],
    polestar_spawn_any_ids: Iterable[int],
    oracle_zone: dict[int, Any],
    oracle_ids: Iterable[int],
    watch_zones: Iterable[int] = (12, 44, 17, 331),
) -> dict[str, Any]:
    """Pure denominator computation over the joins (no I/O, no names)."""
    ids = set(entries)
    client = set(client_ids)
    questie = set(questie_ids)
    spawn_npc = set(polestar_spawn_npc_ids)
    spawn_any = set(polestar_spawn_any_ids)
    oracle = set(oracle_ids)
    counts: dict[str, Any] = {
        "rarenpc_total": len(ids),
        "r2": sum(1 for e in entries.values() if e["r"] == 2),
        "r4": sum(1 for e in entries.values() if e["r"] == 4),
        "in_polestar": sum(1 for i in ids if i in polestar_rank),
        "polestar_rank_match": sum(
            1 for i, e in entries.items() if polestar_rank.get(i) == e["r"]),
        "polestar_rank24_total": sum(
            1 for v in polestar_rank.values() if v in (2, 4)),
        "polestar_rank24_not_curated": sum(
            1 for i, v in polestar_rank.items() if v in (2, 4) and i not in ids),
        "in_questie": len(ids & questie),
        "questie_with_spawns": sum(
            1 for i in ids if questie_has_spawns.get(i)),
        "in_questie_no_spawns": sum(
            1 for i in ids & questie if not questie_has_spawns.get(i)),
        "not_in_questie": len(ids - questie),
        "polestar_spawn_npc_kind": len(ids & spawn_npc),
        "polestar_spawn_any_kind": len(ids & spawn_any),
        "in_client_creature": len(ids & client),
        "in_oracle": len(ids & oracle),
        "oracle_total": len(oracle),
        "oracle_listed": len(ids & oracle),
        "oracle_not_listed": len(oracle - ids),
        "oracle_nonzero_zone": sum(
            1 for i in ids & oracle if oracle_zone.get(i) not in (None, 0)),
        "oracle_zone_missing": sum(
            1 for i in ids & oracle if oracle_zone.get(i) in (None, 0)),
    }
    counts["spawn_either"] = sum(
        1 for i in ids if questie_has_spawns.get(i) or i in spawn_npc)
    counts["spawn_none"] = counts["rarenpc_total"] - counts["spawn_either"]
    for zone in watch_zones:
        counts[f"zone_{zone}"] = sum(
            1 for i in ids & oracle if oracle_zone.get(i) == zone)
    return counts


def check_closure(counts: dict[str, Any]) -> list[str]:
    """Arithmetic closure of the denominator table; [] means it closes."""
    problems: list[str] = []

    def closes(label: str, lhs: Any, rhs: Any) -> None:
        if lhs != rhs:
            problems.append(f"{label}: {lhs!r} != {rhs!r}")

    closes("r2+r4", counts.get("r2", 0) + counts.get("r4", 0),
           counts.get("rarenpc_total"))
    closes("questie_with_spawns+in_questie_no_spawns",
           counts.get("questie_with_spawns", 0) + counts.get("in_questie_no_spawns", 0),
           counts.get("in_questie"))
    closes("in_questie+not_in_questie",
           counts.get("in_questie", 0) + counts.get("not_in_questie", 0),
           counts.get("rarenpc_total"))
    closes("spawn_either+spawn_none",
           counts.get("spawn_either", 0) + counts.get("spawn_none", 0),
           counts.get("rarenpc_total"))
    closes("oracle_listed+oracle_not_listed",
           counts.get("oracle_listed", 0) + counts.get("oracle_not_listed", 0),
           counts.get("oracle_total"))
    closes("oracle_nonzero_zone+oracle_zone_missing",
           counts.get("oracle_nonzero_zone", 0) + counts.get("oracle_zone_missing", 0),
           counts.get("in_oracle"))
    return problems


def validate_counts(
    counts: dict[str, Any],
    expected: dict[str, Any],
) -> list[str]:
    """Drift vs the pinned EXPECTED_COUNTS, plus arithmetic closure."""
    problems = check_closure(counts)
    for key in sorted(expected):
        if counts.get(key) != expected[key]:
            problems.append(f"{key}: expected {expected[key]!r}, measured {counts.get(key)!r}")
    return problems


def denominator_table(counts: dict[str, Any]) -> list[tuple[str, Any]]:
    """(label, value) rows for the dry-run printout, in brief order."""
    total = counts.get("rarenpc_total")
    rows = [
        ("rarenpc entries (unique IDs)", counts.get("rarenpc_total")),
        ("r=2 / r=4", f"{counts.get('r2')} / {counts.get('r4')}"),
        ("in world:polestar.npc", counts.get("in_polestar")),
        ("polestar rank == rarenpc r", counts.get("polestar_rank_match")),
        ("polestar rank 2/4 total", counts.get("polestar_rank24_total")),
        ("rank 2/4 not curated (excluded)", counts.get("polestar_rank24_not_curated")),
        ("in world:questie.npcs", counts.get("in_questie")),
        ("questie with spawn text", counts.get("questie_with_spawns")),
        ("in questie, no spawn text", counts.get("in_questie_no_spawns")),
        ("not in questie", counts.get("not_in_questie")),
        ("polestar spawn rows (kind='npc')", counts.get("polestar_spawn_npc_kind")),
        ("polestar spawn rows (any kind; brief §2.2 figure)",
         counts.get("polestar_spawn_any_kind")),
        ("spawn rows in questie or polestar(npc)", counts.get("spawn_either")),
        ("no spawn rows anywhere", counts.get("spawn_none")),
        ("in client export Creature", counts.get("in_client_creature")),
        ("in oracle npcs", counts.get("in_oracle")),
        ("oracle npcs total", counts.get("oracle_total")),
        ("oracle listed / not_listed",
         f"{counts.get('oracle_listed')} / {counts.get('oracle_not_listed')}"),
        ("oracle non-zero zone", counts.get("oracle_nonzero_zone")),
        ("oracle zone 0/None", counts.get("oracle_zone_missing")),
    ]
    for zone in (12, 44, 17, 331):
        rows.append((f"listed in oracle zone {zone}", counts.get(f"zone_{zone}")))
    rows.append(("denominator for every count above", total))
    return rows


def _load_joins(
    *,
    client_db: str | Path,
    questie_db: str | Path,
    polestar_db: str | Path,
    oracle_db: str | Path,
) -> dict[str, Any]:
    joins: dict[str, Any] = {}
    conn = _ro(client_db, "client export")
    try:
        if not _has_table(conn, "Creature"):
            raise RareAnnotationError("client export has no Creature table")
        joins["client_ids"] = {r[0] for r in conn.execute("SELECT ID FROM Creature")}
    finally:
        conn.close()

    conn = _ro(questie_db, "world:questie")
    try:
        if not _has_table(conn, "npcs"):
            raise RareAnnotationError("world:questie db has no npcs table")
        questie_ids: set[int] = set()
        has_spawns: dict[int, bool] = {}
        for nid, spawns in conn.execute("SELECT id, spawns FROM npcs"):
            questie_ids.add(int(nid))
            # Brief §2.2 query semantics: spawns IS NOT NULL AND spawns <> ''.
            has_spawns[int(nid)] = spawns is not None and spawns != ""
        joins["questie_ids"] = questie_ids
        joins["questie_has_spawns"] = has_spawns
    finally:
        conn.close()

    conn = _ro(polestar_db, "world:polestar")
    try:
        for table in ("npc", "spawn"):
            if not _has_table(conn, table):
                raise RareAnnotationError(f"world:polestar db has no {table} table")
        joins["polestar_rank"] = {
            int(i): rank for i, rank in conn.execute("SELECT id, rank FROM npc")}
        joins["polestar_spawn_npc_ids"] = {
            int(r[0]) for r in conn.execute(
                "SELECT DISTINCT id FROM spawn WHERE kind='npc'")}
        joins["polestar_spawn_any_ids"] = {
            int(r[0]) for r in conn.execute("SELECT DISTINCT id FROM spawn")}
    finally:
        conn.close()

    conn = _ro(oracle_db, "oracle")
    try:
        if not _has_table(conn, "npcs"):
            raise RareAnnotationError("oracle db has no npcs table")
        oracle_zone: dict[int, Any] = {}
        for nid, zone in conn.execute("SELECT id, zone FROM npcs"):
            oracle_zone[int(nid)] = zone
        joins["oracle_zone"] = oracle_zone
        joins["oracle_ids"] = set(oracle_zone)
    finally:
        conn.close()
    return joins


def _canon(value: Any) -> str:
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def _evidence_for(
    nid: int,
    entry: dict[str, Any],
    joins: dict[str, Any],
) -> dict[str, Any]:
    rank = joins["polestar_rank"].get(nid)
    zone = joins["oracle_zone"].get(nid)
    ev = {
        "in_polestar": nid in joins["polestar_rank"],
        "polestar_rank": rank,
        "rank_match": rank == entry["r"],
        "in_questie": nid in joins["questie_ids"],
        "questie_has_spawns": bool(joins["questie_has_spawns"].get(nid)),
        "polestar_has_spawn_npc_kind": nid in joins["polestar_spawn_npc_ids"],
        "polestar_has_spawn_any_kind": nid in joins["polestar_spawn_any_ids"],
        "any_spawn": bool(joins["questie_has_spawns"].get(nid))
        or nid in joins["polestar_spawn_npc_ids"],
        "in_client_creature": nid in joins["client_ids"],
        "oracle_present": nid in joins["oracle_zone"],
        "oracle_zone": zone if zone not in (None, 0) else None,
    }
    # Optional artifact keys ('n'/'gap' on a few entries) are stored
    # losslessly in evidence; their semantics are not invented here.
    for extra in ("n", "gap"):
        if extra in entry:
            ev[f"artifact_{extra}"] = entry[extra]
    return ev


def build_manifest(
    *,
    entries: dict[int, dict[str, Any]],
    meta: dict[str, Any],
    source_sha256: str,
    counts: dict[str, Any],
    retrieved_at: str,
    source_commit: str = SOURCE_COMMIT,
    target_build: str = TARGET_BUILD,
) -> dict[str, Any]:
    """Repo-carried manifest metadata: pin, counts, hashes, the 414 IDs."""
    return {
        "layer": LAYER,
        "source": SOURCE,
        "source_commit": source_commit,
        "release_tag_hint": "see annot_foreverdb.RELEASE_TAG",
        "data_hash": str(meta.get("hash", DATA_HASH)),
        "meta_build": str(meta.get("build", META_BUILD)),
        "target_build": target_build,
        "artifact_build": ARTIFACT_BUILD,
        "previous_target_build": PREVIOUS_TARGET_BUILD,
        "source_sha256": source_sha256,
        "retrieved_at": retrieved_at,
        "tool": TOOL,
        "counts": counts,
        "denominators": [
            {"label": label, "value": value}
            for label, value in denominator_table(counts)
        ],
        "discrepancy_note": DISCREPANCY_NOTE,
        "remeasure_note": REMEASURE_NOTE,
        "caveats": [
            "community annotation, not client data",
            f"not_listed is not 'not rare': the "
            f"{counts.get('rarenpc_total')} are curated, not exhaustive",
            f"{counts.get('polestar_rank24_not_curated')} Polestar rank 2/4 "
            f"IDs are not curated and are excluded",
        ],
        "ids": sorted(entries),
    }


def _existing_pin_matches(out: Path, *, source_sha256: str, counts: dict[str, Any],
                            source_commit: str, target_build: str) -> bool:
    if not out.is_file():
        return False
    try:
        conn = sqlite3.connect(f"file:{out}?mode=ro", uri=True)
        try:
            if not _has_table(conn, "rare_manifest"):
                return False
            meta = dict(conn.execute("SELECT key, value FROM rare_manifest"))
        finally:
            conn.close()
    except sqlite3.Error:
        return False
    if meta.get("source_sha256") != source_sha256:
        return False
    if meta.get("source_commit") != source_commit:
        return False
    if meta.get("target_build") != target_build:
        return False
    try:
        return json.loads(meta.get("counts_json", "")) == counts
    except (TypeError, json.JSONDecodeError):
        return False


def build_rare_annotation(
    src: str | Path,
    out: str | Path,
    *,
    client_db: str | Path,
    questie_db: str | Path,
    polestar_db: str | Path,
    oracle_db: str | Path,
    source_commit: str | None = None,
    expected_sha256: str | None = EXPECTED_SHA256,
    expected_counts: dict[str, Any] | None = None,
    retrieved_at: str | None = None,
    dry_run: bool = False,
    manifest_out: str | Path | None = None,
) -> dict[str, Any]:
    """Build (or, with ``dry_run``, only measure) the annotation sqlite.

    Gates run before any write: artifact sha256 (when given), meta /
    shape gates in :func:`load_rarenpc`, then the denominator counts
    must close arithmetically and match ``expected_counts`` (default
    :data:`EXPECTED_COUNTS`).  On any drift a
    :class:`RareAnnotationError` is raised and nothing is written —
    an existing output file is left untouched.  A rebuild on the
    unchanged pin returns ``noop=True`` and writes nothing new.
    """
    src_path = Path(src)
    out_path = Path(out)
    entries, meta, file_sha256 = load_rarenpc(src_path)
    if expected_sha256 and file_sha256 != expected_sha256:
        raise RareAnnotationError(
            f"sha256 mismatch for {src_path}: expected {expected_sha256}, "
            f"file hashes to {file_sha256}"
        )
    commit = source_commit or SOURCE_COMMIT
    expected = dict(expected_counts) if expected_counts is not None else dict(EXPECTED_COUNTS)
    joins = _load_joins(
        client_db=client_db, questie_db=questie_db,
        polestar_db=polestar_db, oracle_db=oracle_db)
    counts = compute_counts(entries, **joins)
    problems = validate_counts(counts, expected)
    if problems:
        if dry_run:
            # §4.4: a dry-run always prints the denominator table, then
            # exits nonzero (via this raise) on any count drift.
            for label, value in denominator_table(counts):
                print(f"{label}: {value}")
        raise RareAnnotationError(
            "rare annotation counts drifted; refusing to write:\n"
            + "\n".join(f"  - {p}" for p in problems)
        )
    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()
    report: dict[str, Any] = {
        "layer": LAYER,
        "source": SOURCE,
        "source_commit": commit,
        "target_build": TARGET_BUILD,
        "artifact_build": ARTIFACT_BUILD,
        "data_hash": str(meta.get("hash", DATA_HASH)),
        "meta_build": str(meta.get("build", META_BUILD)),
        "source_sha256": file_sha256,
        "retrieved_at": retrieved,
        "counts": counts,
        "denominators": [
            {"label": label, "value": value}
            for label, value in denominator_table(counts)
        ],
        "dry_run": dry_run,
        "noop": False,
        "out_path": str(out_path),
    }
    if dry_run:
        return report
    _refuse_repo_write(out_path)
    if _existing_pin_matches(
        out_path, source_sha256=file_sha256, counts=counts,
        source_commit=commit, target_build=TARGET_BUILD,
    ):
        report["noop"] = True
        # Keep the originally recorded retrieved_at in the report.
        try:
            conn = sqlite3.connect(f"file:{out_path}?mode=ro", uri=True)
            try:
                row = conn.execute(
                    "SELECT value FROM rare_manifest WHERE key='retrieved_at'"
                ).fetchone()
                if row:
                    report["retrieved_at"] = row[0]
            finally:
                conn.close()
        except sqlite3.Error:
            pass
        return report

    manifest = build_manifest(
        entries=entries, meta=meta, source_sha256=file_sha256,
        counts=counts, retrieved_at=retrieved, source_commit=commit)
    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out_path.with_name(out_path.name + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()
    conn = sqlite3.connect(str(tmp_path))
    try:
        with conn:
            conn.execute(
                "CREATE TABLE rare_npc ("
                " id INTEGER PRIMARY KEY,"
                " source TEXT NOT NULL,"
                " source_commit TEXT NOT NULL,"
                " target_build TEXT NOT NULL,"
                " label TEXT NOT NULL,"
                " retrieved_at TEXT NOT NULL,"
                " r INTEGER NOT NULL,"
                " lv_json TEXT NOT NULL,"
                " z_json TEXT NOT NULL,"
                " i_json TEXT NOT NULL,"
                " evidence_json TEXT NOT NULL)"
            )
            conn.execute(
                "CREATE TABLE npc_rare_status ("
                " id INTEGER PRIMARY KEY,"
                " rare_status TEXT NOT NULL,"
                " rare_src TEXT NOT NULL,"
                " rare_build TEXT NOT NULL)"
            )
            conn.execute(
                "CREATE TABLE rare_manifest (key TEXT PRIMARY KEY, value TEXT)"
            )
            rare_rows = [
                (
                    nid, SOURCE, commit, TARGET_BUILD, "rare", retrieved,
                    entries[nid]["r"],
                    _canon(entries[nid].get("lv")),
                    _canon(entries[nid].get("z", {})),
                    _canon(entries[nid].get("i", [])),
                    _canon(_evidence_for(nid, entries[nid], joins)),
                )
                for nid in sorted(entries)
            ]
            conn.executemany(
                "INSERT INTO rare_npc VALUES (?,?,?,?,?,?,?,?,?,?,?)", rare_rows)
            status_rows = [
                (nid, "listed" if nid in entries else "not_listed",
                 SOURCE, TARGET_BUILD)
                for nid in sorted(joins["oracle_ids"])
            ]
            conn.executemany(
                "INSERT INTO npc_rare_status VALUES (?,?,?,?)", status_rows)
            meta_rows = {
                "layer": LAYER,
                "source": SOURCE,
                "source_commit": commit,
                "target_build": TARGET_BUILD,
                "artifact_build": ARTIFACT_BUILD,
                "previous_target_build": PREVIOUS_TARGET_BUILD,
                "data_hash": str(meta.get("hash", DATA_HASH)),
                "meta_build": str(meta.get("build", META_BUILD)),
                "source_sha256": file_sha256,
                "retrieved_at": retrieved,
                "tool": TOOL,
                "counts_json": _canon(counts),
                "manifest_json": _canon(manifest),
                "discrepancy_note": DISCREPANCY_NOTE,
                "remeasure_note": REMEASURE_NOTE,
            }
            conn.executemany(
                "INSERT INTO rare_manifest VALUES (?,?)",
                sorted(meta_rows.items()))
    except BaseException:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()
    os.replace(tmp_path, out_path)
    report["manifest_path"] = None
    if manifest_out is not None:
        # A JSON manifest (pin metadata + counts + IDs, no data bytes)
        # may be written inside the repo as the committed deliverable;
        # only the sqlite output is refused repository writes above.
        mpath = Path(manifest_out)
        mpath.parent.mkdir(parents=True, exist_ok=True)
        mpath.write_text(
            json.dumps(manifest, indent=2, sort_keys=True) + "\n",
            encoding="utf-8")
        report["manifest_path"] = str(mpath)
    return report


def default_out_path(data_dir: str = DEFAULT_DATA_DIR) -> Path:
    return Path(data_dir) / DEFAULT_OUT_NAME
