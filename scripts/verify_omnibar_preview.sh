#!/usr/bin/env bash
# Verify #275: omnibar live search preview dropdown + ASK routing markup & API.
#
# Usage: scripts/verify_omnibar_preview.sh [BASE_URL]
#   BASE_URL defaults to $BASE or https://notthott.weedlun.me
#
# Checks on the target BASE:
#   1. GET / exposes both omnibar combobox/listbox pairs with unique IDs,
#      aria-controls matching each listbox, hidden EMPTY SSR listboxes
#      (0 initial reading words), native form action=/search fallback, and the
#      inline preview script (with /api/v1/search, /ask routing, no innerHTML).
#   2. GET /api/v1/search?q=Frost&limit=8 returns 200 JSON results carrying
#      path, name, kind, and icon_id.
set -euo pipefail

BASE="${1:-${BASE:-https://notthott.weedlun.me}}"
BASE="${BASE%/}"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

code_home="$(curl -sS -o "$WORK/home.html" -w '%{http_code}' "$BASE/")"
if [[ "$code_home" != "200" ]]; then
  echo "FAIL GET / http_status=$code_home expected=200"
  exit 1
fi

python3 - "$WORK/home.html" <<'PY'
import sys
from html.parser import HTMLParser

html = open(sys.argv[1], encoding="utf-8").read()

class L(HTMLParser):
    def __init__(self):
        super().__init__()
        self.ids = {}
        self.inputs = []
        self.forms = []
        self.listboxes = {}
        self._lb_id = None
        self._lb_depth = 0
        self.scripts = []
        self._in_script = False
        self._buf = []
    def handle_starttag(self, tag, attrs):
        d = dict(attrs)
        if d.get("id"):
            self.ids[d["id"]] = self.ids.get(d["id"], 0) + 1
        if tag == "input" and d.get("name") == "q":
            self.inputs.append(d)
        if tag == "form":
            self.forms.append(d)
        if d.get("role") == "listbox":
            lid = d.get("id", "")
            self.listboxes[lid] = {"attrs": d, "text": "", "children": 0}
            self._lb_id = lid
            self._lb_depth = 1
        elif self._lb_id is not None:
            if tag not in ("br", "img", "meta", "link", "input"):
                self._lb_depth += 1
                self.listboxes[self._lb_id]["children"] += 1
        if tag == "script" and "src" not in d:
            self._in_script = True
            self._buf = []
    def handle_endtag(self, tag):
        if tag == "script" and self._in_script:
            self.scripts.append("".join(self._buf))
            self._in_script = False
            return
        if self._lb_id is not None:
            self._lb_depth -= 1
            if self._lb_depth <= 0:
                self._lb_id = None
                self._lb_depth = 0
    def handle_data(self, data):
        if self._in_script:
            self._buf.append(data)
        elif self._lb_id is not None:
            self.listboxes[self._lb_id]["text"] += data

l = L()
l.feed(html)
fails = []
dup_ids = [k for k, v in l.ids.items() if v > 1]
if dup_ids:
    fails.append(f"duplicate IDs: {dup_ids}")

combos = [i for i in l.inputs if i.get("role") == "combobox"]
if len(combos) < 2:
    fails.append(f"combobox inputs count={len(combos)} want>=2")
controls_seen = set()
for i in combos:
    for k, v in [("aria-haspopup", "listbox"), ("aria-autocomplete", "list")]:
        if i.get(k) != v:
            fails.append(f"combobox {k}={i.get(k)!r} want {v}")
    c = i.get("aria-controls", "")
    if not c or c not in l.listboxes:
        fails.append(f"aria-controls {c!r} does not resolve to a listbox")
        continue
    if c in controls_seen:
        fails.append(f"shared aria-controls {c!r}")
    controls_seen.add(c)
    lb = l.listboxes[c]
    if not lb["attrs"].get("id"):
        fails.append("listbox missing id")
    st = lb["attrs"].get("style", "")
    if "display:none" not in st:
        fails.append(f"listbox {c} not hidden inline")
    for pos in ("position:absolute", "left:0", "right:0", "z-index:", "background-color:#181a1f"):
        if pos not in st:
            fails.append(f"listbox {c} style missing {pos!r}")
    if lb["text"].strip() or lb["children"]:
        fails.append(f"listbox {c} not empty in SSR")

if not any(f.get("action") == "/search" and f.get("method") == "get" for f in l.forms):
    fails.append("native form method=get action=/search missing")

script = "\n".join(l.scripts)
for needle in ["/api/v1/search", "limit=8", "/ask?q=", "isQuestion", "createElement", "textContent"]:
    if needle not in script:
        fails.append(f"inline script missing {needle!r}")
if "innerHTML" in script:
    fails.append("inline script uses innerHTML")

if fails:
    for f in fails:
        print("FAIL omnibar markup:", f)
    sys.exit(1)
print(f"PASS omnibar markup: comboboxes={len(combos)} listboxes={len(l.listboxes)} unique_ids={len(l.ids)}")
PY

code_api="$(curl -sS -o "$WORK/search.json" -w '%{http_code}' "$BASE/api/v1/search?q=Frost&limit=8")"
if [[ "$code_api" != "200" ]]; then
  echo "FAIL GET /api/v1/search http_status=$code_api expected=200"
  exit 1
fi
python3 - "$WORK/search.json" <<'PY'
import json, sys
data = json.load(open(sys.argv[1], encoding="utf-8"))
rows = data.get("results", [])
if not rows:
    print("FAIL /api/v1/search results empty")
    sys.exit(1)
for idx, r in enumerate(rows[:8]):
    for key in ("path", "name", "kind"):
        if key not in r or r[key] in (None, ""):
            print(f"FAIL result[{idx}] missing {key}: {r!r}")
            sys.exit(1)
    if "icon_id" not in r:
        print(f"FAIL result[{idx}] missing icon_id key: {r!r}")
        sys.exit(1)
print(f"PASS /api/v1/search rows={len(rows)} first={rows[0].get('name')!r} path={rows[0].get('path')!r} icon_id={rows[0].get('icon_id')!r}")
PY
