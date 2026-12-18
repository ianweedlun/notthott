#!/usr/bin/env python3
"""The precedence gate: ladder rule 5 — every answer names its tier.

`docs/data-precedence.md` is the authority on which tier answers which field.
The gate reads a rendered tree, `site/golden` by default: the committed
baseline the CI job just proved a fresh render is byte-identical to. Set
`NOTTHOTT_PRECEDENCE_GOLDEN` to gate another tree — the real-model gate
points it at the real render, because the shipped product is real while the
committed baseline is the fixture build (see
docs/decisions/2026-12-15-item-gate-fixture-baseline-and-real-gate.md).
This gate needs no cargo and no database either way: it inspects the product
it is given.

Nine page rules and one stamp-truth rule, each with a planted lie that
`--self-test` proves turns the gate red BY NAME:

  ladder-table          the document's ladder still lists the five tiers in
                        the rank order the gate checks against
  tier-required         every rendered answer (`data-value`) names a tier
  tier-stamp-agreement  the tier agrees with the stamp the element carries:
                        a KB row (`db/table/id`) is `kb`, a pinned extract
                        (`data-sha256`/`data-licence`/`data-upstream`) is
                        `server`, a world DB row (`wow_forever.db/table/id`
                        + the DB file sha256 pinned to the model) is
                        `server` — and never the other way round
  client-stamp-agreement client evidence is client: an element whose source
                        names the pinned client extraction (`client-tables/…`)
                        carries `data-tier="client"` with the extraction's
                        three pins — and never renders as `kb` or `server`
                        (the client tier is tier 1; downgrading its evidence
                        is the lie this rule exists to catch, t_1c332ad4)
  client-stamp-sha-mismatch
                        a client-tables stamp quotes the extraction's bytes,
                        not just its name: the rendered `data-sha256` must
                        equal the committed manifest's sha256 for that table
                        at that build
                        (`data/importer/client-oracle/manifest.json`).
                        Presence of a 64-hex sha proves nothing — a forged
                        pin (64 × `d`) passed the gate until t_6498f77d
                        closed it
  api-stamp-agreement   the market pin's evidence is api: an element whose
                        source names the market (`battle-net-api/
                        <region>:house:<id>`) carries `data-tier="api"` with
                        the snapshot's sha256 and BOTH captured stamps — and
                        never renders as `kb` (t_b7dd6e2e); an api stamp the
                        committed pins cannot verify is a refusal, never a
                        pass
  api-stamp-sha-mismatch
                        an api stamp quotes the committed meta, not just its
                        shape: `data-sha256`, `data-export-last-modified` and
                        `data-built-at` must each equal the committed pin's
                        (t_6498f77d's lesson, market edition)
  field-coverage        every rendered field maps to a matrix row, so a new
                        field cannot ship without its tier
  ladder-order          every row's order is the document's ladder order,
                        unless the row records a `reason:`
  silent-override       a page never prints a tier its row does not declare,
                        and never prints below a tier that can answer unless
                        the row records a `reason:`

Usage:
  precedence_gate.py [--self-test] [--root <dir>]

Exit 0 green; 1 names every failing rule on stdout; 3 the inputs are missing.
"""

import json
import os
import re
import shutil
import sys
import tempfile
from html.parser import HTMLParser
from pathlib import Path

from gates_common import REPO_ROOT as REPO
DOC = Path("docs") / "data-precedence.md"
GOLDEN = (Path(os.environ["NOTTHOTT_PRECEDENCE_GOLDEN"])
          if "NOTTHOTT_PRECEDENCE_GOLDEN" in os.environ
          else Path("site") / "golden")

# The tiers the ladder can name. `snapshot` is tier 1's dated sub-rank: the
# document's tie-break rule 4 puts a client-cache export one build earlier
# between the installed build and the server, so it ranks directly under
# `client` and is not a row of the ladder table.
TIERS = ("client", "snapshot", "server", "kb", "computed", "void")
LADDER = list(TIERS)
LADDER_ROWS = ("client", "server", "kb", "computed", "void")
AVAILABLE = ("client", "server", "kb", "computed")
# The market's field-scoped tier (t_b7dd6e2e): the pinned Battle.net Game
# Data API snapshot answers only the market fields the matrix names. It is
# a legal data-tier on a page and a legal matrix order entry, but NOT a row
# of the general ladder — the document's market-pin paragraph is its
# authority, and every market row records a reason: for ranking outside it.
API = "api"
RENDER_TIERS = TIERS + (API,)

# A stamp is evidence a reader can follow: a KB row names db/table/id, a
# pinned extract names its file and the three pins that reproduce it.
KB_SOURCE = re.compile(r"^[^/\s]+/[^/\s]+/\d+$")
# A KB-only group (seam contract §4.2): the row is the KB's by construction —
# the source names the table; no db/table/id triple exists to invent.
KB_BY_CONSTRUCTION = re.compile(r"^kb-by-construction/[^/\s]+$")
# The client extraction's evidence shape (t_1c332ad4): the source names
# the pinned export — client-tables/<build>/<Table>. The renderer emits it
# from `Stamp::ClientTable`, always with `data-tier="client"`.
CLIENT_SOURCE = re.compile(r"^client-tables/[^/\s]+/[^/\s]+$")
# A dated client-cache snapshot record (the EG Link quest cache): the source
# names the snapshot family and build, and the element carries the reduced
# file's three pins. Always data-tier="snapshot".
SNAPSHOT_SOURCE = re.compile(r"^snapshot/[^/\s]+/[^/\s]+$")
# The rendered api stamp (t_b7dd6e2e): the source names the market key the
# house id selects (`battle-net-api/<region>:house:<id>`); the sha256 must
# quote the committed snapshot's bytes and both captured stamps must equal
# the committed meta's — presence of a 64-hex sha proves nothing (the same
# lesson t_6498f77d taught the client stamps).
API_SOURCE = re.compile(r"^battle-net-api/([a-z]+):house:(\d+)$")
MARKET_DIR = Path("data") / "market"
EXTRACT_PINS = ("data-sha256", "data-licence", "data-upstream")
# The world DB's own stamp shape (Stamp::WorldDb): the db/table/id triple
# plus the database file's sha256 — no extract licence/upstream pair, because
# the DB is the model of record, not an external extract. The sha is the
# only pin this shape carries, so the gate verifies it against the model's
# npc_world_db_sha256 (real_model_gate passes it); presence alone is not
# truth, and a forged sha still fails (t_6498f77d's lesson, world-DB edition).
WORLD_DB_SOURCE = re.compile(r"^wow_forever\.db/[^/]+/[0-9]+$")


def world_db_sha() -> str:
    """The model's npc_world_db_sha256, read live so the self-test can pin it."""
    return os.environ.get("NOTTHOTT_WORLD_DB_SHA256", "").strip().lower()
# Self-test pins for the world-DB shape: the accept plant carries this sha
# (and the gate is given it as the model pin), the mismatch plant a different
# one under the same expected pin.
WORLD_DB_ACCEPT_SHA = "a1" * 32
WORLD_DB_WRONG_SHA = "b1" * 32
# The client oracle's committed pin (t_1c332ad4, re-pinned by t_ddf52eff):
# every table's sha256 at the pinned build. A rendered client stamp must
# quote this manifest's bytes, not just name it (t_6498f77d): the manifest
# is the committed record any host re-fetches and hash-verifies against.
ORACLE_MANIFEST = Path("data") / "importer" / "client-oracle" / "manifest.json"


def load_oracle_pins():
    """(build, {table: sha256}) from the committed oracle manifest.

    None when the manifest is missing, unreadable or malformed — the gate
    refuses a client stamp it cannot verify; it never waves one through.
    """
    try:
        manifest = json.loads((REPO / ORACLE_MANIFEST).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    build = manifest.get("build")
    tables = manifest.get("tables")
    if not isinstance(build, str) or not build or not isinstance(tables, dict):
        return None
    pins = {
        table: str(entry["sha256"])
        for table, entry in tables.items()
        if isinstance(entry, dict) and entry.get("sha256")
    }
    if not pins:
        return None
    return build, pins


def load_market_pins():
    """market_key -> the committed market meta, from data/market/*/meta.json.

    None when nothing can be read — the gate refuses an api stamp it cannot
    verify; it never waves one through (the oracle loader's rule).
    """
    try:
        market_dirs = sorted((REPO / MARKET_DIR).iterdir())
    except OSError:
        return None
    pins = {}
    for directory in market_dirs:
        try:
            meta = json.loads((directory / "meta.json").read_text(encoding="utf-8"))
        except (OSError, ValueError):
            return None
        key = meta.get("market_key")
        if not isinstance(key, str) or not key:
            return None
        if not all(
            isinstance(meta.get(name), str) and meta.get(name)
            for name in ("snapshot_sha256", "export_last_modified", "fetched_at")
        ):
            return None
        pins[key] = meta
    return pins or None


# The document key a renderer emits -> the matrix field(s) it draws. The
# matrix names fields the way the contract does (`item.sell_price`); the
# renderer names its columns the way the read model does. A key with no entry
# here is a rendered answer with no tier, and rule `field-coverage` refuses it.
FIELD_OF = {
    "sell_price_copper": ("item.sell_price",),
    "item_class": ("item.class",),
    "quality": ("item.quality",),
    "starts_quest": ("item.starts_quest",),
    "max_durability": ("item.max_durability",),
    # The quest-only-drop overlay's cells: server tier only — the overlay
    # is the only source that carries them (data-precedence.md, matrix).
    "quest_drop_kind": ("item.quest_drop_kind",),
    "quest_drop_name": ("item.quest_drop_name",),
    "quest_drop_zone": ("item.quest_drop_zone",),
    "quest_drop_levels": ("item.quest_drop_levels",),
    "quest_drop_chance": ("item.quest_drop_chance",),
    # The npc-page slice (CAPABILITIES row 4): the polestar overlay's
    # roster/spawn/drop cells are server tier (the overlay is the world DB
    # of record, derived from the pinned 71427 client oracle — the
    # 2026-12-15 CMaNGOS-retirement ruling), and the reduced EG Link
    # vendor cells are snapshot tier (`snapshot/eg-link/<build>`) —
    # data-precedence.md, the npc rows.
    "npc_name": ("npc.name",),
    "npc_subname": ("npc.subname",),
    "npc_level": ("npc.level",),
    "npc_rank": ("npc.rank",),
    "npc_faction_template": ("npc.faction_template",),
    "spawn_map": ("npc.spawn",),
    "spawn_x": ("npc.spawn",),
    "spawn_y": ("npc.spawn",),
    "spawn_z": ("npc.spawn",),
    "drop_item": ("npc.drop_item",),
    "drop_chance": ("npc.drop_chance",),
    "vendor_item": ("npc.vendor_item",),
    "vendor_cost": ("npc.vendor_cost",),
    "vendor_stack": ("npc.vendor_stack",),
    "vendor_special": ("npc.vendor_special",),
    # The spell & recipe slice (CAPABILITIES row 2): KB by construction
    # (seam contract §4.2) — the fields flip to the client tier per field,
    # each with its own measured diff (the oracle is pinned; a flip without
    # one is still a card).
    "name": ("spell.name",),
    "subtext": ("spell.subtext",),
    "category_name": ("spell.category",),
    "spell": ("entity.id",),
    "teaching_spell": ("recipe.teaching_spell",),
    "recipe_name": ("recipe.name",),
    "profession": ("recipe.profession",),
    "skill_tier": ("recipe.skill_tier",),
    "required_skill": ("recipe.required_skill",),
    "tool": ("recipe.tool",),
    "cooldown": ("recipe.cooldown",),
    "cooldown_ms": ("recipe.cooldown_ms",),
    "output_item_id": ("recipe.output_item",),
    "output_item_name": ("recipe.output_item_name",),
    "output_count": ("recipe.output_count",),
    "trivial_low": ("recipe.trivial_low",),
    "trivial_high": ("recipe.trivial_high",),
    "reagent_count": ("recipe.reagent_count",),
    "slot": ("recipe_reagent.slot",),
    "count": ("recipe_reagent.count",),
    "item_id": ("recipe_reagent.item",),
    "item_name": ("recipe_reagent.item_name",),
    # The market pin's cells (t_b7dd6e2e): api tier only — the pinned
    # Battle.net Game Data API snapshot is the only source that carries
    # them (docs/data-precedence.md, the market-pin paragraph).
    "market_unit_price": ("market.commodity_unit_price",),
    "market_quantity": ("market.commodity_quantity",),
    "market_time_left": ("market.commodity_time_left",),
    "market_export_as_of": ("market.export_as_of",),
    "market_fetched_at": ("market.fetched_at",),
    # The quest-page slice (CAPABILITIES row 3). The row's own identity
    # fields answer from the KB/merge today; detail-record fields answer
    # from the pinned merge (kb), and the client record's fields from the
    # dated EG Link snapshot (snapshot) — never conflated.
    "quest_level": ("quest.level",),
    "required_level": ("quest.required_level",),
    "faction": ("quest.faction",),
    "zone": ("quest.zone",),
    "start_npc": ("quest.start_npc",),
    "start_where": ("quest.place",),
    "end_npc": ("quest.end_npc",),
    "end_where": ("quest.place",),
    "quest_xp": ("quest.xp",),
    "repeatable": ("quest.repeatable",),
    "objective_text": ("quest.objective_text",),
    "objective_kind": ("quest.objectives",),
    "objective_target_name": ("quest.objectives",),
    "objective_count": ("quest.objectives",),
    "objective_row_text": ("quest.objectives",),
    "required_item_name": ("quest.required_items",),
    "reputation_faction": ("quest.reputation",),
    "reputation_value": ("quest.reputation",),
    "chain_quest_name": ("quest.chain",),
    "reward_item_name": ("quest.rewards",),
    "reward_effect": ("quest.rewards",),
    "description": ("quest.description",),
    "completion_text": ("quest.completion_text",),
    "flags": ("quest.flags",),
    "client_build": ("quest.client_build",),
    "provided_item_name": ("quest.provided_items",),
    # The zone-page slice (t_1c9aa4bc): the vocabulary is the client
    # AreaTable/Map export ingested into the KB's db2_areas/db2_maps, so the
    # page reads the KB row (tier kb) exactly as the item page does; the
    # quest aggregates are derived from the quest rows (kb-by-construction).
    "zone_area_id": ("zone.area_id",),
    "zone_name": ("zone.name",),
    "zone_type": ("zone.type",),
    "zone_parent": ("zone.parent",),
    "zone_continent": ("zone.continent",),
    "zone_level_range": ("zone.level_range",),
    "zone_quests": ("zone.quests",),
    "zone_exploration_level": ("zone.exploration_level",),
    # The zone page's data tables (t_267078f7): every row of the quest merge
    # whose own area id is the zone. Each document key names the column it
    # draws; all three read the merge's own quest row (tier kb,
    # `quests.json/quests/<id>`).
    "zone_quest_name": ("zone.quests_list",),
    "zone_quest_level": ("zone.quests_list",),
    "zone_quest_required_level": ("zone.quests_list",),
}

# Ladder-table prose -> tier id. The table names tiers in words; the gate needs
# ids, so it reads the bold label and maps it. An unrecognised row is a
# finding, not a silent skip.
LADDER_LABEL = {
    "client build": "client",
    "server data": "server",
    "kb": "kb",
    "computed": "computed",
    "unverified / void": "void",
}
BOLD = re.compile(r"^\*\*([^*]+)\*\*")


def table_after(text, heading):
    """Data rows of the first markdown table below `heading`, as cell lists."""
    rows, inside = [], False
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("#"):
            inside = heading.lower() in stripped.lower()
            continue
        if not inside or not stripped.startswith("|"):
            continue
        cells = [cell.strip() for cell in stripped.strip("|").split("|")]
        if all(cell and set(cell) <= set("-: ") for cell in cells):
            continue
        rows.append(cells)
    return rows


def parse_ladder(text):
    """The ladder table as tier ids, highest first."""
    rows = table_after(text, "## The ladder")
    problems, seq = [], []
    if not rows:
        return [], ["ladder-table: no table under '## The ladder'"]
    for row in rows[1:]:
        label = BOLD.match(row[1]) if len(row) > 1 else None
        if not label:
            problems.append(f"ladder-table: row {row[:1]} has no bold tier label")
            continue
        tier = LADDER_LABEL.get(label.group(1).strip().lower())
        if tier is None:
            problems.append(
                f"ladder-table: {label.group(1).strip()!r} is not a tier this "
                "gate can rank"
            )
            continue
        seq.append(tier)
    return seq, problems


def parse_matrix(text):
    """The field matrix: field -> {order, avail, today, reason}."""
    rows = table_after(text, "## The field matrix")
    problems, matrix = [], {}
    if not rows:
        return {}, ["field-coverage: no table under '## The field matrix'"]
    header = [cell.lower() for cell in rows[0]]
    expected = ["field", "surfaces", "client", "server", "kb", "computed",
                "answers today", "order", "note"]
    if header != expected:
        problems.append(
            f"field-coverage: matrix header is {header!r}, expected {expected!r}"
        )
    for row in rows[1:]:
        if len(row) != 9:
            problems.append(f"field-coverage: {len(row)} cells in {row[:1]}")
            continue
        if not (row[0].startswith("`") and row[0].endswith("`")):
            problems.append(f"field-coverage: {row[0]!r} is not backticked")
            continue
        field = row[0].strip("`")
        avail = {}
        for tier, cell in zip(("client", "server", "kb", "computed"), row[2:6]):
            word = cell.split()[0].rstrip(",;") if cell else ""
            if word not in ("yes", "partial", "no"):
                problems.append(
                    f"field-coverage: {field} {tier}={cell!r} is not "
                    "yes/partial/no"
                )
                word = "no"
            avail[tier] = word
        today = {part.strip() for part in row[6].split("+") if part.strip()}
        unknown = sorted(today - set(RENDER_TIERS))
        if unknown:
            problems.append(
                f"field-coverage: {field} answers today names unknown "
                f"tier(s) {unknown}"
            )
        matrix[field] = {
            "avail": avail,
            "today": today,
            "today_cell": row[6],
            "order": [part.strip() for part in row[7].split(">") if part.strip()],
            "note": row[8],
            "reason": "reason:" in row[8].lower(),
        }
    return matrix, problems


class Answers(HTMLParser):
    """Every element on a page that carries a rendered value."""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.elements = []

    def handle_starttag(self, tag, attrs):
        attributes = dict(attrs)
        if "data-value" in attributes:
            self.elements.append(attributes)


def rendered_pages(root):
    """(page label, element attrs) for every rendered answer under the tree."""
    golden = root / GOLDEN
    found = []
    for path in sorted(golden.rglob("index.html")):
        parser = Answers()
        parser.feed(path.read_text(encoding="utf-8"))
        label = str(path.relative_to(golden).parent) or "index.html"
        for attributes in parser.elements:
            found.append((label, attributes))
    return found


def check_ladder(violations, ladder, ladder_problems, matrix, matrix_problems):
    violations.extend(ladder_problems)
    violations.extend(matrix_problems)
    if ladder and ladder != list(LADDER_ROWS):
        violations.append(
            "ladder-table: the document's ladder reads "
            f"{'>'.join(ladder)}, the gate ranks { '>'.join(LADDER_ROWS) }"
        )
    for field, row in matrix.items():
        order = row["order"]
        if not order:
            violations.append(f"ladder-order: {field} has no order")
            continue
        unknown = [tier for tier in order if tier not in RENDER_TIERS]
        if unknown:
            violations.append(
                f"ladder-order: {field} names unknown tier(s) {unknown}"
            )
            continue
        subsequence = [tier for tier in LADDER if tier in order]
        if order != subsequence and not row["reason"]:
            violations.append(
                f"ladder-order: {field} order {'>'.join(order)} deviates from "
                "the ladder with no reason:"
            )
        unranked = [
            tier
            for tier in AVAILABLE
            if row["avail"].get(tier) in ("yes", "partial") and tier not in order
        ]
        if unranked and not row["reason"]:
            violations.append(
                f"ladder-order: {field} says {', '.join(unranked)} can answer "
                f"but its order {'>'.join(order)} does not rank "
                f"{'them' if len(unranked) > 1 else 'it'}"
            )


def check_answers(violations, answers, matrix, oracle, market_pins):
    if not answers:
        violations.append(
            "tier-required: no rendered answer under site/golden — a vacuous "
            "tree is red, not green"
        )
        return
    for page, attributes in answers:
        field = attributes.get("data-field")
        tier = attributes.get("data-tier")
        where = f"{page}: {field or attributes.get('data-value', '')!r}"

        # rule 2: every answer names a tier, and the tier is one the ladder has.
        if not tier:
            violations.append(f"tier-required: {where} carries no data-tier")
            continue
        if tier not in RENDER_TIERS:
            violations.append(
                f"tier-required: {where} names {tier!r}, which is not a ladder tier"
            )
            continue

        # rule 3: the tier agrees with the stamp shape beside it. A server
        # stamp is one of two shapes: the extract's pins (sha256/licence/
        # upstream — the durability extract) or the overlay's dataset pins
        # (sha256/version/commit — the quest-only-drop overlay rows). A
        # client stamp names the pinned oracle export and is never kb or
        # server: the oracle is tier 1.
        pins = [name for name in EXTRACT_PINS if name in attributes]
        source = attributes.get("data-source", "")
        client_source = CLIENT_SOURCE.match(source)
        if tier == "server":
            if client_source:
                violations.append(
                    f"client-stamp-agreement: {where} is server but its "
                    f"source {source!r} names the client oracle — client "
                    "evidence is data-tier=client, never a downgrade"
                )
            overlay_pins = "data-version" in attributes or "data-commit" in attributes
            if overlay_pins:
                required = ("data-sha256", "data-version", "data-commit")
            elif WORLD_DB_SOURCE.match(source):
                # The world DB row (Stamp::WorldDb): db/table/id + the DB
                # file's sha256, verified against the model's
                # npc_world_db_sha256. No extract licence/upstream pair is
                # expected — the DB is the model of record, not an extract.
                if not world_db_sha():
                    violations.append(
                        f"tier-stamp-agreement: {where} is a world DB row but "
                        "the gate has no model pin to verify its sha256 "
                        "against (expected NOTTHOTT_WORLD_DB_SHA256)"
                    )
                    continue
                if attributes.get("data-sha256", "").lower() != world_db_sha():
                    violations.append(
                        f"tier-stamp-agreement: {where} is a world DB row but "
                        f"its data-sha256 is not the model's "
                        f"npc_world_db_sha256"
                    )
                    continue
                required = ()
            else:
                required = ("data-sha256", "data-version", "data-commit") if overlay_pins \
                    else EXTRACT_PINS
            missing = [name for name in required if name not in attributes]
            if missing:
                violations.append(
                    f"tier-stamp-agreement: {where} is server but the element "
                    f"carries no {', '.join(missing)}"
                )
        elif tier == "kb":
            if API_SOURCE.match(source):
                violations.append(
                    f"api-stamp-agreement: {where} is kb but its source "
                    f"{source!r} names a pinned market snapshot — api "
                    "evidence is data-tier=api, never a downgrade"
                )
            elif pins:
                violations.append(
                    f"tier-stamp-agreement: {where} is kb but the element "
                    f"carries extract pin(s) {', '.join(pins)}"
                )
            elif not (KB_SOURCE.match(source) or KB_BY_CONSTRUCTION.match(source)):
                violations.append(
                    f"tier-stamp-agreement: {where} is kb but its source "
                    f"{source!r} is neither a db/table/id row nor a "
                    f"kb-by-construction/<table> name"
                )
        elif tier == "snapshot":
            missing = [name for name in EXTRACT_PINS if name not in attributes]
            if missing or not SNAPSHOT_SOURCE.match(source):
                violations.append(
                    f"snapshot-stamp-agreement: {where} is snapshot but the "
                    f"element is not a pinned snapshot record (source {source!r}"
                    + (f", missing {', '.join(missing)}" if missing else "")
                    + ")"
                )
        elif tier == "client":
            missing = [name for name in EXTRACT_PINS if name not in attributes]
            if missing or not client_source:
                violations.append(
                    f"client-stamp-agreement: {where} is client but the "
                    f"element is not a pinned client-oracle export "
                    f"(source {source!r}"
                    + (f", missing {', '.join(missing)}" if missing else "")
                    + ")"
                )
            elif oracle is None:
                violations.append(
                    f"client-stamp-sha-mismatch: {where} pins {source!r} but "
                    "the oracle manifest is missing, unreadable or malformed "
                    f"({ORACLE_MANIFEST}) — a client stamp that cannot be "
                    "verified is a refusal, never a pass"
                )
            else:
                # t_6498f77d: pin truth, not pin presence. The rendered sha
                # must be the committed manifest's sha256 for that table at
                # that build — a forged 64-hex string used to pass here.
                build, pins = oracle
                parts = source.split("/")
                oracle_build, oracle_table = parts[1], parts[2]
                rendered_sha = attributes.get("data-sha256", "")
                if oracle_build != build:
                    violations.append(
                        f"client-stamp-sha-mismatch: {where} pins build "
                        f"{oracle_build!r} but the manifest pins {build!r}"
                    )
                elif oracle_table not in pins:
                    violations.append(
                        f"client-stamp-sha-mismatch: {where} names table "
                        f"{oracle_table!r}, which the manifest does not pin "
                        f"at {build}"
                    )
                elif rendered_sha != pins[oracle_table]:
                    violations.append(
                        f"client-stamp-sha-mismatch: {where} sha "
                        f"{rendered_sha!r} is not the manifest's pin for "
                        f"{oracle_table} at {build} — a stamp that quotes "
                        "the oracle must quote its bytes"
                    )
        elif tier == "api":
            # The market pin's rule (t_b7dd6e2e): the stamp quotes the
            # committed meta — sha256 (the snapshot's bytes), the export
            # stamp and the fetch stamp — or it is refused by name. An api
            # stamp that cannot be verified is a refusal, never a pass.
            stamp_match = API_SOURCE.match(source)
            missing = [
                name
                for name in (
                    "data-sha256",
                    "data-export-last-modified",
                    "data-built-at",
                )
                if name not in attributes
            ]
            if stamp_match is None or missing:
                violations.append(
                    f"api-stamp-agreement: {where} is api but the element is "
                    f"not a pinned market snapshot (source {source!r}"
                    + (f", missing {', '.join(missing)}" if missing else "")
                    + ")"
                )
            elif market_pins is None:
                violations.append(
                    f"api-stamp-agreement: {where} pins {source!r} but the "
                    f"committed market pins under {MARKET_DIR} are missing, "
                    "unreadable or malformed — an api stamp that cannot be "
                    "verified is a refusal, never a pass"
                )
            else:
                market_key = f"{stamp_match.group(1)}:house:{stamp_match.group(2)}"
                meta = market_pins.get(market_key)
                if meta is None:
                    violations.append(
                        f"api-stamp-sha-mismatch: {where} names {market_key!r}, "
                        "which no committed market pin carries"
                    )
                elif attributes.get("data-sha256") != meta["snapshot_sha256"]:
                    violations.append(
                        f"api-stamp-sha-mismatch: {where} sha "
                        f"{attributes.get('data-sha256')!r} is not the "
                        f"committed snapshot's pin for {market_key} — a "
                        "stamp that quotes the pin must quote its bytes"
                    )
                elif (
                    attributes.get("data-export-last-modified")
                    != meta["export_last_modified"]
                ):
                    violations.append(
                        f"api-stamp-sha-mismatch: {where} export stamp "
                        f"{attributes.get('data-export-last-modified')!r} is "
                        f"not the committed pin's for {market_key}"
                    )
                elif attributes.get("data-built-at") != meta["fetched_at"]:
                    violations.append(
                        f"api-stamp-sha-mismatch: {where} built-at "
                        f"{attributes.get('data-built-at')!r} is not the "
                        f"committed pin's fetched_at for {market_key} — the "
                        "age is the captured fetch stamp, never a clock"
                    )
        else:
            violations.append(
                f"tier-stamp-agreement: {where} is {tier}, and the renderer's "
                "stamp carries only KB rows and pinned extracts — a tier with "
                "no stamp shape cannot be checked"
            )

        # rule 4: the rendered field is one the matrix names.
        if field is None:
            violations.append(
                f"field-coverage: {where} carries data-value but no data-field"
            )
            continue
        fields = FIELD_OF.get(field)
        if fields is None:
            violations.append(
                f"field-coverage: {where} has no matrix field — add it to the "
                "field matrix and to FIELD_OF"
            )
            continue
        for name in fields:
            if name not in matrix:
                violations.append(
                    f"field-coverage: {where} maps to {name!r}, which has no "
                    "matrix row"
                )
                continue

            # rule 6: the page prints the tier the row declares, and nobody
            # higher could have answered; a silent downgrade is red.
            row = matrix[name]
            if tier not in row["order"]:
                violations.append(
                    f"silent-override: {where} prints {tier}, which "
                    f"{name!r} does not rank ({'>'.join(row['order'])})"
                )
            if tier not in row["today"]:
                violations.append(
                    f"silent-override: {where} prints {tier}, but {name!r} "
                    f"declares answers today={row['today_cell']!r}"
                )
            if tier in row["order"] and not row["reason"]:
                higher = [
                    other
                    for other in row["order"][: row["order"].index(tier)]
                    if other in AVAILABLE
                    and row["avail"].get(other) in ("yes", "partial")
                ]
                if higher:
                    violations.append(
                        f"silent-override: {where} answers from {tier} while "
                        f"{'>'.join(higher)} can answer {name!r}; the row "
                        "records no reason:"
                    )


def run_checks(root):
    doc_path, golden = root / DOC, root / GOLDEN
    if not doc_path.is_file():
        return ["ladder-table: docs/data-precedence.md is missing"]
    if not golden.is_dir():
        return ["tier-required: site/golden is missing — nothing to check"]
    text = doc_path.read_text(encoding="utf-8")
    ladder, ladder_problems = parse_ladder(text)
    matrix, matrix_problems = parse_matrix(text)
    violations = []
    check_ladder(violations, ladder, ladder_problems, matrix, matrix_problems)
    check_answers(
        violations, rendered_pages(root), matrix, load_oracle_pins(), load_market_pins()
    )
    return violations


def report(violations):
    if violations:
        # One finding per (rule, detail): a field missing its tier on six pages
        # is one defect, and the page list keeps it followable.
        grouped, order = {}, []
        for line in violations:
            rule, _, rest = line.partition(": ")
            match = re.match(r"^(item/[\w.-]+|index\.html): (.*)$", rest)
            if match:
                key, page = (rule, match.group(2)), match.group(1)
            else:
                key, page = (rule, rest), None
            if key not in grouped:
                grouped[key] = []
                order.append(key)
            if page and page not in grouped[key]:
                grouped[key].append(page)
        for key in order:
            rule, detail = key
            pages = grouped[key]
            where = ""
            if pages:
                where = f" (on {', '.join(pages)})" if len(pages) <= 3 else (
                    f" (on {len(pages)} pages)"
                )
            print(f"PRECEDENCE_GATE FAIL {rule}: {detail}{where}")
        return 1
    print("PRECEDENCE_GATE OK every answer names its tier and the ladder holds")
    return 0


# --- self-test -----------------------------------------------------------------


def rewrite_row(text, field, mutate):
    """Rewrite one matrix row by field name; `mutate` edits the cell list."""
    lines = text.splitlines()
    prefix = f"| `{field}` |"
    for index, line in enumerate(lines):
        if line.startswith(prefix):
            cells = line.strip().strip("|").split("|")
            mutate(cells)
            lines[index] = "| " + " | ".join(cells) + " |"
            return "\n".join(lines) + "\n"
    raise AssertionError(f"matrix row {field!r} is gone — the plant cannot fire")


def drop_ladder_row(text, label):
    """Remove the ladder row whose bold label is `label`."""
    kept = [
        line
        for line in text.splitlines()
        if not line.strip().startswith("|") or label not in line
    ]
    if len(kept) == len(text.splitlines()):
        raise AssertionError(f"ladder row {label!r} is gone — the plant cannot fire")
    return "\n".join(kept) + "\n"


def plant_doc(text, rule):
    """The document-side lie each document rule exists to catch."""
    if rule == "ladder-table":
        return drop_ladder_row(text, "**computed**")

    def reorder(cells):
        cells[7] = " kb>void>client "

    if rule == "ladder-order":
        return rewrite_row(text, "item.item_level", reorder)

    def promote(cells):
        # The page prints item.sell_price from the KB while the client can
        # answer it; strip the row's recorded reason: — the silent downgrade.
        if "reason:" not in cells[8]:
            raise AssertionError("item.sell_price records no reason: to strip")
        cells[8] = cells[8].replace("reason:", "")

    if rule == "silent-override":
        return rewrite_row(text, "item.sell_price", promote)
    raise AssertionError(rule)


def _oracle_pin(table, forge=False):
    """(build, sha256) from the committed oracle manifest.

    `forge` swaps in 64 × 'd' — the exact forged pin the discovery seat's t_e7d5d192
    verify slipped past the gate. Everything else about the plant stays
    manifest-true, so the sha is the only lie in the cell.
    """
    manifest = json.loads((REPO / ORACLE_MANIFEST).read_text(encoding="utf-8"))
    sha = manifest["tables"][table]["sha256"]
    if forge:
        sha = "d" * 64
    return manifest["build"], sha


def _market_pin(market_key="us:house:111"):
    """The committed market meta for a plant — the true pin. Plants built
    from it are manifest-true except the one attribute each lies about."""
    pins = load_market_pins()
    if pins is None or market_key not in pins:
        raise AssertionError(
            f"the market pin {market_key!r} is gone — the plant cannot fire"
        )
    return pins[market_key]


def plant_page(root, rule):
    """The page-side lie each page rule exists to catch."""
    target = root / GOLDEN / "item" / "872" / "index.html"
    html = target.read_text(encoding="utf-8")
    if rule in ("world-db-stamp-accept", "world-db-stamp-sha-mismatch"):
        # The world DB shape on an npc page: same row, db/table/id + the
        # DB file sha, no extract licence/upstream pair. The accept plant
        # matches the model pin; the mismatch plant does not.
        target = root / GOLDEN / "npc" / "1" / "index.html"
        html = target.read_text(encoding="utf-8")
        match = re.search(r'<td[^>]*data-field="npc_name"[^>]*>', html)
        if match is None:
            raise AssertionError("world-db plant: npc/1 npc_name cell is gone — the plant cannot fire")
        cell = match.group(0)
        sha = WORLD_DB_ACCEPT_SHA if rule == "world-db-stamp-accept" else WORLD_DB_WRONG_SHA
        new_cell = re.sub(r'data-source="[^"]*"', 'data-source="wow_forever.db/npcs/1"', cell, count=1)
        new_cell = re.sub(r'data-sha256="[0-9a-f]{64}"', f'data-sha256="{sha}"', new_cell, count=1)
        new_cell = re.sub(r'\sdata-version="[^"]*"', '', new_cell, count=1)
        new_cell = re.sub(r'\sdata-commit="[^"]*"', '', new_cell, count=1)
        planted = html.replace(cell, new_cell, 1)
    elif rule == "tier-required":
        planted = html.replace(' data-tier="kb"', "", 1)
    elif rule == "tier-stamp-agreement":
        # The durability cell keeps its pins and is relabelled kb. The first
        # data-tier="server" on the page is the compact receipt, not the
        # cell — target the cell by its field so the plant stays the exact
        # lie the rule exists to catch as the template's element order moves.
        planted = re.sub(
            r'(<td[^>]*data-field="max_durability"[^>]*data-tier=")server(")',
            r"\1kb\2", html, count=1)
    elif rule == "client-stamp-agreement":
        # The oracle's evidence downgraded: a client-oracle source rendered
        # as server — exactly the lie a "just print it as the extract" patch
        # would ship. The pin itself stays manifest-true: this plant is the
        # downgrade, and only the downgrade.
        build, sha = _oracle_pin("DurabilityCosts")
        planted = re.sub(
            r'data-source="item_template_durability\.csv" data-sha256="[0-9a-f]{64}"',
            f'data-source="client-tables/{build}/DurabilityCosts" '
            f'data-sha256="{sha}"',
            html, count=1)
    elif rule == "client-stamp-sha-mismatch":
        # The forged pin (t_6498f77d): a client stamp in perfect shape —
        # tier, source, all three pins — whose sha256 is invented. Presence
        # is not truth: only the manifest's bytes make it the oracle.
        build, _ = _oracle_pin("ItemSparse", forge=True)
        planted = html.replace(
            'data-field="quality" data-value="Rare" '
            'data-source="wow_forever.db/items/872" '
            'data-built-at="2026-11-18T11:06:40Z" data-tier="kb"',
            f'data-field="quality" data-value="Rare" '
            f'data-source="client-tables/{build}/ItemSparse" '
            f'data-sha256="{"d" * 64}" '
            'data-licence="Blizzard DB2 data (c) Blizzard Entertainment, '
            'extracted by polestar forge-gamedata" '
            'data-upstream="https://us.cdn.blizzard.com/tpr/wow (CASC data) '
            'via polestar forge-gamedata" '
            'data-built-at="2026-11-18T11:06:40Z" data-tier="client"',
            1)
    elif rule == "field-coverage":
        planted = html.replace('data-field="quality"', 'data-field="made_up_fact"', 1)
    elif rule == "api-stamp-agreement":
        # The market pin's evidence downgraded: a battle-net-api source
        # rendered as kb — exactly the lie a "it's just a table row" patch
        # would ship. Every pin on the element stays market-true: this
        # plant is the downgrade, and only the downgrade.
        meta = _market_pin()
        planted = html.replace(
            "</body>",
            f'<span data-field="market_unit_price" data-value="1489999" '
            f'data-source="battle-net-api/us:house:111" '
            f'data-sha256="{meta["snapshot_sha256"]}" '
            f'data-export-last-modified="{meta["export_last_modified"]}" '
            f'data-built-at="{meta["fetched_at"]}" data-tier="kb"></span></body>',
            1,
        )
    elif rule == "api-stamp-sha-mismatch":
        # The forged market pin (t_6498f77d's lesson, market edition): an
        # api stamp in perfect shape — tier, source, export stamp, fetch
        # stamp — whose sha256 is invented. Only the committed snapshot's
        # bytes make it the pin.
        meta = _market_pin()
        planted = html.replace(
            "</body>",
            f'<span data-field="market_unit_price" data-value="1489999" '
            f'data-source="battle-net-api/us:house:111" '
            f'data-sha256="{"d" * 64}" '
            f'data-export-last-modified="{meta["export_last_modified"]}" '
            f'data-built-at="{meta["fetched_at"]}" data-tier="api"></span></body>',
            1,
        )
    else:
        raise AssertionError(rule)
    if planted == html:
        raise AssertionError(f"{rule}: the plant did not change the page")
    target.write_text(planted, encoding="utf-8")


def self_test():
    with tempfile.TemporaryDirectory(prefix="notthott-precedence-") as tmp:
        base = Path(tmp)
        clean = run_checks(REPO)
        if clean:
            print("PRECEDENCE_GATE SELF-TEST FAIL the live tree is not green:")
            for line in clean:
                print(f"  {line}")
            return 1

        cases = ("ladder-table", "tier-required", "tier-stamp-agreement",
                 "client-stamp-agreement", "client-stamp-sha-mismatch",
                 "api-stamp-agreement", "api-stamp-sha-mismatch",
                 "field-coverage", "ladder-order", "silent-override")

        # The world DB stamp shape, on its own: the same npc row with the
        # world DB pins (db/table/id + the DB file sha, no extract pair) must
        # pass under the model's npc_world_db_sha256, and a forged sha under
        # that same pin must be refused by name.
        saved_sha = os.environ.get("NOTTHOTT_WORLD_DB_SHA256")
        os.environ["NOTTHOTT_WORLD_DB_SHA256"] = WORLD_DB_ACCEPT_SHA
        try:
            world_ok = base / "world-db-ok"
            (world_ok / DOC).parent.mkdir(parents=True)
            shutil.copytree(REPO / GOLDEN, world_ok / GOLDEN)
            (world_ok / DOC).write_text(
                (REPO / DOC).read_text(encoding="utf-8"), encoding="utf-8"
            )
            plant_page(world_ok, "world-db-stamp-accept")
            accepted = run_checks(world_ok)
            if accepted:
                print("PRECEDENCE_GATE SELF-TEST FAIL a world DB stamp carrying "
                      "the model sha was refused:")
                for line in accepted:
                    print(f"  {line}")
                return 1
            print("planted world-db-stamp-accept: accepted with the model sha")

            world_bad = base / "world-db-bad"
            (world_bad / DOC).parent.mkdir(parents=True)
            shutil.copytree(REPO / GOLDEN, world_bad / GOLDEN)
            (world_bad / DOC).write_text(
                (REPO / DOC).read_text(encoding="utf-8"), encoding="utf-8"
            )
            plant_page(world_bad, "world-db-stamp-sha-mismatch")
            refused = [line for line in run_checks(world_bad)
                       if line.startswith("tier-stamp-agreement:")
                       and "not the model's npc_world_db_sha256" in line]
            if not refused:
                print("PRECEDENCE_GATE SELF-TEST FAIL a forged world DB sha was "
                      "not refused by name:")
                for line in run_checks(world_bad):
                    print(f"  {line}")
                return 1
            print("planted world-db-stamp-sha-mismatch: refused by name")
        finally:
            if saved_sha is None:
                os.environ.pop("NOTTHOTT_WORLD_DB_SHA256", None)
            else:
                os.environ["NOTTHOTT_WORLD_DB_SHA256"] = saved_sha

        for rule in cases:
            root = base / rule
            (root / DOC).parent.mkdir(parents=True)
            shutil.copytree(REPO / GOLDEN, root / GOLDEN)
            (root / DOC).write_text(
                (REPO / DOC).read_text(encoding="utf-8"), encoding="utf-8"
            )
            try:
                if rule in ("ladder-table", "ladder-order", "silent-override"):
                    (root / DOC).write_text(
                        plant_doc((root / DOC).read_text(encoding="utf-8"), rule),
                        encoding="utf-8",
                    )
                else:
                    plant_page(root, rule)
            except AssertionError as error:
                print(f"PRECEDENCE_GATE SELF-TEST FAIL {error}")
                return 1
            found = [line for line in run_checks(root) if line.startswith(rule + ":")]
            if not found:
                print(
                    f"PRECEDENCE_GATE SELF-TEST FAIL planted {rule} did not turn "
                    "the gate red by name:"
                )
                for line in run_checks(root):
                    print(f"  {line}")
                return 1
            print(f"planted {rule}: refused by name")
        print(f"self-test: all {len(cases) + 2} planted lies died by name")
    return 0


def main(argv):
    root = REPO
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    if "--self-test" in argv:
        code = self_test()
        if code == 0:
            print("PRECEDENCE_GATE OK self-test green")
        return code
    doc_path, golden = root / DOC, root / GOLDEN
    if not doc_path.is_file() or not golden.is_dir():
        print(f"PRECEDENCE_GATE FAIL inputs: {DOC} and {GOLDEN} must both exist")
        return 3
    return report(run_checks(root))


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
