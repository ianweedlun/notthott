"""Private importer for the ForeverDB addon merged database.

Reads one pinned ``forever.json.gz`` artifact (``foreverfraddons/forever-db``
release ``v2026.12.22.302``, commit
``c739c0abd6a98f0e31c386e0c980b3390ca6abd8``, data hash
``0c26da723291724e``) from outside the repo, verifies the file sha256 and
the in-artifact ``meta.hash`` / ``meta.build``, and writes a private
SQLite database outside the repo
(``/home/ian/notthott-data/annot-foreverdb-c739c0ab.sqlite`` by default).
No ForeverDB data files and no built sqlite are ever committed to git; see
``THIRD_PARTY-NOTICES.md`` for the GPL-3.0 merged data / CC BY-SA 4.0 Drop
Tables / MIT parts attribution and the Kovarel exclusion.

This is an *annotation* layer (``annot:foreverdb-addon``), never an oracle
and never a world base (``docs/evidence/DEEP-SPIKE-FOREVERDB-ADDON.md`` §12): it imports
ONLY the named delta subset — drops with their ``seen``/``seenr`` sample
sizes, prices, disenchant mapping, trainers/professions, flight times,
Legacy, and reputation tables (``rep*`` minus ``kovrep``), plus ``qtext``
stored as a text annotation only (never primary text). Kovarel tables are
excluded entirely (their permission was given to the ForeverDB project,
not to us), as are ``kxp``/``gold``/``skin`` per the import card. The
client-extract duplicate tables (``crit``/``ctree``/``area``/``taxi``/
``iset``/``bpet``/``toy``/``spell`` …) are NOT imported: the client export
stays tier 0.

The artifact carries no JSON Schema and no field names (positional arrays
keyed by string IDs), so rows are stored losslessly and without invented
field semantics: one row per top-level key, ``entity_key`` + the verbatim
``value_json``. Provenance-first, per repo convention: every row carries
``layer='annot:foreverdb-addon'`` (also mirrored as ``source``),
``source_commit``, ``data_hash``, ``build`` (artifact ``meta.build``),
``target_build`` (the client build the artifact targets, from
``sbuild.build``/``legacy.build`` when present), ``retrieved_at``, and the
per-entity ``src`` badge/mask where the artifact records one (``src`` is a
per-entry bitmask for ``item``/``npc``/``obj``/``quest`` only; it says
which sources had *an* entry for that ID, never which source supplied a
field — source is not recorded per field). ``drop`` rows also carry their
``seen``/``seenr`` sample sizes (``seen_json``/``seenr_json``, NULL when
absent). Gates (sha256, ``meta.hash``/``meta.build``, subset table shapes)
run before any write; a malformed file refuses and leaves no database.
The output is built in a temp file beside the target and atomically
replaced, so a re-run on the same artifact (same ``retrieved_at``)
produces the same logical database.

Stdlib only (``gzip`` + ``json`` + ``sqlite3``), like ``world_polestar``.
"""

from __future__ import annotations

import gzip
import hashlib
import json
import os
import sqlite3
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

LAYER = "annot:foreverdb-addon"
SOURCE = LAYER
SOURCE_COMMIT = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
RELEASE_TAG = "v2026.12.22.302"
DATA_HASH = "0c26da723291724e"
META_BUILD = "2026-12-22"
TARGET_BUILD = "1.60.1.71542"
EXPECTED_SHA256 = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
DEFAULT_SRC = "/home/ian/notthott-external/forever.json.gz"
DEFAULT_DATA_DIR = "/home/ian/notthott-data"
DEFAULT_OUT_NAME = "annot-foreverdb-c739c0ab.sqlite"

# The named delta subset (spike §12 / smallest first slice), in card order.
# Reputation tables additionally expand dynamically: any other top-level
# ``rep*`` table present in the artifact is imported too (see
# ``resolve_subset_tables``), minus the excluded names below.
BASE_SUBSET_TABLES = (
    "drop",
    "seen",
    "seenr",
    "iprice",
    "vp",
    "vlim",
    "rprice",
    "idis",
    "dloot",
    "drule",
    "trainer",
    "tspell",
    "prank",
    "ptrn",
    "recipe",
    "skt",
    "sla",
    "smake",
    "rmade",
    "gnode",
    "ftime",
    "ftimeEst",
    "tcost",
    "legacy",
    "lcrit",
    "explore",
    "qrep",
    "nrep",
    "krep",
    "repitem",
    "repkill",
    "repnpc",
    "repquest",
    "qtext",
)

# Never imported, even when a name would otherwise match the subset or a
# ``rep*`` expansion: the Kovarel reputation table (permission given to
# the ForeverDB project, not to us) and the card-excluded kill-economy
# tables. Any other ``kov*`` table is likewise excluded (see
# ``resolve_subset_tables``).
EXCLUDED_TABLES = frozenset({"kovrep", "kxp", "gold", "skin"})

# Top-level keys that are not data tables (163 top-level keys = 160 data
# tables + these three, for the pinned artifact).
NON_DATA_KEYS = frozenset({"meta", "loc", "src"})

# Tables whose ``entity_key`` is unambiguously an ID of one entity kind
# (per spike §1/§3 table descriptions). For these, the scalar ``src_mask``
# is that kind's mask even when the same numeric ID also exists in another
# entity table's ``src`` block; ``src_masks_json`` still records every hit.
# Tables not listed here (spell/skill/node/loot-keyed and mixed tables)
# keep the generic rule: a single hit fills the scalars, multiple hits
# leave them NULL rather than guessing.
TABLE_ENTITY_KIND = {
    "drop": "item",
    "seen": "item",
    "seenr": "item",
    "iprice": "item",
    "vp": "item",
    "vlim": "item",
    "rprice": "item",
    "idis": "item",
    "rmade": "item",
    "repitem": "item",
    "trainer": "npc",
    "nrep": "npc",
    "krep": "npc",
    "repnpc": "npc",
    "qrep": "quest",
    "qtext": "quest",
    "repquest": "quest",
}

# ``src`` entity tables that carry per-entry source bitmasks.
SRC_ENTITY_KINDS = ("item", "npc", "obj", "quest")

PROVENANCE_COLUMNS = (
    "layer TEXT NOT NULL, source TEXT NOT NULL, source_commit TEXT NOT NULL, "
    "data_hash TEXT NOT NULL, build TEXT NOT NULL, target_build TEXT NOT NULL, "
    "retrieved_at TEXT NOT NULL, src_mask INTEGER, src_entity TEXT, "
    "src_masks_json TEXT, src_badge TEXT"
)
PROVENANCE_NAMES = (
    "layer",
    "source",
    "source_commit",
    "data_hash",
    "build",
    "target_build",
    "retrieved_at",
    "src_mask",
    "src_entity",
    "src_masks_json",
    "src_badge",
)


class ForeverDBImportError(ValueError):
    """The artifact failed a gate (sha256, meta, shape); import refused."""


def resolve_subset_tables(payload: dict[str, Any]) -> list[str]:
    """The subset tables to import from ``payload``, in deterministic order.

    The named base subset (only tables actually present), plus any other
    ``rep*`` reputation table present, minus the excluded names and any
    Kovarel (``kov*``) table.
    """
    tables: list[str] = []
    for name in BASE_SUBSET_TABLES:
        if name in payload and name not in EXCLUDED_TABLES and name not in tables:
            tables.append(name)
    for name in sorted(payload):
        if (
            name.startswith("rep")
            and name not in EXCLUDED_TABLES
            and "kov" not in name.lower()
            and name not in tables
        ):
            tables.append(name)
    return tables


def census(payload: dict[str, Any]) -> dict[str, Any]:
    """Table census over the artifact's data tables (all but meta/loc/src)."""
    counts: dict[str, int] = {}
    for name in sorted(payload):
        if name in NON_DATA_KEYS:
            continue
        value = payload[name]
        counts[name] = len(value) if isinstance(value, (dict, list, str)) else 0
    empty = sorted(name for name, count in counts.items() if count == 0)
    return {
        "data_tables": len(counts),
        "non_empty": len(counts) - len(empty),
        "empty": empty,
        "counts": counts,
    }


def _sha256_of(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _repo_root() -> Path:
    # toolkit/notthott/annot_foreverdb.py -> repo root is two levels up.
    return Path(__file__).resolve().parents[2]


def _refuse_repo_write(out_path: Path) -> None:
    resolved = out_path.resolve()
    repo = _repo_root()
    if resolved == repo or repo in resolved.parents:
        raise ForeverDBImportError(
            f"refusing to write the annot:foreverdb-addon sqlite into the repo "
            f"({resolved}); the private annotation DB lives outside the repo "
            f"(e.g. {DEFAULT_DATA_DIR}/{DEFAULT_OUT_NAME})"
        )
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise ForeverDBImportError(
                f"refusing to write the annot:foreverdb-addon sqlite into a git "
                f"worktree ({resolved}); the private annotation DB lives "
                f"outside the repo"
            )


def _load_payload(src_path: Path) -> dict[str, Any]:
    try:
        with gzip.open(src_path, "rt", encoding="utf-8") as fh:
            payload = json.load(fh)
    except FileNotFoundError as exc:
        raise ForeverDBImportError(f"foreverdb artifact missing: {src_path}") from exc
    except (OSError, EOFError, UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise ForeverDBImportError(
            f"cannot read {src_path} as gzipped JSON: {exc}"
        ) from exc
    if not isinstance(payload, dict):
        raise ForeverDBImportError(
            f"malformed foreverdb artifact {src_path}: top level is "
            f"{type(payload).__name__}, expected a JSON object"
        )
    return payload


def _validate_payload(
    payload: dict[str, Any],
    *,
    expected_data_hash: str,
    expected_build: str,
) -> tuple[list[str], dict[str, Any]]:
    """Gate the payload's meta and subset shapes before any write."""
    meta = payload.get("meta")
    if not isinstance(meta, dict):
        raise ForeverDBImportError(
            "malformed foreverdb artifact: 'meta' is missing or not an object"
        )
    data_hash = str(meta.get("hash", ""))
    if data_hash != expected_data_hash:
        raise ForeverDBImportError(
            f"meta.hash mismatch: expected {expected_data_hash}, "
            f"artifact says {data_hash!r}"
        )
    meta_build = str(meta.get("build", ""))
    if meta_build != expected_build:
        raise ForeverDBImportError(
            f"meta.build mismatch: expected {expected_build}, "
            f"artifact says {meta_build!r}"
        )
    tables = resolve_subset_tables(payload)
    if not tables:
        raise ForeverDBImportError(
            "malformed foreverdb artifact: none of the named subset tables "
            f"({list(BASE_SUBSET_TABLES)}) are present"
        )
    for name in tables:
        value = payload[name]
        if not isinstance(value, dict):
            raise ForeverDBImportError(
                f"malformed foreverdb artifact: subset table {name!r} is "
                f"{type(value).__name__}, expected an object keyed by string IDs"
            )
        for key in value:
            if not isinstance(key, str):
                raise ForeverDBImportError(
                    f"malformed foreverdb artifact: subset table {name!r} has a "
                    f"non-string key {key!r}"
                )
    src = payload.get("src", {})
    if src is not None and not isinstance(src, dict):
        raise ForeverDBImportError(
            "malformed foreverdb artifact: 'src' is not an object"
        )
    return tables, meta


def _target_build(payload: dict[str, Any]) -> str:
    for key in ("sbuild", "legacy"):
        node = payload.get(key)
        if isinstance(node, dict) and node.get("build"):
            return str(node["build"])
    return TARGET_BUILD


def _src_lookup(payload: dict[str, Any]) -> tuple[dict[int, str], dict[str, dict[str, Any]]]:
    """Per-bit source names and per-entity-kind masks from the ``src`` block."""
    src = payload.get("src") or {}
    names: dict[int, str] = {}
    raw_names = src.get("_names") if isinstance(src, dict) else None
    if isinstance(raw_names, dict):
        for bit, label in raw_names.items():
            try:
                names[int(bit)] = str(label)
            except (TypeError, ValueError):
                continue
    masks: dict[str, dict[str, Any]] = {}
    if isinstance(src, dict):
        for kind in SRC_ENTITY_KINDS:
            node = src.get(kind)
            if isinstance(node, dict):
                masks[kind] = node
    return names, masks


def _badge_for_mask(mask: int, names: dict[int, str]) -> str:
    return ",".join(names[bit] for bit in sorted(names) if mask & (1 << bit))


def _src_for_key(
    entity_key: str,
    names: dict[int, str],
    masks: dict[str, dict[str, Any]],
    preferred_kind: str | None = None,
) -> tuple[int | None, str | None, str | None, str | None]:
    """(src_mask, src_entity, src_masks_json, src_badge) for one entity key.

    A single hit fills the scalar mask/entity/badge columns; multiple hits
    (the same numeric ID in several entity tables) leave the scalars NULL
    and record every hit in ``src_masks_json``/``src_badge`` instead of
    guessing which entity the key meant — unless ``preferred_kind`` names
    the kind this table is keyed by (``TABLE_ENTITY_KIND``), in which case
    that kind's hit fills the scalars and all hits are still recorded.
    """
    hits: dict[str, int] = {}
    for kind, node in masks.items():
        mask = node.get(entity_key)
        if isinstance(mask, int) and not isinstance(mask, bool):
            hits[kind] = mask
    if not hits:
        return None, None, None, None
    masks_json = json.dumps(hits, sort_keys=True, ensure_ascii=False)
    if preferred_kind is not None and preferred_kind in hits:
        mask = hits[preferred_kind]
        return mask, preferred_kind, masks_json, _badge_for_mask(mask, names)
    if len(hits) == 1:
        kind, mask = next(iter(hits.items()))
        return mask, kind, masks_json, _badge_for_mask(mask, names)
    badge = json.dumps(
        {kind: _badge_for_mask(mask, names) for kind, mask in sorted(hits.items())},
        sort_keys=True,
        ensure_ascii=False,
    )
    return None, None, masks_json, badge


def _quoted(name: str) -> str:
    return '"' + name.replace('"', '""') + '"'


def _json_text(value: Any) -> str:
    return json.dumps(value, ensure_ascii=False, sort_keys=True)


def import_foreverdb(
    src: str | Path,
    out_path: str | Path,
    *,
    source_commit: str | None = None,
    expected_sha256: str | None = EXPECTED_SHA256,
    expected_data_hash: str | None = DATA_HASH,
    expected_build: str | None = META_BUILD,
    retrieved_at: str | None = None,
) -> dict[str, Any]:
    """Import the named ForeverDB addon delta subset into ``out_path``.

    Verifies the artifact sha256 (when ``expected_sha256`` is given) and
    ``meta.hash``/``meta.build`` against the expected pins, then writes
    the subset atomically (temp file beside the target, then replace).
    Raises ``ForeverDBImportError`` (a ``ValueError``) on the first gate
    failure; a refused import leaves no output file. Kovarel tables,
    ``kxp``/``gold``/``skin``, all client-extract duplicates, and every
    other non-subset table are excluded.
    """
    src_path = Path(src)
    out = Path(out_path)
    _refuse_repo_write(out)
    if not src_path.is_file():
        raise ForeverDBImportError(f"foreverdb artifact missing: {src_path}")
    file_sha256 = _sha256_of(src_path)
    if expected_sha256 and file_sha256 != expected_sha256:
        raise ForeverDBImportError(
            f"sha256 mismatch for {src_path}: expected {expected_sha256}, "
            f"file hashes to {file_sha256}"
        )
    payload = _load_payload(src_path)
    tables, meta = _validate_payload(
        payload,
        expected_data_hash=expected_data_hash or DATA_HASH,
        expected_build=expected_build or META_BUILD,
    )
    commit = source_commit or SOURCE_COMMIT
    data_hash = str(meta.get("hash", DATA_HASH))
    meta_build = str(meta.get("build", META_BUILD))
    target_build = _target_build(payload)
    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()
    prov_sql = ", ".join(PROVENANCE_NAMES)
    prov_placeholders = ", ".join("?" * len(PROVENANCE_NAMES))

    names, masks = _src_lookup(payload)
    seen_node = payload.get("seen")
    seen_all: dict[str, Any] = seen_node if isinstance(seen_node, dict) else {}
    seenr_node = payload.get("seenr")
    seen_recent: dict[str, Any] = seenr_node if isinstance(seenr_node, dict) else {}
    table_census = census(payload)
    excluded_present = sorted(
        name
        for name in payload
        if name not in NON_DATA_KEYS and name not in tables
    )
    kovarel_present = sorted(
        name for name in payload if "kov" in name.lower() and name not in NON_DATA_KEYS
    )
    counts = {name: len(payload[name]) for name in tables}

    out.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out.with_name(out.name + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()
    conn = sqlite3.connect(str(tmp_path))
    try:
        for name in tables:
            conn.execute(
                f"CREATE TABLE {_quoted(name)} ("
                f"entity_key TEXT PRIMARY KEY, value_json TEXT NOT NULL, "
                f"{PROVENANCE_COLUMNS}, seen_json TEXT, seenr_json TEXT)"
            )
        conn.execute(
            f"CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT, "
            f"{PROVENANCE_COLUMNS}, seen_json TEXT, seenr_json TEXT)"
        )
        for name in tables:
            sql = (
                f"INSERT INTO {_quoted(name)} (entity_key, value_json, {prov_sql}, "
                f"seen_json, seenr_json) VALUES (?, ?, {prov_placeholders}, ?, ?)"
            )
            batch: list[tuple[Any, ...]] = []
            items = payload[name]
            for entity_key in sorted(items):
                src_mask, src_entity, src_masks_json, src_badge = _src_for_key(
                    entity_key, names, masks, TABLE_ENTITY_KIND.get(name)
                )
                prov = (
                    LAYER,
                    SOURCE,
                    commit,
                    data_hash,
                    meta_build,
                    target_build,
                    retrieved,
                    src_mask,
                    src_entity,
                    src_masks_json,
                    src_badge,
                )
                seen_json = (
                    _json_text(seen_all[entity_key])
                    if name == "drop" and entity_key in seen_all
                    else None
                )
                seenr_json = (
                    _json_text(seen_recent[entity_key])
                    if name == "drop" and entity_key in seen_recent
                    else None
                )
                batch.append(
                    (entity_key, _json_text(items[entity_key]), *prov, seen_json, seenr_json)
                )
                if len(batch) >= 1000:
                    conn.executemany(sql, batch)
                    batch = []
            if batch:
                conn.executemany(sql, batch)

        meta_prov = (
            LAYER,
            SOURCE,
            commit,
            data_hash,
            meta_build,
            target_build,
            retrieved,
            None,
            None,
            None,
            None,
        )
        meta_rows: list[tuple[str, str]] = [
            ("layer", LAYER),
            ("source", SOURCE),
            ("source_commit", commit),
            ("release_tag", RELEASE_TAG),
            ("data_hash", data_hash),
            ("build", meta_build),
            ("meta_build", meta_build),
            ("target_build", target_build),
            ("retrieved_at", retrieved),
            ("sha256", file_sha256),
            ("file_sha256", file_sha256),
            ("src_file", src_path.name),
            ("tables", _json_text(tables)),
            ("counts_json", _json_text(counts)),
            ("census_json", _json_text(table_census)),
            ("excluded_tables_json", _json_text(excluded_present)),
            ("kovarel_excluded_json", _json_text(kovarel_present)),
            ("excluded_named_json", _json_text(sorted(EXCLUDED_TABLES))),
            ("src_names_json", _json_text(names)),
            ("meta_json", _json_text(meta)),
            (
                "qtext_role",
                "annotation_only_not_primary_text" if "qtext" in tables else "not_imported",
            ),
            ("provenance_note", "source not recorded per field"),
            ("schema_errors", "0"),
        ]
        for name in tables:
            meta_rows.append((f"count:{name}", str(counts[name])))
        meta_sql = (
            f"INSERT INTO import_meta (key, value, {prov_sql}, seen_json, seenr_json) "
            f"VALUES (?, ?, {prov_placeholders}, NULL, NULL)"
        )
        conn.executemany(
            meta_sql, [(key, value, *meta_prov) for key, value in meta_rows]
        )
        conn.commit()
    except BaseException:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()
    os.replace(tmp_path, out)

    return {
        "layer": LAYER,
        "source": SOURCE,
        "source_commit": commit,
        "release_tag": RELEASE_TAG,
        "data_hash": data_hash,
        "build": meta_build,
        "target_build": target_build,
        "retrieved_at": retrieved,
        "sha256": file_sha256,
        "src_path": str(src_path),
        "out_path": str(out),
        "counts": counts,
        "census": {
            "data_tables": table_census["data_tables"],
            "non_empty": table_census["non_empty"],
            "empty": table_census["empty"],
        },
        "imported_tables": tables,
        "excluded_tables": excluded_present,
        "kovarel_excluded": kovarel_present,
        "schema_errors": 0,
    }


def default_out_path(data_dir: str = DEFAULT_DATA_DIR) -> Path:
    return Path(data_dir) / DEFAULT_OUT_NAME
