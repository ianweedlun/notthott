"""Idempotently release a next-wave Kanban card from .github/waves/<wave_key>.json.

Usage:
    python3 scripts/cd/release_wave.py <wave_key> [--waves-dir .github/waves]
        [--kanban-db /home/ian/.hermes/kanban/boards/notthott/kanban.db] [--dry-run]

Also importable:
    from release_wave import release_wave
    release_wave(wave_key, waves_dir, kanban_db_path, dry_run=False, runner=None)

Validation rules:
- wave_key must be a simple name ([A-Za-z0-9_-]+); never path traversal.
- Wave JSON is an object with non-empty string `marker`, `title`, `body` and `assignee`
  strictly equal to "bender" (never orchestrator or any other profile).
- Optional `skills` (list of str, default ["notthott"]) and `parents` (list of str).
- `marker` is ensured to appear in the card body so the read-only marker lookup in
  kanban.db makes re-runs idempotent (never creates duplicate cards).
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sqlite3
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from common import KANBAN_BOARD, KANBAN_DB, run  # noqa: E402
from redact import redact  # noqa: E402

DEFAULT_WAVES_DIR = ".github/waves"
WAVE_KEY_RE = re.compile(r"^[A-Za-z0-9_-]{1,64}$")


def find_existing_task(marker: str, kanban_db_path: str) -> str | None:
    """Read-only lookup for a non-archived task whose body contains marker."""
    con = sqlite3.connect(f"file:{kanban_db_path}?mode=ro", uri=True)
    try:
        row = con.execute(
            "SELECT id FROM tasks WHERE instr(coalesce(body,''), ?) > 0 AND status != 'archived' LIMIT 1",
            (marker,),
        ).fetchone()
        return str(row[0]) if row and row[0] else None
    finally:
        con.close()


def load_wave(wave_key: str, waves_dir: str) -> dict:
    if not WAVE_KEY_RE.fullmatch(wave_key or ""):
        raise ValueError(f"invalid wave_key {wave_key!r} (must match {WAVE_KEY_RE.pattern})")
    path = os.path.join(waves_dir, f"{wave_key}.json")
    with open(path, "r", encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, dict):
        raise ValueError(f"wave {wave_key}: top-level JSON must be an object")
    for k in ("marker", "title", "body"):
        if not isinstance(data.get(k), str) or not data[k].strip():
            raise ValueError(f"wave {wave_key}: missing or empty string field {k!r}")
    if data.get("assignee") != "bender":
        raise ValueError(f"wave {wave_key}: assignee must be 'bender' (got {data.get('assignee')!r})")
    skills = data.get("skills", ["notthott"])
    parents = data.get("parents", [])
    if not isinstance(skills, list) or not all(isinstance(s, str) and s for s in skills):
        raise ValueError(f"wave {wave_key}: skills must be a list of non-empty strings")
    if not isinstance(parents, list) or not all(isinstance(p, str) and p for p in parents):
        raise ValueError(f"wave {wave_key}: parents must be a list of non-empty strings")
    body = data["body"] if data["marker"] in data["body"] else f"{data['body']}\n\n{data['marker']}"
    return {
        "marker": data["marker"],
        "title": data["title"],
        "body": body,
        "assignee": "bender",
        "skills": skills,
        "parents": parents,
    }


def _parse_created_task_id(stdout: str) -> str | None:
    m = re.search(r"\bt_[0-9a-f]{8,}\b", stdout or "")
    for line in (stdout or "").splitlines()[::-1]:
        line = line.strip()
        if not line.startswith(("{", '"')):
            continue
        try:
            obj = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(obj, dict):
            tid = obj.get("task_id") or obj.get("id")
            if isinstance(tid, str) and tid.startswith("t_"):
                return tid
        elif isinstance(obj, str) and obj.startswith("t_"):
            return obj
    return m.group(0) if m else None


def release_wave(wave_key: str, waves_dir: str = DEFAULT_WAVES_DIR,
                 kanban_db_path: str = KANBAN_DB, dry_run: bool = False, runner=None) -> dict:
    spec = load_wave(wave_key, waves_dir)
    existing = find_existing_task(spec["marker"], kanban_db_path)
    if existing:
        return {"released": False, "existing_task_id": existing, "wave": wave_key}

    if dry_run:
        return {
            "released": False,
            "dry_run": True,
            "would_create": True,
            "wave": wave_key,
            "title": spec["title"],
            "assignee": spec["assignee"],
        }

    cmd = ["hermes", "kanban", "--board", KANBAN_BOARD, "create"]
    for skill in spec["skills"]:
        cmd += ["--skill", skill]
    for parent in spec["parents"]:
        cmd += ["--parent", parent]
    cmd += [
        "--assignee", spec["assignee"],
        "--body", spec["body"],
        "--idempotency-key", f"cd-wave-{spec['marker']}",
        "--json",
        spec["title"],
    ]
    _, out, _ = run(cmd, check=True, timeout=60, runner=runner)
    task_id = _parse_created_task_id(out)
    if not task_id:
        task_id = find_existing_task(spec["marker"], kanban_db_path)
    if not task_id:
        raise RuntimeError(f"hermes kanban create returned no task id and marker lookup empty (out={redact(out)[-200:]})")
    # Confirm via read-only DB lookup by marker when available (never trust stdout alone blindly).
    confirmed = find_existing_task(spec["marker"], kanban_db_path)
    if confirmed:
        task_id = confirmed
    return {"released": True, "task_id": task_id, "wave": wave_key}


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("wave_key", help="Key of .github/waves/<wave_key>.json")
    ap.add_argument("--waves-dir", default=DEFAULT_WAVES_DIR)
    ap.add_argument("--kanban-db", default=KANBAN_DB)
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args(argv)
    try:
        res = release_wave(args.wave_key, args.waves_dir, args.kanban_db, dry_run=args.dry_run)
    except Exception as e:  # noqa: BLE001
        print(f"release_wave failed: {redact(str(e))}", file=sys.stderr)
        return 1
    print(redact(json.dumps(res, indent=2)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
