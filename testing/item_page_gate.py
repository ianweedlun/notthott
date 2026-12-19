#!/usr/bin/env python3
"""The item-page gate.

Checks a FRESHLY RENDERED tree against the rules that make an item page
honest, plus the committed baseline byte-for-byte (zero normalization).
Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate. The expected
page set comes from the read model itself, never from a hardcoded list,
and the renderer's own pages=/skipped_no_name= count is asserted against
the model too (refuted twice: a literal NAMED_IDS plus a discarded
renderer stdout let a tree the model never had pass as "correct").

Two modes, and the split is the point:

  plain (no --model/--dist)   builds the FIXTURE model and checks it
                             against the committed fixture baseline
                             (site/golden, with model.json pinning the
                             fixture build). CI runs this: it has no real
                             read model (wow-sync/ is host-local).
  supplied (--model/--dist)   checks a tree someone else rendered against
                             the model it was rendered from — this is how
                             the REAL corpus is gated: the full real render
                             against the real read model, no golden (the
                             full corpus is not committable). With
                             --golden DIR it also byte-checks DIR, whose
                             model.json must pin the model's build.

The committed baseline is fixture, not real: the old site/golden was a
patchwork of two builds (23 fixture ids do not exist in the real corpus,
spells 500-505 are fixture-only) and a faithful real slice needs a
905-item/987-quest closure with residual gaps. See
docs/decisions/2026-12-15-item-gate-fixture-baseline-and-real-gate.md.

Usage:
  item_page_gate.py
  item_page_gate.py --self-test
  item_page_gate.py --model <read_model.db> --dist <tree> [--golden DIR]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import ast
import html
import json
import os
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import typing
from html.parser import HTMLParser
from pathlib import Path, PurePosixPath

import gates_common
from gates_common import REPO_ROOT as REPO
# The committed baseline is the FIXTURE build (the same tree the gate builds
# in CI), not the real corpus: the full real render is ~569 MB and the old
# 76-page "real" tree was a patchwork of two builds (23 ids exist only in
# the fixture, spells 500-505 are fixture-only). The real corpus is gated
# in full by the supplied-tree gate against the model of record — see
# testing/real_model_gate.py and docs/decisions/2026-12-15-item-gate-
# fixture-baseline-and-real-gate.md. A golden tree must carry model.json
# pinning the build it was rendered from; the plain gate and any --golden
# supplied run verify it before comparing bytes.
GOLDEN = REPO / "site" / "golden"
MANIFEST = "model.json"
# The parent self-test run names its own scratch root for the
# --from-self-test subprocesses (never a shared fixed path — two runs on
# one fixed path destroy each other, and a dead run's tree must never be
# reused by the next verdict).
ROOT_ENV = "NOTTHOTT_ITEM_PAGE_GATE_ROOT"
# The icon self-test scenarios re-point the subprocess at their own tree and
# golden baseline (never the main scenario's, never the committed goldens).
DIST_ENV = "NOTTHOTT_ITEM_PAGE_GATE_DIST"
GOLDEN_ENV = "NOTTHOTT_ITEM_PAGE_GATE_GOLDEN"
RELATIVE_AGE = re.compile(r"\b\d+\s+(seconds?|minutes?|hours?|days?|weeks?|months?|years?)\s+old\b")
HOST_PATH = "/home/"

# B7: a KB absence is a sentence that names the field it refuses.
KB_ABSENCE = "the KB records no {field} for this item"


# The model block (t_ae4bc509): the item card leads with exactly one of the
# component's two shapes. The absence sentence is the component's own
# constant, copied here on purpose — a page that paraphrases it is a page
# drifting from `renders::Kind::Item.absence()`, and this copy is what makes
# the drift a gate failure instead of a silent wording change. A cold fixture
# build has no bake report, so the component names that missing source; only
# an explicit NoAppearance report verdict may say the client records no model.
RENDER_ABSENCE = ("This build has no baked render for this item and no bake "
                  "report naming why, so the page shows none.")
# The component's full set: one sentence per resolver terminal reason. A cold
# fixture build gets `RENDER_ABSENCE` (`unknown`), but a report-driven build
# legitimately carries a refusal or an explicit no-appearance verdict. The
# drift guard accepts the set; a paraphrase or a guess is still refused by name.
RENDER_ABSENCE_REASONS = (
    RENDER_ABSENCE,
    "The client records no model for this item, so the page shows none.",
    "The client records a model for this item, but its textures could not all be bound, so the bake refused to draw it and the page shows none.",
    "The client records a model for this item, but its model bytes could not be fetched or drawn in this build, so the page shows none.",
    "This item has no world model, so the page shows none.",
    "This item has no appearance row, so the page shows none.",
    "This item's model is blank, so the bake refused to draw it and the page shows none.",
)
# One model state per page, and only the component's two shapes: a warm
# `<figure>` or the absence sentence. The alternation is what makes a page
# carrying BOTH — or a third shape, a bare `<img>` placeholder — fail as
# "no single model state" rather than slipping through the cached arm.
# The warm arm captures the src and the alt: the src must name THIS page's
# id under the item kind (digits alone are not enough — `npc/25` is another
# entity), and the alt is the entity's own name, so a profile-picture alt
# or another item's name is a defect, not a cosmetic slip.
RENDER_FIGURE_RE = re.compile(
    r'<figure class="render"><img class="render-img" '
    r'src="(?P<src>[^"]*)" alt="(?P<alt>[^"]*)" width="(?P<w>\d+)" '
    r'height="(?P<h>\d+)" loading="lazy" decoding="async"></figure>'
)
# The absence is a paragraph with the component's marker and its sentence
# and nothing else — the marker is what lets this gate tell "the component
# said no model" from "some other block happens to be a <p>".
RENDER_NONE_RE = re.compile(
    r'<p class="render render-none" data-render="absent">(.*?)</p>', re.S
)
# renders::SIZE — the bake's square. Copied, like the absence sentence, so a
# renderer that stops matching the baked bytes fails here by name.
RENDER_SIZE = "320"


def escape_attr(text: str) -> str:
    """The component's own attribute escaping (`renders::escape_attr`).

    Mirrored here so the alt check compares against what the renderer must
    have written: a name carrying `"` or `&` is data, and a page that puts
    it in the attribute raw is the defect this copy catches.
    """
    return (text.replace("&", "&amp;").replace("<", "&lt;")
            .replace(">", "&gt;").replace('"', "&quot;")
            .replace("'", "&#39;"))

# The client's quality tiers, id -> class and designation. The renderer
# reads the same eight from `site/render/src/quality.rs`; this gate is the
# check on the dataset and on the rendered class, so it names them once here
# rather than importing the Rust table (a gate that trusts the code it gates
# is not a gate).
TIER_CLASS = {
    0: "q-poor",
    1: "q-common",
    2: "q-uncommon",
    3: "q-rare",
    4: "q-epic",
    5: "q-legendary",
    6: "q-artifact",
    7: "q-heirloom",
}
TIER_NAME = {
    0: "Poor", 1: "Common", 2: "Uncommon", 3: "Rare",
    4: "Epic", 5: "Legendary", 6: "Artifact", 7: "Heirloom",
}


def item_qualities(model: Path) -> dict:
    """Every item's client quality id, refusing a row that has none.

    This is the dataset half of the quality work: no item may lack a
    quality, and the two columns the model carries (quality TEXT and
    quality_id INTEGER) must agree — a row where they disagree would let the
    renderer colour a name one tier while the page states another. A row
    with no quality at all is refused by name, never defaulted.
    """
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        rows = conn.execute("select id, quality_id, quality from r_items").fetchall()
    finally:
        conn.close()
    out = {}
    for item_id, quality_id, quality in rows:
        if quality_id is None or quality is None:
            fail("quality-present",
                 f"item {item_id}: the model carries no quality "
                 f"(quality_id={quality_id!r}, quality={quality!r})")
        if quality_id not in TIER_CLASS:
            fail("quality-present",
                 f"item {item_id}: quality id {quality_id} is not a client tier (0-7)")
        if TIER_NAME[quality_id] != quality:
            fail("quality-present",
                 f"item {item_id}: quality text {quality!r} disagrees with id "
                 f"{quality_id} ({TIER_NAME[quality_id]})")
        out[item_id] = quality_id
    return out


class Page:
    """Parses one item page: attributes, visible text, absences."""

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
            print(f"ITEM_PAGE_GATE FAIL fixture-build: {' '.join(cmd)}")
            print(proc.stdout, proc.stderr)
            sys.exit(3)
    return out / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"


def render(model: Path, out: Path, icons: Path | None = None,
           env: dict[str, str] | None = None,
           market: Path | None = None) -> str:
    command = ["cargo", "run", "--quiet", "--locked", "--", "--read-model", str(model),
               "--out", str(out),
               "--professions-map", str(REPO / "testing" / "fixtures" / "professions" / "SkillLine-fixture.csv")]
    if icons is not None:
        command += ["--icons", str(icons)]
    if market is not None:
        command += ["--market", str(market)]
    proc = subprocess.run(
        command,
        cwd=REPO / "site/render",
        capture_output=True,
        text=True,
        env={**os.environ, **(env or {})},
    )
    if proc.returncode != 0:
        print("ITEM_PAGE_GATE FAIL render:", proc.stderr.strip())
        sys.exit(3)
    return proc.stdout.strip()


def fail(rule: str, detail: str) -> typing.NoReturn:
    gates_common.fail("ITEM_PAGE_GATE", rule, detail)


def expected_from_model(model: Path):
    """The page set the model itself names — never a literal list (B9).

    The suggest rows are (id, name) pairs: the NAME is expected too — a
    swapped source table keeps every id honest while lying about what the
    visitor reads (D1's class).
    """
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        rows = [[r[0], r[1]] for r in conn.execute(
            "select id, name from r_items where name is not null order by id")]
        skipped = conn.execute(
            "select count(*) from r_items where name is null").fetchone()[0]
    finally:
        conn.close()
    return rows, skipped


def check_counts(stdout: str, expected_rows: list, expected_skipped: int):
    """The renderer's own count line must agree with the model (B9)."""
    # The M4 renderer extends the count line with spell_pages and the
    # quest slice with quest_pages; the item gate ignores those segments
    # (the page gate asserts them against the model). The externalization
    # appends css_sha256 — the design asset's receipt, which the size
    # gate pins against the bytes.
    m = re.fullmatch(
r"pages=(\d+)(?: spell_pages=(\d+))?(?: quest_pages=(\d+))?(?: npc_pages=(\d+))?(?: suggest=(\d+))? skipped_no_name=(\d+)(?: base_sha256=[0-9a-f]{64})?(?: css_sha256=[0-9a-f]{64})?",
        stdout.strip(),
    )
    if not m:
        fail("page-count", f"renderer printed no count line: {stdout!r}")
    pages, skipped = int(m.group(1)), int(m.group(6))
    if pages != len(expected_rows) or skipped != expected_skipped:
        fail(
            "page-count",
            f"renderer claims pages={pages} skipped_no_name={skipped}, "
            f"the model names {len(expected_rows)} pages / {expected_skipped} skipped",
        )


def check_page_set(dist: Path, expected_ids: list):
    """The rendered tree is exactly the model's page set (B9)."""
    ids = sorted(int(p.name) for p in (dist / "item").iterdir())
    if ids != expected_ids:
        fail("page-count", f"rendered {ids}, the model names {expected_ids} (nameless rows must be skipped)")


def item_mentions(model: Path) -> dict:
    """id -> (name, quality_id) for every item the model can link to.

    Both facts come from the model, never from a literal: the gate compares
    the rendered mention's TEXT and TIER against `r_items`, so a swapped name
    or a colour one tier off is refused by this rule rather than eyeballed.
    """
    qualities = item_qualities(model)
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        rows = conn.execute(
            "select id, name from r_items where name is not null").fetchall()
    finally:
        conn.close()
    return {item_id: (name, qualities[item_id]) for item_id, name in rows}


# Every anchor that points at an item page, in any attribute order.
_ITEM_ANCHOR_RE = re.compile(
    r'<a\b[^>]*?\bhref="(/item/(\d+)/)"[^>]*>(.*?)</a>', re.DOTALL)
# The shared mention shape: one tier-classed span holding the bracketed name.
_ITEM_MENTION_RE = re.compile(
    r'<span class="(q-[a-z]+)">\[(.*)\]</span>', re.DOTALL)


def check_item_links(dist: Path, model: Path):
    """Every item mention on every page is the one shared component.

    Count equality, not a sample: EVERY `<a href="/item/<id>/">` in the tree
    is walked, so a lone ad-hoc `format!` anchor left behind on one page
    cannot hide. A mention must carry `class="item-link"`, one span whose
    class is the model's tier for that id, the full name in brackets, and the
    tooltip's facts (`data-item-id`, `data-item-name`, `data-quality`). The
    text is compared after entity-unescaping, so a comma or an apostrophe in
    the model's own name is the expected bytes rather than an excuse.
    """
    mentions = item_mentions(model)
    total = 0
    for path in sorted(dist.rglob("index.html")):
        raw = path.read_text()
        where = path.relative_to(dist).as_posix()
        for match in _ITEM_ANCHOR_RE.finditer(raw):
            total += 1
            tag = match.group(0)[: match.group(0).index(">") + 1]
            item_id = int(match.group(2))
            inner = match.group(3)
            classes = (attr_value(tag, "class") or "").split()
            if "item-link" not in classes:
                fail(
                    "item-link-styled",
                    f"{where}: <a href=\"/item/{item_id}/\"> carries classes "
                    f"{classes!r}, not the shared 'item-link' component",
                )
            if item_id not in mentions:
                fail(
                    "item-link-tier",
                    f"{where}: item {item_id} is linked but the model names no "
                    "quality/name for it",
                )
            name, quality_id = mentions[item_id]
            expected_class = TIER_CLASS[quality_id]
            mention = _ITEM_MENTION_RE.fullmatch(inner)
            if mention is None:
                fail(
                    "item-link-bracket",
                    f"{where}: item {item_id} renders as {inner!r}, not one "
                    "tier-classed span holding the full bracketed name",
                )
            span_class, text = mention.group(1), html.unescape(mention.group(2))
            if span_class != expected_class:
                fail(
                    "item-link-tier",
                    f"{where}: item {item_id} renders in {span_class!r}, the "
                    f"model's quality {quality_id} is {expected_class}",
                )
            if text != html.unescape(name):
                fail(
                    "item-link-bracket",
                    f"{where}: item {item_id} renders {text!r}, the item's "
                    f"name is {name!r}",
                )
            if attr_unescaped(tag, "data-item-name") != html.unescape(name):
                fail(
                    "item-link-styled",
                    f"{where}: item {item_id} carries data-item-name "
                    f"{attr_value(tag, 'data-item-name')!r}, the model's name "
                    f"is {name!r} (the tooltip would speak a different item)",
                )
            if attr_value(tag, "data-quality") != str(quality_id):
                fail(
                    "item-link-tier",
                    f"{where}: item {item_id} carries data-quality "
                    f"{attr_value(tag, 'data-quality')!r}, the model says "
                    f"{quality_id}",
                )
    if total == 0:
        fail(
            "item-link-styled",
            "the rendered tree carries no item mention at all — the rule "
            "would pass vacuously (the model names items, pages mention them)",
        )


def attr_unescaped(tag: str, name: str):
    """An attribute value with its entities resolved, `None` when absent."""
    value = attr_value(tag, name)
    return None if value is None else html.unescape(value)


# The stylesheet references a page may carry: in-tree, content-hashed
# in the query (artifact-boundary ruling). Sixteen lowercase hex chars each.
_CSS_LINK_RE = re.compile(r"/css/(?:base|site)\.css\?v=[0-9a-f]{16}", re.I)

_ATTR_VALUE_RE = re.compile(
    r"""([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))""",
    re.I,
)


def attr_value(tag: str, name: str):
    """Quote-agnostic attribute value: double, single, or unquoted.

    The external-resources rule reads href/src this way so an external
    reference written with single quotes or bare cannot slip past a
    double-quote-only pattern (t_8ad45bd9's refuted verdict).
    """
    for m in _ATTR_VALUE_RE.finditer(tag):
        if m.group(1).lower() == name.lower():
            for value in (m.group(2), m.group(3), m.group(4)):
                if value is not None:
                    return value
    return None


def check_external_resources(raw: str, where: str):
    """B15, the true invariant (amended 2026-12-14): no external resource
    references that reach OFF-PAGE for rendering. Amended 2026-12-15 (twice,
    both owner rulings): a <link> whose href is an inline data: URI is
    self-contained bytes, not off-page — the favicon is the legitimate case;
    and by `2026-12-15-determinism-artifact-boundary-ruling.md` the design
    layer ships as in-tree, content-hashed assets, so
    `<link rel="stylesheet" href="/css/site.css?v=<hex>">` is in-tree bytes
    like the render's own `/icon/<fdid>.png` — the hash in the query is the
    provenance pin. Anything that reaches beyond the rendered tree still
    dies here."""
    # Amended 2026-12-15 (owner ruling): a <link> whose href is an inline
    # data: URI is self-contained bytes, not an off-page reference — a favicon
    # is the legitimate case. The externalized stylesheet is in-tree bytes
    # with its content hash pinned in the query (artifact-boundary ruling).
    # Anything else that reaches off-page still dies.
    for m in re.finditer(r"<link\b[^>]*>", raw, re.I):
        href = attr_value(m.group(0), "href")
        if href is None or href.lower().startswith("data:"):
            continue
        if _CSS_LINK_RE.fullmatch(href):
            continue
        fail("external-resources", f"{where}: <link> reaches off-page for rendering")
    # In-tree, content-hashed scripts (the design layer's /js assets, hash
    # pinned in the query) are self-contained bytes like the hashed stylesheet;
    # anything else that reaches off-page dies. Amended 2026-12-17: the tooltip
    # ships as one /js/tooltip.js asset, so the rule must not treat an in-tree
    # hash-pinned script src as off-page.
    _JS_SRC_RE = re.compile(r"/js/[A-Za-z0-9_.-]+\.js\?v=[0-9a-f]{16}", re.I)
    for m in re.finditer(r"<script\b[^>]*>", raw, re.I):
        src = attr_value(m.group(0), "src")
        if src is None:
            continue
        if _JS_SRC_RE.fullmatch(src):
            continue
        fail("external-resources", f"{where}: <script src=\"{src}\"> reaches off-page for rendering")
    if "<iframe" in raw.lower():
        fail("external-resources", f"{where}: <iframe reaches off-page for rendering")
    for m in re.finditer(r"<img\b[^>]*>", raw, re.I):
        src = attr_value(m.group(0), "src")
        if src is None:
            continue
        # In-tree bytes, and only in-tree bytes: the client icon a build
        # copies under /icon/, and the model render a bake writes under
        # /renders/ (t_ae4bc509 — the render is the same artifact-boundary
        # case as the icon: a path inside the rendered tree, never a host).
        # The shape is anchored, so a scheme, a host or a traversal is still
        # an off-page reference and dies here.
        if not re.fullmatch(r"/(?:icon/\d+|renders/(?:item|npc)/\d+)\.png", src):
            fail("external-resources",
                 f"{where}: <img src=\"{src}\"> is not an in-tree icon or render path")


def icon_stamps(dist: Path):
    """(img_src, attrs) for every client-icon <img> in the item pages, plus
    every element claiming the client tier."""
    stamps, claimed = [], []
    for id_ in sorted(int(p.name) for p in (dist / "item").iterdir()):
        raw = (dist / "item" / str(id_) / "index.html").read_text()
        for m in re.finditer(r'<img\s+[^>]*src="(/icon/\d+\.png)"([^>]*)>', raw):
            stamps.append((id_, m.group(1), dict(re.findall(
                r'(data-[a-z0-9-]+)="([^"]*)"', m.group(2)))))
        for m in re.finditer(r'<[a-z]+\s[^>]*data-tier="client"[^>]*>', raw):
            claimed.append((id_, dict(re.findall(
                r'(data-[a-z0-9-]+)="([^"]*)"', m.group(0)))))
    return stamps, claimed


def check_icons(dist: Path):
    """The client tier's own rules (t_d051900b): an icon the page draws is
    provenance-stamped (data-tier=client AND the build pin) and the bytes it
    names exist in the rendered tree — a page that links art the render did
    not carry is a 404 wearing an <img> tag."""
    stamps, claimed = icon_stamps(dist)
    for id_, src, attrs in stamps:
        for required in ("data-icon", "data-tier", "data-build"):
            if required not in attrs:
                fail("icon-provenance",
                     f"item {id_}: {src} renders without {required}")
        if attrs.get("data-tier") != "client":
            fail("icon-provenance",
                 f"item {id_}: {src} claims tier {attrs.get('data-tier')!r}, not client")
        if not (dist / src.lstrip("/")).is_file():
            fail("icon-served",
                 f"item {id_}: {src} renders but the render carried no such file")
    for id_, attrs in claimed:
        if "data-build" not in attrs:
            fail("icon-provenance",
                 f"item {id_}: a data-tier=client element without the build pin")


def model_stamps(model: Path):
    """The model's own (built_at, build) — B6 answers to the model, never to
    constants (refuted on the real corpus: the fixture's stamps hardcoded in
    the rule made every honest page of a differently-stamped model fail)."""
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        meta = dict(conn.execute(
            "select key, value from read_model_meta").fetchall())
    finally:
        conn.close()
    return meta["built_at"], meta["build"]


def model_source_db(model: Path) -> dict:
    """Every item's own source filename (r_items.source_db).

    B6's "name the source filename" half must answer to the model too: a
    pinned named overlay backfills an r_items row with its OWN dataset name,
    and a rule that hardcodes `wow_forever.db` would refuse that honest page
    (or, worse, accept a page that names a db the model never read). The
    expected name comes from the row, never from a literal list.
    """
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        return {row[0]: row[1] for row in conn.execute(
            "select id, source_db from r_items")}
    finally:
        conn.close()


DURABILITY_REGISTRY = REPO / "docs" / "durability-source-registry.json"
DURABILITY_REGISTRY_ENV = "NOTTHOTT_DURABILITY_REGISTRY"


def durability_registry() -> dict:
    """The replacement registry (docs/durability-source-registry.json),
    or a refusal by name when it is missing or malformed. The switch is
    this file, not a page special case."""
    path = Path(os.environ.get(DURABILITY_REGISTRY_ENV) or DURABILITY_REGISTRY)
    try:
        registry = json.loads(path.read_text(encoding="utf-8"))
    except OSError:
        fail("durability-registry", f"the replacement registry {path} is unreadable")
    except ValueError as exc:
        fail("durability-registry", f"{path} is not JSON: {exc}")
    sources = registry.get("sources")
    if not isinstance(sources, dict):
        fail("durability-registry", f"{path} carries no sources object")
    return sources


def _cell_html(raw: str, field: str) -> str:
    """The inner HTML of the first td carrying data-field=field ('' if absent)."""
    match = re.search(
        rf'<td\b[^>]*data-field="{re.escape(field)}"[^>]*>(.*?)</td>', raw, re.DOTALL
    )
    return match.group(1) if match else ""


def check_durability_replacement(dist: Path, model: Path):
    """The replacement-pending receipt (owner ruling 2026-12-15).

    The build records the active durability source's registry standing in
    read_model_meta; this rule makes the page honour it. When the source is
    stale-pending-replacement, every max_durability cell from that extract
    must carry the recorded note and must not claim the current build; when
    it is current, the note must yield and the source's claim must be
    rendered with the value. A build whose recorded standing disagrees with
    the registry is refused, so the note cannot be hardcoded or stale.
    """
    sources = durability_registry()
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        meta = dict(conn.execute("select key, value from read_model_meta").fetchall())
    finally:
        conn.close()
    extract = meta.get("durability_extract", "")
    source_dir = PurePosixPath(extract).parent.name if extract else ""
    entry = sources.get(source_dir)
    if entry is None:
        fail("durability-registry",
             f"the model reads {source_dir!r}, which the registry does not list")
    status = entry.get("status")
    recorded = meta.get("durability_replacement_status", "")
    if recorded and recorded != status:
        fail("durability-registry-agreement",
             f"the build recorded {recorded!r} for {source_dir} but the "
             f"registry says {status!r}")
    note = entry.get("note") or ""
    claim = entry.get("claim") or ""
    expected_sha = meta.get("durability_sha256", "")
    for id_ in sorted(int(p.name) for p in (dist / "item").iterdir()):
        page = Page(dist / "item" / str(id_) / "index.html")
        for attrs in page.attrs:
            if attrs.get("data-field") != "max_durability":
                continue
            if attrs.get("data-absent") == "1":
                # An item the extract does not name: a named absence, not a
                # served value, so it carries no receipt and no note.
                continue
            if attrs.get("data-tier") != "server":
                fail("durability-source-pin",
                     f"item {id_}: max_durability is not server-tier")
            if attrs.get("data-sha256") != expected_sha:
                fail("durability-source-pin",
                     f"item {id_}: max_durability carries sha "
                     f"{attrs.get('data-sha256')!r}, the model's extract is "
                     f"{expected_sha!r}")
            cell = _cell_html(page.raw, "max_durability")
            lowered = cell.lower()
            if status == "stale-pending-replacement":
                if note and note not in cell:
                    fail("durability-replacement-pending",
                         f"item {id_}: the stale 1.12.1 extract is served "
                         f"without the replacement-pending note")
                if "client data" in lowered:
                    fail("durability-replacement-wording",
                         f"item {id_}: the receipt says 'client data' for a "
                         f"stale extract")
                if "the server says" in lowered:
                    fail("durability-replacement-wording",
                         f"item {id_}: the receipt says 'the server says' for "
                         f"a stale extract instead of naming it stale")
            elif status == "current":
                notes = re.findall(r'<p class="src-note">(.*?)</p>', cell, re.DOTALL)
                expected = claim.replace("{value}", attrs.get("data-value", "")) if claim else ""
                if claim:
                    if len(notes) != 1 or notes[0].strip() != expected.strip():
                        fail("durability-stale-note-on-current",
                             f"item {id_}: a current extract carries a source note "
                             f"that is not the recorded claim {expected!r}")
                    wanted = expected
                    if wanted not in cell:
                        fail("durability-claim-missing",
                             f"item {id_}: the current extract's claim is not "
                             f"rendered with the value")
                elif notes:
                    fail("durability-stale-note-on-current",
                         f"item {id_}: a current extract carries a source note "
                         f"but no recorded claim")


def model_item_names(model: Path) -> dict[int, str]:
    """The item id -> name map the render's alt text is built from."""
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        return {row[0]: row[1] for row in conn.execute(
            "select id, name from r_items where name is not null")}
    finally:
        conn.close()


def check_model_renders(dist: Path, model: Path) -> None:
    """Every item page leads its card with exactly one model state.

    Three rules, and each one has a plant in --self-test that kills it by
    name:

    * one state, never zero and never two — a page that silently drops the
      block, or carries the figure AND the absence sentence, has no single
      answer to "does this item have a model", and that is the defect;
    * the state leads the card, before the name — a render buried under the
      fact rows is not the prominent model shot this page exists to show;
    * the warm state's src is THIS item's id under the item kind, its box
      is the bake's square, and its alt is this item's own (escaped) name —
      the three ways a figure can point at the wrong thing while looking
      perfectly fine.
    """
    names = model_item_names(model)
    for item_id in sorted(int(p.name) for p in (dist / "item").iterdir()):
        html = (dist / "item" / str(item_id) / "index.html").read_text()
        figures = list(RENDER_FIGURE_RE.finditer(html))
        absences = list(RENDER_NONE_RE.finditer(html))
        # A bare `render-img` that no figure carries is a third shape — a
        # hand-placed image standing in for the component's answer.
        if html.count('class="render-img"') != len(figures):
            fail("model-render",
                 f"item {item_id}: a render-img outside the component's figure")
        if len(figures) + len(absences) != 1:
            fail(
                "model-render",
                f"item {item_id}: {len(figures)} warm figure(s) and "
                f"{len(absences)} absence sentence(s) — an item page carries "
                "exactly one model state",
            )
        state = (figures + absences)[0]
        card = html.find('<div class="item-card')
        name_at = html.find("<h1 ", card) if card >= 0 else -1
        if not 0 <= card < state.start() < name_at:
            fail(
                "model-render",
                f"item {item_id}: the model state does not lead the item card "
                "(it must sit inside the card, before the name)",
            )
        if figures:
            src = state.group("src")
            # The bytes the page names: a figure is only a render if the tree
            # it ships in carries the file. The build copies the cache into
            # `renders/<kind>/`, so a warm page whose image is missing is the
            # 404 this rule exists to catch — not a cosmetic gap.
            shipped = dist / "renders" / "item" / f"{item_id}.png"
            if not shipped.is_file() or shipped.stat().st_size == 0:
                fail("model-render",
                     f"item {item_id}: the figure serves {src!r} but the tree "
                     f"carries no such bytes (renders/item/{item_id}.png)")
            if figures[0].group("w") != RENDER_SIZE or figures[0].group("h") != RENDER_SIZE:
                fail("model-render",
                     f"item {item_id}: the figure box is "
                     f"{figures[0].group('w')}x{figures[0].group('h')}, "
                     f"the bake writes {RENDER_SIZE}x{RENDER_SIZE}")
            if src != f"/renders/item/{item_id}.png":
                fail(
                    "model-render",
                    f"item {item_id}: the figure serves {src!r}, not this "
                    f"item's own render (/renders/item/{item_id}.png)",
                )
            expected_alt = f"{escape_attr(names[item_id])} model"
            if state.group("alt") != expected_alt:
                fail(
                    "model-render",
                    f"item {item_id}: the alt is {state.group('alt')!r}, not "
                    f"the item's own escaped name ({expected_alt!r})",
                )
        else:
            sentence = state.group(1).strip()
            if sentence not in RENDER_ABSENCE_REASONS:
                fail(
                    "model-render",
                    f"item {item_id}: the absence reads {sentence!r}, not one "
                    "of the component's terminal-reason sentences",
                )


def check_pages(dist: Path, stamps: tuple, model: Path | None = None):
    """B5/B6/B7/B8/B10/B11/B15 over the fresh render, plus the
    no-wowhead-citations rule (t_0f5749e6) and the durability replacement
    receipt (this card)."""
    built_at, kb_build = stamps
    qualities = item_qualities(model) if model is not None else {}
    sources = model_source_db(model) if model is not None else {}
    for id_ in sorted(int(p.name) for p in (dist / "item").iterdir()):
        page = Page(dist / "item" / str(id_) / "index.html")

        # The card's tier class: every item page colours its subject from
        # the client's quality id through the one palette, so the card must
        # carry the model's tier. A card with no tier class is an item name
        # rendering as ordinary ink — the exact complaint this rule is
        # named for — and a wrong class is a page claiming another tier.
        if model is not None:
            if id_ not in qualities:
                fail("quality-coloured",
                     f"item {id_}: the page exists but the model has no quality row for it")
            expected_class = TIER_CLASS[qualities[id_]]
            card = re.search(r'<div class="item-card([^"]*)"', page.raw)
            if not card:
                fail("quality-coloured", f"item {id_}: the page has no item card")
            classes = card.group(1).split()
            if expected_class not in classes:
                fail("quality-coloured",
                     f"item {id_}: card classes {classes!r} do not carry "
                     f"{expected_class!r} for quality id {qualities[id_]}")

        # B5: every value-carrying td is fully provenance-stamped.
        for attrs in page.attrs:
            if "data-value" in attrs:
                for required in ("data-source", "data-built-at", "data-tier"):
                    if required not in attrs:
                        fail(
                            "provenance-completeness",
                            f"item {id_}: data-value without {required} ({attrs.get('data-field')})",
                        )

        # B7: an absence is a sentence that names the field (or, for the
        # extract-sourced durability, names its subject) — never an empty
        # cell and never "no value for this field" (a sentence about
        # nothing, refuted at b271bde).
        for m in re.finditer(
            r'<td class="absent" data-field="([a-z_]+)" data-absent="1">(.*?)</td>', page.raw, re.DOTALL
        ):
            field, sentence = m.group(1), m.group(2).strip()
            if field == "max_durability":
                if "durability" not in sentence:
                    fail("absence-sentences", f"item {id_}: the {field} absence sentence does not name its subject")
            elif field == "quest_drop_sources":
                if "quest-only-drop overlay" not in sentence:
                    fail("absence-sentences", f"item {id_}: the {field} absence sentence does not name its subject")
            elif field.startswith("quest_drop_"):
                if "overlay dataset" not in sentence:
                    fail("absence-sentences", f"item {id_}: the {field} absence sentence does not name its subject")
            elif sentence != KB_ABSENCE.format(field=field):
                fail(
                    "absence-sentences",
                    f"item {id_}: the {field} absence sentence is {sentence!r}, not the field-naming sentence",
                )

        # The citation removal (t_0f5749e6, owner ruling §2 in
        # docs/decisions/2026-12-14-owner-directives-late.md): NO item page
        # carries a wowhead.com reference — not a link, not a mention. This
        # is the removal's own guard: a regression to citations must not be
        # able to ship silently.
        if "wowhead.com" in page.raw:
            fail("no-wowhead-citations",
                 f"item {id_}: a wowhead.com reference renders — the owner "
                 "ruling removed the citations outright")

        # B8: server-tier fields carry their pins — the extract pins for
        # extract-sourced fields (licence + upstream), the dataset pins for
        # overlay-sourced fields (version + commit) — and every server field
        # names the bytes it came from with data-sha256. A kb field never
        # carries an extract pin.
        for attrs in page.attrs:
            if attrs.get("data-tier") == "server":
                if "data-sha256" not in attrs:
                    fail("server-tier-pins", f"item {id_}: server field missing data-sha256")
                overlay_pins = "data-version" in attrs or "data-commit" in attrs
                if overlay_pins:
                    for pin in ("data-version", "data-commit"):
                        if pin not in attrs:
                            fail("server-tier-pins", f"item {id_}: overlay-sourced server field missing {pin}")
                else:
                    for pin in ("data-licence", "data-upstream"):
                        if pin not in attrs:
                            fail("server-tier-pins", f"item {id_}: server field missing {pin}")
            if attrs.get("data-tier") == "kb" and "data-sha256" in attrs:
                fail("server-tier-pins", f"item {id_}: kb field carries an extract pin")

        # B6: the page names the model's stamps AND the source filename in
        # visible text (refuted once for attribute-only provenance — the
        # rule now demands the name, and the plant scrubs it). A page with
        # no answered cell has no row-level source to name: the header's
        # model stamps are all it carries (the filler items' only KB answer
        # was the Wowhead URL, gone with the citations — t_0f5749e6).
        joined = " ".join(page.texts)
        if built_at not in joined or kb_build not in joined:
            fail("visible-source", f"item {id_}: page text must name built_at and KB build")
        expected_source = sources.get(id_, "wow_forever.db")
        if any("data-value" in attrs for attrs in page.attrs) \
                and f"source: {expected_source}" not in joined:
            fail("visible-source", f"item {id_}: visible text must name the "
                 f"model's source filename {expected_source!r}")

        # B10: no host paths, no relative age, no clock.
        if HOST_PATH in page.raw:
            fail("no-host-paths", f"item {id_}: a host path leaked into the page")
        if RELATIVE_AGE.search(page.raw):
            fail("no-clock", f"item {id_}: a relative-age phrase is a clock read")

        # B11: hostile characters parse as text (checked concretely on 874).
        if id_ == 874:
            hostile = "Salt & Pepper, 'Cursed' \"Beta\" <v2>"
            texts = " ".join(page.texts)
            if hostile not in texts:
                fail("escaping", "item 874: the hostile name did not round-trip as text")
            if "<v2>" in page.raw:
                fail("escaping", "item 874: raw <v2> markup leaked into the page")

        check_external_resources(page.raw, f"item {id_}")

    # B15 over the landing too (refuted once: the rule looked at item/*
    # only; the landing carries the stylesheet link as well).
    check_external_resources((dist / "index.html").read_text(), "the landing")
    check_external_resources(
        (dist / "search" / "index.html").read_text(), "the search shell")

    # The replacement-pending receipt runs last, so a plant that strips an
    # extract pin dies by the rule that owns the pin (server-tier-pins), not
    # by this one; a page that is otherwise clean still owes its note.
    if model is not None:
        check_durability_replacement(dist, model)
        check_model_renders(dist, model)


def check_golden_manifest(model: Path, golden: Path):
    """The golden tree must pin the build it was rendered from.

    Without this, a fixture build could be compared against a real-model
    baseline (or a stale one) and the byte diff would fail for the wrong
    reason — or pass for the wrong one. The manifest is data, not a
    comment: build and built_at must equal the model's read_model_meta,
    and model.json must be present.
    """
    recorded = golden / MANIFEST
    if not recorded.is_file():
        fail("golden-manifest",
             f"{golden} has no {MANIFEST}; a golden tree must pin the build "
             f"it was rendered from (regenerate it with "
             f"testing/make_fixture_golden.py, or ship the manifest with it)")
    saved = json.loads(recorded.read_text())
    built_at, build = model_stamps(model)
    if saved.get("build") != build or saved.get("built_at") != built_at:
        fail("golden-model-pin",
             f"{golden} is the golden tree for read model build "
             f"{saved.get('build')} (built_at {saved.get('built_at')}), but the "
             f"model is build {build} (built_at {built_at}). Goldens and model "
             f"must be the same build; regenerate the goldens or pass the "
             f"tree that matches this build.")


def check_goldens(dist: Path, golden: Path | None = None):
    """B4: byte-identical to the goldens, zero normalization.

    The plain gate checks the committed fixture baseline; the self-test's
    subprocess checks the run's own scratch copy — a plant against the
    committed goldens would write residue into the live working tree, and
    an interrupted run's residue must never be able to flip the next
    verdict (observed 2026-12-14 during the #539 merge). model.json is
    the manifest, not a rendered page, so it is excluded from the byte diff
    and checked by check_golden_manifest instead. The binary about portrait is
    excluded for the same reason: the about gate grades it and byte-checks
    the built copy.
    """
    if golden is None:
        golden = GOLDEN
    result = subprocess.run(
        ["diff", "-r", "--exclude=" + MANIFEST,
         "--exclude=assets",
         str(golden), str(dist)],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        fail("goldens", f"fresh render differs from committed goldens:\n{result.stdout[:500]}{result.stderr[:500]}")


def check_search_index(dist: Path, expected_rows: list):
    """The suggest index's item slice is the model's named rows, ascending,
    (id, name) compared (B9/B12; the name since D1's class — an id-only
    check cannot see a renamed row); every entry is kind-honest AND
    link-honest: only kinds whose pages the render emits ride the index,
    and every url resolves to a page that exists — no null url, no link
    to a 404."""
    index = json.loads((dist / "search.json").read_text())
    items = [[e["id"], e["name"]] for e in index if e["kind"] == "item"]
    if items != expected_rows:
        detail = next(
            (f"row {n}: rendered {g}, the model names {w}"
             for n, (g, w) in enumerate(zip(items, expected_rows)) if g != w),
            f"rendered {len(items)} rows, the model names {len(expected_rows)}",
        )
        fail("search-index", f"search.json item (id, name) rows are not the "
             f"model's named rows: {detail}")
    # A kind rides the index only if this render emitted its page directory
    # — derived from the tree, never a literal list of kinds (the quest
    # slice adds its kind the day its pages ship).
    page_kinds = {"item", "spell"}
    if (dist / "quest").is_dir():
        page_kinds.add("quest")
    if (dist / "npc").is_dir():
        # The NPC slice (CAPABILITIES row 4) ships /npc/<id>/ pages; the kind
        # rides the index only when the tree carries its pages, per B9.
        page_kinds.add("npc")
    if (dist / "zone").is_dir():
        # The zone slice (t_1c9aa4bc) ships /zone/<area_id>/ pages from the
        # read model's r_zones rows; the kind rides the index only when the
        # tree carries those pages.
        page_kinds.add("zone")
    for entry in index:
        if entry["kind"] not in page_kinds:
            fail("search-index", f"unknown kind {entry['kind']!r} — a kind without pages does not ride the index")
        if entry["url"] != f"/{entry['kind']}/{entry['id']}/":
            fail("search-index", f"bad url {entry['url']!r}")
        if not (dist / entry["url"].lstrip("/") / "index.html").is_file():            fail("search-index", f"{entry['kind']} {entry['id']} links {entry['url']!r} — no such page exists")


def drop_expectations(model: Path):
    """The drop-section truth the model itself names: overlay rows per item
    (in the table's own (item_id, source_kind, source_id) order), the
    quest-objective item set, and nothing hardcoded (B9's rule, one table
    further down the seam)."""
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        def table_exists(name):
            return conn.execute(
                "select count(*) from sqlite_master where type='table' and name=?",
                (name,)).fetchone()[0] > 0
        rows = {}
        if table_exists("item_source_overlay"):
            for item_id, sk, sid in conn.execute(
                    "select item_id, source_kind, source_id from item_source_overlay"
                    " order by item_id, source_kind, source_id"):
                rows.setdefault(item_id, []).append((sk, sid))
        objectives = set()
        if table_exists("r_quest_objectives"):
            objectives = {r[0] for r in conn.execute(
                "select distinct target_id from r_quest_objectives"
                " where kind='item' and target_id is not null")}
    finally:
        conn.close()
    return rows, objectives


def check_drop_sources(dist: Path, model: Path):
    """The quest-only-drop section answers to the overlay table, cell for
    cell, and to nothing else:

    - an item the overlay covers renders every row, in the table's own
      order, each row stamped with the dataset's version and sha256 — and
      never the absence sentence (that would be a lie of the opposite sign);
    - a quest objective with no overlay row carries the absence sentence.
      The read model carries no served `item_sources`, so the renderer
      cannot tell a true gap item from one the KB serves some other way —
      the sentence it renders claims only what the model knows, and this
      rule enforces that it is present for every objective without rows;
    - any other item renders neither: a silent item is not a lie, a
      phantom section is.

    The source model may predate the overlay (a named absence at build
    time): then every expectation is empty and the rule demands the section
    be absent everywhere — a page that renders drops from a model that has
    none is exactly the defect this rule kills.
    """
    rows, objectives = drop_expectations(model)
    for id_ in sorted(int(p.name) for p in (dist / "item").iterdir()):
        raw = (dist / "item" / str(id_) / "index.html").read_text()
        expected = rows.get(id_, [])
        found = [
            (kind, int(sid)) for kind, sid in re.findall(
                r'<tr data-drop-source="([a-z]+):(\d+)">', raw)
        ]
        absence = 'data-field="quest_drop_sources" data-absent="1"' in raw
        if expected:
            if absence:
                fail("drop-sources", f"item {id_}: the overlay covers it but the page claims absence")
            if found != expected:
                fail("drop-sources",
                     f"item {id_}: rendered drop rows {found} != the model's {expected}")
            for m in re.finditer(r'<tr data-drop-source="[^"]+">(.*?)</tr>', raw, re.DOTALL):
                segment = m.group(1)
                for pin in ("data-version=", "data-sha256=", 'data-tier="server"'):
                    if pin not in segment:
                        fail("drop-sources",
                             f"item {id_}: a drop row lacks {pin.rstrip('=')} — unprovenanced provenance")
        elif id_ in objectives:
            if found:
                fail("drop-sources", f"item {id_}: no overlay rows but the page renders {found}")
            if not absence:
                fail("drop-sources",
                     f"item {id_}: a quest objective with no overlay row must say so honestly")
        elif found or absence:
            fail("drop-sources",
                 f"item {id_}: neither objective nor overlay item — the section must not appear")


# The bottom-of-page relation tables (Wowhead's "Related" strip, our own
# sources): one `<section class="relation-table" data-relation="<marker>">`
# whose `<h2>` carries the row count and whose rows link in-tree pages.
_RELATION_SECTION = re.compile(
    r'<section class="relation-table" data-relation="([^"]+)">\s*'
    r"<h2>(.*?) \((\d+)\)</h2>\s*.*?</section>",
    re.S,
)


def relation_row_counts(model: Path) -> dict:
    """item id -> {marker: rows the store gives that relation table}.

    Each query mirrors the renderer's own join exactly, so a page is checked
    against the persisted store at render time — never against a literal.
    The store is the only source: a reward row whose quest the model lacks
    never enters the count, an orphan reagent row (no recipe) never becomes
    a recipe, and an objective row is one row per quest. A model without a
    group's table answers no rows for that marker, and the page then owes no
    table at all.
    """
    queries = {
        "reward-from": "select r.item_id, count(*) from r_quest_rewards r "
                       "join r_quests q on q.id = r.quest_id group by r.item_id",
        "sold-by": "select item_id, count(*) from r_npc_vendor group by item_id",
        "created-by": "select output_item_id, count(*) from r_recipes "
                      "where output_item_id is not null group by output_item_id",
        "reagent-for": "select rr.item_id, count(distinct rr.spell_id) "
                       "from r_recipe_reagents rr "
                       "join r_recipes r on r.spell_id = rr.spell_id "
                       "where rr.item_id is not null group by rr.item_id",
        "objective-of": "select target_id, count(distinct quest_id) "
                        "from r_quest_objectives where kind = 'item' "
                        "and target_id is not null group by target_id",
    }
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        present = {row[0] for row in conn.execute(
            "select name from sqlite_master where type='table'")}
        out: dict = {}
        for marker, sql in queries.items():
            table = sql.split("from ", 1)[1].split()[0]
            if table not in present:
                continue
            for item_id, rows in conn.execute(sql):
                out.setdefault(item_id, {})[marker] = rows
        return out
    finally:
        conn.close()


def check_relation_tables(dist: Path, model: Path, fixture_traps: bool = True):
    """The persisted relation tables answer to the store, not to a literal.

    - every `data-relation` section's heading count equals its row count
      (the number a visitor reads is the table they can count);
    - a section with zero rows is not emitted at all — Wowhead's own
      hide-when-empty rule (item 19019 shows 3 of ~19 possible item tabs),
      and the reason an item page never advertises a section it cannot fill;
    - every row links an in-tree page (`/kind/id/`), never off-page, and a
      row with no link must carry an absence sentence instead of a blank
      cell;
    - "Reward from" is cross-checked against `r_quest_rewards`: the store
      names an item's reward quests, the page must render exactly that
      number of rows, and an item the store gives no reward row must render
      no section (a table the store cannot fill is the phantom this kills).
    """
    expected = relation_row_counts(model)
    for id_ in sorted(int(p.name) for p in (dist / "item").iterdir()):
        raw = (dist / "item" / str(id_) / "index.html").read_text()
        markers = []
        declared_by_marker = {}
        for match in _RELATION_SECTION.finditer(raw):
            marker, _label, declared = match.group(1), match.group(2), int(match.group(3))
            markers.append(marker)
            declared_by_marker[marker] = declared
            section = match.group(0)
            tbody = re.search(r"<tbody>(.*?)</tbody>", section, re.S)
            body = tbody.group(1) if tbody else ""
            rows = re.findall(r"<tr\b", body)
            if not rows:
                fail(
                    "relation-table-empty",
                    f"item {id_}: the {marker} table renders with no rows — a "
                    "table the store cannot fill must be omitted, not an empty box",
                )
            if declared != len(rows):
                fail(
                    "relation-table-count",
                    f"item {id_}: the {marker} heading claims ({declared}) but "
                    f"the table carries {len(rows)} rows",
                )
            for row_html in re.findall(r"<tr\b.*?</tr>", body, re.S):
                hrefs = re.findall(r'href="([^"]*)"', row_html)
                for href in hrefs:
                    if not href.startswith("/") or href.startswith("//"):
                        fail(
                            "relation-table-internal-links",
                            f"item {id_}: the {marker} table links {href!r}, "
                            "not an in-tree page of ours",
                        )
                if not hrefs and 'data-absent="1"' not in row_html:
                    fail(
                        "relation-table-absence",
                        f"item {id_}: a {marker} row carries no link and no "
                        "absence sentence — an empty cell is not an answer",
                    )
        if len(set(markers)) != len(markers):
            fail("relation-table-count", f"item {id_}: a relation marker renders more than once")
        want = expected.get(id_, {})
        for marker, rows_wanted in want.items():
            rule = ("reward-table-missing" if marker == "reward-from"
                    else "relation-table-missing")
            if marker not in declared_by_marker:
                fail(
                    rule,
                    f"item {id_}: the store names {rows_wanted} row(s) for the "
                    f"{marker} relation but the page renders no such table",
                )
            if declared_by_marker[marker] != rows_wanted:
                fail(
                    "relation-table-count",
                    f"item {id_}: the {marker} table renders "
                    f"{declared_by_marker[marker]} row(s) but the store gives "
                    f"{rows_wanted}",
                )
        for marker in declared_by_marker:
            if marker not in want:
                rule = ("reward-table-invented" if marker == "reward-from"
                        else "relation-table-invented")
                fail(
                    rule,
                    f"item {id_}: the page renders a {marker} table for an "
                    "item the store gives no such relation",
                )

    if not fixture_traps:
        return
    # The fixture half: the rows that prove each branch of the store join —
    # a KB `item_sources` quest (2), a pinned-dataset quest (705), and a
    # choice-slot reward (700) — and the rep row that must never become an
    # item relation.
    page868 = (dist / "item" / "868" / "index.html").read_text()
    if 'href="/quest/2/"' not in page868 or 'href="/quest/705/"' not in page868:
        fail(
            "reward-table-missing",
            "item 868: both the KB's quest 2 and the pinned dataset's quest "
            "705 must link their quest pages",
        )
    page870 = (dist / "item" / "870" / "index.html").read_text()
    if 'href="/quest/700/"' not in page870:
        fail(
            "reward-table-missing",
            "item 870: the choice-slot reward (quest 700) must link its quest page",
        )
    for id_ in (100,):
        # item 874 owns an objective-of table since the feasible-relations
        # card, so it is no longer the zero page; item 100 still is.
        if "relation-table" in (dist / "item" / str(id_) / "index.html").read_text():
            fail(
                "relation-table-empty",
                f"item {id_}: the store gives it no reward quest — it must "
                "render no section at all",
            )
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        rep_rows = conn.execute(
            "select count(*) from r_quest_rewards where item_id = 87").fetchone()[0]
    finally:
        conn.close()
    if rep_rows:
        fail(
            "reward-table-invented",
            "item 87: the fixture's reputation reward row (kind `rep`) landed "
            "in r_quest_rewards — it is not an item relation",
        )


def inject_page_count(dist: Path):
    """A page the model never named appears in the rendered tree."""
    ghost = dist / "item" / "999"
    ghost.mkdir(parents=True, exist_ok=True)
    (ghost / "index.html").write_text(
        (dist / "item" / "868" / "index.html").read_text()
    )
    return ghost


def inject_search_index(dist: Path):
    """The suggest index drops its first entry: no longer the model's set."""
    path = dist / "search.json"
    pristine = path.read_text()
    path.write_text(json.dumps(json.loads(pristine)[1:]))
    return pristine


def plant_external_reference(page_html: str, style: str) -> str:
    """Plant an off-page reference in the quote style the rule must read."""
    anchor = "</main>" if "</main>" in page_html else "</body>"
    tags = {
        "link-double": '<link href="https://cdn.example/x.css" rel="stylesheet">',
        "link-single": "<link href='https://cdn.example/x.css' rel='stylesheet'>",
        "link-unquoted": '<link href=https://cdn.example/x.css rel=stylesheet>',
        "img-single": "<img src='https://cdn.example/x.png' alt='x'>",
    }
    if style not in tags:
        raise AssertionError(style)
    return page_html.replace(anchor, tags[style] + anchor, 1)


def plant_page(rule: str, page_html: str) -> str:
    """The planted defect for the page-carried rules: the exact lie each
    rule exists to catch."""
    if rule == "provenance-completeness":
        return page_html.replace(' data-tier="kb"', "", 1)
    if rule == "absence-sentences":
        # Empty the first field-naming absence — the exact defect B7 names.
        return re.sub(
            r'(data-absent="1">)the KB records no [a-z_]+ for this item(</td>)', r"\1\2", page_html, count=1
        )
    if rule == "server-tier-pins":
        return page_html.replace(' data-sha256="', ' data-xsha="', 1)
    if rule == "no-host-paths":
        # The shell's main tag carries id/class now; the plant must attach
        # the leak to whatever element opens the shell, not to a bare "<main>".
        return re.sub(r"<main\b", '<main data-leak="/home/ian"', page_html, count=1)
    if rule == "no-clock":
        return page_html.replace("</main>", "<p>3 days old</p></main>")
    if rule == "escaping":
        return page_html.replace("&lt;v2&gt;", "<v2>")
    if rule == "visible-source":
        return page_html.replace("source: wow_forever.db", "source: redacted")
    if rule == "server-tier-pins-overlay":
        # The overlay-specific B8 plant: a drop row that loses its dataset
        # pins (version/commit) while keeping the tier claim.
        return page_html.replace(' data-version="', ' data-xversion="', 1)
    if rule == "drop-sources":
        # Whichever page the scenario hands in: a covered page loses one
        # overlay row; a gap page loses its absence sentence.
        if '<tr data-drop-source="' in page_html:
            return re.sub(r'<tr data-drop-source="[^"]+">.*?</tr>', "", page_html, count=1, flags=re.DOTALL)
        return re.sub(
            r'<td colspan="5" class="absent" data-field="quest_drop_sources"[^>]*>.*?</td>',
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "item-link-styled":
        # The exact anchor the shared component replaced: no class, no tier,
        # no brackets — what nine ad-hoc `format!` sites emitted.
        return re.sub(
            r'<a class="item-link" href="(/item/\d+/)"[^>]*><span class="[^"]*">\[([^\]]*)\]</span></a>',
            lambda m: '<a href="%s">%s</a>' % (m.group(1), m.group(2)),
            page_html, count=1)
    if rule == "item-link-tier":
        # One tier off: the mention claims a colour the model does not give
        # that item.
        return re.sub(r'<span class="q-(?!legendary)[a-z]+">',
                      '<span class="q-legendary">', page_html, count=1)
    if rule == "item-link-bracket":
        # The brackets dropped: coloured still, but no longer the client's
        # mention the card asks for.
        return re.sub(r'(<span class="q-[a-z]+">)\[([^\]]*)\]',
                      r'\1\2', page_html, count=1)

    if rule == "quality-coloured":
        # The exact defect: the card loses its tier class and the name
        # renders as ordinary ink.
        return re.sub(r'<div class="item-card q-[a-z]+"', '<div class="item-card"',
                      page_html, count=1)
    if rule == "no-wowhead-citations":
        # The exact pre-removal render: the citation as the renderer used
        # to emit it, stamped like every other row — the lie the removal
        # guard exists to catch, on whichever page the scenario hands in.
        built = re.search(r'data-built-at="([^"]+)"', page_html).group(1)
        row = ('<tr><th scope="row">Wowhead</th><td data-field="wowhead" '
               'data-value="https://www.wowhead.com/item=869" '
               'data-source="wow_forever.db/items/869" '
               f'data-built-at="{built}" data-tier="kb" >'
               'https://www.wowhead.com/item=869 <small class="src">'
               'source: wow_forever.db/items/869</small></td></tr>')
        return page_html.replace("</table>", row + "</table>", 1)
    if rule == "external-resources":
        anchor = "</main>" if "</main>" in page_html else "</body>"
        return page_html.replace(anchor, f'<script src="https://cdn.example/x.js"></script>{anchor}', 1)
    if rule == "model-render":
        # The block dropped outright — the page that shows no answer at all
        # (no render, no sentence): the silent gap the rule exists to stop.
        return re.sub(
            r'<figure class="render">.*?</figure>'
            r'|<p class="render render-none" data-render="absent">.*?</p>',
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "model-render-twice":
        # Two answers on one page: whatever state the page carries, a second
        # one is appended — a figure and its absence side by side is the
        # shape a "fall back" regression would ship.
        m = re.search(
            r'(<figure class="render">.*?</figure>'
            r'|<p class="render render-none" data-render="absent">.*?</p>)',
            page_html, flags=re.DOTALL)
        assert m is not None, "the page carries no model state to duplicate"
        return page_html.replace(
            m.group(1),
            m.group(1) + '<p class="render render-none" data-render="absent">'
            + RENDER_ABSENCE + "</p>", 1)
    if rule == "model-render-kind":
        # The same number is a different entity under the other kind.
        return page_html.replace('src="/renders/item/', 'src="/renders/npc/', 1)
    if rule == "model-render-other-id":
        # A real warm file, the wrong item: the page looks correct and shows
        # somebody else's model.
        return re.sub(r'src="/renders/item/\d+\.png"',
                      'src="/renders/item/999999.png"', page_html, count=1)
    if rule == "model-render-buried":
        # Inside the card, but under the fact rows instead of leading it.
        m = re.search(r'(<figure class="render">.*?</figure>)', page_html, re.DOTALL)
        assert m is not None, "the page carries no figure to move"
        moved = page_html.replace(m.group(1), "", 1)
        return moved.replace("</table>", "</table>" + m.group(1), 1)

    if rule == "relation-table-count":
        # One row removed from "Reward from" while the heading keeps its
        # count: the number a visitor reads no longer matches the rows.
        return re.sub(
            r'(data-relation="reward-from">\s*<h2>[^<]*</h2>.*?<tbody>)<tr\b.*?</tr>',
            r"\1", page_html, count=1, flags=re.DOTALL)
    if rule == "relation-table-internal-links":
        # A relation row that leaves our tree for someone else's page.
        return page_html.replace(
            'href="/quest/700/"', 'href="https://example.com/quest/700/"', 1)
    if rule == "relation-table-empty":
        # A section the store cannot fill, rendered anyway as an empty box.
        section = ('<section class="relation-table" data-relation="outfits">'
                   '<h2>Outfits (0)</h2><div class="table-wrap">'
                   '<table><thead><tr><th scope="col">Outfit</th></tr></thead>'
                   '<tbody></tbody></table></div></section>')
        return page_html.replace("</main>", section + "</main>", 1)
    if rule == "relation-table-absence":
        # A row that is neither a link nor a sentence: an empty answer.
        return page_html.replace('<td><a href="/quest/2/">Quest 1</a></td>',
                                 "<td>Quest 1</td>", 1)
    if rule == "reward-table-missing":
        # The store names reward quests; the page renders no table at all.
        return re.sub(
            r'<section class="relation-table" data-relation="reward-from">.*?</section>\n?',
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "reward-table-invented":
        # A filled "Reward from" table for an item the store gives nothing.
        section = ('<section class="relation-table" data-relation="reward-from">'
                   '<h2>Reward from (1)</h2><div class="table-wrap">'
                   '<table><thead><tr><th scope="col">Quest</th></tr></thead>'
                   '<tbody><tr><td><a href="/quest/700/">The Example Bounty</a></td></tr></tbody>'
                   '</table></div></section>')
        return page_html.replace("</main>", section + "</main>", 1)
    if rule == "relation-table-missing":
        # The store names a vendor stock row; the page renders no Sold by
        # table at all.
        return re.sub(
            r'<section class="relation-table" data-relation="sold-by">.*?</section>\n?',
            "", page_html, count=1, flags=re.DOTALL)
    if rule == "relation-table-invented":
        # A filled Sold by table for an item the store never stocks.
        section = ('<section class="relation-table" data-relation="sold-by">'
                   '<h2>Sold by (1)</h2><div class="table-wrap">'
                   '<table><thead><tr><th scope="col">Vendor</th></tr></thead>'
                   '<tbody><tr><td><a href="/npc/1/">NPC 1</a></td></tr></tbody>'
                   '</table></div></section>')
        return page_html.replace("</main>", section + "</main>", 1)
    raise AssertionError(rule)


def fixture_png() -> bytes:
    """A deterministic 8x8 RGBA PNG — fixture bytes, never client art."""
    import struct
    import zlib

    def chunk(kind: bytes, data: bytes) -> bytes:
        return (struct.pack(">I", len(data)) + kind + data
                + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF))

    ihdr = struct.pack(">IIBBBBB", 8, 8, 8, 6, 0, 0, 0)
    raw = b"".join(b"\x00" + b"\xa0\xc0\xe0\xff" * 8 for _ in range(8))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr)
            + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def fixture_root() -> Path:
    """The scratch root this run's parent named — never a shared fixed path."""
    value = os.environ.get(ROOT_ENV)
    if not value:
        fail(
            "fixture-root",
            f"--from-self-test without ${ROOT_ENV}: the parent self-test run "
            "names its own scratch root, and this mode refuses to guess one "
            "(a shared or stale root is exactly the leftover state that "
            "flips a verdict)",
        )
    return Path(value)


def from_self_test():
    """The full pipeline over the (possibly planted) tree — every plant is
    validated against every rule, not just the one it targets."""
    root = fixture_root()
    model = root / "kbroot/wow-sync/databases/recipes/wow-forever-db/wow_read.db"
    # The icon scenarios re-point this run at their own tree and their own
    # golden baseline (a tree rendered WITH an icons fixture); the default
    # is the main scenario's tree against the fixture baseline.
    dist = Path(os.environ.get(DIST_ENV) or root / "dist")
    golden = Path(os.environ[GOLDEN_ENV]) if GOLDEN_ENV in os.environ else root / "golden"
    expected_rows, _skipped = expected_from_model(model)
    check_page_set(dist, [row[0] for row in expected_rows])
    check_pages(dist, model_stamps(model), model)
    check_item_links(dist, model)
    check_icons(dist)
    check_drop_sources(dist, model)
    check_relation_tables(dist, model)
    check_search_index(dist, expected_rows)
    check_golden_manifest(model, golden)
    check_goldens(dist, golden=golden)


def self_test(dist: Path, expected_rows: list, expected_skipped: int):
    """Each planted defect must turn its named check red — else the gate lies.

    Every scenario runs the FULL pipeline (page set, pages, search index,
    goldens), because a plant that only ever met check_pages could not
    prove the golden or search-index rules fire at all (refuted: CI's
    --self-test never executed them, and a tampered golden exited 0).
    """
    def run_gate():
        return subprocess.run(
            [sys.executable, str(Path(__file__).resolve()), "--from-self-test"],
            capture_output=True, text=True,
        )

    def expect_red(rule: str, proc):
        out = proc.stdout + proc.stderr
        if f"FAIL {rule}:" not in out:
            print(f"ITEM_PAGE_GATE SELF-TEST FAIL: planted {rule} did not turn the gate red")
            print(out)
            sys.exit(1)
        print(f"planted {rule}: refused by name")

    expected_ids = [row[0] for row in expected_rows]

    scenarios = [
        # (rule, page whose pristine bytes the plant mutates, plant fn)
        ("provenance-completeness", "item/872/index.html",
         lambda: plant_page("provenance-completeness", read_pristine("item/872/index.html"))),
        ("absence-sentences", "item/870/index.html",
         lambda: plant_page("absence-sentences", read_pristine("item/870/index.html"))),
        ("server-tier-pins", "item/872/index.html",
         lambda: plant_page("server-tier-pins", read_pristine("item/872/index.html"))),
        # The overlay row's dataset pins: the amended B8 must catch a drop
        # row that claims server tier without its version/commit.
        ("server-tier-pins", "item/868/index.html",
         lambda: plant_page("server-tier-pins-overlay", read_pristine("item/868/index.html"))),
        ("no-host-paths", "item/872/index.html",
         lambda: plant_page("no-host-paths", read_pristine("item/872/index.html"))),
        ("no-clock", "item/872/index.html",
         lambda: plant_page("no-clock", read_pristine("item/872/index.html"))),
        ("escaping", "item/874/index.html",
         lambda: plant_page("escaping", read_pristine("item/874/index.html"))),
        # The drop section: a covered page must keep every overlay row, a
        # gap page must keep its honest absence.
        ("drop-sources", "item/868/index.html",
         lambda: plant_page("drop-sources", read_pristine("item/868/index.html"))),
        ("drop-sources", "item/869/index.html",
         lambda: plant_page("drop-sources", read_pristine("item/869/index.html"))),
        # The shared item mention (this card): a cross-page mention that
        # loses the component's class, its tier or its brackets must die by
        # name. The npc page carries mentions of several tiers.
        ("item-link-styled", "npc/1/index.html",
         lambda: plant_page("item-link-styled", read_pristine("npc/1/index.html"))),
        ("item-link-tier", "npc/1/index.html",
         lambda: plant_page("item-link-tier", read_pristine("npc/1/index.html"))),
        ("item-link-bracket", "npc/1/index.html",
         lambda: plant_page("item-link-bracket", read_pristine("npc/1/index.html"))),
        # The citation removal (t_0f5749e6): a page that grows a Wowhead
        # citation again — the exact pre-removal render — must die by name.
        # The quality class (this card): an item page whose card loses its
        # tier class must die by name.
        ("quality-coloured", "item/868/index.html",
         lambda: plant_page("quality-coloured", read_pristine("item/868/index.html"))),
        ("no-wowhead-citations", "item/869/index.html",
         lambda: plant_page("no-wowhead-citations", read_pristine("item/869/index.html"))),
        ("visible-source", "item/872/index.html",
         lambda: plant_page("visible-source", read_pristine("item/872/index.html"))),
        ("external-resources", "item/872/index.html",
         lambda: plant_page("external-resources", read_pristine("item/872/index.html"))),
        # The landing carries the same rule (the tree the rule originally missed).
        ("external-resources", "index.html",
         lambda: plant_page("external-resources", read_pristine("index.html"))),
        # The link/img branches, in every quote style the rule must read
        # (t_8ad45bd9's refuted verdict: double-quote-only href parsing).
        ("external-resources", "item/872/index.html",
         lambda: plant_external_reference(
             read_pristine("item/872/index.html"), "link-double")),
        ("external-resources", "index.html",
         lambda: plant_external_reference(
             read_pristine("index.html"), "link-single")),
        ("external-resources", "item/870/index.html",
         lambda: plant_external_reference(
             read_pristine("item/870/index.html"), "link-unquoted")),
        ("external-resources", "item/869/index.html",
         lambda: plant_external_reference(
             read_pristine("item/869/index.html"), "img-single")),
        # The model block (t_ae4bc509): a cold page that drops the block has
        # no state at all, and a page carrying two states has no single
        # answer to "does this item have a model".
        ("model-render", "item/872/index.html",
         lambda: plant_page("model-render", read_pristine("item/872/index.html"))),
        ("model-render", "item/870/index.html",
         lambda: plant_page("model-render-twice", read_pristine("item/870/index.html"))),

        # The bottom relation tables (this card): the heading count, an
        # off-tree link, an empty box, an empty answer, a table the store
        # fills but the page omits, and a table the store cannot fill.
        ("relation-table-count", "item/868/index.html",
         lambda: plant_page("relation-table-count", read_pristine("item/868/index.html"))),
        ("relation-table-internal-links", "item/870/index.html",
         lambda: plant_page("relation-table-internal-links", read_pristine("item/870/index.html"))),
        ("relation-table-empty", "item/874/index.html",
         lambda: plant_page("relation-table-empty", read_pristine("item/874/index.html"))),
        ("relation-table-absence", "item/868/index.html",
         lambda: plant_page("relation-table-absence", read_pristine("item/868/index.html"))),
        ("reward-table-missing", "item/868/index.html",
         lambda: plant_page("reward-table-missing", read_pristine("item/868/index.html"))),
        ("reward-table-invented", "item/874/index.html",
         lambda: plant_page("reward-table-invented", read_pristine("item/874/index.html"))),
        # The same pair for the four non-quest relations: a table the store
        # fills but the page omits, and a table the store cannot fill.
        ("relation-table-missing", "item/868/index.html",
         lambda: plant_page("relation-table-missing", read_pristine("item/868/index.html"))),
        ("relation-table-invented", "item/100/index.html",
         lambda: plant_page("relation-table-invented", read_pristine("item/100/index.html"))),
    ]
    pristine_pages = {rel: (dist / rel).read_text() for _, rel, _ in scenarios}
    pristine_search = (dist / "search.json").read_text()
    pristine_golden = (GOLDEN / "index.html").read_text()
    pristine_manifest = (GOLDEN / MANIFEST).read_text()

    # Clean-room rule 1: the goldens plant never touches the committed
    # goldens. The subprocess verifies against this run's own scratch copy
    # — a plant into site/golden/ is residue in the live working tree, and
    # an interrupted run's residue flipped the next gate's verdict during
    # the #539 merge (a false red, the cheap version of the expensive
    # failure).
    golden_copy = dist.parent / "golden"
    shutil.copytree(GOLDEN, golden_copy)

    # Clean-room rule 2: the baseline must be green BEFORE any plant. If
    # the freshly rendered tree is already red, whatever is being read is
    # leftover state, not this run's plants — refuse by name instead of
    # misreporting a verdict about residue as a verdict about a plant.
    baseline = run_gate()
    if baseline.returncode != 0:
        print("ITEM_PAGE_GATE SELF-TEST FAIL: stale-plant-residue — the "
              "freshly rendered tree is red before any plant was applied; "
              "refusing to plant (the verdict below is about leftover "
              "state, not this run's defects):")
        print(baseline.stdout + baseline.stderr)
        sys.exit(1)

    # --- the replacement-pending receipt (this card) -------------------
    # The fixture serves the stale 1.12.1 extract, so the baseline page
    # carries the note. Two plants on that side: the note stripped (the
    # build serving the stale extract without it) and the old
    # "The server says / same build" receipt restored (the wording the
    # ruling forbids). Both must refuse by name. They are appended BEFORE
    # the scenario loop below, so the run actually exercises them.
    stale_note = json.loads(
        (REPO / "docs/durability-source-registry.json").read_text()
    )["sources"]["cmangos-item-durability-1.12.1"]["note"]

    def strip_src_note(page_html: str) -> str:
        return re.sub(r'<p class="src-note">.*?</p>\n?', "", page_html,
                      count=1, flags=re.DOTALL)

    def restore_server_receipt(page_html: str) -> str:
        return (page_html
                .replace('data-verb="The-extract-is-stale"',
                         'data-verb="The-server-says"')
                .replace('data-age="replacement pending"',
                         'data-age="same build"')
                .replace('>The extract is stale</span>',
                         '>The server says</span>')
                .replace('>replacement pending</span>',
                         '>same build</span>'))

    scenarios.append(("durability-replacement-pending", "item/872/index.html",
                      lambda: strip_src_note(pristine_pages["item/872/index.html"])))
    scenarios.append(("durability-replacement-wording", "item/872/index.html",
                      lambda: restore_server_receipt(
                          pristine_pages["item/872/index.html"])))

    def read_pristine(rel: str) -> str:
        return pristine_pages[rel]

    try:
        for rule, rel, plant in scenarios:
            # Restore-before-plant AND restore-after: the plant/verify
            # cycle is idempotent — every scenario runs against exactly
            # one live defect, regardless of what ran before it.
            (dist / rel).write_text(pristine_pages[rel])
            (dist / rel).write_text(plant())
            expect_red(rule, run_gate())
            (dist / rel).write_text(pristine_pages[rel])

        # Current-extract build: the same fixture, re-built with the registry
        # saying current and a fresh sha, so the note yields and the claim
        # renders with the value. The gate must pass it — and must refuse the
        # same page once the stale note is put back.
        root = fixture_root()
        claim = "current tier-2 extract (replacing stale 1.12.1) says {value}"
        current_registry = root / "registry-current.json"
        document = json.loads(
            (REPO / "docs/durability-source-registry.json").read_text()
        )
        document["sources"]["cmangos-item-durability-1.12.1"]["status"] = "current"
        document["sources"]["cmangos-item-durability-1.12.1"]["claim"] = claim
        document["sources"]["cmangos-item-durability-1.12.1"].pop("note", None)
        current_registry.write_text(json.dumps(document, indent=2) + "\n",
                                   encoding="utf-8")
        new_sha = "f" * 64
        model_path = root / "kbroot/wow-sync/databases/recipes/wow-forever-db/wow_read.db"
        connection = sqlite3.connect(model_path)
        backup = {}
        try:
            for key, value in (
                ("durability_replacement_status", "current"),
                ("durability_replacement_note", ""),
                ("durability_replacement_claim", claim),
                ("durability_sha256", new_sha),
            ):
                row = connection.execute(
                    "select value from read_model_meta where key=?", (key,)
                ).fetchone()
                backup[key] = row[0] if row else ""
                connection.execute("update read_model_meta set value=? where key=?",
                                   (value, key))
            connection.commit()
        finally:
            connection.close()
        dist_current = root / "dist-current"
        render(model_path, dist_current)
        golden_current = root / "golden-current"
        shutil.copytree(GOLDEN, golden_current)
        shutil.copy2(dist_current / "item/872/index.html",
                     golden_current / "item/872/index.html")
        os.environ[DIST_ENV] = str(dist_current)
        os.environ[GOLDEN_ENV] = str(golden_current)
        os.environ[DURABILITY_REGISTRY_ENV] = str(current_registry)
        try:
            baseline = run_gate()
            if baseline.returncode != 0:
                print("ITEM_PAGE_GATE SELF-TEST FAIL: the current-extract build "
                      "is refused with the note yielded — the switch does not "
                      "work. Verdict:")
                print(baseline.stdout + baseline.stderr)
                sys.exit(1)
            current_page = (dist_current / "item/872/index.html").read_text()
            planted_note = re.sub(
                r'(<tr id="claim-max_durability".*?</td>)',
                lambda m: m.group(1)[:-len("</td>")]
                + f'<p class="src-note">{stale_note}</p></td>',
                current_page, count=1, flags=re.DOTALL,
            )
            (dist_current / "item/872/index.html").write_text(planted_note)
            expect_red("durability-stale-note-on-current", run_gate())
        finally:
            # Put the main fixture back to its stale standing so the plain
            # gate that follows sees the same build it started with.
            connection = sqlite3.connect(model_path)
            try:
                for key, value in backup.items():
                    connection.execute(
                        "update read_model_meta set value=? where key=?", (value, key))
                connection.commit()
            finally:
                connection.close()
            os.environ.pop(DIST_ENV, None)
            os.environ.pop(GOLDEN_ENV, None)
            os.environ.pop(DURABILITY_REGISTRY_ENV, None)

        # Whole-tree plants: a ghost page, a truncated index, a tampered
        # golden (the scratch copy — never the committed one).
        ghost = inject_page_count(dist)
        expect_red("page-count", run_gate())
        shutil.rmtree(ghost)

        inject_search_index(dist)
        expect_red("search-index", run_gate())
        (dist / "search.json").write_text(pristine_search)

        # D1's class, item flavour: a renamed row — every id stays honest,
        # the name the visitor reads lies. The rule reads (id, name).
        planted = json.loads(pristine_search)
        target = next(e for e in planted if e["kind"] == "item")
        target["name"] = "Renamed Behind The Model's Back"
        (dist / "search.json").write_text(json.dumps(planted))
        expect_red("search-index", run_gate())
        (dist / "search.json").write_text(pristine_search)

        (golden_copy / "index.html").write_text(pristine_golden.replace("</h1>", "tampered</h1>", 1))
        expect_red("goldens", run_gate())
        (golden_copy / "index.html").write_text(pristine_golden)

        # The manifest pin: a golden tree from a different build must refuse
        # by name, not diff into a wall of bytes. (The fixture build vs the
        # old real-model baseline is exactly this mistake.)
        tampered_manifest = json.loads(pristine_manifest)
        tampered_manifest["build"] = "1.60.1.99999"
        (golden_copy / MANIFEST).write_text(json.dumps(tampered_manifest, indent=2) + "\n")
        expect_red("golden-model-pin", run_gate())
        (golden_copy / MANIFEST).write_text(pristine_manifest)

        # The client's icon tier (t_d051900b): a SECOND tree rendered WITH
        # an icons fixture, so the icon rules fire against real stamps. The
        # subprocess re-points at this tree and its own golden baseline via
        # the env — the committed goldens are never touched.
        root = fixture_root()
        model = root / "kbroot/wow-sync/databases/recipes/wow-forever-db/wow_read.db"
        icons_fixture = root / "icons-fixture"
        icons_fixture.mkdir()
        (icons_fixture / "index.tsv").write_text(
            "# fixture index\nbuild\t1.60.1.99999\n"
            "item\t869\t123456\nitem\t870\t654321\nencrypted\t654321\n",
            encoding="utf-8",
        )
        (icons_fixture / "123456.png").write_bytes(fixture_png())
        dist_icons = root / "dist-icons"
        render(model, dist_icons, icons=icons_fixture)

        # The three honest states, asserted once on the clean render: 869
        # draws its icon, 870 names its icon TACT-encrypted, 868 (absent
        # from the fixture) says the client records no icon.
        page869 = (dist_icons / "item/869/index.html").read_text()
        page870 = (dist_icons / "item/870/index.html").read_text()
        page868 = (dist_icons / "item/868/index.html").read_text()
        if '<img src="/icon/123456.png"' not in page869:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the icons render drew no "
                  "icon for the covered item 869")
            sys.exit(1)
        if "TACT-encrypted" not in page870 or 'data-icon="654321"' not in page870:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the icons render did not "
                  "name item 870's icon TACT-encrypted")
            sys.exit(1)
        if "records no icon file id" not in page868:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the icons render said "
                  "nothing about item 868's recorded absence")
            sys.exit(1)
        if not (dist_icons / "icon/123456.png").is_file():
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the render carried no "
                  "bytes for the icon it drew")
            sys.exit(1)

        os.environ[DIST_ENV] = str(dist_icons)
        os.environ[GOLDEN_ENV] = str(root / "golden-icons")
        shutil.copytree(dist_icons, root / "golden-icons")
        shutil.copy2(GOLDEN / MANIFEST, root / "golden-icons" / MANIFEST)
        try:
            baseline = run_gate()
            if baseline.returncode != 0:
                print("ITEM_PAGE_GATE SELF-TEST FAIL: stale-plant-residue — "
                      "the icons-rendered tree is red before any plant:")
                print(baseline.stdout + baseline.stderr)
                sys.exit(1)
            pristine869 = page869
            icon_png = fixture_png()
            try:
                (dist_icons / "item/869/index.html").write_text(
                    pristine869.replace(' data-tier="client"', "", 1))
                expect_red("icon-provenance", run_gate())
                (dist_icons / "item/869/index.html").write_text(pristine869)
                (dist_icons / "item/869/index.html").write_text(
                    pristine869.replace(' data-build="1.60.1.99999"', "", 1))
                expect_red("icon-provenance", run_gate())
                (dist_icons / "item/869/index.html").write_text(pristine869)
                (dist_icons / "item/869/index.html").write_text(
                    pristine869.replace("/icon/123456.png", "/icon/999999.png", 1))
                expect_red("icon-served", run_gate())
                (dist_icons / "item/869/index.html").write_text(pristine869)
                (dist_icons / "icon/123456.png").unlink()
                expect_red("icon-served", run_gate())
                (dist_icons / "icon/123456.png").write_bytes(icon_png)
            finally:
                (dist_icons / "item/869/index.html").write_text(pristine869)
                (dist_icons / "icon/123456.png").write_bytes(icon_png)
        finally:
            os.environ.pop(DIST_ENV, None)
            os.environ.pop(GOLDEN_ENV, None)
            shutil.rmtree(root / "golden-icons", ignore_errors=True)

        # The model block's warm arm (t_ae4bc509): a SECOND tree rendered
        # with the component's cache override pointed at a scratch store, so
        # the `<figure>` arm is exercised by the real renderer exactly as a
        # host-local bake fills it — and a page in the SAME tree with no
        # baked file still owes the absence. The committed goldens are never
        # touched: this tree is compared against its own copy.
        warm_cache = root / "renders-warm"
        (warm_cache / "item").mkdir(parents=True, exist_ok=True)
        for covered in ("868", "869", "872", "874"):
            (warm_cache / "item" / f"{covered}.png").write_bytes(fixture_png())
        dist_warm = root / "dist-renders"
        render(model, dist_warm, env={"NOTTHOTT_RENDERS": str(warm_cache)})
        warm869 = (dist_warm / "item/869/index.html").read_text()
        warm868 = (dist_warm / "item/868/index.html").read_text()
        warm874 = (dist_warm / "item/874/index.html").read_text()
        cold870 = (dist_warm / "item/870/index.html").read_text()
        if ('<figure class="render"><img class="render-img" '
                'src="/renders/item/869.png"' not in warm869):
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the warm-cache render drew "
                  "no figure for the baked item 869 — the component's warm "
                  "arm never reached the page")
            sys.exit(1)
        # 868 is the fixture's only weapon (`item_class = 'Weapon'`), and it
        # is the card's other half: weapons have no route of their own, so a
        # weapon page is this same template and must draw its own render.
        if "data-value=\"Weapon\"" not in warm868:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: fixture item 868 is no longer "
                  "a weapon — the weapon sample this gate proves has moved")
            sys.exit(1)
        if ('<figure class="render"><img class="render-img" '
                'src="/renders/item/868.png"' not in warm868):
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the baked weapon (item 868) "
                  "drew no figure — the item template stopped covering weapons")
            sys.exit(1)
        # 874's name is hostile (quotes, an ampersand, angle brackets): the
        # alt must carry it escaped, or the attribute closes early and the
        # name leaks into the markup.
        hostile_alt = ('alt="Salt &amp; Pepper, &#39;Cursed&#39; '
                       '&quot;Beta&quot; &lt;v2&gt; model"')
        if hostile_alt not in warm874:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the figure for the hostile "
                  "name (874) does not carry the escaped name in its alt")
            sys.exit(1)
        if RENDER_ABSENCE not in cold870 or "<figure" in cold870:
            print("ITEM_PAGE_GATE SELF-TEST FAIL: the warm-cache tree did not "
                  "fall to the absence for the unbaked item 870 — the key is "
                  "per entity, never per page class")
            sys.exit(1)

        os.environ[DIST_ENV] = str(dist_warm)
        os.environ[GOLDEN_ENV] = str(root / "golden-renders")
        shutil.copytree(dist_warm, root / "golden-renders")
        shutil.copy2(GOLDEN / MANIFEST, root / "golden-renders" / MANIFEST)
        try:
            baseline = run_gate()
            if baseline.returncode != 0:
                print("ITEM_PAGE_GATE SELF-TEST FAIL: stale-plant-residue — "
                      "the warm-cache tree is red before any plant:")
                print(baseline.stdout + baseline.stderr)
                sys.exit(1)
            (dist_warm / "item/869/index.html").write_text(
                plant_page("model-render-kind", warm869))
            expect_red("model-render", run_gate())
            (dist_warm / "item/869/index.html").write_text(warm869)
            (dist_warm / "item/869/index.html").write_text(
                plant_page("model-render-other-id", warm869))
            expect_red("model-render", run_gate())
            (dist_warm / "item/869/index.html").write_text(warm869)
            (dist_warm / "item/869/index.html").write_text(
                plant_page("model-render-buried", warm869))
            expect_red("model-render", run_gate())
            (dist_warm / "item/869/index.html").write_text(warm869)
            # The page draws a figure whose bytes the tree does not ship —
            # what a build that forgets the copy (or a swap that eats the
            # bake's served dir) leaves behind. The baseline copy loses the
            # same file so this arm, not the golden diff, is what fires.
            warm_png = (dist_warm / "renders/item/868.png").read_bytes()
            (dist_warm / "renders/item/868.png").unlink()
            (root / "golden-renders/renders/item/868.png").unlink()
            try:
                expect_red("model-render", run_gate())
            finally:
                (dist_warm / "renders/item/868.png").write_bytes(warm_png)
                (root / "golden-renders/renders/item/868.png").write_bytes(warm_png)
        finally:
            os.environ.pop(DIST_ENV, None)
            os.environ.pop(GOLDEN_ENV, None)
            shutil.rmtree(root / "golden-renders", ignore_errors=True)
    finally:
        # Leave no residue even on a failed run: every mutated surface is
        # restored byte for byte, and the scratch root itself is removed
        # by main()'s finally.
        (dist / "search.json").write_text(pristine_search)
        shutil.copytree(GOLDEN, golden_copy, dirs_exist_ok=True)
        for rel, text in pristine_pages.items():
            (dist / rel).write_text(text)

    # The committed goldens were never opened for writing — assert it.
    if ((GOLDEN / "index.html").read_text() != pristine_golden
            or (GOLDEN / MANIFEST).read_text() != pristine_manifest):
        print("ITEM_PAGE_GATE SELF-TEST FAIL: the committed goldens changed "
              "during the self-test — residue in the live working tree")
        sys.exit(1)
    # Leave no residue in the run's own tree either.
    check_page_set(dist, expected_ids)
    if (dist / "search.json").read_text() != pristine_search:
        print("ITEM_PAGE_GATE SELF-TEST FAIL: residue left after self-test")
        sys.exit(1)
    # The count is derived from the SOURCE, never a literal (t_9ef4be5a):
    # the scenarios loop contributes one refusal per scenario, every
    # expect_red() call site outside it contributes one — the +4-shaped
    # constant could drift the moment a plant is added or removed.
    tree = ast.parse(Path(__file__).read_text())
    fn = next(n for n in ast.walk(tree)
              if isinstance(n, ast.FunctionDef) and n.name == "self_test")
    loop_bodies = {id(n) for loop in (n for n in ast.walk(fn)
                                      if isinstance(n, ast.For))
                   for n in ast.walk(loop)}
    outside = sum(
        1 for n in ast.walk(fn)
        if isinstance(n, ast.Call) and isinstance(n.func, ast.Name)
        and n.func.id == "expect_red" and id(n) not in loop_bodies)
    summary = f"self-test: all {len(scenarios) + outside} planted defects died by name"
    # The printed count is checked against the independently derived
    # figure (t_9ef4be5a): a hand-bumped literal inside the summary
    # string fails this comparison instead of printing a lie over exit 0.
    m = re.search(r"all (\d+) planted defects", summary)
    assert m is not None  # the format above guarantees the match; narrowing for the type checker
    if int(m.group(1)) != len(scenarios) + outside:
        print(f"ITEM_PAGE_GATE SELF-TEST FAIL: the summary line claims "
              f"{m.group(1)}, the source derives {len(scenarios) + outside}")
        sys.exit(1)
    print(summary)


def main():
    if "--from-self-test" in sys.argv:
        from_self_test()
        return

    # Supplied-tree mode: the same rules over a tree someone else rendered
    # (the real corpus, a staging dir), reading expectations from the model
    # that tree was rendered from. No fixture build, no render. The real
    # corpus is gated here, against the model — the committed baseline is
    # the fixture baseline, not this tree's. With --golden DIR the tree is
    # additionally checked byte-for-byte against DIR, and DIR's model.json
    # must pin this model's build (the real slice / staging case).
    #   item_page_gate.py --model <read_model.db> --dist <tree> [--golden DIR]
    argv = sys.argv[1:]
    if "--model" in argv or "--dist" in argv:
        try:
            model = Path(argv[argv.index("--model") + 1])
            dist = Path(argv[argv.index("--dist") + 1])
        except (IndexError, ValueError):
            print("usage: item_page_gate.py --model <read_model.db> --dist <tree> "
                  "[--golden DIR]", file=sys.stderr)
            sys.exit(2)
        golden = Path(argv[argv.index("--golden") + 1]) if "--golden" in argv else None
        expected_rows, _skipped = expected_from_model(model)
        check_page_set(dist, [row[0] for row in expected_rows])
        check_pages(dist, model_stamps(model), model)
        check_item_links(dist, model)
        check_icons(dist)
        check_drop_sources(dist, model)
        # The fixture traps name fixture rows (868/870/874, the rep row);
        # a supplied tree is another model under the same rules.
        check_relation_tables(dist, model, fixture_traps=False)
        check_search_index(dist, expected_rows)
        if golden is not None:
            check_golden_manifest(model, golden)
            check_goldens(dist, golden)
            print(f"ITEM_PAGE_GATE OK supplied tree + {golden}: rules, manifest pin "
                  f"and byte goldens all green")
        else:
            print("ITEM_PAGE_GATE OK supplied tree: provenance, absence, drop sources, search index all green")
        return

    # A root unique to THIS run: two runs on one shared fixed path destroy
    # each other (reproduced: concurrent --self-test pairs died 3/3 in the
    # rmtree race), and an interrupted run's tree must never be reused by
    # the next verdict. The root dies with the run; a SIGKILL orphan can
    # only ever leave an unreferenced scratch dir.
    root = Path(tempfile.mkdtemp(prefix="notthott-item-page-gate-"))
    os.environ[ROOT_ENV] = str(root)
    try:
        model = build_fixture(root)
        dist = root / "dist"
        stdout = render(model, dist)
        expected_rows, expected_skipped = expected_from_model(model)

        if "--self-test" in sys.argv:
            check_counts(stdout, expected_rows, expected_skipped)
            self_test(dist, expected_rows, expected_skipped)
            print("ITEM_PAGE_GATE OK self-test green")
            return

        check_counts(stdout, expected_rows, expected_skipped)
        check_page_set(dist, [row[0] for row in expected_rows])
        check_pages(dist, model_stamps(model), model)
        check_item_links(dist, model)
        check_icons(dist)
        check_drop_sources(dist, model)
        check_relation_tables(dist, model)
        check_search_index(dist, expected_rows)
        check_golden_manifest(model, GOLDEN)
        check_goldens(dist)
        print("ITEM_PAGE_GATE OK fixture build vs the committed fixture baseline: "
              "provenance, absence, drop sources, escaping, goldens all green "
              f"(baseline {GOLDEN}, build {model_stamps(model)[1]})")
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    main()
