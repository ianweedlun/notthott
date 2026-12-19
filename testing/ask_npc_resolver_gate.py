#!/usr/bin/env python3
"""The ask NPC resolver parity self-test (t_c9a521f9).

The /ask/ exact-name resolver used to require a name to be carried by
exactly one committed URL across every kind, so an NPC whose name was also
a quest, a spell, or a repeated NPC row produced "the KB records no row
named ...". This gate plants that shape in a synthetic search.json and
proves the shipped resolver resolves it — then drops the row and proves the
gate dies, so a hardcoded or marker-based fix cannot pass.

Mutation, not a marker:
  * plant a quest row and an npc row with one name -> the npc intent must
    link the npc id, not the quest id and not a generic absence;
  * plant three npc rows with one name -> the page links the first and
    lists the siblings, so every row's id is on the name's page;
  * plant a name with periods/parentheses ("Mr. Smite") -> the engine's
    npc remainder fallback must resolve it (hassil's wildcard drops the
    punctuation);
  * drop the npc row -> the resolver must return None and the page must
    not link the dropped id. A resolver that hardcoded the id would still
    answer, and the gate refuses by name.
  * drop the first of three duplicate npc rows -> the primary must move to
    the next row, proving the choice is read from the index, not fixed.

Run:  python3 testing/ask_npc_resolver_gate.py
Self-test: the same run; the drop mutations are the self-test. A
hardcoded resolver is planted as a negative control and must be caught by
the drop mutation, or the gate fails "mutation-not-live".
"""

import importlib.util
import json
import re
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

SERVER_PATH = REPO / "site" / "serve" / "notthott_site_server.py"
GATE = "ASK_NPC_RESOLVER"


def fail(rule, detail):
    gates_common.fail(GATE, rule, detail)


def load_server():
    spec = importlib.util.spec_from_file_location(
        "notthott_site_server", SERVER_PATH)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# The shape the old resolver missed: a name carried by a non-npc row and an
# npc row, plus repeated npc rows, plus a name whose punctuation hassil's
# wildcard drops.
ROWS = [
    {"kind": "quest", "id": 8535, "name": "Hoary Templar",
     "url": "/quest/8535/"},
    {"kind": "npc", "id": 15212, "name": "Hoary Templar",
     "url": "/npc/15212/"},
    {"kind": "npc", "id": 15214, "name": "Invisible Stalker",
     "url": "/npc/15214/"},
    {"kind": "npc", "id": 121295, "name": "Invisible Stalker",
     "url": "/npc/121295/"},
    {"kind": "npc", "id": 130357, "name": "Invisible Stalker",
     "url": "/npc/130357/"},
    {"kind": "npc", "id": 2671, "name": "Mechanical Squirrel",
     "url": "/npc/2671/"},
    {"kind": "spell", "id": 3928, "name": "Mechanical Squirrel",
     "url": "/spell/3928/"},
    {"kind": "spell", "id": 4055, "name": "Mechanical Squirrel",
     "url": "/spell/4055/"},
    {"kind": "npc", "id": 646, "name": "Mr. Smite", "url": "/npc/646/"},
    {"kind": "npc", "id": 284, "name": "Riding Horse (Brown)",
     "url": "/npc/284/"},
]


def write_root(root: Path, rows):
    (root / "css").mkdir(parents=True, exist_ok=True)
    (root / "js").mkdir(parents=True, exist_ok=True)
    (root / "search.json").write_text(
        json.dumps(rows, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8")
    (root / "css" / "ask.css").write_text("/* test fixture */\n",
                                         encoding="utf-8")
    (root / "js" / "omnibar.js").write_text("// test fixture\n",
                                           encoding="utf-8")


class Surface:
    """A production AskSurface over a throwaway root."""

    def __init__(self, module, rows):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        write_root(self.root, rows)
        self.module = module
        self.surface = module.AskSurface(self.root)

    def close(self):
        self.tmp.cleanup()

    def outcome(self, q):
        return self.surface.outcome(q, {})

    def links(self, q):
        """Every /npc/<id>/ the rendered page links, in page order."""
        outcome = self.outcome(q)
        html = self.module.render_ask(
            outcome, q, self.surface.ask_css_link, self.surface.omnibar_script
        ).decode("utf-8")
        return [int(i) for i in re.findall(r'/npc/(\d+)/', html)], outcome


def check(rule, condition, detail):
    if not condition:
        fail(rule, detail)


def drop_problems(surface, q, dropped_id, dropped_name):
    """What still points at `dropped_id` after the row was removed."""
    problems = []
    links, outcome = surface.links(q)
    if surface.surface.resolver(dropped_name, "npc") == dropped_id:
        problems.append("resolver still returns the dropped id")
    if outcome.get("resolved") and f"/npc/{dropped_id}/" in outcome.get("route", ""):
        problems.append("outcome still resolves to the dropped id")
    if dropped_id in links:
        problems.append("page still links the dropped id")
    return problems


class HardcodedResolverSurface(Surface):
    """Negative control: answers the planted id whatever the index says."""

    def __init__(self, module, rows, planted_id, planted_name):
        super().__init__(module, rows)
        self.planted_id = planted_id
        self.planted_name = planted_name

    def outcome(self, q):
        # Bypass the index resolver for the planted name; the page must
        # still not be allowed to invent a link to a dropped row.
        if q == f"who is {self.planted_name}":
            original = self.surface.resolver

            def resolver(name, kind=None):
                if kind == "npc" and name.casefold() == self.planted_name.casefold():
                    return self.planted_id
                return original(name, kind)

            self.surface.resolver = resolver
        return super().outcome(q)


class StrictResolverSurface(Surface):
    """The old resolver: one URL across every kind, no kind, no fallback.

    Kept as a fixture control: the planted rows must still defeat it, or
    the gate would be testing a fixture that no longer reproduces the bug.
    """

    def __init__(self, module, rows):
        super().__init__(module, rows)
        entries = json.loads((self.root / "search.json").read_text(
            encoding="utf-8"))
        by_name = {}
        url_ids = {}
        for entry in entries:
            by_name.setdefault(entry["name"].casefold(), set()).add(entry["url"])
            url_ids[entry["url"]] = entry["id"]
        self._by_name = by_name
        self._url_ids = url_ids
        # Make the base surface use the strict resolver for its outcomes.
        self.surface.resolver = self.resolver

    def resolver(self, name, kind=None):
        urls = self._by_name.get(name.casefold())
        if urls and len(urls) == 1:
            return self._url_ids[next(iter(urls))]
        return None


def main():
    module = load_server()

    base = Surface(module, ROWS)
    try:
        # The old strict resolver must still fail on the planted fixture: if it
        # did not, the fixture no longer reproduces the defect and the gate
        # would be vacuous.
        old = StrictResolverSurface(module, ROWS)
        try:
            check("old-resolver-missed",
                  old.surface.resolver("Hoary Templar", "npc") is None,
                  "the old strict resolver unexpectedly resolved the "
                  "cross-kind name; the fixture no longer reproduces the bug")
        finally:
            old.close()

        # Cross-kind: the quest row must not hide the npc row.
        check("cross-kind-id",
              base.surface.resolver("Hoary Templar", "npc") == 15212,
              "npc resolver did not pick the npc row for a name a quest also carries")
        links, outcome = base.links("who is Hoary Templar")
        check("cross-kind-link", 15212 in links and 8535 not in links,
              f"cross-kind page links={links}, expected /npc/15212/ and not /quest/8535/")
        check("cross-kind-resolved", outcome.get("resolved") is True,
              "cross-kind probe did not resolve")

        # Repeated npc rows: the first row is the answer, siblings listed.
        check("duplicate-id",
              base.surface.resolver("Invisible Stalker", "npc") == 15214,
              "npc resolver did not pick the first duplicate row")
        links, outcome = base.links("who is Invisible Stalker")
        check("duplicate-links-all",
              {15214, 121295, 130357} <= set(links),
              f"duplicate page links={links}, expected all three npc ids")
        check("duplicate-resolved", outcome.get("resolved") is True,
              "duplicate probe did not resolve")

        # Cross-kind with spells: the npc row must win over the spell rows.
        check("spell-cross-kind-id",
              base.surface.resolver("Mechanical Squirrel", "npc") == 2671,
              "npc resolver did not pick the npc row over two spell rows")
        links, _ = base.links("who is Mechanical Squirrel")
        check("spell-cross-kind-link", 2671 in links and 3928 not in links,
              f"spell-cross-kind page links={links}, expected /npc/2671/ only")

        # Punctuation the wildcard would drop: the remainder fallback.
        for name, expected in (("Mr. Smite", 646),
                              ("Riding Horse (Brown)", 284)):
            links, outcome = base.links(f"who is {name}")
            check("punctuation", outcome.get("resolved") is True
                  and expected in links,
                  f"punctuation {name!r} links={links}, expected /npc/{expected}/")

        # A name with no row stays a named absence, never a guess.
        links, outcome = base.links("who is No Such Person Here")
        check("unknown-absence", outcome.get("resolved") is False
              and not links,
              f"unknown name resolved={outcome.get('resolved')} links={links}")

        # Drop the npc row: the resolver must forget it and the page must
        # not link it. This is the mutation a hardcoded fix cannot survive.
        without_15212 = [r for r in ROWS
                         if not (r["kind"] == "npc" and r["id"] == 15212)]
        dropped = Surface(module, without_15212)
        try:
            problems = drop_problems(dropped, "who is Hoary Templar",
                                     15212, "Hoary Templar")
            check("row-dropped", not problems,
                  "after dropping the npc row the gate still saw: "
                  + "; ".join(problems))
            links, outcome = dropped.links("who is Hoary Templar")
            check("row-dropped-absence", outcome.get("resolved") is False,
                  f"dropped row still resolved (links={links})")
        finally:
            dropped.close()

        # Drop the first of three duplicate rows: the primary must move to
        # the next row, proving the choice is read from the index.
        without_15214 = [r for r in ROWS
                         if not (r["kind"] == "npc" and r["id"] == 15214)]
        moved = Surface(module, without_15214)
        try:
            check("duplicate-move-id",
                  moved.surface.resolver("Invisible Stalker", "npc") == 121295,
                  "after dropping the first duplicate row the primary did not move")
            links, _ = moved.links("who is Invisible Stalker")
            check("duplicate-move-links",
                  121295 in links and 130357 in links and 15214 not in links,
                  f"moved page links={links}, expected 121295+130357, not 15214")
        finally:
            moved.close()

        # Negative control: a resolver that hardcodes the planted id must be
        # caught by the row-drop mutation. If it is not, the mutation is
        # not live and the gate proves nothing.
        hard = HardcodedResolverSurface(
            module, without_15212, 15212, "Hoary Templar")
        try:
            caught = drop_problems(hard, "who is Hoary Templar",
                                   15212, "Hoary Templar")
            check("mutation-live", bool(caught),
                  "a hardcoded resolver survived the row-drop mutation; "
                  f"the gate would pass a fix that does not read the index "
                  f"(problems={caught or 'none'})")
        finally:
            hard.close()

        print("ASK_NPC_RESOLVER OK")
        print("  cross-kind (quest+npc) -> /npc/15212/; duplicate npc rows "
              "-> 15214 primary + 121295/130357 alternates; "
              "punctuation names resolve; unknown -> named absence")
        print("  row-dropped mutation: refused by name; hardcoded resolver "
              "control: caught")
    finally:
        base.close()


if __name__ == "__main__":
    main()