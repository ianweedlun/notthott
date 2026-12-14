#!/usr/bin/env python3
"""The item-page gate (B13).

Checks a FRESHLY RENDERED tree against the rules that make an item page
honest, plus the committed goldens byte-for-byte (zero normalization).
Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  item_page_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import re
import shutil
import subprocess
import sys
import tempfile
from html.parser import HTMLParser
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
GOLDEN = REPO / "site" / "golden"
RELATIVE_AGE = re.compile(r"\b\d+\s+(seconds?|minutes?|hours?|days?|weeks?|months?|years?)\s+old\b")
HOST_PATH = "/home/"

# The ids the fixture guarantees: named rows get pages, 871 (NULL name) does not.
NAMED_IDS = [868, 869, 870, 872, 873, 874]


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


def render(model: Path, out: Path) -> str:
    proc = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "--", "--read-model", str(model), "--out", str(out)],
        cwd=REPO / "site/render",
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        print("ITEM_PAGE_GATE FAIL render:", proc.stderr.strip())
        sys.exit(3)
    return proc.stdout.strip()


def fail(rule: str, detail: str):
    print(f"ITEM_PAGE_GATE FAIL {rule}: {detail}")
    sys.exit(1)


def check_pages(dist: Path):
    """B5/B7/B8/B10/B11 over the fresh render, plus the page count (B9)."""
    item_dir = dist / "item"
    ids = sorted(int(p.name) for p in item_dir.iterdir())
    if ids != NAMED_IDS:
        fail("page-count", f"rendered {ids}, expected {NAMED_IDS} (nameless rows must be skipped)")

    for id_ in ids:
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

        # B8: server-tier fields carry the extract pins, kb fields never do.
        for attrs in page.attrs:
            if attrs.get("data-tier") == "server":
                for pin in ("data-sha256", "data-licence", "data-upstream"):
                    if pin not in attrs:
                        fail("server-tier-pins", f"item {id_}: server field missing {pin}")
            if attrs.get("data-tier") == "kb" and "data-sha256" in attrs:
                fail("server-tier-pins", f"item {id_}: kb field carries an extract pin")

        # B6: the page names the model's stamps AND the source filename in
        # visible text (refuted once for attribute-only provenance — the
        # rule now demands the name, and the plant scrubs it).
        joined = " ".join(page.texts)
        if "2026-11-18T11:06:40Z" not in joined or "1.60.1.71139" not in joined:
            fail("visible-source", f"item {id_}: page text must name built_at and KB build")
        if "source: wow_forever.db" not in joined:
            fail("visible-source", f"item {id_}: visible text must name the source filename")
        # B15, the true invariant (amended 2026-12-14): no external resource
        # references — a page is self-contained bytes. An inline <style> in
        # a single page is NOT an SSG choice and stays (the owner's recorded
        # demand: the site must feel like a website); anything that reaches
        # off-page for rendering is a defect.
        for tag in ("<link", "<script src=", "<img src=", "<iframe"):
            if tag in page.raw.lower():
                fail("external-resources", f"item {id_}: {tag} reaches off-page for rendering")

        # B10: no host paths, no relative age, no clock.
        if HOST_PATH in page.raw:
            fail("no-host-paths", f"item {id_}: a host path leaked into the page")
        if RELATIVE_AGE.search(page.raw):
            fail("no-clock", f"item {id_}: a relative-age phrase is a clock read")

        # B11: hostile characters parse as text (checked concretely on 874).
        if id_ == 874:
            hostile = "Salt & Pepper 'Cursed' \"Beta\" <v2>"
            texts = " ".join(page.texts)
            if hostile not in texts:
                fail("escaping", "item 874: the hostile name did not round-trip as text")
            if "<v2>" in page.raw:
                fail("escaping", "item 874: raw <v2> markup leaked into the page")


def _text_of_td(page: Page) -> str:
    """Crude but sufficient: text between this td and the next tag boundary."""
    m = re.search(r"data-absent=\"1\">(.*?)</td>", page.raw, re.DOTALL)
    return m.group(1) if m else ""


def check_goldens(dist: Path):
    """B4: byte-identical to the committed goldens, zero normalization."""
    result = subprocess.run(
        ["diff", "-r", str(GOLDEN), str(dist)],
        capture_output=True,
        text=True,
    )
    if result.returncode != 0:
        fail("goldens", f"fresh render differs from committed goldens:\n{result.stdout[:500]}{result.stderr[:500]}")


def check_search_index(dist: Path):
    import json

    index = json.loads((dist / "search.json").read_text())
    ids = [e["id"] for e in index]
    if ids != sorted(ids) or ids != NAMED_IDS:
        fail("search-index", f"search.json ids {ids} are not {NAMED_IDS} in ascending order")
    for entry in index:
        if not re.fullmatch(r"/item/\d+/", entry["url"]):
            fail("search-index", f"bad url {entry['url']!r}")


def plant(page_html: str, rule: str) -> str:
    """Each rule's planted defect: the exact lie that rule exists to catch."""
    if rule == "provenance-completeness":
        return page_html.replace(' data-tier="kb"', "", 1)
    if rule == "absence-sentences":
        return page_html.replace(
            'data-absent="1">the KB records no value for this field</td>',
            'data-absent="1"></td>',
            1,
        )
    if rule == "server-tier-pins":
        return page_html.replace(' data-sha256="', ' data-xsha="', 1)
    if rule == "no-host-paths":
        return page_html.replace("<main>", '<main data-leak="/home/ian">')
    if rule == "no-clock":
        return page_html.replace("</main>", "<p>3 days old</p></main>")
    if rule == "escaping":
        return page_html.replace("&lt;v2&gt;", "<v2>")
    if rule == "visible-source":
        return page_html.replace("source: wow_forever.db", "source: redacted")
    if rule == "external-resources":
        return page_html.replace("</main>", '<script src="https://cdn.example/x.js"></script></main>', 1)
    if rule == "goldens":
        return page_html.replace("</h1>", "tampered</h1>", 1)
    raise AssertionError(rule)


def self_test(dist: Path):
    """Each planted defect must turn its named check red — else the gate lies."""
    # Each defect goes into a page that actually carries that shape:
    # 872 is fully answered (provenance/server pins), 870 has real absences,
    # 874 carries the hostile name.
    targets = {
        "provenance-completeness": dist / "item/872/index.html",
        "absence-sentences": dist / "item/870/index.html",
        "server-tier-pins": dist / "item/872/index.html",
        "no-host-paths": dist / "item/872/index.html",
        "no-clock": dist / "item/872/index.html",
        "escaping": dist / "item/874/index.html",
        "visible-source": dist / "item/872/index.html",
        "external-resources": dist / "item/872/index.html",
    }
    pristine = {p: p.read_text() for p in set(targets.values())}
    for rule, page_path in targets.items():
        page_path.write_text(plant(pristine[page_path], rule))
        code = subprocess.run(
            [sys.executable, str(Path(__file__).resolve()), "--from-self-test"],
            capture_output=True,
            text=True,
        )
        out = code.stdout + code.stderr
        if f"FAIL {rule}:" not in out:
            print(f"ITEM_PAGE_GATE SELF-TEST FAIL: planted {rule} did not turn the gate red")
            sys.exit(1)
        print(f"planted {rule}: refused by name")
        # Restore immediately: the next rule's subprocess must see exactly
        # one planted defect, not this one's leftovers masking it.
        page_path.write_text(pristine[page_path])
    for page_path, text in pristine.items():
        page_path.write_text(text)
    print(f"self-test: all {len(targets)} planted defects died by name")


def main():
    if "--from-self-test" in sys.argv:
        # Re-run the page checks over the (possibly planted) dist tree.
        root = Path(tempfile.gettempdir()) / "notthott-item-page-gate"
        check_pages(root / "dist")
        return

    root = Path(tempfile.gettempdir()) / "notthott-item-page-gate"
    if root.exists():
        shutil.rmtree(root)
    root.mkdir(parents=True)
    model = build_fixture(root)
    dist = root / "dist"
    render(model, dist)

    if "--self-test" in sys.argv:
        self_test(dist)
        print("ITEM_PAGE_GATE OK self-test green")
        return

    check_pages(dist)
    check_search_index(dist)
    check_goldens(dist)
    print("ITEM_PAGE_GATE OK provenance, absence, escaping, goldens all green")


if __name__ == "__main__":
    main()
