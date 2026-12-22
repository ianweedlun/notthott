"""Private importer for the QuestieDB Forever ``world`` layer.

Reads the Lua data files under ``data/Forever`` in an *external* QuestieDB
checkout (never vendored into this repo) and writes a private SQLite
database. Extracted data is never committed to git: the output lives outside
the repo (``/home/ian/notthott-data/world-questie-<short-sha>-v2.sqlite`` by
default) and ``*.sqlite`` is gitignored in any case.

Provenance-first, per repo convention: every table carries
``source='world:questie'``, ``source_commit`` (the full QuestieDB commit the
data was read from), ``target_build='1.60.1.69893'`` (QuestieDB's documented
Forever DBC target; our client export is the later ``1.60.1.71542`` — same
1.60.1 line, different build, recorded honestly and never silently
"corrected"), and ``retrieved_at``.

Anything that does not parse cleanly is skipped, recorded in the
``skipped_rows`` table, and reported — never silently dropped.

v2 applies QuestieDB's *static* correction layers in upstream order
(legacy baseline -> generated delta-base -> traces -> authored Forever;
see ``CORRECTION_LAYERS``) to entities present in the raw ``data/Forever``
tables, and stores typed item/quest links instead of only the merged
``quest_ids`` column (which is kept for v1 readers). Dynamic (faction /
character-dependent) providers are skipped and reported, never guessed.
Correction entries for entities absent from the raw tables are counted,
not turned into invented rows.
"""

from __future__ import annotations

import copy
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
    def __init__(self, text: str, env: dict[str, Any] | None = None) -> None:
        self.text = text
        self.pos = 0
        # alias -> {member: value} for dotted-constant resolution in
        # correction files (e.g. zoneIDs.ELWYNN_FOREST). Empty for raw data.
        self.env = env or {}

    def _fail(self, message: str) -> LuaParseError:
        snippet = self.text[max(0, self.pos - 20) : self.pos + 40].replace("\n", " ")
        return LuaParseError(f"{message} at offset {self.pos}: ...{snippet}...")

    def skip_ws(self) -> None:
        text, n = self.text, len(self.text)
        while self.pos < n:
            ch = text[self.pos]
            if ch in " \t\r\n":
                self.pos += 1
            elif text.startswith("--", self.pos):  # comment
                level = self._long_bracket_level(self.pos + 2)
                if level is not None:
                    # Block comment --[[ ... ]] (level = number of '='):
                    # skip to the matching close. A line-comment skip
                    # would misread the closing line (e.g. ``},]]``) as
                    # code and truncate the enclosing table.
                    close = "]" + "=" * level + "]"
                    end = text.find(close, self.pos + 2 + level + 2)
                    self.pos = n if end == -1 else end + len(close)
                else:
                    nl = text.find("\n", self.pos)
                    self.pos = n if nl == -1 else nl + 1
            else:
                break

    def _long_bracket_level(self, pos: int) -> int | None:
        """If a Lua long bracket ``[==[`` starts at ``pos``, its level."""
        text, n = self.text, len(self.text)
        if pos >= n or text[pos] != "[":
            return None
        i = pos + 1
        level = 0
        while i < n and text[i] == "=":
            level += 1
            i += 1
        if i < n and text[i] == "[":
            return level
        return None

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
        # Accumulate bytes: Lua ``\ddd`` escapes are byte values, and a
        # UTF-8 character may be split across several of them. Decode once
        # at the end (strict: invalid sequence is a parse error for this
        # entry, never a silent replacement).
        out = bytearray()
        text, n = self.text, len(self.text)
        escapes = {"n": b"\n", "t": b"\t", "r": b"\r", "\\": b"\\", "'": b"'", '"': b'"'}
        while self.pos < n:
            ch = text[self.pos]
            if ch == quote:
                self.pos += 1
                try:
                    return bytes(out).decode("utf-8")
                except UnicodeDecodeError as exc:
                    raise self._fail(
                        f"invalid UTF-8 after \\ddd decoding ({exc})"
                    ) from exc
            if ch == "\\" and self.pos + 1 < n:
                nxt = text[self.pos + 1]
                if nxt in escapes:
                    out += escapes[nxt]
                    self.pos += 2
                elif nxt.isdigit():  # \ddd decimal escape -> one byte
                    end = self.pos + 1
                    digits = ""
                    while end < n and end < self.pos + 4 and text[end].isdigit():
                        digits += text[end]
                        end += 1
                    out.append(int(digits) & 0xFF)
                    self.pos = end
                else:  # unknown escape: keep the escaped char literally
                    out += nxt.encode("utf-8")
                    self.pos += 2
            elif ch == "\n":
                raise self._fail("unterminated string")
            else:
                out += ch.encode("utf-8")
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
        """Parse a literal or a small correction expression.

        Beyond literals, correction files use dotted enum constants
        (``zoneIDs.X``, resolved through ``self.env``), ``l10n("...")``
        (identity for the enUS string, matching upstream compat), unary
        minus, and ``+``/``-`` arithmetic over numbers/constants.
        Anything else is a parse error.
        """
        self.skip_ws()
        if self.pos >= len(self.text):
            raise self._fail("unexpected end of input")
        left = self._parse_primary()
        while True:
            self.skip_ws()
            if self.pos < len(self.text) and self.text[self.pos] in "+-":
                op = self.text[self.pos]
                self.pos += 1
                right = self._parse_primary()
                if not isinstance(left, (int, float)) or isinstance(left, bool) or not isinstance(
                    right, (int, float)
                ) or isinstance(right, bool):
                    raise self._fail("arithmetic on non-number in correction expression")
                left = left + right if op == "+" else left - right
            else:
                return left

    def _parse_primary(self) -> Any:
        self.skip_ws()
        if self.pos >= len(self.text):
            raise self._fail("unexpected end of input")
        ch = self.text[self.pos]
        if ch == "{":
            return self.parse_table()
        if ch in "'\"":
            return self.parse_string()
        if ch == "-":
            self.pos += 1
            value = self._parse_primary()
            if not isinstance(value, (int, float)) or isinstance(value, bool):
                raise self._fail("unary minus on non-number")
            return -value
        if ch.isdigit():
            return self.parse_number()
        if ch.isalpha() or ch == "_":
            return self._parse_identifier_expr()
        raise self._fail(f"unexpected character {ch!r}")

    def _parse_identifier_expr(self) -> Any:
        text, n = self.text, len(self.text)
        start = self.pos
        while self.pos < n and (text[self.pos].isalnum() or text[self.pos] == "_"):
            self.pos += 1
        name = text[start : self.pos]
        for word, value in (("nil", None), ("true", True), ("false", False)):
            if name == word:
                return value
        self.skip_ws()
        if self.pos < n and text[self.pos] == "(":
            if name != "l10n":
                raise self._fail(f"unsupported function call {name}(...) in correction")
            self.pos += 1
            arg = self.parse_value()
            if not isinstance(arg, str):
                raise self._fail("l10n(...) argument is not a string")
            self.expect(")")
            return arg
        if self.pos < n and text[self.pos] == ".":
            self.pos += 1
            mstart = self.pos
            while self.pos < n and (text[self.pos].isalnum() or text[self.pos] == "_"):
                self.pos += 1
            member = text[mstart : self.pos]
            if not member:
                raise self._fail(f"missing member after {name}.")
            table = self.env.get(name)
            if table is None or member not in table:
                raise self._fail(f"unresolved constant {name}.{member}")
            return copy.deepcopy(table[member])
        raise self._fail(f"unresolved identifier {name!r}")

    def _try_bare_key(self) -> str | None:
        """Consume ``NAME =`` (bare table key) if present; else rewind."""
        save = self.pos
        self.skip_ws()
        text, n = self.text, len(self.text)
        start = self.pos
        if start >= n or not (text[start].isalpha() or text[start] == "_"):
            self.pos = save
            return None
        while self.pos < n and (text[self.pos].isalnum() or text[self.pos] == "_"):
            self.pos += 1
        name = text[start : self.pos]
        if name in ("nil", "true", "false"):
            self.pos = save
            return None
        self.skip_ws()
        if (
            self.pos < n
            and text[self.pos] == "="
            and not (self.pos + 1 < n and text[self.pos + 1] == "=")
        ):
            self.pos += 1
            return name
        self.pos = save
        return None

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
            bare_key = self._try_bare_key()
            if bare_key is not None:
                keyed[bare_key] = self.parse_value()
                is_keyed = True
            elif self.peek() == "[":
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
# Correction layers (v2): enum tables, static-layer parsing, application
# ---------------------------------------------------------------------------

CORRECTIONS_ROOT = Path("src") / "corrections"

# Static providers in upstream application order. Within the legacy Era
# window the generated sets (loadOrder 2) sit BELOW the authored sets
# (loadOrder 11): src/corrections/register.lua uses ``band = generated
# and 1 or 10``, so hand fixes win over generated values. Then generated
# delta-base, generated traces, authored Forever.
# (relative path under src/corrections, function name, entity table,
#  no_overwrites)
CORRECTION_LAYERS: tuple[tuple[str, str, str, bool], ...] = (
    ("Forever/legacy/classicQuestReputationFixes.lua", "Load", "quests", False),
    ("Forever/legacy/itemStartFixes.lua", "LoadAutomaticQuestStarts", "items", True),
    ("Forever/legacy/classicQuestFixes.lua", "Load", "quests", False),
    ("Forever/legacy/classicNPCFixes.lua", "Load", "npcs", False),
    ("Forever/legacy/classicItemFixes.lua", "Load", "items", False),
    ("Forever/legacy/classicObjectFixes.lua", "Load", "objects", False),
    ("Forever/generated/foreverBaseNpc.lua", "Load", "npcs", False),
    ("Forever/generated/foreverBaseObject.lua", "Load", "objects", False),
    ("Forever/generated/foreverBaseQuest.lua", "Load", "quests", False),
    ("Forever/generated/foreverBaseItem.lua", "Load", "items", False),
    ("Forever/traces/foreverQuestTraces.lua", "Load", "quests", False),
    ("Forever/traces/foreverNpcTraces.lua", "Load", "npcs", False),
    ("Forever/traces/foreverItemTraces.lua", "Load", "items", False),
    ("Forever/traces/foreverObjectTraces.lua", "Load", "objects", False),
    ("Forever/traces/foreverQuestRelationTraces.lua", "Load", "quests", False),
    ("Forever/foreverQuestFixes.lua", "Load", "quests", False),
    ("Forever/foreverNPCFixes.lua", "Load", "npcs", False),
    ("Forever/foreverObjectFixes.lua", "Load", "objects", False),
    ("Forever/foreverItemFixes.lua", "Load", "items", False),
)

# Dynamic providers are faction/character-dependent; v2 records/skips them.
SKIPPED_DYNAMIC_PROVIDERS: tuple[tuple[str, str], ...] = (
    ("Forever/legacy/classicQuestFixes.lua", "LoadFactionFixes"),
    ("Forever/legacy/classicNPCFixes.lua", "LoadFactionFixes"),
    ("Forever/legacy/classicObjectFixes.lua", "LoadFactionFixes"),
    ("Forever/legacy/classicItemFixes.lua", "LoadFactionFixes"),
    ("Forever/traces/foreverQuestDynamicTraces.lua", "LoadDynamic"),
    ("Forever/foreverQuestFixes.lua", "LoadDynamic"),
    ("Forever/foreverNPCFixes.lua", "LoadDynamic"),
    ("Forever/foreverObjectFixes.lua", "LoadDynamic"),
    ("Forever/foreverItemFixes.lua", "LoadDynamic"),
)

_SIMPLE_ENUM_FILES = {
    "zones.lua": ("zoneIDs",),
    "factions.lua": ("factionIDs",),
    "professions.lua": ("professionKeys", "specializationKeys", "rankNames"),
    "quests.lua": ("questFlags", "specialFlags", "sortKeys"),
    "items.lua": ("itemClasses",),
    "icons.lua": ("iconTypes",),
    "phases.lua": ("phases",),
    "npcs.lua": ("npcRanks",),
    "waypoints.lua": ("waypointPresets",),
}

_ALIAS_SOURCES = {
    "QuestieDB.raceKeys": "raceKeys",
    "QuestieDB.classKeys": "classKeys",
    "QuestieDB.sortKeys": "sortKeys",
    "QuestieDB.specialFlags": "specialFlags",
    "QuestieDB.factionIDs": "factionIDs",
    "QuestieDB.questFlags": "questFlags",
    "QuestieDB.npcFlags": "npcFlags",
    "QuestieDB.npcRanks": "npcRanks",
    "QuestieDB.itemClasses": "itemClasses",
    "QuestieDB.waypointPresets": "waypointPresets",
    "ZoneDB.zoneIDs": "zoneIDs",
    "QuestieProfessions.professionKeys": "professionKeys",
    "QuestieProfessions.specializationKeys": "specializationKeys",
    "QuestieProfessions.rankNames": "rankNames",
    "Phasing.phases": "phases",
}


def _brace_block_end(text: str, brace_pos: int) -> int:
    """Index of the ``}`` matching the ``{`` at ``brace_pos`` (string/comment aware)."""
    depth = 0
    i = brace_pos
    n = len(text)
    while i < n:
        ch = text[i]
        if ch in "'\"":
            quote = ch
            i += 1
            while i < n and text[i] != quote:
                if text[i] == "\\":
                    i += 1
                i += 1
        elif text.startswith("--", i):
            # Line or block (--[[ ]]) comment: neither may contribute braces.
            level = 0
            j = i + 2
            is_block = j < n and text[j] == "["
            if is_block:
                k = j + 1
                while k < n and text[k] == "=":
                    level += 1
                    k += 1
                is_block = k < n and text[k] == "["
            if is_block:
                close = "]" + "=" * level + "]"
                end = text.find(close, k + 1)
                i = n if end == -1 else end + len(close)
            else:
                nl = text.find("\n", i)
                i = n if nl == -1 else nl
            continue
        elif ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return i
        i += 1
    raise LuaParseError("unterminated table block")


def _parse_simple_enum_block(text: str, const_name: str) -> dict[Any, Any]:
    marker = text.find(f"constants.{const_name}")
    if marker == -1:
        raise LuaParseError(f"constants.{const_name} not found")
    brace = text.find("{", marker)
    if brace == -1:
        raise LuaParseError(f"constants.{const_name} block not found")
    parser = _LuaParser(text)
    parser.pos = brace
    value = parser.parse_table()
    if not isinstance(value, dict):
        raise LuaParseError(f"constants.{const_name} is not a keyed table")
    return value


def _eval_mask_expr(expr: str, race_masks: dict[int, int], locals_: dict[str, int]) -> int:
    total = 0
    for term in expr.split("+"):
        term = term.strip().rstrip(",")
        if not term:
            continue
        m = re.fullmatch(r"raceMaskById\[(\d+)\]", term)
        if m:
            total += race_masks[int(m.group(1))]
        elif term in locals_:
            total += locals_[term]
        else:
            total += int(term)
    return total


def _parse_expansion_names(text: str, block_name: str, field_name: str) -> dict[str, int]:
    """Parse ``byExpansion.<block>.<field>`` entries of the form NAME = expr."""
    m = re.search(rf"\b{re.escape(block_name)}\s*=\s*\{{", text)
    if not m:
        raise LuaParseError(f"byExpansion.{block_name} not found")
    block_end = _brace_block_end(text, text.find("{", m.start()))
    block = text[m.start() : block_end]
    fm = re.search(rf"\b{re.escape(field_name)}\s*=\s*\{{", block)
    if not fm:
        raise LuaParseError(f"byExpansion.{block_name}.{field_name} not found")
    fbrace = block.find("{", fm.start())
    fend = _brace_block_end(block, fbrace)
    race_masks = _parse_simple_enum_block(text, "raceMaskById")
    locals_: dict[str, int] = {}
    for lm in re.finditer(r"local\s+(\w+)\s*=\s*(.+)", text[: m.start()]):
        try:
            locals_[lm.group(1)] = _eval_mask_expr(lm.group(2), race_masks, locals_)
        except (KeyError, ValueError):
            continue
    out: dict[str, int] = {}
    for line in block[fbrace:fend].splitlines():
        line = line.split("--", 1)[0].strip()
        em = re.match(r"(\w+)\s*=\s*(.+?),?$", line)
        if em:
            out[em.group(1)] = _eval_mask_expr(em.group(2), race_masks, locals_)
    if not out:
        raise LuaParseError(f"no entries parsed from byExpansion.{block_name}.{field_name}")
    return out


def load_enum_tables(source_dir: Path) -> dict[str, dict[Any, Any]]:
    """Load QuestieDB correction enum tables (missing files -> skipped).

    Forever ``raceKeys``/``npcFlags`` and Classic ``classKeys`` come from
    ``expansions.lua`` (Forever's flavor rules fall back to Classic for
    ``classKeys``, per upstream compat ``pick``).
    """
    enums: dict[str, dict[Any, Any]] = {}
    enum_dir = source_dir / CORRECTIONS_ROOT / "enum"
    for filename, names in _SIMPLE_ENUM_FILES.items():
        path = enum_dir / filename
        if not path.exists():
            continue
        text = path.read_text(encoding="utf-8")
        for name in names:
            try:
                enums[name] = _parse_simple_enum_block(text, name)
            except LuaParseError:
                continue
    expansions = enum_dir / "expansions.lua"
    if expansions.exists():
        etext = expansions.read_text(encoding="utf-8")
        for block, field in (("Forever", "raceKeys"), ("Forever", "npcFlags"), ("Classic", "classKeys")):
            try:
                enums[field] = _parse_expansion_names(etext, block, field)
            except (LuaParseError, KeyError, ValueError):
                continue
    return enums


def correction_env(
    aliases_text: str,
    keys: dict[str, int],
    enums: dict[str, dict[Any, Any]],
) -> dict[str, Any]:
    """Build the dotted-constant env for one correction function.

    The entity keys table gains ``_add`` (+1000) / ``_remove`` (-1000)
    entries, mirroring upstream compat.
    """
    env: dict[str, Any] = {}
    keys_with_ops: dict[str, int] = {}
    for name, idx in keys.items():
        keys_with_ops[name] = idx
        keys_with_ops[f"{name}_add"] = idx + 1000
        keys_with_ops[f"{name}_remove"] = idx - 1000
    for m in re.finditer(r"local\s+(\w+)\s*=\s*([\w.]+)", aliases_text):
        alias, source = m.group(1), m.group(2)
        if source in (
            "QuestieDB.questKeys",
            "QuestieDB.npcKeys",
            "QuestieDB.itemKeys",
            "QuestieDB.objectKeys",
        ):
            env[alias] = keys_with_ops
        elif source in _ALIAS_SOURCES and _ALIAS_SOURCES[source] in enums:
            env[alias] = enums[_ALIAS_SOURCES[source]]
    if "iconTypes" in enums:
        env["Questie"] = enums["iconTypes"]
    return env


def parse_corrections_file(
    path: Path, function_name: str, keys: dict[str, int], enums: dict[str, dict[Any, Any]]
) -> tuple[dict[int, dict[Any, Any]], list[dict[str, Any]]]:
    """Parse one static correction provider's ``return { [id] = {...} }``.

    Per-entry parse failures resync at the next ``[<id>] =`` line.
    """
    text = path.read_text(encoding="utf-8")
    fm = re.search(rf"function\s+[\w.]+:{re.escape(function_name)}\s*\(\)", text)
    if not fm:
        raise LuaParseError(f"{function_name}() not found in {path.name}")
    ret = re.search(r"\breturn\b", text[fm.end() :])
    if not ret:
        raise LuaParseError(f"no return in {function_name}() of {path.name}")
    header = text[fm.end() : fm.end() + ret.start()]
    env = correction_env(header, keys, enums)
    brace = text.find("{", fm.end() + ret.start())
    if brace == -1:
        raise LuaParseError(f"no table returned by {function_name}() in {path.name}")

    parser = _LuaParser(text, env)
    parser.pos = brace
    parser.expect("{")
    entries: dict[int, dict[Any, Any]] = {}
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
            if not isinstance(entry_id, int) or isinstance(entry_id, bool):
                raise parser._fail(f"non-integer entity id {entry_id!r}")
            parser.expect("]")
            parser.expect("=")
            value = parser.parse_value()
            if value == []:
                value = {}  # empty correction row: a recorded no-op
            if not isinstance(value, dict):
                raise parser._fail("correction row is not a keyed table")
            entries[entry_id] = value
        except LuaParseError as exc:
            snippet = text[entry_start : entry_start + 200].replace("\n", " ")
            skipped.append({"entity_id": entry_id, "error": str(exc), "snippet": snippet})
            m = _ENTRY_START_RE.search(text, entry_start + 1)
            if m is None:
                break
            parser.pos = m.start() + 1
            continue
        if parser.peek() == ",":
            parser.pos += 1
    return entries, skipped


def _as_list(value: Any) -> list[Any]:
    if isinstance(value, list):
        return value
    if isinstance(value, dict):
        out: list[Any] = []
        for k in sorted(k for k in value if isinstance(k, int)):
            while len(out) < k:
                out.append(None)
            out[k - 1] = value[k]
        return out
    return []


def _contains(seq: list[Any], item: Any) -> bool:
    return any(existing == item for existing in seq)


def _merge_flat_list(existing: Any, operand: Any, op: str) -> list[Any]:
    current = list(existing) if isinstance(existing, list) else []
    items = operand if isinstance(operand, list) else _as_list(operand)
    if op == "remove":
        return [v for v in current if not _contains(items, v)]
    for v in items:
        if not _contains(current, v):
            current.append(copy.deepcopy(v))
    return current


def _group_items(operand: Any) -> dict[int, Any]:
    if isinstance(operand, dict):
        return {k: v for k, v in operand.items() if isinstance(k, int)}
    if isinstance(operand, list):
        return {i + 1: v for i, v in enumerate(operand)}
    return {}


def _merge_grouped(
    existing: Any, operand: Any, op: str, atomic_groups: frozenset[int] = frozenset()
) -> Any:
    """Merge _add/_remove into a grouped field (questgivers/objectives)."""
    groups = _group_items(existing)
    for group, values in _group_items(operand).items():
        if values is None:
            continue
        if group in atomic_groups:
            current = groups.get(group)
            if op == "add":
                if current is None or current == []:
                    groups[group] = copy.deepcopy(values)
            elif current == values:
                groups[group] = None
            continue
        groups[group] = _merge_flat_list(groups.get(group), values, op)
    if not groups:
        return existing
    size = max(groups)
    out: list[Any] = []
    for i in range(1, size + 1):
        out.append(groups.get(i))
    while out and out[-1] is None:
        out.pop()
    return out


def _merge_spawnlist(existing: Any, operand: Any, op: str) -> Any:
    zones = _group_items(existing)
    for zone, points in _group_items(operand).items():
        if points is None:
            continue
        merged = _merge_flat_list(zones.get(zone), points, op)
        if merged:
            zones[zone] = merged
        else:
            zones.pop(zone, None)
    return zones


_GROUPED_FIELDS = {
    "quests": {"startedBy", "finishedBy", "objectives"},
    "npcs": set(),
    "objects": set(),
    "items": set(),
}
_SPAWN_FIELDS = {
    "quests": set(),
    "npcs": {"spawns", "waypoints"},
    "objects": {"spawns", "waypoints"},
    "items": set(),
}
_ATOMIC_FIELDS = {"quests": {"triggerEnd"}, "npcs": set(), "objects": set(), "items": set()}


def _apply_field_op(
    entity_table: str,
    entry: list[Any],
    field_idx: int,
    op: str,
    operand: Any,
    names_by_idx: dict[int, str],
) -> None:
    while len(entry) < field_idx:
        entry.append(None)
    name = names_by_idx.get(field_idx, "")
    existing = entry[field_idx - 1] if field_idx - 1 < len(entry) else None
    if op == "replace":
        entry[field_idx - 1] = copy.deepcopy(operand)
    elif name in _ATOMIC_FIELDS.get(entity_table, set()):
        if op == "add":
            if existing is None or existing == []:
                entry[field_idx - 1] = copy.deepcopy(operand)
        elif existing == operand:
            entry[field_idx - 1] = []
    elif name in _GROUPED_FIELDS.get(entity_table, set()):
        atomic = frozenset({4}) if name == "objectives" else frozenset()
        entry[field_idx - 1] = _merge_grouped(existing, operand, op, atomic)
    elif name in _SPAWN_FIELDS.get(entity_table, set()):
        entry[field_idx - 1] = _merge_spawnlist(existing, operand, op)
    else:
        entry[field_idx - 1] = _merge_flat_list(existing, operand, op)


def apply_correction_layers(
    parsed: dict[str, tuple[dict[str, int], dict[int, Any]]],
    source_dir: Path,
    enums: dict[str, dict[Any, Any]],
) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    """Apply static correction layers in order; return (layer_stats, skipped).

    Only entities present in the raw tables are modified; entries for
    absent entities are counted per layer (``skipped_absent_entity``)
    and never materialised as new rows in v2.
    """
    layer_stats: list[dict[str, Any]] = []
    skipped: list[dict[str, Any]] = []
    for rel_path, func_name, entity_table, no_overwrites in CORRECTION_LAYERS:
        path = source_dir / CORRECTIONS_ROOT / rel_path
        stats: dict[str, Any] = {
            "file": rel_path,
            "function": func_name,
            "entity": entity_table,
            "status": "applied",
            "entries_seen": 0,
            "entries_applied": 0,
            "rows_changed": 0,
            "fields_changed": 0,
            "skipped_absent_entity": 0,
            "skipped_parse_errors": 0,
        }
        if not path.exists():
            stats["status"] = "missing_file"
            layer_stats.append(stats)
            continue
        keys, entries = parsed[entity_table]
        names_by_idx = {idx: nm for nm, idx in keys.items()}
        try:
            corrections, file_skipped = parse_corrections_file(path, func_name, keys, enums)
        except (LuaParseError, OSError) as exc:
            stats["status"] = f"unparseable: {exc}"
            layer_stats.append(stats)
            skipped.append(
                {"table_name": entity_table, "entity_id": None,
                 "error": f"correction layer {rel_path}: {exc}", "snippet": None}
            )
            continue
        stats["entries_seen"] = len(corrections)
        stats["skipped_parse_errors"] = len(file_skipped)
        for row in file_skipped:
            skipped.append({"table_name": entity_table, **row})
        for entity_id, fields in corrections.items():
            if entity_id not in entries:
                stats["skipped_absent_entity"] += 1
                continue
            stats["entries_applied"] += 1
            entry = _as_list(entries[entity_id])
            entries[entity_id] = entry
            before = copy.deepcopy(entry)
            for field_key, operand in fields.items():
                if operand is None:
                    # Lua ``[key] = nil`` never enters the table: it is a
                    # no-op, not a clear (upstream's delete is ``{}``).
                    continue
                if not isinstance(field_key, int) or isinstance(field_key, bool):
                    continue
                if field_key >= 1000:
                    field_idx, op = field_key - 1000, "add"
                elif field_key < 0:
                    field_idx, op = field_key + 1000, "remove"
                else:
                    field_idx, op = field_key, "replace"
                if field_idx < 1 or field_idx not in names_by_idx:
                    continue
                if no_overwrites and op == "replace":
                    while len(entry) < field_idx:
                        entry.append(None)
                    if entry[field_idx - 1] is not None:
                        continue
                _apply_field_op(entity_table, entry, field_idx, op, operand, names_by_idx)
            if entry != before:
                stats["rows_changed"] += 1
                changed = sum(
                    1
                    for i in range(max(len(before), len(entry)))
                    if (before[i] if i < len(before) else None)
                    != (entry[i] if i < len(entry) else None)
                )
                stats["fields_changed"] += changed
        layer_stats.append(stats)
    return layer_stats, skipped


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
        giver_npcs TEXT, finisher_npcs TEXT,
        objectives_text_lines TEXT, objectives TEXT, reputation_reward TEXT,
        source_item_id INTEGER, required_source_items TEXT,
        {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE npcs (
        id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
        level TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE objects (
        id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
        quest_ids TEXT, {PROVENANCE_COLUMNS})""",
    f"""CREATE TABLE items (
        id INTEGER PRIMARY KEY, name TEXT, quest_ids TEXT,
        {PROVENANCE_COLUMNS})""",
    # Typed item<->quest links (v2), from the item-side schema keys:
    # questRewards -> quest_rewards, relatedQuests -> related_quests_items,
    # startQuest -> start_items. The merged items.quest_ids column is kept.
    f"""CREATE TABLE quest_rewards (
        item_id INTEGER NOT NULL, quest_id INTEGER NOT NULL,
        {PROVENANCE_COLUMNS}, PRIMARY KEY (item_id, quest_id))""",
    f"""CREATE TABLE related_quests_items (
        item_id INTEGER NOT NULL, quest_id INTEGER NOT NULL,
        {PROVENANCE_COLUMNS}, PRIMARY KEY (item_id, quest_id))""",
    f"""CREATE TABLE start_items (
        item_id INTEGER NOT NULL, quest_id INTEGER NOT NULL,
        {PROVENANCE_COLUMNS}, PRIMARY KEY (item_id, quest_id))""",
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


def worktree_dirty_lines(source_dir: Path) -> list[str] | None:
    """Dirty-worktree lines for ``source_dir``, or None if not a git worktree.

    Stamping a commit SHA onto data read from a dirty checkout would label
    edited data with an unedited commit, so the importer refuses rather
    than recording a misleading pin.
    """
    result = subprocess.run(
        ["git", "-C", str(source_dir), "status", "--porcelain"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0:
        return None
    return [line for line in result.stdout.splitlines() if line.strip()]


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
    return Path(data_dir) / f"world-questie-{source_commit[:12]}-v2.sqlite"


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

    # Refuse to stamp a commit SHA onto data from a dirty checkout: the
    # label would claim unedited data. A non-git source dir (synthetic
    # fixtures) cannot be checked and is recorded as such.
    dirty = worktree_dirty_lines(source_dir)
    if dirty:
        raise ValueError(
            "QuestieDB checkout is dirty; refusing to stamp commit "
            f"{commit[:12]} onto edited data (first entries: {dirty[:3]}). "
            "Commit or stash the changes, or import from a clean clone."
        )
    worktree_clean: bool | None = None if dirty is None else not dirty

    # Never overwrite a v1 spike DB (world-questie-<short>.sqlite, no -v2).
    v1_default = Path(DEFAULT_DATA_DIR) / f"world-questie-{commit[:12]}.sqlite"
    if out_path.name == v1_default.name and out_path.exists():
        raise ValueError(
            f"refusing to overwrite the v1 spike DB at {out_path}; "
            "v2 imports write a -v2.sqlite path"
        )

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

    enums = load_enum_tables(source_dir)
    layer_stats, correction_skipped = apply_correction_layers(parsed, source_dir, enums)
    skipped.extend(correction_skipped)
    corrections_summary: dict[str, Any] = {
        "enums_loaded": sorted(enums),
        "layers": layer_stats,
        "skipped_dynamic_providers": [
            {"file": f, "function": fn} for f, fn in SKIPPED_DYNAMIC_PROVIDERS
        ],
        "totals_by_entity": {},
    }
    for entity in ("quests", "npcs", "objects", "items"):
        rows = [s for s in layer_stats if s["entity"] == entity]
        corrections_summary["totals_by_entity"][entity] = {
            "rows_changed": sum(s["rows_changed"] for s in rows),
            "fields_changed": sum(s["fields_changed"] for s in rows),
            "entries_applied": sum(s["entries_applied"] for s in rows),
            "skipped_absent_entity": sum(s["skipped_absent_entity"] for s in rows),
            "skipped_parse_errors": sum(s["skipped_parse_errors"] for s in rows),
        }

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
            source_item_id = _int_or_none(field(entry, qkeys, "sourceItemId"))
            if source_item_id == 0:
                source_item_id = None
            reputation_raw = field(entry, qkeys, "reputationReward")
            # Upstream reads an empty table as "removed"; store it as NULL
            # so ``reputation_reward IS NOT NULL`` means a reward exists.
            reputation_json = (
                None
                if reputation_raw is None or reputation_raw == [] or reputation_raw == {}
                else _json_or_none(reputation_raw)
            )
            conn.execute(
                "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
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
                    _json_or_none(objectives_raw),
                    _json_or_none(field(entry, qkeys, "objectives")),
                    reputation_json,
                    source_item_id,
                    _json_or_none(field(entry, qkeys, "requiredSourceItems")),
                    *prov,
                ),
            )
            relations: list[tuple[int, str, int]] = []
            for src_field, rel_type in _LIST_RELATIONS.items():
                for related in _int_list(field(entry, qkeys, src_field)):
                    relations.append((qid, rel_type, related))
            for src_field, rel_type in _SINGLE_RELATIONS.items():
                related = _int_or_none(field(entry, qkeys, src_field))
                # 0 is the explicit "no quest" sentinel corrections use to
                # clear a single-id field; it is never a real relation.
                if related is not None and related > 0:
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
            if start_quest is not None and start_quest > 0:
                quest_id_set.add(start_quest)
            conn.execute(
                "INSERT INTO items VALUES (?,?,?,?,?,?,?)",
                (iid, name, json.dumps(sorted(quest_id_set)), *prov),
            )
            # Typed links kept separately (v2); merged column above retained
            # for v1 readers. Quest id 0 is the "none" sentinel, skipped.
            for table, quest_ids in (
                ("quest_rewards", _int_list(field(entry, ikeys, "questRewards"))),
                ("related_quests_items", _int_list(field(entry, ikeys, "relatedQuests"))),
                (
                    "start_items",
                    [start_quest] if start_quest is not None and start_quest > 0 else [],
                ),
            ):
                for linked_qid in sorted(set(quest_ids)):
                    if linked_qid <= 0:
                        continue
                    conn.execute(
                        f"INSERT OR IGNORE INTO {table} VALUES (?,?,?,?,?,?)",
                        (iid, linked_qid, *prov),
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
            for table in (
                "quests", "npcs", "objects", "items", "quest_relations",
                "quest_rewards", "related_quests_items", "start_items",
            )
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
            "source_worktree_clean": worktree_clean,
            "out_path": str(out_path),
            "counts": counts,
            "corrections": corrections_summary,
            "skipped": {
                "total": len(skipped),
                "by_table": skipped_by_table,
                "rows": skipped,
            },
        }
        if client_db is not None:
            report["coverage"] = coverage_report(conn, client_db)

        meta_rows: list[tuple[str, str]] = [
            ("source_commit", commit),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", retrieved),
            ("source_worktree_clean", "" if worktree_clean is None else str(worktree_clean).lower()),
            ("corrections_applied", json.dumps(corrections_summary, ensure_ascii=False)),
            ("report_json", json.dumps(report, ensure_ascii=False)),
        ]
        for layer in layer_stats:
            meta_rows.append(
                (
                    f"corrections_applied:{layer['file']}:{layer['function']}",
                    json.dumps(layer, ensure_ascii=False),
                )
            )
        for key, value in meta_rows:
            conn.execute(
                "INSERT INTO import_meta VALUES (?,?,?,?,?,?)",
                (key, value, *prov),
            )
        conn.commit()
        return report
    finally:
        conn.close()
