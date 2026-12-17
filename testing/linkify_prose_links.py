#!/usr/bin/env python3
"""Extract the prose cross-link pass's links from a rendered dist tree.

`site/render/src/linkify.rs` runs its name scan over exactly these quest
fields: `description`, `completion_text`, `objective_text`,
`objective_row_text`, `zone`, `start_npc`, `end_npc`. Every anchor inside
those cells is a prose-pass link; anchors elsewhere on a quest page (chain,
rewards, structured objective targets) are emitted by id and are not part
of this measurement.

Usage:

    python3 testing/linkify_prose_links.py <dist> --sample 200 --seed 7

Prints one TSV row per link: page, field, target kind, target id, the
target page's own name, the anchor text, and 70 characters of context
either side. `--sample N --seed S` returns a deterministic sample with
`random.seed(S)` over the rows in page order, so the same dist and seed
reproduce the same sample.
"""
import argparse
import html
import os
import random
import re

FIELDS = {
    "description",
    "completion_text",
    "objective_text",
    "objective_row_text",
    "zone",
    "start_npc",
    "end_npc",
}

ANCHOR = re.compile(
    r'<a([^>]*) href="/(item|npc|quest|zone)/(\d+)/"([^>]*)>(.*?)</a>', re.S
)
CELL = re.compile(
    r'<td data-field="([a-z_]+)"[^>]*data-value="([^"]*)"[^>]*>(.*?)</td>', re.S
)


def page_names(dist):
    """(kind, id) -> the name the page prints, from its own heading."""
    names = {}
    for kind in ("item", "npc", "quest", "zone"):
        root = os.path.join(dist, kind)
        if not os.path.isdir(root):
            continue
        for entry in os.listdir(root):
            path = os.path.join(root, entry, "index.html")
            if not os.path.exists(path):
                continue
            with open(path, encoding="utf-8") as fh:
                head = fh.read(4000)
            match = re.search(r"<h1[^>]*>(.*?)</h1>", head, re.S) or re.search(
                r"<title>(.*?)</title>", head, re.S
            )
            names[(kind, int(entry))] = (
                html.unescape(re.sub(r"<[^>]+>", "", match.group(1))).strip()
                if match
                else ""
            )
    return names


def prose_links(dist):
    names = page_names(dist)
    rows = []
    quest_root = os.path.join(dist, "quest")
    for page in sorted(os.listdir(quest_root), key=int):
        path = os.path.join(quest_root, page, "index.html")
        with open(path, encoding="utf-8") as fh:
            text = fh.read()
        for cell in CELL.finditer(text):
            field, raw, body = cell.group(1), cell.group(2), cell.group(3)
            if field not in FIELDS:
                continue
            value = html.unescape(raw)
            for match in ANCHOR.finditer(body):
                kind, ident = match.group(2), int(match.group(3))
                target_name = names.get((kind, ident), "")
                if not target_name:
                    continue
                shown = html.unescape(re.sub(r"<[^>]+>", "", match.group(5))).strip()
                pos = value.find(shown)
                if pos < 0:
                    pos = 0
                before = value[max(0, pos - 70) : pos].replace("\n", " ")
                after = value[pos + len(shown) : pos + len(shown) + 70].replace(
                    "\n", " "
                )
                rows.append(
                    (page, field, kind, ident, target_name, shown, before, after)
                )
    return rows


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("dist")
    parser.add_argument("--sample", type=int, default=0)
    parser.add_argument("--seed", type=int, default=0)
    args = parser.parse_args()

    rows = prose_links(args.dist)
    if args.sample:
        random.seed(args.seed)
        rows = random.sample(rows, args.sample)
    for row in rows:
        print("\t".join(str(cell) for cell in row))
    print(f"# prose_links={len(rows)}", file=__import__("sys").stderr)


if __name__ == "__main__":
    main()
