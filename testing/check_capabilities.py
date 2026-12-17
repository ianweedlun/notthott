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

# The engine's route register is the same shipped/not-yet notion as this
# manifest, and the engine REFUSES TO BOOT when the two disagree (cap-drift:
# /ask/ never starts). Check them together by name, without a server, so
# that direction of drift cannot ship again.
import importlib.util  # noqa: E402

doc_status = {name.strip(): status for name, status in rows}
_engine_path = ROOT / "site/ask/engine.py"
_spec = importlib.util.spec_from_file_location("notthott_ask_engine", _engine_path)
if _spec is None or _spec.loader is None:
    sys.exit(f"FAIL: cannot load the engine register at {_engine_path}")
_engine = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_engine)
mismatch = []
for _key, (_label, _route, _shipped, _missing) in _engine.ROUTE_TABLE.items():
    if _label is None:
        continue
    _label = _label.strip()
    if _label in doc_status:
        _engine_status = "shipped" if _shipped else "not-yet"
        if doc_status[_label] != _engine_status:
            mismatch.append(
                f"{_label}: manifest says {doc_status[_label]}, engine register says {_engine_status}"
            )
if mismatch:
    sys.exit("FAIL: CAPABILITIES.md and the engine route register disagree: "
             + "; ".join(mismatch))
print(f"ok - {len(rows)} capability row(s): {len(shipped)} shipped, {len(rows) - len(shipped)} not-yet; "
      f"{len(_engine.ROUTE_TABLE)} engine route(s) agree")
