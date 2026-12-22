"""Private importer for the QuestieDB Forever ``world`` layer.

Reads the Lua data files under ``data/Forever`` in an *external* QuestieDB
checkout (never vendored into this repo) and writes a private SQLite
database. Extracted data is never committed to git: the output lives outside
the repo (``/home/ian/notthott-data/world-questie-<short-sha>.sqlite`` by
default) and ``*.sqlite`` is gitignored in any case.

Provenance-first, per repo convention: every table carries
``source='world:questie'``, ``source_commit`` (the full QuestieDB commit the
data was read from), ``target_build='1.60.1.69893'`` (QuestieDB's documented
Forever DBC target; our client export is the later ``1.60.1.71542`` — same
1.60.1 line, different build, recorded honestly and never silently
"corrected"), and ``retrieved_at``.

Anything that does not parse cleanly is skipped, recorded in the
``skipped_rows`` table, and reported — never silently dropped.
"""

from __future__ import annotations

import json
import re
import sqlite3
import subprocess
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

SOURCE = "world:questie"
TARGET_BUILD = "1.60.1.69893"
DEFAULT_SOURCE_DIR = "/home/ian/notthott-external/questiedb"
DEFAULT_DATA_DIR = "/home/ian/notthott-data"

# (keys attribute, data attribute, file name) per entity, as in QuestieDB.
ENTITY_FILES = {
    "quests": ("questKeys", "questData", "foreverQuestDB.lua"),
    "npcs": ("npcKeys", "npcData", "foreverNpcDB.lua"),
    "objects": ("objectKeys", "objectData", "foreverObjectDB.lua"),
    "items": ("itemKeys", "itemData", "foreverItemDB.lua"),
}

PROVENANCE_COLUMNS = (
    "source TEXT NOT NULL, source_commit TEXT NOT NULL, "
    "target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL"
)


class LuaParseError(ValueError):
    """A Lua table literal could not be parsed."""


# ---------------------------------------------------------------------------
# Minimal Lua table-literal parser (the subset QuestieDB data files use:
# strings with backslash escapes, numbers, nil/true/false, nested tables
# that are positional arrays and/or keyed by [int] = value).
# ---------------------------------------------------------------------------

_NUMBER_RE = re.compile(r"-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?")
_ENTRY_START_RE = re.compile(r"\n\[(\d+)\]\s*=")


class _LuaParser:
    def __init__(self, text: str) -> None:
        self.text = text
        self.pos = 0

    def _fail(self, message: str) -> LuaParseError:
        snippet = self.text[max(0, self.pos - 20) : self.pos + 40].replace("\n", " ")
        return LuaParseError(f"{message} at offset {self.pos}: ...{snippet}...")

    def skip_ws(self) -> None:
        text, n = self.text, len(self.text)
        while self.pos < n:
            ch = text[self.pos]
            if ch in " \t\r\n":
                self.pos += 1
            elif text.startswith("--", self.pos):  # line comment
                nl = text.find("\n", self.pos)
                self.pos = n if nl == -1 else nl + 1
            else:
                break

    def peek(self) -> str:
        self.skip_ws()
        return self.text[self.pos] if self.pos < len(self.text) else ""

    def expect(self, ch: str) -> None:
        if self.peek() != ch:
            raise self._fail(f"expected {ch!r}")
        self.pos += 1

    def parse_string(self) -> str:
        quote = self.text[self.pos]
        self.pos += 1
        out: list[str] = []
        text, n = self.text, len(self.text)
        escapes = {"n": "\n", "t": "\t", "r": "\r", "\\": "\\", "'": "'", '"': '"'}
        while self.pos < n:
            ch = text[self.pos]
            if ch == quote:
                self.pos += 1
                return "".join(out)
            if ch == "\\" and self.pos + 1 < n:
                nxt = text[self.pos + 1]
                if nxt in escapes:
                    out.append(escapes[nxt])
                    self.pos += 2
                elif nxt.isdigit():  # \ddd decimal escape
                    end = self.pos + 1
                    digits = ""
                    while end < n and end < self.pos + 4 and text[end].isdigit():
                        digits += text[end]
                        end += 1
                    out.append(chr(int(digits)))
                    self.pos = end
                else:  # unknown escape: keep the escaped char literally
                    out.append(nxt)
                    self.pos += 2
            elif ch == "\n":
                raise self._fail("unterminated string")
            else:
                out.append(ch)
                self.pos += 1
        raise self._fail("unterminated string")

    def parse_number(self) -> int | float:
        m = _NUMBER_RE.match(self.text, self.pos)
        if not m:
            raise self._fail("bad number")
        token = m.group(0)
        self.pos = m.end()
        if "." in token or "e" in token or "E" in token:
            return float(token)
        return int(token)

    def parse_value(self) -> Any:
        self.skip_ws()
        if self.pos >= len(self.text):
            raise self._fail("unexpected end of input")
        ch = self.text[self.pos]
        if ch == "{":
            return self.parse_table()
        if ch in "'\"":
            return self.parse_string()
        if ch == "-" or ch.isdigit():
            return self.parse_number()
        for word, value in (("nil", None), ("true", True), ("false", False)):
            if self.text.startswith(word, self.pos):
                end = self.pos + len(word)
                if end >= len(self.text) or not (
                    self.text[end].isalnum() or self.text[end] == "_"
                ):
                    self.pos = end
                    return value
        raise self._fail(f"unexpected character {ch!r}")

    def parse_table(self) -> Any:
        """Parse ``{...}`` into a list (pure positional) or dict (keyed/mixed)."""
        self.expect("{")
        positional: list[Any] = []
        keyed: dict[Any, Any] = {}
        is_keyed = False
        while True:
            if self.peek() == "}":
                self.pos += 1
                break
            if self.peek() == "[":
                self.pos += 1
                key = self.parse_value()
                self.expect("]")
                self.expect("=")
                keyed[key] = self.parse_value()
                is_keyed = True
            else:
                positional.append(self.parse_value())
            if self.peek() == ",":
                self.pos += 1
            elif self.peek() == "}":
                continue
            else:
                raise self._fail("expected ',' or '}' in table")
        if not is_keyed:
            return positional
        for i, value in enumerate(positional, start=1):
            keyed.setdefault(i, value)
        return keyed


def parse_keys_block(text: str, keys_attr: str) -> dict[str, int]:
    """Map field name -> 1-based index from a ``<keys_attr> = {...}`` block.

    Commented-out sub-key lines (``--['creatureStart'] = 1``) are ignored.
    """
    start = text.find(keys_attr)
    if start == -1:
        raise LuaParseError(f"{keys_attr} not found")
    brace = text.find("{", start)
    if brace == -1:
        raise LuaParseError(f"{keys_attr} block not found")
    depth = 0
    end = None
    for i in range(brace, len(text)):
        if text[i] == "{":
            depth += 1
        elif text[i] == "}":
            depth -= 1
            if depth == 0:
                end = i
                break
    if end is None:
        raise LuaParseError(f"{keys_attr} block unterminated")
    keys: dict[str, int] = {}
    for line in text[brace:end].splitlines():
        if line.strip().startswith("--"):
            continue
        m = re.search(r"\[\s*['\"](\w+)['\"]\s*\]\s*=\s*(\d+)", line)
        if m:
            keys[m.group(1)] = int(m.group(2))
    if not keys:
        raise LuaParseError(f"no keys parsed from {keys_attr}")
    return keys


def parse_data_payload(text: str, data_attr: str) -> tuple[dict[int, Any], list[dict[str, Any]]]:
    """Parse ``<data_attr> = [[return {...}]]`` entry by entry.

    Returns ``(entries, skipped)`` where each skipped row names the entity
    id (when recoverable) and the parse error. Recovery resyncs at the next
    top-level ``[<id>] =`` line so one bad entry never loses the rest.
    """
    marker = text.find(f"{data_attr}")
    bracket = text.find("[[", marker)
    closing = text.rfind("]]")
    if marker == -1 or bracket == -1 or closing == -1 or closing < bracket:
        raise LuaParseError(f"{data_attr} long-string payload not found")
    payload = text[bracket + 2 : closing]

    parser = _LuaParser(payload)
    parser.skip_ws()
    if payload.startswith("return", parser.pos):
        parser.pos += len("return")
    parser.expect("{")

    entries: dict[int, Any] = {}
    skipped: list[dict[str, Any]] = []
    while True:
        if parser.peek() == "}":
            parser.pos += 1
            break
        entry_id: int | None = None
        entry_start = parser.pos
        try:
            parser.expect("[")
            entry_id = parser.parse_value()
            if not isinstance(entry_id, int):
                raise parser._fail(f"non-integer entity id {entry_id!r}")
            parser.expect("]")
            parser.expect("=")
            entries[entry_id] = parser.parse_value()
        except LuaParseError as exc:
            snippet = payload[entry_start : entry_start + 200].replace("\n", " ")
            skipped.append(
                {"entity_id": entry_id, "error": str(exc), "snippet": snippet}
            )
            m = _ENTRY_START_RE.search(payload, entry_start + 1)
            if m is None:
                break
            # Land just after the newline so expect("[") succeeds.
            parser.pos = m.start() + 1
            continue
        if parser.peek() == ",":
            parser.pos += 1
    return entries, skipped


def parse_entity_file(
    path: Path, keys_attr: str, data_attr: str
) -> tuple[dict[str, int], dict[int, Any], list[dict[str, Any]]]:
    text = path.read_text(encoding="utf-8")
    keys = parse_keys_block(text, keys_attr)
    entries, skipped = parse_data_payload(text, data_attr)
    return keys, entries, skipped


# ---------------------------------------------------------------------------
# Field access / conversion helpers
# ---------------------------------------------------------------------------


def field(entry: Any, keys: dict[str, int], name: str) -> Any:
    idx = keys.get(name)
    if idx is None:
        return None
    if isinstance(entry, list):
        return entry[idx - 1] if idx - 1 < len(entry) else None
    if isinstance(entry, dict):
        return entry.get(idx)
    return None


def jsonable(value: Any) -> Any:
    """Convert a parsed Lua table into JSON-serialisable data."""
    if isinstance(value, dict):
        return {str(k): jsonable(v) for k, v in value.items()}
    if isinstance(value, list):
        return [jsonable(v) for v in value]
    return value


def _json_or_none(value: Any) -> str | None:
    if value is None:
        return None
    return json.dumps(jsonable(value), ensure_ascii=False)


def _int_or_none(value: Any) -> int | None:
    if isinstance(value, bool):
        return None
    if isinstance(value, int):
        return value
    if isinstance(value, float) and value.is_integer():
        return int(value)
    return None


def _int_list(value: Any) -> list[int]:
    if not isinstance(value, list):
        return []
    return [v for v in (_int_or_none(x) for x in value) if v is not None]


def _text_or_none(value: Any) -> str | None:
    return value if isinstance(value, str) else None


# ---------------------------------------------------------------------------
# SQLite import
# ---------------------------------------------------------------------------

SCHEMA_STATEMENTS = [
    f"""CREATE TABLE quests (
        id INTEGER PRIMARY KEY, title TEXT, level INTEGER, zone INTEGER,
        objective_text TEXT, description TEXT, starts TEXT, ends TEXT,
        giver_npcs TEXT, finisher_npcs TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE npcs (
        id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
        level TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE objects (
        id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
        quest_ids TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE items (
        id INTEGER PRIMARY KEY, name TEXT, quest_ids TEXT,
        {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE quest_relations (
        quest_id INTEGER NOT NULL, relation_type TEXT NOT NULL,
        related_quest_id INTEGER NOT NULL, {PROVENANCE_COLUMNS},
        PRIMARY KEY (quest_id, relation_type, related_quest_id))""",
    f"""CREATE TABLE skipped_rows (
        table_name TEXT NOT NULL, entity_id INTEGER, error TEXT NOT NULL,
        snippet TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE import_meta (
        key TEXT PRIMARY KEY, value TEXT, {PROVENANCE_COLUMNS})""",
]

# quest field name -> relation_type, for list-valued fields ...
_LIST_RELATIONS = {
    "preQuestGroup": "pre_quest_group",
    "preQuestSingle": "pre_quest_single",
    "childQuests": "child_quest",
    "inGroupWith": "in_group_with",
    "exclusiveTo": "exclusive_to",
    "breadcrumbs": "breadcrumb",
}
# ... and for single-id fields.
_SINGLE_RELATIONS = {
    "nextQuestInChain": "next_in_chain",
    "parentQuest": "parent_quest",
    "breadcrumbForQuestId": "breadcrumb_for",
    "availableUntilCompleted": "available_until_completed",
    "availableStartingWith": "available_starting_with",
}


def resolve_source_commit(source_dir: Path, override: str | None) -> str:
    if override:
        return override
    result = subprocess.run(
        ["git", "-C", str(source_dir), "rev-parse", "HEAD"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0 or not result.stdout.strip():
        raise ValueError(
            f"cannot resolve QuestieDB commit in {source_dir}: "
            f"{result.stderr.strip() or 'git rev-parse failed'}"
        )
    return result.stdout.strip()


def default_out_path(source_commit: str, data_dir: str = DEFAULT_DATA_DIR) -> Path:
    return Path(data_dir) / f"world-questie-{source_commit[:12]}.sqlite"


def _provenance_values(source_commit: str, retrieved_at: str) -> tuple[str, str, str, str]:
    return (SOURCE, source_commit, TARGET_BUILD, retrieved_at)


def coverage_report(world_conn: sqlite3.Connection, client_db: str | Path) -> dict[str, Any]:
    """Cross-check world-layer IDs against client export tables that exist."""
    client = sqlite3.connect(
        f"file:{Path(client_db).resolve()}?mode=ro", uri=True
    )
    try:
        client_tables = {
            r[0]
            for r in client.execute(
                "SELECT name FROM sqlite_master WHERE type='table'"
            )
        }
        checks = [
            ("quests", "QuestV2"),
            ("npcs", "Creature"),
            ("objects", "GameObjects"),
            ("items", "Item"),
        ]
        report: dict[str, Any] = {"client_db": str(client_db), "checks": {}}
        for world_table, client_table in checks:
            if client_table not in client_tables:
                report["checks"][world_table] = {
                    "client_table": client_table,
                    "status": "client table absent in export",
                }
                continue
            world_ids = {
                r[0] for r in world_conn.execute(f"SELECT id FROM {world_table}")
            }
            client_ids = {
                r[0]
                for r in client.execute(f'SELECT ID FROM "{client_table}"')
            }
            report["checks"][world_table] = {
                "client_table": client_table,
                "status": "ok",
                "world_count": len(world_ids),
                "client_count": len(client_ids),
                "matched": len(world_ids & client_ids),
                "world_only": len(world_ids - client_ids),
                "client_only": len(client_ids - world_ids),
            }
        return report
    finally:
        client.close()


def import_world(
    source_dir: str | Path,
    out_path: str | Path,
    source_commit: str | None = None,
    retrieved_at: str | None = None,
    client_db: str | Path | None = None,
) -> dict[str, Any]:
    """Import QuestieDB Forever data from ``source_dir`` into ``out_path``.

    Returns the coverage/skips report dict (also stored in the DB's
    ``import_meta``/``skipped_rows`` tables). Raises ``ValueError`` for a
    missing source/commit; per-entry problems are recorded as skips.
    """
    source_dir = Path(source_dir)
    out_path = Path(out_path)
    commit = resolve_source_commit(source_dir, source_commit)
    retrieved = retrieved_at or datetime.now(timezone.utc).isoformat()
    prov = _provenance_values(commit, retrieved)

    forever_dir = source_dir / "data" / "Forever"
    parsed: dict[str, tuple[dict[str, int], dict[int, Any]]] = {}
    skipped: list[dict[str, Any]] = []
    for table, (keys_attr, data_attr, filename) in ENTITY_FILES.items():
        path = forever_dir / filename
        if not path.exists():
            raise ValueError(f"QuestieDB Forever file missing: {path}")
        keys, entries, file_skipped = parse_entity_file(path, keys_attr, data_attr)
        parsed[table] = (keys, entries)
        for row in file_skipped:
            skipped.append({"table_name": table, **row})

    if out_path.exists():
        out_path.unlink()
    out_path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(str(out_path))
    try:
        for stmt in SCHEMA_STATEMENTS:
            conn.execute(stmt)

        # -- quests -------------------------------------------------------
        qkeys, quests = parsed["quests"]
        for qid, entry in quests.items():
            title = _text_or_none(field(entry, qkeys, "name"))
            if title is None:
                skipped.append(
                    {
                        "table_name": "quests",
                        "entity_id": qid,
                        "error": "quest name missing or not a string",
                        "snippet": None,
                    }
                )
                continue
            objectives_raw = field(entry, qkeys, "objectivesText")
            if objectives_raw is not None and not isinstance(objectives_raw, list):
                skipped.append(
                    {
                        "table_name": "quests",
                        "entity_id": qid,
                        "error": "objectivesText is not a table",
                        "snippet": None,
                    }
                )
                continue
            objective_text = (
                "\n".join(s for s in (objectives_raw or []) if isinstance(s, str))
                or None
            )
            trigger = field(entry, qkeys, "triggerEnd")
            trigger_text = (
                _text_or_none(trigger[0])
                if isinstance(trigger, list) and trigger
                else None
            )
            started_by = field(entry, qkeys, "startedBy")
            finished_by = field(entry, qkeys, "finishedBy")
            giver_npcs = (
                _int_list(started_by[0])
                if isinstance(started_by, list) and started_by
                else []
            )
            finisher_npcs = (
                _int_list(finished_by[0])
                if isinstance(finished_by, list) and finished_by
                else []
            )
            level = _int_or_none(field(entry, qkeys, "questLevel"))
            if level is None:
                level = _int_or_none(field(entry, qkeys, "requiredLevel"))
            conn.execute(
                "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                (
                    qid,
                    title,
                    level,
                    _int_or_none(field(entry, qkeys, "zoneOrSort")),
                    objective_text,
                    trigger_text or objective_text,
                    _json_or_none(started_by),
                    _json_or_none(finished_by),
                    json.dumps(giver_npcs),
                    json.dumps(finisher_npcs),
                    *prov,
                ),
            )
            relations: list[tuple[int, str, int]] = []
            for src_field, rel_type in _LIST_RELATIONS.items():
                for related in _int_list(field(entry, qkeys, src_field)):
                    relations.append((qid, rel_type, related))
            for src_field, rel_type in _SINGLE_RELATIONS.items():
                related = _int_or_none(field(entry, qkeys, src_field))
                if related is not None:
                    relations.append((qid, rel_type, related))
            for quest_id, rel_type, related in sorted(set(relations)):
                conn.execute(
                    "INSERT OR IGNORE INTO quest_relations VALUES (?,?,?,?,?,?,?)",
                    (quest_id, rel_type, related, *prov),
                )

        # -- npcs ---------------------------------------------------------
        nkeys, npcs = parsed["npcs"]
        for nid, entry in npcs.items():
            name = _text_or_none(field(entry, nkeys, "name"))
            if name is None:
                skipped.append(
                    {
                        "table_name": "npcs",
                        "entity_id": nid,
                        "error": "npc name missing or not a string",
                        "snippet": None,
                    }
                )
                continue
            min_level = _int_or_none(field(entry, nkeys, "minLevel"))
            max_level = _int_or_none(field(entry, nkeys, "maxLevel"))
            if min_level is not None and max_level is not None:
                level = (
                    str(min_level)
                    if min_level == max_level
                    else f"{min_level}-{max_level}"
                )
            elif min_level is not None:
                level = str(min_level)
            elif max_level is not None:
                level = str(max_level)
            else:
                level = None
            conn.execute(
                "INSERT INTO npcs VALUES (?,?,?,?,?,?,?,?,?)",
                (
                    nid,
                    name,
                    _int_or_none(field(entry, nkeys, "zoneID")),
                    _json_or_none(field(entry, nkeys, "spawns")),
                    level,
                    *prov,
                ),
            )

        # -- objects ------------------------------------------------------
        okeys, objects = parsed["objects"]
        for oid, entry in objects.items():
            name = _text_or_none(field(entry, okeys, "name"))
            if name is None:
                skipped.append(
                    {
                        "table_name": "objects",
                        "entity_id": oid,
                        "error": "object name missing or not a string",
                        "snippet": None,
                    }
                )
                continue
            quest_ids = sorted(
                set(_int_list(field(entry, okeys, "questStarts")))
                | set(_int_list(field(entry, okeys, "questEnds")))
            )
            conn.execute(
                "INSERT INTO objects VALUES (?,?,?,?,?,?,?,?,?)",
                (
                    oid,
                    name,
                    _int_or_none(field(entry, okeys, "zoneID")),
                    _json_or_none(field(entry, okeys, "spawns")),
                    json.dumps(quest_ids),
                    *prov,
                ),
            )

        # -- items --------------------------------------------------------
        ikeys, items = parsed["items"]
        for iid, entry in items.items():
            name = _text_or_none(field(entry, ikeys, "name"))
            if name is None:
                skipped.append(
                    {
                        "table_name": "items",
                        "entity_id": iid,
                        "error": "item name missing or not a string",
                        "snippet": None,
                    }
                )
                continue
            quest_id_set = set(_int_list(field(entry, ikeys, "questRewards"))) | set(
                _int_list(field(entry, ikeys, "relatedQuests"))
            )
            start_quest = _int_or_none(field(entry, ikeys, "startQuest"))
            if start_quest is not None:
                quest_id_set.add(start_quest)
            conn.execute(
                "INSERT INTO items VALUES (?,?,?,?,?,?,?)",
                (iid, name, json.dumps(sorted(quest_id_set)), *prov),
            )

        for row in skipped:
            conn.execute(
                "INSERT INTO skipped_rows VALUES (?,?,?,?,?,?,?,?)",
                (
                    row["table_name"],
                    row.get("entity_id"),
                    row["error"],
                    row.get("snippet"),
                    *prov,
                ),
            )

        counts = {
            table: conn.execute(f"SELECT COUNT(*) FROM {table}").fetchone()[0]
            for table in ("quests", "npcs", "objects", "items", "quest_relations")
        }
        skipped_by_table: dict[str, int] = {}
        for row in skipped:
            skipped_by_table[row["table_name"]] = (
                skipped_by_table.get(row["table_name"], 0) + 1
            )

        report: dict[str, Any] = {
            "source": SOURCE,
            "source_commit": commit,
            "short_sha": commit[:12],
            "target_build": TARGET_BUILD,
            "retrieved_at": retrieved,
            "source_dir": str(source_dir),
            "out_path": str(out_path),
            "counts": counts,
            "skipped": {
                "total": len(skipped),
                "by_table": skipped_by_table,
                "rows": skipped,
            },
        }
        if client_db is not None:
            report["coverage"] = coverage_report(conn, client_db)

        for key, value in (
            ("source_commit", commit),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", retrieved),
            ("report_json", json.dumps(report, ensure_ascii=False)),
        ):
            conn.execute(
                "INSERT INTO import_meta VALUES (?,?,?,?,?,?)",
                (key, value, *prov),
            )
        conn.commit()
        return report
    finally:
        conn.close()
