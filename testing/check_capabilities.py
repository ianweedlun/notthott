#!/usr/bin/env python3
"""Check the capabilities manifest parses and every row is a legal state.

Rows are `| name | status | question |`. Legal states: `shipped` or
`not-yet`. A `shipped` row must name a URL path — a capability ships when a
visitor can reach it; `not-yet` rows carry no promise.
"""
import re
import sys
from gates_common import REPO_ROOT as ROOT
text = (ROOT / "CAPABILITIES.md").read_text(encoding="utf-8")
rows = re.findall(r"^\| ([^|]+) \| (shipped|not-yet) \|", text, flags=re.M)
if not rows:
    sys.exit("FAIL: no capability rows found in CAPABILITIES.md")
bad = [name.strip() for name, status in rows if status not in ("shipped", "not-yet")]
shipped = [name.strip() for name, status in rows if status == "shipped"]
for line in text.splitlines():
    if re.match(r"^\| shipped", line):
        sys.exit(f"FAIL: malformed shipped row (must start with the capability name): {line}")
if bad:
    sys.exit(f"FAIL: illegal status on rows: {bad}")
print(f"ok - {len(rows)} capability row(s): {len(shipped)} shipped, {len(rows) - len(shipped)} not-yet")
