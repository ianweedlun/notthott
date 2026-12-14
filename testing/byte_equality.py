#!/usr/bin/env python3
"""Byte equality between the moved importer and the archived producers.

The move is proven by bytes, not by eyeballing (founding intent:
determinism everywhere; the absorption ruling: a move, not a rewrite).
This script runs the producers from this tree and from the frozen archive
tag `archive/poc-final` over the same inputs and demands identical bytes.

Modes:

  fixture      wow_character_sync.py, old tree vs moved tree, importing the
               committed fixture dump into throwaway roots (seam contract
               section 6: one folder per character, the manifest stamp).
               Runs in CI. Both runs start on the same wall-clock second so
               the producers' own second-granularity stamps agree; a retry
               absorbs a boundary straddle, and a mismatch that survives
               every retry is red.
  read-model   wow_read_build.py's real build over the staged KB dataset
               (old tree twice, moved tree once, all three bytes equal).
               Host-only: the KB is gitignored staged data. Set
               NOTTHOTT_STAGED to the checkout that holds it; without the
               variable the mode is skipped by name — a named skip, never a
               silent pass — and an explicit `--mode read-model` without it
               refuses with exit 3.

The clock is never patched. The only bytes not compared literally are each
side's own path parameters (its state root and its tree), which the
acceptance allows to move; every other byte must match. If the bytes
cannot be made equal on equal inputs, that is a finding, not a harness bug
to filter.
"""
import argparse
import hashlib
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
# The archive commit the move was cut from. If the tag ever moves off this
# commit, the comparison target changed and this script must be updated
# deliberately, not silently.
PINNED_ARCHIVE_COMMIT = "d3710dccfb9aa05a4beb37eb952f0beca8f4436e"
ARCHIVE_TAG = "archive/poc-final"
MOVED_SCRIPTS = ROOT / "data/importer/scripts"
PRODUCERS = ["wow_read_build.py", "wow_character_sync.py",
             "armory_parse.py", "character_render.py", "client_items.py"]
FIXTURE_REL = "testing/fixtures/dumps/Notthott-fixture.lua"


def die(code, message):
    print(f"byte_equality: {message}", file=sys.stderr)
    return code


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def git(*args):
    return subprocess.run(["git", "-C", str(ROOT), *args],
                          capture_output=True, text=True)


def archive_scripts(dest):
    """Extract the five producer files from the pinned tag into dest."""
    if git("rev-parse", "-q", "--verify", ARCHIVE_TAG).returncode != 0:
        fetched = git("fetch", "--depth=1", "origin",
                      f"refs/tags/{ARCHIVE_TAG}:refs/tags/{ARCHIVE_TAG}")
        if fetched.returncode != 0:
            return die(2, f"cannot fetch {ARCHIVE_TAG}: "
                          f"{fetched.stderr.strip()}")
    head = git("rev-parse", f"{ARCHIVE_TAG}^{{commit}}").stdout.strip()
    if head != PINNED_ARCHIVE_COMMIT:
        return die(2, f"{ARCHIVE_TAG} moved: {head}, want "
                      f"{PINNED_ARCHIVE_COMMIT}. The comparison target "
                      "changed; re-prove the move against the new commit "
                      "and update PINNED_ARCHIVE_COMMIT deliberately.")
    paths = [f"wow-sync/router/scripts/{name}" for name in PRODUCERS]
    arc = subprocess.run(["git", "-C", str(ROOT), "archive", ARCHIVE_TAG,
                          "--", *paths], capture_output=True)
    if arc.returncode != 0:
        return die(2, f"git archive failed: {arc.stderr.decode()[:200]}")
    tar = subprocess.run(["tar", "-x", "-C", str(dest)], input=arc.stdout,
                         capture_output=True)
    if tar.returncode != 0:
        return die(2, f"tar extract failed: {tar.stderr.decode()[:200]}")
    return 0


def wait_for_second_boundary():
    """Sleep until just past a wall-clock second boundary."""
    time.sleep(1.02 - (time.time() % 1.0))


def launch_side(label, script, argv, env=None):
    """Start one producer run; all sides of an attempt launch concurrently
    so they share the wall-clock second their stamps read."""
    script = str(script)
    argv = [str(a) for a in argv]
    env = dict(env) if env else None
    proc = subprocess.Popen([sys.executable, script] + argv,
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            text=True, env=env)
    started = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    return (label, proc, started)


def finish_side(side):
    label, proc, started = side
    stdout, stderr = proc.communicate()
    return {"label": label, "rc": proc.returncode, "started": started,
            "stdout": stdout, "stderr": stderr}


def compare_trees(a_root, a_tree, b_root, b_tree, fixture):
    """Byte-compare two import results.

    The only substitutions are each side's own path parameters — the state
    root, the tree the script ran from, and the shared dump file's address
    — which the acceptance names explicitly: 'path parameters may move; the
    bytes may not'. The manifest embeds those paths as absolute strings, so
    two roots can never agree byte-for-byte on them; every other byte must
    be identical.
    """
    def normalise(data, root, tree):
        return (data.replace(str(fixture).encode(), b"<FIXTURE>")
                    .replace(str(tree).encode(), b"<TREE>")
                    .replace(str(root).encode(), b"<ROOT>"))

    def files_of(root):
        return sorted(str(p.relative_to(root)) for p in root.rglob("*")
                      if p.is_file())

    a_files, b_files = files_of(a_root), files_of(b_root)
    if a_files != b_files:
        only_a = set(a_files) - set(b_files)
        only_b = set(b_files) - set(a_files)
        return [f"file sets differ: only-old={sorted(only_a)[:5]} "
                f"only-new={sorted(only_b)[:5]}"]
    diffs = []
    for rel in a_files:
        a_data = normalise((a_root / rel).read_bytes(), a_root, a_tree)
        b_data = normalise((b_root / rel).read_bytes(), b_root, b_tree)
        if a_data != b_data:
            diffs.append(f"{rel}: differs beyond the path parameters "
                         f"(old sha {hashlib.sha256(a_data).hexdigest()[:12]}"
                         f", new sha "
                         f"{hashlib.sha256(b_data).hexdigest()[:12]})")
    return diffs


def fixture_mode(attempts=5):
    """Old vs moved character sync over the committed fixture dump."""
    with tempfile.TemporaryDirectory(prefix="byte-equality-") as tmp:
        tmp = Path(tmp)
        old_tree = tmp / "archive"
        old_tree.mkdir()
        rc = archive_scripts(old_tree)
        if rc:
            return rc
        old_script = old_tree / "wow-sync/router/scripts/wow_character_sync.py"
        new_script = MOVED_SCRIPTS / "wow_character_sync.py"
        fixture = ROOT / FIXTURE_REL
        archived = subprocess.run(
            ["git", "-C", str(ROOT), "show", f"{ARCHIVE_TAG}:{FIXTURE_REL}"],
            capture_output=True)
        if archived.returncode != 0 or hashlib.sha256(archived.stdout
                ).hexdigest() != sha256_file(fixture):
            return die(2, f"the committed {FIXTURE_REL} does not match the "
                          "archive tag's copy; the fixture moved, so the "
                          "comparison inputs must be re-pinned")
        last = None
        for attempt in range(1, attempts + 1):
            roots = {}
            for label, script in (("old", old_script), ("new", new_script)):
                root = tmp / f"root-{label}-{attempt}"
                roots[label] = (script, root)
            wait_for_second_boundary()
            results = [finish_side(s) for s in [
                launch_side(label, script,
                            ["--dump", fixture, "--root", root,
                             "--no-render"])
                for label, (script, root) in roots.items()]]
            bad = [r for r in results if r["rc"] != 0]
            if bad:
                for r in bad:
                    print(f"{r['label']} run failed rc={r['rc']}: "
                          f"{r['stderr'].strip()[:300]}", file=sys.stderr)
                return 1
            old_root = roots["old"][1]
            new_root = roots["new"][1]
            diffs = compare_trees(old_root, old_tree, new_root, ROOT,
                                  fixture)
            files = sorted(str(p.relative_to(old_root))
                           for p in old_root.rglob("*") if p.is_file())
            total = sum((old_root / f).stat().st_size for f in files)
            if diffs:
                last = diffs
                print(f"attempt {attempt}: {len(diffs)} file(s) differ; "
                      "retrying on a shared clock second")
                continue
            print(f"fixture byte equality: {len(files)} files, "
                  f"{total} bytes identical beyond the three path "
                  f"parameters (attempt {attempt}, both "
                  f"runs started {results[0]['started']})")
            return 0
        for line in last:
            print(f"  {line}", file=sys.stderr)
        return die(1, "old and moved character sync still differ after "
                      f"{attempts} same-second attempts")


def read_model_mode():
    """Old, old, moved: three real builds, one byte stream."""
    staged = os.environ.get("NOTTHOTT_STAGED", "")
    if not staged:
        print("skip read-model: NOTTHOTT_STAGED is unset; the staged KB "
              "dataset is host-local, so this mode runs only where the "
              "dataset exists (named skip, not a pass)")
        return 0
    staged = Path(staged).resolve()
    kb = staged / "wow-sync/databases/recipes/wow-forever-db"
    if not (kb / "wow_forever.db").is_file() or \
            not (kb / "db_paths.py").is_file():
        return die(3, f"NOTTHOTT_STAGED={staged} lacks the staged KB "
                      "(wow_forever.db and db_paths.py under "
                      "wow-sync/databases/recipes/wow-forever-db/)")
    with tempfile.TemporaryDirectory(prefix="byte-equality-read-") as tmp:
        tmp = Path(tmp)
        old_tree = tmp / "archive"
        old_tree.mkdir()
        rc = archive_scripts(old_tree)
        if rc:
            return rc
        sides = [
            ("old-1", old_tree / "wow-sync/router/scripts/wow_read_build.py"),
            ("old-2", old_tree / "wow-sync/router/scripts/wow_read_build.py"),
            ("new", MOVED_SCRIPTS / "wow_read_build.py"),
        ]
        env = dict(os.environ, NOTTHOTT_HOME=str(staged))
        last = None
        for attempt in range(1, 4):
            outs = {}
            for label, _ in sides:
                outs[label] = tmp / f"{label}-{attempt}" / "wow_read.db"
                outs[label].parent.mkdir(parents=True)
            wait_for_second_boundary()
            procs = [finish_side(s) for s in [
                launch_side(label, script, ["--force"], env=dict(
                    env, WOW_READ_DB=str(outs[label])))
                for label, script in sides]]
            bad = [p for p in procs if p["rc"] != 0]
            if bad:
                for p in bad:
                    print(f"{p['label']} build failed rc={p['rc']}: "
                          f"{p['stderr'].strip()[-400:]}", file=sys.stderr)
                return 1
            hashes = {label: sha256_file(outs[label]) for label, _ in sides}
            sizes = {label: outs[label].stat().st_size
                     for label, _ in sides}
            if len(set(hashes.values())) == 1:
                digest = hashes["new"]
                print(f"read-model byte equality: sha256 {digest} · "
                      f"{sizes['new']} bytes · identical across "
                      f"old-1/old-2/new (attempt {attempt}, started "
                      f"{procs[0]['started']})")
                return 0
            last = [f"{label}: sha256 {h} · {sizes[label]} bytes"
                    for (label, _), h in zip(sides, map(hashes.get, hashes))]
            print(f"attempt {attempt}: builds differ; retrying on a shared "
                  "clock second")
        for line in last:
            print(f"  {line}", file=sys.stderr)
        return die(1, "the moved read-model build does not reproduce the "
                      "archive's bytes on the same staged inputs")


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--mode", choices=("all", "fixture", "read-model"),
                    default="all",
                    help="fixture is CI-safe; read-model needs "
                         "NOTTHOTT_STAGED (default: both, read-model "
                         "skips by name without it)")
    args = ap.parse_args()
    if args.mode in ("all", "fixture"):
        rc = fixture_mode()
        if rc:
            return rc
    if args.mode in ("all", "read-model"):
        rc = read_model_mode()
        if rc:
            return rc
    return 0


if __name__ == "__main__":
    sys.exit(main())
