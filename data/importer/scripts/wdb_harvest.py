#!/usr/bin/env python3
"""Stamp a WDB capture: copy the client's Cache/WDB files into a pinned,
dated capture dir before anything parses them.

The harvest procedure (docs/wdb-harvest.md) forbids parsing a live cache
in place and forbids a clock: a capture is stamped at copy time with an
EXPLICIT build, session date, locale and origin, plus a per-file sha256,
so the parser-side decode can always name the capture it read. The
stamps are arguments, never the wall clock — `--now` is required, in
the market-pin style (docs/data-precedence.md, the market pin).

Modes:
  --stamp  copy SOURCE_DIR's *.wdb files into DEST_DIR (created; refuses
           to overwrite an existing capture) and write meta.json
  --verify recompute every sha256/byte count in DEST_DIR's meta.json
           from the bytes on disk and refuse any drift by name

Determinism: same bytes + same arguments give a byte-identical meta.json
(sorted keys, no clock beyond the injected --now, no random).

Usage:
  wdb_harvest.py --stamp SOURCE_DIR DEST_DIR --build 71427 --locale enUS
                 --session-date 2026-12-15 --origin supervised --now ISO8601
                 [--note "..."]
  wdb_harvest.py --verify DEST_DIR

Exits 0 clean; 1 refused (named on stderr).
"""
import argparse
import hashlib
import json
import shutil
import sys
from pathlib import Path

WDB_SUFFIX = ".wdb"


def refuse(code, detail):
    print(f"wdb_harvest: refused {code}: {detail}", file=sys.stderr)
    sys.exit(1)


def digest(path):
    data = path.read_bytes()
    return hashlib.sha256(data).hexdigest(), len(data)


def stamp(args):
    source = Path(args.source)
    if not source.is_dir():
        refuse("source-missing", f"{source} is not a directory")
    files = sorted(p for p in source.iterdir()
                   if p.is_file() and p.suffix == WDB_SUFFIX)
    if not files:
        refuse("no-captures",
               f"{source} holds no *{WDB_SUFFIX} files; nothing to stamp")
    dest = Path(args.dest)
    if dest.exists():
        refuse("capture-exists",
               f"{dest} already exists; a capture is never overwritten — "
               "use a new capture id")
    dest.mkdir(parents=True)

    entries = {}
    for path in files:
        sha, size = digest(path)
        shutil.copy2(path, dest / path.name)
        entries[path.name] = {"sha256": sha, "bytes": size}
    meta = {
        "capture_id": dest.name,
        "build": args.build,
        "locale": args.locale,
        "session_date": args.session_date,
        "origin": args.origin,
        "fetched_at": args.now,
        "note": args.note or "",
        "files": entries,
    }
    (dest / "meta.json").write_text(
        json.dumps(meta, ensure_ascii=False, indent=1, sort_keys=True) + "\n",
        encoding="utf-8")
    print(f"stamped: {len(entries)} caches -> {dest} "
          f"(build {args.build}, {args.locale}, {args.session_date}, "
          f"{args.origin})")
    return 0


def verify(args):
    dest = Path(args.dest)
    meta_path = dest / "meta.json"
    if not meta_path.is_file():
        refuse("meta-missing", f"{meta_path} does not exist")
    meta = json.loads(meta_path.read_text(encoding="utf-8"))
    for name, pinned in sorted(meta["files"].items()):
        path = dest / name
        if not path.is_file():
            refuse("file-missing", f"{path} named by meta.json is gone")
        sha, size = digest(path)
        if sha != pinned["sha256"] or size != pinned["bytes"]:
            refuse("capture-drift",
                   f"{path}: sha256/bytes {sha}/{size} against the pinned "
                   f"{pinned['sha256']}/{pinned['bytes']}")
    print(f"verify: {len(meta['files'])} caches byte-identical to the "
          f"pinned meta ({meta['capture_id']})")
    return 0


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    mode = ap.add_mutually_exclusive_group(required=True)
    mode.add_argument("--stamp", nargs=2, metavar=("SOURCE_DIR", "DEST_DIR"))
    mode.add_argument("--verify", metavar="DEST_DIR")
    ap.add_argument("--build", type=int)
    ap.add_argument("--locale")
    ap.add_argument("--session-date",
                    help="the play session's date, YYYY-MM-DD, given "
                         "explicitly — never derived from a clock")
    ap.add_argument("--origin", choices=("supervised", "headless"))
    ap.add_argument("--now",
                    help="the stamping instant, ISO-8601, injected — the "
                         "tool never reads a clock")
    ap.add_argument("--note")
    args = ap.parse_args(argv)
    if args.stamp:
        missing = [name for name, value in
                   (("build", args.build), ("locale", args.locale),
                    ("session-date", args.session_date),
                    ("origin", args.origin), ("now", args.now))
                   if value is None]
        if missing:
            refuse("missing-stamp",
                   "--stamp requires " + ", ".join(f"--{m}" for m in missing))
        args.source, args.dest = args.stamp
        return stamp(args)
    args.dest = args.verify
    return verify(args)


if __name__ == "__main__":
    sys.exit(main())
