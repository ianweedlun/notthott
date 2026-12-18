#!/usr/bin/env python3
"""The avatar-bake gate.

The avatar bake (archive_avatars.py -> avatar_look -> render_batch.js ->
render_bust.js) draws the cast's busts from M2 geometry and BLP textures. Both
reads used to be hand-rolled JavaScript (`m2parse.js`); now the geometry comes
from the Rust `m2-geometry` bin (the vendored warcraft-rs wow-m2 `MD20` path)
and the textures from the Rust `blp-decode` bin. This gate refuses a re-added
npm decoder by name and runs the renderer's and the geometry bin's self-tests.

Rules (each refused BY NAME; a rule that cannot fail is not a gate):

  avatar-npm-free         under wow-sync/ no FIRST-PARTY file requires or
                          launches the deleted npm path: no `@wowserhq/format`
                          token, `WOWSER_FORMAT`, `decode_blp.js`, or
                          avatar-renderer `node_modules` reference. The pinned
                          third-party checkouts under wow-sync/clones/ are
                          host-local, never ours, and their own docs mention
                          node_modules: walking them refused a clean tree by
                          name, so the rule skips that one subtree.
  avatar-renderer-green   `render_bust.js --self-test` (camera) and
                          `m2-geometry --self-test` (a synthetic M2/skin parsed
                          through the MD20 path) both exit 0 — the parser and
                          the renderer are exercised

Every rule has a planted defect in --self-test mode that must turn the gate
red BY NAME.

Usage:
  avatar_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import os
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

# A match in any source file under wow-sync/ means the bake still names the
# npm decoder that was deleted (or a node_modules tree the renderer no longer
# uses).
BANNED = ("@wowserhq/format", "@wowserhq", "WOWSER_FORMAT", "decode_blp.js",
          "node_modules")


def _m2_geometry() -> str:
    return os.environ.get("NOTTHOTT_M2_GEOMETRY", "m2-geometry")


def rule_npm_free(root: Path) -> str | None:
    wow_sync = root / "wow-sync"
    if not wow_sync.is_dir():
        return None
    offenders = []
    for path in sorted(wow_sync.rglob("*")):
        if not path.is_file():
            continue
        # The pinned third-party checkouts (wow-sync/clones/) are host-local
        # and not ours: their own docs name node_modules, and a clean tree was
        # being refused by name for their prose. Only first-party files count.
        if path.relative_to(wow_sync).parts[0] == "clones":
            continue
        if path.suffix not in (".js", ".py", ".md"):
            continue
        try:
            text = path.read_text(encoding="utf-8", errors="replace")
        except OSError:
            continue
        for token in BANNED:
            if token in text:
                offenders.append(f"{path.relative_to(root)} ({token})")
                break
    if offenders:
        return f"npm path named under wow-sync/: {', '.join(offenders[:6])}"
    return None


def _run(cmd: list[str]) -> tuple[int, str]:
    proc = subprocess.run(cmd, capture_output=True, text=True)
    return proc.returncode, (proc.stdout + proc.stderr)


def rule_renderer_green(root: Path) -> str | None:
    av = root / "wow-sync/router/scripts/avatars"
    rc, out = _run(["node", str(av / "render_bust.js"), "--self-test"])
    if rc != 0:
        return f"render_bust.js --self-test failed (exit {rc}): {out.strip()[-400:]}"
    rc, out = _run([_m2_geometry(), "--self-test"])
    if rc != 0:
        return f"m2-geometry --self-test failed (exit {rc}): {out.strip()[-400:]}"
    return None


RULES = [
    ("avatar-npm-free", rule_npm_free),
    ("avatar-renderer-green", rule_renderer_green),
]


def self_test() -> int:
    failures = []
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp) / "repo"
        av = root / "wow-sync/router/scripts/avatars"
        av.mkdir(parents=True)
        fake_bin = Path(tmp) / "m2-geometry"
        fake_bin.write_text("#!/bin/sh\necho 'PASS self-test: synthetic hold'\n")
        fake_bin.chmod(0o755)
        os.environ["NOTTHOTT_M2_GEOMETRY"] = str(fake_bin)

        pass_render = ("console.log('PASS self-test: the camera ignores what "
                       "grows above the head (7 checks)');\n")

        # A clean tree passes both rules.
        (av / "render_bust.js").write_text(pass_render)
        if rule_npm_free(root) is not None:
            failures.append("clean tree refused by avatar-npm-free")
        if rule_renderer_green(root) is not None:
            failures.append("clean tree refused by avatar-renderer-green")
        print("clean tree: green")

        # Plant 1: a wow-sync JS file that requires the deleted npm path again.
        (av / "render_bust.js").write_text(
            "const { Blp } = require('@wowserhq/format'); // deleted decoder\n")
        detail = rule_npm_free(root)
        if detail is None or "@wowserhq/format" not in detail:
            failures.append(f"re-require of the deleted decoder was not refused: {detail}")
        else:
            print("avatar-npm-free: planted re-require refused by name")

        # Plant 1b: the same token inside a pinned third-party clone. The rule
        # guards OUR bake; a host-local vendored checkout's prose is not a
        # re-added decoder, and refusing it made a clean tree red by name.
        (av / "render_bust.js").write_text(pass_render)
        clone = root / "wow-sync/clones/polestar/docs"
        clone.mkdir(parents=True, exist_ok=True)
        (clone / "PACK_FORMAT.md").write_text("node_modules lives here\n")
        detail = rule_npm_free(root)
        if detail is not None:
            failures.append(f"a pinned clone's prose refused a clean tree: {detail}")
        else:
            print("avatar-npm-free: a pinned clone's node_modules mention is not our bake")

        # Plant 2: the renderer's self-test going red.
        (av / "render_bust.js").write_text("process.exit(1);\n")
        detail = rule_renderer_green(root)
        if detail is None or "render_bust.js --self-test" not in detail:
            failures.append(f"renderer self-test failure was not caught: {detail}")
        else:
            print("avatar-renderer-green: planted renderer failure refused by name")

        # Plant 3: the geometry bin's self-test going red (the parser half).
        (av / "render_bust.js").write_text(pass_render)
        fake_bin.write_text("#!/bin/sh\nexit 1\n")
        detail = rule_renderer_green(root)
        if detail is None or "m2-geometry --self-test" not in detail:
            failures.append(f"geometry self-test failure was not caught: {detail}")
        else:
            print("avatar-renderer-green: planted geometry failure refused by name")

    for f in failures:
        print(f"FAIL {f}")
    if failures:
        return 1
    print("self-test: all planted defects died by name; clean tree survived")
    return 0


def main() -> int:
    if "--self-test" in sys.argv:
        return self_test()
    for name, rule in RULES:
        detail = rule(REPO)
        if detail is not None:
            gates_common.fail("AVATAR_GATE", name, detail, err=True)
    print("AVATAR_GATE OK the bake is npm-free and its renderer + geometry self-tests hold")
    return 0


if __name__ == "__main__":
    sys.exit(main())
