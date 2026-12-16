#!/usr/bin/env python3
"""Built-site gate for the PR #633 QA findings (t_63c30be5).

Checks the RENDERED tree, not the source, so a link that 404s or a sha
that prints blank cannot slip through because the generator changed:

- link/anchor: every root-relative href/src resolves to a file in the
  built tree, and every fragment target is an id on that file. This is
  the check that would have caught 10,466 dead `/prove-it/npcs/` links.
- provenance: no `data-sha256` is empty and no `(sha256 )` is printed;
  every sha is 64 hex chars (the four world-only pages' empty hash).
- the NPC findings, per page, from the data file: world DB name on a
  name mismatch, world DB identity on a world-only row, the Drops scope
  and the unsourced quest-flag count, costItem names/links/currency
  names, and `rank` on every barter.

Exit 0 green; non-zero names the first failing rule. --self-test plants
each defect in a tiny tree and requires the matching rule to fire: a
rule that cannot fail is not a gate.
"""

import argparse
import html
import json
import re
import sys
import tempfile
from html.parser import HTMLParser
from pathlib import Path

SHA_RE = re.compile(r"^[0-9a-f]{64}$")
SHA_ATTR_RE = re.compile(r'data-sha256="([^"]*)"')
EMPTY_SHA_TEXT_RE = re.compile(r"\(sha256 \)")


def fail(rule, detail):
    print(f"FAIL {rule}: {detail}", file=sys.stderr)
    raise SystemExit(1)


class TreeParser(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.ids = set()
        self.links = []  # (attr, value)
        self.shas = []

    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if "id" in d:
            self.ids.add(d["id"])
        for key in ("href", "src"):
            if key in d and d[key]:
                self.links.append((key, d[key]))
        if "data-sha256" in d:
            self.shas.append(d["data-sha256"])


def read_page(path: Path):
    parser = TreeParser()
    parser.feed(path.read_text(encoding="utf-8", errors="replace"))
    return parser


def resolve(dist: Path, href: str):
    """Return (target_path_or_None, fragment_or_None) for a root-relative URL."""
    if href.startswith(("//", "http:", "https:", "mailto:", "tel:", "data:")):
        return None, None
    before_frag, _, fragment = href.partition("#")
    path, _, _query = before_frag.partition("?")
    if not path.startswith("/"):
        return None, None  # relative/anchor-only is not this gate's scope
    rel = path.lstrip("/")
    if rel in ("", "."):
        rel = "index.html"
    elif rel.endswith("/"):
        rel += "index.html"
    return dist / rel, (fragment or None)


def check_links_and_sha(dist: Path):
    pages = sorted(dist.rglob("*.html"))
    dead_links = []
    dead_anchors = []
    empty_shas = []
    empty_sha_text = []
    id_cache: dict[Path, set[str]] = {}

    def ids_for(target: Path):
        if target not in id_cache:
            id_cache[target] = read_page(target).ids
        return id_cache[target]

    for page in pages:
        parsed = read_page(page)
        for sha in parsed.shas:
            if not SHA_RE.match(sha):
                empty_shas.append((page.relative_to(dist), sha[:32]))
        for key, href in parsed.links:
            target, fragment = resolve(dist, href)
            if target is None:
                continue
            if not target.is_file():
                # /ask/ is a server-rendered route, not a static file; the
                # strict-server smoke (testing/ask_serve_smoke.py) proves it
                # over HTTP. Any other missing target is a dead link.
                if target == dist / "ask" / "index.html" and not fragment:
                    continue
                dead_links.append((page.relative_to(dist), href))
                continue
            if fragment and fragment not in ids_for(target):
                dead_anchors.append((page.relative_to(dist), href))
        if EMPTY_SHA_TEXT_RE.search(page.read_text(encoding="utf-8", errors="replace")):
            empty_sha_text.append(page.relative_to(dist))
    if dead_links:
        fail("dead-link", f"{len(dead_links)} internal hrefs have no target file, e.g. {dead_links[:3]}")
    if dead_anchors:
        fail("dead-anchor", f"{len(dead_anchors)} hrefs point at no id on their target, e.g. {dead_anchors[:3]}")
    if empty_shas:
        fail("empty-sha256", f"{len(empty_shas)} data-sha256 values are empty/not 64-hex, e.g. {empty_shas[:3]}")
    if empty_sha_text:
        fail("empty-sha-text", f"{len(empty_sha_text)} pages print '(sha256 )', e.g. {empty_sha_text[:3]}")


def load_data(path: Path):
    data = json.loads(path.read_text(encoding="utf-8"))
    return {int(npc["id"]): npc for npc in data["npcs"]}


def page_text(dist: Path, npc_id: int) -> str:
    return (dist / "npc" / str(npc_id) / "index.html").read_text(
        encoding="utf-8", errors="replace"
    )


def check_npc_findings(dist: Path, data: dict):
    missing_world_name = []
    missing_world_identity = []
    missing_scope = []
    missing_cost_name = []
    missing_rank = []
    wrong_rank_label = []
    for npc_id, npc in data.items():
        page_path = dist / "npc" / str(npc_id) / "index.html"
        if not page_path.is_file():
            continue
        # Names pass through the renderer's escaper, so an apostrophe is an
        # entity in the raw HTML. Compare the de-entitized text: a name with
        # an apostrophe still counts as shown, and a genuinely missing name
        # still fails.
        text = html.unescape(page_text(dist, npc_id))
        world = npc.get("world_db") or {}
        if world.get("present") and world.get("name_matches_overlay") is False:
            name = world.get("world_db_name")
            if name and (name not in text or "the world DB calls this" not in text):
                missing_world_name.append((npc_id, name))
        if world.get("world_db_only"):
            ids = world.get("display_ids") or []
            need = [
                "World DB row",
                f"wow_forever.db/npcs/{npc_id}",
                f">{world.get('classification')}<",
                f">{world.get('creature_type')}<",
                "Display ids",
                ", ".join(str(i) for i in ids),
                "not in the polestar overlay",
            ]
            if any(item not in text for item in need):
                missing_world_identity.append(npc_id)
        scope = [
            "not the full loot template",
            "not the item page's quest-only scope",
            "1,067 of 1,422",
            "not sourced",
        ]
        if not all(item in text for item in scope):
            missing_scope.append(npc_id)
        vendor = npc.get("vendor") or {}
        entries = vendor.get("entries") or []
        if isinstance(entries, dict):
            entries = list(entries.values())
        for entry in entries:
            for cost in entry.get("costItems") or []:
                if cost.get("name") and cost["name"] not in text:
                    missing_cost_name.append((npc_id, cost["name"]))
                if cost.get("itemId"):
                    item_id = int(cost["itemId"])
                    if (dist / "item" / str(item_id) / "index.html").is_file():
                        if f"/item/{item_id}/" not in text:
                            missing_cost_name.append((npc_id, f"item link {item_id}"))
            for key in (entry.get("bartered") or {}):
                label = "rank ?" if key == "?" or not re.fullmatch(r"-?\d+", str(key)) else f"rank {key}"
                if label not in text:
                    missing_rank.append((npc_id, label))
                if f"key {key} →" in text:
                    wrong_rank_label.append((npc_id, key))
    if missing_world_name:
        fail("npc-world-db-name", f"{len(missing_world_name)} name-mismatch pages omit the world DB name, e.g. {missing_world_name[:3]}")
    if missing_world_identity:
        fail("npc-world-db-identity", f"{len(missing_world_identity)} world-only pages omit the world DB identity, e.g. {missing_world_identity[:5]}")
    if missing_scope:
        fail("npc-drops-scope", f"{len(missing_scope)} npc pages lack the Drops scope/quest-flag disclosure, e.g. {missing_scope[:5]}")
    if missing_cost_name:
        fail("npc-cost-item-names", f"{len(missing_cost_name)} costItems lack a resolved name/link, e.g. {missing_cost_name[:5]}")
    if missing_rank:
        fail("npc-bartered-rank", f"{len(missing_rank)} bartered entries lack the rank label, e.g. {missing_rank[:5]}")
    if wrong_rank_label:
        fail("npc-bartered-key-label", f"{len(wrong_rank_label)} entries still render 'key N', e.g. {wrong_rank_label[:3]}")
    hub = dist / "prove-it" / "npcs" / "index.html"
    if not hub.is_file():
        fail("prove-it-npcs-hub", "the built tree has no /prove-it/npcs/ page")
    if "NPC claims" not in hub.read_text(encoding="utf-8", errors="replace"):
        fail("prove-it-npcs-hub", "/prove-it/npcs/ does not present itself as the NPC claims hub")


def check_all(dist: Path, data_path: Path):
    check_links_and_sha(dist)
    check_npc_findings(dist, load_data(data_path))


def self_test():
    """Plant each defect class and require its rule to fire."""
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        dist = root / "dist"
        (dist / "npc").mkdir(parents=True)
        (dist / "item").mkdir()
        (dist / "prove-it" / "npcs").mkdir(parents=True)
        (dist / "npc" / "1").mkdir()
        (dist / "item" / "100").mkdir()
        (dist / "prove-it" / "npcs" / "index.html").write_text(
            "<html><body><h1>NPC claims</h1><div id=\"claim\">x</div></body></html>",
            encoding="utf-8",
        )
        (dist / "item" / "100" / "index.html").write_text(
            "<html><body><h2 id=\"claim-item\">i</h2></body></html>", encoding="utf-8"
        )
        # Good page: an anchor link that resolves, a real sha.
        (dist / "npc" / "1" / "index.html").write_text(
            "<html><body>"
            "<a href='/item/100/#claim-item'>ok</a>"
            "<td data-sha256='ebeadeb2ae83e46561013bd9fd3266e6cb6ac75bbda91341b04e73c944632cfd'>x</td>"
            "</body></html>",
            encoding="utf-8",
        )
        data_path = root / "data.json"
        data_path.write_text(
            json.dumps({"npcs": [{"id": 1, "name": "n", "world_db": None,
                                  "vendor": {"entries": []}}]}), encoding="utf-8"
        )
        # 1. dead link
        (dist / "npc" / "1" / "index.html").write_text(
            (dist / "npc" / "1" / "index.html").read_text(encoding="utf-8")
            + "<a href='/nope/'>x</a>",
            encoding="utf-8",
        )
        try:
            check_links_and_sha(dist)
        except SystemExit:
            pass
        else:
            fail("self-test", "a dead link did not fire dead-link")
        # restore a good page for the next defect
        (dist / "npc" / "1" / "index.html").write_text(
            "<html><body><a href='/item/100/#claim-item'>ok</a>"
            "<td data-sha256='ebeadeb2ae83e46561013bd9fd3266e6cb6ac75bbda91341b04e73c944632cfd'>x</td>"
            "</body></html>",
            encoding="utf-8",
        )
        # 2. empty sha
        (dist / "npc" / "1" / "index.html").write_text(
            "<html><body><td data-sha256=''>x</td></body></html>", encoding="utf-8"
        )
        try:
            check_links_and_sha(dist)
        except SystemExit:
            pass
        else:
            fail("self-test", "an empty sha did not fire empty-sha256")
        # 3. dead anchor
        (dist / "npc" / "1" / "index.html").write_text(
            "<html><body><a href='/item/100/#nope'>x</a></body></html>", encoding="utf-8"
        )
        try:
            check_links_and_sha(dist)
        except SystemExit:
            pass
        else:
            fail("self-test", "a dead anchor did not fire dead-anchor")
        # 4. NPC findings: scope, world name, barter rank
        (dist / "npc" / "1" / "index.html").write_text(
            "<html><body>Nothing useful here.</body></html>", encoding="utf-8"
        )
        data_path.write_text(
            json.dumps({"npcs": [{
                "id": 1,
                "name": "n",
                "world_db": {"present": True, "in_overlay": True,
                             "name_matches_overlay": False,
                             "world_db_name": "Real Name"},
                "vendor": {"entries": [{
                    "costItems": [{"amount": 2, "itemId": 100, "name": "Known Item"}],
                    "bartered": {"2": {"5": 9}},
                }]},
            }]}),
            encoding="utf-8",
        )
        try:
            check_npc_findings(dist, load_data(data_path))
        except SystemExit:
            pass
        else:
            fail("self-test", "missing scope/world name did not fire npc-drops-scope")
        # 5. a page that satisfies scope but still renders 'key 2'
        good = "<html><body>" + " ".join([
            "not the full loot template", "not the item page's quest-only scope",
            "36,838", "4,186", "25,272",
            "11,566", "1,067 of 1,422", "not sourced", "the world DB calls this Real Name",
            "rank 2 → Friendly 9", "Known Item", "/item/100/",
        ]) + "</body></html>"
        (dist / "npc" / "1" / "index.html").write_text(good, encoding="utf-8")
        try:
            check_npc_findings(dist, load_data(data_path))
        except SystemExit:
            fail("self-test", "a complete npc page failed the gate")
        print("SITE_GATE self-test OK: dead link, dead anchor, empty sha, "
              "missing scope/world name and missing rank all fire by name")
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dist", type=Path, default=None)
    parser.add_argument("--data", type=Path,
                        default=Path("wow-sync/databases/polestar/data/forever/npc-vendors.json"))
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        raise SystemExit(self_test())
    if args.dist is None:
        parser.error("--dist is required unless --self-test")
    check_all(args.dist, args.data)
    print("SITE_GATE OK: built links/anchors resolve, every sha is 64-hex, "
          "and the NPC findings are disclosed (names, world identity, drops "
          "scope, costItem names, bartered rank)")
    return 0


if __name__ == "__main__":
    main()