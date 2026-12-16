#!/usr/bin/env python3
"""Extract the game client's item icons from CASC and decode them to PNG.

The client's own art is the icon an item page draws. The bytes live in the
client's CASC storage; `forge gamedata file` writes one out exactly as
stored (BLP2, 64x64, DXT1 or DXT5), and the `blp-decode` bin (data/blp-decode,
built on the vendored warcraft-rs wow-blp crate) re-encodes the pixels as
PNG. The whole pipeline:

    forge gamedata file --fdid <n> --out <n>.blp    one process per icon
    blp-decode --manifest <batch>.json              one process per batch

The cache is the client-derived root that already holds the tables, keyed
by build:

    wow-sync/databases/polestar/data/sources/client-tables/<build>/icons/<fdid>.png
    wow-sync/databases/polestar/data/sources/client-tables/<build>/icons/source.json
    wow-sync/databases/polestar/data/sources/client-tables/<build>/icons/index.tsv

It is host-local and never committed (the whole `wow-sync/` tree is
gitignored): Blizzard art is display-only. `testing/vendor_gate.py` fails
the build if client art is ever tracked.

Three artifacts land in the icons directory:

  - `<fdid>.png`   the decoded icon, written atomically (`.part` + rename)
  - `source.json`  provenance and counts — product, build, decoder, the
                   encrypted ledger. A pure function of the extraction: no
                   clock, no random.
  - `index.tsv`    the renderer's input: `item<TAB>item id<TAB>fdid` per
                   item the client gives an icon, plus `encrypted<TAB>fdid`
                   rows and one `build` row. Sorted by id; the same tables
                   produce byte-identical files.

CLI:

    client_icons.py --stats                what the tables and cache hold
    client_icons.py --export               extract every missing icon (resumable)
    client_icons.py --export --limit 50    a smoke run
    client_icons.py --export --fdid 135349 one icon, by hand
    client_icons.py --check                exit 1 when a readable icon is missing
    client_icons.py --self-test            planted cases, temp dirs, offline

`--export` is resumable: an fdid whose PNG exists is skipped, so an
interrupted run costs only the icons it had not reached. It prints one JSON
object; exit 0 when every attempted icon landed, 1 when some failed (listed
by id), 2 when the tables cannot be read, 3 when a tool is missing (forge,
blp-decode).

Two facts are not errors and must never be treated as one:

  - `IconFileDataID 0` in `Item.csv` is the client saying "no icon for this
    item". It is absent from the map, renders the placeholder, and refusing
    it as a failure is a bug.
  - An fdid whose CASC chunk is TACT-encrypted is art the client holds and
    this install cannot read (no key). The export records it under
    `encrypted` in `source.json` and `index.tsv`, so a later `--check`
    never reports it missing forever. A run's ledger is merged with the
    one already on disk, never clobbered by it.
"""

from __future__ import annotations

import argparse
import csv
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path

import client_items

ROOT = client_items.ROOT
TABLES_ROOT = client_items.TABLES_ROOT
# The client install forge reads. NOTTHOTT_WOW_CLIENT points at the host's
# install (this checkout carries no client); the module default keeps the
# same answer client_items gives.
CLIENT = Path(os.environ.get("NOTTHOTT_WOW_CLIENT") or client_items.CLIENT)
DECODER_VERSION = "wow-blp 0.7.0 (MIT OR Apache-2.0), via data/blp-decode"


def decoder_binary(decoder=None) -> str:
    """`blp-decode` from the argument, NOTTHOTT_BLP_DECODE, or PATH.

    Never a tree-relative path: like `forge`, the decoder is a host tool
    this script resolves by name, so a checkout cannot silently reach into
    another checkout's build tree.
    """
    for candidate in (decoder, os.environ.get("NOTTHOTT_BLP_DECODE"),
                      shutil.which("blp-decode")):
        if candidate and Path(candidate).is_file():
            return str(candidate)
    raise ToolMissing(
        "blp-decode not found: pass --decoder PATH, set NOTTHOTT_BLP_DECODE, "
        "or put blp-decode on PATH (build it with `cargo build --release "
        "-p blp-decode` in data/, on the vendored warcraft-rs clone)")

# forge writes a BLP in ~0.36 s, almost all of it re-opening the client, so
# parallelism pays less than the call count suggests: on the reference host
# six at a time beat eight (the disk thrashes before the CPU saturates).
DEFAULT_JOBS = 6
MAX_JOBS = 32
# One decoder process per batch, not per icon: process startup is the cost.
DECODE_BATCH = 400


class IconError(RuntimeError):
    """The pipeline cannot run. The message names what is missing."""


class ToolMissing(IconError):
    """A tool the pipeline needs is not on this host (exit 3)."""


def png_path(icons_dir: Path, fdid: int) -> Path:
    return Path(icons_dir) / f"{fdid}.png"


def _fdid_of(blp) -> int | None:
    """The fdid a staged `.blp` file is named for, when it is named for one."""
    try:
        return int(Path(str(blp)).stem)
    except (TypeError, ValueError):
        return None


def read_icons(item_csv: Path) -> dict:
    """item id -> icon file data id, for every `Item.csv` row that names one.

    A zero or empty column is the client saying "no icon", so those ids are
    not in the map; they are not filled in from anywhere else.
    """
    icons = {}
    with Path(item_csv).open(encoding="utf-8", errors="replace", newline="") as fh:
        reader = csv.DictReader(fh)
        header = reader.fieldnames or []
        for needed in ("ID", "IconFileDataID"):
            if needed not in header:
                raise client_items.ItemTableError(
                    f"{Path(item_csv).name} lacks column {needed}; header is "
                    f"{header[:8]}...")
        for row in reader:
            try:
                item_id = int((row.get("ID") or "").strip())
                fdid = int((row.get("IconFileDataID") or "").strip())
            except (TypeError, ValueError):
                continue
            if item_id > 0 and fdid > 0:
                icons[item_id] = fdid
    return icons


def resolve(build=None, tables_root=TABLES_ROOT):
    """(resolver, icons_dir, item id -> fdid) for one build."""
    build_dir = client_items.find_build_dir(build, Path(tables_root))
    item_csv = build_dir / "Item.csv"
    if not item_csv.is_file():
        raise client_items.ItemTableError(
            f"no Item.csv in {build_dir}: export it with "
            f"`client_items.py --export --build {build_dir.name}` first")
    resolver = client_items.ItemResolver.load(build=build_dir.name,
                                              tables_root=Path(tables_root))
    return resolver, build_dir / "icons", read_icons(item_csv)


def read_source(icons_dir: Path) -> dict:
    path = Path(icons_dir) / "source.json"
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}


def summary(resolver, icons_dir: Path, icons: dict, encrypted=None) -> dict:
    """The counts both `--stats` and `--export` print.

    An fdid the client serves from a TACT-encrypted chunk can never have a
    PNG on this host, so it is counted as encrypted rather than missing: the
    export that met it records it in `source.json`, and every later read
    trusts that record instead of reporting a permanent miss.
    """
    named = resolver.ids()
    resolved = sum(1 for item_id in named if item_id in icons)
    distinct = sorted(set(icons.values()))
    if encrypted is None:
        encrypted = read_source(icons_dir).get("encrypted") or []
    known_encrypted = {int(f) for f in encrypted if str(f).isdigit()}
    on_disk = sum(1 for fdid in distinct if png_path(icons_dir, fdid).is_file())
    blocked = sum(1 for fdid in distinct if fdid in known_encrypted)
    return {
        "build": resolver.build,
        "icons_dir": str(icons_dir),
        "items_named": len(named),
        "items_resolved": resolved,
        "items_unresolved": len(named) - resolved,
        "coverage": round(resolved / len(named), 4) if named else 0.0,
        "item_rows": resolver.item_stats.get("item_rows", 0),
        "distinct_icons": len(distinct),
        "pngs_on_disk": on_disk,
        "pngs_encrypted": blocked,
        "pngs_missing": len(distinct) - on_disk - blocked,
    }


def forge_call(binary, defs, wow, fdid: int, blp: Path) -> tuple:
    """One `forge gamedata file`. Returns `(error, encrypted, detail)`.

    `encrypted` is not an error: forge says the chunk needs a TACT key this
    install does not have, so the client holds the art and the host cannot
    read it. The bytes forge leaves are zeros, not an icon, and are never
    decoded.
    """
    argv = [binary, "gamedata", "file", "--wow", str(wow),
            "--fdid", str(fdid), "--out", str(blp)]
    if defs:
        argv += ["--defs", str(defs)]
    try:
        done = subprocess.run(argv, capture_output=True, text=True, timeout=120)
    except subprocess.TimeoutExpired:
        return "forge ran longer than 120s", False, ""
    output = "\n".join(part for part in (done.stdout, done.stderr) if part).strip()
    detail = " ".join(output.splitlines()[-2:])[:300]
    if "left as zeros" in output or "encrypted" in output.lower():
        return "", True, detail
    if done.returncode != 0:
        return f"forge exit {done.returncode}: {detail}", False, detail
    if not blp.is_file() or blp.stat().st_size < 16:
        return "forge wrote no file", False, detail
    return "", False, detail


def decode(entries: list, decoder: str) -> list:
    """Decode (blp, png) pairs in batches; return [(blp, error)] failures."""
    failures = []
    for start in range(0, len(entries), DECODE_BATCH):
        batch = entries[start:start + DECODE_BATCH]
        handle, name = tempfile.mkstemp(prefix="icons-", suffix=".json")
        with os.fdopen(handle, "w", encoding="utf-8") as fh:
            json.dump([{"blp": str(blp), "png": str(png)}
                       for blp, png in batch], fh)
        try:
            done = subprocess.run([decoder, "--manifest", name],
                                  capture_output=True, text=True, timeout=600)
        except subprocess.TimeoutExpired:
            failures.append((batch[0][0], "decoder ran longer than 600s"))
            continue
        finally:
            os.unlink(name)
        try:
            report = json.loads(done.stdout or "{}")
        except ValueError:
            report = {"failed": [{"blp": "batch",
                                  "error": (done.stderr or "")[:300]}]}
        for failure in report.get("failed") or []:
            failures.append((failure.get("blp"), str(failure.get("error"))[:200]))
        if done.returncode not in (0, 1):
            failures.append((batch[0][0],
                             f"decoder exit {done.returncode}: "
                             f"{(done.stderr or '')[:200]}"))
    return failures


def export_icons(resolver, icons_dir: Path, icons: dict, jobs: int = DEFAULT_JOBS,
                 forge=None, defs=None, wow=None, fdids=None, limit=None,
                 decoder=None) -> dict:
    """Extract and decode every missing icon; resumable, parallel, atomic."""
    icons_dir = Path(icons_dir)
    icons_dir.mkdir(parents=True, exist_ok=True)
    if fdids:
        wanted = sorted({int(f) for f in fdids if int(f) > 0})
    else:
        wanted = sorted(set(icons.values()))
    missing = [f for f in wanted
               if not png_path(icons_dir, f).is_file()
               and f not in _known_encrypted(icons_dir)]
    skipped = len(wanted) - len(missing)
    if limit is not None:
        missing = missing[:max(0, int(limit))]

    # A complete cache needs no tools: --export on it is a successful no-op,
    # not a missing-forge error. Only work that must be extracted needs
    # forge and the decoder.
    if not missing:
        record = summary(resolver, icons_dir, icons)
        record.update({"attempted": 0, "extracted": 0,
                       "skipped_existing": skipped,
                       "encrypted": sorted(_known_encrypted(icons_dir)),
                       "failed": [], "seconds": 0.0})
        write_artifacts(resolver, icons_dir, icons, record)
        return record

    try:
        binary = client_items.forge_binary(forge)
    except client_items.ItemTableError as exc:
        # The documented contract: a missing tool is exit 3, not a bad
        # table (exit 2). forge_binary reports the missing tool as an
        # ItemTableError; this boundary is what makes the distinction hold.
        raise ToolMissing(str(exc)) from exc
    decoder_path = decoder_binary(decoder)
    wow = wow or CLIENT
    if not Path(wow).is_dir():
        raise ToolMissing(
            f"no client install at {wow}: pass --wow DIR or set "
            f"NOTTHOTT_WOW_CLIENT (forge reads the CASC storage under it)")
    defs = defs or os.environ.get("WOWDBDEFS")
    if not defs:
        raise ToolMissing(
            "forge refuses to run without a WoWDBDefs checkout: pass --defs "
            "DIR or set WOWDBDEFS (the pinned polestar clone keeps one under "
            "wow-sync/clones/polestar/data/sources/wowdbdefs)")

    started = time.monotonic()

    failures = []
    encrypted = []
    extracted = 0
    # Phase 1: forge writes the BLP bytes, `jobs` at a time, into a staging
    # directory this run deletes — the client's raw art never sits in the
    # cache. Batches decode as they fill, so a killed run keeps every icon
    # it had already turned into PNG instead of losing a long extraction.
    with tempfile.TemporaryDirectory(prefix="blp-", dir=icons_dir) as staging:
        staging = Path(staging)

        def one(fdid):
            blp = staging / f"{fdid}.blp"
            return fdid, blp, forge_call(binary, defs, wow, fdid, blp)

        def flush(pairs):
            nonlocal extracted
            for blp, error in decode(pairs, decoder_path):
                failures.append({"fdid": _fdid_of(blp), "error": error})
            extracted += sum(1 for _, png in pairs if png.is_file())
            pairs.clear()

        pending = []
        with ThreadPoolExecutor(max_workers=max(1, min(int(jobs), MAX_JOBS))) as pool:
            futures = [pool.submit(one, fdid) for fdid in missing]
            for future in as_completed(futures):
                fdid, blp, (error, is_encrypted, detail) = future.result()
                if is_encrypted:
                    encrypted.append({"fdid": fdid, "detail": detail})
                    continue
                if error:
                    failures.append({"fdid": fdid, "error": error})
                    continue
                pending.append((blp, png_path(icons_dir, fdid)))
                if len(pending) >= DECODE_BATCH:
                    flush(pending)
        if pending:
            flush(pending)

    record = summary(resolver, icons_dir, icons)
    record.update({
        "attempted": len(missing),
        "extracted": extracted,
        "skipped_existing": skipped,
        "encrypted": encrypted,
        "failed": failures,
        "seconds": round(time.monotonic() - started, 1),
    })
    write_artifacts(resolver, icons_dir, icons, record)
    return record


def _known_encrypted(icons_dir: Path) -> set[int]:
    """fdids this install recorded as TACT-encrypted: not extractable here.

    The ledger is written by forge itself ("left as zeros"/encrypted), so it
    is the record of what this client build cannot read — an export must not
    re-attempt those forever, and a complete cache must export as a no-op.
    """
    return {int(f) for f in read_source(icons_dir).get("encrypted") or []
            if str(f).isdigit()}


def _ledger(icons_dir: Path, fresh: list) -> list:
    """The encrypted ledger: this run's findings merged with what is on disk.

    A one-icon `--export --fdid N` that meets no encrypted chunk must not
    erase the record of the 24 the full run met. `fresh` may be the
    extraction's `{"fdid": ..., "detail": ...}` rows or bare fdids (a no-op
    run passes the ledger it already knows).
    """
    prior = {int(f) for f in read_source(icons_dir).get("encrypted") or []
             if str(f).isdigit()}
    found = set()
    for row in fresh:
        fdid = row.get("fdid") if isinstance(row, dict) else row
        if str(fdid).isdigit():
            found.add(int(fdid))
    return sorted(prior | found)


def write_artifacts(resolver, icons_dir: Path, icons: dict, record: dict) -> None:
    """Provenance beside the art, and the renderer's index beside both.

    `source.json` is a pure function of the extraction — no clock, no
    random, same tables and build give the same file. `index.tsv` is the
    deterministic line format the site renderer parses (no JSON library in
    the renderer): item rows sorted by id, then encrypted fdids sorted.
    """
    icons_dir = Path(icons_dir)
    product = "wowf"
    install = str(CLIENT)
    build_record = resolver.build_dir / "source.json"
    if build_record.is_file():
        try:
            prior = json.loads(build_record.read_text(encoding="utf-8"))
            product = prior.get("product") or product
            install = prior.get("from") or install
        except (OSError, ValueError):
            pass
    encrypted = _ledger(icons_dir, record.get("encrypted") or [])
    source = {
        "about": "The client's own item icons, extracted from the CASC "
                 "storage by forge and decoded to PNG. Display-only: this "
                 "directory is host-local and never committed.",
        "product": product,
        "build": resolver.build,
        "from": install,
        "tables": ["Item"],
        "decoder": DECODER_VERSION,
        "licence": "Blizzard art, display-only: extracted from the client, "
                   "never committed, never redistributed",
        "items_resolved": record.get("items_resolved"),
        "items_unresolved": record.get("items_unresolved"),
        "distinct_icons": record.get("distinct_icons"),
        "pngs_on_disk": record.get("pngs_on_disk"),
        "encrypted": encrypted,
        "encrypted_note": "icon chunks the client serves from TACT-encrypted "
                          "sections: this install has no key, so no PNG "
                          "exists and the page draws its placeholder",
    }
    (icons_dir / "source.json").write_text(json.dumps(source, indent=2) + "\n",
                                           encoding="utf-8")

    lines = [
        "# item icons, written by client_icons.py --export — the site renderer's input",
        "# item<TAB>item id<TAB>icon file data id, sorted by id; the client",
        "# records no icon (IconFileDataID 0) for ids absent from this list",
        f"build\t{resolver.build}",
    ]
    lines += [f"item\t{item_id}\t{icons[item_id]}" for item_id in sorted(icons)]
    lines += [f"encrypted\t{fdid}" for fdid in encrypted]
    (icons_dir / "index.tsv").write_text("\n".join(lines) + "\n", encoding="utf-8")


def self_test() -> int:
    """Planted cases in temp dirs: each way the pipeline lies dies by name."""
    import io
    import contextlib

    failures: list[str] = []

    def build_fake(tmp: Path, icons: dict, encrypted=(), pngs=()) -> Path:
        """A build directory with the two CSVs and whatever PNGs are named."""
        build_dir = tmp / "1.60.1.99999"
        (build_dir / "icons").mkdir(parents=True)
        (build_dir / "ItemSparse.csv").write_text(
            "ID,Display_lang,OverallQualityID,ItemLevel\n"
            "19019,Thunderfury,5,80\n", encoding="utf-8")
        item_rows = "".join(
            f"{item_id},0,0,0,{fdid}\n" for item_id, fdid in icons.items())
        (build_dir / "Item.csv").write_text(
            "ID,ClassID,SubclassID,ItemName_lang,IconFileDataID\n" + item_rows,
            encoding="utf-8")
        for fdid in pngs:
            (build_dir / "icons" / f"{fdid}.png").write_bytes(b"\x89PNG fake")
        if encrypted:
            (build_dir / "icons" / "source.json").write_text(
                json.dumps({"encrypted": list(encrypted)}), encoding="utf-8")
        return build_dir

    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {19019: 135349}, pngs=(135349,))
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = _check(build_dir.name, Path(tmp))
        if code != 0:
            failures.append(f"--check exited {code} with every icon on disk")

    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {19019: 135349}, pngs=())
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = _check(build_dir.name, Path(tmp))
        body = out.getvalue()
        if code != 1 or "pngs_missing" not in body:
            failures.append(f"--check exited {code} with an icon missing: {body[:200]}")

    # An encrypted icon is not a missing icon: the ledger keeps --check honest.
    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {19019: 135349, 868: 133488},
                               encrypted=(133488,), pngs=(135349,))
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = _check(build_dir.name, Path(tmp))
        if code != 0:
            failures.append("--check reported a TACT-encrypted icon as missing")

    # The ledger merges: a later one-icon export that meets no encrypted
    # chunk must not erase the full run's record.
    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {19019: 135349, 868: 133488},
                               encrypted=(133488,), pngs=(135349, 133488))
        resolver, icons_dir, icons = resolve(build_dir.name, Path(tmp))
        record = summary(resolver, icons_dir, icons)
        write_artifacts(resolver, icons_dir, icons,
                        {**record, "encrypted": []})
        merged = json.loads((icons_dir / "source.json").read_text())["encrypted"]
        if merged != [133488]:
            failures.append(f"the ledger was clobbered by an empty run: {merged}")

    # IconFileDataID 0 is "no icon", not a failure: it is absent from the
    # map, and --check does not count it.
    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {}, pngs=())
        # overwrite Item.csv with a zero-icon row
        (build_dir / "Item.csv").write_text(
            "ID,ClassID,SubclassID,ItemName_lang,IconFileDataID\n19019,0,0,x,0\n",
            encoding="utf-8")
        try:
            _, icons_dir, icons = resolve(build_dir.name, Path(tmp))
        except client_items.ItemTableError as exc:
            failures.append(f"a zero IconFileDataID refused: {exc}")
        else:
            if icons:
                failures.append(f"a zero IconFileDataID entered the map: {icons}")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = _check(build_dir.name, Path(tmp))
            if code != 0:
                failures.append("--check demanded an icon the client records none for")

    # index.tsv is deterministic: same tables, byte-identical file.
    with tempfile.TemporaryDirectory() as tmp:
        build_dir = build_fake(Path(tmp), {19019: 135349, 868: 133488},
                               encrypted=(133488,), pngs=(135349,))
        resolver, icons_dir, icons = resolve(build_dir.name, Path(tmp))
        record = summary(resolver, icons_dir, icons)
        write_artifacts(resolver, icons_dir, icons, record)
        first = (icons_dir / "index.tsv").read_bytes()
        (icons_dir / "index.tsv").write_bytes(b"stale\n")
        write_artifacts(resolver, icons_dir, icons, record)
        if (icons_dir / "index.tsv").read_bytes() != first:
            failures.append("index.tsv was not byte-identical across runs")

    for failure in failures:
        print(f"FAIL {failure}")
    if failures:
        return 1
    print("PASS — the check, the encrypted ledger, the zero-icon refusal, "
          "the ledger merge and index.tsv determinism each hold")
    return 0


def _check(build, tables_root) -> int:
    """Run the --check verdict for one build; used by --check and --self-test."""
    try:
        resolver, icons_dir, icons = resolve(build, tables_root)
    except (client_items.ItemTableError, OSError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2
    report = summary(resolver, icons_dir, icons)
    print(json.dumps({**report, "ok": not report["pngs_missing"]}, indent=2))
    return 1 if report["pngs_missing"] else 0


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(
        description="Extract the client's item icons (BLP -> PNG) into the "
                    "client-derived cache.")
    ap.add_argument("--build",
                    help="client build, full (1.60.1.71427) or as a dump records it (71427)")
    ap.add_argument("--tables-root", help="override the client-tables directory")
    ap.add_argument("--export", action="store_true", help="extract the missing icons")
    ap.add_argument("--check", action="store_true",
                    help="exit 1 when an icon the tables name has no PNG")
    ap.add_argument("--stats", action="store_true", help="what the tables and cache hold")
    ap.add_argument("--jobs", type=int, default=DEFAULT_JOBS,
                    help=f"parallel forge calls (default {DEFAULT_JOBS})")
    ap.add_argument("--limit", type=int, help="stop after this many missing icons")
    ap.add_argument("--fdid", type=int, action="append", default=[],
                    help="extract this icon only (repeatable)")
    ap.add_argument("--forge", help="path to the forge binary (else FORGE or PATH)")
    ap.add_argument("--decoder", help="path to the blp-decode binary "
                                      "(else NOTTHOTT_BLP_DECODE or PATH)")
    ap.add_argument("--defs", help="WoWDBDefs checkout for forge (else WOWDBDEFS)")
    ap.add_argument("--wow", help="the client install forge reads "
                                  "(else NOTTHOTT_WOW_CLIENT or the module default)")
    ap.add_argument("--self-test", action="store_true",
                    help="planted cases: the check, the ledger and the refusals")
    args = ap.parse_args(argv)

    if args.self_test:
        return self_test()

    tables_root = Path(args.tables_root).expanduser() if args.tables_root else TABLES_ROOT
    if args.check:
        return _check(args.build, tables_root)

    try:
        resolver, icons_dir, icons = resolve(args.build, tables_root)
    except (client_items.ItemTableError, OSError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2

    if args.export:
        try:
            record = export_icons(resolver, icons_dir, icons, args.jobs,
                                  args.forge, args.defs, args.wow,
                                  args.fdid, args.limit, args.decoder)
        except ToolMissing as exc:
            print(f"ERROR: {exc}", file=sys.stderr)
            return 3
        except (client_items.ItemTableError, OSError) as exc:
            print(f"ERROR: {exc}", file=sys.stderr)
            return 2
        print(json.dumps({"ok": not record["failed"], **record}, indent=2))
        return 1 if record["failed"] else 0

    print(json.dumps(summary(resolver, icons_dir, icons), indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
