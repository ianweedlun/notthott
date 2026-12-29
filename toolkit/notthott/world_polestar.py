"""Private importer for the Polestar ``forever-db`` data package.

Reads one pinned release package (``data-v2026.12.1``, commit
``ca47a79499df17026c035db02f5f7e173740856e``) from an external directory —
never vendored into this repo — validates every JSONL row against the
package's bundled JSON Schemas, verifies the ``datapackage.json``
sha256/size entries, and writes a private SQLite database outside the repo
(``/home/ian/notthott-data/world-polestar-2026.12.1.sqlite`` by default).
No Polestar data files and no built sqlite are ever committed to git; see
``THIRD_PARTY-NOTICES.md`` for the GPL-3.0 (core tables) / CC BY 4.0
(Polestar's own layer) attribution.

Stdlib only (``json`` + ``sqlite3``), like ``world_questie``: the bundled
schemas use a small subset of JSON Schema (``type``, ``enum``,
``minimum``/``maximum``, ``minLength``, ``required``, ``properties``,
``additionalProperties``, ``items``), implemented in ``validate_instance``
below. Validation runs before any write; the first error is reported
verbatim and the import refuses. Re-running on the same package (with the
same ``retrieved_at``) produces the same logical database: the output is
built in a temp file beside the target and atomically replaced.

Provenance-first, per repo convention: every row carries
``source='world:polestar'``, ``source_version`` (package version),
``target_build`` (package ``clientBuild``), ``source_commit`` (the pinned
release-tag commit) and ``retrieved_at``. Absent JSONL fields are omitted
upstream, never null-valued; they import as SQL NULL ("no value from this
layer"), preserving the empty-vs-missing distinction.
"""

from __future__ import annotations

import hashlib
import json
import os
import re
import sqlite3
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterator

SOURCE = "world:polestar"
SOURCE_VERSION = "2026.12.1"
TARGET_BUILD = "1.60.1.71346"
SOURCE_COMMIT = "ca47a79499df17026c035db02f5f7e173740856e"
RELEASE_TAG = "data-v2026.12.1"
DEFAULT_PACKAGE_DIR = "/home/ian/notthott-external/polestar-2026.12.1/forever-db"
DEFAULT_DATA_DIR = "/home/ian/notthott-data"
DEFAULT_OUT_NAME = "world-polestar-2026.12.1.sqlite"

# The 15 package tables, exactly as named by the package (datapackage
# resource names / JSONL file stems).
TABLES = (
    "quest",
    "quest_start",
    "quest_end",
    "quest_objective",
    "quest_prereq",
    "quest_reward",
    "npc",
    "object",
    "spawn",
    "item",
    "item_source",
    "ui_map",
    "mechanic",
    "step",
    "note",
)

PROVENANCE_COLUMNS = (
    "source TEXT NOT NULL, source_version TEXT NOT NULL, "
    "target_build TEXT NOT NULL, source_commit TEXT NOT NULL, "
    "retrieved_at TEXT NOT NULL"
)
PROVENANCE_NAMES = ("source", "source_version", "target_build", "source_commit", "retrieved_at")

# Lookup indexes for page joins on the imported layer (spike §6 shape).
# Single-column indexes first, then the composite keys page lookups join on
# (e.g. spawn(kind, id): "all spawns of NPC/object <id>"). Composite names are
# ``idx_<table>_<col>_<col>...``.
COMPOSITE_INDEXES = {
    "spawn": [("kind", "id")],
}
INDEXES = {
    "quest": ["id"],
    "quest_start": ["quest", "kind", "id"],
    "quest_end": ["quest", "kind", "id"],
    "quest_objective": ["quest"],
    "quest_prereq": ["quest"],
    "quest_reward": ["quest"],
    "npc": ["id"],
    "object": ["id"],
    "spawn": ["kind", "id"],
    "item": ["id"],
    "item_source": ["item", "kind", "id"],
    "ui_map": ["map"],
    "mechanic": ["quest"],
    "step": ["quest"],
    "note": ["quest"],
}


class PolestarImportError(ValueError):
    """The package failed a gate (schema, hash, layout); import refused."""


# ---------------------------------------------------------------------------
# Minimal JSON Schema validator (the subset the bundled schemas use).
# Returns the first error message, or None when the instance is valid.
# Annotation keywords ($schema, $id, title, description, ...) are ignored.
# ---------------------------------------------------------------------------

def _type_name(value: Any) -> str:
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "boolean"
    if isinstance(value, int):
        return "integer"
    if isinstance(value, float):
        return "number"
    if isinstance(value, str):
        return "string"
    if isinstance(value, list):
        return "array"
    if isinstance(value, dict):
        return "object"
    return type(value).__name__


def _check_type(value: Any, expected: str) -> bool:
    if expected == "integer":
        return isinstance(value, int) and not isinstance(value, bool)
    if expected == "number":
        return isinstance(value, (int, float)) and not isinstance(value, bool)
    if expected == "string":
        return isinstance(value, str)
    if expected == "boolean":
        return isinstance(value, bool)
    if expected == "object":
        return isinstance(value, dict)
    if expected == "array":
        return isinstance(value, list)
    if expected == "null":
        return value is None
    return True  # unknown type name: do not invent a failure


def _resolve_ref(ref: str, root: Any) -> Any:
    if not ref.startswith("#/"):
        return None
    node = root
    for part in ref[2:].split("/"):
        part = part.replace("~1", "/").replace("~0", "~")
        if not isinstance(node, dict) or part not in node:
            return None
        node = node[part]
    return node


def validate_instance(instance: Any, schema: Any, root: Any = None, path: str = "$") -> str | None:
    """First validation error for ``instance`` against ``schema``, or None."""
    if root is None:
        root = schema
    if not isinstance(schema, dict):
        return None
    if "$ref" in schema:
        target = _resolve_ref(str(schema["$ref"]), root)
        if target is not None:
            err = validate_instance(instance, target, root, path)
            if err is not None:
                return err

    if "enum" in schema and instance not in schema["enum"]:
        return f"{path}: {instance!r} is not one of {schema['enum']!r}"

    expected = schema.get("type")
    if isinstance(expected, str):
        expected_types = [expected]
    elif isinstance(expected, list):
        expected_types = [str(t) for t in expected]
    else:
        expected_types = []
    if expected_types and not any(_check_type(instance, t) for t in expected_types):
        if len(expected_types) == 1:
            return f"{path}: {instance!r} is not of type '{expected_types[0]}'"
        return f"{path}: {instance!r} is not of types {', '.join(repr(t) for t in expected_types)}"

    if isinstance(instance, (int, float)) and not isinstance(instance, bool):
        if "minimum" in schema and instance < schema["minimum"]:
            return f"{path}: {instance!r} is less than the minimum of {schema['minimum']!r}"
        if "maximum" in schema and instance > schema["maximum"]:
            return f"{path}: {instance!r} is greater than the maximum of {schema['maximum']!r}"
        if "exclusiveMinimum" in schema and instance <= schema["exclusiveMinimum"]:
            return f"{path}: {instance!r} is less than or equal to the minimum of {schema['exclusiveMinimum']!r}"
        if "exclusiveMaximum" in schema and instance >= schema["exclusiveMaximum"]:
            return f"{path}: {instance!r} is greater than or equal to the maximum of {schema['exclusiveMaximum']!r}"

    if isinstance(instance, str):
        if "minLength" in schema and len(instance) < schema["minLength"]:
            return f"{path}: {instance!r} is shorter than {schema['minLength']} characters"
        if "maxLength" in schema and len(instance) > schema["maxLength"]:
            return f"{path}: {instance!r} is longer than {schema['maxLength']} characters"
        if "pattern" in schema and not re.search(str(schema["pattern"]), instance):
            return f"{path}: {instance!r} does not match {schema['pattern']!r}"

    if isinstance(instance, dict):
        for key in schema.get("required", []):
            if key not in instance:
                return f"{path}: '{key}' is a required property"
        properties = schema.get("properties", {})
        additional = schema.get("additionalProperties", True)
        if additional is False:
            for key in instance:
                if key not in properties:
                    return f"{path}: Additional properties are not allowed ({key!r} was unexpected)"
        for key, subschema in properties.items():
            if key in instance:
                err = validate_instance(instance[key], subschema, root, f"{path}.{key}")
                if err is not None:
                    return err
        if isinstance(additional, dict):
            for key, value in instance.items():
                if key not in properties:
                    err = validate_instance(value, additional, root, f"{path}.{key}")
                    if err is not None:
                        return err

    if isinstance(instance, list):
        if "minItems" in schema and len(instance) < schema["minItems"]:
            return f"{path}: {instance!r} has less than {schema['minItems']} items"
        if "maxItems" in schema and len(instance) > schema["maxItems"]:
            return f"{path}: {instance!r} has more than {schema['maxItems']} items"
        item_schema = schema.get("items")
        if isinstance(item_schema, dict):
            for i, item in enumerate(instance):
                err = validate_instance(item, item_schema, root, f"{path}[{i}]")
                if err is not None:
                    return err

    for sub in schema.get("allOf", []):
        err = validate_instance(instance, sub, root, path)
        if err is not None:
            return err
    if "anyOf" in schema and not any(
        validate_instance(instance, sub, root, path) is None for sub in schema["anyOf"]
    ):
        return f"{path}: {instance!r} is not valid under any of the given schemas"
    if "oneOf" in schema:
        matches = sum(
            1 for sub in schema["oneOf"] if validate_instance(instance, sub, root, path) is None
        )
        if matches != 1:
            return f"{path}: {instance!r} is not valid under any of the given schemas" if matches == 0 else (
                f"{path}: {instance!r} is valid under more than one of the given schemas"
            )
    if "not" in schema and validate_instance(instance, schema["not"], root, path) is None:
        return f"{path}: {instance!r} should not be valid under the given schema"
    return None


# ---------------------------------------------------------------------------
# Package loading
# ---------------------------------------------------------------------------

def _load_json(path: Path) -> Any:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise PolestarImportError(f"cannot read {path}: {exc}") from exc


def _iter_jsonl(path: Path) -> Iterator[tuple[int, Any]]:
    """Yield (1-based line number, parsed row) for each non-blank line."""
    with path.open(encoding="utf-8") as fh:
        for lineno, line in enumerate(fh, 1):
            if not line.strip():
                continue
            try:
                yield lineno, json.loads(line)
            except json.JSONDecodeError as exc:
                raise PolestarImportError(f"{path.name}:{lineno}: invalid JSON: {exc}") from exc


def _sha256_of(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def load_package(package_dir: str | Path) -> dict[str, Any]:
    """Load datapackage/index/schemas; return the package descriptor.

    The descriptor carries one entry per expected table with its JSONL path,
    schema path/schema, and datapackage resource (hash/size/license).
    """
    package_dir = Path(package_dir)
    if not package_dir.is_dir():
        raise PolestarImportError(f"polestar package directory missing: {package_dir}")
    datapackage = _load_json(package_dir / "datapackage.json")
    index = _load_json(package_dir / "index.json")
    resources = {r.get("name"): r for r in datapackage.get("resources", [])}
    missing = [t for t in TABLES if t not in resources]
    if missing:
        raise PolestarImportError(
            f"datapackage.json is missing resources for tables: {missing} "
            f"(expected the 15 forever-db tables: {list(TABLES)})"
        )
    extra = sorted(set(resources) - set(TABLES))
    if extra:
        raise PolestarImportError(f"datapackage.json lists unexpected resources: {extra}")
    tables: dict[str, dict[str, Any]] = {}
    for name in TABLES:
        resource = resources[name]
        data_path = package_dir / resource.get("path", f"data/{name}.jsonl")
        schema_path = package_dir / resource.get("schema", f"schema/{name}.schema.json")
        if not data_path.exists():
            raise PolestarImportError(f"package data file missing for table {name}: {data_path}")
        if not schema_path.exists():
            raise PolestarImportError(f"package schema file missing for table {name}: {schema_path}")
        tables[name] = {
            "resource": resource,
            "data_path": data_path,
            "schema_path": schema_path,
            "schema": _load_json(schema_path),
        }
    return {"dir": package_dir, "datapackage": datapackage, "index": index, "tables": tables}


def validate_package(package: dict[str, Any]) -> dict[str, int]:
    """Validate every JSONL row against its bundled schema.

    Returns per-table row counts. Raises ``PolestarImportError`` carrying
    the first validation error verbatim (``<file>:<line>: <error>``).
    """
    counts: dict[str, int] = {}
    for name in TABLES:
        entry = package["tables"][name]
        count = 0
        for lineno, row in _iter_jsonl(entry["data_path"]):
            err = validate_instance(row, entry["schema"])
            if err is not None:
                raise PolestarImportError(
                    f"{entry['data_path'].name}:{lineno}: {err}"
                )
            count += 1
        counts[name] = count
    return counts


def verify_datapackage_hashes(package: dict[str, Any]) -> dict[str, str]:
    """Verify every datapackage sha256/size entry; return sha256 per table."""
    sha256s: dict[str, str] = {}
    for name in TABLES:
        entry = package["tables"][name]
        resource = entry["resource"]
        data_path: Path = entry["data_path"]
        actual_hash = _sha256_of(data_path)
        actual_size = data_path.stat().st_size
        expected_hash = str(resource.get("hash", "")).removeprefix("sha256:")
        expected_size = resource.get("bytes")
        if expected_hash and actual_hash != expected_hash:
            raise PolestarImportError(
                f"datapackage sha256 mismatch for {name} ({data_path}): "
                f"datapackage.json says {expected_hash}, file hashes to {actual_hash}"
            )
        if expected_size is not None and actual_size != expected_size:
            raise PolestarImportError(
                f"datapackage size mismatch for {name} ({data_path}): "
                f"datapackage.json says {expected_size} bytes, file is {actual_size} bytes"
            )
        sha256s[name] = actual_hash
    return sha256s


# ---------------------------------------------------------------------------
# SQLite import
# ---------------------------------------------------------------------------

def _repo_root() -> Path:
    # toolkit/notthott/world_polestar.py -> repo root is two levels up.
    return Path(__file__).resolve().parents[2]


def _refuse_repo_write(out_path: Path) -> None:
    resolved = out_path.resolve()
    repo = _repo_root()
    if resolved == repo or repo in resolved.parents:
        raise PolestarImportError(
            f"refusing to write the polestar sqlite into the repo ({resolved}); "
            f"the private world:polestar DB lives outside the repo "
            f"(e.g. {DEFAULT_DATA_DIR}/{DEFAULT_OUT_NAME})"
        )
    # Also refuse inside any other git worktree (e.g. an installed checkout).
    for parent in resolved.parents:
        if (parent / ".git").exists():
            raise PolestarImportError(
                f"refusing to write the polestar sqlite into a git worktree ({resolved}); "
                "the private world:polestar DB lives outside the repo"
            )


def _sql_type(prop_schema: Any) -> str:
    type_name = prop_schema.get("type") if isinstance(prop_schema, dict) else None
    if isinstance(type_name, list):
        type_name = next((t for t in type_name if t != "null"), None)
    return {
        "integer": "INTEGER",
        "number": "REAL",
        "boolean": "INTEGER",
        "string": "TEXT",
        "object": "TEXT",
        "array": "TEXT",
    }.get(str(type_name), "TEXT")


def _to_sql(value: Any, prop_schema: Any) -> Any:
    if value is None:
        return None
    json_type = prop_schema.get("type") if isinstance(prop_schema, dict) else None
    if isinstance(json_type, list):
        effective = next((t for t in json_type if not (t == "null" and value is not None)), None)
    else:
        effective = json_type
    if effective == "boolean":
        return 1 if value else 0
    if effective in ("object", "array"):
        return json.dumps(value, ensure_ascii=False, sort_keys=True)
    return value


def _quoted(name: str) -> str:
    return '"' + name.replace('"', '""') + '"'


def import_polestar(
    package_dir: str | Path,
    out_path: str | Path,
    source_commit: str | None = None,
    retrieved_at: str | None = None,
) -> dict[str, Any]:
    """Validate + import a polestar forever-db package into ``out_path``.

    Writes atomically (temp file beside the target, then replace), so a
    failed import never leaves a partial DB and a re-run on the same
    package produces the same logical DB. Raises ``PolestarImportError``
    (a ``ValueError``) on the first schema/hash/layout failure.
    """
    out_path = Path(out_path)
    _refuse_repo_write(out_path)
    package = load_package(package_dir)
    index = package["index"]
    version = str(index.get("version", SOURCE_VERSION))
    target_build = str(index.get("clientBuild", TARGET_BUILD))
    commit = source_commit or SOURCE_COMMIT
    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()
    prov = (SOURCE, version, target_build, commit, retrieved)

    # Gates before any write: schema validation of every row, then the
    # datapackage sha256/size entries.
    counts = validate_package(package)
    sha256s = verify_datapackage_hashes(package)

    out_path.parent.mkdir(parents=True, exist_ok=True)
    tmp_path = out_path.with_name(out_path.name + ".tmp")
    if tmp_path.exists():
        tmp_path.unlink()
    conn = sqlite3.connect(str(tmp_path))
    try:
        columns_by_table: dict[str, list[str]] = {}
        for name in TABLES:
            properties = package["tables"][name]["schema"].get("properties", {})
            columns = list(properties)
            columns_by_table[name] = columns
            col_defs = ", ".join(
                f"{_quoted(col)} {_sql_type(properties[col])}" for col in columns
            )
            conn.execute(
                f"CREATE TABLE {_quoted(name)} ({col_defs}, {PROVENANCE_COLUMNS})"
            )
        conn.execute(
            f"CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT, {PROVENANCE_COLUMNS})"
        )

        placeholders_provenance = ", ".join("?" * len(PROVENANCE_NAMES))
        prov_sql = ", ".join(PROVENANCE_NAMES)
        for name in TABLES:
            entry = package["tables"][name]
            columns = columns_by_table[name]
            properties = entry["schema"].get("properties", {})
            sql = (
                f"INSERT INTO {_quoted(name)} "
                f"({', '.join(_quoted(c) for c in columns)}, {prov_sql}) "
                f"VALUES ({', '.join('?' * len(columns))}, {placeholders_provenance})"
            )
            batch: list[tuple[Any, ...]] = []
            for _lineno, row in _iter_jsonl(entry["data_path"]):
                batch.append(
                    tuple(_to_sql(row.get(col), properties.get(col, {})) for col in columns) + prov
                )
                if len(batch) >= 1000:
                    conn.executemany(sql, batch)
                    batch = []
            if batch:
                conn.executemany(sql, batch)

        for name in TABLES:
            for column in INDEXES[name]:
                conn.execute(
                    f"CREATE INDEX {_quoted('idx_' + name + '_' + column)} "
                    f"ON {_quoted(name)} ({_quoted(column)})"
                )
            for columns in COMPOSITE_INDEXES.get(name, ()):
                conn.execute(
                    f"CREATE INDEX {_quoted('idx_' + name + '_' + '_'.join(columns))} "
                    f"ON {_quoted(name)} ({', '.join(_quoted(c) for c in columns)})"
                )

        index_schema_version = index.get("schemaVersion")
        index_counts = index.get("counts", {})
        meta_rows: list[tuple[str, str]] = [
            ("source", SOURCE),
            ("source_version", version),
            ("target_build", target_build),
            ("source_commit", commit),
            ("release_tag", RELEASE_TAG),
            ("retrieved_at", retrieved),
            ("dataset", str(index.get("dataset", ""))),
            ("clientBuild", target_build),
            ("schemaVersion", "" if index_schema_version is None else str(index_schema_version)),
            ("version", version),
            ("producerCommit", str(index.get("producerCommit", ""))),
            ("schema_errors", "0"),
            ("tables", json.dumps(list(TABLES), ensure_ascii=False)),
            ("counts_json", json.dumps(counts, ensure_ascii=False, sort_keys=True)),
            ("index_counts", json.dumps(index_counts, ensure_ascii=False, sort_keys=True)),
            ("index_counts_match", str(counts == index_counts).lower()),
            ("coverage_json", json.dumps(index.get("coverage", []), ensure_ascii=False)),
        ]
        for name in TABLES:
            meta_rows.append((f"count:{name}", str(counts[name])))
            meta_rows.append((f"sha256:{name}", sha256s[name]))
        meta_sql = (
            f"INSERT INTO import_meta (key, value, {prov_sql}) "
            f"VALUES (?, ?, {placeholders_provenance})"
        )
        conn.executemany(meta_sql, [(key, value, *prov) for key, value in meta_rows])
        conn.commit()
    except BaseException:
        conn.close()
        if tmp_path.exists():
            tmp_path.unlink()
        raise
    conn.close()
    os.replace(tmp_path, out_path)

    return {
        "source": SOURCE,
        "source_version": version,
        "target_build": target_build,
        "source_commit": commit,
        "release_tag": RELEASE_TAG,
        "retrieved_at": retrieved,
        "package_dir": str(package["dir"]),
        "out_path": str(out_path),
        "counts": counts,
        "schema_errors": 0,
        "index_counts_match": counts == index.get("counts", {}),
        "sha256": sha256s,
        "coverage": index.get("coverage", []),
    }


def default_out_path(data_dir: str = DEFAULT_DATA_DIR) -> Path:
    return Path(data_dir) / DEFAULT_OUT_NAME
