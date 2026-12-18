#!/usr/bin/env python3
"""Build the derived wow_read.db façade from the static KB.

Not authority: every row carries source provenance. Trigram FTS gives exact
substring phrase matching with LIKE-equivalent results and much lower latency.
Default --if-changed is silent unless one of the five inputs changed, and it
tests that by content hash (the KB, the quest merge, the entity index, the quest
facts, the pinned quest-only drop dataset) rather than mtime: a re-copy resets
mtime without changing a byte.

Capability modes (none needs the KB or a built read model, and the build
above is untouched by them):
  python3 wow-sync/router/scripts/wow_read_build.py --header
  python3 wow-sync/router/scripts/wow_read_build.py --self-test
  python3 wow-sync/router/scripts/wow_read_build.py --replay testing/fixtures/read-build-durability/expected.json
  python3 wow-sync/router/scripts/wow_read_build.py --check-bindings [read-model.db | shape.json]
"""
import csv
import hashlib
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
from fractions import Fraction
from pathlib import Path

# Repo root: NOTTHOTT_HOME wins, else this file's tree (scripts -> router ->
# wow-sync -> repo).
REPO_ROOT = Path(os.environ.get("NOTTHOTT_HOME")
                 or Path(__file__).resolve().parents[3])
sys.path.insert(0, str(REPO_ROOT / "wow-sync/databases/recipes/wow-forever-db"))
try:
    import db_paths  # noqa: E402

    KB = db_paths.KB_DB
    OUT = db_paths.READ_DB
    _DB_PATHS_OK = True
except Exception:  # noqa: BLE001 — capability modes below are hermetic
    # A fresh checkout (CI, a worktree) holds no KB database directory, so
    # `db_paths` is absent. The capability modes must still run there; the
    # build re-raises this absence in `main()` before touching a path, which
    # is the same failure the import used to produce, one step later.
    KB = (REPO_ROOT / 'wow-sync/databases/recipes/wow-forever-db'
          / 'wow_forever.db')
    OUT = (REPO_ROOT / 'wow-sync/databases/recipes/wow-forever-db'
           / 'wow_read.db')
    _DB_PATHS_OK = False
TMP = OUT.with_suffix('.db.tmp')
# Objectives, required items, reputation and the chain are not in the KB: they
# come from the pfquest / questie-forever merge. It is a second dataset with its
# own age, so it is stamped separately and named on the page.
#
# The merge also carries 2,024 quests the KB never had (the KB is a strict
# subset: `wow-sync/router/recipes/quest-id-triage.md`). Those rows are added to
# r_quests here, stamped `source_db = quests.json` — never as a KB row the KB
# never held.
QUESTS_JSON = REPO_ROOT / 'wow-sync/databases/polestar/data/forever/quests.json'
# The merge's own manifest (sha256, licence, upstream, producer): where it
# declares a sha256, bytes that do not match refuse the build — the same
# corruption class as the durability extract and the pinned overlay.
QUESTS_MANIFEST = QUESTS_JSON.parent / 'source.json'
# The names behind a giver id, and the start/end links the merge leaves
# empty. Both were lost with the wow-leveling tree; the public upstream the
# lost producers read is pinned and live (Efficient Games' EG Link output,
# CC BY 4.0, `vendor/MANIFEST.json` clone `eg-link-output-wowf`), so
# `eg_quest_inputs.py` reduces exactly those facts into this module's
# polestar data folder. It is a name and giver authority only; the quest row
# itself still comes from the KB or the merge, and both are stamped. Its own
# manifest declares the produced bytes' sha256: a file that disagrees with
# the declaration refuses the build (the merge's rule, below).
QUEST_ENTITIES = (REPO_ROOT / 'wow-sync/databases/polestar/data/forever'
                  / 'quest-entities.json')
QUEST_ENTITIES_MANIFEST = (QUEST_ENTITIES.parent
                           / 'quest-entities.source.json')
# The client's own quest record: flavour text, completion log, flags and the
# item a quest hands over. Neither the KB nor the merge carries any of them;
# `eg_quest_inputs.py` reduces them from the same pinned EG Link output (the
# game's caches of the server's answers, CC BY 4.0). The client outranks
# both, per AGENTS.md: where it disagrees with the merge, the client's value
# is stored and the merge's is recorded as stale on the row. Within the
# client family a newer build outranks an older one, and the loser of that
# disagreement is kept in the record's `stale`.
QUEST_FACTS = (REPO_ROOT / 'wow-sync/databases/polestar/data/forever'
               / 'quest-facts.json')
QUEST_FACTS_MANIFEST = QUEST_FACTS.parent / 'quest-facts.source.json'
# The vendor manifest pins the third-party clones. It is the contract this file
# reads instead of embedding a neighbour's path: `testing/portability.py` fails a
# module that names another module's `router/`, and a dataset's manifest is the
# documented way in (AGENTS.md).
VENDOR_MANIFEST = REPO_ROOT / 'vendor/MANIFEST.json'
# The client's own UiMapID -> AreaID assignment, reduced to pairs and cited
# in-tree (t_4f16f7df). quests.json's `zone` is a UiMap id, while zone pages
# key on AreaTable ids; the namespaces collide numerically, so the merge's
# UiMap id is resolved through this pin, never joined to an area id raw. It
# lives beside the producing script (not under NOTTHOTT_HOME) so a fixture
# build and CI read the same committed pin as a real build.
UI_MAP_ASSIGNMENT = (Path(__file__).resolve().parents[1]
                     / 'client-oracle'
                     / 'ui-map-assignment-1.60.1.71427.json')

# Per-item max durability. The client build carries `DurabilityCosts` and
# `DurabilityQuality` but no per-item max durability, so a repair cost cannot
# be computed from the client or the KB alone (wow-site/PAGE-PARITY.md). The
# column subset under `cmangos-item-durability-1.12.1/` is the CMaNGOS
# classic-db `item_template.MaxDurability` column reduced to facts (GPL-3.0;
# upstream, commit, dump sha256 and terms are in its `source.json` manifest,
# beside the neighbour sources). It is joined additively onto `r_items` as
# `max_durability`: a row the extract does not name keeps its `r_items` row
# with NULL there, never a removed row and never an invented value. The item
# page that turns the column into a repair cost lands separately; this build
# only carries the fact and stamps where it came from.
DURABILITY_DIR = (REPO_ROOT / 'wow-sync/databases/polestar/data/sources'
                  / 'cmangos-item-durability-1.12.1')
DURABILITY_CSV = DURABILITY_DIR / 'item_template_durability.csv'
DURABILITY_MANIFEST = DURABILITY_DIR / 'source.json'

# The replacement registry (docs/durability-source-registry.json): the
# active source's standing, data-driven. A build reads the row for
# DURABILITY_DIR.name() and records it, so the renderer can tell a visitor
# that the recorded value is the stale 1.12.1 extract and the authoritative
# data is being replaced — or, once a current extract is registered, render
# that source's claim instead. A source the registry does not list, or marks
# superseded, refuses the build by name rather than being read blind.
DURABILITY_REGISTRY = REPO_ROOT / 'docs' / 'durability-source-registry.json'
DURABILITY_SOURCE_NAME = Path(DURABILITY_DIR).name

# The pinned named-item overlay (t_cee268e9): eight r_items rows the
# client-oracle@1.60.1.71427 re-pin lost. ItemSparse.csv — the importer's
# only name source — has no row for ids 16682-16689 (their chunks are
# TACT-encrypted), while Item.csv still carries all eight and ItemSet.csv:17
# still names the set. A named dataset read into r_items, never a Wowhead name
# injected into a client table, never a hardcoded page, and never a silent
# edit to wow_forever.db (a downloaded artifact the refresh replaces wholesale).
# Its own source.json declares the file's sha256 and version: bytes that
# disagree refuse the build, the same corruption class as the durability
# extract and the polestar overlay.
ITEM_NAME_OVERLAY_DIR = REPO_ROOT / 'data' / 'importer' / 'item-name-overlay'
ITEM_NAME_OVERLAY_FILE = ITEM_NAME_OVERLAY_DIR / 'magisters-regalia.json'
ITEM_NAME_OVERLAY_MANIFEST = ITEM_NAME_OVERLAY_DIR / 'source.json'

# Quality: the client's OverallQualityID and the KB's numeric `quality`
# column are the same field (verified item-for-item on the pinned build
# 1.60.1.71427: 0 mismatches over all 19,377 rows). The staged KB also
# carries a text `quality_name` beside it; older KB shapes carried only the
# text. `r_items.quality` keeps the KB's designation for the page, and
# `r_items.quality_id` carries the id the colour lookup and the search index
# key on. A text-only KB maps through the canonical names below; an unknown
# or NULL designation leaves the id NULL, which the renderer shows as a
# named absence (default colour), never a guessed quality.
QUALITY_NAME_TO_ID = {
    "Poor": 0,
    "Common": 1,
    "Uncommon": 2,
    "Rare": 3,
    "Epic": 4,
    "Legendary": 5,
    "Artifact": 6,
    "Heirloom": 7,
}


def _quality_id(row, item_cols):
    """The numeric quality id for one KB items row, or None when unnamed.

    The real KB declares `quality` INTEGER (the client id) and `quality_name`
    TEXT (the designation); the older shape declares only a TEXT `quality`
    holding the designation. The declared type decides which column is the
    id, so a numeric-looking text in the old shape is still read as the
    designation it is.
    """
    declared = {}
    pairs = item_cols.items() if isinstance(item_cols, dict) else item_cols
    for name, kind in pairs:
        declared[name] = (kind or "").upper()
    if "quality" in declared and "INTEGER" in declared["quality"]:
        return _int_or_none(row["quality"])
    text = row["quality_name"] if "quality_name" in declared else row["quality"]
    if text is None:
        return None
    return QUALITY_NAME_TO_ID.get(str(text).strip())
DURABILITY_STATUSES = frozenset({'current', 'stale-pending-replacement',
                                 'superseded'})


def _durability_replacement_meta():
    """The active source's registry row, as read-model meta.

    Data, not a page special case: the registry names the standing of the
    source the build is reading, and the build records it so the renderer
    can (a) attach the replacement-pending note to the known value while no
    current extract has landed, or (b) render the current source's claim.
    An unlisted or superseded source refuses here, by name, instead of being
    read as if it were authoritative.
    """
    try:
        registry = json.loads(DURABILITY_REGISTRY.read_text(encoding='utf-8'))
    except OSError:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: no durability source registry at '
            f'{DURABILITY_REGISTRY}; the active source {DURABILITY_SOURCE_NAME} '
            f'cannot be recorded as current or stale')
    except ValueError as exc:
        raise SystemExit(f'WOW_READ_BUILD refusal: {DURABILITY_REGISTRY} is not JSON: {exc}')
    entry = (registry.get('sources') or {}).get(DURABILITY_SOURCE_NAME)
    if entry is None:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: durability source {DURABILITY_SOURCE_NAME} '
            f'is not listed in {DURABILITY_REGISTRY}; a tier-2 source must be '
            f'registered current or stale-pending-replacement before a build '
            f'reads it')
    status = entry.get('status')
    if status not in DURABILITY_STATUSES:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: {DURABILITY_SOURCE_NAME} has unknown '
            f'registry status {status!r}')
    if status == 'superseded':
        raise SystemExit(
            f'WOW_READ_BUILD refusal: {DURABILITY_SOURCE_NAME} is superseded by '
            f"{entry.get('replacement')!r}; the build must read the replacement, "
            f'not the superseded extract')
    return {
        'durability_replacement_status': status,
        'durability_replacement_note': '' if status == 'current'
        else str(entry.get('note') or ''),
        'durability_replacement_claim': '' if status == 'stale-pending-replacement'
        else str(entry.get('claim') or ''),
    }

# The reads and writes of the durability answer this build carries. `kb_items`
# is a source read: more KB items means more `r_items` rows. The extract and
# its manifest are source reads too: a different extract joins different
# `max_durability` values, and a manifest whose sha256 disagrees with the
# extract bytes refuses the build instead of joining them. `--check-bindings`
# proves each varying read reaches the answer; `--header` prints this table.
BINDINGS = {
    "reads": {
        "kb_items": {"kind": "source", "varies": True,
                     "why": "every KB items row becomes an r_items row, with or without an extract row beside it"},
        "item_name_overlay": {"kind": "source", "varies": True,
                              "why": "a pinned named overlay row backfills an r_items id the KB lost, stamped with its own dataset"},
        "durability_extract": {"kind": "source", "varies": True,
                               "why": "the CMaNGOS item_template.MaxDurability subset joined onto r_items.max_durability by item id"},
        "durability_manifest": {"kind": "source", "varies": True,
                                "why": "source.json declares the extract's sha256, licence and upstream; a mismatch refuses the join"},
    },
    "writes": {
        "r_items": ["id", "name", "item_class", "quality", "quality_id",
                    "sell_price_copper", "starts_quest", "wowhead",
                    "source_db", "source_table", "source_id", "built_at",
                    "max_durability"],
        "v_items": ["id", "name", "item_class", "quality", "quality_id",
                    "sell_price_copper", "starts_quest", "wowhead",
                    "source_db", "source_table", "source_id", "built_at",
                    "max_durability"],
        "read_model_meta_keys": ["durability_extract", "durability_sha256",
                                         "durability_rows", "durability_absent",
                                         "durability_licence", "durability_upstream",
                                         "durability_replacement_status",
                                         "durability_replacement_note",
                                         "durability_replacement_claim"],
    },
}


def item_name_overlay(file=None, manifest=None):
    """Read the pinned named-item overlay: (stamp) with rows and pins.

    A row that cannot print its dataset, version and sha256 is
    indistinguishable from a hand-entered one, so the manifest's declaration
    is verified against the file's bytes before any row is returned — the
    same corruption class as the durability extract and the polestar overlay.
    An absent manifest (a fresh checkout, the fixture home) is a NAMED ABSENCE,
    never a refusal and never a silent empty answer: the build records it in
    read_model_meta. The rows are r_items-shaped tuples in the declared column
    order, minus built_at/max_durability which the items group joins itself.
    The sell prices are pinned to one HISTORICAL tree, not to this build: the
    manifest declares that tree's KB build and read-model stamp, and the
    dataset's own `sell_price_source` must name both or the build refuses.
    """
    stamp = {'absent': '', 'path': '', 'sha256': '', 'version': '',
             'dataset': '', 'source_table': '', 'rows': [],
             'sell_price_build': '', 'sell_price_built_at': ''}
    overlay_file = Path(file) if file is not None else ITEM_NAME_OVERLAY_FILE
    overlay_manifest = (Path(manifest) if manifest is not None
                        else ITEM_NAME_OVERLAY_MANIFEST)
    if not overlay_manifest.is_file():
        stamp['absent'] = (f'no {overlay_manifest.name} beside '
                           f'{overlay_file.name}; the named-item '
                           f'overlay is a named absence')
        return stamp
    try:
        manifest_doc = json.loads(
            overlay_manifest.read_text(encoding='utf-8'))
        document = json.loads(
            overlay_file.read_text(encoding='utf-8'))
    except (OSError, ValueError) as exc:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: named-item overlay is unreadable: {exc}')
    actual = sha(overlay_file)
    declared = str(manifest_doc.get('sha256') or '')
    if declared != actual:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: named-item overlay '
            f'{overlay_file.name} hashes to {actual}, but '
            f'{overlay_manifest.name} declares {declared}. The '
            f'pinned dataset is corrupt; no overlay row is imported.')
    version = str(manifest_doc.get('version') or '')
    dataset = str(document.get('dataset') or '')
    table = str(document.get('source_table') or '')
    if not version or not dataset or not table \
            or dataset != str(manifest_doc.get('dataset') or ''):
        raise SystemExit(
            'WOW_READ_BUILD refusal: named-item overlay carries no dataset '
            'pins, or the file and its manifest disagree on the dataset name')
    # The pinned sell prices come from the pre-#623 tree, never from this
    # build. The manifest declares that tree's build and read-model stamp;
    # the dataset's own source sentence must name both, so the receipt can
    # print a true age instead of "same build" from the assembly stamp.
    pin_build = str(manifest_doc.get('sell_price_source_build') or '')
    pin_built_at = str(manifest_doc.get('sell_price_source_built_at') or '')
    named_source = str(document.get('sell_price_source') or '')
    if named_source and (not pin_build or not pin_built_at
                         or pin_build not in named_source
                         or pin_built_at not in named_source):
        raise SystemExit(
            'WOW_READ_BUILD refusal: named-item overlay sell prices are '
            'pinned to a historical tree but the manifest and the dataset '
            'do not agree on its build and read-model stamp')
    raw_rows = document.get('items')
    if not isinstance(raw_rows, list) or not raw_rows:
        raise SystemExit(
            'WOW_READ_BUILD refusal: named-item overlay declares no rows')
    if len(raw_rows) != _int_or_none(manifest_doc.get('rows')):
        raise SystemExit(
            'WOW_READ_BUILD refusal: named-item overlay row count disagrees '
            'with its manifest')
    rows = []
    seen = set()
    for raw in raw_rows:
        ident = _int_or_none(raw.get('id'))
        name = raw.get('name')
        quality = raw.get('quality')
        quality_id = _int_or_none(raw.get('quality_id'))
        sell = _int_or_none(raw.get('sell_price_copper'))
        if ident is None or ident in seen or not name or not quality \
                or quality_id is None or sell is None \
                or QUALITY_NAME_TO_ID.get(quality) != quality_id \
                or raw.get('starts_quest') not in (None, '') \
                or raw.get('wowhead') not in (None, ''):
            raise SystemExit(
                f'WOW_READ_BUILD refusal: named-item overlay row '
                f'{raw.get("id")!r} cannot name its id, name, quality, '
                f'price and honest absences')
        seen.add(ident)
        rows.append((ident, name, raw.get('item_class'), quality,
                     quality_id, sell, None, None, dataset, table, ident))
    stamp.update(path=str(overlay_file), sha256=actual,
                 version=version, dataset=dataset, source_table=table,
                 sell_price_build=pin_build,
                 sell_price_built_at=pin_built_at,
                 rows=rows)
    return stamp


# The quest-only drop overlay.
#
# `wow_forever.db`'s `item_sources` is built upstream (`gBlaku/wow-forever-kb`,
# `vmangos_loot.py`) with `if chance < 0: continue  # quest-only drop`. A
# negative `ChanceOrQuestChance` in the mangos schema means a quest-only drop,
# so every such row is discarded before the item enters the builder's map and
# the item gets no source record at all. 1,940 of the 2,837 distinct
# quest-objective items have zero `item_sources` rows because of it.
#
# The pinned polestar dataset normalises that sign (-80 becomes chance: 80) and
# still holds the rows. This overlay reads them into `wow_read.db` and never
# into `wow_forever.db`: the KB is a downloaded artifact that
# `wow_kb_refresh.py` replaces wholesale, so a row written into it dies at the
# next tick, and it is not ours to edit.
#
# Every overlay row carries the dataset, its version, its release and the
# sha256 of the file it came from. A row whose provenance cannot be printed is
# indistinguishable from a hand-entered one, so it is not allowed in: the
# columns are NOT NULL and the insert only runs once the hash is verified
# against the dataset's own `datapackage.json`.
#
# Scope is the quest-objective item set with no usable KB source, not the whole
# 38,105-row dataset. A whole-table import is a different decision with its own
# blast radius on the item and NPC pages.
OVERLAY_CLONE = 'polestar'
OVERLAY_DATASET = 'polestar'
OVERLAY_SOURCE_FILE = 'forever-db/data/item_source.jsonl'
OVERLAY_PACKAGE_FILE = 'forever-db/datapackage.json'
# The NPC overlay files: the dataset's own npc roster (names, levels, rank,
# faction) and spawn points. The client tables carry no NPC roster and no
# spawn position (docs/data-precedence.md, the census paragraph) — the KB's
# `npcs` table is an empty named absence at the oracle build (#584) — so
# these two files are what a visitor-facing NPC page can cite. Like the
# drop overlay they are never written into the KB: the read model joins
# them, the stamps travel with the rows.
QUEST_REWARD_FILE = 'forever-db/data/quest_reward.jsonl'
# The reward kinds the item page's "Reward from" table can cite: an item the
# quest hands out, or an item in one of its choice slots. Reputation rows are
# a different relation (the quest page's `r_quest_detail.reputation`).
REWARD_KINDS = ('item', 'choice')
OVERLAY_NPC_FILE = 'forever-db/data/npc.jsonl'
OVERLAY_SPAWN_FILE = 'forever-db/data/spawn.jsonl'
# The vendor stock the read model joins for "what do they sell": reduced by
# `eg_quest_inputs.py --vendors` from the pinned EG Link clone's `vendors`
# dataset (the game's own caches — the only vendor-stock source left after
# the CMaNGOS retirement). The manifest declares the produced bytes' sha256;
# a file that disagrees refuses the build, the same corruption class as the
# quest merge and the durability extract.
NPC_VENDOR_JSON = (REPO_ROOT / 'wow-sync/databases/polestar/data/forever'
                   / 'npc-vendors.json')
NPC_VENDOR_MANIFEST = (REPO_ROOT / 'wow-sync/databases/polestar/data/forever'
                       / 'npc-vendors.source.json')
# The object table is a name authority only: the KB has no object rows, so a
# row found in an object would otherwise print as an unresolved id. It never
# contributes a source row of its own.
OVERLAY_NAME_FILE = 'forever-db/data/object.jsonl'
# The page's vocabulary. The dataset names what the target is; the page groups
# by what the rows mean to a visitor, so an npc is a drop, an object is found in
# the world, and a container item is opened.
OVERLAY_KIND = {'npc': 'drop', 'object': 'object', 'item': 'container'}
# A kind here is a source a visitor can act on. 'quest' is a reward and
# 'crafted' is a recipe output, so neither counts as a source this overlay can
# stand in for: an item with only those stays in the gap, and its page says so.
USEFUL_SOURCE_KINDS = ('drop', 'vendor', 'object', 'container')
OVERLAY_EXTRA = 'quest-only drop'

OVERLAY_DDL = '''
    CREATE TABLE item_source_overlay(
      item_id INTEGER NOT NULL,      -- the item the page is for
      kind TEXT NOT NULL,            -- page vocabulary: drop / object / container
      source_kind TEXT NOT NULL,     -- dataset vocabulary: npc / object / item
      source_id INTEGER NOT NULL,    -- the creature, object or container id
      name TEXT,                     -- resolved name; NULL is an honest absence
      zone TEXT, min_level INTEGER, max_level INTEGER,
      extra TEXT, chance REAL,       -- the dataset's value, sign already normalised
      dataset TEXT NOT NULL, dataset_version TEXT NOT NULL,
      dataset_release TEXT NOT NULL, dataset_commit TEXT NOT NULL,
      source_file TEXT NOT NULL, source_sha256 TEXT NOT NULL,
      built_at TEXT NOT NULL,
      PRIMARY KEY(item_id, source_kind, source_id));
    CREATE INDEX ix_item_source_overlay_item ON item_source_overlay(item_id);
'''

# The NPC surfaces (CAPABILITIES row 4): where the creature stands, what it
# drops, and what it sells. All three are overlay/server-tier tables: the
# client build carries no spawn position, no drop table and no vendor list
# (docs/data-precedence.md, the census paragraph), so every row carries the
# pinned dataset's provenance columns verbatim — the same NOT NULL shape the
# drop overlay enforces. `r_npc_drops` is the reverse index of the dataset's
# npc-kind `item_source` rows (the whole npc kind, NOT the item page's
# quest-only scope). The roster/spawns/drops/vendor rows come from the planned
# Wave 3 combined data file (`npc-vendors.json`, sha-pinned by its manifest):
# the roster/spawn/drop rows carry the polestar overlay stamp, vendor rows the
# EG Link snapshot stamp (source/sha256/licence/upstream), and `r_npc_absence`
# carries each NPC's named absence reasons verbatim. Per-standing vendor
# prices, barter trades and cost items are their own tables — a missing
# standing is a named absence, never 0c.
NPC_DDL = '''
    CREATE TABLE r_npc_spawns(npc_id INTEGER NOT NULL, ordinal INTEGER NOT NULL,
      map INTEGER, x REAL, y REAL, z REAL,
      dataset TEXT NOT NULL, dataset_version TEXT NOT NULL,
      dataset_release TEXT NOT NULL, dataset_commit TEXT NOT NULL,
      source_file TEXT NOT NULL, source_sha256 TEXT NOT NULL,
      built_at TEXT NOT NULL, PRIMARY KEY(npc_id, ordinal));
    CREATE INDEX ix_r_npc_spawns_npc ON r_npc_spawns(npc_id);
    CREATE TABLE r_npc_drops(npc_id INTEGER NOT NULL, item_id INTEGER NOT NULL,
      chance REAL,
      dataset TEXT NOT NULL, dataset_version TEXT NOT NULL,
      dataset_release TEXT NOT NULL, dataset_commit TEXT NOT NULL,
      source_file TEXT NOT NULL, source_sha256 TEXT NOT NULL,
      built_at TEXT NOT NULL, PRIMARY KEY(npc_id, item_id));
    CREATE INDEX ix_r_npc_drops_npc ON r_npc_drops(npc_id);
    CREATE TABLE r_npc_vendor(npc_id INTEGER NOT NULL, item_id INTEGER NOT NULL,
      stack INTEGER, sources INTEGER, limited INTEGER, stock_max INTEGER,
      source TEXT NOT NULL, sha256 TEXT NOT NULL, licence TEXT NOT NULL,
      upstream TEXT NOT NULL, built_at TEXT NOT NULL,
      PRIMARY KEY(npc_id, item_id));
    CREATE INDEX ix_r_npc_vendor_npc ON r_npc_vendor(npc_id);
    -- The entry's per-standing copper prices (4 Neutral, 5 Friendly,
    -- 6 Honored, 7 Revered, 8 Exalted). A standing with no row is a
    -- named absence for that standing, never 0c. The EG snapshot records
    -- only the standings it observed, so the row set is the truth.
    CREATE TABLE r_npc_vendor_price(npc_id INTEGER NOT NULL,
      item_id INTEGER NOT NULL, standing INTEGER NOT NULL,
      cost_copper INTEGER NOT NULL, built_at TEXT NOT NULL,
      PRIMARY KEY(npc_id, item_id, standing));
    CREATE INDEX ix_r_npc_vendor_price_item ON r_npc_vendor_price(item_id);
    -- The entry's barter trades as the snapshot recorded them:
    -- {"<key>": {"<standing>": <amount>}} flattened to one row per
    -- (entry, key, standing). Rendered in their own form, never as copper.
    CREATE TABLE r_npc_vendor_bartered(npc_id INTEGER NOT NULL,
      item_id INTEGER NOT NULL, ordinal INTEGER NOT NULL, key TEXT NOT NULL,
      standing INTEGER NOT NULL, amount INTEGER NOT NULL, built_at TEXT NOT NULL,
      PRIMARY KEY(npc_id, item_id, ordinal, key, standing));
    -- The entry's non-copper cost items: itemId trades and currencyId
    -- trades (Honor Points and friends), each with its amount.
    CREATE TABLE r_npc_vendor_cost_item(npc_id INTEGER NOT NULL,
      vendor_item_id INTEGER NOT NULL, ordinal INTEGER NOT NULL,
      amount INTEGER NOT NULL, item_id INTEGER, currency_id INTEGER,
      name TEXT, built_at TEXT NOT NULL,
      PRIMARY KEY(npc_id, vendor_item_id, ordinal));
    -- The per-NPC named absences for sections the file records as absent:
    -- the reason text the page prints, carrying the searched dataset and
    -- its coverage, never a blank or an invented empty value.
    CREATE TABLE r_npc_absence(npc_id INTEGER PRIMARY KEY,
      name TEXT, spawns TEXT, drops TEXT, vendor TEXT);
    -- The world DB's own NPC row for the ids it holds (179), joined by
    -- npc_id. The overlay's roster columns and the world DB's
    -- classification/creature_type/creature_family/display_ids are
    -- different facts from different datasets; the page shows both and
    -- never lets one stand in for the other. present=0 means the world DB
    -- has no row for this npc (the roster of record is the overlay).
    CREATE TABLE r_npc_world_db(npc_id INTEGER PRIMARY KEY,
      present INTEGER NOT NULL, in_overlay INTEGER NOT NULL,
      world_db_only INTEGER NOT NULL, classification INTEGER,
      creature_type INTEGER, creature_family INTEGER, display_ids TEXT,
      name_matches_overlay INTEGER, world_db_name TEXT);
'''

# The search index's two KB-only row tables. Spells and sets live in
# `wow_forever.db` and nowhere in the read model, while the FTS tables are
# contentless: a MATCH returns rowids and every selected column is NULL. The
# names therefore have to be mirrored here, in the same shape `r_items`,
# `r_quests` and `r_npcs` already have, so the search's rowid join has a row to
# join to. The ids are the tables' own text columns cast to integers; both are
# numeric and unique in the live KB, and a row whose id is not a number cannot
# be addressed by a route either, so it is skipped rather than invented.
SPELLS_DDL = '''
    CREATE TABLE r_spells(id INTEGER PRIMARY KEY, name TEXT, subtext TEXT,
      category_name TEXT, built_at TEXT);
'''
SETS_DDL = '''
    CREATE TABLE r_sets(id INTEGER PRIMARY KEY, name TEXT, profession TEXT,
      pieces INTEGER, built_at TEXT);
'''
# The craft tables: what the game can produce, who learns it, and what it
# costs. Like spells and sets they are KB-only tables (seam contract §4.2), so
# they carry `built_at` and their source is the KB by construction — but the
# KB's recipe rows already carry their own per-row provenance (`source`,
# `build`, `generated_at`, plus the skill and cooldown sources), which is
# copied verbatim rather than re-attributed: the row says where it came from,
# and the group's age is the KB input's own (GROUP_INPUTS below).
# `r_recipes` is keyed by the recipe's spell id — unique upstream, and the id
# of the spell that teaches it, so "who learns it" joins `r_spells` on the
# same number. `r_recipe_reagents` is the cost: one row per slot, keyed
# (spell_id, slot). The indexes are the two reverse questions a page asks —
# "how do I craft this item" and "what can I craft with this item" — plus the
# profession axis, the same one-index-per-query-axis shape as ix_r_quests_zone.
RECIPES_DDL = '''
    CREATE TABLE r_recipes(spell_id INTEGER PRIMARY KEY, name TEXT,
      profession TEXT, skill_tier INTEGER, required_skill INTEGER,
      skill_source TEXT, tool TEXT, cooldown TEXT, cooldown_ms INTEGER,
      cooldown_source TEXT, output_item_id INTEGER, output_item_name TEXT,
      output_count INTEGER, trivial_low INTEGER, trivial_high INTEGER,
      reagent_count INTEGER, source TEXT, build TEXT, generated_at TEXT,
      built_at TEXT);
    CREATE INDEX ix_r_recipes_output ON r_recipes(output_item_id);
    CREATE INDEX ix_r_recipes_profession ON r_recipes(profession);
'''
RECIPE_REAGENTS_DDL = '''
    CREATE TABLE r_recipe_reagents(spell_id INTEGER NOT NULL,
      slot INTEGER NOT NULL, item_id INTEGER, item_name TEXT,
      count INTEGER, built_at TEXT, PRIMARY KEY(spell_id, slot));
    CREATE INDEX ix_r_recipe_reagents_item ON r_recipe_reagents(item_id);
'''
SEARCH_GROUP_DDL = {'spells': SPELLS_DDL, 'sets': SETS_DDL}

# A placeholder title is not content. The merge carries 126 of them; they must
# never gain a page, because a page titled `<NYI> ...` would look like coverage.
# `<TEST>` is the 126th: id 241, "<TEST> HEY MISTER WILSON!".
PLACEHOLDER_MARKERS = ('<unused>', '<nyi>', '<txt>', '[deprecated]', '<test>')
PLACEHOLDER_PHRASES = ('do not use',)


def placeholder_title(title):
    """True when the title is a marker, deprecated stub or test row.

    Matching is on the marker anywhere in the title: the merge writes
    `<NYI> <TXT> ...` and `<UNUSED>Infused Bandages` as well as bare markers.
    """
    low = (title or '').strip().lower()
    return (any(marker in low for marker in PLACEHOLDER_MARKERS)
            or any(phrase in low for phrase in PLACEHOLDER_PHRASES))


def _int_id(raw):
    """A spell or set id as the integer its route takes, or None.

    The two tables store every id as text. SQLite silently refuses a text
    column against an integer parameter, and a non-numeric id has no page to
    link to, so an unreadable value is skipped rather than guessed at.
    """
    try:
        value = int(raw)
    except (TypeError, ValueError):
        return None
    return value if value > 0 else None


def _piece_count(raw):
    """How many item ids one set records, or None when the list is unreadable.

    The column is a JSON array of item ids. An empty list is zero pieces; a
    value that is not an array is `None`, because "records no pieces" and
    "the list cannot be read" are different facts and the search row prints
    the count only when it knows it.
    """
    try:
        ids = json.loads(raw if raw else '[]')
    except (TypeError, ValueError):
        return None
    if not isinstance(ids, list):
        return None
    count = 0
    for value in ids:
        try:
            int(value)
        except (TypeError, ValueError):
            continue
        count += 1
    return count


def _load_entities():
    """(names, links) from the committed index; empty when it is absent."""
    if not QUEST_ENTITIES.is_file():
        return {'npc': {}, 'object': {}, 'item': {}}, {}
    document = json.loads(QUEST_ENTITIES.read_text(encoding='utf-8'))
    names = {kind: {int(ident): name for ident, name in found.items()}
             for kind, found in (document.get('names') or {}).items()}
    links = {int(quest_id): entry
             for quest_id, entry in (document.get('links') or {}).items()}
    return names, links


def _load_client_facts():
    """(facts by quest id, provenance) from the copied client index.

    A missing index is an absence the build meta names, not a failed build: CI
    has no client cache and the read model must still serve every quest the KB
    and the merge hold.

    Format 2 ranks sources (installed client, then snapshots, then the server
    dump) and picks per field, so each record names the source that supplied it
    and may carry the loser of a disagreement in `stale`. Format 1 had one
    source for the whole file; it is still read so an older index does not
    break a build.
    """
    if not QUEST_FACTS.is_file():
        return {}, {}
    document = json.loads(QUEST_FACTS.read_text(encoding='utf-8'))
    facts = {int(quest_id): entry
             for quest_id, entry in (document.get('quests') or {}).items()}
    sources = document.get('sources') or {}
    if not isinstance(sources, dict):
        return facts, {}
    # The file's own "client of record": the newest client/snapshot source,
    # used only for the meta line. Each row carries its own source.
    builds = [meta.get('build') or '' for name, meta in sources.items()
              if name.startswith(('client/', 'snapshot/')) and meta.get('build')]
    installed = [meta.get('build') or '' for name, meta in sources.items()
                 if name.startswith('client/') and meta.get('build')]
    attribution = ''
    for name, meta in sources.items():
        if name.startswith('client/'):
            attribution = meta.get('attribution') or ''
            break

    def _newest(names_):
        """The newest build string, by version numbers; '' when none parses."""
        def key(value):
            try:
                return tuple(int(part) for part in value.split('.'))
            except ValueError:
                return (0,)
        return max(names_, key=key) if names_ else ''

    return facts, {'build': _newest(installed) or _newest(builds),
                   'attribution': attribution or 'Efficient Games, CC BY 4.0',
                   'sources': sources,
                   'scope': document.get('scope') or {}}


def _words(text):
    """Whitespace-normalised text, for deciding whether two sources conflict."""
    return ' '.join((text or '').split())


def _resolved_names(entries, kind, maps):
    """Comma-joined names for one start/end kind, or None when none resolve."""
    names = []
    for entry in entries or []:
        name = maps.get(kind, {}).get(int(entry))
        if name and name not in names:
            names.append(name)
    return ', '.join(names) or None


def sha(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def _load_durability(csv_path=None, manifest_path=None):
    """(entry -> max durability, meta) from the CMaNGOS column subset.

    A missing extract is a named absence in the meta, not a failed build and
    not invented values: every `r_items` row is still written, with NULL
    `max_durability`. A present extract whose bytes are not the ones its own
    `source.json` manifest declares is corruption, and the build refuses
    rather than join values it cannot attribute (the overlay's rule).
    `csv_path`/`manifest_path` default to the committed extract beside the
    neighbour sources; the capability modes pass temp fixtures through the
    same code path instead of a second reader.
    """
    csv_path = Path(csv_path) if csv_path is not None else DURABILITY_CSV
    manifest_path = (Path(manifest_path) if manifest_path is not None
                     else DURABILITY_MANIFEST)
    meta = {'durability_extract': '', 'durability_sha256': '',
            'durability_rows': '0', 'durability_absent': '',
            'durability_licence': '', 'durability_upstream': ''}
    if not csv_path.is_file():
        meta['durability_absent'] = (
            f'no durability extract at {csv_path}')
        return {}, meta
    digest = sha(csv_path)
    declared = ''
    try:
        manifest = json.loads(manifest_path.read_text(encoding='utf-8'))
        declared = str(manifest.get('sha256') or '')
        meta['durability_licence'] = str(manifest.get('licence') or '')
        meta['durability_upstream'] = str(manifest.get('upstream') or '')
    except (OSError, ValueError):
        manifest = {}
    if declared and declared != digest:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: {csv_path} is sha256 {digest}, but '
            f'{manifest_path.name} declares {declared}. The durability '
            f'extract is corrupt; no max_durability is joined from it.')
    values = {}
    with csv_path.open(encoding='utf-8', newline='') as handle:
        for row in csv.DictReader(handle):
            entry = _int_or_none(row.get('entry'))
            durability = _int_or_none(row.get('MaxDurability'))
            if entry is None or durability is None or durability <= 0:
                continue
            values[entry] = durability
    meta.update(durability_extract=str(csv_path),
                durability_sha256=digest,
                durability_rows=str(len(values)))
    return values, meta


def require_max_durability(item_id, max_durability):
    """The item's max durability, or a refusal naming the missing field.

    The repair-cost consumer (landed separately) computes its price from this
    column; an item the extract does not name has no proven durability, so it
    gets this sentence instead of a number.
    """
    if max_durability is None:
        raise ValueError(
            f'item {int(item_id)}: missing field max_durability '
            f'(no CMaNGOS durability extract row); repair cost cannot be '
            f'computed')
    return int(max_durability)


# --- capability modes -------------------------------------------------------
# The durability join is a capability answer (a repair cost starts from
# `max_durability`), so it carries its proofs beside it like the other router
# scripts: --header, --self-test, --replay and --check-bindings. None needs
# the KB or a built read model, and none writes outside a temp directory.

_R_ITEMS_COLUMNS = tuple(BINDINGS["writes"]["r_items"])
_META_DURABILITY_KEYS = tuple(BINDINGS["writes"]["read_model_meta_keys"])
_R_ITEMS_TYPES = {
    'id': 'INTEGER PRIMARY KEY', 'name': 'TEXT', 'item_class': 'TEXT',
    'quality': 'INTEGER', 'quality_id': 'INTEGER',
        'sell_price_copper': 'INTEGER',
    'starts_quest': 'INTEGER', 'wowhead': 'TEXT', 'source_db': 'TEXT',
    'source_table': 'TEXT', 'source_id': 'INTEGER', 'built_at': 'TEXT',
    'max_durability': 'INTEGER',
}
# The declared columns a model built before their inputs existed cannot
# have, and which this build adds additively in place (`_ensure_item_...
# _column`). Their absence in an existing model is stale-by-shape, named
# as such by --check-bindings, never a silent pass: every other declared
# column must actually be there. (`wowhead_forever_page` used to be here;
# the citation removal (t_0f5749e6) RETIRED it instead — models that carry
# it get the column dropped by the same migration, never kept as dead
# shape.)
_ADDITIVE_COLUMNS = frozenset({'max_durability', 'quality_id'})


def _rel(path):
    """A repo-relative path for the header, never a literal home path."""
    try:
        return str(Path(path).resolve().relative_to(REPO_ROOT))
    except (ValueError, OSError):
        return Path(path).name


def _content_age_iso(paths):
    newest = 0.0
    for candidate in paths:
        try:
            newest = max(newest, Path(candidate).stat().st_mtime)
        except OSError:
            continue
    if not newest:
        return ''
    return time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(newest))


def _capability_header():
    manifest = {}
    try:
        manifest = json.loads(DURABILITY_MANIFEST.read_text(encoding='utf-8'))
    except (OSError, ValueError):
        manifest = {}
    try:
        build = subprocess.run(
            ['git', '-C', str(REPO_ROOT), 'rev-parse', '--short', 'HEAD'],
            capture_output=True, text=True, timeout=5).stdout.strip()
    except (OSError, subprocess.SubprocessError):
        build = ''
    checked = _content_age_iso([DURABILITY_CSV, DURABILITY_MANIFEST])
    provenance = {
        'kb_items': _rel(KB),
        'durability_extract': _rel(DURABILITY_CSV),
        'durability_sha256': (sha(DURABILITY_CSV)
                              if DURABILITY_CSV.is_file() else ''),
        'durability_rows': str(manifest.get('rows') or ''),
        'durability_upstream': str(manifest.get('upstream') or ''),
        'durability_commit': str(manifest.get('commit') or ''),
        'durability_licence': str(manifest.get('licence') or ''),
        'read_model': _rel(OUT),
    }
    return {'header': {
        'source': (f"{provenance['kb_items']} items joined with "
                   f"{provenance['durability_extract']} "
                   '(CMaNGOS item_template.MaxDurability subset)'),
        'build': build or 'unrecorded',
        'generated_at': checked,
        'content_checked_at': checked,
        'age_basis': ('durability extract file content (mtime of the '
                      'committed extract and its manifest), never a clock'),
        'provenance': provenance,
        'bindings': BINDINGS,
    }}


def _fixture_read_db(root, item_ids, durability):
    """A temp read model in exactly the declared shape, joined like the build.

    The join is the build's own rule stated once: every KB item id gets its
    `r_items` row and `max_durability` is the extract's value or NULL.
    Nothing here invents a value and nothing drops a row.
    """
    root = Path(root)
    root.mkdir(parents=True, exist_ok=True)
    path = root / 'wow_read_fixture.db'
    con = sqlite3.connect(path)
    columns = ', '.join(f'{name} {_R_ITEMS_TYPES[name]}'
                         for name in _R_ITEMS_COLUMNS)
    con.execute(f'CREATE TABLE r_items({columns})')
    con.execute('CREATE TABLE read_model_meta'
                '(key TEXT PRIMARY KEY, value TEXT NOT NULL)')
    placeholders = ','.join('?' * len(_R_ITEMS_COLUMNS))
    for ident in item_ids:
        values: dict = {name: None for name in _R_ITEMS_COLUMNS}
        values.update(id=ident, name=f'fixture item {ident}', quality=2,
                      quality_id=2,
                      source_db='wow_forever.db', source_table='items',
                      source_id=ident, built_at='fixture',
                      max_durability=durability.get(ident))
        con.execute(f'INSERT INTO r_items VALUES ({placeholders})',
                    [values[name] for name in _R_ITEMS_COLUMNS])
    for key in _META_DURABILITY_KEYS:
        con.execute('INSERT INTO read_model_meta VALUES (?,?)',
                    (key, 'fixture'))
    con.commit()
    con.close()
    return path


def _fixture_durability(path):
    con = sqlite3.connect(f'file:{path}?mode=ro', uri=True)
    try:
        return {row[0]: row[1] for row in
                con.execute('SELECT id, max_durability FROM r_items')}
    finally:
        con.close()


def _write_extract_fixture(root, rows, *, corrupt=False):
    """(csv, manifest) temp extract; `corrupt` declares a wrong sha256."""
    root = Path(root)
    root.mkdir(parents=True, exist_ok=True)
    csv_path = root / 'item_template_durability.csv'
    manifest_path = root / 'source.json'
    with csv_path.open('w', encoding='utf-8', newline='') as handle:
        writer = csv.writer(handle)
        writer.writerow(['entry', 'name', 'class', 'subclass',
                         'InventoryType', 'ItemLevel', 'RequiredLevel',
                         'MaxDurability'])
        writer.writerows(rows)
    declared = '0' * 64 if corrupt else sha(csv_path)
    manifest_path.write_text(json.dumps({
        'sha256': declared, 'licence': 'GPL-3.0',
        'upstream': 'https://github.com/cmangos/classic-db',
    }) + '\n', encoding='utf-8')
    return csv_path, manifest_path


def _shape_gaps(columns, meta_keys):
    """Declared-shape gaps in `columns`/`meta_keys`, split hard vs additive."""
    missing = [name for name in _R_ITEMS_COLUMNS
               if name not in set(columns or [])]
    meta_missing = []
    if meta_keys is not None:
        meta_missing = [key for key in _META_DURABILITY_KEYS
                        if key not in set(meta_keys)]
    return {
        'missing_hard': [name for name in missing
                         if name not in _ADDITIVE_COLUMNS],
        'missing_additive': [name for name in missing
                             if name in _ADDITIVE_COLUMNS],
        'meta_missing': meta_missing,
    }


def _db_shape_gaps(path):
    con = sqlite3.connect(f'file:{path}?mode=ro', uri=True)
    try:
        tables = {row[0] for row in con.execute(
            "SELECT name FROM sqlite_master WHERE type = 'table'")}
        if 'r_items' not in tables:
            return {'missing_hard': ['r_items table'],
                    'missing_additive': [], 'meta_missing': []}
        columns = [row[1] for row in con.execute('PRAGMA table_info(r_items)')]
        meta_keys = None
        if 'read_model_meta' in tables:
            meta_keys = [row[0] for row in
                         con.execute('SELECT key FROM read_model_meta')]
    finally:
        con.close()
    return _shape_gaps(columns, meta_keys)


def _json_shape_gaps(path):
    document = json.loads(Path(path).read_text(encoding='utf-8'))
    columns = document.get('r_items') or document.get('r_items_columns')
    if not isinstance(columns, list):
        return None
    meta_keys = (document.get('read_model_meta_keys')
                 or document.get('read_model_meta'))
    return _shape_gaps(columns, meta_keys)


def _self_test_mode() -> int:
    """Hermetic canaries: corrupted extract, unknown item, additive join."""
    checks = 0
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        rows = [(868, 'Ardent Custodian', 2, 4, 21, 43, 38, 105),
                (19019, 'Thunderfury', 2, 7, 13, 80, 60, 125)]
        csv_path, manifest_path = _write_extract_fixture(root / 'good', rows)
        values, meta = _load_durability(csv_path, manifest_path)
        assert values == {868: 105, 19019: 125}, \
            f'good extract did not load: {values}'
        checks += 1
        assert meta['durability_rows'] == '2' \
            and meta['durability_sha256'] == sha(csv_path), \
            f'good extract meta drifted: {meta}'
        checks += 1
        # Canary 1: a corrupted extract (bytes changed, manifest not updated)
        # must refuse, naming the sha mismatch, and join nothing.
        bad_csv, bad_manifest = _write_extract_fixture(
            root / 'bad', rows, corrupt=True)
        try:
            _load_durability(bad_csv, bad_manifest)
        except SystemExit as exc:
            assert 'corrupt' in str(exc) and 'declares' in str(exc), \
                f'corruption refused without naming the sha: {exc}'
            print('canary corrupted-extract-sha: refused: '
                  + str(exc).replace(str(bad_csv), bad_csv.name))
        else:
            raise AssertionError('corrupted extract was joined silently')
        checks += 1
        # Canary 2: an item the extract does not name refuses by name.
        assert require_max_durability(868, 105) == 105, \
            'known durability did not pass through'
        checks += 1
        try:
            require_max_durability(258882, None)
        except ValueError as exc:
            assert 'missing field max_durability' in str(exc), \
                f'unknown item refused without naming the field: {exc}'
            print(f'canary unknown-item: refused: {exc}')
        else:
            raise AssertionError('unknown item invented a durability')
        checks += 1
        # Canary 3: the join is additive — every KB row survives, the
        # unnamed one with NULL, and the temp model carries exactly the
        # declared r_items shape.
        assert set(_R_ITEMS_TYPES) == set(_R_ITEMS_COLUMNS), \
            'fixture types drifted from BINDINGS r_items columns'
        checks += 1
        db_path = _fixture_read_db(root / 'model', [868, 19019, 258882],
                                   values)
        con = sqlite3.connect(f'file:{db_path}?mode=ro', uri=True)
        try:
            columns = [row[1] for row in
                       con.execute('PRAGMA table_info(r_items)')]
            count = con.execute('SELECT count(*) FROM r_items').fetchone()[0]
        finally:
            con.close()
        assert columns == list(_R_ITEMS_COLUMNS), \
            f'fixture shape drifted from BINDINGS: {columns}'
        checks += 1
        assert count == 3, f'additive join dropped a row: {count} of 3'
        checks += 1
        joined = _fixture_durability(db_path)
        assert joined == {868: 105, 19019: 125, 258882: None}, \
            f'additive join values drifted: {joined}'
        checks += 1
        # Canary 4 (Ruling 1 behaviour): the stamp inherits the newest
        # declared input's own mtime, never the clock — two files with
        # distinct mtimes must yield the later one's time, in the build's
        # own ISO shape.
        older, newer = root / 'older.in', root / 'newer.in'
        older.write_text('a', encoding='utf-8')
        newer.write_text('b', encoding='utf-8')
        os.utime(older, (1_000_000, 1_000_000))
        os.utime(newer, (2_000_000, 2_000_000))
        assert _content_age_iso([older, newer]) == time.strftime(
            '%Y-%m-%dT%H:%M:%SZ', time.gmtime(2_000_000)), \
            'the input stamp did not inherit the newest input mtime'
        checks += 1
        # Canary 5 (Ruling 1 coverage): GROUP_INPUTS is the complete list of
        # input files the build reads, per group, so every row stamp covers
        # every actual read. The expectation is re-declared here by name: a
        # group that gains or loses an input must touch both lists or this
        # check goes red on the drift. The items group's pinned-overlay
        # inputs (asset + datapackage.json) are resolved at stamp time by
        # `_group_stamps` and deliberately absent from the literal list.
        declared = {group: sorted(Path(path).name for path in paths)
                    for group, paths in GROUP_INPUTS.items()}
        expected_input_files = {
            'quests': ['quest-entities.json', 'quest-entities.source.json',
                       'quest-facts.json', 'quest-facts.source.json',
                       'quests.json', 'source.json', 'wow_forever.db'],
            'items': ['MANIFEST.json', 'item_template_durability.csv',
                      'magisters-regalia.json', 'quests.json', 'source.json',
                      'source.json', 'wow_forever.db'],
            'npcs': ['npc-vendors.json', 'npc-vendors.source.json',
                     'wow_forever.db'],
            'spells': ['wow_forever.db'],
            'sets': ['wow_forever.db'],
            'recipes': ['wow_forever.db'],
        }
        assert declared == expected_input_files, \
            f'declared group inputs drifted: {declared}'
        checks += 1
        # Canary 6: a quest merge whose bytes are not the ones its own
        # source.json declares refuses before any merge row is imported —
        # the same corruption class as the durability extract (canary 1).
        merge_dir = root / 'merge'
        merge_dir.mkdir()
        merge_path = merge_dir / 'quests.json'
        merge_path.write_text('{"1": {"name": "sample"}}', encoding='utf-8')
        (merge_dir / 'source.json').write_text(json.dumps({
            'sha256': '0' * 64, 'licence': 'GPL-3.0',
            'upstream': 'https://github.com/fitzforge/polestar',
        }) + '\n', encoding='utf-8')
        try:
            _refuse_bad_merge(merge_path, sha(merge_path))
        except SystemExit as exc:
            assert 'corrupt' in str(exc) and 'declares' in str(exc), \
                f'merge corruption refused without naming the sha: {exc}'
            print('canary corrupted-merge-sha: refused: '
                  + str(exc).replace(str(merge_path), merge_path.name))
        else:
            raise AssertionError('corrupted quest merge was imported silently')
        checks += 1
        # ...and the honest path: a manifest that declares the real sha
        # passes the same gate without a refusal.
        (merge_dir / 'source.json').write_text(json.dumps({
            'sha256': sha(merge_path), 'licence': 'GPL-3.0',
            'upstream': 'https://github.com/fitzforge/polestar',
        }) + '\n', encoding='utf-8')
        _refuse_bad_merge(merge_path, sha(merge_path))
        checks += 1
        # Canary 7: the reduced quest indexes (quest-entities.json,
        # quest-facts.json — eg_quest_inputs.py's outputs) refuse the same
        # way: a manifest declaring other bytes stops the build by name.
        index_dir = root / 'index'
        index_dir.mkdir()
        index_path = index_dir / 'quest-entities.json'
        index_path.write_text('{"links": {}, "names": {}}', encoding='utf-8')
        index_manifest = index_dir / 'quest-entities.source.json'
        index_manifest.write_text(json.dumps({
            'sha256': '0' * 64, 'licence': 'CC BY 4.0',
            'upstream': 'https://github.com/JIVESCORP/eg-link-output-wowf',
        }) + '\n', encoding='utf-8')
        try:
            _refuse_bad_input(index_path, index_manifest, sha(index_path),
                              'The quest-entity index')
        except SystemExit as exc:
            assert 'corrupt' in str(exc) and 'declares' in str(exc), \
                f'index corruption refused without naming the sha: {exc}'
            print('canary corrupted-index-sha: refused: '
                  + str(exc).replace(str(index_path), index_path.name))
        else:
            raise AssertionError('corrupted quest-entity index was '
                                 'imported silently')
        checks += 1
        # ...and the honest declaration passes.
        index_manifest.write_text(json.dumps({
            'sha256': sha(index_path), 'licence': 'CC BY 4.0',
            'upstream': 'https://github.com/JIVESCORP/eg-link-output-wowf',
        }) + '\n', encoding='utf-8')
        _refuse_bad_input(index_path, index_manifest, sha(index_path),
                          'The quest-entity index')
        checks += 1
        # Canary 8 (relation tables): a pinned reward file whose bytes
        # disagree with the sha its own datapackage.json declares refuses by
        # name before a single reward row lands — the same corruption class
        # as canaries 1/6/7. The honest path then imports exactly the item
        # and choice rows: the reputation row in the same file is a
        # different relation and must never become an item relation.
        reward_dir = root / 'reward'
        (reward_dir / 'forever-db/data').mkdir(parents=True)
        reward_path = reward_dir / 'forever-db/data/quest_reward.jsonl'
        reward_path.write_text(
            '\n'.join(json.dumps(row) for row in (
                {'quest': 705, 'id': 868, 'kind': 'item', 'count': 1},
                {'quest': 700, 'id': 870, 'kind': 'choice', 'count': 1},
                {'quest': 705, 'id': 87, 'kind': 'rep', 'count': 250},
            )) + '\n', encoding='utf-8')
        package_path = reward_dir / 'forever-db/datapackage.json'

        def _write_reward_package(declared):
            package_path.write_text(json.dumps({
                'version': 'test',
                'resources': [{'path': 'forever-db/data/quest_reward.jsonl',
                               'hash': 'sha256:' + declared}]}),
                encoding='utf-8')

        def _reward_dbs():
            src_db = sqlite3.connect(':memory:')
            src_db.row_factory = sqlite3.Row
            src_db.execute('create table items(id integer primary key, '
                           'name text, effects text)')
            src_db.executemany('insert into items values (?,?,?)', [
                (868, 'Thunderfury', 'x'), (870, 'Other', 'y'),
                (87, 'Rep Figure', 'z')])
            dst_db = sqlite3.connect(':memory:')
            dst_db.execute(
                'create table r_quest_rewards(quest_id integer, item_id integer, '
                'name text, effect text, built_at text, '
                'primary key(quest_id, item_id))')
            return src_db, dst_db

        stamp = {'root': reward_dir, 'reward_asset': reward_path,
                 'reward_sha256': sha(reward_path), 'version': 'test',
                 'release': '', 'commit': '', 'absent': ''}
        _write_reward_package('0' * 64)
        src_db, dst_db = _reward_dbs()
        try:
            _load_quest_rewards(dst_db, src_db, 'built', stamp)
        except SystemExit as exc:
            assert 'corrupt' in str(exc) and 'declares' in str(exc), \
                f'reward corruption refused without naming the sha: {exc}'
            print('canary corrupted-reward-sha: refused: '
                  + str(exc).replace(str(reward_path), reward_path.name))
        else:
            raise AssertionError('corrupted reward file was imported silently')
        checks += 1
        _write_reward_package(sha(reward_path))
        src_db, dst_db = _reward_dbs()
        meta = _load_quest_rewards(dst_db, src_db, 'built', stamp)
        landed = dst_db.execute(
            'select quest_id, item_id from r_quest_rewards '
            'order by 1, 2').fetchall()
        assert landed == [(700, 870), (705, 868)], \
            f'reward rows drifted from item+choice: {landed}'
        assert meta['quest_reward_rows'] == '2' and not meta['quest_reward_absent'], \
            f'reward meta drifted: {meta}'
        checks += 1
        # An absent file is a named absence, never a refusal: CI holds no
        # polestar checkout and every other surface must still build.
        src_db, dst_db = _reward_dbs()
        absent = _load_quest_rewards(
            dst_db, src_db, 'built', dict(stamp, reward_asset=None))
        assert absent['quest_reward_rows'] == '0' and absent['quest_reward_absent'], \
            f'absent reward file was not a named absence: {absent}'
        assert dst_db.execute(
            'select count(*) from r_quest_rewards').fetchone()[0] == 0, \
            'absent reward file still imported rows'
        checks += 1
        # Canary 9 (named-item overlay): a dataset whose bytes disagree with
        # its own manifest refuses by name before a single row lands; the
        # honest declaration then returns exactly the pinned rows, with their
        # own dataset/table stamps; a missing manifest is a named absence.
        ov_dir = root / 'overlay'
        ov_dir.mkdir()
        ov_file = ov_dir / 'magisters-regalia.json'
        ov_manifest = ov_dir / 'source.json'
        ov_doc = {
            'dataset': 'test-overlay', 'source_table': 'items',
            'sell_price_source': ('a historical tree (KB build 1.60.1.71346, '
                                  'read model built at 2026-12-14T15:30:03Z)'),
            'items': [{'id': 16682, 'name': "Magister's Boots",
                       'item_class': 'Armor', 'quality': 'Rare',
                       'quality_id': 3, 'sell_price_copper': 14582,
                       'starts_quest': None, 'wowhead': None}],
        }
        ov_file.write_text(json.dumps(ov_doc, sort_keys=True) + '\n',
                           encoding='utf-8')
        def _write_ov_manifest(declared, pin_build='1.60.1.71346',
                               pin_built_at='2026-12-14T15:30:03Z'):
            ov_manifest.write_text(json.dumps({
                'dataset': 'test-overlay', 'version': 'test', 'rows': 1,
                'sha256': declared,
                'sell_price_source_build': pin_build,
                'sell_price_source_built_at': pin_built_at,
            }, sort_keys=True) + '\n', encoding='utf-8')
        _write_ov_manifest('0' * 64)
        try:
            item_name_overlay(file=ov_file, manifest=ov_manifest)
        except SystemExit as exc:
            assert 'corrupt' in str(exc) and 'declares' in str(exc), \
                f'overlay corruption refused without naming the sha: {exc}'
            print(f'canary corrupted-overlay-sha: refused: {exc}')
        else:
            raise AssertionError('corrupt named-item overlay was read silently')
        checks += 1
        # A historical sell-price source whose build the dataset's own
        # sentence does not name is the age lie the receipt gate refuses.
        _write_ov_manifest(sha(ov_file), pin_build='1.60.1.99999')
        try:
            item_name_overlay(file=ov_file, manifest=ov_manifest)
        except SystemExit as exc:
            assert 'historical tree' in str(exc) and 'build' in str(exc), \
                f'sell-price pin refused without naming the age: {exc}'
            print(f'canary wrong-sell-price-pin: refused: {exc}')
        else:
            raise AssertionError('a sell price pinned to an unnamed '
                                 'historical build was read silently')
        checks += 1
        _write_ov_manifest(sha(ov_file))
        loaded = item_name_overlay(file=ov_file, manifest=ov_manifest)
        assert not loaded['absent'] and len(loaded['rows']) == 1, \
            f'honest overlay did not load: {loaded}'
        row = loaded['rows'][0]
        assert row[:8] == (16682, "Magister's Boots", 'Armor', 'Rare', 3,
                           14582, None, None) \
            and row[8:] == ('test-overlay', 'items', 16682), \
            f'overlay row lost its shape or its stamps: {row}'
        assert loaded['version'] == 'test' \
            and loaded['sha256'] == sha(ov_file), 'overlay pins drifted'
        assert loaded['sell_price_build'] == '1.60.1.71346' \
            and loaded['sell_price_built_at'] == '2026-12-14T15:30:03Z', \
            'the pinned historical sell-price build was not carried'
        checks += 1
        absent = item_name_overlay(file=ov_dir / 'none.json',
                                   manifest=ov_dir / 'no.source.json')
        assert absent['absent'] and not absent['rows'], \
            'an absent overlay was not a named absence'
        checks += 1
    print(f'self-test: {checks} checks passed; 9 planted defects died '
          '(corrupted-extract-sha refused, corrupted-merge-sha refused, '
          'corrupted-quest-index-sha refused, corrupted-reward-sha refused, '
          'corrupted-overlay-sha refused, wrong-sell-price-pin refused, '
          'unknown-item max_durability refused, '
          'additive join kept every KB row, reward import kept only item+choice)')
    return 0


def _check_bindings_mode(path_arg) -> int:
    if path_arg:
        path = Path(path_arg).expanduser()
        if not path.is_file():
            print(f'check-bindings: REFUSAL read model absent: {path} '
                  '(named gap: no read model at that path)', file=sys.stderr)
            return 2
        try:
            gaps = (_json_shape_gaps(path) if path.suffix == '.json'
                    else _db_shape_gaps(path))
        except (OSError, ValueError, sqlite3.Error) as exc:
            print(f'check-bindings: REFUSAL {path} cannot be read as a '
                  f'read model or shape fixture: {exc}', file=sys.stderr)
            return 2
        if gaps is None:
            print(f'check-bindings: REFUSAL {path} is a JSON fixture with '
                  'no r_items columns declared', file=sys.stderr)
            return 2
        if gaps['missing_hard']:
            print(f"check-bindings: REFUSAL {path} is missing declared "
                  f"r_items column(s) {gaps['missing_hard']}", file=sys.stderr)
            return 1
        notes = []
        if gaps['missing_additive']:
            notes.append(
                f"stale-by-shape: {gaps['missing_additive']} absent; the "
                'builder adds it additively on the next items rebuild')
        if gaps['meta_missing']:
            notes.append(
                f"stale-by-shape: read_model_meta lacks "
                f"{gaps['meta_missing']}; stamped on the next items build")
        suffix = ('; ' + '; '.join(notes)) if notes else ''
        print(f'check-bindings: PASS {path} carries the declared r_items '
              f'shape ({len(_R_ITEMS_COLUMNS)} columns incl. '
              f'max_durability){suffix}')
        return 0
    # No path: prove the declared shape on a temp fixture model, and prove
    # each varying read actually moves the answer (the ah_history pattern).
    varying = 0
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        one = _fixture_read_db(root / 'one', [868], {868: 105})
        assert _fixture_durability(one) == {868: 105}
        # kb_items varies: another KB item is another r_items row.
        two_items = _fixture_read_db(root / 'two-items', [868, 19019],
                                     {868: 105})
        assert _fixture_durability(two_items) == {868: 105, 19019: None}, \
            'kb_items is bound to a constant'
        # durability_extract varies: another extract row joins a value.
        two_rows = _fixture_read_db(root / 'two-rows', [868, 19019],
                                    {868: 105, 19019: 125})
        assert _fixture_durability(two_rows) == {868: 105, 19019: 125}, \
            'durability_extract is bound to a constant'
        varying += 2
        # durability_manifest varies: a sha mismatch refuses the join.
        bad_csv, bad_manifest = _write_extract_fixture(
            root / 'bad', [(868, 'Ardent Custodian', 2, 4, 21, 43, 38, 105)],
            corrupt=True)
        try:
            _load_durability(bad_csv, bad_manifest)
        except SystemExit:
            pass
        else:
            raise AssertionError('durability_manifest is bound to a constant')
        varying += 1
        # Shape: the fixture model is exactly the declared r_items columns,
        # and its meta carries every declared durability stamp key.
        gaps = _db_shape_gaps(two_rows)
        assert not gaps['missing_hard'] and not gaps['missing_additive'] \
            and not gaps['meta_missing'], f'fixture shape drifted: {gaps}'
    print(f'check-bindings: PASS declared r_items shape verified on a '
          f'fixture model; {varying} varying read(s) reach the answer')
    return 0


def _extract_rows(path):
    rows = {}
    with Path(path).open(encoding='utf-8', newline='') as handle:
        for row in csv.DictReader(handle):
            entry = _int_or_none(row.get('entry'))
            if entry is not None:
                rows[entry] = row
    return rows


def _replay_mode(fixture_path) -> int:
    path = Path(fixture_path).expanduser()
    if not path.is_file():
        print(f'replay: REFUSAL expectation absent: {path}', file=sys.stderr)
        return 2
    try:
        expectation = json.loads(path.read_text(encoding='utf-8'))
    except (OSError, ValueError) as exc:
        print(f'replay: REFUSAL expectation unreadable: {exc}',
              file=sys.stderr)
        return 2
    if not str(expectation.get('source') or '').strip():
        print('replay: REFUSAL expectation carries no source; a fixture '
              'dumped from this tool is not an expectation', file=sys.stderr)
        return 2
    cases = expectation.get('cases') or []
    if not cases:
        print('replay: REFUSAL expectation carries no cases', file=sys.stderr)
        return 2
    try:
        values, _meta = _load_durability()
    except SystemExit as exc:
        print(f'replay: REFUSAL {exc}', file=sys.stderr)
        return 2
    rows = _extract_rows(DURABILITY_CSV)
    for case in cases:
        ident = case.get('item_id')
        got = values.get(ident)
        want = case.get('expected_max_durability')
        if got != want:
            print(f'replay: max_durability for item {ident} differs: '
                  f'got {got}, want {want}', file=sys.stderr)
            return 1
        row = rows.get(ident)
        for field, key in (('class', 'extract_class'),
                           ('subclass', 'extract_subclass'),
                           ('ItemLevel', 'extract_item_level')):
            if key in case and (row is None
                                or _int_or_none(row.get(field)) != case[key]):
                print(f'replay: extract {field} for item {ident} differs '
                      f'from the hand-checked case', file=sys.stderr)
                return 1
        refused = str(case.get('refused') or '')
        if 'missing field max_durability' in refused:
            try:
                require_max_durability(ident, got)
            except ValueError as exc:
                if 'missing field max_durability' not in str(exc):
                    print(f'replay: item {ident} refused the wrong field: '
                          f'{exc}', file=sys.stderr)
                    return 1
            else:
                print(f'replay: item {ident} should have been refused',
                      file=sys.stderr)
                return 1
        elif refused:
            # A disagreement refusal: the extract names the item, the two
            # sources disagree on the fields the cost reads, and the cost
            # supplied by hand is zero — so no number is proven.
            if row is None or case.get('client_subclass') == \
                    _int_or_none(row.get('subclass')):
                print(f'replay: item {ident} carries no subclass '
                      'disagreement to refuse on', file=sys.stderr)
                return 1
            if case.get('cost') not in (0, None):
                print(f'replay: item {ident} refusal claims a positive '
                      'cost', file=sys.stderr)
                return 1
        elif 'expected_copper' in case:
            if got is None:
                print(f'replay: item {ident} has no max_durability to '
                      'price', file=sys.stderr)
                return 1
            copper = int(Fraction(case['cost']) * got
                         * Fraction(str(case['quality_multiplier'])))
            if copper != case['expected_copper']:
                print(f'replay: repair cost for item {ident} differs: '
                      f'got {copper}, want {case["expected_copper"]}',
                      file=sys.stderr)
                return 1
    print(f'replay: PASS {len(cases)} hand-checked case(s) '
          '(868=6562, 19019=37125, 19972=720, 12414=4675, '
          '258882 refused missing field max_durability, '
          '12185 refused sources disagree)')
    return 0


def _load_quests(dst, src, built, resolve_place):
    """Union the campaign merge into r_quests, then its detail and objectives.

    The KB is a strict subset of the merge. A quest the KB never held keeps
    `source_db = quests.json` on its r_quests row, so the page can say where it
    came from; objectives, required items, reputation and the chain are stamped
    with the merge's own age. Giver and ender names are resolved against the KB
    first, then Polestar's Forever DB, because the custom-band ids are absent
    from both the KB and the client export.

    A missing file is a named absence in the build meta, not a silent empty
    page. Placeholder titles (`<UNUSED>`, `<NYI>`, `<TXT>`, `[DEPRECATED]`,
    `<TEST>`, "do not use") never become r_quests rows: they are not content.
    """
    meta = {'quests_json': str(QUESTS_JSON), 'quests_json_mtime': '0',
            'quests_json_sha256': '', 'quests_json_rows': '0',
            'quests_json_placeholders': '0', 'objectives_checked_at': '',
            'quests_objectives': '0', 'quest_entities': str(QUEST_ENTITIES),
            'quest_entities_mtime': '0', 'quest_entities_sha256': '',
            'quest_entities_starters': '0', 'quest_facts': str(QUEST_FACTS),
            'quest_facts_mtime': '0', 'quest_facts_sha256': '',
            'quest_facts_rows': '0', 'client_build': '',
            'quest_facts_licence': '', 'quest_facts_upstream': '',
            'client_attribution': ''}
    if QUEST_ENTITIES.is_file():
        stamp = QUEST_ENTITIES.stat().st_mtime
        meta['quest_entities_mtime'] = repr(stamp)
        meta['quest_entities_sha256'] = sha(QUEST_ENTITIES)
        _refuse_bad_input(QUEST_ENTITIES, QUEST_ENTITIES_MANIFEST,
                          meta['quest_entities_sha256'],
                          'The quest-entity index')
    client, client_meta = _load_client_facts()
    if QUEST_FACTS.is_file():
        meta['quest_facts_mtime'] = repr(QUEST_FACTS.stat().st_mtime)
        meta['quest_facts_sha256'] = sha(QUEST_FACTS)
        _refuse_bad_input(QUEST_FACTS, QUEST_FACTS_MANIFEST,
                          meta['quest_facts_sha256'],
                          'The quest-facts index')
        # The manifest's own licence and upstream — the page names them
        # beside the reduced file's sha256, never a literal in the reader.
        try:
            facts_manifest = json.loads(
                QUEST_FACTS_MANIFEST.read_text(encoding='utf-8'))
        except (OSError, ValueError):
            facts_manifest = {}
        meta['quest_facts_licence'] = str(facts_manifest.get('licence') or '')
        meta['quest_facts_upstream'] = str(facts_manifest.get('upstream') or '')
    meta['quest_facts_rows'] = str(len(client))
    meta['client_build'] = client_meta.get('build', '')
    meta['client_attribution'] = client_meta.get('attribution', '')
    if not QUESTS_JSON.is_file():
        return meta
    mtime = QUESTS_JSON.stat().st_mtime
    meta['quests_json_mtime'] = repr(mtime)
    meta['quests_json_sha256'] = sha(QUESTS_JSON)
    _refuse_bad_merge(QUESTS_JSON, meta['quests_json_sha256'])
    meta['objectives_checked_at'] = time.strftime('%Y-%m-%dT%H:%M:%SZ',
                                                  time.gmtime(mtime))
    data = json.loads(QUESTS_JSON.read_text(encoding='utf-8'))
    maps, links = _load_entities()
    for kind in ('npc', 'object', 'item'):
        maps.setdefault(kind, {})
    # The real upstream KB artifact (gblaku, build 1.60.1.71346) carries no
    # db2_areas table: a merge quest's zone stays an honest NULL rather than
    # failing the build, exactly like db2_factions below.
    try:
        area_names = {row['area_id']: row['name']
                      for row in src.execute('select area_id, name from db2_areas')}
    except sqlite3.Error:
        area_names = {}
    maps['npc'] = {**maps['npc'],
                   **{row['id']: row['name'] for row in
                      src.execute('select id, name from npcs')}}
    maps['item'] = {**maps['item'],
                    **{row['id']: row['name'] for row in
                       src.execute('select id, name from items')}}
    kb_quests = {row['id']: row['name']
                 for row in src.execute('select id, name from quests')}
    try:
        factions = {str(row['faction_id']): row['name']
                    for row in src.execute('select faction_id, name from db2_factions')}
    except sqlite3.Error:
        factions = {}

    def zone_name(row):
        for field in ('area', 'zone'):
            value = row.get(field)
            if value is not None and area_names.get(str(value)):
                return area_names[str(value)]
        return None

    def giver(row, entity_links, field):
        """Names from the merge's own start/end block, else the index links.

        The merge leaves the block empty for some custom quests (96335) and
        carries ids the KB and the client cannot name for others; the committed
        entity index supplies both.
        """
        block = row.get(field) or {}
        parts = []
        for kind in ('npc', 'object', 'item'):
            name = _resolved_names(block.get(kind), kind, maps)
            if name:
                parts.append(name)
        if not parts:
            ids = (entity_links.get(int(row.get('id') or 0)) or {}).get(field) or []
            by_kind = {}
            for kind, target in ids:
                by_kind.setdefault(kind, []).append(target)
            for kind in ('npc', 'object', 'item'):
                name = _resolved_names(by_kind.get(kind), kind, maps)
                if name:
                    parts.append(name)
        return ', '.join(parts) or None

    # The union first: a quest name from either source resolves a chain link
    # below, so an imported quest is not a bare id in someone else's page.
    names = dict(kb_quests)
    imported = placeholders = from_db_links = 0
    for key in sorted(data, key=lambda k: int(k)):
        row = data[key]
        quest_id = int(row.get('id') or key)
        title = row.get('title')
        if not title:
            continue
        if quest_id in kb_quests:
            continue
        if placeholder_title(title):
            placeholders += 1
            continue
        start_npc = giver(row, links, 'start')
        end_npc = giver(row, links, 'end')
        start_block = row.get('start') or {}
        if (start_npc and not any(start_block.get(kind)
                                  for kind in ('npc', 'object', 'item'))):
            from_db_links += 1
        # `zone` is the client's UiMap id; the page keys on AreaTable ids.
        # Resolve it through the cited client assignment (else roll the
        # merge's own `area` up the parent chain) so a sub-area quest rolls
        # up to its zone page and a quest page can link back to that zone.
        place_area_id = resolve_place(_int_or_none(row.get('zone')),
                                      _int_or_none(row.get('area')))
        dst.execute('insert into r_quests(id,name,quest_level,required_level,'
                    'faction,zone,start_npc,end_npc,wowhead,source_db,'
                    'source_table,source_id,built_at,start_where,end_where,'
                    'area_id,place_area_id) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (quest_id, title, row.get('level'), row.get('minLevel'),
                     None, zone_name(row), start_npc, end_npc, None,
                     'quests.json', 'quests', quest_id, built, None, None,
                     _int_or_none(row.get('area')), place_area_id))
        dst.execute('insert into quests_fts(rowid,name) values (?,?)',
                    (quest_id, title))
        names[quest_id] = title
        imported += 1
    meta['quests_json_rows'] = str(imported)
    meta['quests_json_placeholders'] = str(placeholders)
    meta['quest_entities_starters'] = str(from_db_links)

    written = 0
    for key in sorted(data, key=lambda k: int(k)):
        row = data[key]
        quest_id = int(row.get('id') or key)
        for ordinal, objective in enumerate(row.get('objectives') or []):
            kind = objective.get('type')
            target = objective.get('id')
            name = objective.get('text') or ''
            if kind == 'item' and maps['item'].get(target):
                name = maps['item'][target]
            elif kind in ('kill', 'talk') and maps['npc'].get(target):
                name = maps['npc'][target]
            dst.execute('insert or replace into r_quest_objectives values '
                        '(?,?,?,?,?,?,?,?)',
                        (quest_id, ordinal, kind, target, name,
                         objective.get('count'), objective.get('text'), built))
            written += 1
        required = [{'id': rid, 'name': maps['item'].get(rid) or ''}
                    for rid in (row.get('requiredItems') or [])]
        reputation = []
        gain = row.get('reputation')
        if isinstance(gain, dict) and gain.get('faction') is not None:
            fid = str(gain.get('faction'))
            reputation = [{'id': gain.get('faction'),
                           'faction': factions.get(fid) or f'faction {fid}',
                           'value': gain.get('value')}]
        pre = [{'id': pid, 'name': names.get(pid) or ''}
               for pid in (row.get('pre') or [])]
        following = []
        if isinstance(row.get('next'), int):
            following = [{'id': row['next'], 'name': names.get(row['next']) or ''}]
        # The client's quest record outranks the merge for the objective's
        # wording (AGENTS.md: the installed game files come first). When both
        # carry one and they say different things, the client's text is stored
        # and the merge's is kept on the row as stale, not dropped.
        facts = client.get(quest_id) or {}
        objective_text = row.get('objectiveText')
        # Which ranked source supplied the stored objective wording: the
        # client record when it carries one (it outranks the merge), else
        # the merge itself. One column, so the page never guesses a tier.
        objective_text_source = 'quests.json'
        stale = {}
        if facts.get('objectives_text'):
            if (objective_text
                    and _words(objective_text) != _words(facts['objectives_text'])):
                stale['objective_text'] = objective_text
            objective_text = facts['objectives_text']
            objective_text_source = facts.get('source') or 'quests.json'
        # A disagreement the index resolved is carried too: the page quotes the
        # loser beside the winner rather than dropping it.
        for field, value in (facts.get('stale') or {}).items():
            stale.setdefault(field, value)
        source_id = facts.get('source') or ''
        source_meta = (client_meta.get('sources') or {}).get(source_id) or {}
        # `client_build` is only for a client/snapshot record; the world dump is
        # a third-party export and never claims to be the client.
        source_build = (source_meta.get('build')
                        if source_id.startswith(('client/', 'snapshot/')) else None)
        dst.execute('insert or replace into r_quest_detail values '
                    '(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (quest_id, row.get('xp'), 1 if row.get('repeatable') else 0,
                     objective_text,
                     json.dumps(required, sort_keys=True),
                     json.dumps(reputation, sort_keys=True),
                     json.dumps(pre, sort_keys=True),
                     json.dumps(following, sort_keys=True),
                     json.dumps(sorted(row.get('source') or []), sort_keys=True),
                     built,
                     facts.get('description'),
                     facts.get('completion_text'),
                     facts.get('flags'),
                     json.dumps(facts.get('provided') or [], sort_keys=True),
                     source_build if facts else None,
                     json.dumps(stale, sort_keys=True) if stale else None,
                     source_id or None,
                     objective_text_source if objective_text is not None else None))
    meta['quests_objectives'] = str(written)
    return meta


def _jsonl(path):
    """Every non-blank line of a jsonl file, parsed."""
    rows = []
    with open(path, encoding='utf-8') as handle:
        for line in handle:
            line = line.strip()
            if line:
                rows.append(json.loads(line))
    return rows


def _merge_declared_sha(quests_path):
    """The sha256 the merge's own source.json declares, '' when undeclared.

    An unreadable or unstaged manifest is the named-absence case, never a
    refusal: the loader stamps the bytes it actually hashed, and a refusal
    needs a declaration to disagree with.
    """
    return _declared_sha(Path(quests_path).parent / 'source.json')


def _declared_sha(manifest_path):
    """The sha256 a dataset manifest declares, '' when it cannot be read."""
    try:
        manifest = json.loads(Path(manifest_path).read_text(encoding='utf-8'))
    except (OSError, ValueError):
        return ''
    return str(manifest.get('sha256') or '')


def _refuse_bad_input(path, manifest_path, actual_sha, subject):
    """Refuse a dataset whose bytes are not the ones its manifest declares.

    One corruption class, one refusal: the quest merge (source.json), the
    quest-entity index and the quest-facts index (quest-*.source.json) and
    the durability extract all declare their produced bytes' sha256 beside
    them; a loader that reads a file whose hash disagrees with the
    declaration is joining values nobody can attribute, so it refuses before
    any row is imported, naming both hashes.
    """
    declared = _declared_sha(manifest_path)
    if declared and declared != actual_sha:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: {Path(path).name} is sha256 '
            f'{actual_sha}, but {Path(manifest_path).name} declares '
            f'{declared}. {subject} is corrupt; none of it is imported.')


def _refuse_bad_merge(quests_path, actual_sha):
    """Refuse a quest merge whose bytes are not the ones source.json declares.

    Same corruption class as the durability extract and the pinned overlay:
    the loader refuses before any merge row is imported, naming both hashes.
    """
    _refuse_bad_input(quests_path, Path(quests_path).parent / 'source.json',
                      actual_sha, 'The quest merge')


def overlay_stamp():
    """Where the pinned asset is and what it hashes to, or why there is none.

    Read before the no-op check so a re-pinned dataset rebuilds the model, and
    again by the loader: the same answer both times, with no second source of
    truth. The clone is located through `vendor/MANIFEST.json` (the pin is a
    manifest fact) or `WOW_POLESTAR_ROOT`, which is how a worktree or a test
    reaches a clone that is not beside the checkout.
    """
    stamp = {'root': None, 'asset': None, 'sha256': '', 'version': '',
             'release': '', 'commit': '', 'absent': '',
             'npc_asset': None, 'npc_sha256': '',
             'spawn_asset': None, 'spawn_sha256': '',
             'reward_asset': None, 'reward_sha256': ''}
    # The pin is a manifest fact, so its release and commit are read from there
    # even when the root comes from an override: a row's provenance names the
    # revision the manifest pins, never "a checkout somewhere".
    pin = None
    try:
        manifest = json.loads(VENDOR_MANIFEST.read_text(encoding='utf-8'))
        pin = next((clone for clone in manifest.get('clones') or []
                    if clone.get('name') == OVERLAY_CLONE), None)
    except (OSError, ValueError):
        if not os.environ.get('WOW_POLESTAR_ROOT'):
            stamp['absent'] = f'{VENDOR_MANIFEST.name} is unreadable'
            return stamp
    if pin is not None:
        stamp['release'] = pin.get('tag') or ''
        stamp['commit'] = pin.get('commit') or ''
    override = os.environ.get('WOW_POLESTAR_ROOT')
    if override:
        root = Path(override)
        if not root.is_dir():
            stamp['absent'] = f'WOW_POLESTAR_ROOT {root} is not a directory'
            return stamp
    elif pin is None:
        stamp['absent'] = f'no {OVERLAY_CLONE} clone in vendor/MANIFEST.json'
        return stamp
    else:
        root = (REPO_ROOT / (pin.get('path') or '')).resolve()
    asset = root / OVERLAY_SOURCE_FILE
    if not asset.is_file():
        stamp['absent'] = f'pinned {OVERLAY_CLONE} clone has no {OVERLAY_SOURCE_FILE}'
        return stamp
    stamp.update(root=root, asset=asset, sha256=sha(asset))
    # The NPC roster and spawn files hash alongside the drop file: the same
    # datapackage declares all three, and the NPC loader refuses a hash
    # mismatch the same way the drop loader does. A clone that lost one file
    # is a named absence for that surface only — the drop overlay keeps
    # serving from the files that are present.
    for key, name in (('npc_asset', OVERLAY_NPC_FILE),
                      ('spawn_asset', OVERLAY_SPAWN_FILE),
                      ('reward_asset', QUEST_REWARD_FILE)):
        candidate = root / name
        if candidate.is_file():
            stamp[key] = candidate
            stamp[key.replace('_asset', '_sha256')] = sha(candidate)
    try:
        package = json.loads((root / OVERLAY_PACKAGE_FILE)
                             .read_text(encoding='utf-8'))
        stamp['version'] = str(package.get('version') or '')
    except (OSError, ValueError):
        # The loader names the absence; the stamp only has to not claim a
        # version it could not read, or the no-op test would pass a rebuild.
        stamp['version'] = ''
    return stamp


def _declared_resource_sha(stamp, name):
    """The sha256 `datapackage.json` declares for one resource, '' if none.

    The declaration is the dataset's own claim about the bytes it ships; a
    file whose hash disagrees with it is corrupt, and a file it does not
    declare cannot be cited by a row. Raises on an unreadable package so the
    caller can name that absence instead of importing unattributed rows.
    """
    package = json.loads((stamp['root'] / OVERLAY_PACKAGE_FILE)
                         .read_text(encoding='utf-8'))
    resource = next((entry for entry in package.get('resources') or []
                     if str(entry.get('path', '')).endswith(name)), None)
    declared = str((resource or {}).get('hash') or '')
    if declared.startswith('sha256:'):
        declared = declared[len('sha256:'):]
    return declared


def _overlay_package(stamp):
    """(version, declared sha256) from the dataset's own datapackage.json."""
    package = json.loads((stamp['root'] / OVERLAY_PACKAGE_FILE)
                         .read_text(encoding='utf-8'))
    return (str(package.get('version') or ''),
            _declared_resource_sha(stamp, 'item_source.jsonl'),
            _declared_resource_sha(stamp, OVERLAY_NPC_FILE.split('/')[-1]),
            _declared_resource_sha(stamp, OVERLAY_SPAWN_FILE.split('/')[-1]))


def _load_item_source_overlay(dst, src, built, stamp):
    """Fill `item_source_overlay` with the quest-only drops the KB discards.

    The scope is computed here rather than read from the model: the objective
    items come from the quest merge (the same rows `r_quest_objectives` is built
    from) and the already-served items from the KB, so a partial rebuild of one
    table group does not need the other group to be rebuilt first.

    An absent clone or an unreadable package is a named absence: CI has no
    polestar checkout and the read model must still serve every other row. A
    present asset whose bytes are not the ones `datapackage.json` declares is
    not an absence, it is corruption, and the build refuses rather than import
    rows it cannot attribute.
    """
    meta = {'item_source_overlay': '', 'item_source_overlay_sha256': '',
            'item_source_overlay_version': '', 'item_source_overlay_release': '',
            'item_source_overlay_commit': '', 'item_source_overlay_rows': '0',
            'item_source_overlay_items': '0', 'item_source_overlay_scope': '0',
            'item_source_overlay_absent': ''}
    if stamp['absent']:
        meta['item_source_overlay_absent'] = stamp['absent']
        return meta
    if not QUESTS_JSON.is_file():
        meta['item_source_overlay_absent'] = ('no quest merge, so no objective '
                                              'set to scope the overlay to')
        return meta
    try:
        version, declared, _npc_declared, _spawn_declared = \
            _overlay_package(stamp)
    except (OSError, ValueError):
        meta['item_source_overlay_absent'] = (
            f'{OVERLAY_PACKAGE_FILE} is unreadable')
        return meta
    if not declared:
        meta['item_source_overlay_absent'] = (
            f'{OVERLAY_PACKAGE_FILE} declares no sha256 for '
            f'{OVERLAY_SOURCE_FILE}')
        return meta
    if declared != stamp['sha256']:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: {stamp["asset"]} is sha256 '
            f'{stamp["sha256"]}, but {OVERLAY_PACKAGE_FILE} declares '
            f'{declared}. The pinned dataset is corrupt; no overlay row is '
            f'imported from it.')
    meta.update(item_source_overlay=str(stamp['asset']),
                item_source_overlay_sha256=stamp['sha256'],
                item_source_overlay_version=version,
                item_source_overlay_release=stamp['release'],
                item_source_overlay_commit=stamp['commit'])

    objectives = set()
    for row in json.loads(QUESTS_JSON.read_text(encoding='utf-8')).values():
        for objective in row.get('objectives') or []:
            if objective.get('type') == 'item' and objective.get('id') is not None:
                objectives.add(int(objective['id']))
    served = {row[0] for row in src.execute(
        'select distinct item_id from item_sources where kind in (%s)'
        % ','.join('?' * len(USEFUL_SOURCE_KINDS)), USEFUL_SOURCE_KINDS)}
    scope = objectives - served
    meta['item_source_overlay_scope'] = str(len(scope))

    npcs = {row['id']: row for row in src.execute(
        'select id, name, zone, min_level, max_level from npcs')}
    items = {row['id']: row['name'] for row in src.execute(
        "select id, name from items where name is not null and name <> ''")}
    objects = {}
    name_file = stamp['root'] / OVERLAY_NAME_FILE
    if name_file.is_file():
        for row in _jsonl(name_file):
            if row.get('id') is not None and row.get('name'):
                objects[int(row['id'])] = row['name']

    covered = set()
    rows = 0
    for row in _jsonl(stamp['asset']):
        item_id = row.get('item')
        kind = row.get('kind')
        target = row.get('id')
        if item_id is None or target is None:
            continue
        item_id, target = int(item_id), int(target)
        if item_id not in scope or kind not in OVERLAY_KIND:
            continue
        name = zone = low = high = None
        if kind == 'npc':
            found = npcs.get(target)
            if found:
                name, zone = found['name'], found['zone']
                low, high = found['min_level'], found['max_level']
        elif kind == 'object':
            name = objects.get(target)
        else:
            name = items.get(target)
        dst.execute('insert or replace into item_source_overlay values '
                    '(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (item_id, OVERLAY_KIND[kind], kind, target, name, zone,
                     low, high, OVERLAY_EXTRA, row.get('chance'),
                     OVERLAY_DATASET, version, stamp['release'],
                     stamp['commit'], OVERLAY_SOURCE_FILE, stamp['sha256'],
                     built))
        covered.add(item_id)
        rows += 1
    meta['item_source_overlay_rows'] = str(rows)
    meta['item_source_overlay_items'] = str(len(covered))
    return meta


def _declared_overlay_sha(stamp, name, actual, meta, absent_key):
    """Verify one overlay file's hash against the datapackage declaration.

    Returns the declared sha256. A mismatch is corruption (SystemExit, the
    drop loader's rule); no declaration for a file that IS present is a
    named absence for that file's surface only — the dataset's manifest
    simply does not cover it, so no row can cite it.
    """
    try:
        _version, _item, npc_declared, spawn_declared = _overlay_package(stamp)
    except (OSError, ValueError):
        meta[absent_key] = f'{OVERLAY_PACKAGE_FILE} is unreadable'
        return ''
    declared = npc_declared if name == OVERLAY_NPC_FILE else spawn_declared
    if not declared:
        meta[absent_key] = (f'{OVERLAY_PACKAGE_FILE} declares no sha256 '
                            f'for {name}')
        return ''
    if declared != actual:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: {stamp["root"] / name} is sha256 '
            f'{actual}, but {OVERLAY_PACKAGE_FILE} declares {declared}. '
            f'The pinned dataset is corrupt; no {absent_key.replace("_absent", "")} '
            'row is imported from it.')
    return declared


def _load_quest_rewards(dst, src, built, stamp):
    """Fill `r_quest_rewards` from the pinned polestar `quest_reward.jsonl`.

    The KB's `item_sources` is the higher tier and its `kind='quest'` rows are
    imported by the caller first; the oracle KB ships none of them, so the
    pinned dataset is the whole of "Reward from" today. A row is one item a
    quest hands out (kind `item`) or offers in a choice slot (kind `choice`);
    reputation rows are not items and are not imported here.

    An absent clone or file is a named absence — CI holds no polestar
    checkout, and the read model must still serve every other row. Bytes that
    disagree with the hash the dataset's own `datapackage.json` declares are
    corruption, and the build refuses rather than import rows it cannot
    attribute.
    """
    meta = {'quest_reward_source': '', 'quest_reward_sha256': '',
            'quest_reward_version': '', 'quest_reward_release': '',
            'quest_reward_commit': '', 'quest_reward_rows': '0',
            'quest_reward_absent': ''}
    asset = stamp.get('reward_asset')
    if asset is None:
        meta['quest_reward_absent'] = (
            stamp.get('absent')
            or f'pinned {OVERLAY_CLONE} clone has no {QUEST_REWARD_FILE}')
        return meta
    try:
        declared = _declared_resource_sha(stamp, QUEST_REWARD_FILE.split('/')[-1])
    except (OSError, ValueError):
        meta['quest_reward_absent'] = f'{OVERLAY_PACKAGE_FILE} is unreadable'
        return meta
    if not declared:
        meta['quest_reward_absent'] = (
            f'{OVERLAY_PACKAGE_FILE} declares no sha256 for {QUEST_REWARD_FILE}')
        return meta
    if declared != stamp['reward_sha256']:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: {asset} is sha256 '
            f'{stamp["reward_sha256"]}, but {OVERLAY_PACKAGE_FILE} declares '
            f'{declared}. The pinned dataset is corrupt; no reward row is '
            'imported from it.')
    meta.update(quest_reward_source=str(asset),
                quest_reward_sha256=stamp['reward_sha256'],
                quest_reward_version=stamp.get('version', ''),
                quest_reward_release=stamp.get('release', ''),
                quest_reward_commit=stamp.get('commit', ''))
    items = {row['id']: (row['name'], row['effects']) for row in src.execute(
        'select id, name, effects from items')}
    rows = 0
    for row in _jsonl(asset):
        if row.get('kind') not in REWARD_KINDS:
            continue
        quest_id, item_id = row.get('quest'), row.get('id')
        if quest_id is None or item_id is None:
            continue
        name, effect = items.get(int(item_id), (None, None))
        # A pair the KB already carried is not counted twice; only rows this
        # dataset actually wrote are attributed to it.
        inserted = dst.execute(
            'insert or ignore into r_quest_rewards values (?,?,?,?,?)',
            (int(quest_id), int(item_id), name, effect, built))
        rows += inserted.rowcount if inserted.rowcount > 0 else 0
    meta['quest_reward_rows'] = str(rows)
    return meta


def _load_npcs(dst, src, built_npcs, overlay):
    """Fill the NPC surfaces from the planned Wave 3 data file.

    One input — `wow-sync/databases/polestar/data/forever/npc-vendors.json`,
    the combined file (roster 15,314 = 15,310 polestar overlay + 4
    world-DB-only; 63,784 spawn points across 9,475 NPCs; 36,838 npc-kind
    drops across 4,186 NPCs; 2,731 vendor entries across 176 records plus
    214954's no-entries record) — sha-pinned by its own manifest. The
    roster/spawn/drop rows carry the polestar overlay stamp (dataset/version/
    release/commit + the per-resource sha the file records); vendor rows
    carry the EG Link snapshot stamp (`snapshot/eg-link/<build>` plus the
    vendors.json sha/licence/upstream). A section the file records as an
    absence is stored as its reason in `r_npc_absence`, never as a blank or
    an invented empty value. A file whose bytes disagree with the manifest
    refuses the build; a missing file is a named absence per surface, not a
    fallback.
    """
    meta = {'npc_overlay': '', 'npc_overlay_sha256': '',
            'npc_overlay_npc_sha256': '', 'npc_overlay_spawn_sha256': '',
            'npc_overlay_item_sha256': '', 'npc_overlay_version': '',
            'npc_overlay_release': '', 'npc_overlay_commit': '',
            # Always present: the Rust reader reads this key unconditionally
            # for the WorldDb stamp, so a model built without the data file
            # must still carry it (empty) or the build would not open.
            'npc_world_db_sha256': '',
            'npc_overlay_npcs': '0', 'npc_overlay_spawns': '0',
            'npc_overlay_drops': '0', 'npc_overlay_absent': '',
            'npc_vendors': '', 'npc_vendors_sha256': '',
            'npc_vendors_source_sha256': '', 'npc_vendors_build': '',
            'npc_vendors_licence': '', 'npc_vendors_upstream': '',
            'npc_vendors_rows': '0', 'npc_vendors_npcs': '0',
            'npc_vendors_records_without_entries': '0',
            'npc_vendors_absent': ''}
    if not NPC_VENDOR_JSON.is_file():
        meta['npc_overlay_absent'] = (
            f'no NPC/vendor data file at {NPC_VENDOR_JSON.name} '
            '(named absence, not a fallback)')
        meta['npc_vendors_absent'] = meta['npc_overlay_absent']
        return meta
    try:
        document = json.loads(NPC_VENDOR_JSON.read_text(encoding='utf-8'))
        manifest = json.loads(NPC_VENDOR_MANIFEST.read_text(encoding='utf-8'))
    except (OSError, ValueError) as exc:
        meta['npc_overlay_absent'] = f'NPC/vendor data file unreadable: {exc}'
        meta['npc_vendors_absent'] = meta['npc_overlay_absent']
        return meta
    actual = sha(NPC_VENDOR_JSON)
    _refuse_bad_input(NPC_VENDOR_JSON, NPC_VENDOR_MANIFEST, actual,
                      'NPC/vendor data file')
    npcs = document.get('npcs')
    if not isinstance(npcs, list):
        meta['npc_overlay_absent'] = 'the data file has no npcs array'
        meta['npc_vendors_absent'] = meta['npc_overlay_absent']
        return meta
    sources = document.get('sources') or {}
    overlay_src = sources.get('polestar_overlay') or {}
    eg_src = sources.get('eg_snapshot') or {}
    resources = overlay_src.get('resources') or {}
    version = str(overlay_src.get('version') or overlay.get('version') or '')
    release = str(overlay_src.get('build') or overlay.get('release') or '')
    commit = str(overlay.get('commit') or '')
    npc_sha = str((resources.get('npc.jsonl') or {}).get('sha256')
                  or overlay.get('npc_sha256') or '')
    spawn_sha = str((resources.get('spawn.jsonl') or {}).get('sha256')
                   or overlay.get('spawn_sha256') or '')
    item_sha = str((resources.get('item_source.jsonl') or {}).get('sha256') or '')
    build = str(eg_src.get('build') or '')
    eg_sha = str(eg_src.get('sha256') or '')
    licence = 'CC BY 4.0'
    upstream = 'https://github.com/JIVESCORP/eg-link-output-wowf'
    meta.update(npc_overlay=str(NPC_VENDOR_JSON),
                npc_overlay_sha256=actual,
                npc_overlay_npc_sha256=npc_sha,
                npc_overlay_spawn_sha256=spawn_sha,
                npc_overlay_item_sha256=item_sha,
                npc_overlay_version=version,
                npc_overlay_release=release,
                npc_overlay_commit=commit,
                npc_world_db_sha256=str((sources.get('world_db') or {}).get('sha256') or ''),
                npc_vendors=str(NPC_VENDOR_JSON),
                npc_vendors_sha256=actual,
                npc_vendors_source_sha256=eg_sha,
                npc_vendors_build=build,
                npc_vendors_licence=licence,
                npc_vendors_upstream=upstream)

    def _num(value):
        return None if value is None else int(value)

    def _float(value):
        return None if value is None else float(value)

    roster = 0
    spawn_rows = 0
    drop_rows = 0
    drop_npcs = set()
    drop_with_chance = 0
    vendor_rows = 0
    vendor_records = 0
    without_entries = 0
    for npc in sorted(npcs, key=lambda row: int(row['id'])):
        npc_id = int(npc['id'])
        name = npc.get('name')
        name_absent = None
        if isinstance(name, dict):
            name_absent = str(name.get('absent') or 'the dataset records no name')
            name = None
        elif name == '':
            name_absent = 'the dataset records an empty name'
            name = None
        source_db = ('polestar-overlay'
                     if npc.get('source') == 'overlay' else 'wow_forever.db')
        source_table = ('forever-db/data/npc.jsonl'
                       if source_db == 'polestar-overlay' else 'npcs')
        dst.execute('insert into r_npcs values (?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (npc_id, name, None, None, source_db, source_table, npc_id,
                     built_npcs, npc.get('subname'),
                     _num(npc.get('level_min')), _num(npc.get('level_max')),
                     _num(npc.get('rank')), _num(npc.get('faction_template'))))
        world_db = npc.get('world_db') or {}
        dst.execute('insert into r_npc_world_db values (?,?,?,?,?,?,?,?,?,?)',
                    (npc_id,
                     1 if world_db.get('present') else 0,
                     1 if world_db.get('in_overlay') else 0,
                     1 if world_db.get('world_db_only') else 0,
                     _num(world_db.get('classification')),
                     _num(world_db.get('creature_type')),
                     _num(world_db.get('creature_family')),
                     json.dumps(world_db.get('display_ids') or []),
                     1 if world_db.get('name_matches_overlay') else 0,
                     world_db.get('world_db_name')))
        # The FTS mirror carries every roster row (rowid == id, so the
        # search's rowid join stays sound); a nameless row indexes as an
        # empty string and is simply not a search hit.
        dst.execute('insert into npcs_fts(rowid,name) values (?,?)',
                    (npc_id, name or ''))
        roster += 1
        absence = {'name': name_absent, 'spawns': None, 'drops': None,
                   'vendor': None}

        spawns = npc.get('spawns')
        if isinstance(spawns, list):
            # The file's `n` is the source's own per-map label, not a
            # per-NPC ordinal: one NPC can carry two points with the same n
            # (different maps/coords). The ordinal is the row's position, so
            # every spawn point is stored and none is silently deduped away.
            for ordinal, row in enumerate(spawns, start=1):
                dst.execute(
                    'insert into r_npc_spawns values '
                    '(?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (npc_id, ordinal, _num(row.get('map')), row.get('x'),
                     row.get('y'), _float(row.get('z')),
                     OVERLAY_DATASET, version, release, commit,
                     'forever-db/data/spawn.jsonl', spawn_sha, built_npcs))
                spawn_rows += 1
        elif isinstance(spawns, dict) and spawns.get('absent'):
            absence['spawns'] = str(spawns['absent'])

        drops = npc.get('drops')
        if isinstance(drops, list):
            for row in drops:
                item_id = _num(row.get('item'))
                if item_id is None:
                    continue
                dst.execute(
                    'insert into r_npc_drops values (?,?,?,?,?,?,?,?,?,?)',
                    (npc_id, item_id, _float(row.get('chance')),
                     OVERLAY_DATASET, version, release, commit,
                     'forever-db/data/item_source.jsonl', item_sha, built_npcs))
                drop_rows += 1
                if row.get('chance') is not None:
                    drop_with_chance += 1
            drop_npcs.add(npc_id)
        elif isinstance(drops, dict) and drops.get('absent'):
            absence['drops'] = str(drops['absent'])

        vendor = npc.get('vendor')
        if isinstance(vendor, dict) and 'entries' in vendor:
            vendor_records += 1
            entries = vendor.get('entries') or []
            for ordinal, entry in enumerate(entries, start=1):
                item_id = _num(entry.get('item'))
                if item_id is None:
                    continue
                dst.execute(
                    'insert into r_npc_vendor values '
                    '(?,?,?,?,?,?,?,?,?,?,?)',
                    (npc_id, item_id, _num(entry.get('stack')),
                     _num(entry.get('sources')),
                     1 if entry.get('limited') else 0,
                     _num(entry.get('stockMax')),
                     f'snapshot/eg-link/{build}', eg_sha, licence, upstream,
                     built_npcs))
                vendor_rows += 1
                for standing, copper in (entry.get('costs') or {}).items():
                    standing_id = _num(standing)
                    copper_value = _num(copper)
                    if standing_id is None or copper_value is None:
                        continue
                    dst.execute(
                        'insert into r_npc_vendor_price values (?,?,?,?,?)',
                        (npc_id, item_id, standing_id, copper_value, built_npcs))
                for key, inner in (entry.get('bartered') or {}).items():
                    if not isinstance(inner, dict):
                        continue
                    for standing, amount in inner.items():
                        standing_id = _num(standing)
                        amount_value = _num(amount)
                        if standing_id is None or amount_value is None:
                            continue
                        dst.execute(
                            'insert into r_npc_vendor_bartered values '
                            '(?,?,?,?,?,?,?)',
                            (npc_id, item_id, ordinal, str(key), standing_id,
                             amount_value, built_npcs))
                for index, cost in enumerate(entry.get('costItems') or [], start=1):
                    dst.execute(
                        'insert into r_npc_vendor_cost_item values '
                        '(?,?,?,?,?,?,?,?)',
                        (npc_id, item_id, index, _num(cost.get('amount')),
                         _num(cost.get('itemId')), _num(cost.get('currencyId')),
                         cost.get('name'), built_npcs))
        elif isinstance(vendor, dict) and vendor.get('absent'):
            reason = str(vendor['absent'])
            if 'no entries key' in reason:
                without_entries += 1
            absence['vendor'] = reason
        else:
            absence['vendor'] = (
                f'no vendor record for NPC {npc_id} in the EG Link vendors '
                f'snapshot (build {build}); 177 vendor NPCs are in that '
                'snapshot and this NPC is not one of them')

        if any(absence.values()):
            dst.execute('insert into r_npc_absence values (?,?,?,?,?)',
                        (npc_id, absence['name'], absence['spawns'],
                         absence['drops'], absence['vendor']))

    meta.update(npc_overlay_npcs=str(roster),
                npc_overlay_spawns=str(spawn_rows),
                npc_overlay_drops=str(drop_rows),
                npc_drops_rows=str(drop_rows),
                npc_drops_npcs=str(len(drop_npcs)),
                npc_drops_with_chance=str(drop_with_chance),
                npc_drops_without_chance=str(drop_rows - drop_with_chance),
                npc_drops_quest_flagged='',
                npc_drops_quest_flag_note=(
                    'the data file carries no quest flag and the world DB '
                    "quests table has 0 rows, so the brief's 1,067 of 1,422 "
                    'quest-flagged count is not sourced here'),
                npc_vendors_rows=str(vendor_rows),
                npc_vendors_npcs=str(vendor_records),
                npc_vendors_records_without_entries=str(without_entries))
    return meta


GROUP_OF = {
    'r_quests': 'quests', 'r_quest_objectives': 'quests',
    'r_quest_rewards': 'quests', 'r_quest_detail': 'quests',
    'quests_fts': 'quests',
    'r_items': 'items', 'items_fts': 'items', 'item_source_overlay': 'items',
    'r_npcs': 'npcs', 'npcs_fts': 'npcs', 'r_npc_spawns': 'npcs',
    'r_npc_drops': 'npcs', 'r_npc_vendor': 'npcs',
    'r_npc_world_db': 'npcs',
    'r_spells': 'spells', 'spells_fts': 'spells',
    'r_sets': 'sets', 'sets_fts': 'sets',
    'r_recipes': 'recipes', 'r_recipe_reagents': 'recipes',
}
GROUPS = ('quests', 'items', 'npcs', 'spells', 'sets', 'recipes')
TABLE_OF_GROUP = {
    'quests': ('r_quests', 'r_quest_objectives', 'r_quest_rewards',
               'r_quest_detail', 'quests_fts'),
    'items': ('r_items', 'items_fts', 'item_source_overlay'),
    'npcs': ('r_npcs', 'npcs_fts', 'r_npc_spawns', 'r_npc_drops',
             'r_npc_vendor', 'r_npc_vendor_price', 'r_npc_vendor_bartered',
             'r_npc_vendor_cost_item', 'r_npc_absence', 'r_npc_world_db'),
    'spells': ('r_spells', 'spells_fts'),
    'sets': ('r_sets', 'sets_fts'),
    'recipes': ('r_recipes', 'r_recipe_reagents'),
}

# Version of the read model's declared shape (seam contract §5.4, answered by
# docs/decisions/2026-12-13-importer-built-at-ruling.md Ruling 2). Bump it when
# a table or the FTS shape changes; consumers ask it instead of guessing.
# 2: the recipes group (r_recipes, r_recipe_reagents) joined the model.
# 3: the NPC surfaces joined (r_npcs overlay columns, r_npc_spawns,
#    r_npc_drops, r_npc_vendor) — CAPABILITIES row 4.
# 4: the per-standing vendor tables (r_npc_vendor_price, r_npc_vendor_bartered,
#    r_npc_vendor_cost_item), r_npc_absence, the WorldDb stamp and the
#    r_npc_vendor PK (npc_id, item_id) — the combined Wave 3 data file carries
#    per-standing costs maps and absence objects the v3 shape could not hold.
SCHEMA_VERSION = '4'

# Per-group declared inputs (docs/decisions/2026-12-13-importer-built-at-ruling.md
# Ruling 1): a group's rows are stamped with the max mtime over these paths —
# the input state's own recorded time, never a sampled build clock. These lists
# are a coverage contract: when a group's build code gains a new input file,
# declare it here or its rows carry a stamp that never inherited its age. The
# items group reads two further inputs whose address is a pin fact (the pinned
# overlay's asset and its datapackage.json, resolved by `overlay_stamp()`
# through vendor/MANIFEST.json or WOW_POLESTAR_ROOT); `_group_stamps` adds
# them at stamp time, which is why they are not literal paths here.
GROUP_INPUTS = {
    'quests': (KB, QUESTS_JSON, QUESTS_MANIFEST, QUEST_ENTITIES,
               QUEST_ENTITIES_MANIFEST, QUEST_FACTS, QUEST_FACTS_MANIFEST),
    'items': (KB, QUESTS_JSON, DURABILITY_CSV, DURABILITY_MANIFEST,
              VENDOR_MANIFEST, ITEM_NAME_OVERLAY_FILE,
              ITEM_NAME_OVERLAY_MANIFEST),
    'npcs': (KB, NPC_VENDOR_JSON, NPC_VENDOR_MANIFEST),
    'spells': (KB,),
    'sets': (KB,),
    'recipes': (KB,),
}


def _group_stamps(groups, overlay):
    """Per-group `built_at`: the max mtime over the group's declared inputs.

    The producer inherits the input's own recorded time and never samples the
    clock (Ruling 1): two builds over an unchanged tree stamp identically, so
    byte equality between them needs no clock choreography. A declared input
    that is absent contributes nothing, exactly like `_content_age_iso`
    everywhere else; a missing overlay pin contributes nothing to the items
    stamp for the same named-absence reason the loader already accepts.
    """
    stamps = {}
    for group in sorted(groups):
        inputs = list(GROUP_INPUTS[group])
        if group in ('items', 'npcs') and overlay.get('root'):
            # Both groups read the pinned overlay's files: items reads the
            # drop file, npcs reads the npc roster and the spawn points, and
            # the datapackage declares all three. Resolved at stamp time
            # through vendor/MANIFEST.json (or WOW_POLESTAR_ROOT).
            for key, name in (('asset', OVERLAY_SOURCE_FILE),
                              ('npc_asset', OVERLAY_NPC_FILE),
                              ('spawn_asset', OVERLAY_SPAWN_FILE)):
                if overlay.get(key):
                    inputs.append(Path(overlay[key]))
            inputs.append(Path(overlay['root']) / OVERLAY_PACKAGE_FILE)
        stamps[group] = _content_age_iso(inputs)
    return stamps


def table_selection(argv):
    """The read-model groups `--tables` names, or every group when absent.

    A hotfix changes one table, not the model: rebuilding all of it would
    refresh rows nobody's evidence moved and restamp them as if it had. A group
    is the smallest honest unit (a quest row and its objectives, rewards and
    detail are written by the same pass); an unknown name is a usage error, not
    a silently ignored table.
    """
    raw = None
    for index, arg in enumerate(argv):
        if arg == '--tables' and index + 1 < len(argv):
            raw = argv[index + 1]
        elif arg.startswith('--tables='):
            raw = arg.split('=', 1)[1]
    if raw is None:
        return set(GROUPS)
    groups = set()
    for name in raw.split(','):
        name = name.strip()
        if not name:
            continue
        if name in GROUPS:
            groups.add(name)
            continue
        group = GROUP_OF.get(name)
        if group is None:
            raise SystemExit(
                f'--tables {name}: not a read-model table '
                f'(groups: {", ".join(GROUPS)}; tables: '
                f'{", ".join(sorted(GROUP_OF))})')
        groups.add(group)
    return groups or set(GROUPS)


def clear_group(dst, group):
    """Empty one group in a copied model so only that group is rewritten."""
    if group in SEARCH_GROUP_DDL:
        # A model built before these tables existed has neither the row table
        # nor the index, and `DELETE FROM` would fail on the absent one. Drop
        # and recreate both, the way the overlay does.
        table = 'r_' + group[:-1]
        index = group + '_fts'
        dst.execute(f'DROP TABLE IF EXISTS {index}')
        dst.execute(f"CREATE VIRTUAL TABLE {index} USING fts5("
                    f"name, tokenize='trigram', content='')")
        dst.execute(f'DROP TABLE IF EXISTS {table}')
        dst.executescript(SEARCH_GROUP_DDL[group])
        return
    if group == 'recipes':
        # The craft tables' shape belongs to this file, and a model built
        # before the group existed has neither. Drop and recreate, the way
        # the overlay and the search tables do.
        dst.executescript('DROP TABLE IF EXISTS r_recipe_reagents;'
                          'DROP TABLE IF EXISTS r_recipes;'
                          + RECIPES_DDL + RECIPE_REAGENTS_DDL)
        return
    for table in TABLE_OF_GROUP[group]:
        if table.endswith('_fts'):
            dst.execute(f'DROP TABLE IF EXISTS {table}')
            name = table.split('_')[0]
            dst.execute(f"CREATE VIRTUAL TABLE {table} USING fts5("
                        f"name, tokenize='trigram', content='')")
            continue
        if table == 'item_source_overlay':
            # The overlay's shape belongs to this file, and a model built before
            # the table existed has none. Drop and recreate rather than assume.
            dst.execute('DROP TABLE IF EXISTS item_source_overlay')
            dst.executescript(OVERLAY_DDL)
            continue
        if table in ('r_npc_spawns', 'r_npc_drops', 'r_npc_vendor',
                     'r_npc_vendor_price', 'r_npc_vendor_bartered',
                     'r_npc_vendor_cost_item', 'r_npc_absence'):
            # The NPC surfaces' shape belongs to this file, and a model built
            # before the group gained them has none (CAPABILITIES row 4). Drop
            # and recreate rather than assume — the same rule as the overlay.
            dst.execute(f'DROP TABLE IF EXISTS {table}')
            dst.executescript(NPC_DDL)
            continue
        dst.execute(f'DELETE FROM {table}')


def _ensure_npc_tables(dst):
    """Reconcile an older model's `r_npcs` shape with the declared one.

    A full build recreates `r_npcs` from the DDL, but `--tables npcs` against
    an older model copies that model and rewrites the group, so the five
    additive overlay columns have to exist before the copy loop writes
    thirteen values positionally. The three NPC surface tables are handled in
    `clear_group` (drop and recreate, the overlay's rule).
    """
    columns = {row[1] for row in dst.execute('PRAGMA table_info(r_npcs)')}
    if not columns:
        return
    for name, kind in (('subname', 'TEXT'), ('level_min', 'INTEGER'),
                       ('level_max', 'INTEGER'), ('rank', 'INTEGER'),
                       ('faction_template', 'INTEGER')):
        if name not in columns:
            dst.execute(f'ALTER TABLE r_npcs ADD COLUMN {name} {kind}')


def _ensure_search_tables(dst):
    """Create the spelling and set tables in a model that predates them.

    A partial rebuild copies the existing model and rewrites one group; if that
    copy was built before these tables existed, the counts and the `--tables`
    path would meet missing tables. `IF NOT EXISTS` is the whole fix, and on a
    full build the DDL already created them.
    """
    dst.execute('CREATE TABLE IF NOT EXISTS r_spells(id INTEGER PRIMARY KEY, '
                'name TEXT, subtext TEXT, category_name TEXT, built_at TEXT)')
    dst.execute('CREATE TABLE IF NOT EXISTS r_sets(id INTEGER PRIMARY KEY, '
                'name TEXT, profession TEXT, pieces INTEGER, built_at TEXT)')
    for index in ('spells_fts', 'sets_fts'):
        dst.execute(f"CREATE VIRTUAL TABLE IF NOT EXISTS {index} USING fts5("
                    f"name, tokenize='trigram', content='')")


def _ensure_recipe_tables(dst):
    """Create the craft tables in a model that predates them.

    A full build recreates them from the DDL, and `--tables recipes` drops and
    recreates them in `clear_group`; but a partial rebuild of any *other*
    group against a pre-recipes model copies that model, and the counts below
    query both tables unconditionally. `IF NOT EXISTS` is the whole fix, and
    the tables stay empty until a recipes rebuild fills them. These statements
    restate the DDL constants' shape — an `IF NOT EXISTS` cannot live in the
    constants themselves, because `clear_group` runs them right after a DROP.
    """
    dst.execute('CREATE TABLE IF NOT EXISTS r_recipes(spell_id INTEGER '
                'PRIMARY KEY, name TEXT, profession TEXT, skill_tier INTEGER, '
                'required_skill INTEGER, skill_source TEXT, tool TEXT, '
                'cooldown TEXT, cooldown_ms INTEGER, cooldown_source TEXT, '
                'output_item_id INTEGER, output_item_name TEXT, '
                'output_count INTEGER, trivial_low INTEGER, trivial_high '
                'INTEGER, reagent_count INTEGER, source TEXT, build TEXT, '
                'generated_at TEXT, built_at TEXT)')
    dst.execute('CREATE TABLE IF NOT EXISTS r_recipe_reagents(spell_id '
                'INTEGER NOT NULL, slot INTEGER NOT NULL, item_id INTEGER, '
                'item_name TEXT, count INTEGER, built_at TEXT, '
                'PRIMARY KEY(spell_id, slot))')
    dst.execute('CREATE INDEX IF NOT EXISTS ix_r_recipes_output '
                'ON r_recipes(output_item_id)')
    dst.execute('CREATE INDEX IF NOT EXISTS ix_r_recipes_profession '
                'ON r_recipes(profession)')
    dst.execute('CREATE INDEX IF NOT EXISTS ix_r_recipe_reagents_item '
                'ON r_recipe_reagents(item_id)')


def _ensure_quest_place_columns(dst):
    """Add the place columns to a model that predates them.

    A full build recreates `r_quests` from the DDL, but `--tables quests`
    against an older model copies that model and rewrites the group, so the
    additive columns have to be added before the copy loop writes seventeen
    values into a thirteen-column table.
    """
    columns = {row[1] for row in dst.execute('PRAGMA table_info(r_quests)')}
    for name in ('start_where', 'end_where'):
        if name not in columns:
            dst.execute(f'ALTER TABLE r_quests ADD COLUMN {name} TEXT')
    # `area_id` rides here for the same reason (`t_1c9aa4bc`): a quests-only
    # rebuild against a model built before the zone pages must be able to
    # write the quest's area id, and the zone stats aggregate over it.
    if 'area_id' not in columns:
        dst.execute('ALTER TABLE r_quests ADD COLUMN area_id INTEGER')
    # `place_area_id` (t_4f16f7df): the UiMap-resolved roll-up place. A
    # quests-only rebuild against a model from before the zone roll-up must
    # be able to write it before the copy loop's positional insert.
    if 'place_area_id' not in columns:
        dst.execute('ALTER TABLE r_quests ADD COLUMN place_area_id INTEGER')


def _ensure_quest_detail_column(dst):
    """Add the per-field provenance column to a model that predates it.

    A full build recreates `r_quest_detail` from the DDL, but `--tables quests`
    against an older model copies that model and rewrites the group, so the
    column has to exist before the copy loop writes eighteen values
    positionally.
    """
    columns = {row[1] for row in dst.execute('PRAGMA table_info(r_quest_detail)')}
    if columns and 'objective_text_source' not in columns:
        dst.execute('ALTER TABLE r_quest_detail ADD COLUMN '
                    'objective_text_source TEXT')


def _ensure_item_durability_column(dst):
    """Reconcile an older model's `r_items` shape with the declared one.

    A full build recreates `r_items` from the DDL, but `--tables items`
    against an older model copies that model and rewrites the group, so the
    declared columns have to exist — and the RETIRED citation column must
    be gone — before the copy loop writes twelve values positionally. The
    retired column (`wowhead_forever_page`, dropped by the owner's
    citation ruling, t_0f5749e6) is removed in place: SQLite refuses to
    drop a column a view references, so the view dies first and is
    rebuilt from the surviving columns.
    """
    columns = {row[1] for row in dst.execute('PRAGMA table_info(r_items)')}
    if not columns:
        return
    view_stale = False
    if 'wowhead_forever_page' in columns:
        dst.execute('DROP VIEW IF EXISTS v_items')
        dst.execute('ALTER TABLE r_items DROP COLUMN wowhead_forever_page')
        columns.discard('wowhead_forever_page')
        view_stale = True
    added = False
    if 'max_durability' not in columns:
        dst.execute('ALTER TABLE r_items ADD COLUMN max_durability INTEGER')
        added = True
    if 'quality_id' not in columns:
        dst.execute('ALTER TABLE r_items ADD COLUMN quality_id INTEGER')
        added = True
        # Backfill the id from the designation the older model already
        # carried; an unknown designation stays NULL (a named absence).
        for ident, quality in dst.execute(
                'SELECT id, quality FROM r_items WHERE quality_id IS NULL'):
            if isinstance(quality, int):
                ident_id = quality
            else:
                ident_id = QUALITY_NAME_TO_ID.get(str(quality).strip())
            dst.execute('UPDATE r_items SET quality_id = ? WHERE id = ?',
                        (ident_id, ident))
    if added or view_stale:
        dst.execute('DROP VIEW IF EXISTS v_items')
        dst.execute('CREATE VIEW v_items AS SELECT id,name,item_class,quality,quality_id,sell_price_copper,starts_quest,wowhead,source_db,source_table,source_id,built_at,max_durability FROM r_items')


# AreaTable rows that are not places. The client's own table carries
# sentinels in the zone vocabulary: 40 rows mark a retired/unused name with
# "UNUSED" (sometimes welded to the name, "Spirit RiseUNUSED") or the
# "***On Map Dungeon***" placeholder, and 16941 is the client's
# CraftingQuestNameOnly bucket (its 150 quests are crafting-quest names, not
# a place). None of them belongs on a /zone/ page or in the zone search
# kind; excluding them here keeps every reader (page, index, FTS join) on
# the same vocabulary, and none of the 40 carries a quest.
NON_PLACE_AREA_IDS = frozenset({16941})


def _is_placeholder_area_name(name):
    """True for an AreaTable name the client itself marks as not a place."""
    folded = name.casefold()
    return '***' in folded or 'unused' in folded


def _load_zones(dst, src, built):
    """The zone vocabulary: the map tables' area names, copied once per build.

    `r_quests.zone` holds a QuestSort, which is an area name for most quests and
    a category ("Legendary", "Warlock", "Seasonal") for 983 of 4,243 rows, so a
    renderer cannot tell a place from a category without the list. It is copied
    rather than joined because the site reads the read model and nothing else,
    and it is the only copy: a renderer asks this table, never a constant.

    Additive columns (`t_1c9aa4bc`): `parent_name` and `continent_name` resolve
    the client's own ids through the same rows and `db2_maps` (never a constant
    ladder); `exploration_level` is the client's own `ExplorationLevel`;
    `quests`/`quest_level_min`/`quest_level_max` are filled after the quest
    group loads (`_annotate_zone_stats`), so the level range on a zone page is
    the corpus's own quest levels, not a guess.

    Rows the client itself marks as non-places (`NON_PLACE_AREA_IDS` and
    `_is_placeholder_area_name`) are dropped here, so the vocabulary, the zone
    pages and the search kind share one row set: a retired `UNUSED` name or a
    bucket area would otherwise get a page and a search row for something the
    client says is not a place.
    """
    dst.execute('DROP TABLE IF EXISTS r_zones')
    dst.execute('CREATE TABLE r_zones(area_id INTEGER PRIMARY KEY, name TEXT NOT NULL, '
                'parent_area_id INTEGER, continent_id INTEGER, built_at TEXT, '
                'parent_name TEXT, continent_name TEXT, exploration_level INTEGER, '
                'quests INTEGER NOT NULL DEFAULT 0, quest_level_min INTEGER, '
                'quest_level_max INTEGER)')
    # The search index reads this table through a trigram FTS, the same seam as
    # the other kinds; without it a zone would be unsearchable while its page
    # exists. Created empty even when the KB names no areas, so a reader never
    # branches on the table's presence.
    dst.execute('DROP TABLE IF EXISTS r_zones_fts')
    dst.execute("CREATE VIRTUAL TABLE r_zones_fts USING fts5(name, tokenize='trigram', content='')")
    tables = {row[0] for row in src.execute(
        "SELECT name FROM sqlite_master WHERE type = 'table'")}
    if 'db2_areas' not in tables:
        # A KB fixture built without the map tables has no vocabulary to copy.
        # The model still carries the table, empty, so every reader sees "this
        # build names no zones" instead of a missing-table crash: the quests
        # group is otherwise buildable from a five-table KB.
        dst.execute('CREATE INDEX ix_r_zones_name ON r_zones(name)')
        return 0
    area_rows = src.execute(
        'select area_id, name, parent_area_id, continent_id, exploration_level '
        'from db2_areas where name is not null and name <> "" '
        'order by cast(area_id as integer), area_id').fetchall()
    names = {_int_or_none(row['area_id']): row['name'] for row in area_rows
             if _int_or_none(row['area_id']) is not None}
    continents = {}
    if 'db2_maps' in tables:
        continents = {row['map_id']: row['name'] for row in src.execute(
            'select map_id, name from db2_maps '
            'where name is not null and name <> ""')}
    rows = []
    for row in area_rows:
        area_id = _int_or_none(row['area_id'])
        if area_id is None:
            continue
        if area_id in NON_PLACE_AREA_IDS or _is_placeholder_area_name(row['name']):
            continue
        parent = _int_or_none(row['parent_area_id'])
        continent = _int_or_none(row['continent_id'])
        rows.append((
            area_id, row['name'], parent, continent, built,
            names.get(parent) if parent else None,
            continents.get(continent),
            _int_or_none(row['exploration_level']),
            0, None, None,
        ))
    dst.executemany('insert into r_zones values (?,?,?,?,?,?,?,?,?,?,?)', rows)
    dst.execute('CREATE INDEX ix_r_zones_name ON r_zones(name)')
    dst.executemany('insert into r_zones_fts(rowid, name) values (?, ?)',
                    [(row[0], row[1]) for row in rows])
    return len(rows)


def _load_ui_map_assignment():
    """The client's UiMap -> area pairs, read from the cited in-tree pin.

    A UiMap id (`quests.json.zone`) and an AreaTable id (`r_zones.area_id`)
    are different namespaces that collide numerically: UiMap 320 is
    Ahn'Qiraj while `r_zones(320)` was a farm in Arathi. The client's own
    UiMapAssignment table resolves them; the pin records that reduction and
    the extraction's sha256. A malformed/missing pin refuses the build by
    name rather than silently leaving every quest without a place.
    """
    try:
        pin = json.loads(UI_MAP_ASSIGNMENT.read_text(encoding='utf-8'))
        pairs = {int(key): int(value)
                 for key, value in pin['ui_map_to_area'].items()}
        no_area = {int(value) for value in pin['no_area']}
        source_sha = pin['source']['sha256']
    except (OSError, ValueError, KeyError, TypeError) as exc:
        raise SystemExit(
            f'WOW_READ_BUILD refusal: {UI_MAP_ASSIGNMENT} is missing, '
            f'malformed or not the cited UiMap assignment pin: {exc}') from exc
    if not pairs or set(pairs) & no_area or not isinstance(source_sha, str):
        raise SystemExit(
            f'WOW_READ_BUILD refusal: {UI_MAP_ASSIGNMENT} carries no pairs, '
            'or an id in both ui_map_to_area and no_area, or no source sha256')
    return pairs, source_sha


def _place_area_resolver(dst, pairs):
    """One place area per quest: the client's UiMap area wins, else the
    merge's own `area` rolled up the client's parent-area chain.

    Only an area this build actually gives a zone page is returned; anything
    else is a named absence at render, never a dead `/zone/<id>/` click. The
    roll-up is materialised once here, so the reader and the aggregate key on
    the same column without a recursive CTE at render time.
    """
    parents = {row[0]: row[1] for row in
               dst.execute('select area_id, parent_area_id from r_zones')}

    def root(area_id):
        seen = set()
        while area_id in parents and area_id not in seen:
            seen.add(area_id)
            parent = parents[area_id]
            if not parent or parent == area_id:
                break
            area_id = parent
        return area_id

    def resolve(ui_map, area):
        candidates = []
        if ui_map in pairs:
            candidates.append(pairs[ui_map])
        if area is not None:
            candidates.append(root(area))
        for candidate in candidates:
            if candidate in parents and candidate not in NON_PLACE_AREA_IDS:
                return candidate
        return None

    return resolve


def _annotate_zone_stats(dst):
    """Fill each zone's quest count and level range from the corpus itself.

    `r_quests.place_area_id` is the area a quest resolves to: its client
    UiMap zone through the pinned assignment, else its own `area` rolled up
    the parent chain. A zone no quest resolves to keeps `quests = 0` and a
    NULL range — the page renders that as a named absence, not a zero level.
    """
    counts = dict(dst.execute(
        'select place_area_id, count(*) from r_quests '
        'where place_area_id is not null group by place_area_id'))
    levels = {row[0]: (row[1], row[2]) for row in dst.execute(
        'select place_area_id, min(quest_level), max(quest_level) from r_quests '
        'where place_area_id is not null and quest_level is not null '
        'group by place_area_id')}
    for area_id in sorted(counts):
        low, high = levels.get(area_id, (None, None))
        dst.execute(
            'update r_zones set quests=?, quest_level_min=?, quest_level_max=? '
            'where area_id=?', (counts[area_id], low, high, area_id))


def _int_or_none(value):
    """An int or None from a JSON/CSV scalar; anything else refuses by name."""
    if value is None or value == '':
        return None
    try:
        return int(value)
    except (TypeError, ValueError) as exc:
        raise SystemExit(
            f'WOW_READ_BUILD FAIL: expected an integer, got {value!r} '
            f'({exc})') from exc


def _has_table(con, name):
    row = con.execute(
        "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?",
        (name,)).fetchone()
    return bool(row[0])


def _has_search_tables(conn):
    """True when a model carries every group's rows and their indexes.

    The no-op check uses this: a model whose stamps agree but which has no
    `spells_fts` is stale in exactly the way this build exists to fix, so it
    must rebuild once rather than answer "nothing changed". `r_zones` is here
    for the same reason: a model built before the zone vocabulary existed
    cannot answer which quest values are places, so it is stale by shape.
    `r_recipes`/`r_recipe_reagents` are here for the same reason again: a
    model built before the craft group existed cannot answer who learns a
    craft or what it costs.
    """
    names = {row[0] for row in conn.execute(
        "SELECT name FROM sqlite_master WHERE type = 'table'")}
    if not {'r_spells', 'r_sets', 'spells_fts', 'sets_fts', 'r_zones',
            'r_zones_fts', 'r_recipes', 'r_recipe_reagents'} <= names:
        return False
    # `r_items.max_durability` is here for the same reason: a model built
    # before the durability extract existed cannot answer a repair-cost
    # question, so it is stale by shape even when every stamp still agrees.
    if 'r_items' not in names:
        return False
    columns = {row[1] for row in conn.execute('PRAGMA table_info(r_items)')}
    return 'max_durability' in columns


def main():
    argv = sys.argv[1:]
    if '--header' in argv:
        print(json.dumps(_capability_header(), sort_keys=True))
        return 0
    if '--self-test' in argv:
        return _self_test_mode()
    if '--check-bindings' in argv or any(
            arg.startswith('--check-bindings=') for arg in argv):
        target = ''
        for index, arg in enumerate(argv):
            if arg.startswith('--check-bindings='):
                target = arg.split('=', 1)[1]
            elif arg == '--check-bindings' and index + 1 < len(argv) \
                    and not argv[index + 1].startswith('--'):
                target = argv[index + 1]
        return _check_bindings_mode(target or None)
    if '--replay' in argv or any(arg.startswith('--replay=')
                                  for arg in argv):
        target = ''
        for index, arg in enumerate(argv):
            if arg.startswith('--replay='):
                target = arg.split('=', 1)[1]
            elif arg == '--replay' and index + 1 < len(argv):
                target = argv[index + 1]
        if not target:
            print('wow_read_build --replay: REFUSAL no expectation fixture '
                  'named (usage: --replay <expected.json>)', file=sys.stderr)
            return 2
        return _replay_mode(target)
    if not _DB_PATHS_OK:
        raise ModuleNotFoundError(
            "No module named 'db_paths' (expected beside the KB under "
            'wow-sync/databases/recipes/wow-forever-db/); the build needs '
            'the KB checkout, the capability modes above do not')
    force = '--force' in sys.argv[1:]
    groups = table_selection(sys.argv[1:])
    partial = groups != set(GROUPS)
    if partial and not OUT.exists():
        # A first build has nothing to preserve; write every group.
        groups, partial = set(GROUPS), False
    mtime = KB.stat().st_mtime
    digest = sha(KB)
    objectives_sha = sha(QUESTS_JSON) if QUESTS_JSON.is_file() else ''
    entities_sha = sha(QUEST_ENTITIES) if QUEST_ENTITIES.is_file() else ''
    facts_sha = sha(QUEST_FACTS) if QUEST_FACTS.is_file() else ''
    durability_sha = sha(DURABILITY_CSV) if DURABILITY_CSV.is_file() else ''
    # The reduced vendor stock is an input like the overlay: its declared
    # sha256 (or its absence) decides the no-op test, so a re-pin rebuilds.
    vendors_sha = (''
                   if not NPC_VENDOR_JSON.is_file()
                   else sha(NPC_VENDOR_JSON))
    # The pinned dataset is an input like any other: a re-pin that changes its
    # bytes or its version must rebuild, or the overlay would keep serving rows
    # whose provenance no longer matches the file they claim to come from.
    overlay = overlay_stamp()
    # The named-item overlay is a pinned input too: its sha256 and version
    # join the no-op test, so a re-pin rebuilds instead of serving rows whose
    # provenance no longer matches the file they name.
    name_overlay = item_name_overlay()
    objectives_mtime = QUESTS_JSON.stat().st_mtime if QUESTS_JSON.is_file() else 0.0
    entities_mtime = (QUEST_ENTITIES.stat().st_mtime
                      if QUEST_ENTITIES.is_file() else 0.0)
    if OUT.exists() and not force and not partial:
        con = sqlite3.connect(f'file:{OUT}?mode=ro', uri=True)
        stored = dict(con.execute('SELECT key, value FROM read_model_meta').fetchall())
        complete = _has_search_tables(con)
        con.close()
        # Both gates are content, not clock: a re-copy resets mtime without
        # changing a byte, and a model stamped before the hashes existed carries
        # neither. A partial rebuild never no-ops — it has to write the groups
        # it was named, leaving the rest stamped with the evidence they were
        # built from. A full build whose stamps disagree rebuilds exactly once.
        hashed = (stored.get('source_sha256') == digest
                  and stored.get('quests_json_sha256') == objectives_sha
                  and stored.get('quest_entities_sha256') == entities_sha
                  and stored.get('quest_facts_sha256') == facts_sha
                  and stored.get('item_source_overlay_sha256', '')
                  == overlay['sha256']
                  and stored.get('item_source_overlay_version', '')
                  == overlay['version']
                  and stored.get('quest_reward_sha256', '')
                  == (overlay.get('reward_sha256') or '')
                  and stored.get('npc_overlay_npc_sha256', '')
                  == overlay.get('npc_sha256', '')
                  and stored.get('npc_vendors_sha256', '') == vendors_sha
                  and stored.get('durability_sha256', '') == durability_sha
                  and stored.get('item_name_overlay_sha256', '')
                  == name_overlay['sha256']
                  and stored.get('item_name_overlay_version', '')
                  == name_overlay['version']
                  and stored.get('item_name_overlay_sell_price_build', '')
                  == name_overlay['sell_price_build']
                  and stored.get('item_name_overlay_sell_price_built_at', '')
                  == name_overlay['sell_price_built_at'])
        stamped = (stored.get('source_mtime')
                   and abs(float(stored['source_mtime']) - mtime) < 0.001
                   and stored.get('quests_json_mtime')
                   and abs(float(stored['quests_json_mtime']) - objectives_mtime) < 0.001
                   and stored.get('quest_entities_mtime')
                   and abs(float(stored['quest_entities_mtime']) - entities_mtime) < 0.001)
        # Content, not clock: the stamped branch answers "same input state",
        # so an input that was ABSENT at stamp time must be checked by content
        # too — a new file changes no stored mtime, and a stamped-only no-op
        # would keep serving a model that never saw it (durability extract,
        # pinned overlay: both were named absences once).
        current = (stored.get('durability_sha256', '') == durability_sha
                   and stored.get('item_source_overlay_sha256', '')
                   == overlay['sha256']
                   and stored.get('item_source_overlay_version', '')
                   == overlay['version']
                   and stored.get('quest_reward_sha256', '')
                   == (overlay.get('reward_sha256') or '')
                   and stored.get('npc_overlay_npc_sha256', '')
                   == overlay.get('npc_sha256', '')
                   and stored.get('npc_vendors_sha256', '') == vendors_sha
                   and stored.get('item_name_overlay_sha256', '')
                   == name_overlay['sha256']
                   and stored.get('item_name_overlay_version', '')
                   == name_overlay['version']
                   and stored.get('item_name_overlay_sell_price_build', '')
                   == name_overlay['sell_price_build']
                   and stored.get('item_name_overlay_sell_price_built_at', '')
                   == name_overlay['sell_price_built_at'])
        if (hashed or stamped) and current and complete:
            return 0
    if TMP.exists():
        TMP.unlink()
    src = sqlite3.connect(f'file:{KB}?mode=ro', uri=True)
    src.row_factory = sqlite3.Row
    stamps = _group_stamps(groups, overlay)
    built_quests = stamps.get('quests', '')
    built_items = stamps.get('items', '')
    built_npcs = stamps.get('npcs', '')
    built_spells = stamps.get('spells', '')
    built_sets = stamps.get('sets', '')
    built_recipes = stamps.get('recipes', '')
    # The meta row's own stamp is the newest of the rebuilt groups' input
    # stamps — "as of when the input state was last produced", not the build
    # moment. The KB is always among them, so this is never empty here.
    built = max((stamp for stamp in stamps.values() if stamp), default='')
    digest = sha(KB)
    if partial and OUT.exists():
        # Only the groups a caller named are rewritten; every other row keeps
        # the evidence it was built from, and the metadata below says which.
        shutil.copy2(OUT, TMP)
    dst = sqlite3.connect(TMP)
    if not (partial and OUT.exists()):
        dst.executescript('''
    CREATE TABLE read_model_meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);
    CREATE TABLE r_quests(id INTEGER PRIMARY KEY,name TEXT,quest_level INTEGER,
      required_level INTEGER,faction TEXT,zone TEXT,start_npc TEXT,end_npc TEXT,
      wowhead TEXT,source_db TEXT,source_table TEXT,source_id INTEGER,built_at TEXT,
      -- The KB's own turn-in and pickup places. `zone` holds the quest's
      -- QuestSort: an area name for most quests, a category ("Legendary",
      -- "Warlock", "Seasonal") for 983 of 4,243 rows. The place is here.
      start_where TEXT,end_where TEXT,
      -- The AreaTable id the quest's zone was resolved through (the merge's
      -- own `area`), so a zone page's level range is a count over this
      -- column, never a name match (1,375 area rows share 176 duplicate
      -- names). NULL where the source named no area.
      area_id INTEGER,
      -- The place the quest rolls up to (t_4f16f7df): its client UiMap zone
      -- resolved through the pinned UiMapAssignment pairs, else `area` up
      -- the parent-area chain. Zone pages, their quest counts/levels and the
      -- quest page's Zone link all read THIS column, so the two directions
      -- cannot disagree. NULL where no zone page in this build names the
      -- place: a named absence, never a dead link.
      place_area_id INTEGER);
    -- The area names this build calls zones, copied from the map tables. A
    -- renderer asks this table before it labels a value a zone; nothing in the
    -- site holds a second list.
    CREATE TABLE r_zones(area_id INTEGER PRIMARY KEY,name TEXT NOT NULL,
      parent_area_id INTEGER,continent_id INTEGER,built_at TEXT,
      parent_name TEXT,continent_name TEXT,exploration_level INTEGER,
      quests INTEGER NOT NULL DEFAULT 0,quest_level_min INTEGER,
      quest_level_max INTEGER);
    CREATE VIRTUAL TABLE r_zones_fts USING fts5(name, tokenize='trigram', content='');
    CREATE TABLE r_items(id INTEGER PRIMARY KEY,name TEXT,item_class TEXT,quality INTEGER,
      quality_id INTEGER,
      sell_price_copper INTEGER,starts_quest INTEGER,wowhead TEXT,
      source_db TEXT,source_table TEXT,source_id INTEGER,built_at TEXT,
      -- Per-item max durability from the CMaNGOS extract beside the neighbour
      -- sources; NULL where the extract names no row for the id. Additive:
      -- the join never removes an r_items row.
      max_durability INTEGER);
    CREATE TABLE r_npcs(id INTEGER PRIMARY KEY,name TEXT,zone TEXT,faction TEXT,
      source_db TEXT,source_table TEXT,source_id INTEGER,built_at TEXT,
      -- The NPC overlay's columns (additive): subname/title, the level
      -- band, the dataset's rank id and the faction template id. NULL is an
      -- honest absence — the dataset omits a field it does not hold.
      subname TEXT,level_min INTEGER,level_max INTEGER,rank INTEGER,
      faction_template INTEGER);
    ''' + SPELLS_DDL + SETS_DDL + RECIPES_DDL + RECIPE_REAGENTS_DDL + NPC_DDL + '''
    CREATE TABLE r_quest_objectives(quest_id INTEGER NOT NULL,ordinal INTEGER NOT NULL,
      kind TEXT,target_id INTEGER,target_name TEXT,count INTEGER,text TEXT,built_at TEXT,
      PRIMARY KEY(quest_id,ordinal));
    CREATE TABLE r_quest_rewards(quest_id INTEGER NOT NULL,item_id INTEGER NOT NULL,
      name TEXT,effect TEXT,built_at TEXT,PRIMARY KEY(quest_id,item_id));
    CREATE TABLE r_quest_detail(quest_id INTEGER PRIMARY KEY,xp INTEGER,repeatable INTEGER,
      objective_text TEXT,required_items TEXT,reputation TEXT,pre TEXT,next TEXT,
      source TEXT,built_at TEXT,
      -- The client's own quest record. description/completion_text are its
      -- prose, flags is its quest flags (bit 3 is "sharable"), provided_items
      -- are the objective items the quest also hands over, and stale holds a
      -- merge value the client's record displaced.
      description TEXT,completion_text TEXT,flags INTEGER,provided_items TEXT,
      client_build TEXT,stale TEXT,
      -- facts_source names the ranked source that supplied this row's record:
      -- client/<build>, snapshot/<build>, or server/<dump file>. client_build
      -- is set only for the first two; the world dump is a third-party export.
      facts_source TEXT,
      -- objective_text_source names the ranked source that supplied the
      -- stored objective wording: the client record's source when it carries
      -- one, else 'quests.json' (the merge). Additive (shape probe detects it).
      objective_text_source TEXT);
    CREATE VIRTUAL TABLE quests_fts USING fts5(name, tokenize='trigram', content='');
    CREATE VIRTUAL TABLE items_fts USING fts5(name, tokenize='trigram', content='');
    CREATE VIRTUAL TABLE npcs_fts USING fts5(name, tokenize='trigram', content='');
    CREATE VIRTUAL TABLE spells_fts USING fts5(name, tokenize='trigram', content='');
    CREATE VIRTUAL TABLE sets_fts USING fts5(name, tokenize='trigram', content='');
    CREATE VIEW v_quests AS SELECT id,name,quest_level,required_level,faction,zone,
      start_npc,end_npc,wowhead,source_db,source_table,source_id,built_at,
      start_where,end_where FROM r_quests;
    CREATE VIEW v_items AS SELECT id,name,item_class,quality,quality_id,sell_price_copper,
      starts_quest,wowhead,source_db,source_table,source_id,built_at,
      max_durability FROM r_items;
    CREATE VIEW v_npcs AS SELECT id,name,zone,faction,source_db,source_table,
      source_id,built_at FROM r_npcs;
    CREATE INDEX ix_r_quests_zone ON r_quests(zone);
    CREATE INDEX ix_r_quests_place_area_id ON r_quests(place_area_id);
    CREATE INDEX ix_r_items_class ON r_items(item_class);
    CREATE INDEX ix_r_npcs_zone ON r_npcs(zone);
    ''' + OVERLAY_DDL)
    else:
        for group in sorted(groups):
            clear_group(dst, group)
    _ensure_search_tables(dst)
    _ensure_recipe_tables(dst)
    _ensure_quest_place_columns(dst)
    _ensure_quest_detail_column(dst)
    _ensure_item_durability_column(dst)
    _ensure_npc_tables(dst)
    zones = _load_zones(dst, src, built_quests) if 'quests' in groups else None
    ui_map_pairs, ui_map_sha = (_load_ui_map_assignment()
                                if 'quests' in groups else ({}, ''))
    resolve_place = (_place_area_resolver(dst, ui_map_pairs)
                     if 'quests' in groups
                     else (lambda _ui_map, _area: None))
    if 'quests' in groups:
      for row in src.execute('select * from quests'):
        # A KB quest row carries no UiMap id, only the client's `area_id`;
        # roll that one up the same parent chain the merge's fallback uses.
        kb_area = row['area_id'] if 'area_id' in row.keys() else None
        dst.execute(
            'insert into r_quests(id,name,quest_level,required_level,faction,'
            'zone,start_npc,end_npc,wowhead,source_db,source_table,source_id,'
            'built_at,start_where,end_where,area_id,place_area_id) '
            'values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
            (row['id'], row['name'], row['quest_level'], row['required_level'],
             row['faction'], row['zone'], row['start_npc'], row['end_npc'],
             row['wowhead'], 'wow_forever.db', 'quests', row['id'], built_quests,
             row['start_where'], row['end_where'], kb_area,
             resolve_place(None, kb_area)))
        dst.execute('insert into quests_fts(rowid,name) values (?,?)', (row['id'], row['name']))
    durability_meta = {}
    if 'items' in groups:
      durability, durability_meta = _load_durability()
      # The registry standing of the source just read (stale-pending-
      # replacement with its note, or current with its claim). Refuses by
      # name if the source is unlisted or superseded.
      durability_meta.update(_durability_replacement_meta())
      # `r_items.quality` is the KB's quality DESIGNATION, copied verbatim.
      # `r_items.quality_id` is the client's OverallQualityID: the real KB
      # declares `quality` INTEGER beside `quality_name` TEXT (gblaku 2026-12);
      # the older KB shape held only the text column, which maps through the
      # canonical names. An unnamed/unknown designation leaves the id NULL —
      # a named absence at render, never a guessed colour.
      item_cols = {r[1]: (r[2] or '') for r in
                   src.execute('PRAGMA table_info(items)')}
      quality_expr = ('quality_name' if 'quality_name' in item_cols
                      else 'quality')
      for row in src.execute('select * from items'):
        dst.execute('insert into r_items values (?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (row['id'], row['name'], row['item_class'],
                     row[quality_expr], _quality_id(row, item_cols),
                     row['sell_price_copper'], row['starts_quest'], row['wowhead'],
                     'wow_forever.db', 'items', row['id'], built_items,
                     durability.get(_int_or_none(row['id']))))
        dst.execute('insert into items_fts(rowid,name) values (?,?)', (row['id'], row['name']))
      # The pinned named-item overlay backfills exactly the ids the KB lost
      # (16682-16689, the Magister's Regalia set). The KB wins on a shared id:
      # an existing row keeps its own stamp and evidence, and the overlay never
      # overrides it. The join is additive and the row carries the overlay's
      # OWN source_db/source_table/source_id — never wow_forever.db/items —
      # plus the items group's built_at and the durability extract's value (or
      # NULL), exactly like every KB row above.
      for row in name_overlay['rows']:
        ident = row[0]
        if dst.execute('select 1 from r_items where id = ?',
                       (ident,)).fetchone():
          continue
        dst.execute('insert into r_items values (?,?,?,?,?,?,?,?,?,?,?,?,?)',
                    (*row[:11], built_items, durability.get(ident)))
        dst.execute('insert into items_fts(rowid,name) values (?,?)',
                    (ident, row[1]))
    if 'npcs' in groups:
      npc_meta = _load_npcs(dst, src, built_npcs, overlay)

    # Spells and sets are KB-only tables, so their names are mirrored into the
    # read model and indexed here rather than joined from another database at
    # query time. A nameless row is not a page and is not a hit: the page would
    # have no title. An id that is not a number has no route either.
    if 'spells' in groups:
      try:
        for row in src.execute(
              "select spell_id, name, subtext, category_name from db2_spells "
              "where name is not null and name <> '' "
              "order by cast(spell_id as integer), spell_id"):
            ident = _int_id(row['spell_id'])
            if ident is None:
                continue
            dst.execute('insert into r_spells values (?,?,?,?,?)',
                        (ident, row['name'], row['subtext'],
                         row['category_name'], built_spells))
            dst.execute('insert into spells_fts(rowid,name) values (?,?)',
                        (ident, row['name']))
      except sqlite3.OperationalError:
        print('WOW_READ_SPELLS absent: no db2_spells table in the KB')
    if 'sets' in groups:
      try:
        skills = {str(row['skill_line_id']): row['name'] for row in
                  src.execute('select skill_line_id, name from db2_skill_lines')}
      except sqlite3.OperationalError:
        skills = {}
      try:
        for row in src.execute(
              "select set_id, name, required_skill, item_ids_json "
              "from db2_item_sets where name is not null and name <> '' "
              "order by cast(set_id as integer), set_id"):
            ident = _int_id(row['set_id'])
            if ident is None:
                continue
            skill = str(row['required_skill'] or '')
            profession = None if skill in ('', '0') else skills.get(skill)
            dst.execute('insert into r_sets values (?,?,?,?,?)',
                        (ident, row['name'], profession,
                         _piece_count(row['item_ids_json']), built_sets))
            dst.execute('insert into sets_fts(rowid,name) values (?,?)',
                        (ident, row['name']))
      except sqlite3.OperationalError:
        print('WOW_READ_SETS absent: no db2_item_sets table in the KB')

    # The craft tables: what the game can produce, who learns it, and what it
    # costs. KB-only like the spells and sets above (seam contract §4.2): the
    # stamp is the group's input-derived built_at, and a consumer attributes
    # the row to read_model_meta.build — except these KB rows carry their own
    # per-row provenance (source, build, generated_at), copied verbatim. A
    # recipe's spell_id is the id of the spell that teaches it, so "who learns
    # it" joins r_spells on the same number; the reagent rows are the cost.
    if 'recipes' in groups:
      try:
        for row in src.execute(
              'select spell_id, name, profession, skill_tier, required_skill, '
              'skill_source, tool, cooldown, cooldown_ms, cooldown_source, '
              'output_item_id, output_item_name, output_count, trivial_low, '
              'trivial_high, reagent_count, source, build, generated_at '
              'from recipes order by spell_id'):
            ident = _int_id(row['spell_id'])
            if ident is None:
                continue
            dst.execute('insert into r_recipes values '
                        '(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)',
                        (ident, row['name'], row['profession'],
                         row['skill_tier'], row['required_skill'],
                         row['skill_source'], row['tool'], row['cooldown'],
                         row['cooldown_ms'], row['cooldown_source'],
                         row['output_item_id'], row['output_item_name'],
                         row['output_count'], row['trivial_low'],
                         row['trivial_high'], row['reagent_count'],
                         row['source'], row['build'], row['generated_at'],
                         built_recipes))
      except sqlite3.OperationalError as exc:
        # A missing KB table is a named absence; any other failure (a shape
        # drift, a bad bind) is a defect and must not print as "absent".
        if 'no such table' not in str(exc):
            raise
        print('WOW_READ_RECIPES absent: no recipes table in the KB')
      try:
        for row in src.execute(
              'select spell_id, slot, item_id, item_name, count '
              'from recipe_reagents order by spell_id, slot'):
            ident = _int_id(row['spell_id'])
            if ident is None:
                continue
            dst.execute('insert into r_recipe_reagents values (?,?,?,?,?,?)',
                        (ident, _int_or_none(row['slot']), row['item_id'],
                         row['item_name'], row['count'], built_recipes))
      except sqlite3.OperationalError as exc:
        if 'no such table' not in str(exc):
            raise
        print('WOW_READ_REAGENTS absent: no recipe_reagents table in the KB')

    # Rewards: the KB already knows which quest hands out which item. The
    # join is on item_sources, where kind='quest' stores the quest id in
    # source_id and the quest name in name.
    reward_meta = {}
    if 'quests' in groups:
      for row in src.execute(
            "select s.item_id as item_id, s.source_id as quest_id, i.name as name, "
            "i.effects as effect from item_sources s join items i on i.id = s.item_id "
            "where s.kind = 'quest' order by s.source_id, i.name collate nocase, s.item_id"):
        dst.execute('insert or ignore into r_quest_rewards values (?,?,?,?,?)',
                    (row['quest_id'], row['item_id'], row['name'], row['effect'], built_quests))
      # The pinned polestar reward rows fill what the KB never carried (the
      # oracle KB has no kind='quest' item_sources rows at all). The KB wins
      # on a shared (quest, item) pair: insert-or-ignore above ran first.
      reward_meta = _load_quest_rewards(dst, src, built_quests, overlay)

    quests_meta = (_load_quests(dst, src, built_quests, resolve_place)
                   if 'quests' in groups else {})
    if 'quests' in groups:
        # The zone vocabulary is copied before the quests merge; both quest
        # paths resolve a place over `place_area_id`, so the stats land after
        # them and aggregate the same column the pages read.
        _annotate_zone_stats(dst)
    # The overlay is item data, so it belongs to the items group: a hotfix that
    # rebuilds items rebuilds it, and a quests-only rebuild leaves it alone.
    overlay_meta = (_load_item_source_overlay(dst, src, built_items, overlay)
                    if 'items' in groups else {})

    counts = {
        'quests': dst.execute('select count(*) from r_quests').fetchone()[0],
        'items': dst.execute('select count(*) from r_items').fetchone()[0],
        'npcs': dst.execute('select count(*) from r_npcs').fetchone()[0],
        'npc_spawns': dst.execute(
            'select count(*) from r_npc_spawns').fetchone()[0]
            if _has_table(dst, 'r_npc_spawns') else 0,
        'npc_drops': dst.execute(
            'select count(*) from r_npc_drops').fetchone()[0]
            if _has_table(dst, 'r_npc_drops') else 0,
        'npc_vendors': dst.execute(
            'select count(*) from r_npc_vendor').fetchone()[0]
            if _has_table(dst, 'r_npc_vendor') else 0,
        'objectives': dst.execute('select count(*) from r_quest_objectives').fetchone()[0],
        'rewards': dst.execute('select count(*) from r_quest_rewards').fetchone()[0],
        'spells': dst.execute('select count(*) from r_spells').fetchone()[0],
        'sets': dst.execute('select count(*) from r_sets').fetchone()[0],
        'recipes': dst.execute('select count(*) from r_recipes').fetchone()[0],
        'recipe_reagents': dst.execute(
            'select count(*) from r_recipe_reagents').fetchone()[0],
        'zones': zones or 0,
    }
    by_source = {row[0]: row[1] for row in dst.execute(
        'select source_db, count(*) from r_quests group by 1 order by 1')}
    pairs = [
        ('schema_version', SCHEMA_VERSION),
        ('built_at', built), ('source_db', str(KB)), ('source_mtime', str(mtime)),
        ('source_sha256', digest), ('counts', json.dumps(counts, sort_keys=True)),
        ('build', src.execute("select value from meta where key = 'build'").fetchone()[0]),
        ('rebuilt_tables', json.dumps(sorted(groups))),
    ]
    if 'quests' in groups:
        pairs += [
        ('quests_json', quests_meta['quests_json']),
        ('quests_json_mtime', quests_meta['quests_json_mtime']),
        ('quests_json_sha256', quests_meta['quests_json_sha256']),
        ('quests_json_rows', quests_meta['quests_json_rows']),
        ('quests_json_placeholders', quests_meta['quests_json_placeholders']),
        ('quest_entities', quests_meta['quest_entities']),
        ('quest_entities_mtime', quests_meta['quest_entities_mtime']),
        ('quest_entities_sha256', quests_meta['quest_entities_sha256']),
        ('quest_entities_starters', quests_meta['quest_entities_starters']),
        ('quest_facts', quests_meta['quest_facts']),
        ('quest_facts_mtime', quests_meta['quest_facts_mtime']),
        ('quest_facts_sha256', quests_meta['quest_facts_sha256']),
        ('quest_facts_rows', quests_meta['quest_facts_rows']),
        ('quest_facts_licence', quests_meta['quest_facts_licence']),
        ('quest_facts_upstream', quests_meta['quest_facts_upstream']),
        ('client_build', quests_meta['client_build']),
        ('client_attribution', quests_meta['client_attribution']),
        ('ui_map_assignment_sha256', ui_map_sha),
        ('quests_by_source', json.dumps(by_source, sort_keys=True)),
        ('objectives_checked_at', quests_meta['objectives_checked_at']),
        ('quest_reward_source', reward_meta['quest_reward_source']),
        ('quest_reward_sha256', reward_meta['quest_reward_sha256']),
        ('quest_reward_version', reward_meta['quest_reward_version']),
        ('quest_reward_release', reward_meta['quest_reward_release']),
        ('quest_reward_commit', reward_meta['quest_reward_commit']),
        ('quest_reward_rows', reward_meta['quest_reward_rows']),
        ('quest_reward_absent', reward_meta['quest_reward_absent']),
        ]
    if 'items' in groups:
        pairs += [
        ('item_source_overlay', overlay_meta['item_source_overlay']),
        ('item_source_overlay_sha256', overlay_meta['item_source_overlay_sha256']),
        ('item_source_overlay_version', overlay_meta['item_source_overlay_version']),
        ('item_source_overlay_release', overlay_meta['item_source_overlay_release']),
        ('item_source_overlay_commit', overlay_meta['item_source_overlay_commit']),
        ('item_source_overlay_rows', overlay_meta['item_source_overlay_rows']),
        ('item_source_overlay_items', overlay_meta['item_source_overlay_items']),
        ('item_source_overlay_scope', overlay_meta['item_source_overlay_scope']),
        ('item_source_overlay_absent', overlay_meta['item_source_overlay_absent']),
        ('item_name_overlay', name_overlay['path']),
        ('item_name_overlay_sha256', name_overlay['sha256']),
        ('item_name_overlay_version', name_overlay['version']),
        ('item_name_overlay_rows', str(len(name_overlay['rows']))),
        ('item_name_overlay_dataset', name_overlay['dataset']),
        ('item_name_overlay_sell_price_build',
         name_overlay['sell_price_build']),
        ('item_name_overlay_sell_price_built_at',
         name_overlay['sell_price_built_at']),
        ('item_name_overlay_absent', name_overlay['absent']),
        ('durability_extract', durability_meta['durability_extract']),
        ('durability_sha256', durability_meta['durability_sha256']),
        ('durability_rows', durability_meta['durability_rows']),
        ('durability_absent', durability_meta['durability_absent']),
        ('durability_licence', durability_meta['durability_licence']),
        ('durability_upstream', durability_meta['durability_upstream']),
        ('durability_replacement_status',
         durability_meta.get('durability_replacement_status', '')),
        ('durability_replacement_note',
         durability_meta.get('durability_replacement_note', '')),
        ('durability_replacement_claim',
         durability_meta.get('durability_replacement_claim', '')),
        ]
    if 'npcs' in groups:
        pairs += [
        ('npc_overlay', npc_meta['npc_overlay']),
        ('npc_overlay_sha256', npc_meta['npc_overlay_sha256']),
        ('npc_overlay_npc_sha256', npc_meta['npc_overlay_npc_sha256']),
        ('npc_overlay_spawn_sha256', npc_meta['npc_overlay_spawn_sha256']),
        ('npc_overlay_version', npc_meta['npc_overlay_version']),
        ('npc_overlay_release', npc_meta['npc_overlay_release']),
        ('npc_overlay_commit', npc_meta['npc_overlay_commit']),
        ('npc_world_db_sha256', npc_meta['npc_world_db_sha256']),
        ('npc_overlay_npcs', npc_meta['npc_overlay_npcs']),
        ('npc_overlay_spawns', npc_meta['npc_overlay_spawns']),
        ('npc_overlay_drops', npc_meta['npc_overlay_drops']),
        ('npc_overlay_absent', npc_meta['npc_overlay_absent']),
        ('npc_drops_rows', npc_meta.get('npc_drops_rows', '')),
        ('npc_drops_npcs', npc_meta.get('npc_drops_npcs', '')),
        ('npc_drops_with_chance', npc_meta.get('npc_drops_with_chance', '')),
        ('npc_drops_without_chance', npc_meta.get('npc_drops_without_chance', '')),
        ('npc_drops_quest_flagged', npc_meta.get('npc_drops_quest_flagged', '')),
        ('npc_drops_quest_flag_note', npc_meta.get('npc_drops_quest_flag_note', '')),
        ('npc_vendors', npc_meta['npc_vendors']),
        ('npc_vendors_sha256', npc_meta['npc_vendors_sha256']),
        ('npc_vendors_source_sha256', npc_meta['npc_vendors_source_sha256']),
        ('npc_vendors_build', npc_meta['npc_vendors_build']),
        ('npc_vendors_licence', npc_meta['npc_vendors_licence']),
        ('npc_vendors_upstream', npc_meta['npc_vendors_upstream']),
        ('npc_vendors_rows', npc_meta['npc_vendors_rows']),
        ('npc_vendors_npcs', npc_meta['npc_vendors_npcs']),
        ('npc_vendors_records_without_entries',
         npc_meta['npc_vendors_records_without_entries']),
        ('npc_vendors_absent', npc_meta['npc_vendors_absent']),
        ]
    for key, value in pairs:
        dst.execute('insert or replace into read_model_meta values (?,?)', (key, value))
    dst.commit()
    src.close(); dst.close()
    os.replace(TMP, OUT)
    print(f'WOW_READ_BUILD OK built_at={built} counts={counts} '
          f'quests_by_source={by_source}')
    if 'items' in groups:
        absent = overlay_meta['item_source_overlay_absent']
        if absent:
            print(f'WOW_READ_OVERLAY absent: {absent}')
        else:
            print(f"WOW_READ_OVERLAY rows={overlay_meta['item_source_overlay_rows']} "
                  f"items={overlay_meta['item_source_overlay_items']} "
                  f"scope={overlay_meta['item_source_overlay_scope']} "
                  f"dataset={OVERLAY_DATASET} "
                  f"version={overlay_meta['item_source_overlay_version']} "
                  f"release={overlay_meta['item_source_overlay_release']} "
                  f"sha256={overlay_meta['item_source_overlay_sha256']}")
        if name_overlay['absent']:
            print(f"WOW_READ_NAMED_ITEM_OVERLAY absent: {name_overlay['absent']}")
        else:
            print(f"WOW_READ_NAMED_ITEM_OVERLAY rows={len(name_overlay['rows'])} "
                  f"dataset={name_overlay['dataset']} "
                  f"version={name_overlay['version']} "
                  f"sha256={name_overlay['sha256']}")
        if durability_meta.get('durability_absent'):
            print(f"WOW_READ_DURABILITY absent: "
                  f"{durability_meta['durability_absent']}")
        else:
            print(f"WOW_READ_DURABILITY rows={durability_meta['durability_rows']} "
                  f"licence={durability_meta['durability_licence']} "
                  f"sha256={durability_meta['durability_sha256']}")
    if 'npcs' in groups:
        if npc_meta.get('npc_overlay_absent'):
            print(f"WOW_READ_NPC_OVERLAY absent: "
                  f"{npc_meta['npc_overlay_absent']}")
        else:
            print(f"WOW_READ_NPC_OVERLAY npcs={npc_meta['npc_overlay_npcs']} "
                  f"spawns={npc_meta['npc_overlay_spawns']} "
                  f"drops={npc_meta['npc_overlay_drops']} "
                  f"version={npc_meta['npc_overlay_version']} "
                  f"commit={npc_meta['npc_overlay_commit']} "
                  f"sha256={npc_meta['npc_overlay_sha256']}")
        if npc_meta.get('npc_vendors_absent'):
            print(f"WOW_READ_NPC_VENDORS absent: "
                  f"{npc_meta['npc_vendors_absent']}")
        else:
            print(f"WOW_READ_NPC_VENDORS rows={npc_meta['npc_vendors_rows']} "
                  f"npcs={npc_meta['npc_vendors_npcs']} "
                  f"without_entries={npc_meta['npc_vendors_records_without_entries']} "
                  f"build={npc_meta['npc_vendors_build']} "
                  f"sha256={npc_meta['npc_vendors_sha256']}")
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
