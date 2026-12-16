#!/usr/bin/env python3
"""Check the module table in AGENTS.md covers every module directory.

A module is a top-level directory with an AGENTS.md of its own. Every such
directory must appear in the root AGENTS.md's module table, and every table
row must name a directory that exists — a name that is merely a typo fails.
"""
import re
import sys
from gates_common import REPO_ROOT as ROOT
table = (ROOT / "AGENTS.md").read_text(encoding="utf-8")
rows = re.findall(r"^\| `([^`]+/)` \|", table, flags=re.M)
if not rows:
    sys.exit("FAIL: no module rows found in AGENTS.md")

on_disk = sorted(
    p.name + "/"
    for p in ROOT.iterdir()
    if p.is_dir() and (p / "AGENTS.md").is_file() and p.name != ".github"
)
missing_from_table = [d for d in on_disk if d not in rows]
missing_from_disk = [r for r in rows if not (ROOT / r).is_dir()]

if missing_from_table:
    sys.exit(f"FAIL: module dirs not in the table: {missing_from_table}")
if missing_from_disk:
    sys.exit(f"FAIL: table rows with no directory: {missing_from_disk}")
print(f"ok - module table covers {len(rows)} module(s): {', '.join(rows)}")
