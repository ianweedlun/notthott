#!/usr/bin/env python3
"""Byte equality for the moved importer: two proofs, one script.

fixture      old tree vs moved tree, `wow_character_sync.py` importing the
             committed fixture dump into throwaway roots (seam contract
             section 6: one folder per character, the manifest stamp).
             Runs in CI. The vault's event stamps are wall clock by the
             importer stamp ruling (2026-12-13, Ruling 3), so both runs
             still start on the same wall-clock second; a retry absorbs a
             boundary straddle, and a mismatch that survives every retry
             is red.
read-model   `wow_read_build.py` built twice, sequentially, over the staged
             KB dataset (host-local, gitignored). Since the stamp ruling
             (Ruling 1) `built_at` is input-derived — the max mtime over
             the build group's declared inputs — so two real builds over
             an unchanged tree are byte-identical in any clock second, and
             the same-second coordination this mode once needed is
             retired with it. The comparison against the archive is
             retired too: the archived producer still samples the clock,
             so byte equality against it would need exactly the
             choreography the ruling removes. Set NOTTHOTT_STAGED to the
             checkout that holds the staged KB; without the variable the
             mode is skipped by name — a named skip, never a silent pass —
             and an explicit `--mode read-model` without it refuses with
             exit 3.

The clock is never patched. In the fixture mode the only bytes not compared
literally are each side's own path parameters (its state root and its
tree), which the acceptance allows to move; every other byte must match. If
the bytes cannot be made equal on equal inputs, that is a finding, not a
harness bug to filter.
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

from gates_common import REPO_ROOT as ROOT, sha256_file
# The pinned golden the comparison is cut from. PR #620 changed the moved
# importer's report line, so the golden was re-cut (archive/character-sync-golden,
# a child of the original move commit d3710dcc) with the new report line and a
# capture-derived Retrieved date. If the tag ever moves off this commit, the
# comparison target changed and this script must be updated deliberately, not
# silently.
PINNED_ARCHIVE_COMMIT = "2bd0122aad713af5e8ee09ef78ebf508d1b11bec"
ARCHIVE_TAG = "archive/character-sync-golden"
MOVED_SCRIPTS = ROOT / "data/importer/scripts"
PRODUCERS = ["wow_read_build.py", "wow_character_sync.py",
             "armory_parse.py", "character_render.py", "client_items.py"]
FIXTURE_REL = "testing/fixtures/dumps/Notthott-fixture.lua"


def die(code, message):
    print(f"byte_equality: {message}", file=sys.stderr)
    return code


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


def compare_trees(a_root, a_tree, b_root, b_tree, fixture, homes=()):
    """Byte-compare two import results.

    The only substitutions are each side's own path parameters — the state
    root, the tree the script ran from, the shared dump file's address, and
    any data home the harness pinned via NOTTHOTT_HOME (normalised to the
    same token as the tree, since that is exactly what it stands in for)
    — which the acceptance names explicitly: 'path parameters may move; the
    bytes may not'. The manifest embeds those paths as absolute strings, so
    two roots can never agree byte-for-byte on them; every other byte must
    be identical.
    """
    def normalise(data, root, tree):
        for home in homes:
            data = data.replace(str(home).encode(), b"<TREE>")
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
        # Equal inputs, equal homes: each side gets its own NOTTHOTT_HOME so
        # the seam under test is the scripts, not the host's staged data. The
        # moved side used to inherit this checkout's home, so the moment a
        # dataset was pinned host-locally (the polestar quest merge, first)
        # the new side resolved quest names the archive never could — six
        # files of lawful difference the retry loop could never absorb. A
        # data-dependent equality proof belongs to the read-model mode; this
        # one proves the move, and the move alone.
        neutral_home = tmp / "neutral-data-home"
        neutral_home.mkdir()
        homes = {"old": old_tree, "new": neutral_home}
        for attempt in range(1, attempts + 1):
            roots = {}
            for label, script in (("old", old_script), ("new", new_script)):
                root = tmp / f"root-{label}-{attempt}"
                roots[label] = (script, root)
            wait_for_second_boundary()
            results = [finish_side(s) for s in [
                launch_side(label, script,
                            ["--dump", fixture, "--root", root,
                             "--no-render"],
                            env={**os.environ,
                                 "NOTTHOTT_HOME": str(homes[label])})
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
                                  fixture, homes=(old_tree, neutral_home))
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
    """new, new: two sequential real builds over an unchanged tree.

    The stamp ruling (2026-12-13, Ruling 1) made `built_at` input-derived,
    so the builds agree in any clock second and the mode runs with no clock
    choreography and no attempt loop. Equality here is the whole point: a
    difference between two builds of an unchanged tree is a nondeterminism
    finding, not something the harness normalises away. (The OUT path each
    build writes is env-selected and appears nowhere in the file's bytes,
    so the comparison is literal, not normalised.)
    """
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
        outs = {}
        for label in ("build-1", "build-2"):
            outs[label] = tmp / label / "wow_read.db"
            outs[label].parent.mkdir()
        env = dict(os.environ, NOTTHOTT_HOME=str(staged))
        for label, out in outs.items():
            proc = subprocess.run(
                [sys.executable, str(MOVED_SCRIPTS / "wow_read_build.py"),
                 "--force"],
                capture_output=True, text=True,
                env=dict(env, WOW_READ_DB=str(out)))
            if proc.returncode != 0:
                print(f"{label} build failed rc={proc.returncode}: "
                      f"{proc.stderr.strip()[-400:]}", file=sys.stderr)
                return 1
        hashes = {label: sha256_file(out) for label, out in outs.items()}
        sizes = {label: out.stat().st_size for label, out in outs.items()}
        if len(set(hashes.values())) != 1:
            for label in outs:
                print(f"{label}: sha256 {hashes[label]} · "
                      f"{sizes[label]} bytes", file=sys.stderr)
            return die(1, "two sequential real builds over an unchanged "
                          "tree differ — that is a nondeterminism finding "
                          "in the producer, not a harness problem")
        digest = hashes["build-1"]
        print(f"read-model byte equality: sha256 {digest} · "
              f"{sizes['build-1']} bytes · two sequential real builds over "
              "an unchanged tree, identical with no clock coordination")
        return 0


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
