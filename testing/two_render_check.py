#!/usr/bin/env python3
"""two_render_check — the committed two-render determinism check (t_d7b36279).

Renders the same fixture read model twice and requires byte-identical
output (`diff -rq` clean). `--self-test` plants a real nondeterminism — a
copy of the model with a different built_at — and requires the diff to
catch it, so a check that cannot fail is not a gate.

The fixture corpus is the same tree the page and design gates build in CI;
the full live corpus is rendered by the deploy lane, not here (569 MB).

Determinism: no clock, no random, no set iteration in anything rendered
or compared. The only wall-clock use is subprocess I/O, never output.
"""

import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO
PROFESSIONS = REPO / "testing/fixtures/professions/SkillLine-fixture.csv"


def fail(rule, detail):
    gates_common.fail("TWO_RENDER", rule, detail)


def build_model(root):
    """Build the fixture KB + read model under root; return the root."""
    root.mkdir(parents=True, exist_ok=True)
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(root)],
        ["python3", "testing/read_model_fixture.py", "--out", str(root)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            fail("fixture-build", f"{' '.join(cmd)}: {proc.stderr.strip()[-800:]}")
    return root


def model_path(root):
    return root / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"


def render(model, out):
    out.mkdir(parents=True, exist_ok=True)
    proc = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "--",
         "--read-model", str(model), "--out", str(out),
         "--professions-map", str(PROFESSIONS)],
        cwd=REPO / "site/render", capture_output=True, text=True)
    if proc.returncode != 0:
        fail("render", proc.stderr.strip()[-2000:])


def diff(a, b):
    proc = subprocess.run(["diff", "-rq", str(a), str(b)],
                          capture_output=True, text=True)
    return proc.returncode == 0, proc.stdout.strip()


def perturb_built_at(model, stamp):
    con = sqlite3.connect(model)
    try:
        con.execute(
            "update read_model_meta set value=? where key='built_at'", (stamp,))
        con.commit()
    finally:
        con.close()


def main():
    do_self_test = "--self-test" in sys.argv
    with tempfile.TemporaryDirectory(prefix="two-render-") as tmp:
        tmp = Path(tmp)
        model_root = build_model(tmp / "kb")
        model = model_path(model_root)

        a = tmp / "a"
        b = tmp / "b"
        render(model, a)
        render(model, b)
        clean, out = diff(a, b)
        if not clean:
            fail("two-render", f"one model rendered twice differs:\n{out[:2000]}")
        print("  two renders of one model: byte-identical")

        if do_self_test:
            # Plant: a copy of the model with a different built_at must
            # produce a diff, proving the check cannot pass blindly.
            planted_root = tmp / "kb2"
            shutil.copytree(model_root, planted_root)
            perturb_built_at(model_path(planted_root), "2030-01-01T00:00:00Z")
            c = tmp / "c"
            d = tmp / "d"
            render(model, c)
            render(model_path(planted_root), d)
            caught, out2 = diff(c, d)
            if caught:
                fail("self-test",
                     "planted built_at change was not detected by the diff")
            print("  planted built_at change: caught by the diff")

    print("TWO_RENDER OK")


if __name__ == "__main__":
    main()