#!/usr/bin/env python3
"""The page gate (B13, extended by the spell/recipe and quest slices).

Checks a FRESHLY RENDERED tree against the rules that make a page honest —
item, spell and quest pages alike — plus the committed goldens
byte-for-byte (zero normalization). Every rule has a planted defect in --self-test mode
that must turn the gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  page_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import ast
import base64
import hashlib
import html
import json
import multiprocessing
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import typing
from html.parser import HTMLParser
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO
GOLDEN = REPO / "site" / "golden"
# The parent self-test run names its own scratch root for the
# --from-self-test subprocesses (never a shared fixed path — two runs on
# one fixed path destroy each other, and a dead run's tree must never be
# reused by the next verdict).
ROOT_ENV = "NOTTHOTT_PAGE_GATE_ROOT"
RELATIVE_AGE = re.compile(r"\b\d+\s+(seconds?|minutes?|hours?|days?|weeks?|months?|years?)\s+old\b")
# A stamped value cell carries source prose verbatim (`data-value`), and that
# prose can legitimately say "a mere 14 years old" (real quest 388). The clock
# guard scans the page around such cells, never the source values themselves.
STAMPED_CELL = re.compile(r'<td\b[^>]*\bdata-value="[^"]*"[^>]*>.*?</td>', re.DOTALL)
HOST_PATH = "/home/"

# The npc model block (t_24fd549c): a page shows the shared render component's
# figure for ITS OWN roster row, or the component's absence sentence. The
# absence text is duplicated from `renders::Kind::Npc.absence()` on purpose —
# a page that paraphrases it has drifted from the component, and this copy is
# what makes that drift a gate failure instead of a silent wording change. A
# cold fixture build has no bake report, so the component names that missing
# source rather than claiming the client records no model.
NPC_RENDER_ABSENCE = ("This build has no baked render for this creature and "
                      "no bake report naming why, so the page shows none.")
# The D3 refusal rule (t_a1e7e4df): `renders::Kind::absence()` in full, copied
# so the gate can derive the absence text from the resolver's terminal reason.
# A page whose absence is any OTHER sentence is a guess dressed as an answer.
# Three no-model shapes stay distinct: no row in the baked asset table (the
# pinned subset), no row in the client's Creature table (the full decrypted
# export — 15,123 of 15,314 ids in join-diagnostic.json), and a row whose
# model file could not be bound or drawn in this build. "no-creature-row"
# names the client-table case; only "no-appearance" (an explicit report
# verdict that no appearance/creature-display row exists) says the client
# records no model. The cold "unknown" sentence names the missing source.
RENDER_ABSENCE_BY_REASON = {
    "item": {
        "no-appearance": "The client records no model for this item, so the page shows none.",
        "texture-refusal": "The client records a model for this item, but its textures could not all be bound, so the bake refused to draw it and the page shows none.",
        "missing-bytes": "The client records a model for this item, but its model bytes could not be fetched or drawn in this build, so the page shows none.",
        "unknown": "This build has no baked render for this item and no bake report naming why, so the page shows none.",
        "no-world-model": "This item has no world model, so the page shows none.",
        "no-appearance-row": "This item has no appearance row, so the page shows none.",
        "blank-model": "This item's model is blank, so the bake refused to draw it and the page shows none.",
    },
    "npc": {
        "no-appearance": "The client records no model for this creature, so the page shows none.",
        "no-creature-row": "The client's Creature table has no row for this NPC, so the page shows none.",
        "texture-refusal": "The client records a model for this creature, but its textures could not all be bound, so the bake refused to draw it and the page shows none.",
        "missing-bytes": "The client records a model for this creature, but its model bytes could not be fetched or drawn in this build, so the page shows none.",
        "unknown": "This build has no baked render for this creature and no bake report naming why, so the page shows none.",
        "no-world-model": "This creature has no world model, so the page shows none.",
        "no-appearance-row": "This creature has no appearance row, so the page shows none.",
        "blank-model": "This creature's model is blank, so the bake refused to draw it and the page shows none.",
    },
}
CLIENT_NO_MODEL = "client records no model"
# A texture refusal whose report why names the chosen display/model prints
# those ids in the refusal sentence. The gate derives the same sentence from
# the report's why; the pattern only accepts the exact fixed wording with a
# numeric display/model pair, never a paraphrase.
NAMED_TEXTURE_RE = re.compile(
    r"^(item|npc)/(\d+) \(display (\d+), model (\d+)\) resolves to a model with no texture"
)
NAMED_TEXTURE_SENTENCE_RE = re.compile(
    r"^The client records a model for this (?:creature|item) "
    r"\(display \d+, model \d+\), but its textures could not all be bound, "
    r"so the bake refused to draw it and the page shows none\.$"
)
# The model/appearance id a page itself carries: the World DB "Display ids"
# row (an NPC page with a Creature row ships it; an item's display row is the
# same World DB row), an explicitly stamped appearance/display id, or a
# ModelResourcesID_0 row. A client-tier icon fdid is a texture, not a model —
# t_c0f211ae showed an icon-only item page carrying the old client sentence
# while the bake report said the display had no world model, and flagging it
# was a false positive. The icon stays a texture; only model/appearance
# evidence counts.
DISPLAY_ID_ROW = re.compile(r'<th scope="row">Display ids</th><td>(\d+)</td>')
APPEARANCE_ID_ATTR = re.compile(r'data-(?:appearance|display)-id="(\d+)"')
MODEL_RESOURCE_ROW = re.compile(
    r'<th scope="row">(?:ModelResourcesID_0|Model)</th><td>(\d+)</td>')
MODEL_RESOURCE_ATTR = re.compile(
    r'data-(?:model|model-resource)-id="(\d+)"')
# The warm shape, byte-for-byte what `renders::figure` writes; src and alt are
# captured so the rule can demand this page's key and this page's entity.
NPC_RENDER_FIGURE_RE = re.compile(
    r'<figure class="render"><img class="render-img" src="([^"]*)" '
    r'alt="([^"]*)" width="320" height="320" loading="lazy" '
    r'decoding="async"></figure>'
)
NPC_RENDER_NONE_RE = re.compile(
    r'<p class="render render-none" data-render="absent">(.*?)</p>', re.S)
# A 1x1 PNG for the warm-state probe: the reader's contract is "bytes exist",
# and the page's own duty is the src — the pixels are the bake's, not ours.
WARM_PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDw"
    "AEhQGAhKmMIQAAAABJRU5ErkJggg==")
# The pending window the page gate must sample (t_cee8e178): the full
# index is in flight, not failed, for the whole duration of its fetch.
PENDING_DELAY_MS = 1500
PENDING_CHECK_AT_MS = 300


def relative_age_outside_values(raw: str) -> bool:
    """True when a relative-age phrase renders outside a stamped value cell."""
    return bool(RELATIVE_AGE.search(STAMPED_CELL.sub("", raw)))

# The ids the fixture guarantees. Items: named rows get pages, 871 (NULL
# name) does not. Spells: 500-505 get pages; 506 (empty name) and the
# non-integer recipe id must not.


class Page:
    """Parses one page: attributes, visible text, absences."""

    def __init__(self, path: Path):
        self.path = path
        html = path.read_text()
        self.raw = html
        self.attrs = []  # per-td attr dicts
        self.texts = []  # all visible text
        owner = self

        class P(HTMLParser):
            def handle_starttag(self, tag, attrs):
                if tag == "td":
                    owner.attrs.append(dict(attrs))

            def handle_data(self, data):
                owner.texts.append(data)

        P().feed(html)


def build_fixture(root: Path):
    root.mkdir(parents=True, exist_ok=True)
    out = root / "kbroot"
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(out)],
        ["python3", "testing/read_model_fixture.py", "--out", str(out)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            print(f"PAGE_GATE FAIL fixture-build: {' '.join(cmd)}")
            print(proc.stdout, proc.stderr)
            sys.exit(3)
    return out / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"


def render(model: Path, out: Path, env: dict | None = None) -> str:
    proc = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "--", "--read-model", str(model), "--out", str(out),
         "--professions-map", str(REPO / "testing" / "fixtures" / "professions" / "SkillLine-fixture.csv")],
        cwd=REPO / "site/render",
        capture_output=True,
        text=True,
        env={**os.environ, **(env or {})},
    )
    if proc.returncode != 0:
        print("PAGE_GATE FAIL render:", proc.stderr.strip())
        sys.exit(3)
    return proc.stdout.strip()


def fail(rule: str, detail: str) -> typing.NoReturn:
    if _WORKER["on"]:
        # A worker never prints and never exits: the failure travels out as
        # data, and the parent fails once, on the lowest id, with this
        # exact (rule, detail) — byte-identical to the serial gate's output.
        raise _GateFailure(rule, detail)
    gates_common.fail("PAGE_GATE", rule, detail)


class _GateFailure(Exception):
    """Carries (rule, detail) from a worker to the parent. Never printed twice."""

    def __init__(self, rule: str, detail: str):
        self.rule, self.detail = rule, detail
        super().__init__(f"{rule}: {detail}")


# Flip true only inside pool workers (fork-inherited; the parent never
# sets it). Serial runs and the parent's own checks keep gates_common.fail.
# "task" carries (fn, args) into forked workers (see _worker_init).
_WORKER: dict = {"on": False, "task": None}


def _worker_init(task):
    _WORKER["on"] = True
    # Fork-inherited task state: run_pages installs (fn, args) here BEFORE
    # the pool's workers fork, so each task pickles only the page id —
    # per-task pickling of the expected dict was the difference between
    # 405% CPU and saturation (measured 2026-12-18: 92s serial -> 58s at
    # 405% with per-task args; the task tuple rides the fork instead).
    _WORKER["task"] = task


def _check_page(id_):
    """One page in a worker: None on pass, (rule, detail) on a gate failure.

    An unexpected exception propagates and kills the run loudly — a worker
    crash is a defect, not a verdict.
    """
    fn, args = _WORKER["task"]
    try:
        fn(id_, *args)
        return None
    except _GateFailure as exc:
        return (exc.rule, exc.detail)


def run_pages(fn, ids, *args):
    """Per-page checks on a fork pool; fail on the first id, identically.

    The serial gate failed on the first bad page in loop (id) order — the
    parallel gate preserves that contract: every page is checked, the
    failures come back as data, and the parent re-fails on the lowest id
    through gates_common.fail, so the message is byte-identical. No check
    is weakened: a page that would have failed serially still fails, with
    the same rule name and detail.
    """
    ids = list(ids)
    procs = min(os.cpu_count() or 1, 16)
    task = (fn, args)
    if procs > 1 and len(ids) > 1:
        with multiprocessing.get_context("fork").Pool(
                processes=procs,
                initializer=_worker_init, initargs=(task,)) as pool:
            results = pool.map(_check_page, ids, chunksize=64)
    else:
        _WORKER["task"] = task
        try:
            results = [_check_page(i) for i in ids]
        finally:
            _WORKER["task"] = None
    for id_, res in zip(ids, results):
        if res is not None:
            gates_common.fail("PAGE_GATE", res[0], res[1])


def zone_display_names(rows) -> dict:
    """The label each zone row shows, derived from the model's own columns.

    Mirrors the renderer's rule (`t_26ca7b7a` D2): a name shared by more than
    one AreaTable row gets a qualifier — the parent area's id, else the map it
    sits on, else its own area id — except one colliding row that alone
    carries quests, which keeps the bare name. The parent is qualified by id,
    not name, so a sub-area never answers a search for its parent. Qualified
    labels that still collide get the area id appended. Derived here, from
    `r_zones`, not read from the render: a renderer that stopped qualifying
    rows must disagree with this.
    """
    groups = {}
    for row in rows:
        groups.setdefault(row["name"].casefold(), []).append(row)
    labels = {}
    for group in groups.values():
        if len(group) == 1:
            labels[group[0]["id"]] = group[0]["name"]
            continue
        quested = [r for r in group if r["quests"] > 0]
        plain = quested[0]["id"] if len(quested) == 1 else None
        for row in group:
            if row["id"] == plain:
                labels[row["id"]] = row["name"]
                continue
            parent = row["parent_area_id"]
            if parent is not None and parent != 0:
                # By id, not name: a parent's name in the label would make
                # the child match a search for the parent (`arathi highlands`
                # must name exactly one zone).
                qualifier = f"area {parent}"
            else:
                qualifier = row["continent_name"] or f"area {row['id']}"
            labels[row["id"]] = f"{row['name']} ({qualifier})"
    taken = set()
    unique = {}
    for id_ in sorted(labels):
        label = labels[id_]
        name = label
        attempt = 1
        while name.casefold() in taken:
            attempt += 1
            name = (f"{label} — area {id_}" if attempt == 2
                    else f"{label} — area {id_} ({attempt})")
        taken.add(name.casefold())
        unique[id_] = name
    # Keys are strings: this map is serialized into expected.json for the
    # supplied build, and JSON object keys are always strings. The in-process
    # fixture run must agree with the round-tripped supplied run.
    return {str(k): v for k, v in unique.items()}


def expected_from_model(model: Path):
    """The page set the model itself names — never a literal list (B9).

    Items: named rows get pages, nameless rows are skipped and counted.
    Spells: every named spell, plus every recipe's teaching spell (the
    recipe facts are real and the absence is the answer).
    The suggest sets are read the way the renderer must read them —
    THROUGH the FTS tables (the rowid join; seam §3 R5/R6), as (id, name)
    pairs. The NAME is expected, not just the id: a swapped source table
    keeps every row count and every id honest while lying about the one
    thing a visitor reads (D1 — the third gate that checked the proxy,
    not the visitor-facing fact).
    """
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        item_ids = [r[0] for r in conn.execute(
            "select id from r_items where name is not null order by id")]
        skipped = conn.execute(
            "select count(*) from r_items where name is null").fetchone()[0]
        spell_ids = sorted({r[0] for r in conn.execute(
            "select id from r_spells union select spell_id from r_recipes")})
        quest_ids = [r[0] for r in conn.execute(
            "select id from r_quests where name is not null and name != '' order by id")]
        # Every roster row gets a page, including the rows the dataset
        # records with an empty name (they carry a name absence — the
        # renderer must not skip them, and the gate must expect them).
        npc_ids = [r[0] for r in conn.execute(
            "select id from r_npcs order by id")]
        # The zone surface: every named AreaTable row the build copied. The
        # index keys zones on `area_id`, the one kind whose primary key is
        # not `id`.
        zone_ids = [r[0] for r in conn.execute(
            "select area_id from r_zones order by area_id")]
        zone_labels = zone_display_names([
            {"id": r[0], "name": r[1], "parent_area_id": r[2],
             "parent_name": r[3], "continent_id": r[4],
             "continent_name": r[5], "quests": r[6]}
            for r in conn.execute(
                "select area_id, name, parent_area_id, parent_name, "
                "continent_id, continent_name, quests from r_zones "
                "order by area_id")])
        suggest = {}
        for kind, fts, table, id_col in (
            ("item", "items_fts", "r_items", "id"),
            ("quest", "quests_fts", "r_quests", "id"),
            ("npc", "npcs_fts", "r_npcs", "id"),
            ("spell", "spells_fts", "r_spells", "id"),
            ("zone", "r_zones_fts", "r_zones", "area_id"),
        ):
            pairs = [[r[0], r[1]] for r in conn.execute(
                f"select x.{id_col}, x.name from {fts} f join {table} x on x.{id_col} = f.rowid "
                f"where x.name is not null and x.name != '' order by x.{id_col}")]
            if kind == "zone":
                pairs = [[id_, zone_labels[str(id_)]] for id_, _ in pairs]
            suggest[kind] = pairs
        built_at, build = (
            conn.execute("select value from read_model_meta where key = ?",
                         (key,)).fetchone()[0]
            for key in ("built_at", "build"))
        relations = relation_expectations(conn)
    finally:
        conn.close()
    # The linkable kinds — derived from the page sets the model names (the
    # render set), never a literal: a kind is in the suggest index only if
    # the renderer emits pages for it AND this model names at least one.
    # The renderer's page surfaces today: items (named rows), quests
    # (named rows), npcs (named roster rows — CAPABILITIES row 4) and
    # spells (named rows + recipe teaching spells).
    linkable = []
    if item_ids:
        linkable.append("item")
    if quest_ids:
        linkable.append("quest")
    if npc_ids:
        linkable.append("npc")
    if spell_ids:
        linkable.append("spell")
    if zone_ids:
        linkable.append("zone")
    suggest = {k: v for k, v in suggest.items() if k in linkable}
    return {"item_ids": item_ids, "skipped": skipped, "spell_ids": spell_ids,
            "quest_ids": quest_ids, "npc_ids": npc_ids, "zone_ids": zone_ids,
            "zone_labels": zone_labels,
            "suggest": suggest, "built_at": built_at, "build": build,
            "relations": relations}


# Wowhead's bottom-of-page relation tables on our own sources: one
# `<section class="relation-table" data-relation="<marker>">` whose heading
# carries the count of rows the table actually has (`Drops (1)`); the NPC
# topics open an `<h2>` and a quest's nested `Rewards` an `<h3>`.
RELATION_SECTION = re.compile(
    r'<section class="relation-table" data-relation="([^"]+)">\s*'
    r"<h([23])>(.*?) \((\d+)\)</h\2>(.*?)</section>",
    re.S,
)


def relation_expectations(conn) -> dict:
    """The rows each page's relation tables owe, read from its own store.

    NPC: `drops` is `r_npc_drops`, `sells` is `r_npc_vendor`, and
    `start-quests`/`end-quests` replay the renderer's join (a named quest
    whose start/end column names this roster row by name or by id). Quest:
    `rewards` is `r_quest_rewards`. A relation with no rows carries no
    entry at all, so the gate can separate "the store cannot fill it"
    (no table) from "the table is missing".
    """
    relations: dict = {}
    tables = {row[0] for row in conn.execute(
        "select name from sqlite_master where type = 'table'")}
    for kind, table, marker in (
        ("npc", "r_npc_drops", "drops"),
        ("npc", "r_npc_vendor", "sells"),
        ("quest", "r_quest_rewards", "rewards"),
    ):
        if table not in tables:
            continue
        id_column = "quest_id" if kind == "quest" else "npc_id"
        for page_id, count in conn.execute(
                f"select {id_column}, count(*) from {table} group by {id_column}"):
            relations.setdefault(kind, {}).setdefault(str(page_id), {})[marker] = count

    npc_names = dict(conn.execute("select id, name from r_npcs"))
    start_rows: dict = {}
    end_rows: dict = {}
    for quest_id, name, start_npc, end_npc in conn.execute(
            "select id, name, start_npc, end_npc from r_quests"):
        if not name:
            # The renderer skips a quest with no name: there is no page to
            # link, so the row is not owed.
            continue
        for column, bucket in ((start_npc, start_rows), (end_npc, end_rows)):
            if column:
                bucket.setdefault(column, set()).add(quest_id)
    for npc_id, npc_name in npc_names.items():
        for marker, bucket in (("start-quests", start_rows),
                               ("end-quests", end_rows)):
            matched = set(bucket.get(str(npc_id), ()))
            if npc_name:
                matched |= bucket.get(npc_name, set())
            if matched:
                relations.setdefault("npc", {}).setdefault(str(npc_id), {})[marker] = len(matched)
    return relations


def check_relation_tables(kind: str, ids: list, page_root: Path, expected: dict):
    """The relation component's rules over one page kind's rendered pages.

    - every section's heading count equals the rows its tbody carries (the
      number a visitor reads is the table they can count);
    - a section with zero rows is not emitted at all (hide-when-empty);
    - every row links an in-tree page (`/kind/id/`); a row with no link must
      carry a named absence instead of a blank cell;
    - the page set is cross-checked against the store: a table the store
      fills must render (`relation-table-missing`), and a table the store
      cannot fill must not (`relation-table-invented`).
    """
    want_all = expected.get("relations") or {}
    want_kind = want_all.get(kind) or {}
    # Mortar for "every click lands": the page sets this same build emitted.
    # A relation href outside those sets is a dead click in a table that
    # claims the item/quest is there.
    pages_by_kind = {
        "item": {int(i) for i in expected.get("item_ids", [])},
        "quest": {int(i) for i in expected.get("quest_ids", [])},
        "npc": {int(i) for i in expected.get("npc_ids", [])},
        "zone": {int(i) for i in expected.get("zone_ids", [])},
    }
    for id_ in ids:
        raw = (page_root / str(id_) / "index.html").read_text()
        markers = []
        for match in RELATION_SECTION.finditer(raw):
            marker, declared, body_html = match.group(1), int(match.group(4)), match.group(5)
            markers.append(marker)
            body = re.search(r"<tbody[^>]*>(.*?)</tbody>", body_html, re.S)
            body = body.group(1) if body else ""
            rows = re.findall(r"<tr\b", body)
            if not rows:
                fail(
                    "relation-table-empty",
                    f"{kind} {id_}: the {marker} table renders with no rows — "
                    "a table the store cannot fill must be omitted, not an "
                    "empty box",
                )
            if declared != len(rows):
                fail(
                    "relation-table-count",
                    f"{kind} {id_}: the {marker} heading claims ({declared}) "
                    f"but the table carries {len(rows)} rows",
                )
            for row_html in re.findall(r"<tr\b.*?</tr>", body, re.S):
                hrefs = re.findall(r'href="([^"]*)"', row_html)
                for href in hrefs:
                    if not href.startswith("/") or href.startswith("//"):
                        fail(
                            "relation-table-internal-links",
                            f"{kind} {id_}: the {marker} table links {href!r}, "
                            "not an in-tree page of ours",
                        )
                    target = re.fullmatch(r"/(item|quest|npc|zone)/(\d+)/", href)
                    if target and int(target.group(2)) not in pages_by_kind[target.group(1)]:
                        fail(
                            "relation-table-dead-link",
                            f"{kind} {id_}: the {marker} table links {href}, "
                            "but this build renders no such page — a row that "
                            "cannot be visited is not a relation",
                        )
                if not hrefs and 'data-absent="1"' not in row_html:
                    fail(
                        "relation-table-absence",
                        f"{kind} {id_}: a {marker} row carries no link and no "
                        "absence sentence — an empty cell is not an answer",
                    )
        if len(set(markers)) != len(markers):
            fail("relation-table-count",
                 f"{kind} {id_}: a relation marker renders more than once")
        want = want_kind.get(str(id_), {})
        for marker, count in want.items():
            if marker not in markers:
                fail(
                    "relation-table-missing",
                    f"{kind} {id_}: the store names {count} {marker} row(s) "
                    f"but the page renders no {marker} table",
                )
        for marker in markers:
            if marker not in want:
                fail(
                    "relation-table-invented",
                    f"{kind} {id_}: the {marker} table renders for a page the "
                    "store gives no such rows — a phantom table",
                )


def save_expected(root: Path, expected: dict):
    (root / "expected.json").write_text(json.dumps(expected))


def load_expected(root: Path) -> dict:
    path = root / "expected.json"
    if not path.is_file():
        fail("page-count", "expected.json absent — the model-derived page set was never recorded")
    return json.loads(path.read_text())


def _item_page(id_: int, expected, fixture_traps, item_dir):
    """One page of check_item_page_pages, verbatim from the serial loop (parallelized 2026-12-18)."""
    page = Page(item_dir / str(id_) / "index.html")

    # B5: every value-carrying td is fully provenance-stamped.
    for attrs in page.attrs:
        if "data-value" in attrs:
            for required in ("data-source", "data-built-at", "data-tier"):
                if required not in attrs:
                    fail(
                        "provenance-completeness",
                        f"item {id_}: data-value without {required} ({attrs.get('data-field')})",
                    )

    # B7: an absence is a sentence, not an empty cell.
    for m in re.finditer(r'data-absent="1">(.*?)</td>', page.raw, re.DOTALL):
        if not m.group(1).strip():
            fail("absence-sentences", f"item {id_}: an absence cell is empty")

    # B8: server-tier fields carry their pins — the extract pins
    # (sha256/licence/upstream) or the overlay's dataset pins
    # (sha256/version/commit) — and kb fields never do.
    for attrs in page.attrs:
        if attrs.get("data-tier") == "server":
            if "data-sha256" not in attrs:
                fail("server-tier-pins", f"item {id_}: server field missing data-sha256")
            overlay_pins = "data-version" in attrs or "data-commit" in attrs
            required = ("data-version", "data-commit") if overlay_pins \
                else ("data-licence", "data-upstream")
            for pin in required:
                if pin not in attrs:
                    fail("server-tier-pins", f"item {id_}: server field missing {pin}")
        if attrs.get("data-tier") == "kb" and "data-sha256" in attrs:
            fail("server-tier-pins", f"item {id_}: kb field carries an extract pin")

    # B6: the page names the MODEL's stamps in visible text — read
    # from the model's meta, never a literal: the fixture's stamps
    # are not the real corpus's (t_46eb29ab: the supplied-tree run
    # died on the fixture's timestamp before it could reach the
    # search rules).
    joined = " ".join(page.texts)
    if expected["built_at"] not in joined or expected["build"] not in joined:
        fail("visible-source", f"item {id_}: page text must name built_at and KB build")

    # B10: no host paths, no relative age, no clock.
    if HOST_PATH in page.raw:
        fail("no-host-paths", f"item {id_}: a host path leaked into the page")
    if relative_age_outside_values(page.raw):
        fail("no-clock", f"item {id_}: a relative-age phrase is a clock read")

    # The citation removal (t_0f5749e6, owner ruling §2 in
    # docs/decisions/2026-12-14-owner-directives-late.md): NO item page
    # carries a wowhead.com reference — the removal's own guard.
    if "wowhead.com" in page.raw:
        fail("no-wowhead-citations",
             f"item {id_}: a wowhead.com reference renders — the owner "
             "ruling removed the citations outright")

    # B11: hostile characters parse as text (checked concretely on 874,
    # a fixture trap row).
    if id_ == 874 and fixture_traps:
        hostile = "Salt & Pepper, 'Cursed' \"Beta\" <v2>"
        texts = " ".join(page.texts)
        if hostile not in texts:
            fail("escaping", "item 874: the hostile name did not round-trip as text")
        if "<v2>" in page.raw:
            fail("escaping", "item 874: raw <v2> markup leaked into the page")



def check_item_pages(dist: Path, expected: dict, fixture_traps: bool = True):
    """B5/B7/B8/B10/B11 over the item pages, plus the page count (B9).
    The fixture_traps flag scopes the hostile-characters row (874) — a
    trap row only the fixture builds; a supplied tree's item 874 is a
    different item."""
    item_dir = dist / "item"
    ids = sorted(int(p.name) for p in item_dir.iterdir())
    if ids != expected["item_ids"]:
        fail("page-count", f"rendered {ids}, the model names {expected['item_ids']} (nameless rows must be skipped)")

    run_pages(_item_page, ids, expected, fixture_traps, item_dir)


def _spell_page(id_: int, spell_dir):
    """One page of check_spell_page_pages, verbatim from the serial loop (parallelized 2026-12-18)."""
    page = Page(spell_dir / str(id_) / "index.html")

    # Every value-carrying td on a spell page is fully stamped.
    for attrs in page.attrs:
        if "data-value" in attrs:
            for required in ("data-source", "data-built-at", "data-tier"):
                if required not in attrs:
                    fail(
                        "spell-provenance-completeness",
                        f"spell {id_}: data-value without {required} ({attrs.get('data-field')})",
                    )
        # The KB-by-construction stamp renders as the name "kb": a
        # db/table/id triple on a recipe cell would be an invented stamp.
        source = attrs.get("data-source", "")
        if attrs.get("data-tier") == "kb" and not (
            re.fullmatch(r"[^/\s]+/[^/\s]+/\d+", source)
            or re.fullmatch(r"kb-by-construction/[^/\s]+", source)
        ):
            fail(
                "kb-by-construction-source",
                f"spell {id_}: a kb-tier cell's data-source is "
                f"{source!r}, neither a db/table/id row nor a "
                f"kb-by-construction/<table> name",
            )

    # An absence is a sentence, not an empty cell.
    for m in re.finditer(r'data-absent="1">(.*?)</td>', page.raw, re.DOTALL):
        if not m.group(1).strip():
            fail("spell-absence-sentences", f"spell {id_}: an absence cell is empty")

    # No host paths, no relative age, no clock.
    if HOST_PATH in page.raw:
        fail("no-host-paths", f"spell {id_}: a host path leaked into the page")
    if relative_age_outside_values(page.raw):
        fail("no-clock", f"spell {id_}: a relative-age phrase is a clock read")



def check_spell_pages(dist: Path, expected: dict, fixture_traps: bool = True):
    """The spell/recipe slice's rules over the /spell/ pages. The
    fixture_traps block (spells 500/501's lineage literals, route and
    reagent states) pins specific trap rows only the fixture builds —
    a supplied tree (the real corpus) has different rows under those
    ids, so the traps stay a fixture-scoped proof; the per-page rules
    above are attribute-driven and run on any tree."""
    spell_dir = dist / "spell"
    ids = sorted(int(p.name) for p in spell_dir.iterdir())
    if ids != expected["spell_ids"]:
        fail(
            "spell-page-count",
            f"rendered spell pages {ids}, the model names {expected['spell_ids']} "
            "(every named spell plus every recipe's teaching spell — a nameless spell with no recipe gets no page)",
        )

    run_pages(_spell_page, ids, spell_dir)

    if not fixture_traps:
        return
    # recipe-lineage-verbatim: the row lineage rides the page verbatim —
    # and 501's absent lineage fields must not appear at all.
    page500 = Page(spell_dir / "500" / "index.html")
    for attr, value in (
        ("data-lineage-source", "kb:recipes"),
        ("data-lineage-build", "1.60.1.70000"),
        ("data-lineage-generated-at", "2026-11-01T00:00:00Z"),
    ):
        if page500.raw.count(f'{attr}="{value}"') != 1:
            fail(
                "recipe-lineage-verbatim",
                f"spell 500: {attr} must be exactly {value!r}, once",
            )
    page501_raw = (spell_dir / "501" / "index.html").read_text()
    for attr in ("data-lineage-source", "data-lineage-generated-at"):
        if attr in page501_raw:
            fail("recipe-lineage-verbatim", f"spell 501: {attr} rendered for a NULL lineage field")

    # meta-build-not-lineage: the page's build chip is the MODEL's build;
    # the recipe block's lineage build is a different number. A page that
    # shows only one of them (or conflates them) is lying either way.
    joined500 = " ".join(page500.texts)
    if "1.60.1.71139" not in joined500:
        fail("meta-build-not-lineage", "spell 500: the model's build (1.60.1.71139) is not on the page")
    if "1.60.1.70000" not in joined500:
        fail("meta-build-not-lineage", "spell 500: the row's lineage build (1.60.1.70000) is not on the page")
    if "1.60.1.70000" in page501_raw and 'data-lineage-build="1.60.1.70000"' not in page501_raw:
        fail("meta-build-not-lineage", "spell 501: the lineage build leaked into visible text")

    # item-route-states: a link only where a page exists — never a 404.
    if 'href="/item/868/"' not in page500.raw or 'href="/item/870/"' not in page500.raw:
        fail("item-route-states", "spell 500: a named reagent/output must link its /item/ page")
    page502_raw = (spell_dir / "502" / "index.html").read_text()
    if 'href="/item/4242/"' in page502_raw:
        fail("item-route-states", "spell 502: linked item 4242, which has no page (NoRow)")
    if "4242" not in page502_raw or "the KB records no item with id 4242" not in page502_raw:
        fail("item-route-states", "spell 502: the absent output must render its id and the item-absent sentence")
    page503_raw = (spell_dir / "503" / "index.html").read_text()
    if 'href="/item/871/"' in page503_raw:
        fail("item-route-states", "spell 503: linked item 871, which has no name (NoName)")
    if "the KB records no name for this item" not in page503_raw:
        fail("item-route-states", "spell 503: the nameless reagent must carry the no-name sentence")
    page501 = Page(spell_dir / "501" / "index.html")
    texts501 = " ".join(page501.texts)
    if "the KB names no spell with this id" not in texts501:
        fail("spell-absence-sentences", "spell 501: the absent teaching spell must be named as a sentence")
    if len(re.findall(r'data-absent="1"', page501.raw)) < 8:
        fail("spell-absence-sentences", "spell 501: fewer than 8 named absence cells")
    # 504: a named spell the KB records no recipe for.
    page504_raw = (spell_dir / "504" / "index.html").read_text()
    if "the KB records no recipe that teaches this spell" not in page504_raw:
        fail("spell-absence-sentences", "spell 504: the no-recipe absence must be a sentence")

    # reagent-list-is-truth: the rendered list is the truth; the KB's
    # reagent_count is a labelled claim that never becomes the list.
    if page500.raw.count('data-field="slot"') != 3 or 'data-value="0"' not in page500.raw:
        fail("reagent-list-is-truth", "spell 500: exactly 3 reagent rows (slots 1-3), the zero count rendered as 0")
    if 'data-field="slot"' in page502_raw:
        fail("reagent-list-is-truth", "spell 502: a reagent row rendered for a recipe whose KB claim says 1 and whose reagent rows number 0")
    if "the KB records no reagent rows for this recipe" not in page502_raw:
        fail("reagent-list-is-truth", "spell 502: the empty reagent list must say so")
    if re.search(r'data-field="count"[^>]*data-value', page501.raw):
        fail("reagent-list-is-truth", "spell 501: the NULL reagent count rendered as a value (NULL is an absence)")
    claim502 = re.search(
        r'data-field="reagent_count" data-value="(\d+)"', page502_raw
    )
    if not claim502 or claim502.group(1) != "1":
        fail("reagent-list-is-truth", "spell 502: the KB's reagent_count claim (1) must render, labelled as a claim")

    # skill-label-distinct: the KB tier and the real requirement are two
    # rows with two labels — the fixture's 85/100 makes a swap visible.
    m_req = re.search(
        r'<th scope="row">Required skill</th><td [^>]*data-field="required_skill" data-value="(\d+)"',
        page500.raw,
    )
    m_tier = re.search(
        r'<th scope="row">Skill tier \(KB\)</th><td [^>]*data-field="skill_tier" data-value="(\d+)"',
        page500.raw,
    )
    if not m_req or m_req.group(1) != "85":
        fail("skill-label-distinct", "spell 500: the Required skill row must render 85")
    if not m_tier or m_tier.group(1) != "100":
        fail("skill-label-distinct", "spell 500: the Skill tier (KB) row must render 100")
    if page500.raw.count("Required skill") != 1:
        fail("skill-label-distinct", "spell 500: the two skill rows must not share a label")

    # escaping, spell flavour: the hostile spell name round-trips as text.
    page505 = Page(spell_dir / "505" / "index.html")
    hostile = "Salt & Pepper, 'Cursed' \"Beta\" <v2>"
    if hostile not in " ".join(page505.texts):
        fail("escaping", "spell 505: the hostile name did not round-trip as text")
    if "<v2>" in page505.raw:
        fail("escaping", "spell 505: raw <v2> markup leaked into the page")

    # The effects gap is NAMED on every spell page — never papered over.
    for id_ in expected["spell_ids"]:
        page = Page(spell_dir / str(id_) / "index.html")
        if "no spell description or effects" not in " ".join(page.texts):
            fail(
                "spell-absence-sentences",
                f"spell {id_}: the page must name the effects gap, not silently skip it",
            )


def escape_like_renderer(s: str) -> str:
    """The renderer's `esc` (linkify::escape), for exact mention bytes."""
    return (s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
             .replace('"', "&quot;").replace("'", "&#39;"))


def escaped_lower(s: str) -> str:
    """The linker's name key: escape, then ASCII-lowercase. A quest titled
    "How To" and an item named "How to" collide here, so an item mention
    cannot claim a tier for a name another kind owns."""
    return "".join(c.lower() if "A" <= c <= "Z" else c
                   for c in escape_like_renderer(s))


def check_quest_item_mentions(dist: Path):
    """D2: a quest's "Starts with"/"Ends with" cell that names an item must
    print the shared bracketed, tier-classed item mention — not ordinary ink.

    The item names and their tier classes come from the shipped
    `/item-names.json` join; the names of every other entity kind come from
    the shipped `search.json`. So this walks the whole quest corpus (the real
    render in supplied mode, the fixture render in CI) and asks, for each
    identity cell whose `data-value` is an item name, whether it went
    through the shared component. A name several pages own is coloured but
    claims no id; only owning items of different tiers keep plain text —
    the named absence, never a guessed colour.
    """
    rule = "quest-item-mentions"
    names = json.loads((dist / "item-names.json").read_text())
    index = json.loads((dist / "search.json").read_text())
    owners: dict = {}
    for entry in index:
        owners.setdefault(escaped_lower(entry["name"]), []).append(entry)

    covered = 0
    quest_dir = dist / "quest"
    for path in sorted(quest_dir.glob("*/index.html")):
        raw = path.read_text()
        where = path.relative_to(dist).as_posix()
        for cell_match in re.finditer(r"<td\b([^>]*)>(.*?)</td>", raw, re.DOTALL):
            attrs = dict(re.findall(r'([a-z-]+)="([^"]*)"', cell_match.group(1)))
            field = attrs.get("data-field")
            if field not in ("start_npc", "end_npc"):
                continue
            value = attrs.get("data-value")
            if value is None:
                continue  # a named absence sentence, not a value
            name = html.unescape(value)
            pages = owners.get(escaped_lower(name), [])
            item_pages = [e for e in pages if e["kind"] == "item"]
            if not item_pages:
                continue
            covered += 1
            cell = cell_match.group(2)
            classes = {names[str(e["id"])]["class"] for e in item_pages}
            if len(classes) != 1:
                # No single tier the model can name: plain text is the
                # honest answer, never a coloured guess.
                if '<span class="q-' in cell or 'class="item-link"' in cell:
                    fail(rule, f"{where}: the {field} cell claims a tier for "
                               f"{name!r}, whose item pages disagree: "
                               f"{cell[:200]!r}")
                continue
            cls = next(iter(classes))
            want = f'<span class="{cls}">[{escape_like_renderer(name)}]</span>'
            if want not in cell:
                fail(rule, f"{where}: the {field} cell names item {name!r} of "
                           f"tier {cls} but prints {cell[:200]!r}, not the "
                           f"shared bracketed tier-classed mention {want!r} — "
                           "a bare item name in default ink")
            # Only the kinds Linker indexes (item, npc, quest, zone) can
            # make a name ambiguous; spells are not in that index. A unique
            # item name with no cross-kind owner gets the tooltip's facts;
            # a name several pages own is coloured but claims no id.
            cross_kind = any(e["kind"] in ("npc", "quest", "zone") for e in pages)
            if len(item_pages) != 1 or cross_kind:
                if 'class="item-link"' in cell:
                    fail(rule, f"{where}: {len(item_pages)} item pages or "
                               f"another kind own {name!r}; a link to one id "
                               "would be a guess")
                continue
            entry = item_pages[0]
            anchor = re.search(r'<a class="item-link"[^>]*>', cell)
            if anchor is None:
                fail(rule, f"{where}: {name!r} owns exactly one item page but "
                           "the cell carries no shared item-link anchor — the "
                           "item tooltip's facts are missing")
            tag = anchor.group(0)
            for attr, expected in (
                ("data-item-id", str(entry["id"])),
                ("data-item-name", escape_like_renderer(name)),
                ("data-quality", str(entry.get("quality"))),
                ("data-quality-class", cls),
            ):
                if f'{attr}="{expected}"' not in tag:
                    fail(rule, f"{where}: the {name!r} mention carries no "
                               f'{attr}="{expected}": {tag[:250]}')
    if covered == 0:
        fail(rule, "the rendered tree carries no item-named start_npc/end_npc "
                   "cell — the rule would pass vacuously (the fixture names "
                   "one item as a giver and one as a finisher)")
def _quest_page(id_: int, expected, quest_dir):
    """One page of check_quest_page_pages, verbatim from the serial loop (parallelized 2026-12-18)."""
    page = Page(quest_dir / str(id_) / "index.html")

    # B5: every value-carrying td is fully provenance-stamped.
    for attrs in page.attrs:
        if "data-value" in attrs:
            for required in ("data-source", "data-built-at", "data-tier"):
                if required not in attrs:
                    fail(
                        "quest-provenance-completeness",
                        f"quest {id_}: data-value without {required} "
                        f"({attrs.get('data-field')})",
                    )
        tier = attrs.get("data-tier")
        source = attrs.get("data-source", "")
        if tier == "kb":
            if not (
                re.fullmatch(r"[^/\s]+/[^/\s]+/\d+", source)
                or re.fullmatch(r"kb-by-construction/[^/\s]+", source)
            ):
                fail(
                    "quest-kb-source",
                    f"quest {id_}: a kb cell's data-source is {source!r}, "
                    "neither a db/table/id row nor a kb-by-construction/<table> name",
                )
            if any(pin in attrs for pin in
                   ("data-sha256", "data-licence", "data-upstream")):
                fail(
                    "quest-tier-pins",
                    f"quest {id_}: a kb cell carries snapshot pins",
                )
        elif tier == "snapshot":
            if not re.fullmatch(r"snapshot/[^/\s]+/[^/\s]+", source):
                fail(
                    "quest-snapshot-source",
                    f"quest {id_}: a snapshot cell's data-source is {source!r}, "
                    "not snapshot/<clone>/<build>",
                )
            for pin in ("data-sha256", "data-licence", "data-upstream"):
                if pin not in attrs:
                    fail(
                        "quest-snapshot-pins",
                        f"quest {id_}: a snapshot cell is missing {pin}",
                    )
        elif tier is not None:
            fail(
                "quest-tier-shapes",
                f"quest {id_}: a value cell carries tier {tier!r}, which "
                "has no stamp shape on a quest page",
            )

    # An absence is a sentence that names the field it refuses (or the
    # missing detail row that explains every field of it).
    for m in re.finditer(
        r'<td[^>]*data-absent="1"[^>]*>(.*?)</td>', page.raw, re.DOTALL
    ):
        tag, sentence = m.group(0), m.group(1).strip()
        if not sentence:
            fail("quest-absence-sentences", f"quest {id_}: an absence cell is empty")
        fieldm = re.search(r'data-field="([a-z_]+)"', tag)
        if fieldm:
            field = fieldm.group(1)
            subject = field.split("_")[-1]
            if subject not in sentence and "quest detail row" not in sentence:
                fail(
                    "quest-absence-sentences",
                    f"quest {id_}: the {field} absence sentence {sentence!r} "
                    "does not name its subject",
                )

    # The owner ruling removed Wowhead citations outright — quest pages too.
    if "wowhead.com" in page.raw:
        fail(
            "quest-no-wowhead",
            f"quest {id_}: a wowhead.com reference renders — the owner "
            "ruling removed the citations outright",
        )

    # B6: the page names the model's own stamps in visible text.
    joined = " ".join(page.texts)
    if expected["built_at"] not in joined or expected["build"] not in joined:
        fail(
            "quest-visible-source",
            f"quest {id_}: page text must name the model's built_at and KB build",
        )

    # B10: no host paths, no relative age.
    if HOST_PATH in page.raw:
        fail("quest-no-host-paths", f"quest {id_}: a host path leaked into the page")
    if relative_age_outside_values(page.raw):
        fail("quest-no-clock", f"quest {id_}: a relative-age phrase is a clock read")



def check_quest_pages(dist: Path, expected: dict, fixture_traps: bool = True):
    """The quest-page slice's rules (`CAPABILITIES.md` row 3).

    Every value-carrying cell on a `/quest/<id>/` page names its tier and
    its stamp shape (a KB row is kb, a kb-by-construction table is kb, the
    client record is `snapshot` with its three pins); every absence is a
    sentence that names its subject; no host paths, no clock, no Wowhead
    citation. The page set is the model's named quests, never a literal.
    """
    quest_dir = dist / "quest"
    ids = sorted(int(p.name) for p in quest_dir.iterdir())
    if ids != expected["quest_ids"]:
        fail(
            "quest-page-count",
            f"rendered quest pages {ids}, the model names "
            f"{expected['quest_ids']} (named rows only)",
        )
    check_relation_tables("quest", ids, quest_dir, expected)
    check_quest_item_mentions(dist)

    run_pages(_quest_page, ids, expected, quest_dir)

    if not fixture_traps:
        return

    # --- fixture traps (ids guaranteed by make_kb.py) --------------------
    r700 = (quest_dir / "700" / "index.html").read_text()
    m = re.search(
        r'data-field="objective_text" data-value="([^"]*)" '
        r'data-source="([^"]*)"[^>]*data-tier="([a-z]+)"',
        r700,
    )
    if (
        not m
        or m.group(1) != "A different client wording of the objective."
        or m.group(3) != "snapshot"
        or not m.group(2).startswith("snapshot/eg-link-output-wowf/")
    ):
        fail(
            "quest-snapshot-objective",
            "quest 700: the client record's objective wording must render "
            "with the snapshot tier and its pins",
        )
    if "Kill the example beasts and collect their heads." not in r700:
        fail(
            "quest-stale-quoted",
            "quest 700: the displaced merge objective wording must be quoted, "
            "not dropped",
        )
    if not re.search(
        r'data-field="quest_xp" data-value="335" '
        r'data-source="quests\.json/quests/700"[^>]*data-tier="kb"',
        r700,
    ):
        fail(
            "quest-merge-source",
            "quest 700: xp must carry the quests.json/quests/700 merge stamp at kb tier",
        )
    if not re.search(
        r'data-field="description" data-value="[^"]*" '
        r'data-source="snapshot/[^"]*"[^>]*data-tier="snapshot"',
        r700,
    ):
        fail(
            "quest-snapshot-record",
            "quest 700: description must render as a pinned snapshot value",
        )
    if "<b>bold</b>" in r700 or "&lt;b&gt;bold&lt;/b&gt;" not in r700:
        fail(
            "quest-escaping",
            "quest 700: the client description's markup must parse as text",
        )
    if 'href="/item/870/"' not in r700:
        fail(
            "quest-provided-links",
            "quest 700: provided item 870 must resolve to its item page link",
        )
    if 'href="/item/869/"' not in r700:
        fail(
            "quest-reward-routes",
            "quest 700: reward item 869 must link its item page",
        )
    if "the KB records no effect for this quest reward" not in r700:
        fail(
            "quest-reward-routes",
            "quest 700: the null reward effect must be a named absence",
        )
    if 'href="/quest/701/"' not in r700:
        fail(
            "quest-chain-routes",
            "quest 700: following quest 701 must link its quest page",
        )

    r701 = (quest_dir / "701" / "index.html").read_text()
    if "the KB records no quest_level for this quest" not in r701 \
            or r701.count('data-absent="1"') < 10:
        fail(
            "quest-absence-sentences",
            "quest 701: NULL KB fields must render as field-named absences",
        )
    if "the client record records no description for this quest" not in r701:
        fail(
            "quest-snapshot-record",
            "quest 701: a quest with no client record must name the absence, "
            "not invent a value",
        )

    r703 = (quest_dir / "703" / "index.html").read_text()
    if not re.search(r'data-field="quest_xp" data-value="0"', r703):
        fail(
            "quest-zero-is-answer",
            "quest 703: recorded zero XP must render as 0, not an absence",
        )
    if "the KB records no objective rows for this quest" not in r703 \
            or "the KB records no reward rows for this quest" not in r703:
        fail(
            "quest-absence-sentences",
            "quest 703: empty objective/reward lists must say so",
        )

    page704 = Page(quest_dir / "704" / "index.html")
    hostile = "Salt & Pepper 'Cursed' \"Beta\" <v2>"
    if hostile not in " ".join(page704.texts):
        fail("quest-escaping", "quest 704: the hostile title did not round-trip as text")
    if "<v2>" in page704.raw:
        fail("quest-escaping", "quest 704: raw <v2> markup leaked into the title")
    if "the KB records no quest detail row for this quest" not in page704.raw \
            or 'data-field="quest_xp" data-absent="1"' not in page704.raw:
        fail(
            "quest-no-detail-absent",
            "quest 704: a quest with no detail row must name that absence "
            "in every detail-driven field",
        )

    r705 = (quest_dir / "705" / "index.html").read_text()
    if 'href="/item/868/"' not in r705:
        fail(
            "quest-objective-routes",
            "quest 705: item objective 868 must link its item page",
        )
    if 'href="/item/4242/"' in r705 or "the KB records no item with id 4242" not in r705:
        fail(
            "quest-objective-routes",
            "quest 705: objective item 4242 has no page — it must carry the "
            "absence sentence and no link",
        )
    if 'data-field="objective_count" data-absent="1"' not in r705 \
            or "the KB records no count for this quest objective" not in r705:
        fail(
            "quest-absence-sentences",
            "quest 705: the NULL objective count must be a named absence",
        )
    if 'data-field="reward_item_name" data-absent="1"' not in r705 \
            or 'href="/item/871/"' in r705 \
            or "the KB records no name for this item" not in r705:
        fail(
            "quest-reward-routes",
            "quest 705: the nameless reward 871 must carry no link and the "
            "no-name sentence",
        )
    if 'href="/quest/702/"' not in r705:
        fail(
            "quest-chain-routes",
            "quest 705: prerequisite quest 702 must link its quest page",
        )


def _npc_page(id_: int, expected, npc_dir):
    """One page of check_npc_page_pages, verbatim from the serial loop (parallelized 2026-12-18)."""
    page = Page(npc_dir / str(id_) / "index.html")

    # The model block (t_24fd549c): exactly one of the shared component's
    # two shapes, keyed on THIS page's roster id. Never both, never
    # neither — a page with no block renders nothing where the model
    # belongs, and a page with both is a lie whichever way it is read.
    figures = NPC_RENDER_FIGURE_RE.findall(page.raw)
    absences = NPC_RENDER_NONE_RE.findall(page.raw)
    if len(figures) + len(absences) != 1:
        fail(
            "npc-render",
            f"npc {id_}: {len(figures)} render figure(s) and "
            f"{len(absences)} absence sentence(s) — every npc page "
            "carries exactly one model block",
        )
    if figures:
        src, alt = figures[0]
        if src != f"/renders/npc/{id_}.png":
            fail(
                "npc-render",
                f"npc {id_}: the render's src is {src!r}; the key is "
                f"(npc, {id_}) — /renders/npc/{id_}.png",
            )
        if not alt.strip():
            fail(
                "npc-render",
                f"npc {id_}: the render's alt is empty — the image "
                "names no entity to anyone who cannot see it",
            )
    elif (absences[0].strip() not in RENDER_ABSENCE_BY_REASON["npc"].values()
              and not NAMED_TEXTURE_SENTENCE_RE.match(absences[0].strip())):
        fail(
            "npc-render",
            f"npc {id_}: the absence reads {absences[0]!r}, not one of the "
            "component's terminal-reason sentences",
        )

    # The page shell (t_aae33b29). An npc page is a page of this site:
    # it returns through `design::shell` like the item page, so it
    # carries the viewport meta (a phone lays it out at 390px, not 980),
    # the masthead nav (a visitor arriving from search can still reach
    # Search/Ask/Prove it), the skip link, the `.prose` measure and the
    # footer build stamp. No structural rule existed for any page kind,
    # and axe cannot see a missing meta or a missing landmark — that
    # blindness is how the bare-head template shipped.
    shell = [
        ('<meta name="viewport" content="width=device-width, initial-scale=1">',
         "the viewport meta"),
        ('<a class="skip-link" href="#main">', "the skip link"),
        ('<header class="masthead">', "the masthead header"),
        ('<nav class="nav" aria-label="Main">', "the masthead nav"),
        ('<main id="main" class="shell-main">', "the shell main landmark"),
        ('<div class="prose">', "the prose measure"),
        ('<footer class="shell-footer smallprint">', "the footer build stamp"),
    ]
    for needle, what in shell:
        if needle not in page.raw:
            fail(
                "npc-shell",
                f"npc {id_}: the page is missing {what} — it does not "
                "return through design::shell",
            )
    for href in ("/", "/search/", "/ask/", "/prove-it/"):
        if f'<a href="{href}"' not in page.raw:
            fail(
                "npc-shell",
                f"npc {id_}: the masthead nav carries no {href} link",
            )

    # B5: every value-carrying td is fully provenance-stamped.
    for attrs in page.attrs:
        if "data-value" in attrs:
            for required in ("data-source", "data-built-at", "data-tier"):
                if required not in attrs:
                    fail(
                        "npc-provenance-completeness",
                        f"npc {id_}: data-value without {required} "
                        f"({attrs.get('data-field')})",
                    )
            tier = attrs.get("data-tier")
            source = attrs.get("data-source", "")
            if tier == "server":
                # The roster/spawns/drops come from the hash-verified
                # polestar overlay; the four world-DB-only NPCs' identity
                # comes from the ruling-compliant world DB
                # (wow_forever.db/npcs/<id>) — also server tier, also
                # sha-pinned, and the only dataset that holds those ids.
                if not (source.startswith("polestar")
                        or source.startswith("wow_forever.db/")):
                    fail(
                        "npc-server-source",
                        f"npc {id_}: a server cell's data-source is {source!r}, "
                        "not the polestar overlay or the world DB of record",
                    )
                if "data-sha256" not in attrs:
                    fail(
                        "npc-server-pins",
                        f"npc {id_}: a server cell is missing its sha256 pin",
                    )
            elif tier == "snapshot":
                if not re.fullmatch(r"snapshot/[^/\s]+/[^/\s]+", source):
                    fail(
                        "npc-snapshot-source",
                        f"npc {id_}: a snapshot cell's data-source is {source!r}, "
                        "not snapshot/<clone>/<build>",
                    )
                for pin in ("data-sha256", "data-licence", "data-upstream"):
                    if pin not in attrs:
                        fail(
                            "npc-snapshot-pins",
                            f"npc {id_}: a snapshot cell is missing {pin}",
                        )
            else:
                fail(
                    "npc-tier-shapes",
                    f"npc {id_}: a value cell carries tier {tier!r}, which "
                    "has no stamp shape on an npc page",
                )

    # An absence is a sentence that names the field it refuses (or the
    # missing detail row that explains every field of it).
    for m in re.finditer(
        r'<td[^>]*data-absent="1"[^>]*>(.*?)</td>', page.raw, re.DOTALL
    ):
        tag, sentence = m.group(0), m.group(1).strip()
        if not sentence:
            fail("npc-absence-sentences", f"npc {id_}: an absence cell is empty")
        fieldm = re.search(r'data-field="([a-z_]+)"', tag)
        if fieldm:
            field = fieldm.group(1)
            subject = field.split("_")[-1]
            owner = field.split("_")[0]
            if (subject not in sentence and owner not in sentence
                    and "row" not in sentence):
                fail(
                    "npc-absence-sentences",
                    f"npc {id_}: the {field} absence sentence {sentence!r} "
                    "does not name its subject",
                )

    # A value cell must SHOW its value (t_d376bd8b D1). The vendor
    # "Special" cell shipped blank while data-value carried
    # "limited (stockMax 2)": the renderer pushed the string into the
    # plain join and not the HTML one, so the page held an answer no
    # player could read, and nothing asserted the two agreed. The
    # receipt and the source clause are provenance, not the value —
    # strip them, then the cell's own text must not be empty.
    for m in re.finditer(
        r"<td ([^>]*data-value=\"[^\"]*\"[^>]*)>(.*?)</td>", page.raw, re.DOTALL
    ):
        tag_attrs, inner = m.groups()
        if 'data-absent="1"' in tag_attrs:
            continue
        value = re.sub(r'<p class="receipt".*?</p>', "", inner, flags=re.DOTALL)
        value = re.sub(
            r'<span class="smallprint">.*?</span>', "", value, flags=re.DOTALL
        )
        value = re.sub(r"<[^>]+>", "", value)
        if not value.strip():
            field = re.search(r'data-field="([^"]+)"', tag_attrs)
            field_name = field.group(1) if field else "?"
            fail(
                "npc-value-visible",
                f"npc {id_}: the {field_name} cell carries a data-value "
                "but renders no text — the page holds an answer the "
                "player cannot read",
            )

    # Markup escaped into visible text is the other half of "the cell
    # shows what it holds": the linked cost-item branch shipped a
    # literal `&lt;a href=…&gt;` because the joined HTML was escaped a
    # second time, so the name was there but the link was dead
    # (t_d376bd8b D2). No rendered page may carry an escaped anchor.
    if "&lt;a href=" in page.raw:
        fail(
            "npc-markup-escaped",
            f"npc {id_}: an anchor was escaped into visible text — a "
            "cell prints markup the player cannot click",
        )

    # The owner ruling removed Wowhead citations outright — npc pages too.
    if "wowhead.com" in page.raw:
        fail(
            "npc-no-wowhead",
            f"npc {id_}: a wowhead.com reference renders — the owner "
            "ruling removed the citations outright",
        )

    # The receipt verb must name the row's own tier: overlay rows read
    # the server, vendor rows read the EG snapshot. A client/game-files
    # receipt on either is the exact lie the gate exists to catch.
    for m in re.finditer(r'<p class="receipt"([^>]*)>', page.raw):
        attrs = m.group(1)
        claim = re.search(r'data-claim="([^"]*)"', attrs)
        if not claim:
            continue
        claim = claim.group(1)
        lie = ('data-verb="The-game-files-say"' in attrs
               or 'data-tier="client"' in attrs)
        if "vendor_item_" in claim and lie:
            fail(
                "npc-vendor-receipt",
                f"npc {id_}: vendor receipt reads the client build; "
                "EG snapshot rows must read the snapshot",
            )
        if ("drop_item_" in claim or "spawn_" in claim) and lie:
            fail(
                "npc-overlay-receipt",
                f"npc {id_}: overlay receipt reads the client build; "
                "polestar rows must read the server",
            )

    # B6: the page names the model's own stamps in visible text.
    joined = " ".join(page.texts)
    if expected["built_at"] not in joined or expected["build"] not in joined:
        fail(
            "npc-visible-source",
            f"npc {id_}: page text must name the model's built_at and KB build",
        )



def check_npc_pages(dist: Path, expected: dict, fixture_traps: bool = True):
    """The NPC slice's rules (`CAPABILITIES.md` row 4).

    Every value-carrying cell on a `/npc/<id>/` page names its tier and
    its stamp shape — server (the hash-verified polestar overlay) or
    snapshot (the reduced EG Link vendor cache, three pins); every
    absence is a sentence that names its subject; no host paths, no
    clock, no Wowhead citation. The page set is the model's named roster
    rows, never a literal.
    """
    npc_dir = dist / "npc"
    ids = sorted(int(p.name) for p in npc_dir.iterdir())
    if ids != expected["npc_ids"]:
        fail(
            "npc-page-count",
            f"rendered npc pages {ids}, the model names "
            f"{expected['npc_ids']} (every roster row, including nameless)",
        )
    check_relation_tables("npc", ids, npc_dir, expected)

    run_pages(_npc_page, ids, expected, npc_dir)


def check_npc_render_warm(model: Path, expected: dict, root: Path):
    """The wiring half of the npc model block (t_24fd549c).

    The cold tree cannot see WHICH id the page passed to the component: with
    no bake, the page's own id and a constant that matches nothing are the
    same sentence. So this rule bakes one roster id into a throwaway cache,
    renders the same model a second time, and demands:

    - that id's page carries the warm figure, with src exactly
      `/renders/npc/<that id>.png` and an alt naming the entity the page's
      own `<h1>` names (the component takes the page's title, escaped);
    - every other npc page still carries the absence sentence — one bake must
      not paint a render onto pages the client records no model for.

    A page that keyed the block on the item kind, on a literal, or on the
    first id it saw dies here. The probe id is the model's own first roster
    id, never a literal.
    """
    ids = expected["npc_ids"]
    if not ids:
        return
    probe = ids[0]
    cache = root / "warm-renders"
    (cache / "npc").mkdir(parents=True, exist_ok=True)
    (cache / "npc" / f"{probe}.png").write_bytes(WARM_PNG)
    out = root / "warm-dist"
    render(model, out, env={"NOTTHOTT_RENDERS": str(cache)})

    raw = (out / "npc" / str(probe) / "index.html").read_text()
    figure = NPC_RENDER_FIGURE_RE.search(raw)
    if not figure:
        fail(
            "npc-render",
            f"warm probe npc {probe}: a baked render exists, but the page "
            "carries no figure — the page never consulted the component's "
            "cache",
        )
    src, alt = figure.groups()
    if src != f"/renders/npc/{probe}.png":
        fail(
            "npc-render",
            f"warm probe npc {probe}: the figure's src is {src!r}, not "
            f"/renders/npc/{probe}.png — the block is not keyed on this "
            "page's roster id",
        )
    heading = re.search(r"<h1[^>]*>(.*?)</h1>", raw, re.S)
    if heading is None:
        fail(
            "npc-render",
            f"warm probe npc {probe}: the page carries no <h1> to name the "
            "image after",
        )
    title = html.unescape(re.sub(r"<[^>]+>", "", heading.group(1)))
    if html.unescape(alt) != f"{title} model":
        fail(
            "npc-render",
            f"warm probe npc {probe}: the figure's alt is {alt!r}; the page "
            f"names itself {title!r} — the image must name that entity",
        )
    cold = NPC_RENDER_NONE_RE.search(raw)
    if cold:
        fail(
            "npc-render",
            f"warm probe npc {probe}: the page carries both a figure and "
            "the absence sentence",
        )
    for id_ in ids:
        if id_ == probe:
            continue
        other = (out / "npc" / str(id_) / "index.html").read_text()
        if NPC_RENDER_FIGURE_RE.search(other):
            fail(
                "npc-render",
                f"warm probe npc {probe}: npc {id_} has no bake, yet its "
                "page drew a figure",
            )
        absence = NPC_RENDER_NONE_RE.search(other)
        if not absence or absence.group(1).strip() != NPC_RENDER_ABSENCE:
            fail(
                "npc-render",
                f"warm probe npc {probe}: npc {id_} has no bake and its "
                "page does not state the component's absence",
            )


def check_goldens(dist: Path):
    """B4: byte-identical to the committed goldens, zero normalization.

    The committed baseline is the fixture build (see the item gate's
    docstring and docs/decisions/2026-12-15-item-gate-fixture-baseline-and-real-gate.md);
    the real corpus is gated in supplied mode against the model, not here.
    model.json is the baseline's build manifest, not a rendered page, and the
    binary about portrait is excluded from the text diff because the about
    gate grades it and checks the built copy byte-identical.
    """
    result = subprocess.run(
        ["diff", "-r", "--exclude=model.json",
                 "--exclude=assets",
                 str(GOLDEN), str(dist)],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        fail("goldens", f"fresh render differs from committed goldens:\n{result.stdout[:500]}{result.stderr[:500]}")


SUGGEST_KIND_ORDER = ("item", "quest", "npc", "spell", "zone")
SUGGEST_INLINE_TOP = 64
# Probe terms for the ranking rule: "item" spans five lengths in one kind
# (the length tier), "salt" hits two rows with the same name in two kinds
# (the kind tier), "filler" hits 70 same-length rows in one kind (the id
# tier), "868" is the digits-are-an-id exemption.
RANK_PROBES = ("item", "salt", "filler", "868")

# The zone name-match evidence (t_15c87f1a): a fixed corpus shaped like the
# real index where "arathi" is a zone name-match — two /zone/ rows whose
# names START with the query — plus enough item/quest/spell/npc substring
# mentions to bury them (the 63-hit shape the owner measured live). The
# shipped nttFind must rank a zone into the top handful for this probe, and
# a ranking that buries zone name-matches below ZONE_RANK_HANDFUL substring
# mentions must die by name. The fixture build's corpus has no "arathi" row,
# so this check carries its own shaped corpus instead of reading `full`.
ZONE_RANK_PROBE = "arathi"
ZONE_RANK_HANDFUL = 8
ZONE_RANK_CORPUS = [
    {"kind": "item", "id": 215427, "name": "Arathi Echo", "url": "/item/215427/"},
    {"kind": "zone", "id": 3358, "name": "Arathi Basin", "url": "/zone/3358/"},
    {"kind": "zone", "id": 45, "name": "Arathi Highlands", "url": "/zone/45/"},
    {"kind": "npc", "id": 15045, "name": "Arathi Farmer", "url": "/npc/15045/"},
    {"kind": "item", "id": 270080, "name": "Arathi Armbands", "url": "/item/270080/"},
    {"kind": "item", "id": 13149, "name": "Eldarathian Tome of Summoning", "url": "/item/13149/"},
    {"kind": "spell", "id": 24181, "name": "Horde Arathi Basin", "url": "/spell/24181/"},
    {"kind": "spell", "id": 24182, "name": "Alliance Arathi Basin", "url": "/spell/24182/"},
    {"kind": "quest", "id": 8374, "name": "Claiming Arathi Basin", "url": "/quest/8374/"},
    {"kind": "quest", "id": 8370, "name": "Conquering Arathi Basin", "url": "/quest/8370/"},
    {"kind": "quest", "id": 8565, "name": "Past Victories in Arathi", "url": "/quest/8565/"},
    {"kind": "spell", "id": 24017, "name": "Create Arathi Resource Crate", "url": "/spell/24017/"},
    {"kind": "quest", "id": 8105, "name": "The Battle for Arathi Basin!", "url": "/quest/8105/"},
]


def check_zone_pages(dist: Path, expected: dict):
    """The zone surface's rules (`t_1c9aa4bc`).

    Every named AreaTable row the read model copied gets `/zone/<id>/`; each
    page carries the core fields (name, type, content level, map image), every
    value-carrying cell names its tier and stamp, and no host path leaks. The
    page set is the model's own rows, never a literal.
    """
    zone_dir = dist / "zone"
    ids = sorted(int(p.name) for p in zone_dir.iterdir())
    if ids != expected["zone_ids"]:
        fail(
            "zone-page-count",
            f"rendered zone pages {ids}, the model names {expected['zone_ids']} "
            "(every named area row)",
        )
    for id_ in ids:
        page = Page(zone_dir / str(id_) / "index.html")
        fields = {attrs.get("data-field") for attrs in page.attrs}
        # The machine field names are the contract the precedence matrix
        # covers (`zone.name`, `zone.type`, ...); a display label alone is
        # not one. A zone page missing any of these is missing a core fact.
        for core in ("zone_name", "zone_type", "zone_level_range", "zone_map_image"):
            if core not in fields:
                fail("zone-core-fields", f"zone {id_}: no {core} row")
        for attrs in page.attrs:
            if "data-value" in attrs:
                for required in ("data-source", "data-built-at", "data-tier"):
                    if required not in attrs:
                        fail(
                            "zone-provenance-completeness",
                            f"zone {id_}: data-value without {required} "
                            f"({attrs.get('data-field')})",
                        )
        if "/home/" in page.raw:
            fail("no-host-paths", f"zone {id_}: a host path leaked into the page")
        # Markup escaped into visible text is the exact shipped bug
        # (t_26ad391c D1): the Parent area cell joined an anchor into the
        # value and escaped it again, so 1,191 pages printed
        # `&lt;a href="/zone/…"&gt;Name&lt;/a&gt; (area N)` to the player.
        # Rendered cell text carries no escaped markup: the parser hands a
        # text node its characters back, so an escaped anchor reads as
        # `<a href=…` there, and a doubly-escaped one keeps `&lt;`.
        for text in page.texts:
            if "&lt;" in text or "<a href=" in text:
                fail(
                    "zone-markup-escaped",
                    f"zone {id_}: an anchor was escaped into visible text — "
                    "a cell prints markup the player cannot click",
                )
        if "&lt;a href=" in page.raw:
            fail(
                "zone-markup-escaped",
                f"zone {id_}: a cell body carries an escaped anchor — the "
                "parent link must be HTML, never text",
            )

        # The zone's quest table (t_267078f7): the identity row's
        # count and the table rows come from one query, so a disagreement is
        # the bug — not a rendering quirk. Every row links to a quest page
        # this same render produced; a link with no page is a dead click.
        claimed = next(
            (int(attrs["data-value"]) for attrs in page.attrs
             if attrs.get("data-field") == "zone_quests"
             and "data-value" in attrs),
            None,
        )
        if claimed is None:
            fail("zone-quests-table", f"zone {id_}: no zone_quests count row")
        rows = [attrs for attrs in page.attrs
                if attrs.get("data-field") == "zone_quest_name"]
        if len(rows) != claimed:
            fail(
                "zone-quests-table",
                f"zone {id_}: the identity row claims {claimed} quests, the "
                f"Quests table lists {len(rows)}",
            )
        if claimed == 0:
            if 'data-absent="1">no quest in this build' not in page.raw:
                fail(
                    "zone-quests-table",
                    f"zone {id_}: zero quests and no named-absence sentence",
                )
        for quest_id in re.findall(r'href="/quest/(\d+)/"', page.raw):
            if not (dist / "quest" / quest_id / "index.html").is_file():
                fail(
                    "zone-quest-links",
                    f"zone {id_}: quest link /quest/{quest_id}/ has no page "
                    "in this render",
                )

        # The zone's quest table (t_267078f7): the identity row's
        # count and the table rows come from one query, so a disagreement is
        # the bug — not a rendering quirk. Every row links to a quest page
        # this same render produced; a link with no page is a dead click.
        claimed = next(
            (int(attrs["data-value"]) for attrs in page.attrs
             if attrs.get("data-field") == "zone_quests"
             and "data-value" in attrs),
            None,
        )
        if claimed is None:
            fail("zone-quests-table", f"zone {id_}: no zone_quests count row")
        rows = [attrs for attrs in page.attrs
                if attrs.get("data-field") == "zone_quest_name"]
        if len(rows) != claimed:
            fail(
                "zone-quests-table",
                f"zone {id_}: the identity row claims {claimed} quests, the "
                f"Quests table lists {len(rows)}",
            )
        if claimed == 0:
            if 'data-absent="1">no quest in this build' not in page.raw:
                fail(
                    "zone-quests-table",
                    f"zone {id_}: zero quests and no named-absence sentence",
                )
        for quest_id in re.findall(r'href="/quest/(\d+)/"', page.raw):
            if not (dist / "quest" / quest_id / "index.html").is_file():
                fail(
                    "zone-quest-links",
                    f"zone {id_}: quest link /quest/{quest_id}/ has no page "
                    "in this render",
                )

        # The disambiguated heading (`t_26ca7b7a` D2): a duplicated AreaTable
        # name must carry its qualifier where the visitor reads it. The label
        # is derived from the model above, never read out of the render.
        heading = re.search(r'<h1 data-entity-id="(\d+)">([^<]*)</h1>', page.raw)
        want_label = expected.get("zone_labels", {}).get(str(id_))
        if want_label is None:
            fail("zone-heading", f"zone {id_}: the model names no label for this row")
        if heading is None:
            fail("zone-heading", f"zone {id_}: no h1 heading")
        got_label = html.unescape(heading.group(2))
        if int(heading.group(1)) != id_ or got_label != want_label:
            fail(
                "zone-heading",
                f"zone {id_}: heading {got_label!r} is not the model-derived "
                f"label {want_label!r}",
            )

        # A page with no quests is a stub, and must say so (`t_26ca7b7a` D2);
        # a page carrying quests must not claim to be one.
        has_stub = 'data-field="zone_stub"' in page.raw
        if claimed == 0 and not has_stub:
            fail(
                "zone-stub-label",
                f"zone {id_}: no quest in this corpus resolves to the area and "
                "the page is not labelled a stub",
            )
        if claimed > 0 and has_stub:
            fail(
                "zone-stub-label",
                f"zone {id_}: carries {claimed} quests yet labels itself a stub",
            )

    # The zone search kind greets the visitor by name (`t_26ca7b7a` D2): two
    # identical rows are a coin flip between a real page and a stub, and a raw
    # AreaTable placeholder is not a place name at all.
    index = json.loads((dist / "search.json").read_text())
    seen: dict = {}
    for entry in (e for e in index if e["kind"] == "zone"):
        key = entry["name"].casefold()
        if "***" in key or "unused" in key:
            fail(
                "zone-placeholder-name",
                f"zone {entry['id']} carries the AreaTable placeholder "
                f"{entry['name']!r} in the index",
            )
        if key in seen:
            fail(
                "zone-name-collision",
                f"zones {seen[key]} and {entry['id']} both render as "
                f"{entry['name']!r} — an identical zone row is a coin flip "
                "between a real page and a stub",
            )
        seen[key] = entry["id"]


def check_zone_quest_bidirectional(dist: Path):
    """D6: a quest a zone page lists must link back to that zone page.

    Zone -> quest and quest -> zone read the same `place_area_id` column, so
    a one-way trip is the renderer dropping the Zone link (the shipped bug on
    all 6,090 quest pages), not a rendering quirk. Dead quest links are
    `zone-quest-links`' job; this rule only judges pages that exist.
    """
    zone_dir = dist / "zone"
    if not zone_dir.is_dir():
        return
    for zone_path in sorted(zone_dir.iterdir()):
        zone_id = zone_path.name
        zone_page = zone_path / "index.html"
        if not zone_page.is_file():
            continue
        raw = zone_page.read_text(encoding="utf-8")
        for quest_id in set(re.findall(r'href="/quest/(\d+)/"', raw)):
            quest_page = dist / "quest" / quest_id / "index.html"
            if not quest_page.is_file():
                continue
            quest_raw = quest_page.read_text(encoding="utf-8")
            if f'href="/zone/{zone_id}/"' not in quest_raw:
                fail(
                    "zone-quest-bidirectional",
                    f"zone {zone_id}: quest {quest_id} is listed here but "
                    f"/quest/{quest_id}/ carries no link back to "
                    f"/zone/{zone_id}/ — the zone pages are a one-way trip",
                )


def check_search_index(dist: Path, expected: dict):
    """The suggest index is the linkable kinds' FTS-joined suggest set,
    exactly (B9/B12, grown by the search capability): per kind, the
    (id, name) pairs the model's own rowid join names, ascending; kinds
    grouped in the fixed order; and every entry carries a RESOLVABLE
    url — the kind's page exists in this render and the url names it.
    No stranded click — an entry the index cannot link is a stranded
    click, and a link to a page that does not exist is the same defect
    by another name. The NAME is compared, not just the id: the discovery seat's live
    proof swapped the quest/npc source tables and every id and row
    count stayed honest while the page lied about what the visitor
    reads."""
    import json

    index = json.loads((dist / "search.json").read_text())
    for kind in SUGGEST_KIND_ORDER:
        if kind not in expected["suggest"]:
            continue
        got = [[e["id"], e["name"]] for e in index if e["kind"] == kind]
        want = expected["suggest"][kind]
        if got != want:
            detail = next(
                (f"row {n}: rendered {g}, the model names {w}"
                 for n, (g, w) in enumerate(zip(got, want)) if g != w),
                f"rendered {len(got)} rows, the model names {len(want)}",
            )
            fail(
                "search-suggest",
                f"search.json {kind} (id, name) rows are not the model's "
                f"FTS-joined set: {detail}",
            )
    kinds = [e["kind"] for e in index]
    if kinds != sorted(kinds, key=SUGGEST_KIND_ORDER.index):
        fail("search-suggest", f"kind order {kinds[0]}… is not the fixed "
             f"{' < '.join(SUGGEST_KIND_ORDER)} order")
    for e in index:
        if e["kind"] not in expected["suggest"]:
            fail(
                "search-suggest",
                f"{e['kind']} {e['id']} rides the index but this render "
                f"emits no {e['kind']} pages — an entry without a page "
                f"surface is a stranded click",
            )
        want_url = f"/{e['kind']}/{e['id']}/"
        if e["url"] != want_url:
            fail(
                "search-suggest",
                f"{e['kind']} {e['id']} carries url {e['url']!r}, the "
                f"render names {want_url!r} — a null or wrong url is a "
                f"stranded click",
            )
        if not (dist / e["url"].lstrip("/") / "index.html").is_file():
            fail(
                "search-suggest",
                f"{e['kind']} {e['id']} links {e['url']!r} — no such page "
                f"exists in the render",
            )


def match_tier(name: str, q: str) -> int:
    """Where the query sits in a name — the ranking's first tier, mirrored
    from the shipped core's nttMatchTier and derived independently here, so
    a regressed JS tier dies by name (t_15c87f1a). 0 exact, 1 prefix,
    2 substring mention, 3 no name hit (an id-only match)."""
    n = name.lower()
    if n == q:
        return 0
    if n.startswith(q):
        return 1
    if q in n:
        return 2
    return 3


def expected_rank(entries: list, term: str) -> list:
    """The documented ranking, derived independently of the page's JS:
    a name-match tier (exact, then prefix, then a substring mention, then
    an id-only hit — t_15c87f1a), then name length, then the fixed kind
    order, then id. Matching is CASE-INSENSITIVE (a capitalized query finds
    the same rows as its lowercase form, t_166da9cd), and an all-digits
    term is an id."""
    t = term.lower()
    hits = [
        e for e in entries
        if (term.isdigit() and str(e["id"]) == term)
        or t in e["name"].lower()
    ]
    hits.sort(key=lambda e: (match_tier(e["name"], t),
                             len(e["name"]),
                             SUGGEST_KIND_ORDER.index(e["kind"]),
                             e["id"]))
    return [[e["kind"], e["id"]] for e in hits]


NODE_HARNESS = """
const payload = JSON.parse(require('fs').readFileSync(process.argv[2], 'utf8'));
function stub() {
  return {addEventListener: function () {}, hidden: false, value: '',
          innerHTML: '', textContent: '', style: {}};
}
globalThis.document = {getElementById: stub};
globalThis.window = {location: {search: ''}};
globalThis.fetch = function () { return new Promise(function () {}); };
const out = [];
for (const src of payload.pages) {
  (function () {
    const FULL = payload.full, PROBES = payload.probes;
    eval(src);
    out.push(PROBES.map(function (t) {
      return nttFind(FULL, t).map(function (e) { return [e.kind, e.id]; });
    }));
  })();
}
console.log(JSON.stringify(out));
"""
ZERO_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
function run(mode, probe) {
  return new Promise(function (resolve) {
    const els = {};
    function el() {
      return {addEventListener: function () {}, setAttribute: function () {},
              removeAttribute: function () {}, appendChild: function () {},
              hidden: true, value: '', innerHTML: '', textContent: '',
              style: {}, children: [],
              querySelector: function () { return null; },
              querySelectorAll: function () { return []; }};
    }
    globalThis.document = {getElementById: function (id) {
      return els[id] || (els[id] = el());
    }, createElement: function () { return el(); }};
    // The page's scripts read bare globals (SearchParse, INDEX) that the
    // browser exposes as window properties; the harness must run with
    // window === globalThis, not a detached stub, or the page's own
    // globals do not exist and the shell cannot execute.
    globalThis.window = globalThis;
    globalThis.location = {search: '?q=' + encodeURIComponent(probe)};
    globalThis.URLSearchParams = function (s) {
      const m = /[?&]q=([^&]*)/.exec(s);
      return {get: function (k) { return k === 'q' && m ? decodeURIComponent(m[1]) : null; }};
    };
    globalThis.fetch = function (url) {
      const isBootstrap = /search-index[.]json/.test(url);
      if (mode === 'blocked') return Promise.reject(new Error('blocked'));
      // 'slice' delivers the bounded asset and refuses the full index:
      // the pane the old lease existed for — a subset loaded, the whole
      // not. 'ok' delivers both, in the order the page registers them.
      if (mode === 'slice' && !isBootstrap)
        return Promise.reject(new Error('no full index'));
      return Promise.resolve({ok: true, json: function () {
        return Promise.resolve(isBootstrap ? payload.bootstrap : payload.full);
      }});
    };
    (function () { eval(payload.shell); })();
    setTimeout(function () { resolve(els); }, 20);
  });
}
(async function () {
  const degraded = await run('blocked', payload.probe);
  const sliced = await run('slice', payload.probe);
  const loaded = await run('ok', payload.probe);
  const hitDegraded = await run('blocked', payload.hit);
  const hitSliced = await run('slice', payload.hit);
  const hitLoaded = await run('ok', payload.hit);
  console.log(JSON.stringify({
    degraded: degraded.results ? degraded.results.innerHTML : null,
    sliced: sliced.results ? sliced.results.innerHTML : null,
    loaded: loaded.results ? loaded.results.innerHTML : null,
    hitDegraded: hitDegraded.results ? hitDegraded.results.innerHTML : null,
    hitSliced: hitSliced.results ? hitSliced.results.innerHTML : null,
    hitLoaded: hitLoaded.results ? hitLoaded.results.innerHTML : null,
    noteHiddenLoaded: loaded['index-note'] ? loaded['index-note'].hidden : null,
  }));
})();
"""


def run_node_harness(harness_js: str, payload: dict, rule: str) -> str:
    """Run a JS harness in node with the payload passed as a FILE (argv),
    never embedded in the command line: the real corpus's index (~2 MB of
    JSON) bursts the argv ceiling (E2BIG) when the payload rides in
    `node -e`, which silently capped every behavioural check at fixture
    scale — the real corpus could never be gate-checked behaviourally."""
    with tempfile.TemporaryDirectory() as td:
        tdp = Path(td)
        (tdp / "payload.json").write_text(json.dumps(payload))
        (tdp / "harness.js").write_text(harness_js)
        try:
            proc = subprocess.run(
                ["node", str(tdp / "harness.js"), str(tdp / "payload.json")],
                capture_output=True, text=True, timeout=120)
        except FileNotFoundError:
            fail(rule,
                 "node (the JS runtime) is required to execute the shipped "
                 "search code; search honesty is behaviour and must be "
                 "run, not assumed")
    if proc.returncode != 0:
        fail(rule,
             f"the shipped search code did not run in node: "
             f"{proc.stderr.strip()[:300]}")
    return proc.stdout


def check_zone_name_match_ranking(core: str, rel: str):
    """search-ranking (zone half, t_15c87f1a): the shipped core runs in node
    over a shaped corpus where the query is a zone name-match; a zone whose
    name is an exact/prefix match must rank into the top handful, above
    substring mentions. Wowhead surfaces the zone at the top; a name-length
    or kind-order rank buries the two /zone/ rows under substring hits. A
    plant that restores that burial dies by name here — this is BEHAVIOUR
    (the executed nttFind), not a source grep or a comment."""
    out = run_node_harness(
        NODE_HARNESS,
        {"pages": [core], "probes": [ZONE_RANK_PROBE],
         "full": ZONE_RANK_CORPUS},
        "search-ranking")
    ranked = json.loads(out)[0][0]
    names = {(e["kind"], e["id"]): str(e["name"]) for e in ZONE_RANK_CORPUS}
    q = ZONE_RANK_PROBE.lower()

    def tier(ki):
        return match_tier(names[(ki[0], ki[1])], q)

    zone_idx = next((i for i, ki in enumerate(ranked)
                     if ki[0] == "zone" and tier(ki) <= 1), None)
    if zone_idx is None:
        fail("search-ranking",
             f"{rel}: query {ZONE_RANK_PROBE!r} ranks no zone whose name is "
             "an exact/prefix match — the zone cannot surface")
    assert zone_idx is not None  # fail() exits; narrowing for the type checker
    substring_above = sum(1 for ki in ranked[:zone_idx] if tier(ki) == 2)
    if zone_idx >= ZONE_RANK_HANDFUL or substring_above >= ZONE_RANK_HANDFUL:
        fail("search-ranking",
             f"{rel}: query {ZONE_RANK_PROBE!r} ranks the first zone "
             f"name-match at {zone_idx} with {substring_above} substring "
             f"mentions above it (N={ZONE_RANK_HANDFUL}) — exact/prefix "
             "name matches must outrank substring mentions for any query")


def check_search_ranking(raw: str, rel: str, full: list,
                        core_src: str | None = None):
    """D4: the ranking is behaviour, not a comment. The page's own shipped
    search code runs in node over the shipped index; the order it produces
    must equal the documented rule derived here. A score sort, an
    alphabetical sort, a dropped length tier or a swapped kind map all die
    by name — golden diff or no golden diff. So does a case-sensitive
    comparison (t_166da9cd): the harness also runs an upper-cased probe
    whose expected ranking is its lowercase form's — the shell that
    answers "Liadrin" with nothing while "liadrin" hits dies here,
    executed."""
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    core = next((s for s in scripts if "function nttRank" in s), None)
    if core is None:
        # t_dc09d6e8: the core ships as the /js/search-core.js asset the
        # page links, so execute the shipped file — a page copy would be
        # the shared block the size gate refuses anyway.
        core = core_src or ""
        if "function nttRank" not in core:
            fail("search-ranking", f"{rel} carries no search core to execute "
                  f"(inline or the /js/search-core.js asset)")
    # The zone name-match invariant runs first and over its own shaped
    # corpus (t_15c87f1a): exact/prefix name matches must lead substring
    # mentions for any query, not just the four probes below. A rank that
    # buries /zone/ rows dies here, by name, before any probe comparison.
    check_zone_name_match_ranking(core, rel)
    case_probe = next((p.upper() for p in RANK_PROBES
                       if p.upper() != p and expected_rank(full, p)), None)
    if case_probe is None:
        fail("search-ranking",
             "the index holds no name a mixed-case probe can be built "
             "from — the case rule cannot be executed against this index")
    assert case_probe is not None  # fail() exits; narrowing for the type checker
    probes = list(RANK_PROBES) + [case_probe]
    out = run_node_harness(
        NODE_HARNESS, {"pages": [core], "probes": probes,
                       "full": full},
        "search-ranking")
    for got_page in json.loads(out):
        for probe, got in zip(probes, got_page):
            want = expected_rank(full, probe)
            if got != want:
                case_note = (" — matching is case-insensitive, a "
                             "capitalized query must rank as its lowercase "
                             "form" if probe != probe.lower() else "")
                fail(
                    "search-ranking",
                    f"{rel}: query {probe!r} ranks {got[:6]} — the "
                    f"documented rule (length, then {' < '.join(SUGGEST_KIND_ORDER)}, "
                    f"then id) ranks {want[:6]}{case_note}",
                )


KIND_WORD_CORPUS = [
    # The fixed corpus for the kind-word rule (t_6b713127): small enough
    # to hold in the gate source, shaped like the real index, listed in
    # the documented rank order (name length, kind, id — the order the
    # shipped search.json carries, so the retry inherits the ranking the
    # way the page's `current` does), and built so every probe's answer
    # changes if the fallback is wrong — "Damaged Diary" shares the text
    # half of "spell dam" ("dam") but not the kind word, so a fallback
    # that returns the pool unchecked (or the pre-fix filter that
    # returns nothing) both die.
    {"kind": "spell", "id": 3, "name": "Frost Bolt", "url": "/spell/3/"},
    {"kind": "spell", "id": 4, "name": "Frost Armor", "url": "/spell/4/"},
    {"kind": "item", "id": 2, "name": "Damaged Diary", "url": "/item/2/"},
    {"kind": "quest", "id": 5, "name": "Spell Warding", "url": "/quest/5/"},
    {"kind": "item", "id": 1, "name": "Increase Spell Dam 14", "url": "/item/1/"},
    # A zone row and an npc row: the index ships five kinds, and a kind
    # word the parser does not know poisons the text half ("zone arathi"
    # matched no name before the zone arm landed).
    {"kind": "zone", "id": 45, "name": "Arathi Highlands", "url": "/zone/45/"},
    {"kind": "npc", "id": 176553, "name": "Stormwind", "url": "/npc/176553/"},
]
KIND_WORD_PROBES = (
    # The tender's three repros: a kind word inside a real indexed name
    # must not zero-state the name.
    "Increase Spell Dam 14",
    "spell dam",
    "Increase Spell Dam",
    # The idiom the fallback must NOT change: the chips answer it, so no
    # retry fires and the answer is the chip-filtered set, ranked.
    "frost spells",
    # The zone and npc arms (t_a0781ca0): the kind word narrows to its kind
    # and the text half alone finds the row — "zone arathi" was the empty
    # answer the owner saw, because "zone" stayed in the text half.
    "zone arathi",
    "zones arathi",
    "arathi highlands",
    "npc stormwind",
)

# the verifier's three-entry fixture (t_7c96db34): the fallback's id defect lives
# here, not in the corpus above — 'spell id 99' must be an honest zero,
# but the pre-fix fallback answered it with the item whose name merely
# contains "spell".
KIND_WORD_ID_CORPUS = [
    {"kind": "item", "id": 1, "name": "Increase Spell Dam 14",
     "url": "/item/1/"},
    {"kind": "spell", "id": 2, "name": "Fireball", "url": "/spell/2/"},
    {"kind": "spell", "id": 3, "name": "Frost Bolt", "url": "/spell/3/"},
]
KIND_WORD_ID_PROBES = (
    # The lie the verifier caught: an id the index does not hold must return
    # EMPTY, not the name that happens to carry the kind word.
    "spell id 99",
    # The control: an id the index DOES hold answers through the chips,
    # untouched by the fallback.
    "spell id 2",
)

KIND_WORD_HARNESS = """
const payload = JSON.parse(require('fs').readFileSync(process.argv[2], 'utf8'));
eval(payload.core);
eval(payload.parser);
// Exactly the shell's flow: the pool is nttFind over the parsed text
// half (whole-string substring, ranked), then the chips filter it, with
// the full index as the zero-result retry pool.
const out = payload.probes.map(function (q) {
  const parsed = SearchParse.parseQuery(q);
  const pool = parsed.text ? nttFind(payload.corpus, parsed.text)
                           : payload.corpus.slice();
  return SearchParse.filterEntries(pool, parsed.chips, '', payload.corpus)
    .map(function (e) { return [e.kind, e.id]; });
});
console.log(JSON.stringify(out));
"""


KIND_WORD_JS = {"item": "item", "items": "item", "spell": "spell",
                "spells": "spell", "quest": "quest", "quests": "quest",
                "npc": "npc", "npcs": "npc", "zone": "zone", "zones": "zone"}
KIND_WORD_STOP = re.compile(r"^(?:show me|show me the|find|search for|i want|give me)\s+", re.I)
KIND_WORD_RE = re.compile(r"\b(item|items|spell|spells|quest|quests|npc|npcs|zone|zones)\b", re.I)


def expected_kind_words(corpus: list, probes: tuple) -> list:
    """The documented parse-and-filter rule, derived independently of the
    page's JS (the same relation expected_rank holds to nttRank): strip a
    stop-prefix, pull standalone kind words into kind chips, parse the
    `id N` / range forms into id chips, build the pool with nttFind's own
    semantics (the whole text half as one case-insensitive substring —
    splitting the kind word out can break the substring, which is half
    the defect), rank by the documented rule, apply the kind AND id chips
    — and on a TOTAL chip miss, retry the query as pure text over the
    full index (every word, kind words included, present in the name),
    the id chips reapplied exactly as the main filter applies them: an
    id-chip miss through the fallback is an honest zero, not a loose
    match. This is the fix t_6b713127 shipped (grown by t_7c96db34 for
    the id path); the gate pins it so a parser that zero-states a name
    — or answers an id the index does not hold — dies by name."""
    ordered = sorted(corpus, key=lambda e: (len(e["name"]),
                                            SUGGEST_KIND_ORDER.index(e["kind"]),
                                            e["id"]))
    out = []
    for probe in probes:
        raw = " ".join(probe.split()).strip()
        work = KIND_WORD_STOP.sub("", raw)
        kinds: list = []

        def grab(m):
            kinds.append(KIND_WORD_JS[m.group(0).lower()])
            return " "

        work = KIND_WORD_RE.sub(grab, work)
        # The id forms, same order and shapes as parseQuery: `id 100-200`
        # / `id 100` first, then a query that is nothing but an id/range.
        ids: list = []
        m_id = re.search(r"\bid\s+(\d+)(?:\s*(?:[-–]|to)\s*(\d+))?", work,
                         re.I)
        if m_id:
            ids.append(m_id.group(1) + ("-" + m_id.group(2)
                                        if m_id.group(2) else ""))
            work = work.replace(m_id.group(0), " ")
        else:
            whole = work.strip()
            if re.fullmatch(r"\d+\s*(?:[-–]|to)\s*\d+", whole, re.I):
                ids.append(re.sub(r"\s+", "", whole))
                work = " "
            elif re.fullmatch(r"\d+", whole):
                ids.append(whole)
                work = " "
        text = " ".join(work.split())
        tokens = [t for t in text.lower().split() if t]

        def id_ok(e) -> bool:
            if not ids:
                return True
            for v in ids:
                bits = v.split("-")
                lo, hi = int(bits[0]), int(bits[1]) if len(bits) > 1 \
                    else int(bits[0])
                if lo <= e["id"] <= hi:
                    return True
            return False

        # nttFind's semantics: the whole text half is ONE substring probe.
        if text:
            t = text.lower()
            pool = [e for e in ordered
                    if (text.isdigit() and str(e["id"]) == text)
                    or t in e["name"].lower()]
        else:
            pool = list(ordered)
        res = [e for e in pool
               if (not kinds or e["kind"] in set(kinds)) and id_ok(e)]
        if not res and kinds:
            words = set(tokens) | set(kinds)
            res = [e for e in ordered
                   if id_ok(e)
                   and all(w in e["name"].lower() for w in words)]
        out.append([[e["kind"], e["id"]] for e in res])
    return out


def lift_search_parser(raw: str, rel: str, gate: str) -> str:
    """The shipped parser, lifted from a rendered page as one script.

    The parser ships inline on the search shell (include_str!), so the
    gate executes the page's own bytes — never a reimplementation."""
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    parser_tag = next((s for s in scripts if "SearchParse" in s), None)
    if parser_tag is None:
        fail(gate, f"{rel} carries no search parser to execute")
    marker = "})(typeof window !== 'undefined' ? window : globalThis);"
    i = parser_tag.find(marker)
    if i < 0:
        fail(gate,
             f"{rel}: the parser script no longer carries the parser "
             "IIFE close — the parser cannot be lifted from the page")
    return parser_tag[:i + len(marker)]


def check_search_kind_words(raw: str, rel: str, core_src: str | None = None):
    """search-kind-words: a kind word inside a name is the accepted
    ambiguity of a name search — BEHAVIOUR, not a comment. The shipped
    parser and ranking core are lifted from the page and executed in node
    over a fixed corpus (KIND_WORD_CORPUS): the tender's repros
    ("Increase Spell Dam 14", "spell dam", "Increase Spell Dam") must
    return the item whose name carries the kind word, and "frost spells"
    must keep its chip-filtered answer. The id chips survive the fallback
    too (t_7c96db34): over the verifier's three-entry fixture, 'spell id 99' must
    return EMPTY and 'spell id 2' its chip answer. The expected rankings
    are derived
    here, independently of the JS; the comparison is byte-comparable
    JSON, so a parser change that flips one row flips the gate."""
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    core = next((s for s in scripts if "function nttRank" in s), None)
    if core is None:
        # t_dc09d6e8: the core ships as /js/search-core.js — execute the
        # shipped asset, not a page copy that no longer exists.
        core = core_src or ""
        if "function nttRank" not in core:
            fail("search-kind-words", f"{rel} carries no search core to "
                 "execute (inline or the /js/search-core.js asset)")
    parser = lift_search_parser(raw, rel, "search-kind-words")
    want = expected_kind_words(KIND_WORD_CORPUS, KIND_WORD_PROBES)
    got = json.loads(run_node_harness(
        KIND_WORD_HARNESS,
        {"core": core, "parser": parser, "corpus": KIND_WORD_CORPUS,
         "probes": list(KIND_WORD_PROBES)},
        "search-kind-words"))
    for probe, g, w in zip(KIND_WORD_PROBES, got, want):
        if g != w:
            fail("search-kind-words",
                 f"{rel}: query {probe!r} returns {g} — the documented "
                 f"rule (kind chips, retried as pure text on a total "
                 f"chip miss, ranked by the named rule) returns {w}")
    # The id path through the fallback (t_7c96db34): over the verifier's
    # three-entry fixture, 'spell id 99' must return EMPTY — the pre-fix
    # retry answered it with the item whose name merely contains
    # 'spell' — and the control 'spell id 2' must keep its chip answer.
    want_ids = expected_kind_words(KIND_WORD_ID_CORPUS, KIND_WORD_ID_PROBES)
    got_ids = json.loads(run_node_harness(
        KIND_WORD_HARNESS,
        {"core": core, "parser": parser, "corpus": KIND_WORD_ID_CORPUS,
         "probes": list(KIND_WORD_ID_PROBES)},
        "search-kind-words-id-chips"))
    for probe, g, w in zip(KIND_WORD_ID_PROBES, got_ids, want_ids):
        if g != w:
            fail("search-kind-words-id-chips",
                 f"{rel}: query {probe!r} returns {g} — the documented "
                 f"rule (id chips reapplied through the zero-result "
                 f"fallback: an id miss is an honest zero) returns {w}")


INLINE_INDEX_DATA_RE = re.compile(r"var\s+INDEX\s*=\s*\{\"total\"\s*:")


def check_search_index_asset(dist: Path, full: list) -> str:
    """The bounded first-paint slice the pages fetch, and the hash their
    URLs pin. The renderer writes the asset once; the pages must carry
    none of the index inline — the shared `var INDEX` block was the >4 KB
    span the size gate leased (t_9176b0b0, lease closed)."""
    asset = dist / "js" / "search-index.json"
    if not asset.is_file():
        fail("search-inline",
             "/js/search-index.json is missing — the pages fetch the "
             "bounded slice as an asset, so a render without it is a "
             "search page wearing a 200")
    boot = json.loads(asset.read_text())
    want_top = min(SUGGEST_INLINE_TOP, len(full))
    if boot.get("total") != len(full):
        fail("search-inline",
             f"/js/search-index.json claims total {boot.get('total')!r}, "
             f"the shipped index holds {len(full)} — a lying total makes "
             "the degradation note lie")
    if boot.get("top") != full[:want_top]:
        fail("search-inline",
             f"/js/search-index.json carries {len(boot.get('top', []))} rows, "
             f"the bounded top is {want_top} of {len(full)} — the asset is "
             "not the bounded prefix the pages promise")
    return hashlib.sha256(asset.read_bytes()).hexdigest()[:16]


PENDING_HARNESS = """
// The pending window (t_cee8e178): /search.json is in flight, not failed.
// Each scenario runs the real page scripts in a fresh vm context with the
// bootstrap immediate and the full delayed 1500ms, samples the note at
// 300ms (no user input on the landing; the shell's query is in the URL),
// and again 200ms after the full settles. Four scenarios, concurrent.
const fs = require('fs');
const vm = require('vm');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const FULL_DELAY = payload.delayMs || 1500;
const CHECK_AT = payload.checkAtMs || 300;

function scenario(scripts, mode, query) {
  return new Promise(function (resolve) {
    const els = {};
    function el() {
      return {
        listeners: {}, hidden: true, value: '', innerHTML: '', textContent: '',
        style: {},
        addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); },
        dispatch(ev, arg) { (this.listeners[ev] || []).forEach(f => f(arg)); },
        appendChild() {}, setAttribute() {}, removeAttribute() {},
        querySelector() { return null; }, querySelectorAll() { return []; },
        children: [],
      };
    }
    const sandbox = {
      console: console,
      setTimeout: setTimeout,
      clearTimeout: clearTimeout,
      Promise: Promise,
      URLSearchParams: function (s) {
        const m = /[?&]q=([^&]*)/.exec(s);
        return { get: function (k) {
          return k === 'q' && m ? decodeURIComponent(m[1]) : null;
        } };
      },
      location: { search: '?q=' + encodeURIComponent(query) },
      document: {
        getElementById: function (id) { return els[id] || (els[id] = el()); },
        createElement: function () { return el(); },
      },
      fetch: function (url) {
        const isBootstrap = /search-index[.]json/.test(url);
        if (mode === 'blocked') return Promise.reject(new Error('blocked'));
        if (!isBootstrap) {
          // The full asset: still in flight at 300ms, settled at 1500ms.
          return new Promise(function (resolve, reject) {
            setTimeout(function () {
              if (mode === 'full-fail') reject(new Error('no full index'));
              else resolve({ ok: true, json: function () {
                return Promise.resolve(payload.full);
              } });
            }, FULL_DELAY);
          });
        }
        return Promise.resolve({ ok: true, json: function () {
          return Promise.resolve(payload.bootstrap);
        } });
      },
    };
    sandbox.window = sandbox;
    vm.createContext(sandbox);
    vm.runInContext(scripts, sandbox, { filename: 'page.js' });
    setTimeout(function () {
      const bar = els['omnibar'] || els['q'];
      if (bar) { bar.value = query; bar.dispatch('input', {}); }
      const note = function () {
        const n = els['index-note'];
        return n ? { hidden: n.hidden, text: n.textContent } : null;
      };
      const early = note();
      const earlyResults = els['results'] ? els['results'].innerHTML : null;
      setTimeout(function () {
        resolve({ early: early, earlyResults: earlyResults, later: note() });
      }, FULL_DELAY + 200);
    }, CHECK_AT);
  });
}

(async function () {
  const out = { landing: {}, shell: {} };
  const jobs = [];
  for (const page of ["landing", "shell"]) {
    const scripts = page === "landing"
      ? payload.landingScripts : payload.shellScripts;
    for (const mode of ["full-ok", "full-fail"]) {
      jobs.push(scenario(scripts, mode, payload.query).then(function (r) {
        out[page][mode] = r;
      }));
    }
  }
  await Promise.all(jobs);
  console.log(JSON.stringify(out));
})();
"""


def check_search_pending(dist: Path, full: list, bootstrap: dict):
    """The pending window is not the failure state (t_cee8e178).

    With /search.json delayed 1.5s and no user input on the landing, at
    300ms the bootstrap has landed and the full is still in flight. Neither
    page may paint the slice-only 'did not load' note then; after the full
    lands the note is hidden; when the full rejects, the slice-only note
    appears. The search shell's zero state must say 'still loading' while
    the full is pending, never 'did not load' — the same lie in a result
    sentence. The existing harnesses resolve both assets instantly, so
    they never sample this window.
    """
    landing = (dist / "index.html").read_text()
    shell = (dist / "search" / "index.html").read_text()
    # t_dc09d6e8: the core ships as /js/search-core.js, ahead of each
    # page's inline app script. Prepend it in the same scope the browser
    # gives the classic-script chain, so the harness runs the page the
    # visitor gets.
    core = (dist / "js" / "search-core.js").read_text()
    landing_scripts = core + "\n" + "\n".join(
        re.findall(r"<script>(.*?)</script>", landing, re.DOTALL))
    shell_scripts = core + "\n" + "\n".join(
        re.findall(r"<script>(.*?)</script>", shell, re.DOTALL))
    want_top = min(SUGGEST_INLINE_TOP, len(full))
    # A full row outside the bounded slice, absent from the slice, to probe
    # the shell's zero state while the full is still in flight. The query
    # must stay a plain text query: a standalone kind word would become a
    # chip and skip the zero state, hiding the sentence the check reads.
    slice_text = " ".join(e["name"].lower() for e in full[:want_top])
    kind_word = re.compile(
        r"\b(?:item|items|spell|spells|quest|quests|npc|npcs)\b", re.I)
    outside = next(
        (e for e in full[want_top:]
         if len(e["name"]) >= 3
         and e["name"].lower() not in slice_text
         and not kind_word.search(e["name"])
         and not e["name"].strip().isdigit()),
        None)
    if outside is None:
        fail("search-pending-banner",
             "the index holds no row outside the bounded slice that is "
             "absent from the slice — the pending zero-state probe cannot "
             "be built")
    base = {
        "bootstrap": bootstrap,
        "full": full,
        "landingScripts": landing_scripts,
        "shellScripts": shell_scripts,
        "query": outside["name"],
        "delayMs": PENDING_DELAY_MS,
        "checkAtMs": PENDING_CHECK_AT_MS,
    }
    pages = (("landing", "index.html"), ("shell", "search/index.html"))

    def early_banner(page_out, label):
        early = page_out["early"]
        if (early is not None and not early["hidden"]
                and "did not load" in early["text"]):
            fail("search-pending-banner",
                 f"{label} shows the slice-only 'did not load' note 300ms "
                 f"after load while /search.json is still in flight "
                 f"(delayed {PENDING_DELAY_MS}ms): {early['text']!r} — a "
                 f"full asset that has not failed is not a failure")

    def later_note(page_out, label, want_slice_only):
        later = page_out["later"]
        if want_slice_only:
            if (later is None or later["hidden"]
                    or "showing the first" not in later["text"]):
                fail("search-pending-banner",
                     f"{label} does not show the slice-only note after the "
                     f"full index rejected: "
                     f"{None if later is None else later['text']!r}")
        else:
            if later is not None and not later["hidden"]:
                fail("search-pending-banner",
                     f"{label} still shows the note after the full index "
                     f"loaded: {later['text']!r}")

    # Full success and full rejection in one harness run: no banner while
    # pending, hidden after the full lands, slice-only after it rejects.
    out = json.loads(run_node_harness(
        PENDING_HARNESS, base, "search-pending-banner"))
    for page, label in pages:
        early_banner(out[page]["full-ok"], label)
        later_note(out[page]["full-ok"], label, want_slice_only=False)
        early_banner(out[page]["full-fail"], label)
        later_note(out[page]["full-fail"], label, want_slice_only=True)

    # The shell's zero state while pending: "still loading", never
    # "did not load" (the same false claim in a result sentence).
    early_results = out["shell"]["full-ok"]["earlyResults"] or ""
    if "did not load" in early_results:
        fail("search-pending-zero",
             "search/index.html's zero state says the full index 'did not "
             f"load' while it is still in flight: {early_results!r}")
    if "still loading" not in early_results:
        fail("search-pending-zero",
             "search/index.html's zero state while the full is in flight "
             f"does not say 'still loading': {early_results!r}")


LANDING_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const els = {};
function el(id) {
  return els[id] || (els[id] = {
    listeners: {}, hidden: true, value: '', innerHTML: '', textContent: '', style: {},
    addEventListener(ev, fn) { (this.listeners[ev] = this.listeners[ev] || []).push(fn); },
    dispatch(ev, arg) { (this.listeners[ev] || []).forEach(f => f(arg)); },
  });
}
global.document = { getElementById: el, createElement: () => el() };
global.window = globalThis;
global.fetch = (url) => {
  const isBootstrap = /search-index[.]json/.test(url);
  if (payload.mode === 'blocked') return Promise.reject(new Error('blocked'));
  // 'slice' delivers the bounded asset and refuses the full index: the
  // pane the landing's first paint exists for.
  if (payload.mode === 'slice' && !isBootstrap)
    return Promise.reject(new Error('no full index'));
  return Promise.resolve({ ok: true, json: () =>
    Promise.resolve(isBootstrap ? payload.bootstrap : payload.full) });
};
payload.scripts.forEach((s) => eval(s));
setTimeout(() => {
  const bar = els['omnibar'];
  bar.value = payload.query;
  bar.dispatch('input', {});
  setTimeout(() => {
    console.log(JSON.stringify({
      links: Array.from(els['suggest'].innerHTML.matchAll(/href="([^"]+)"/g))
        .map((m) => m[1]),
      noteHidden: els['index-note'].hidden,
      note: els['index-note'].textContent,
    }));
  }, 30);
}, 30);
"""


def check_landing_index(dist: Path, full: list, bootstrap: dict):
    """The landing's fetch shim, behaviourally: the bounded slice answers
    immediately, the full index upgrades it (a name outside the slice must
    answer once the full asset lands), the slice-only pane names what it
    is missing, and a pane with neither index says so instead of searching
    an empty index. The landing is the other consumer of the asset; a
    rule that only checks the search page would let the landing regress
    silently."""
    raw = (dist / "index.html").read_text()
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    # t_dc09d6e8: the core ships as /js/search-core.js ahead of the page's
    # inline app script. Run both in one scope, in that order — the
    # browser's classic-script chain — so the page's own IIFE sees the
    # core's functions the way a browser gives them.
    core = (dist / "js" / "search-core.js").read_text()
    scripts = [core + "".join(scripts)]
    want_top = min(SUGGEST_INLINE_TOP, len(full))
    inside = full[0]
    outside = full[want_top] if len(full) > want_top else None
    base = {"scripts": scripts, "bootstrap": bootstrap, "full": full}

    def run(mode, query):
        return json.loads(run_node_harness(
            LANDING_HARNESS, dict(base, mode=mode, query=query), "search-landing"))

    if outside is not None:
        ok = run("ok", outside["name"])
        if outside["url"] not in ok["links"]:
            fail("search-landing",
                 f"the landing does not find {outside['name']!r} after the "
                 "full index loaded — a name outside the first "
                 f"{want_top} must answer once the full asset lands, or "
                 "the upgrade is a no-op wearing a loaded flag")
        if not ok["noteHidden"]:
            fail("search-landing",
                 "the landing shows a degradation note while the full "
                 "index loaded — the pane lies about its own state")
    sliced = run("slice", inside["name"])
    if inside["url"] not in sliced["links"]:
        fail("search-landing",
             f"the landing does not find {inside['name']!r} from the "
             "bounded slice alone — first paint has no index to suggest from")
    if outside is not None:
        missed = run("slice", outside["name"])
        if outside["url"] in missed["links"]:
            fail("search-landing",
                 f"the landing answers {outside['name']!r} from the bounded "
                 "slice alone — the slice must not vouch for rows it does "
                 "not carry")
        if "showing the first" not in missed["note"]:
            fail("search-landing",
                 "the slice-only pane does not name the bounded slice in "
                 "its degradation note")
    blocked = run("blocked", inside["name"])
    if blocked["links"]:
        fail("search-landing",
             "the landing answers from an index that did not load")
    if "unavailable" not in blocked["note"]:
        fail("search-landing",
             "the fully-blocked pane does not say the index is unavailable")


# The tier slugs the shared class map uses (`site/render/src/quality.rs`), in
# client id order. The gate needs the order to name a tier in a failure
# message; every value it asserts comes from the built tree, never from this
# list.
QUALITY_TIER_SLUGS = ["poor", "common", "uncommon", "rare", "epic",
                      "legendary", "artifact", "heirloom"]

# The row builder, executed, on both surfaces: the search shell and the
# landing share one `nttRow`, and a colour that regressed on one of them
# would be invisible to a rule that read the other.
#
# The landing prints its core and its page logic in ONE script tag, so the
# extracted source runs the page's own IIFE too: the DOM stubs below are the
# minimum that IIFE touches (`getElementById(...).addEventListener`, `fetch`,
# `window.location.search`), and `window === globalThis` so the page's own
# globals are readable the way the browser exposes them.
QUALITY_ROW_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
function el() {
  return {addEventListener: function () {}, setAttribute: function () {},
          removeAttribute: function () {}, appendChild: function () {},
          hidden: true, value: '', innerHTML: '', textContent: '', style: {},
          children: [], querySelector: function () { return null; },
          querySelectorAll: function () { return []; }};
}
const els = {};
globalThis.document = {
  getElementById: function (id) { return els[id] || (els[id] = el()); },
  createElement: function () { return el(); },
  querySelector: function () { return null; },
  querySelectorAll: function () { return []; }
};
globalThis.window = globalThis;
globalThis.location = {search: ''};
globalThis.fetch = function () { return new Promise(function () {}); };
const out = [];
for (const src of payload.cores) {
  (function () {
    eval(src);
    out.push(payload.samples.map(function (s) {
      if (payload.mode === 'mark-full') return nttRow(s, s.name);
      if (payload.mode === 'mark-partial') return nttRow(s, s.name.slice(0, 3));
      return nttRow(s, '');
    }));
  })();
}
console.log(JSON.stringify(out));
"""


def quality_cores(dist: Path) -> list:
    """The shipped row builder on each surface, as source. t_dc09d6e8: the
    core ships as ONE asset (/js/search-core.js) that both pages link
    hash-pinned, so the gate executes the shipped asset per surface and
    requires the page's link to name its bytes — a page that lost the link
    is a surface with no rows."""
    core_path = dist / "js" / "search-core.js"
    if not core_path.is_file():
        fail("search-quality-row", "dist carries no /js/search-core.js — "
             "the row builder must ship as the asset both pages link")
    core_bytes = core_path.read_bytes()
    core = core_bytes.decode("utf-8")
    if "function nttRow" not in core:
        fail("search-quality-row", "/js/search-core.js carries no row builder")
    digest = hashlib.sha256(core_bytes).hexdigest()[:16]
    cores = []
    for rel in ("index.html", "search/index.html"):
        raw = (dist / rel).read_text()
        pinned = re.findall(r"/js/search-core\.js\?v=([0-9a-f]{16})", raw)
        if pinned != [digest]:
            fail("search-quality-row",
                 f"{rel} does not load the hash-pinned /js/search-core.js "
                 f"(links={pinned}, asset pin={digest}) — the surface has no "
                 "row builder")
        cores.append(core)
    return cores


def quality_samples(dist: Path, rule: str):
    """One shipped item row per tier, a quality-less row and a row carrying
    an id the table does not define. The rows come from the shipped index
    (or the one refusal the index cannot supply), never from literals, so
    every quality-check rule executes the same real shapes."""
    index = json.loads((dist / "search.json").read_text())
    samples, labels = [], []
    for qid, slug in enumerate(QUALITY_TIER_SLUGS):
        row = next((e for e in index
                    if e["kind"] == "item" and e.get("quality") == qid), None)
        if row is None:
            fail(rule,
                 f"the shipped index carries no item of tier {qid} ({slug}) — "
                 "the tier cannot be executed, so a colour regression on it "
                 "would ship unseen (the fixture names one item per tier)")
        samples.append(dict(row))
        labels.append(slug)
    absent = next((e for e in index if e.get("quality") is None), None)
    if absent is None:
        fail(rule,
             "the shipped index carries no quality-less row — the named "
             "absence cannot be executed")
    samples.append(dict(absent))
    labels.append("absent")
    # A client id outside the table's eight: the model carries none today
    # (0 rows outside 0..7), so the refusal is executed with a row the
    # index cannot supply — the branch must still exist.
    samples.append({"kind": "item", "id": 999999, "name": "Unknown Tier Row",
                    "url": "/item/999999/", "quality": 99})
    labels.append("unmapped")
    return samples, labels


def check_search_quality_rows(dist: Path):
    """t_ba4ec622: the row a visitor reads is coloured by that row's quality
    on BOTH surfaces. The shipped builder runs in node over one item per tier
    taken from the shipped index, a row with no quality at all, and a row
    carrying an id the table does not define:

      - a tier id (0..7) puts the shared class `q-<tier>` on the name span;
      - no quality is the named absence — no tier class, `data-quality="absent"`;
      - an unknown id is `data-quality="unmapped"`, never a guessed tier;
      - and every class the rows print is declared in the built stylesheet,
        in both palettes, so a class the page emits and the sheet never
        paints is a red gate rather than a name in the wrong ink.

    A source grep for `q-legendary` proves the string is somewhere in the
    tree; it does not prove a legendary row carries it. This executes the
    builder over the shipped bytes instead.
    """
    samples, labels = quality_samples(dist, "search-quality-row")

    cores = quality_cores(dist)
    out = json.loads(run_node_harness(
        QUALITY_ROW_HARNESS,
        {"cores": cores, "samples": samples},
        "search-quality-row"))
    if len(out) != len(cores):
        fail("search-quality-row",
             f"the row builder ran on {len(out)} of {len(cores)} surfaces — a "
             "page whose builder threw is a surface the rule cannot see")
    for rel, rows in zip(("index.html", "search/index.html"), out):
        if len(rows) != len(labels):
            fail("search-quality-row",
                 f"{rel}: the builder returned {len(rows)} rows for "
                 f"{len(labels)} samples — a row the builder could not render "
                 "would otherwise pass unseen")
        for label, html in zip(labels, rows):
            if label in ("absent", "unmapped"):
                if 'class="name q-' in html:
                    fail("search-quality-row",
                         f"{rel}: a row with {label} quality carries a tier "
                         f"class — the absence is painted as a tier: {html[:200]}")
                if 'class="name"' not in html:
                    fail("search-quality-row",
                         f"{rel}: a row with {label} quality has no name span "
                         f"to inherit the row's ink: {html[:200]}")
                if f'data-quality="{label}"' not in html:
                    fail("search-quality-row",
                         f"{rel}: a row with {label} quality carries no "
                         f'data-quality="{label}" marker — the degradation is '
                         f"silent, so a gate (and a reader) cannot see it: "
                         f"{html[:200]}")
            else:
                want = 'class="name q-{0}"'.format(label)
                if want not in html:
                    fail("search-quality-row",
                         f"{rel}: the {label} row does not carry {want} — its "
                         f"name renders in the row's default ink: {html[:200]}")
                if "data-quality=" in html:
                    fail("search-quality-row",
                         f"{rel}: the {label} row carries an absence marker "
                         f"beside its tier class — a mapped tier is not an "
                         f"absence: {html[:200]}")

    css = (dist / "css" / "site.css").read_text()
    for slug in QUALITY_TIER_SLUGS:
        rule = ".q-{0} {{ color: var(--q-{0}); }}".format(slug)
        if rule not in css:
            fail("search-quality-row",
                 f"css/site.css carries no `{rule}` — the class the rows print "
                 "paints nothing, so the name keeps the row's default ink")
        declared = css.count("--q-{0}:".format(slug))
        if declared < 2:
            fail("search-quality-row",
                 f"css/site.css declares --q-{slug} {declared} time(s): every "
                 "tier needs a value in the paper (':root') and the night "
                 "('body.night') palette, or a row paints the other theme's ink")


def quality_table_hexes() -> dict:
    """The one utility's hexes: tier slug -> (night, light), read from
    `site/render/src/quality.rs`. The mark rule inherits the row's ink, so
    the value a visitor sees is the palette's; this reads the utility rather
    than copying a hex into the gate (§8 may move them by owner ruling)."""
    src = (REPO / "site/render/src/quality.rs").read_text()
    rows = re.findall(
        r'Quality \{ id: (\d+), name: "([A-Za-z]+)", class: " q-([a-z]+)", '
        r'night: "(#[0-9a-f]{6})", light: "(#[0-9a-f]{6})" \}',
        src,
    )
    if len(rows) != len(QUALITY_TIER_SLUGS):
        fail("search-quality-mark",
             f"quality.rs parses to {len(rows)} tiers, the gate expects "
             f"{len(QUALITY_TIER_SLUGS)} — the utility's shape moved")
    out = {}
    for qid, _name, slug, night, light in rows:
        if QUALITY_TIER_SLUGS[int(qid)] != slug:
            fail("search-quality-mark",
                 f"quality.rs id {qid} is {slug}, the gate's table says "
                 f"{QUALITY_TIER_SLUGS[int(qid)]}")
        out[slug] = (night, light)
    return out


def check_search_quality_marks(dist: Path):
    """D1: the part of the name a visitor TYPES is colour by quality too.

    `search-quality-row` reads `nttRow` with no term, so it never sees a
    `<mark>` at all — that is the blind spot that let the accent-blue rule
    ship. This runs the same shipped builders with a full-name and a partial
    term, on both surfaces, over one item per tier plus the two named
    absences, and refuses a `<mark>` that does not carry the generated tier
    class. It then reads the built stylesheet: no rule selecting `mark` may
    declare a raw hex colour, the night rule must inherit the row's ink, and
    both palettes must still equal quality.rs's table.
    """
    rule = "search-quality-mark"
    samples, labels = quality_samples(dist, rule)
    cores = quality_cores(dist)
    for mode in ("mark-full", "mark-partial"):
        out = json.loads(run_node_harness(
            QUALITY_ROW_HARNESS,
            {"cores": cores, "samples": samples, "mode": mode},
            rule))
        if len(out) != len(cores):
            fail(rule, f"{mode}: the row builder ran on {len(out)} of "
                       f"{len(cores)} surfaces")
        for rel, rows in zip(("index.html", "search/index.html"), out):
            if len(rows) != len(labels):
                fail(rule, f"{mode} {rel}: {len(rows)} rows for {len(labels)} samples")
            for label, row in zip(labels, rows):
                mark = re.search(r"<mark\b[^>]*>", row)
                if mark is None:
                    fail(rule, f"{mode} {rel}: the {label} row renders no "
                               f"<mark>, so a match cannot be checked: {row[:200]}")
                classes = re.search(r'class="([^"]*)"', mark.group(0))
                cls = classes.group(1) if classes else ""
                if label in ("absent", "unmapped"):
                    want = ""
                else:
                    want = f"q-{label}"
                if (cls.split() or [""])[0] != (want or ""):
                    fail(rule, f"{mode} {rel}: the {label} row's <mark> carries "
                               f"class {cls!r}, expected {want!r} from the "
                               f"generated QUALITY_CLASS map: {row[:200]}")
                if want and f'class="name q-{label}"' not in row:
                    fail(rule, f"{mode} {rel}: the {label} mark is classed but "
                               f"its name span is not: {row[:200]}")

    css = (dist / "css" / "site.css").read_text()
    # Any rule that selects `mark` and spells a colour is a second palette:
    # it beats the parent's q-* class by specificity (the shipped D1). The
    # night rule must inherit the row's ink, so a quality-less row's match
    # is night ink rather than the browser's default black-on-navy.
    inheriting = False
    for match in re.finditer(r"([^{}]*mark[^{}]*)\{([^{}]*)\}", css):
        selector, body = match.group(1).strip(), match.group(2)
        if re.search(r"\bcolor:\s*#[0-9a-fA-F]{3,8}\b", body):
            fail(rule, f"css/site.css rule {selector!r} paints a mark with a "
                       f"raw hex colour ({body.strip()}) — a hardcoded accent "
                       "overrides the tier class")
        if "#suggest li mark" in selector and re.search(r"\bcolor:\s*inherit\b", body):
            inheriting = True
    if not inheriting:
        fail(rule, "css/site.css carries no night mark rule that inherits "
                   "the row's ink — the matched span is painted by the "
                   "container instead of by the row's tier class")
    for slug, (night, light) in quality_table_hexes().items():
        for theme, value in (("paper", light), ("dark", night)):
            if f"--q-{slug}: {value};" not in css:
                fail(rule, f"css/site.css does not declare --q-{slug}: {value}; "
                           f"({theme}), the hex quality.rs names for {slug}")
        if f".q-{slug} {{ color: var(--q-{slug}); }}" not in css:
            fail(rule, f"css/site.css carries no standalone .q-{slug} rule "
                       "reading the palette variable")


def check_search_pages(dist: Path):
    """The search pages carry the rules that make search honest:
    the floor (R8 — a term under 3 characters is refused because the flood
    of partial hits is not useful — the refusal never claims the term
    cannot match, which would be false: the client is a substring scan);
    the index as an asset, never page data (the bounded slice at
    /js/search-index.json, hash-pinned in the pages' fetches — inlining
    it was the shared >4 KB block the size gate leased); the search core
    as ONE asset both pages link (/js/search-core.js, hash-pinned — the
    floor and the ranking live there, and a page copy is the shared block
    the size gate refuses); the qualified zero state (a degraded pane
    must not answer absence for a name the full index holds); and the
    ranking, executed (check_search_ranking)."""
    full = json.loads((dist / "search.json").read_text())
    boot_hash = check_search_index_asset(dist, full)
    bootstrap = json.loads((dist / "js" / "search-index.json").read_text())
    full_hash = hashlib.sha256((dist / "search.json").read_bytes()).hexdigest()[:16]
    # The search core ships as ONE asset both pages link (t_dc09d6e8): the
    # floor (R8) and the ranking live there, and a page carrying a copy is
    # the shared block the size gate refuses. The rule reads the asset and
    # the page's hash-pinned link to it — behaviour, not a page literal.
    core_path = dist / "js" / "search-core.js"
    if not core_path.is_file():
        fail("search-floor", "dist carries no /js/search-core.js — the search "
             "core must ship as the asset both pages link")
    core_bytes = core_path.read_bytes()
    core = core_bytes.decode("utf-8")
    core_hash = hashlib.sha256(core_bytes).hexdigest()[:16]
    if "MIN_TERM = 3" not in core:
        fail("search-floor", "/js/search-core.js does not refuse terms under "
             "3 characters — the floor must be the asset the pages load")
    for rel in ("index.html", "search/index.html"):
        raw = (dist / rel).read_text()
        if "MIN_TERM = 3" in raw:
            fail("search-floor", f"{rel} carries the floor inline — the core "
                 "is the /js/search-core.js asset, and a page copy is the "
                 "shared block the size gate refuses")
        core_urls = re.findall(r"/js/search-core\.js\?v=([0-9a-f]{16})", raw)
        if len(core_urls) != 1 or core_urls[0] != core_hash:
            fail("search-floor", f"{rel} does not load the hash-pinned "
                 f"/js/search-core.js (links={core_urls}, asset pin={core_hash}) "
                 "— the floor must come from the asset the page loads")
        if "index-note" not in raw:
            fail("search-inline", f"{rel} carries no visible degradation note")
        if INLINE_INDEX_DATA_RE.search(raw):
            fail("search-inline",
                 f"{rel} carries the index inline — the index is an asset "
                 "now, and a page that repeats it is the shared block the "
                 "size gate used to lease")
        boot_urls = re.findall(r"/js/search-index\.json\?v=([0-9a-f]{16})", raw)
        if len(boot_urls) != 1:
            fail("search-inline",
                 f"{rel} fetches /js/search-index.json {len(boot_urls)} times, "
                 "expected exactly one hash-pinned URL — the bootstrap is "
                 "an asset, not a page literal")
        if boot_urls[0] != boot_hash:
            fail("search-inline",
                 f"{rel} fetches the bootstrap pinned to {boot_urls[0]}, "
                 f"the asset hashes to {boot_hash} — a stale promise")
        full_urls = re.findall(r"/search\.json\?v=([0-9a-f]{16})", raw)
        if len(full_urls) != 1:
            fail("search-inline",
                 f"{rel} fetches /search.json {len(full_urls)} times, "
                 "expected exactly one hash-pinned URL")
        if full_urls[0] != full_hash:
            fail("search-inline",
                 f"{rel} fetches the full index pinned to {full_urls[0]}, "
                 f"it hashes to {full_hash} — a stale promise")
        check_search_ranking(raw, rel, full, core)

    check_landing_index(dist, full, bootstrap)
    check_search_pending(dist, full, bootstrap)
    check_search_quality_rows(dist)
    check_search_quality_marks(dist)

    # The landing's own header carries the viewport meta (t_a7b61943 D4).
    # Without it a phone plays the front door back at 980px and the bar the
    # visitor came for renders at ~7px effective text — a meta-tag absence
    # axe cannot see (its rule fires only on a present, zoom-blocking meta).
    landing_raw = (dist / "index.html").read_text()
    if '<meta name="viewport" content="width=device-width, initial-scale=1">' \
            not in landing_raw:
        fail("landing-viewport",
             "index.html carries no viewport meta — on a 390px phone the "
             "landing lays out at 980px and its omnibar shrinks to a speck "
             "the visitor cannot read or tap")

    # The shell is where the states render, so the sentence-level rules
    # live there: the floor refusal states the honest reason (usefulness,
    # never a false "cannot match"), and the zero state qualifies absence
    # while only the bounded slice is loaded. The landing refuses the
    # floor silently (no sentence to lie with).
    raw = (dist / "search" / "index.html").read_text()
    if "too short to be useful" not in raw:
        fail("search-floor", "search/index.html does not state the honest floor reason")
    if "too short to match anything" in raw or "can't match" in raw \
            or "cannot match" in raw:
        fail("search-floor", "search/index.html claims a short term cannot match — "
             "the client is a substring scan and a short term matches "
             "plenty; the floor is usefulness, not possibility")
    if "not a full answer" not in raw:
        fail("search-degraded-zero", "search/index.html has no qualified zero "
             "state — while only the bounded slice is loaded, a miss must "
             "not claim the name is not in the KB")
    # The parser ships only in the search shell (the landing suggests
    # with the core alone), so the kind-word rule runs where the parser
    # is — executing it on the landing would check a page that never
    # parses chips.
    check_search_kind_words(
        (dist / "search" / "index.html").read_text(), "search/index.html", core)
    check_search_facets(
        (dist / "search" / "index.html").read_text(), dist,
        "search/index.html")
    check_search_zero_state(
        raw, full,
        json.loads((dist / "js" / "search-index.json").read_text()), core)


FACET_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
eval(payload.parser);
// The panel's own source of rows: renderFacets iterates these keys.
const f = SearchParse.facetsFor(payload.corpus);
const counts = {};
Object.keys(f.kinds).forEach(function (k) { counts[k] = f.kinds[k]; });
console.log(JSON.stringify({kinds: Object.keys(f.kinds), counts: counts,
                            total: f.total}));
"""


def check_search_facets(raw: str, dist: Path, rel: str):
    """search-facets: the refine panel offers every kind the index ships.

    BEHAVIOUR, not a source grep: the shipped parser runs in node over the
    shipped /search.json, and the panel's row source (facetsFor's kind
    keys, which renderFacets iterates) must name every kind present in the
    index — with the index's own count — and no kind outside the
    documented order. The pre-fix panel carried a three-kind literal
    (item, spell, quest), so a zone row could ride the index and the panel
    still hid its count: the visitor saw zone results with no way to
    refine to them (t_a0781ca0).
    """
    import json

    index = json.loads((dist / "search.json").read_text())
    parser = lift_search_parser(raw, rel, "search-facets")
    got = json.loads(run_node_harness(
        FACET_HARNESS, {"parser": parser, "corpus": index}, "search-facets"))
    present = {e["kind"] for e in index}
    missing = sorted(present - set(got["kinds"]))
    if missing:
        fail("search-facets",
             f"{rel}: the index ships {', '.join(missing)} rows but the "
             f"facet panel offers only {got['kinds']} — a kind with rows "
             "and no facet is a result the page cannot filter")
    bonus = sorted(set(got["kinds"]) - set(SUGGEST_KIND_ORDER))
    if bonus:
        fail("search-facets",
             f"{rel}: the facet panel offers {', '.join(bonus)}, which is "
             "not a documented suggest kind")
    if got["total"] != len(index):
        fail("search-facets",
             f"{rel}: facets count {got['total']} entries, the shipped "
             f"index holds {len(index)}")
    for kind in present:
        want = sum(1 for e in index if e["kind"] == kind)
        if got["counts"].get(kind) != want:
            fail("search-facets",
                 f"{rel}: facet {kind} counts {got['counts'].get(kind)}, "
                 f"the index holds {want}")


def check_search_zero_state(raw: str, full: list, bootstrap: list,
                           core_src: str | None = None):
    """The qualified zero state is BEHAVIOUR, not a sentence to grep: the
    shipped shell runs in node twice — fetch blocked, fetch delivering the
    full index — over a probe that hits nothing. The qualification must
    key on what actually loaded, never on the bootstrap window: the
    window-keyed shell kept saying 'the full index did not load here'
    AFTER fetch had delivered every one of the real corpus's 57,043 rows
    (t_46eb29ab ZERO-1) — a false mechanism, invisible to a sentence
    check because both states carried the honest-looking words. A miss
    over the whole index IS a full answer; a miss over the bounded slice
    is not.

    The miss probe alone cannot prove the loaded index is USED: a shell
    that sets `loaded` but discards the fetched rows still answers the
    miss with 'not in the KB' (t_892ffcb1). So a second probe — a name
    taken from the index itself, from the end, outside the bounded
    slice — must produce its match after load (the loaded flag tracks a
    usable index) and must stay qualified before load (the bootstrap
    window cannot vouch for rows it does not carry)."""
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    if not any("not a full answer" in s for s in scripts):
        fail("search-zero-state",
             "search/index.html carries no search shell to execute")
    # The page's shipped scripts as a whole: the core (INDEX, nttFind) and
    # the app (chips, states) are separate tags, and the zero-state must
    # run the page the visitor gets, not one tag lifted out of it.
    # t_dc09d6e8: the core is the /js/search-core.js asset the page links
    # first, so it leads the concatenated page source.
    core = core_src or ""
    if not core:
        fail("search-zero-state", "the search core asset is not available "
             "to execute the page the visitor gets")
    shell = core + "\n" + "\n".join(scripts)
    probe = "zzzzqqqq"
    while any(probe in e["name"].lower() for e in full):
        probe += "z"
    hit = next(
        (e for e in reversed(full)
         if len(e["name"]) >= 3 and not e["name"].isdigit() and e["url"]
         and e["name"].upper() != e["name"].lower()),
        None)
    if hit is None:
        fail("search-zero-state",
             "the index holds no cased, linkable name a query can be "
             "built from — the hit probe needs a name that exercises "
             "case handling")
    assert hit is not None  # fail() exits; narrowing for the type checker
    out = json.loads(run_node_harness(
        ZERO_HARNESS,
        # The probe goes in UPPERCASED (t_166da9cd): matching is
        # case-insensitive, so a capitalized query must still find the
        # row — the zero path proves the case rule, not just the hit.
        {"shell": shell, "full": full, "bootstrap": bootstrap,
         "probe": probe, "hit": hit["name"].upper()},
        "search-zero-state"))
    want_qualified = len(full) > min(SUGGEST_INLINE_TOP, len(full))
    degraded = out["degraded"] or ""
    sliced = out["sliced"] or ""
    loaded = out["loaded"] or ""
    if want_qualified:
        # Two distinct un-loaded panes: nothing fetched at all, and the
        # bounded slice fetched with the full index refused. Both must
        # stay qualified — the second is the lease's old tenant, and the
        # plant below swaps its qualified sentence for an absence claim.
        for label, text in (("nothing loaded", degraded),
                            ("only the bounded slice", sliced)):
            if "not a full answer" not in text or \
                    "did not load here" not in text:
                fail("search-zero-state",
                     f"with the full index un-loaded ({label}), a zero "
                     "state must stay qualified — a bounded slice that "
                     "answers absence lies about the rows it did not load")
    else:
        # The slice alone carries the whole index: the slice run is a
        # full answer; the blocked run is not (nothing loaded).
        if "not in the KB" not in sliced or "not a full answer" in sliced:
            fail("search-zero-state",
                 "the bounded slice carries the whole index, yet the "
                 "slice state claims the answer is incomplete — a false "
                 "degradation")
    if "not in the KB" not in loaded:
        fail("search-zero-state",
             "the full index loaded and the probe hits nothing, yet the "
             "zero state will not answer absence — an absence the whole "
             "index cannot answer is not in the KB")
    if "not a full answer" in loaded or "did not load here" in loaded:
        fail("search-zero-state",
             "the full index loaded, yet the zero state claims it did "
             "not — the qualification keyed on the bootstrap window, "
             "not on what loaded; the claim is false after every row "
             "has been delivered")
    if out["noteHiddenLoaded"] is not True:
        fail("search-zero-state",
             "the visible degradation note shows even though the full "
             "index loaded — the pane lies about its own state")
    if f'href="{hit["url"]}"' not in (out["hitLoaded"] or ""):
        fail("search-zero-state",
             f"the full index loaded, yet the shell answers the name "
             f"{hit['name']!r} with no match — a loaded flag that does "
             f"not track a usable index passes every miss probe and "
             f"then answers a real name with 'not in the KB'")
    if len(full) > SUGGEST_INLINE_TOP and \
            "not a full answer" not in (out["hitSliced"] or ""):
        fail("search-zero-state",
             f"the name {hit['name']!r} sits outside the bounded slice, "
             f"yet the slice-only pane answers it without qualification — "
             f"the bounded asset cannot vouch for rows it does not carry")
    # The ask handoff carries the typed text (t_a7b61943 D2). The bar says
    # "Search or ask"; a zero state whose ask door forgets the text makes the
    # visitor retype the question, which is exactly what shipped (a bare
    # `<a href="/ask/">`). The probe is plain alphanumerics, so the literal
    # href the page must render needs no escaping.
    if f'href="/ask/?q={probe}"' not in loaded:
        fail("search-ask-handoff",
             f"the zero state for {probe!r} does not carry the question into "
             f"an /ask/?q= link: {loaded!r} — the masthead box says 'search "
             "or ask', and a miss must hand the words to the engine that "
             "answers them")


MASTHEAD_HEADER_RE = re.compile(r'<header class="masthead">(?P<block>.*?)</header>', re.S)
PLAIN_HEADER_RE = re.compile(r"<header>(?P<block>.*?)</header>", re.S)
OMNIBAR_FORM_OPEN = '<form class="omnibar" role="search" action="/search/" method="get">'
OMNIBAR_INPUT_RE = re.compile(r'<input\b[^>]*\btype="search"[^>]*>')
OMNIBAR_SCRIPT_RE = re.compile(r'<script src="/js/omnibar\.js\?v=([0-9a-f]{16})"></script>')
HEADER_ANCHOR_RE = re.compile(r"<a\b[^>]*>(.*?)</a>", re.S)
# Pages that carry no masthead at all. The landing predates the shell and
# keeps its own hand-written bar (asserted below). Every other page carries
# the masthead — quest and spell included since t_8ffb64fe rolled them onto
# `design::shell`, which is what makes the owner's "every page" literal:
# the exemption set these two kinds sat in is gone, so a new page kind that
# ships without a masthead fails this rule instead of quietly joining one.
NO_MASTHEAD_PAGES = {"index.html"}
# Pages outside the shell that still carry the bar in their own <header> and
# are asserted separately below (the visitor surface).
NIGHT_BAR_PAGES = {"character/index.html"}


# The omnibar asset, executed over a stub page: the two ids the one box
# carries (`#omnibar` on shell pages, `#q` on `/search/` after the masthead
# swap) and the label's two outputs (a question to `/ask/?q=`, a name kept
# on the form's own GET). A sentence check cannot see a bar that returns
# early because its hard-coded id is absent — that is how `/` shipped dead
# on the page keyboard-first visitors live on (t_a7b61943 D3).
OMNIBAR_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const docListeners = {};
const nav = [];
const bar = {
  id: payload.id, value: '', tagName: 'INPUT', focused: false, selected: false,
  form: null,
  focus: function () { this.focused = true; },
  select: function () { this.selected = true; },
  blur: function () { this.focused = false; },
  addEventListener: function (ev, fn) { this['on_' + ev] = fn; },
  closest: function () { return this.form; },
};
const form = { listeners: {}, addEventListener: function (ev, fn) {
  this.listeners[ev] = fn; } };
bar.form = form;
globalThis.document = {
  getElementById: function (id) { return id === payload.id ? bar : null; },
  addEventListener: function (ev, fn) { docListeners[ev] = fn; },
};
globalThis.window = globalThis;
globalThis.location = { assign: function (u) { nav.push(u); } };
eval(payload.asset);
// '/' with the focus outside every field.
if (docListeners.keydown) {
  docListeners.keydown({ key: '/', target: { tagName: 'BODY' },
    preventDefault: function () {} });
}
const slashFocused = bar.focused;
// A question, submitted through the bar's own form.
bar.value = 'what level is the barrens';
form.listeners.submit({ preventDefault: function () {} });
const questionNav = nav.length ? nav[nav.length - 1] : null;
// A plain name: the form's GET must survive, never be swallowed.
bar.value = 'thunderfury';
const before = nav.length;
form.listeners.submit({ preventDefault: function () {} });
console.log(JSON.stringify({ slashFocused: slashFocused,
  questionNav: questionNav, suppressed: nav.length !== before }));
"""

ASK_QUESTION = "/ask/?q=what%20level%20is%20the%20barrens"


def check_omnibar_asset(asset_text: str):
    """The bar's keyboard contract and ask handoff, executed for both ids."""
    for bar_id in ("omnibar", "q"):
        out = json.loads(run_node_harness(
            OMNIBAR_HARNESS, {"asset": asset_text, "id": bar_id},
            "shell-omnibar"))
        if out["slashFocused"] is not True:
            fail("shell-omnibar",
                 f"/js/omnibar.js does not focus the bar on a page whose box "
                 f"is #{bar_id} — pressing '/' is dead there. /search/ moved "
                 "its field into the masthead as #q; the asset binds one id")
        if out["questionNav"] != ASK_QUESTION:
            fail("shell-omnibar",
                 f"/js/omnibar.js does not hand a question to the ask engine: "
                 f"'what level is the barrens' submitted to "
                 f"{out['questionNav']!r}, expected {ASK_QUESTION!r} — the "
                 "bar's label is 'Search or ask', and a question that lands "
                 "on /search/ is told its name is not in the KB")
        if out["suppressed"]:
            fail("shell-omnibar",
                 "/js/omnibar.js swallowed a plain name submit — a name keeps "
                 "the form's own GET to /search/, where the index answers it")


def check_shell_omnibar(dist: Path):
    """The one omnibar, on every page that has a shell (t_9bd162ea).

    The owner's complaint was a result page with two nav links named Search
    and Ask and no search input anywhere: /item carried the masthead and no
    bar. The fix is one component, `design::omnibar`, rendered inside the
    masthead of every shell page — and the rules here are what make "one
    component" mechanical instead of a promise:

    (a) every page with a masthead carries exactly one search input inside
        it, and the markup is the shared form-first component (GET to
        /search/) — the id is `omnibar`, except /search/, where the
        masthead IS that page's own `#q` field (two live boxes on one page
        is the defect, not the fix);
    (b) the bar's script asset is linked once, hash-pinned to its bytes —
        the same discipline the tooltip asset follows;
    (c) no masthead anchor is named exactly `Search` or `Ask`: those two
        doors live in the footer, and the bar is the control;
    (d) every page without a masthead is the landing, whose own bar is
        asserted here — a page kind with no masthead is a page with no
        bar, and that is a failure, not an exemption.
    """
    asset = dist / "js" / "omnibar.js"
    if not asset.is_file():
        fail("shell-omnibar",
             "/js/omnibar.js is missing — every page links the omnibar's "
             "keyboard asset, so a render without it is a shell wearing no bar")
    want_script = hashlib.sha256(asset.read_bytes()).hexdigest()[:16]
    # The asset's behaviour, executed: '/' focuses the one box whichever id
    # the page carries, a question goes to the ask engine, a name keeps the
    # form's GET. The pin below proves the bytes served, never what they do.
    check_omnibar_asset(asset.read_text())
    covered = 0
    for page in sorted(dist.rglob("index.html")):
        rel = page.relative_to(dist)
        posix = rel.as_posix()
        kind = rel.parts[0] if len(rel.parts) > 1 else "root"
        raw = page.read_text()
        header = MASTHEAD_HEADER_RE.search(raw)
        if header is None:
            if posix in NIGHT_BAR_PAGES:
                continue
            if posix not in NO_MASTHEAD_PAGES:
                fail("shell-omnibar-coverage",
                     f"{posix}: the page carries no masthead — the omnibar "
                     "lives in the masthead, so this page has no bar. Every "
                     "rendered page kind carries the shell; only the landing "
                     "(index.html) keeps its own hand-written bar")
            # The landing keeps its own hand-written bar (it predates the
            # shell); it must still be one #omnibar and no #q second box.
            if posix == "index.html":
                if raw.count('id="omnibar"') != 1:
                    fail("shell-omnibar",
                         f"{posix}: the landing carries "
                         f"{raw.count('id=\"omnibar\"')} #omnibar inputs, "
                         "expected exactly one")
            continue
        block = header.group("block")
        inputs = OMNIBAR_INPUT_RE.findall(block)
        if len(inputs) != 1:
            fail("shell-omnibar",
                 f"{posix}: the masthead carries {len(inputs)} search "
                 "inputs, expected exactly one — the omnibar is the one "
                 "search-or-ask control on a page")
        want_id = "q" if posix == "search/index.html" else "omnibar"
        if f'id="{want_id}"' not in inputs[0]:
            fail("shell-omnibar",
                 f"{posix}: the masthead input is {inputs[0]!r}, not the "
                 f"shared component's #{want_id} field")
        if OMNIBAR_FORM_OPEN not in block:
            fail("shell-omnibar",
                 f"{posix}: the masthead bar is not the shared form-first "
                 f"component ({OMNIBAR_FORM_OPEN!r}) — a bespoke bar per "
                 "page is what the component exists to end")
        if raw.count('class="omnibar"') != 1:
            fail("shell-omnibar-double",
                 f"{posix}: the page carries {raw.count('class=\"omnibar\"')} "
                 "omnibar forms, expected exactly one — a page that already "
                 "had a bar must not grow a second one")
        if 'id="omnibar"' in raw and 'id="q"' in raw:
            fail("shell-omnibar",
                 f"{posix}: the page carries both #omnibar and #q — two "
                 "live search boxes, the duplicate the search shell's "
                 "masthead swap exists to avoid")
        scripts = OMNIBAR_SCRIPT_RE.findall(raw)
        if len(scripts) != 1:
            fail("shell-omnibar",
                 f"{posix}: links /js/omnibar.js {len(scripts)} times, "
                 "expected exactly one hash-pinned URL")
        if scripts[0] != want_script:
            fail("shell-omnibar",
                 f"{posix}: pins /js/omnibar.js to {scripts[0]}, the asset "
                 f"hashes to {want_script} — a stale promise")
        for anchor in HEADER_ANCHOR_RE.findall(block):
            if " ".join(anchor.split()) in ("Search", "Ask"):
                fail("shell-nav-links",
                     f"{posix}: the masthead still carries an anchor named "
                     f"{anchor.strip()!r} — the owner's two buttons. Search "
                     "and ask are the omnibar's job; the footer keeps the "
                     "doors")
        covered += 1
    # The night visitor surface is the page outside the shell that gains the
    # same bar: /character/ renders the shared component in its own <header>.
    visitor = dist / "character" / "index.html"
    if visitor.is_file():
        raw = visitor.read_text()
        header = PLAIN_HEADER_RE.search(raw)
        block = header.group("block") if header else ""
        if len(OMNIBAR_INPUT_RE.findall(block)) != 1 or 'id="omnibar"' not in block:
            fail("shell-omnibar",
                 "/character/: the visitor page's header carries no "
                 "single #omnibar — it is a page of this site and gets the "
                 "same bar")
        scripts = OMNIBAR_SCRIPT_RE.findall(raw)
        if scripts != [want_script]:
            fail("shell-omnibar",
                 f"/character/: links /js/omnibar.js as {scripts!r}, "
                 f"expected exactly one URL pinned to {want_script}")
        covered += 1
    if covered == 0:
        fail("shell-omnibar", "no page in the tree carries the omnibar")


def model_or_appearance_id(page_html: str):
    """The model/appearance id the page itself records, or None.

    Only a model/appearance row disproves "the client records no model":
    a World DB "Display ids" row, an explicitly stamped appearance/display
    id, or a ModelResourcesID_0 row/attribute. A client-tier icon fdid is
    a texture, not a model — the same page can carry an icon and still have
    no world model, so the icon is not evidence (t_c0f211ae). Named by
    kind of evidence so a failure can quote what contradicted the claim.
    """
    m = DISPLAY_ID_ROW.search(page_html)
    if m:
        return ("Display ids", m.group(1))
    m = MODEL_RESOURCE_ROW.search(page_html)
    if m:
        return ("ModelResourcesID_0", m.group(1))
    m = APPEARANCE_ID_ATTR.search(page_html)
    if m:
        return ("appearance/display id", m.group(1))
    m = MODEL_RESOURCE_ATTR.search(page_html)
    if m:
        return ("model resource id", m.group(1))
    return None


def report_why(report: dict | None, kind: str, id_: int) -> str | None:
    """The bake report's own `why` for one page, or None when it has none."""
    if not report:
        return None
    record = (report.get("entities") or {}).get(f"{kind}/{id_}")
    if not isinstance(record, dict):
        return None
    why = record.get("why")
    return why if isinstance(why, str) else None


# The report classifier mirrors renders::Reason::from_why marker for marker,
# in the same order. The gate already copies the absence sentences for that
# reason, so a new marker in one must be added to the other; a why this
# classifier does not know returns None and the cross-check refuses to guess
# an expectation for it.
REPORT_TEXTURE_MARKERS = (
    "no material bound", "untextured", "no texture", "silhouette",
    "texturefiledata", "materialresourcesid", "texturevariation",
    "no material", "texture slot",
)
REPORT_BYTES_MARKERS = (
    "no bytes", "cannot read", "failed", "no renderer", "no summary",
    "did not render", "no filedataids", "sfid", "no filedata",
    "wrote no bytes", "modelfiledata", "creaturemodeldata",
    "no model file", "empty", "non-integer", "no column", "column",
    "no .csv", ".csv under",
)
REPORT_WORLD_MODEL_MARKERS = ("no modelresourcesid", "no world model", "no model resources")
REPORT_CREATURE_ROW_MARKERS = ("no creature row", "no row in extract")
REPORT_APPEARANCE_ROW_MARKERS = ("appearance row", "itemappearance with a display id")
REPORT_BLANK_MODEL_MARKERS = ("blank model", "opaque pixels")


def report_reason(why: str) -> str | None:
    """The terminal-reason key a bake report `why` classifies to, or None."""
    w = why.lower()
    if any(m in w for m in REPORT_TEXTURE_MARKERS):
        return "texture-refusal"
    if any(m in w for m in REPORT_BYTES_MARKERS):
        return "missing-bytes"
    if any(m in w for m in REPORT_WORLD_MODEL_MARKERS):
        return "no-world-model"
    if any(m in w for m in REPORT_CREATURE_ROW_MARKERS):
        return "no-creature-row"
    if any(m in w for m in REPORT_APPEARANCE_ROW_MARKERS):
        return "no-appearance-row"
    if any(m in w for m in REPORT_BLANK_MODEL_MARKERS):
        return "blank-model"
    return None


def named_texture_absent(kind: str, id_: int, why: str) -> str | None:
    """The sentence for a texture refusal whose why names this entity's
    chosen display/model, or None when it does not. Derived, never a
    paraphrase: the ids must come from the report's own why."""
    match = NAMED_TEXTURE_RE.match(why)
    if not match or int(match.group(2)) != id_:
        return None
    display, model = match.group(3), match.group(4)
    noun = "creature" if kind == "npc" else "item"
    return (
        f"The client records a model for this {noun} (display {display}, model {model}), "
        f"but its textures could not all be bound, so the bake refused to draw it "
        f"and the page shows none."
    )


def expected_absence(kind: str, id_: int, why: str) -> str | None:
    """The exact sentence the page must read for this report why: the named
    texture refusal when the why names the ids, else the fixed terminal-
    reason sentence. None means the why is not classified (no guess)."""
    reason = report_reason(why)
    if reason == "texture-refusal":
        named = named_texture_absent(kind, id_, why)
        if named is not None:
            return named
    return RENDER_ABSENCE_BY_REASON[kind].get(reason)


def _render_absence_page(id_: int, kind: str, dist: Path, report: dict | None):
    """One item or npc page's absence sentence, derived from its reason."""
    page = Page(dist / kind / str(id_) / "index.html")
    figures = NPC_RENDER_FIGURE_RE.findall(page.raw)
    absences = NPC_RENDER_NONE_RE.findall(page.raw)
    if figures and absences:
        # The report cross-check is an absence-only reader. Without this
        # check a page that draws a warm figure and still prints an
        # absence sentence slips through it — the model block is a lie
        # whichever way it is read (the t_36ad7fcd re-sweep's blind spot).
        fail(
            "render-absence-and-figure",
            f"{kind} {id_}: page draws a render figure and carries an "
            f"absence sentence — exactly one model state is allowed, and "
            f"the figure wins only when the report says the entity is "
            f"rendered",
        )
    if len(absences) != 1:
        # Exactly one model state is the npc-render / model-render rules' job.
        # A warm figure carries no absence sentence to grade here.
        return
    sentence = absences[0].strip()
    if CLIENT_NO_MODEL in sentence.lower():
        evidence = model_or_appearance_id(page.raw)
        if evidence is not None:
            label, value = evidence
            fail(
                "render-absence-client-lie",
                f"{kind} {id_}: the page carries a {label} {value}, yet says "
                f"{sentence!r} — the page records a model/appearance row, so "
                f"the absence must name the resolver's terminal reason "
                f"(textures could not be bound / no baked render / no "
                f"appearance row), not blame the client",
            )
    if report is not None:
        # The report cross-check: the page must carry the terminal reason the
        # bake's own report names for this page — including the named
        # texture refusal, whose ids come from the report's why. This is what
        # closes D3-R1 — a no-Creature-row why can never print the client
        # sentence, and any other report/page disagreement is refused by name
        # rather than shipped.
        why = report_why(report, kind, id_)
        if why is not None:
            expected = expected_absence(kind, id_, why)
            if expected is not None:
                if sentence != expected:
                    reason = report_reason(why)
                    rule = ("render-absence-data-gap"
                            if reason == "no-creature-row"
                            else "render-absence-report-mismatch")
                    fail(
                        rule,
                        f"{kind} {id_}: the bake report says {why!r}, so the "
                        f"page must read {expected!r}, not {sentence!r} — the "
                        f"page must carry the report's terminal reason, not a "
                        f"different one",
                    )
                return
            if CLIENT_NO_MODEL in sentence.lower():
                fail(
                    "render-absence-report-unclassified",
                    f"{kind} {id_}: the bake report says {why!r}, which no "
                    f"terminal reason classifies, yet the page prints the "
                    f"client sentence — an unrecognized why must not be "
                    f"read as 'the client records no model'",
                )
    if sentence not in RENDER_ABSENCE_BY_REASON[kind].values():
        fail(
            "render-absence-reason",
            f"{kind} {id_}: the absence reads {sentence!r}, not one of the "
            f"resolver's terminal-reason sentences — a plausible guess "
            f"dressed as an answer, not a named refusal",
        )


def check_render_absence_reason(dist: Path, report: dict | None = None):
    """The absence sentence is a terminal reason, never a claim about the client.

    `renders::Kind::absence()` has exactly one sentence per resolver
    terminal reason (no-appearance, no-creature-row, texture-refusal,
    missing-bytes, unknown, no-world-model, no-appearance-row, blank-model),
    copied in full above so the gate can derive the text. A page whose
    absence is any OTHER sentence is a guess dressed as an answer. And
    "the client records no model" is honest ONLY when the build's report
    says no appearance/creature-display row exists — never on a page whose
    own World DB row, ModelResourcesID_0 row, or stamped appearance id
    records an id for that entity. A client-tier icon is a texture, not a
    model: an icon-only page is honest when the report says the display
    carries no world model, so the icon is not evidence here (t_c0f211ae).

    With a report (--report, or the fixture root's report.json in
    --from-self-test) every page is additionally cross-checked against the
    report's own `why` for its key: the page must read that reason's
    sentence. That is the D3-R1 closure — a no-Creature-row why can never
    print the client sentence, and any other report/page disagreement is
    refused by name rather than shipped. Both kinds, so the item and npc
    templates cannot drift apart.
    """
    for kind in ("item", "npc"):
        dir_ = dist / kind
        if not dir_.is_dir():
            continue
        ids = sorted(int(p.name) for p in dir_.iterdir() if p.name.isdigit())
        run_pages(_render_absence_page, ids, kind, dist, report)


def load_report(path: Path | None) -> dict | None:
    """The bake's run report, or None when no report was named.

    A named report that is not a report is a provenance error: the cross-check
    must not run against a file that merely looks like one.
    """
    if path is None or not path.is_file():
        return None
    try:
        report = json.loads(path.read_text())
    except (OSError, ValueError) as exc:
        fail("render-absence-report", f"{path} is not readable JSON: {exc}")
    if not isinstance(report, dict) or not isinstance(report.get("entities"), dict):
        fail("render-absence-report",
             f"{path} is not a bake report (no entities object)")
    return report


def reason_key_for_sentence(kind: str, sentence: str) -> str:
    """The reason key whose absence sentence is exactly `sentence`."""
    for key, text in RENDER_ABSENCE_BY_REASON[kind].items():
        if text == sentence:
            return key
    return "unknown"


def _check_render_report_page(id_: int, kind: str, dist: Path, entities: dict | None):
    """One page's absence sentence must resolve to the report's own why."""
    page = Page(dist / kind / str(id_) / "index.html")
    figures = NPC_RENDER_FIGURE_RE.findall(page.raw)
    absences = NPC_RENDER_NONE_RE.findall(page.raw)
    if figures and absences:
        # Same blind spot as _render_absence_page: the shipped-report
        # cross-check must not skip a page whose model block is both a
        # figure and an absence.
        fail(
            "render-report-stale",
            f"{kind}/{id_}: page draws a figure and carries an absence "
            f"sentence — the shipped report cannot resolve both; the model "
            f"block must be exactly one state",
        )
    if len(absences) != 1:
        return
    sentence = absences[0].strip()
    key = f"{kind}/{id_}"
    reason_key = reason_key_for_sentence(kind, sentence)
    if entities is None:
        if reason_key not in (None, "unknown"):
            fail(
                "render-report-entry",
                f"{key}: the page says {sentence!r} but no report was supplied "
                f"to resolve it — a refusal with no report is a claim with "
                f"nothing behind it",
            )
        return
    entry = entities.get(key)
    if reason_key == "unknown":
        if entry is not None:
            fail(
                "render-report-stale",
                f"{key}: the page says no report names why, but the report has "
                f"a {entry.get('state')!r} entry ({entry.get('why')!r}) — the "
                f"page did not use the report it shipped",
            )
        return
    if entry is None:
        fail(
            "render-report-entry",
            f"{key}: the page says {sentence!r} but the report has no entry "
            f"for it — the refusal is not resolvable",
        )
        return
    if entry.get("state") != "refused":
        fail(
            "render-report-stale",
            f"{key}: the page says {sentence!r} but the report says the entity "
            f"is {entry.get('state')!r} — the page did not use the report it "
            f"shipped",
        )
        return
    why = entry.get("why")
    if not isinstance(why, str) or not why.strip():
        fail("render-report-entry", f"{key}: the report entry has no why")
        return
    # The exact sentence, including the named texture refusal's ids: the page
    # must read what the report's own why says, not merely the same reason
    # class. A named sentence with the wrong ids is a mismatch, not a pass.
    expected = expected_absence(kind, id_, why)
    if expected is not None:
        if sentence != expected:
            fail(
                "render-absence-report-mismatch",
                f"{key}: the page says {sentence!r} but the report's why {why!r} "
                f"requires {expected!r} — the page must carry the report's own "
                f"words, including the named display/model",
            )
        return
    why_reason = report_reason(why)
    if why_reason is None:
        if CLIENT_NO_MODEL in sentence.lower():
            fail(
                "render-absence-report-unclassified",
                f"{key}: the report says {why!r}, which no terminal reason "
                f"classifies, yet the page prints the client sentence — an "
                f"unrecognized why must not be read as 'the client records "
                f"no model'",
            )
        return
    if why_reason != reason_key:
        rule = ("render-absence-data-gap"
                if why_reason == "no-creature-row"
                else "render-absence-report-mismatch")
        fail(
            rule,
            f"{key}: the page says {sentence!r} but the report's why {why!r} "
            f"resolves to {why_reason}, not {reason_key}",
        )


def check_render_report(dist: Path, report: dict | None = None):
    """Every named absence resolves to the report's own why (t_20f47ac0).

    The report is the one the build used: `--report` from real_model_gate, or
    the fixture root's report.json in --from-self-test. With no report (a cold
    tree) there is nothing to resolve against, so the check is skipped and the
    cold pages are expected to name the missing source instead. A page that
    names a terminal reason while the report has no entry, a non-refused
    entry, a why that classifies to a different reason, or a page that says
    "no report naming why" while the report has one is a refusal the reader
    cannot verify — the defect.
    """
    if report is None:
        return
    entities = report.get("entities")
    if not isinstance(entities, dict):
        return
    for kind in ("item", "npc"):
        dir_ = dist / kind
        if not dir_.is_dir():
            continue
        ids = sorted(int(p.name) for p in dir_.iterdir() if p.name.isdigit())
        run_pages(_check_render_report_page, ids, kind, dist, entities)


def check_pages(dist: Path, expected: dict, report: dict | None = None):
    """Every rendered-page rule; the mode --from-self-test re-runs."""
    check_item_pages(dist, expected)
    check_spell_pages(dist, expected)
    check_quest_pages(dist, expected)
    if expected["npc_ids"]:
        check_npc_pages(dist, expected)
    if expected["zone_ids"]:
        check_zone_pages(dist, expected)
    check_zone_quest_bidirectional(dist)
    check_shell_omnibar(dist)
    check_search_index(dist, expected)
    check_search_pages(dist)
    check_visitor_pages(dist)
    check_render_absence_reason(dist, report)
    check_render_report(dist, report)


VISITOR_STORE_KEY = "notthott.character.v1"

VISITOR_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
function makeEnv(storage, fetchLog, fetchImpl) {
  const els = {};
  function stub(id) {
    return els[id] || (els[id] = { addEventListener: function () {},
      hidden: false, value: '', innerHTML: '', textContent: '', style: {} });
  }
  globalThis.document = { getElementById: stub };
  globalThis.window = {};
  globalThis.localStorage = {
    getItem: function (k) {
      return Object.prototype.hasOwnProperty.call(storage, k) ? storage[k] : null;
    },
    setItem: function (k, v) {
      if (storage.__fail) {
        const e = new Error('quota exceeded');
        e.name = 'QuotaExceededError';
        throw e;
      }
      storage[k] = String(v);
    },
    removeItem: function (k) { delete storage[k]; }
  };
  globalThis.fetch = function (url, opts) {
    fetchLog.push({ url: url, method: (opts && opts.method) || 'GET' });
    return fetchImpl(url, opts);
  };
  eval(payload.script);
  return { els: els, ntt: NTT_CHAR };
}
function codeOf(fn) {
  try { fn(); return null; } catch (e) { return e.nttCode || null; }
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
(async function () {
  const results = {};
  const fetchLog = [];
  const okJson = (url) => Promise.resolve({
    ok: true,
    json: () => Promise.resolve(url.endsWith('item-names.json') ? payload.names : payload.profs)
  });

  // ---- the happy path: the committed NotthottDB-rooted fixture imports,
  // stores, renders both characters, joins names, and never writes. ----
  const storage = {};
  const env = makeEnv(storage, fetchLog, okJson);
  const st = env.ntt.importText(payload.fixtureLua, 'Notthott-fixture.lua');
  await sleep(30);
  env.ntt.renderSurface();
  const keys = Object.keys(st.characters).sort();
  results.imported = keys;
  results.storedKey = Object.keys(storage).indexOf('notthott.character.v1') >= 0;
  const surf1 = env.els['ntt-surface'].innerHTML;
  results.headerName = surf1.indexOf('Douglas Falcon') >= 0;
  results.originStamped = surf1.indexOf('data-origin="visitor"') >= 0;
  results.noTier = surf1.indexOf('data-tier') < 0 && surf1.indexOf('data-source') < 0;
  results.profJoined = surf1.indexOf('Alchemy') >= 0;
  results.knownItemLinked = surf1.indexOf('href="/item/270099/"') >= 0;
  // The mention itself, as the shared component renders it: the anchor's
  // class and tooltip facts, the tier class on the inner span, the name in
  // brackets. Exact bytes — a bare anchor beside these ids is the defect.
  const mention = '<a class="item-link" data-item-id="270099" data-item-name="Magister Cowl"' +
    ' data-quality="2" data-quality-class="q-uncommon" data-quality-name="Uncommon"' +
    ' href="/item/270099/"><span class="q-uncommon">[Magister Cowl]</span></a>';
  results.knownItemMention = surf1.indexOf(mention) >= 0;
  results.unknownItemNamed = /the KB records no name for item \\d+/.test(surf1);
  results.absentSection = surf1.indexOf('Not captured — your dump holds no bags block') >= 0;
  // the other fixture character: empty tables render "none", not "not captured"
  const other = keys.find((k) => k !== st.selected) || keys[0];
  st.selected = other;
  env.ntt.renderSurface();
  const surf2 = env.els['ntt-surface'].innerHTML;
  results.emptySection = surf2.indexOf('None — your dump captured no completed quests') >= 0;
  env.ntt.clear();
  results.cleared = Object.keys(storage).length === 0;
  results.fetchMethods = fetchLog.map((f) => f.method);

  // ---- refusals, each by name ----
  results.badRoot = codeOf(() =>
    env.ntt.importText('FooDB = {["characters"]={}}', null));
  results.notATable = codeOf(() => env.ntt.importText('HermesAddonDB = 5', null));
  results.unparseable = codeOf(() => env.ntt.importText('HermesAddonDB = {', null));
  results.noCharacters = codeOf(() =>
    env.ntt.importText('HermesAddonDB = {["characters"]={}}', null));
  results.tooManyCharacters = codeOf(() => {
    let s = 'HermesAddonDB = {["characters"]={' +
      Array.from({ length: 201 }, (_, i) => '["C' + i + '-1"]={}').join(',') + '}}';
    env.ntt.importText(s, null);
  });
  results.tooLarge = codeOf(() =>
    env.ntt.importText('x'.repeat(16 * 1024 * 1024 + 1), null));
  results.overCapProjection = codeOf(() => {
    const big = Buffer.alloc(320 * 1024, 7).toString('base64');
    const lua = 'HermesAddonDB = {["characters"]={["Big-1"]={["character"]={["name"]="Big"}}},' +
      '["export"]={["schema"]=3,["Big-1"]={["character"]={["name"]="Big"},' +
      '["questsCompleted"]="' + big + '"}}}';
    env.ntt.importText(lua, null);
  });

  // ---- the positive corpus, by name ----
  // A REAL capture whose arrays carry bare boolean/nil elements (addon
  // 0.20.0, legacy.discovery.readings = {0,{},false,}) must IMPORT — the
  // defect class that shipped green because the battery only exercised
  // refusal paths (the discovery seat, t_a8f97447 F1). The element-position branch of
  // the reader parses them like the reference: a bare word is a key only
  // when '=' follows, never consuming the word first.
  const envB = makeEnv({}, fetchLog, okJson);
  const stB = envB.ntt.importText(payload.booleanLua, 'HermesAddon.lua');
  results.booleanArrayImported = Object.keys(stB.characters).sort();

  // The schema lie: an export block declaring any schema but 3 is a NAMED
  // refusal (export-schema-unsupported), never a silent render of the
  // block's fabricated header over the real full-dump character (F2).
  results.schemaLie = codeOf(() =>
    envB.ntt.importText(payload.schemaLieLua, null));

  // The empty state, by execution not by source bytes (the discovery seat F4): a fresh
  // browser with no stored state renders the not-stored sentence.
  const envC = makeEnv({}, [], okJson);
  envC.ntt.renderSurface();
  results.emptyState = envC.els['ntt-surface'].innerHTML
    .indexOf('No character state stored') >= 0;

  // ---- quota: a refused write leaves the prior stored state intact ----
  const storage2 = { 'notthott.character.v1': '{"schema":1}', __fail: true };
  const env2 = makeEnv(storage2, [], okJson);
  results.quota = codeOf(() => env2.ntt.importText(payload.fixtureLua, null));
  results.quotaPreserved = storage2['notthott.character.v1'] === '{"schema":1}';

  // ---- zero network writes across the whole battery ----
  results.noWrites = fetchLog.every((f) => f.method === 'GET');
  console.log(JSON.stringify(results));
})();
"""

# The full positive corpus (t_c17e99b5): every real capture in the
# operator's attachment set must import through the shipped reader —
# 0 refusals, every character projected. The refusal-path battery alone
# shipped the boolean-array defect green; this is the hole it closed.
CORPUS_HARNESS = """
const fs = require('fs');
const payload = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
function makeEnv(storage) {
  globalThis.document = { getElementById: () => ({ addEventListener(){},
    hidden: false, value: '', innerHTML: '', textContent: '', style: {} }) };
  globalThis.window = {};
  globalThis.localStorage = {
    getItem: (k) => (k in storage ? storage[k] : null),
    setItem: (k, v) => { storage[k] = String(v); },
    removeItem: (k) => { delete storage[k]; },
  };
  globalThis.fetch = () => Promise.resolve({ ok: true, json: () => Promise.resolve({}) });
  eval(payload.script);
  return NTT_CHAR;
}
const rows = [];
let totalChars = 0, okCount = 0;
for (const [name, text] of payload.files) {
  try {
    const env = makeEnv({});
    const st = env.importText(text, name);
    const n = Object.keys(st.characters).length;
    totalChars += n;
    okCount += 1;
    rows.push({ file: name, ok: true, characters: n });
  } catch (e) {
    rows.push({ file: name, ok: false, code: e.nttCode || ('CRASH: ' + e.message) });
  }
}
console.log(JSON.stringify({ okCount: okCount, totalChars: totalChars, rows: rows }));
"""


def check_visitor_pages(dist: Path):
    """The visitor surface (/character/): zero server-side user data is
    the hard rule, so the rules are about what the page may never do.
    (a) it performs no network write — no POST form, no beacon, no XHR,
    and every fetch call is an explicit GET; it never writes a cookie (a
    cookie rides every request to the static server and the owner's NPM —
    the brief proved that mechanism). (b) it stamps nothing as game data:
    the page carries no data-tier/data-source anywhere; visitor values
    carry data-origin="visitor". (c) the import reader refuses by name —
    and that is behaviour, not a comment: the shipped script runs in node
    over the committed fixture and hostile inputs, and every named
    refusal, the empty-table rule, the absent-section rule, the clear
    path and the zero-write property must hold in the run."""
    page = dist / "character" / "index.html"
    if not page.is_file():
        fail("visitor-page-exists", "the render holds no /character/ page")
    raw = page.read_text()
    if re.search(r"method\s*=\s*[\"']post", raw, re.I):
        fail("visitor-no-network-write", "the visitor page carries a POST form")
    if "sendBeacon" in raw or "XMLHttpRequest" in raw:
        fail("visitor-no-network-write", "the visitor page carries a beacon/XHR write path")
    if "document.cookie" in raw:
        fail("visitor-no-network-write",
             "the visitor page touches document.cookie — a cookie is "
             "transmitted to the static server on every request")
    if raw.count("fetch(") != raw.count("method: 'GET'"):
        fail("visitor-no-network-write",
             "a fetch call on the visitor page is not an explicit GET")
    if "data-tier" in raw or "data-source" in raw:
        fail("visitor-provenance",
             "the visitor page stamps a value with game-data provenance — "
             "visitor state is tier-less and never carries data-tier/data-source")
    if 'data-origin="visitor"' not in raw:
        fail("visitor-provenance",
             "the visitor page never stamps its values data-origin=\"visitor\"")
    scripts = re.findall(r"<script>(.*?)</script>", raw, re.DOTALL)
    script = next((s for s in scripts if "NTT_CHAR" in s), None)
    if script is None:
        fail("visitor-refusals", "the visitor page carries no visitor code to execute")
    check_visitor_behaviour(script, dist)


def check_visitor_behaviour(script: str, dist: Path):
    fixture = REPO / "testing" / "fixtures" / "dumps" / "Notthott-fixture.lua"
    if not fixture.is_file():
        fail("visitor-refusals", "the committed NotthottDB fixture is missing")
    # The positive corpus, pinned as fixtures (t_c17e99b5): a REAL capture
    # whose arrays carry bare boolean/nil elements — the exact shape the
    # shipped reader once refused (4 of 57 captures, the discovery seat's F1) — and the
    # tampered-schema capture, an export block declaring schema 99 (F2).
    # Both are fixtures, not prose: the harness RUNS the reader over them.
    boolean_fixture = REPO / "testing" / "fixtures" / "dumps" / "HermesAddon-boolean-array.lua"
    schema_lie_fixture = REPO / "testing" / "fixtures" / "dumps" / "Notthott-fixture-schema-99.lua"
    if not boolean_fixture.is_file() or not schema_lie_fixture.is_file():
        fail("visitor-refusals",
             "the positive-corpus fixtures (boolean-array capture, "
             "schema-99 tampered capture) are missing")
    names_path = dist / "item-names.json"
    profs_path = dist / "professions.json"
    if not names_path.is_file() or not profs_path.is_file():
        fail("visitor-refusals", "the KB join assets (item-names.json/professions.json) are missing")
    names = json.loads(names_path.read_text())
    # The fixture's item ids are not in its KB, so the join path would never
    # run for them; inject one entry in the shape the renderer emits (name,
    # quality id, quality class, tier word), so the page's mention builder
    # takes the same branch a real joined item takes.
    names = dict(names)
    names["270099"] = {"name": "Magister Cowl", "quality": 2,
                       "class": "q-uncommon", "tier": "Uncommon"}
    want = {
        "imported": ["Douglas-6796", "Elan-6796"],
        "storedKey": True,
        "headerName": True,
        "originStamped": True,
        "noTier": True,
        "profJoined": True,
        "knownItemLinked": True,
        "knownItemMention": True,
        "unknownItemNamed": True,
        "absentSection": True,
        "emptySection": True,
        "cleared": True,
        "badRoot": "dump_unknown_root",
        "notATable": "dump_not_a_table",
        "unparseable": "dump_unparseable",
        "noCharacters": "dump_no_characters",
        "tooManyCharacters": "dump_too_many_characters",
        "tooLarge": "dump_too_large",
        "overCapProjection": "projection_too_large",
        "quota": "storage_quota_exceeded",
        "quotaPreserved": True,
        "booleanArrayImported": ["Douglas-6796"],
        "schemaLie": "export-schema-unsupported",
        "emptyState": True,
        "noWrites": True,
    }
    out = json.loads(run_node_harness(
        VISITOR_HARNESS,
        {"script": script, "fixtureLua": fixture.read_text(),
         "booleanLua": boolean_fixture.read_text(),
         "schemaLieLua": schema_lie_fixture.read_text(),
         "names": names, "profs": json.loads(profs_path.read_text())},
        "visitor-refusals"))
    for field, expect in want.items():
        got = out.get(field)
        if got != expect:
            fail("visitor-refusals",
                 f"the shipped visitor code returned {field}={got!r}, the "
                 f"contract requires {expect!r} — import honesty is "
                 f"behaviour and must be run, not assumed")
    for method in out["fetchMethods"]:
        if method != "GET":
            fail("visitor-no-network-write",
                 f"the visitor surface issued a {method} — the static "
                 f"server takes no writes and the page must never try")


def plant(page_html: str, rule: str) -> str:
    """Each rule's planted defect: the exact lie that rule exists to catch."""
    if rule == "provenance-completeness":
        return page_html.replace(' data-tier="kb"', "", 1)
    if rule == "absence-sentences":
        # B7-era sentences name their field at compile time — scrub one.
        return page_html.replace(
            'data-absent="1">the KB records no item_class for this item</td>',
            'data-absent="1"></td>',
            1,
        )
    if rule == "server-tier-pins":
        return page_html.replace(' data-sha256="', ' data-xsha="', 1)
    if rule == "no-host-paths":
        return page_html.replace("<main", '<main data-leak="/home/ian"', 1)
    if rule == "no-clock":
        return page_html.replace("</main>", "<p>3 days old</p></main>")
    if rule == "escaping":
        return page_html.replace("&lt;v2&gt;", "<v2>")
    if rule == "no-wowhead-citations":
        # The exact pre-removal render: the citation as the renderer used
        # to emit it, stamped like every other row — the lie the removal
        # guard exists to catch.
        built = re.search(r'data-built-at="([^"]+)"', page_html).group(1)
        row = ('<tr><th scope="row">Wowhead</th><td data-field="wowhead" '
               'data-value="https://www.wowhead.com/item=869" '
               'data-source="wow_forever.db/items/869" '
               f'data-built-at="{built}" data-tier="kb" >'
               'https://www.wowhead.com/item=869 <small class="src">'
               'source: wow_forever.db/items/869</small></td></tr>')
        return page_html.replace("</table>", row + "</table>", 1)
    if rule == "npc-vendor-receipt":
        # The exact lie: a vendor row's receipt back to the client build.
        return re.sub(
            r'(<p class="receipt"[^>]*data-verb="The-snapshot-says"'
            r'[^>]*data-tier="snapshot")',
            lambda m: (m.group(1)
                      .replace("The-snapshot-says", "The-game-files-say")
                      .replace('data-tier="snapshot"', 'data-tier="client"')),
            page_html,
            count=1,
        )
    if rule == "visible-source":
        return re.sub(r"KB build [\w.]+", "KB build", page_html)
    if rule == "zone-quests-table":
        # The lie the one-source rule exists to catch: the count row says a
        # different number than the rows the table lists.
        return page_html.replace(
            'data-field="zone_quests" data-value="2"',
            'data-field="zone_quests" data-value="3"',
            1,
        )
    if rule == "zone-quest-links":
        # A row pointing at a quest id this render never produced: a dead
        # click the reader cannot see until they follow it.
        return page_html.replace('href="/quest/705/"', 'href="/quest/999999/"', 1)
    if rule == "zone-quest-bidirectional":
        # The shipped D6 bug: the quest page's Zone row is plain text (or a
        # named absence), so a quest listed on a zone page never links back.
        return page_html.replace('<a href="/zone/14/">Durotar</a>',
                                 'Durotar', 1)
    if rule == "npc-shell":
        # The bug exactly as it shipped: the pre-shell head. No viewport
        # meta, and a bare `<main>` with no landmark id or class.
        return page_html.replace(
            '<meta name="viewport" content="width=device-width, initial-scale=1">\n',
            "", 1,
        ).replace('<main id="main" class="shell-main">', "<main>", 1)
    if rule == "npc-value-visible":
        # The exact shipped bug (t_d376bd8b D1): data-value carries the
        # limited-stock answer, the cell itself renders nothing.
        return page_html.replace(">limited (stockMax 2)</td>", "</td>", 1)
    if rule == "npc-markup-escaped":
        # The other half of D2: a cost-item link escaped into visible text.
        # The anchor is the shared mention now, so match it by its href, not
        # by the pre-component attribute order (which no longer exists).
        return re.sub(
            r'<a\b[^>]*\bhref="/item/868/"[^>]*>.*?</a>',
            "&lt;a href=&quot;/item/868/&quot;&gt;Example Item&lt;/a&gt;",
            page_html, count=1, flags=re.DOTALL,
        )
    if rule == "npc-render":
        # The exact bug: the model block is gone — the page stands where the
        # model belongs and shows nothing, so a reader cannot tell a missing
        # model from a page that forgot to ask for one.
        return re.sub(
            r'<div class="npc-render"[^>]*>.*?</div>', "", page_html,
            count=1, flags=re.S,
        )
    if rule == "render-absence-and-figure":
        # The t_36ad7fcd blind spot: item 870 is an absence-only page;
        # add a warm figure on top. The page must die by name before the
        # absence-only/report-only readers skip it. Item pages pass
        # check_item_pages (the model-state rule lives in item_page_gate),
        # so this reaches _render_absence_page.
        assert "</main>" in page_html, "item 870 has no main close for the figure plant"
        figure = ('<figure class="render"><img class="render-img" '
                  'src="/renders/item/870.png" alt="Item 870" width="320" '
                  'height="320" loading="lazy" decoding="async"></figure>')
        return page_html.replace("</main>", figure + "</main>", 1)
    if rule == "render-absence-evidence":
        # A model/appearance id on the same page: the World DB "Display ids"
        # row (the genuine display/appearance evidence the shipped lie
        # printed two inches below itself). This is the #694 plant, and it
        # now carries that evidence on both kinds — an item's display row is
        # the same World DB row, not a client icon.
        return page_html.replace(
            "</main>",
            '<table><tr><th scope="row">Display ids</th><td>7937</td></tr>'
            "</table></main>", 1)
    if rule == "render-absence-model-row":
        # A page carrying a real ModelResourcesID_0 row must not say the
        # client records no model: the row is the model the sentence denies.
        html = re.sub(
            r'(<p class="render render-none" data-render="absent">).*?(</p>)',
            lambda m: m.group(1)
            + RENDER_ABSENCE_BY_REASON["item"]["no-appearance"] + m.group(2),
            page_html, count=1, flags=re.S)
        return html.replace(
            "</main>",
            '<table><tr><th scope="row">ModelResourcesID_0</th>'
            "<td>12345</td></tr></table></main>", 1)
    if rule == "render-absence-icon-only":
        # The false positive (t_c0f211ae): a client-tier icon fdid is a
        # texture, not a model. An icon-only page carrying the old client
        # sentence is honest when the bake report says the display has no
        # world model — the icon must not be read as model evidence.
        html = re.sub(
            r'(<p class="render render-none" data-render="absent">).*?(</p>)',
            lambda m: m.group(1)
            + RENDER_ABSENCE_BY_REASON["item"]["no-appearance"] + m.group(2),
            page_html, count=1, flags=re.S)
        return html.replace(
            "</main>",
            '<img src="/icon/135009.png" alt="icon" data-icon="135009" '
            'data-tier="client"></main>', 1)
    if rule == "render-absence-no-model":
        # Put the client-has-no-model sentence back on a cold page.
        kind = "item" if "item-card" in page_html else "npc"
        return re.sub(
            r'(<p class="render render-none" data-render="absent">).*?(</p>)',
            lambda m: m.group(1)
            + RENDER_ABSENCE_BY_REASON[kind]["no-appearance"] + m.group(2),
            page_html, count=1, flags=re.S)
    if rule == "render-absence-client-lie":
        # The exact shipped defect (t_a1e7e4df): "The client records no model"
        # on a page that itself carries a client display/appearance id.
        return plant(plant(page_html, "render-absence-no-model"),
                     "render-absence-evidence")
    if rule == "render-absence-data-gap":
        # D3-R1: the client-has-no-model sentence on an NPC whose report why
        # is a no-Creature-row client-table miss ("no Creature row names NPC
        # N") and whose page carries no Display ids / ModelResourcesID_0 /
        # appearance id. The evidence-only rule cannot see it (no id); the
        # report cross-check must refuse it by name. The self-test supplies
        # that report in the gap root's report.json.
        kind = "item" if "item-card" in page_html else "npc"
        return re.sub(
            r'(<p class="render render-none" data-render="absent">).*?(</p>)',
            lambda m: m.group(1)
            + RENDER_ABSENCE_BY_REASON[kind]["no-appearance"] + m.group(2),
            page_html, count=1, flags=re.S)
    if rule == "render-absence-reason":
        # A plausible guess dressed as an answer: prose the resolver's terminal
        # reason can never derive. The worst defect there is, per the card.
        return re.sub(
            r'(<p class="render render-none" data-render="absent">).*?(</p>)',
            lambda m: m.group(1) + "The model is unavailable." + m.group(2),
            page_html, count=1, flags=re.S)
    if rule == "zone-markup-escaped":
        # The exact shipped bug (t_26ad391c D1): the Parent area anchor
        # escaped into visible text on every subzone page.
        return page_html.replace(
            ">none — this is a top-level area (parent id 0)</td></tr>",
            '>&lt;a href=&quot;/zone/12/&quot;&gt;Northshire&lt;/a&gt; '
            "(area 12)</td></tr>",
            1,
        )
    if rule == "relation-table-count":
        # A heading that claims a row count the table does not have.
        return re.sub(r"<h2>Drops \(\d+\)</h2>", "<h2>Drops (99)</h2>",
                      page_html, count=1)
    if rule == "relation-table-internal-links":
        # A relation row that leaves our tree for a host we may not scrape.
        # (Not wowhead.com: the citation rule would claim this plant first.)
        return re.sub(r'href="/item/\d+/"',
                      'href="https://data.example.invalid/item/868"',
                      page_html, count=1)
    if rule == "relation-table-dead-link":
        # A relation row that points at a page this build never rendered.
        return re.sub(r'href="/item/\d+/"', 'href="/item/999999/"',
                      page_html, count=1)
    if rule == "relation-table-empty":
        # A table the store cannot fill, emitted as an empty box.
        return page_html.replace(
            "</main>",
            '<section class="relation-table" data-relation="drops">'
            "<h2>Drops (0)</h2><div class=\"table-wrap\">"
            "<table><thead><tr><th>Item</th></tr></thead><tbody></tbody></table>"
            "</div></section></main>", 1)
    if rule == "relation-table-missing":
        # A relation the store fills, silently dropped from the page.
        return re.sub(
            r'<section class="relation-table" data-relation="rewards">.*?</section>\n?',
            "", page_html, count=1, flags=re.S)
    if rule == "relation-table-invented":
        # A relation the store cannot fill, conjured onto the page.
        return page_html.replace(
            "</main>",
            '<section class="relation-table" data-relation="rewards">'
            '<h3>Rewards (1)</h3><div class="table-wrap"><table><tbody>'
            '<tr><td><a href="/item/868/">Example Item</a></td></tr>'
            "</tbody></table></div></section></main>", 1)
    if rule == "goldens":
        return page_html.replace("</h1>", "tampered</h1>", 1)
    if rule == "spell-provenance-completeness":
        return page_html.replace(' data-tier="kb"', "", 1)
    if rule == "spell-absence-sentences":
        return page_html.replace(
            'data-field="teaching_spell" data-absent="1">the KB names no spell with this id</td>',
            'data-field="teaching_spell" data-absent="1"></td>',
            1,
        )
    if rule == "recipe-lineage-verbatim":
        return page_html.replace('data-lineage-build="1.60.1.70000"', 'data-lineage-build="1.60.1.99999"', 1)
    if rule == "meta-build-not-lineage":
        # Every visible copy: the page's own "Read model built at" line and
        # the shell footer both name the model's build, so a plant that
        # strips one leaves the other vouching — the lie is the build
        # absent from the page entirely while the lineage build stays.
        return re.sub(r"\(KB build [\w.]+\)", "(KB build)", page_html)
    if rule == "kb-by-construction-source":
        # A kb cell whose source is NEITHER a db/table/id row nor a
        # kb-by-construction/<table> name — an invented stamp.
        return page_html.replace('data-source="kb-by-construction/recipe_reagents"', 'data-source="vibes"', 1)
    if rule == "item-route-states":
        # 868 is linked twice (produces and a reagent slot): a lie needs
        # both links dead, or the surviving one papers over the break.
        return page_html.replace('href="/item/868/"', 'href="/item/4242/"')
    if rule == "reagent-list-is-truth":
        # The exact lie: reagent rows conjured out of the KB's claim.
        return page_html.replace(
            '<tr><td colspan="3" class="absent" data-absent="1">the KB records no reagent rows for this recipe</td></tr>',
            '<tr><td data-field="slot" data-value="1" data-source="kb-by-construction/recipe_reagents" data-built-at="2026-11-18T11:06:40Z" data-tier="kb">1</td>'
            '<td data-field="item_name" data-value="Ghost Output" data-source="kb-by-construction/recipe_reagents" data-built-at="2026-11-18T11:06:40Z" data-tier="kb">Ghost Output</td>'
            '<td data-field="count" data-value="1" data-source="kb-by-construction/recipe_reagents" data-built-at="2026-11-18T11:06:40Z" data-tier="kb">1</td></tr>',
            1,
        )
    if rule == "skill-label-distinct":
        return page_html.replace("<th scope=\"row\">Skill tier (KB)</th>", "<th scope=\"row\">Required skill</th>", 1)
    if rule == "quest-provenance-completeness":
        return page_html.replace(' data-tier="kb"', "", 1)
    if rule == "quest-kb-source":
        return page_html.replace(
            'data-source="kb-by-construction/quest_objectives"', 'data-source="vibes"', 1)
    if rule == "quest-tier-pins":
        return page_html.replace(
            'data-source="quests.json/quests/700"',
            'data-source="quests.json/quests/700" data-sha256="' + "a" * 64 + '"', 1)
    if rule == "quest-snapshot-source":
        return page_html.replace(
            'data-source="snapshot/eg-link-output-wowf/1.60.1.70170"',
            'data-source="vibes"', 1)
    if rule == "quest-snapshot-pins":
        return page_html.replace(' data-licence="CC BY 4.0"', "", 1)
    if rule == "quest-tier-shapes":
        return page_html.replace('data-tier="snapshot"', 'data-tier="server"', 1)
    if rule == "quest-absence-sentences":
        return page_html.replace(
            'data-absent="1">the KB records no quest_level for this quest</td>',
            'data-absent="1"></td>', 1)
    if rule == "quest-no-wowhead":
        # The shell owns the `<main>` tag now, so anchor on the page's own
        # `<h1>` — a plant keyed to a template string that moved no-ops and
        # reports green over an unplanted tree.
        return page_html.replace(
            "<h1>",
            '<h1><a href="https://www.wowhead.com/quest=704">w</a>', 1)
    if rule == "quest-visible-source":
        return re.sub(r"KB build [\w.]+", "KB build", page_html)
    if rule == "quest-no-host-paths":
        return page_html.replace("<main", '<main data-leak="/home/ian"', 1)
    if rule == "quest-no-clock":
        return page_html.replace("</main>", "<p>3 days old</p></main>")
    if rule == "quest-snapshot-objective":
        return page_html.replace(
            'data-value="A different client wording of the objective."',
            'data-value="Kill the example beasts and collect their heads."', 1)
    if rule == "quest-stale-quoted":
        return page_html.replace(
            "Kill the example beasts and collect their heads.", "scrubbed")
    if rule == "quest-merge-source":
        return page_html.replace(
            'data-field="quest_xp" data-value="335" '
            'data-source="quests.json/quests/700"',
            'data-field="quest_xp" data-value="335" '
            'data-source="kb-by-construction/quest_detail"', 1)
    if rule == "quest-snapshot-record":
        return re.sub(
            r"<tr><th scope=\"row\">Description</th>.*?</tr>",
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "quest-provided-links":
        # Strip the trailing slash: still a dead in-page link to the exact
        # row, but not a shape the relation gate's dead-link rule owns.
        return page_html.replace('href="/item/870/"', 'href="/item/870"')
    if rule == "quest-reward-routes":
        return page_html.replace('href="/item/869/"', 'href="/item/869"')
    if rule == "quest-objective-routes":
        return page_html.replace('href="/item/868/"', 'href="/item/868"')
    if rule == "quest-chain-routes":
        return page_html.replace('href="/quest/701/"', 'href="/quest/9999/"')
    if rule == "quest-zero-is-answer":
        return page_html.replace(
            'data-field="quest_xp" data-value="0"',
            'data-field="quest_xp" data-value="1"', 1)
    if rule == "quest-no-detail-absent":
        return page_html.replace(
            'data-field="quest_xp" data-absent="1"',
            'data-field="quest_xp" data-absent="0"', 1)
    if rule == "quest-escaping":
        return page_html.replace("&lt;v2&gt;", "<v2>")
    if rule == "quest-item-mentions":
        # D2's exact shipped defect: the "Starts with" cell prints the item
        # name in default ink, with no bracket, no tier class, no tooltip.
        planted, n = re.subn(
            r'<a class="item-link" href="/item/868/"[^>]*>'
            r'<span class="q-epic">\[Example Item\]</span></a>',
            "Example Item", page_html, count=1)
        assert n == 1, "quest 706 carries no item-link mention to strip"
        return planted
    if rule == "search-pending-banner":
        # The exact t_cee8e178 regression: the slice-only note renders the
        # moment the slice lands while /search.json is still in flight.
        # The pending harness must refuse on both pages.
        return page_html.replace(
            "if (loaded || fullPending || (!bootLoaded && !fullFailed)) { n.hidden = true;",
            "if (loaded || (!bootLoaded && !fullFailed)) { n.hidden = true;", 1)
    if rule == "search-pending-zero":
        # The same false claim in the shell's zero-state sentence while the
        # full is still in flight.
        return page_html.replace(
            "'the full index is still loading here'",
            "'the full index did not load here'", 1)
    if rule == "zone-heading":
        # The D2 lie: the heading drops the qualifier its duplicated name
        # needs, so the page greets the visitor with the same bare name as
        # the real zone (`t_26ca7b7a`).
        return re.sub(
            r'(<h1 data-entity-id="1414">)[^<]*(</h1>)',
            r"\1Durotar\2", page_html, count=1)
    if rule == "zone-stub-label":
        # The D2 lie: a page with no quests loses its stub sentence and reads
        # like a populated zone.
        return re.sub(
            r'<p class="absent" data-field="zone_stub"[^>]*>.*?</p>\n',
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "shell-omnibar":
        # The shipped defect, exactly: a masthead with nav links and no
        # input — the result page the owner landed on.
        return page_html.replace(OMNIBAR_FORM_OPEN
                                 + '<input id="omnibar" name="q" type="search" '
                                   'placeholder="Search or ask" autocomplete="off" '
                                   'aria-label="Search or ask"></form>', "", 1)
    if rule == "shell-nav-links":
        # The owner's two buttons as they shipped: masthead anchors named
        # exactly Search and Ask, competing with the bar.
        return page_html.replace(
            "</nav>",
            '</nav><a href="/search/">Search</a> <a href="/ask/">Ask</a>', 1)
    if rule == "shell-omnibar-double":
        # A second bar on the page that already carries one — the duplicate
        # the search shell's masthead swap exists to avoid.
        return page_html.replace(
            '<div id="results"></div>',
            '<div id="results"></div>' + OMNIBAR_FORM_OPEN
            + '<input id="omnibar" name="q" type="search" '
              'placeholder="Search or ask" autocomplete="off" '
              'aria-label="Search or ask"></form>', 1)
    if rule == "shell-omnibar-coverage":
        # The pre-shell template, exactly: a spell/quest page rendered with
        # content and no masthead (no nav, no bar, no viewport meta). The
        # bare template the owner found on 38,274 pages must die by name —
        # these kinds carry the shell now, so "no masthead" is a defect.
        return MASTHEAD_HEADER_RE.sub("", page_html, count=1)
    raise AssertionError(rule)


plants_run: list = []


def declared_refuse_sites(targets_count: int) -> int:
    """The declared plant count, derived from the SOURCE, never from the
    run (t_9ef4be5a): the targets loop contributes one refusal per
    target, and every refuse() call site outside any loop in self_test
    contributes one. The summary line asserts the executed count against
    this figure, so a hand-bumped count — or a refuse() site that does
    not execute — fails red instead of printing a lie over exit 0.
    Scope note: removing a plant keeps both sides equal and stays green
    (the printed line is still true); this assert protects the truth of
    the count, not the breadth of coverage (the discovery seat, t_21f26b57 control E)."""
    tree = ast.parse(Path(__file__).read_text())
    fn = next(n for n in ast.walk(tree)
              if isinstance(n, ast.FunctionDef) and n.name == "self_test")
    loop_bodies = {id(n) for loop in (n for n in ast.walk(fn)
                                      if isinstance(n, ast.For))
                   for n in ast.walk(loop)}
    sites = [n for n in ast.walk(fn)
             if isinstance(n, ast.Call) and isinstance(n.func, ast.Name)
             and n.func.id == "refuse"]
    outside = sum(1 for s in sites if id(s) not in loop_bodies)
    return targets_count + outside


def refuse(check, label):
    """Run the gate over the planted tree; the named check must die red."""
    code = subprocess.run(
        [sys.executable, str(Path(__file__).resolve()), "--from-self-test"],
        capture_output=True,
        text=True,
    )
    if f"FAIL {check}:" not in code.stdout + code.stderr:
        print(f"PAGE_GATE SELF-TEST FAIL: planted {label} did not turn the gate red")
        sys.exit(1)
    print(f"planted {label}: refused by name")
    plants_run.append(label)


def allow(label):
    """Positive control: an honest planted page must stay GREEN.

    A refusal gate that cannot be told apart from a broken gate is not a
    gate. These plants carry a real terminal-reason sentence ON a page that
    also carries a client display/appearance id — the case the D3 rule must
    pass while it refuses the client-has-no-model lie.
    """
    code = subprocess.run(
        [sys.executable, str(Path(__file__).resolve()), "--from-self-test"],
        capture_output=True,
        text=True,
    )
    if code.returncode != 0:
        print(f"PAGE_GATE SELF-TEST FAIL: planted {label} (honest refusal) "
              "must stay green, but the gate refused it:")
        print(code.stdout + code.stderr)
        sys.exit(1)
    print(f"planted {label}: honest refusal stayed green")


def self_test(dist: Path):
    """Each planted defect must turn its named check red — else the gate lies."""
    item_dir = dist / "item"
    spell_dir = dist / "spell"
    quest_dir = dist / "quest"
    npc_dir = dist / "npc"
    zone_dir = dist / "zone"

    # Clean-room rule: the baseline must be green BEFORE any plant. If the
    # freshly rendered tree is already red, whatever is being read is
    # leftover state, not this run's plants — refuse by name instead of
    # misreporting a verdict about residue as a verdict about a plant
    # (observed during the #539 merge: an interrupted self-test's residue
    # flipped the next run's verdict).
    baseline = subprocess.run(
        [sys.executable, str(Path(__file__).resolve()), "--from-self-test"],
        capture_output=True, text=True,
    )
    if baseline.returncode != 0:
        print("PAGE_GATE SELF-TEST FAIL: stale-plant-residue — the freshly "
              "rendered tree is red before any plant was applied; refusing "
              "to plant (the verdict below is about leftover state, not "
              "this run's defects):")
        print(baseline.stdout + baseline.stderr)
        sys.exit(1)

    # Each defect goes into a page that actually carries that shape:
    # 872 is fully answered (provenance/server pins), 870 has real absences,
    # 874 carries the hostile name, 500 is the complete recipe, 501 the
    # all-NULL recipe, 502 the claim-vs-list trap, 505 the hostile spell;
    # quests: 700 the complete ranked record, 701 the all-NULL row, 703 the
    # recorded zero, 704 the hostile title with no detail, 705 the routes.
    targets = {
        "provenance-completeness": item_dir / "872/index.html",
        "absence-sentences": item_dir / "870/index.html",
        "server-tier-pins": item_dir / "872/index.html",
        "no-host-paths": item_dir / "872/index.html",
        "no-clock": item_dir / "872/index.html",
        "escaping": item_dir / "874/index.html",
        "visible-source": item_dir / "872/index.html",
        # t_0f5749e6: the citations are gone outright — a page that grows
        # one back (the exact pre-removal render) must die by name.
        "no-wowhead-citations": item_dir / "869/index.html",
        "spell-provenance-completeness": spell_dir / "501/index.html",
        "spell-absence-sentences": spell_dir / "501/index.html",
        "recipe-lineage-verbatim": spell_dir / "500/index.html",
        "meta-build-not-lineage": spell_dir / "500/index.html",
        "kb-by-construction-source": spell_dir / "501/index.html",
        "item-route-states": spell_dir / "500/index.html",
        "reagent-list-is-truth": spell_dir / "502/index.html",
        "skill-label-distinct": spell_dir / "500/index.html",
        # The quest-page slice's rules (CAPABILITIES row 3).
        "quest-provenance-completeness": quest_dir / "705/index.html",
        "quest-kb-source": quest_dir / "705/index.html",
        "quest-tier-pins": quest_dir / "700/index.html",
        "quest-snapshot-source": quest_dir / "700/index.html",
        "quest-snapshot-pins": quest_dir / "700/index.html",
        "quest-tier-shapes": quest_dir / "700/index.html",
        "quest-absence-sentences": quest_dir / "701/index.html",
        "quest-no-wowhead": quest_dir / "704/index.html",
        "quest-visible-source": quest_dir / "700/index.html",
        "quest-no-host-paths": quest_dir / "700/index.html",
        "quest-no-clock": quest_dir / "700/index.html",
        "quest-snapshot-objective": quest_dir / "700/index.html",
        "quest-stale-quoted": quest_dir / "700/index.html",
        "quest-merge-source": quest_dir / "700/index.html",
        "quest-snapshot-record": quest_dir / "700/index.html",
        "quest-provided-links": quest_dir / "700/index.html",
        "quest-reward-routes": quest_dir / "700/index.html",
        "quest-objective-routes": quest_dir / "705/index.html",
        "quest-chain-routes": quest_dir / "700/index.html",
        "quest-zero-is-answer": quest_dir / "703/index.html",
        "quest-no-detail-absent": quest_dir / "704/index.html",
        "quest-escaping": quest_dir / "704/index.html",
        # D2's mechanism: quest 706 names an item as its giver and another
        # as its finisher, so a bare identity cell must die by name here.
        "quest-item-mentions": quest_dir / "706/index.html",
        # The NPC slice's receipt rule: the fixture NPC 1 carries vendor
        # entries, so its snapshot receipt can be planted back to client.
        "npc-vendor-receipt": npc_dir / "1/index.html",
        # The shell rule (t_aae33b29): the bare-head template the NPC pages
        # shipped on must die by name.
        "npc-shell": npc_dir / "1/index.html",
        # The value-visible rule (t_d376bd8b D1): npc 1's vendor table is
        # where the blank "Special" cell shipped.
        "npc-value-visible": npc_dir / "1/index.html",
        # The escaped-markup rule (t_d376bd8b D2): npc 1 carries the only
        # links a vendor/identity cell prints.
        "npc-markup-escaped": npc_dir / "1/index.html",
        # The relation component's rules: npc 1 carries all four NPC
        # relations, quest 705 a filled Rewards table and quest 703 the
        # store's honest zero.
        "relation-table-count": npc_dir / "1/index.html",
        "relation-table-internal-links": npc_dir / "1/index.html",
        "relation-table-dead-link": npc_dir / "1/index.html",
        "relation-table-empty": npc_dir / "1/index.html",
        "relation-table-missing": quest_dir / "705/index.html",
        "relation-table-invented": quest_dir / "703/index.html",
        # The model-block rule (t_24fd549c): npc 2 is a cold page (no bake),
        # so its absence sentence is the block that plant removes.
        "npc-render": npc_dir / "2/index.html",
        # The report-cross-check blind spot: a warm figure plus an absence
        # must die by name, not be skipped by either absence-only reader.
        # Item 870 passes check_item_pages, so this reaches the
        # absence-only reader in check_render_absence_reason.
        "render-absence-and-figure": item_dir / "870/index.html",
        # The absence reason (t_a1e7e4df): a guessed sentence, and the exact
        # shipped lie on a page carrying a client-recorded icon fdid.
        "render-absence-reason": item_dir / "870/index.html",
        "render-absence-client-lie": item_dir / "870/index.html",
        # The zone variant (t_26ad391c D1): the parent cell must print its
        # anchor as HTML, never as escaped text.
        "zone-markup-escaped": zone_dir / "12/index.html",
        # The zone quest table (t_267078f7): fixture zone 14 (Durotar) lists
        # its two quests, so a count row that disagrees with the rows, or a
        # row linking to a quest page this render does not have, must fail
        # by name.
        "zone-quests-table": zone_dir / "14/index.html",
        "zone-quest-links": zone_dir / "14/index.html",
        # D6: the quest page's Zone link is the other half of that trip; a
        # plain name where the anchor belongs must die by name.
        "zone-quest-bidirectional": quest_dir / "705/index.html",
        # The duplicate-name surface (`t_26ca7b7a` D2): fixture zone 1414
        # repeats Durotar's name and carries no quests, so its heading must
        # keep the qualifier and its page must keep the stub sentence.
        "zone-heading": zone_dir / "1414/index.html",
        "zone-stub-label": zone_dir / "1414/index.html",
        # The shell's one omnibar (t_9bd162ea): the shipped defect (nav links
        # and no bar), the owner's two buttons back in the masthead, and a
        # second bar on the page that already carries one.
        "shell-omnibar": item_dir / "872/index.html",
        "shell-nav-links": item_dir / "872/index.html",
        "shell-omnibar-double": dist / "search" / "index.html",
        # The quest+spell shell rollout (t_8ffb64fe): both kinds left the
        # exemption set, so the pre-shell bare template — content, no
        # masthead, no bar — must die by name on a spell page.
        "shell-omnibar-coverage": spell_dir / "500/index.html",
    }
    # escaping plants on the hostile SPELL page too — one rule, both shapes.
    escaping_spell = spell_dir / "505/index.html"
    pristine = {p: p.read_text() for p in set(targets.values())}
    pristine[escaping_spell] = escaping_spell.read_text()
    for rule, page_path in targets.items():
        # Restore-before-plant: every plant is written over the pristine
        # bytes, so the cycle is idempotent — no order, no prior state,
        # changes the verdict.
        page_path.write_text(pristine[page_path])
        page_path.write_text(plant(pristine[page_path], rule))
        refuse(rule, rule)
        page_path.write_text(pristine[page_path])

    # ---- the absence-reason rule (t_a1e7e4df) ----
    # The shipped lie on the NPC kind too: npc 2 carries an injected World DB
    # "Display ids" row (the exact display-row contradiction) AND says the client
    # records no model.
    npc_absence = npc_dir / "2/index.html"
    npc_absence.write_text(plant(pristine[npc_absence],
                                 "render-absence-client-lie"))
    refuse("render-absence-client-lie", "render-absence-client-lie (npc)")
    npc_absence.write_text(pristine[npc_absence])
    # The false positive (t_c0f211ae): an icon-only page carrying the old
    # client sentence must stay green. A client-tier icon fdid is a texture,
    # not a model; the page is honest when the report says the display has no
    # world model. This is the negative control for the narrowed trigger —
    # the same sentence and icon as the refusal, minus the model/appearance
    # row that makes it a lie.
    icon_page = item_dir / "870/index.html"
    icon_page.write_text(plant(pristine[icon_page],
                              "render-absence-icon-only"))
    allow("render-absence-client-lie (icon-only, t_c0f211ae)")
    icon_page.write_text(pristine[icon_page])
    # The positive control for the narrowed trigger: a real ModelResourcesID_0
    # row plus the client sentence is still a lie, and the rule must die by
    # the model evidence, not the icon. Same page, same sentence, one row
    # more — the row is what makes it a refusal.
    model_row_page = item_dir / "870/index.html"
    model_row_page.write_text(plant(pristine[model_row_page],
                                   "render-absence-model-row"))
    refuse("render-absence-client-lie",
           "render-absence-model-row (ModelResourcesID_0, t_c0f211ae)")
    model_row_page.write_text(pristine[model_row_page])

    # ---- D3-R1: a no-Creature-row why must never print the client sentence ----
    # The fixture is cold (no report), so build a root that carries the
    # report entry the real bake has for an NPC with no Creature row. The
    # page carries the client sentence and no HTML model id — the exact
    # 15,123-id no-Creature-row shape (join-diagnostic.json), which the
    # evidence-only rule cannot see (that is the gate gap). The report
    # cross-check must refuse it by name, and the honest page (the fixture's
    # own cold sentence, or the client-table no-row sentence when rendered
    # from the report) must stay green: the refusal is about the sentence,
    # not about the page being old.
    root = Path(os.environ[ROOT_ENV])
    gap_root = root / "gap"
    gap_root.mkdir()
    shutil.copytree(dist, gap_root / "dist")
    shutil.copy(root / "expected.json", gap_root / "expected.json")
    (gap_root / "report.json").write_text(json.dumps({
        "entities": {"npc/2": {"entity": "npc/2", "state": "refused",
                               "why": "no Creature row names NPC 2"}}}))
    npc_gap_page = gap_root / "dist" / "npc" / "2" / "index.html"
    npc_gap_page.write_text(
        plant(pristine[npc_dir / "2" / "index.html"],
              "render-absence-data-gap"))
    os.environ[ROOT_ENV] = str(gap_root)
    refuse("render-absence-data-gap",
           "render-absence-data-gap (npc 2, report why 'no Creature row')")
    os.environ[ROOT_ENV] = str(root)
    # Positive controls: BOTH refusal classes on BOTH kinds, each on a page
    # that also carries a model/appearance id. These must stay green
    # — an honest refusal is a pass, not a defect.
    refusal_pages = (("item", item_dir / "870/index.html"),
                     ("npc", npc_dir / "2/index.html"))
    for cls in ("texture-refusal", "missing-bytes"):
        for kind, page_path in refusal_pages:
            raw = re.sub(
                r'(<p class="render render-none" data-render="absent">).*?(</p>)',
                lambda m: m.group(1)
                + RENDER_ABSENCE_BY_REASON[kind][cls] + m.group(2),
                pristine[page_path], count=1, flags=re.S)
            page_path.write_text(plant(raw, "render-absence-evidence"))
            allow(f"render-absence-reason ({kind}, {cls})")
            page_path.write_text(pristine[page_path])

    # The same rollout on a quest page (t_8ffb64fe): the masthead is there
    # and the bar is gone — the per-page input rule must reach the kinds
    # that shipped without a shell, not just the ones that always had one.
    quest_shell = quest_dir / "700" / "index.html"
    quest_shell_pristine = quest_shell.read_text()
    quest_shell.write_text(plant(quest_shell_pristine, "shell-omnibar"))
    refuse("shell-omnibar", "shell-omnibar (quest page masthead bar removed)")
    quest_shell.write_text(quest_shell_pristine)

    # ---- the visitor surface rules ----
    visitor = dist / "character" / "index.html"
    pristine_visitor = visitor.read_text()
    # visitor-page-exists: the page must exist to be caught, then die.
    shutil.rmtree(dist / "character")
    refuse("visitor-page-exists", "visitor-page-exists")
    visitor.parent.mkdir(parents=True, exist_ok=True)
    # visitor-no-network-write #1: a conjured POST fetch rides in and dies.
    visitor.write_text(pristine_visitor.replace(
        "var NTT_CHAR = (function () {",
        "fetch('/probe', { method: 'POST' });\nvar NTT_CHAR = (function () {", 1))
    refuse("visitor-no-network-write", "visitor-no-network-write (POST fetch)")
    # visitor-no-network-write #2: a cookie write — the exact mechanism the
    # discovery brief proved transmits state to the server on every request.
    visitor.write_text(pristine_visitor.replace(
        "var NTT_CHAR = (function () {",
        "document.cookie = 'notthott_probe=1';\nvar NTT_CHAR = (function () {", 1))
    refuse("visitor-no-network-write", "visitor-no-network-write (cookie)")
    # visitor-provenance #1: a visitor value stamped as a game-data tier —
    # the exact lie the tier-less rule exists to catch.
    visitor.write_text(pristine_visitor.replace(
        'data-origin="visitor"', 'data-tier="client"', 1))
    refuse("visitor-provenance", "visitor-provenance (tier stamp)")
    # visitor-provenance #2: the visitor stamp is gone entirely — values
    # render with no origin at all.
    visitor.write_text(pristine_visitor.replace('data-origin="visitor"', ""))
    refuse("visitor-provenance", "visitor-provenance (stamp removed)")
    # visitor-refusals: the root-global check is dropped — any dump opens,
    # and the named refusal dies with it. The behavioural harness must
    # notice (a sentence check would not: the rest of the reader is honest).
    # The shipped reader accepts three roots (NotthottAddonDB, HermesAddonDB,
    # NotthottDB); the plant must name the check that is actually there, or
    # the plant is a no-op and the gate would pass a dropped check.
    visitor.write_text(pristine_visitor.replace(
        "if (root !== 'NotthottAddonDB' && root !== 'HermesAddonDB' && "
        "root !== 'NotthottDB') {",
        "if (false) {", 1))
    refuse("visitor-refusals", "visitor-refusals (root check dropped)")
    visitor.write_text(pristine_visitor)
    # visitor-refusals #2 (t_c17e99b5 F2): the export-schema gate is
    # dropped — a fabricated export block (schema 99) renders its own
    # header over the real full-dump character, silently. The harness's
    # schemaLie check must catch the lie by name.
    visitor.write_text(pristine_visitor.replace(
        "if (exRoot && exRoot.schema !== 3) {",
        "if (false) {", 1))
    refuse("visitor-refusals", "visitor-refusals (schema gate dropped)")
    visitor.write_text(pristine_visitor)
    # visitor-refusals #3 (t_c17e99b5 F1): the reader stops parsing bare
    # boolean/nil ARRAY elements — the exact regression that refused 4 of
    # the 57 real captures. The pinned HermesAddon-boolean-array fixture
    # then refuses dump_unparseable and the harness goes red by name.
    visitor.write_text(pristine_visitor.replace(
        "if (text.startsWith('false', i)) { i += 5; return false; }",
        "if (false) { }", 1))
    refuse("visitor-refusals", "visitor-refusals (boolean element dropped)")
    visitor.write_text(pristine_visitor)

    # ---- the positive corpus, at full scale (host-local; t_c17e99b5) ----
    # The 57 real captures live on the operator's host, not in git. When
    # they are present, the shipped reader must import EVERY one of them —
    # 0 refusals, every character projected. The committed fixtures above
    # carry the check where the corpus cannot reach (CI); this run proves
    # the whole corpus on the host that holds it.
    corpus_dir = Path(os.environ.get(
        "NOTTHOTT_CAPTURE_CORPUS",
        str(Path.home() / ".hermes" / "attachments")))
    if corpus_dir.is_dir():
        captures = sorted(corpus_dir.glob("HermesAddon*.lua"))
        if len(captures) < 50:
            fail("visitor-corpus",
                 f"the capture corpus holds {len(captures)} HermesAddon "
                 "dumps, fewer than the 57 the format contract is grounded "
                 "against — the pin shrank or the corpus moved")
        visitor_scripts = re.findall(r"<script>(.*?)</script>",
                                     pristine_visitor, re.DOTALL)
        corpus_script = next((s for s in visitor_scripts
                              if "NTT_CHAR" in s), None)
        if corpus_script is None:
            fail("visitor-corpus", "the visitor page carries no reader")
        payload_files = [[c.name, c.read_text(encoding="utf-8")]
                         for c in captures]
        corpus = json.loads(run_node_harness(
            CORPUS_HARNESS, {"script": corpus_script,
                             "files": payload_files},
            "visitor-corpus"))
        refused = [r for r in corpus["rows"] if not r["ok"]]
        if refused:
            fail("visitor-corpus",
                 f"{len(refused)} of {len(captures)} real captures refuse "
                 "in the shipped reader: "
                 + ", ".join(f"{r['file']}={r['code']}" for r in refused[:8])
                 + " — every capture the format contract is grounded "
                 "against must import")
        if corpus["okCount"] != len(captures):
            fail("visitor-corpus",
                 f"the corpus harness imported {corpus['okCount']} of "
                 f"{len(captures)} captures — a silent shortfall is still "
                 "a refusal")
        print(f"positive corpus: {corpus['okCount']}/{len(captures)} real "
              f"captures import, {corpus['totalChars']} characters, "
              "0 refusals")
    else:
        print("positive corpus: host corpus not present — the committed "
              "boolean-array and schema-99 fixtures carry the check")

    # spell-page-count: a page for 506 must exist to be caught, then die.
    ghost = spell_dir / "506"
    ghost.mkdir()
    (ghost / "index.html").write_text("<main>must not exist</main>")
    refuse("spell-page-count", "spell-page-count")
    shutil.rmtree(ghost)
    # quest-page-count: a page the model's named quests do not include.
    ghost = quest_dir / "999"
    ghost.mkdir()
    (ghost / "index.html").write_text("<main>must not exist</main>")
    refuse("quest-page-count", "quest-page-count")
    shutil.rmtree(ghost)
    # npc-page-count: a page the model's named roster rows do not include.
    ghost = dist / "npc" / "999"
    ghost.mkdir(parents=True)
    (ghost / "index.html").write_text("<main>must not exist</main>")
    refuse("npc-page-count", "npc-page-count")
    shutil.rmtree(ghost)
    # escaping, spell flavour: the same rule catches the hostile spell name.
    escaping_spell.write_text(plant(pristine[escaping_spell], "escaping"))
    refuse("escaping", "escaping (spell 505)")
    escaping_spell.write_text(pristine[escaping_spell])

    # The search rules, grown with the search capability. Each plant is the
    # exact lie its rule exists to catch.
    # (json is a module-level import; the corpus check above uses it.)
    search_path = dist / "search.json"
    pristine_search = search_path.read_text()

    # search-suggest #1: the index loses its first row — no longer the
    # model's FTS-joined set.
    search_path.write_text(json.dumps(json.loads(pristine_search)[1:]))
    refuse("search-suggest", "search-suggest (dropped row)")

    # search-suggest #2: an NPC row whose page this render never emitted —
    # since row 4 the npc kind is legal on the index, so the lie is no
    # longer "an npc row at all" but one linking a page that does not
    # exist. The row sits in its CORRECT kind slot (between the quests
    # and the spells) and names /npc/999/, which no render of this model
    # wrote: the no-such-page rule must catch it, not the kind clause.
    planted = json.loads(pristine_search)
    npc_row = dict(planted[0])
    npc_row.update({"kind": "npc", "id": 1, "name": "Injected NPC", "url": "/npc/1/"})
    # The row must sit in its CORRECT kind slot (between the quests and the
    # spells): an appended row dies at the kind-order check before the
    # no-page-surface clause can speak — the discovery seat's live proof (t_ee044337):
    # with the row appended, a merge that dropped the clause went green.
    first_spell = next(i for i, r in enumerate(planted) if r["kind"] == "spell")
    planted.insert(first_spell, npc_row)
    search_path.write_text(json.dumps(planted))
    refuse("search-suggest", "search-suggest (npc url)")
    search_path.write_text(pristine_search)

    # Second lie: an npc row naming a page the model does not emit (999),
    # in the same correct slot — the no-page-surface clause must catch it,
    # not the kind clause.
    planted = json.loads(pristine_search)
    ghost = dict(planted[0])
    ghost.update({"kind": "npc", "id": 999, "name": "Injected NPC", "url": "/npc/999/"})
    first_spell = next(i for i, r in enumerate(planted) if r["kind"] == "spell")
    planted.insert(first_spell, ghost)
    search_path.write_text(json.dumps(planted))
    refuse("search-suggest", "search-suggest (npc ghost url)")
    search_path.write_text(pristine_search)

    # search-suggest #3: an entry's url is nulled — the exact lie the
    # no-stranded-click rule exists to catch.
    planted = json.loads(pristine_search)
    planted[0]["url"] = None
    search_path.write_text(json.dumps(planted))
    refuse("search-suggest", "search-suggest (nulled url)")
    search_path.write_text(pristine_search)

    # search-suggest #4: the D1 class — the cross-kind name swap. Swapping
    # the source tables keeps every id, row count and kind honest; only
    # the NAMES lie. The rule compares (id, name) pairs per kind, so a
    # swapped name dies even when ids and row counts are untouched.
    planted = json.loads(pristine_search)
    items = [e for e in planted if e["kind"] == "item"]
    spells = [e for e in planted if e["kind"] == "spell"]
    items[0]["name"], spells[0]["name"] = spells[0]["name"], items[0]["name"]
    search_path.write_text(json.dumps(planted))
    refuse("search-suggest", "search-suggest (cross-kind name swap)")
    search_path.write_text(pristine_search)

    # zone-name-collision: the D2 lie — a duplicated AreaTable name reaches
    # the index unqualified, leaving the visitor a coin flip between the real
    # zone and the stub.
    planted = json.loads(pristine_search)
    zone_rows = [e for e in planted if e["kind"] == "zone"]
    assert len(zone_rows) >= 2, "the fixture index carries too few zone rows to plant a collision"
    zone_rows[-1]["name"] = zone_rows[-2]["name"]
    search_path.write_text(json.dumps(planted))
    refuse("zone-name-collision", "zone-name-collision (two identical zone rows)")
    search_path.write_text(pristine_search)

    # zone-placeholder-name: the D2 lie — the client's own non-place sentinel
    # rides the index as if it named a place.
    planted = json.loads(pristine_search)
    zone_rows = [e for e in planted if e["kind"] == "zone"]
    zone_rows[-1]["name"] = "***On Map Dungeon***"
    search_path.write_text(json.dumps(planted))
    refuse("zone-placeholder-name", "zone-placeholder-name")
    search_path.write_text(pristine_search)

    # The shared core ships as ONE asset both pages link hash-pinned
    # (t_dc09d6e8), so a core plant mutates the asset and re-pins both
    # pages to its new bytes. Re-pinning matters: a stale pin would refuse
    # on the hash rule first and the plant would not prove the rule it is
    # named for (the page literals these plants used to edit are gone).
    core_path = dist / "js" / "search-core.js"
    pristine_core = core_path.read_text()
    core_pin = re.compile(r"/js/search-core\.js\?v=[0-9a-f]{16}")

    def pin_core_pages(digest: str) -> None:
        for page in (dist / "index.html", dist / "search" / "index.html"):
            page.write_text(core_pin.sub(
                f"/js/search-core.js?v={digest}", page.read_text()))

    def plant_core(mutate):
        new = mutate(pristine_core)
        assert new != pristine_core, "the core plant did not apply"
        core_path.write_text(new)
        pin_core_pages(hashlib.sha256(new.encode()).hexdigest()[:16])
        return new

    def restore_core() -> None:
        core_path.write_text(pristine_core)
        pin_core_pages(hashlib.sha256(pristine_core.encode()).hexdigest()[:16])

    # search-floor: the trigram floor quietly drops to 2 — a term the index
    # can never match, served as if it were searchable. The floor lives in
    # the /js/search-core.js asset both pages link (t_dc09d6e8), so the
    # plant mutates the asset and re-pins the pages to its new bytes: a
    # stale pin must not be what turns the gate red, or the plant would not
    # prove the rule it is named for.
    plant_core(lambda c: c.replace("MIN_TERM = 3", "MIN_TERM = 2", 1))
    refuse("search-floor", "search-floor")
    restore_core()

    # The search shell's own app copy — the floor sentence, the zero state,
    # the ask handoff, the loaded window — is still page-inline; only the
    # core (floor constant + ranking + row renderers) moved to the asset.
    shell = dist / "search" / "index.html"
    pristine_shell = shell.read_text()

    # search-floor #2: the false reason is back — the floor claimed the
    # term cannot match, while the client is a substring scan and 'th'
    # alone matches thousands of names. The floor is usefulness, and the
    # sentence must say so.
    shell.write_text(pristine_shell.replace(
        "is too short to be useful", "is too short to match anything", 1))
    refuse("search-floor", "search-floor (false reason)")
    shell.write_text(pristine_shell)

    # search-degraded-zero: the bounded slice is loaded, fetch never ran,
    # and the zero state still claims the name is not in the KB — for a
    # name the full index holds hundreds of times. The slice answers
    # "not found here", never absence.
    shell.write_text(pristine_shell.replace(
        "so this is not a full answer", "so this name is not in the KB", 1))
    # The qualified-zero plant dies by the behaviour check, not the old
    # sentence grep: the page says "this name is not in the KB" while the
    # slice is loaded, and search-zero-state is the rule that executes it.
    refuse("search-zero-state", "search-degraded-zero (qualified zero claimed absence)")
    shell.write_text(pristine_shell)

    # search-zero-state: the qualification keys on the bootstrap window
    # instead of what loaded — the exact lie that shipped on the #524
    # merge head (dcca1d1): on the real corpus the window never equals
    # the index, so AFTER fetch delivered every row the pane still said
    # "the full index did not load here". Both states carry honest-
    # looking words, so only the executed shell can catch it.
    shell.write_text(pristine_shell.replace(
        "var whole = loaded || (INDEX.total > 0 && INDEX.top.length >= INDEX.total);",
        "var whole = INDEX.total <= INDEX.top.length;", 1))
    refuse("search-zero-state", "search-zero-state (window-keyed)")
    shell.write_text(pristine_shell)

    # search-zero-state #2: the loaded flag is set but the fetched rows
    # are discarded — every miss probe still gets an honest-looking
    # 'not in the KB', while a real name the index holds gets a false
    # absence (t_892ffcb1: the exact residual the discovery seat's real-scale run
    # named). Only a hit probe after load can catch it.
    shell.write_text(pristine_shell.replace(
        "current = j; loaded = true;", "current = []; loaded = true;", 1))
    refuse("search-zero-state", "search-zero-state (discarded index)")
    shell.write_text(pristine_shell)

    # search-ask-handoff (t_a7b61943 D2): the shipped dead end — the zero
    # state's ask door drops what the visitor typed, so the question has to
    # be retyped at the one surface that can answer it. The plant restores
    # the bare href on every state that carries it.
    shell.write_text(pristine_shell.replace(
        "' + askHref + '", "' + '/ask/' + '"))
    refuse("search-ask-handoff", "search-ask-handoff (bare ask link)")
    shell.write_text(pristine_shell)

    # search-inline: the index is an asset, never page data — a page that
    # carries the inline `var INDEX` object (the shared block the size
    # gate used to lease) must die.
    landing = dist / "index.html"
    pristine_landing = landing.read_text()
    landing.write_text(pristine_landing.replace(
        "var INDEX = {total: 0, top: []};",
        'var INDEX = {"total": 91, "top": []};', 1))
    refuse("search-inline", "search-inline (inline index data)")
    landing.write_text(pristine_landing)

    # search-inline #2: the bootstrap fetch loses its cache-busting hash —
    # a URL that does not name its bytes is a stale promise wearing a 200.
    landing.write_text(pristine_landing.replace(
        "/js/search-index.json?v=", "/js/search-index.json?x=", 1))
    refuse("search-inline", "search-inline (unstamped asset URL)")
    landing.write_text(pristine_landing)

    # search-inline #3: the asset itself is tampered — the page promises
    # the bounded prefix, the asset carries an inflated one. The rule
    # reads the asset, so a literal page check cannot paper over it.
    asset = dist / "js" / "search-index.json"
    pristine_asset = asset.read_text()
    planted_boot = json.loads(pristine_asset)
    planted_boot["top"] = planted_boot["top"] + [planted_boot["top"][0]]
    asset.write_text(json.dumps(planted_boot))
    refuse("search-inline", "search-inline (tampered asset)")
    asset.write_text(pristine_asset)

    # landing-viewport (t_a7b61943 D4): the pre-mobile front door exactly as
    # it shipped — no viewport meta, so a 390px phone lays the landing out at
    # 980px and the bar renders at ~7px. Stripped, not reworded.
    landing.write_text(pristine_landing.replace(
        '<meta name="viewport" content="width=device-width, initial-scale=1">\n',
        "", 1))
    refuse("landing-viewport", "landing-viewport (no viewport meta)")
    landing.write_text(pristine_landing)

    # search-landing: the full-index upgrade is discarded — the landing
    # answers only from the bounded slice while claiming the full loaded.
    landing.write_text(pristine_landing.replace(
        "    current = j;\n    loaded = true;\n    search(bar.value);",
        "    current = [];\n    loaded = true;\n    search(bar.value);", 1))
    refuse("search-landing", "search-landing (discarded full index)")
    landing.write_text(pristine_landing)

    # search-pending-banner (t_cee8e178): the false banner returns — the
    # slice-only note renders the moment the slice lands while /search.json
    # is still in flight. The pending harness must refuse on both pages.
    banner_landing = plant(pristine_landing, "search-pending-banner")
    banner_shell = plant(pristine_shell, "search-pending-banner")
    assert banner_landing != pristine_landing, \
        "search-pending-banner plant did not apply to index.html"
    assert banner_shell != pristine_shell, \
        "search-pending-banner plant did not apply to search/index.html"
    landing.write_text(banner_landing)
    shell.write_text(banner_shell)
    refuse("search-pending-banner",
           "search-pending-banner (banner while full pending)")
    landing.write_text(pristine_landing)
    shell.write_text(pristine_shell)

    # search-pending-zero: the zero state says "did not load" while the
    # full is still in flight (the same lie in a result sentence).
    zero_shell = plant(pristine_shell, "search-pending-zero")
    assert zero_shell != pristine_shell, \
        "search-pending-zero plant did not apply to search/index.html"
    shell.write_text(zero_shell)
    refuse("search-pending-zero",
           "search-pending-zero ('did not load' while full pending)")
    shell.write_text(pristine_shell)

    # search-ranking #1: the length tier is gone — a score-like sort by
    # kind and id alone, which orders 'item' by id instead of name length.
    # The ranking lives in the /js/search-core.js asset both pages link
    # (t_dc09d6e8), so the plant mutates the asset and re-pins the pages;
    # a page literal that no longer exists would make the plant a no-op
    # and the gate lie.
    plant_core(lambda c: c.replace("a.name.length - b.name.length", "0", 1))
    refuse("search-ranking", "search-ranking (length tier dropped)")
    restore_core()

    # search-ranking #2: a score sort — alphabetical is the classic; the
    # documented rank is a NAME (length, kind, id), never a comparison
    # the visitor cannot rederive. Same asset as #1.
    plant_core(lambda c: c.replace(
        "a.name.length - b.name.length", "(a.name < b.name ? -1 : 1)", 1))
    refuse("search-ranking", "search-ranking (alphabetical)")
    restore_core()

    # search-ranking #3 (case): the exact lie t_166da9cd fixed — the raw
    # term is compared against the lowercased name, so a visitor typing
    # "Liadrin" gets a false absence while "liadrin" hits. The plant
    # restores that pre-fix comparison exactly; the executed harness's
    # upper-cased probe must die by name. The comparison is in the shared
    # core asset (t_dc09d6e8), so the asset is what the plant mutates.
    plant_core(lambda c: c.replace(
        "e.name.toLowerCase().indexOf(q) >= 0",
        "e.name.toLowerCase().indexOf(t) >= 0", 1))
    refuse("search-ranking", "search-ranking (case-sensitive comparison)")
    restore_core()

    # search-ranking #4 (zone, t_15c87f1a): the exact Wowhead-parity lie —
    # a kind-order rank (the flat /search.json order) puts the zone
    # name-matches last, buried below the item/quest/spell/npc substring
    # mentions. The plant restores that rank by swapping the name-match
    # tier for the kind order; the executed zone probe must die by name.
    # The tier lives in the shared core asset (t_dc09d6e8), so the asset
    # is what the plant mutates.
    plant_core(lambda c: c.replace(
        "(nttMatchTier(a.name, q) - nttMatchTier(b.name, q))",
        "(KINDS[a.kind] - KINDS[b.kind])", 1))
    refuse("search-ranking",
           "search-ranking (zone name-match buried below substring hits)")
    restore_core()

    # search-kind-words: the exact lie t_6b713127 fixed — a standalone
    # kind word became a chip filter even when it was part of a name, so
    # "Increase Spell Dam 14" zero-stated the very item it names. The
    # plant restores the pre-fix filter (no zero-result retry); the
    # executed harness's probes must die by name.
    shell.write_text(pristine_shell.replace(
        "if (!out.length && kinds.size && retryPool) {",
        "if (false && kinds.size && retryPool) {", 1))
    refuse("search-kind-words", "search-kind-words (zero-result fallback removed)")
    shell.write_text(pristine_shell)

    # search-kind-words-id-chips (t_7c96db34): the fallback retry drops
    # the id chips — 'spell id 99' answers the item whose name merely
    # contains 'spell' instead of an honest zero. The plant restores the
    # pre-fix retry exactly (text only, no id reapplication); the id
    # fixture's miss probe must die by name.
    shell.write_text(pristine_shell.replace(
        "        if (ids.length && !ids.some(function (id) { return entryMatchesId(entry, id); })) return false;\n"
        "        return entryMatchesText(entry, words.join(' '));",
        "        return entryMatchesText(entry, words.join(' '));", 1))
    refuse("search-kind-words-id-chips",
           "search-kind-words-id-chips (id chips dropped in fallback)")
    shell.write_text(pristine_shell)

    # search-quality-row #1/#2: the shared row builder stops colouring the
    # name — every tier renders in the row's default ink. The class comes
    # out of the core (t_dc09d6e8 ships it as one /js/search-core.js asset
    # both pages link), so one mutation of the asset covers both surfaces;
    # each page's hash-pinned link to that asset is checked by search-floor
    # and quality_cores, so a page that lost the link is a separate red.
    plant_core(lambda c: c.replace(
        "var nameClass = 'name' + (q ? ' ' + q : '');",
        "var nameClass = 'name';", 1))
    refuse("search-quality-row",
           "search-quality-row (tier class dropped on the core)")
    restore_core()

    # search-quality-row #3: the tier still colours, but a row with no
    # quality (or an id the table does not define) loses the marker that
    # says so — the degradation goes silent, and nothing downstream can
    # tell an unstyled name from an absent quality. The marker is built in
    # the core asset (t_dc09d6e8), so the plant mutates it and re-pins.
    plant_core(lambda c: c.replace(
        '''var absent = state ? ' data-quality="' + state + '"' : '';''',
        "var absent = '';", 1))
    refuse("search-quality-row",
           "search-quality-row (absence marker dropped)")
    restore_core()

    # search-quality-row #4: the class is emitted and the sheet no longer
    # paints it from the palette's variable — a fixed night hex on a paper
    # page, which is the second palette this rule exists to refuse.
    site_css = dist / "css" / "site.css"
    pristine_css = site_css.read_text()
    site_css.write_text(pristine_css.replace(
        ".q-legendary { color: var(--q-legendary); }",
        ".q-legendary { color: #ff8000; }", 1))
    refuse("search-quality-row",
           "search-quality-row (class unpainted: literal hex)")
    site_css.write_text(pristine_css)

    # search-quality-mark #1/#2: the shared row builder stops putting the
    # generated tier class on the <mark>. A bare mark inherits only until a
    # page-scoped rule paints it, so both surfaces must die by name on the
    # executed builder, not a source grep. The builder is the core asset
    # (t_dc09d6e8), so the plant mutates the asset; the per-surface link
    # pin is checked by search-floor/quality_cores.
    plant_core(lambda c: c.replace(
        "var cls = q ? ' class=\"' + q + '\"' : '';", "var cls = '';", 1))
    refuse("search-quality-mark",
           "search-quality-mark (mark class dropped on the core)")
    restore_core()

    # search-quality-mark #3: the shipped D1 itself — the night mark rule
    # regains its hardcoded accent blue, which beats every parent q-* class.
    site_css.write_text(pristine_css.replace(
        "body.night #suggest li mark, body.night ul.results li mark "
        "{ background: none; color: inherit; font-weight: 600; }",
        "body.night #suggest li mark, body.night ul.results li mark "
        "{ background: none; color: #7c8cf8; font-weight: 600; }", 1))
    refuse("search-quality-mark",
           "search-quality-mark (hardcoded accent on the match)")
    site_css.write_text(pristine_css)

    # quest-item-mentions #2: the mention is bracketed but one tier off.
    # The corpus rule reads the model's class, so a colour that merely
    # looks plausible is refused by name.
    quest706 = quest_dir / "706" / "index.html"
    quest706_pristine = quest706.read_text()
    quest706.write_text(quest706_pristine.replace(
        '<span class="q-epic">[Example Item]</span>',
        '<span class="q-poor">[Example Item]</span>', 1))
    refuse("quest-item-mentions",
           "quest-item-mentions (one tier off on an identity cell)")
    quest706.write_text(quest706_pristine)

    for page_path, text in pristine.items():
        page_path.write_text(text)
    executed = len(plants_run)
    declared = declared_refuse_sites(len(targets))
    if executed != declared:
        print(f"PAGE_GATE SELF-TEST FAIL: {executed} plants executed, "
              f"the source declares {declared} refuse sites — the count "
              f"drifted, the summary line would lie")
        sys.exit(1)
    summary = (f"self-test: all {executed} planted defects died by name "
               f"(the source declares {declared} refuse sites)")
    # The printed count is checked against the independently derived
    # figure: a hand-bumped literal inside the summary string fails this
    # comparison instead of printing a lie over exit 0 (the discovery seat's t_9d94cddc
    # negative control: a restored constant printed 32 over 31 executed).
    m = re.search(r"all (\d+) planted defects", summary)
    assert m is not None  # the format above guarantees the match; narrowing for the type checker
    if int(m.group(1)) != declared:
        print(f"PAGE_GATE SELF-TEST FAIL: the summary line claims {m.group(1)}, "
              f"the source declares {declared} refuse sites")
        sys.exit(1)
    print(summary)

def main():
    if "--from-self-test" in sys.argv:
        # Re-run the page checks over the (possibly planted) dist tree,
        # against the page set the model named (never a literal). The root
        # is the one the parent self-test run named — never a shared fixed
        # path, whose leftover state flips verdicts.
        value = os.environ.get(ROOT_ENV)
        if not value:
            fail(
                "fixture-root",
                f"--from-self-test without ${ROOT_ENV}: the parent self-test "
                "run names its own scratch root, and this mode refuses to "
                "guess one (a shared or stale root is exactly the leftover "
                "state that flips a verdict)",
            )
        root = Path(value)
        check_pages(root / "dist", load_expected(root), load_report(root / "report.json"))
        return

    # Supplied-tree mode: the same rules over a tree someone else
    # rendered (the real corpus, a staging dir), expectations read from
    # the model that tree was rendered from. No fixture build, no render,
    # no goldens (the committed goldens are the fixture baseline, not
    # this tree's). This is the mode that runs the search rules at real
    # scale — the fixture cannot prove them there, and the zero-state lie
    # shipped on the #524 merge head precisely because nothing executed
    # the shell past the fixture's size (t_46eb29ab).
    #   page_gate.py --model <read_model.db> --dist <tree>
    argv = sys.argv[1:]
    if "--model" in argv or "--dist" in argv:
        try:
            model = Path(argv[argv.index("--model") + 1])
            dist = Path(argv[argv.index("--dist") + 1])
            report_path = (Path(argv[argv.index("--report") + 1])
                           if "--report" in argv else None)
        except (IndexError, ValueError):
            print("usage: page_gate.py --model <read_model.db> --dist <tree> "
                  "[--report <bake-report.json>]", file=sys.stderr)
            sys.exit(2)
        expected = expected_from_model(model)
        report = load_report(report_path)
        check_item_pages(dist, expected, fixture_traps=False)
        check_spell_pages(dist, expected, fixture_traps=False)
        check_quest_pages(dist, expected, fixture_traps=False)
        if expected["npc_ids"]:
            check_npc_pages(dist, expected)
        check_zone_quest_bidirectional(dist)
        check_shell_omnibar(dist)
        check_search_index(dist, expected)
        check_search_pages(dist)
        check_visitor_pages(dist)
        check_render_absence_reason(dist, report)
        print("PAGE_GATE OK supplied tree: item/spell/quest/npc provenance, absence, "
              "stamps, shell omnibar, search index, search shell, visitor "
              "surface, render absence reasons all green"
              + (" (report cross-check on)" if report is not None else ""))
        return

    # A root unique to THIS run: two runs on one shared fixed path destroy
    # each other, and an interrupted run's tree must never be reused by
    # the next verdict. The root dies with the run; a SIGKILL orphan can
    # only ever leave an unreferenced scratch dir.
    root = Path(tempfile.mkdtemp(prefix="notthott-page-gate-"))
    os.environ[ROOT_ENV] = str(root)
    try:
        model = build_fixture(root)
        dist = root / "dist"
        stdout = render(model, dist)
        expected = expected_from_model(model)
        save_expected(root, expected)

        # The renderer's own count line must agree with the model (B9).
        m = re.fullmatch(
            r"pages=(\d+) spell_pages=(\d+) quest_pages=(\d+)(?: npc_pages=(\d+))? suggest=(\d+) skipped_no_name=(\d+)(?: base_sha256=([0-9a-f]{64}))?(?: css_sha256=([0-9a-f]{64}))?",
            stdout)
        if not m:
            fail("page-count", f"renderer printed no count line: {stdout!r}")
        pages, spell_pages, quest_pages, npc_pages, suggest, skipped = (int(m.group(i)) for i in (1, 2, 3, 4, 5, 6))
        want_suggest = sum(len(v) for v in expected["suggest"].values())
        if (pages != len(expected["item_ids"])
                or spell_pages != len(expected["spell_ids"])
                or quest_pages != len(expected["quest_ids"])
                or npc_pages != len(expected["npc_ids"])
                or suggest != want_suggest
                or skipped != expected["skipped"]):
            fail(
                "page-count",
                f"renderer claims pages={pages} spell_pages={spell_pages} "
                f"quest_pages={quest_pages} npc_pages={npc_pages} suggest={suggest} skipped_no_name={skipped}, "
                f"the model names {len(expected['item_ids'])} pages / "
                f"{len(expected['spell_ids'])} spell pages / "
                f"{len(expected['quest_ids'])} quest pages / "
                f"{len(expected['npc_ids'])} npc pages / "
                f"{want_suggest} suggest rows / {expected['skipped']} skipped",
            )

        # A printed css_sha256 must name the asset's actual bytes. Same for
        # base_sha256 when present (it names the vendored base layer).
        css_hash = m.group(8)
        if css_hash is not None:
            actual = hashlib.sha256(
                (dist / "css" / "site.css").read_bytes()).hexdigest()
            if actual != css_hash:
                fail(
                    "page-count",
                    f"renderer's count line names css_sha256={css_hash}, "
                    f"css/site.css hashes to {actual} — the count line "
                    f"must name real bytes",
                )
        base_hash = m.group(7)
        if base_hash is not None:
            actual = hashlib.sha256(
                (dist / "css" / "base.css").read_bytes()).hexdigest()
            if actual != base_hash:
                fail(
                    "page-count",
                    f"renderer's count line names base_sha256={base_hash}, "
                    f"css/base.css hashes to {actual} — the count line "
                    f"must name real bytes",
                )

        if "--self-test" in sys.argv:
            self_test(dist)
            print("PAGE_GATE OK self-test green")
            return

        check_pages(dist, expected)
        check_goldens(dist)
        # The npc model block's warm half (t_24fd549c): the cold tree cannot
        # prove which id a page passed to the component, so this renders the
        # same model once more against a one-id scratch cache.
        if expected["npc_ids"]:
            check_npc_render_warm(model, expected, root)
        # --also-supplied: run the supplied-tree rules over the fixture tree
        # this run just rendered, so the supplied mode's wiring is exercised
        # where CI can see it. Real scale stays manual by construction — the
        # real corpus is not in CI — but a broken supplied mode (the mode the
        # zero-state lie needed) must not be discovered only by hand.
        if "--also-supplied" in sys.argv:
            check_item_pages(dist, expected, fixture_traps=False)
            check_spell_pages(dist, expected, fixture_traps=False)
            check_quest_pages(dist, expected, fixture_traps=False)
            check_search_index(dist, expected)
            check_search_pages(dist)
            check_visitor_pages(dist)
            print("PAGE_GATE OK supplied-tree pass over the same fixture tree: "
                  "the supplied mode's rules run green there too")
        print("PAGE_GATE OK provenance, absence, escaping, lineage, routes, search, goldens all green")
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    main()
