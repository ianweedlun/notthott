#!/usr/bin/env python3
"""The asset-render gate: the model renders a detail page can drop in.

One feature, two halves, and each half is exercised here rather than assumed
(`site/render/src/renders.rs` reads, `wow-sync/router/scripts/asset_renders.py`
writes, and `render_bust.js` draws):

  * the write half resolves an entity's model from the client's own tables and
    refuses by name at every step it cannot answer (no display, no
    ModelResourcesID, no texture row, no SFID chunk) — its `--self-test` runs
    both chains and every refusal over fixture tables, so the rules cannot rot
    silently;
  * the draw half frames a whole object (`wholeFrame`) and names the texture
    slots an object render sampled with nothing bound, so a bake refuses to
    ship a silhouette instead of shipping one;
  * the read half — the component `renders::figure(kind, id, name)` a page
    embeds — chooses between the render and the named absence, and its own
    `cargo test` proves both states, the kind-keyed lookup, the empty-file and
    path-shaped-id refusals. That run is the point of this rule: without it the
    Rust component ships unverified, because `cargo build` in CI never runs a
    test.

Rules (each refused BY NAME; a rule that cannot fail is not a gate):

  asset-renderer-green    `render_bust.js --self-test` (the whole-mesh camera
                          and its refusals) and `asset_renders.py --self-test`
                          (both resolution chains, every refusal) both exit 0
  asset-reader-green      `cargo test renders::` in site/render exits 0, names
                          the renders:: tests, and reports a non-empty run —
                          a zero-test pass is a silent hole, not a green
  asset-renders-untracked no generated render is tracked (the cache under
                          wow-sync/databases/asset-renders/ and the served copy
                          under site/dist/), and both paths are gitignored, so
                          no Blizzard-derived pixels enter version control
  asset-bake-integrity    `asset_renders.py --self-test` reports its
                          blank-refusal (D2) and receipt (D5) checks; a green
                          self-test that stopped exercising them is refused

Every rule has a planted defect in --self-test mode that must turn the gate red
BY NAME; the plants run over a scratch git repo, never the live index.

Usage:
  asset_render_gate.py [--self-test]

Env: NOTTHOTT_CARGO overrides the cargo binary (the reader rule's plant).
Exits 0 green; non-zero names the first failing rule on stderr.
"""

import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

RENDERER_REL = "wow-sync/router/scripts/avatars/render_bust.js"
BAKE_REL = "wow-sync/router/scripts/asset_renders.py"
CRATE_REL = "site/render"
# The generated pixels, in both places a bake leaves them.
CACHE_REL = "wow-sync/databases/asset-renders/probe.png"
SERVED_REL = "site/dist/renders/probe.png"


def _cargo() -> str:
    return os.environ.get("NOTTHOTT_CARGO", "cargo")


def _run(cmd: list[str], cwd: Path | None = None) -> tuple[int, str]:
    proc = subprocess.run(cmd, capture_output=True, text=True, cwd=cwd)
    return proc.returncode, (proc.stdout + proc.stderr)


def rule_renderer_green(root: Path) -> str | None:
    renderer = root / RENDERER_REL
    if renderer.is_file():
        rc, out = _run(["node", str(renderer), "--self-test"])
        if rc != 0:
            return f"render_bust.js --self-test failed (exit {rc}): {out.strip()[-400:]}"
    bake = root / BAKE_REL
    if bake.is_file():
        rc, out = _run([sys.executable, str(bake), "--self-test"])
        if rc != 0:
            return f"asset_renders.py --self-test failed (exit {rc}): {out.strip()[-400:]}"
    return None


def rule_reader_green(root: Path) -> str | None:
    crate = root / CRATE_REL
    if not (crate / "src/renders.rs").is_file():
        return None
    rc, out = _run([_cargo(), "test", "--locked", "renders::"], cwd=crate)
    if rc != 0:
        return f"cargo test renders:: failed (exit {rc}): {out.strip()[-400:]}"
    if "renders::tests::" not in out:
        return "cargo test named no renders:: test — the read-side component is unverified"
    if re.search(r"test result: ok\. 0 passed", out):
        return "the renders:: run was empty (0 passed) — a zero-test pass is not a green"
    if "0 failed" not in out:
        return f"the renders:: run did not report 0 failed: {out.strip()[-200:]}"
    return None


def rule_renders_untracked(root: Path) -> str | None:
    proc = subprocess.run(["git", "-C", str(root), "ls-files"],
                          capture_output=True, text=True)
    if proc.returncode != 0:
        return None
    tracked = [f for f in proc.stdout.splitlines()
               if f.startswith("wow-sync/databases/asset-renders/")
               or f.startswith("site/dist/")]
    if tracked:
        return (f"tracked generated render bytes: {', '.join(tracked[:5])} — "
                f"renders are display-only and never committed")
    for rel in (CACHE_REL, SERVED_REL):
        proc = subprocess.run(["git", "-C", str(root), "check-ignore", "-q", rel],
                              capture_output=True)
        if proc.returncode != 0:
            return f"{rel} is not gitignored — a bake would commit"
    return None


# The bake's own --self-test must prove the D2 blank-refusal and D5 receipt
# checks still run. A green self-test that stopped exercising them is a silent
# hole, the same way a zero-test cargo run is.
BAKE_MARKERS = ("blank-refusal", "receipt")


def rule_bake_integrity(root: Path) -> str | None:
    bake = root / BAKE_REL
    if not bake.is_file():
        return None
    rc, out = _run([sys.executable, str(bake), "--self-test"])
    if rc != 0:
        return f"asset_renders.py --self-test failed (exit {rc}): {out.strip()[-400:]}"
    for marker in BAKE_MARKERS:
        if marker not in out:
            return (f"asset_renders.py --self-test never exercised the "
                    f"{marker!r} check — a green bake whose integrity checks rotted")
    return None


RULES = [
    ("asset-renderer-green", rule_renderer_green),
    ("asset-reader-green", rule_reader_green),
    ("asset-renders-untracked", rule_renders_untracked),
    ("asset-bake-integrity", rule_bake_integrity),
]


def self_test() -> int:
    failures: list[str] = []

    def check(ok: bool, what: str) -> None:
        if not ok:
            failures.append(what)

    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp) / "repo"
        av = root / "wow-sync/router/scripts/avatars"
        scripts = root / "wow-sync/router/scripts"
        crate = root / CRATE_REL
        for path in (av, scripts, crate / "src",
                     root / "wow-sync/databases", root / "site/dist/renders"):
            path.mkdir(parents=True, exist_ok=True)
        (root / ".gitignore").write_text(
            "wow-sync/\nsite/dist/\nnode_modules/\n")
        subprocess.run(["git", "init", "-q", str(root)], check=True,
                       capture_output=True)
        for command in (["config", "user.email", "gate@example.invalid"],
                        ["config", "user.name", "gate"]):
            subprocess.run(["git", "-C", str(root), *command], check=True,
                           capture_output=True)

        renderer = root / RENDERER_REL
        bake = root / BAKE_REL
        reader = crate / "src/renders.rs"

        # A clean tree passes all four rules. `cargo` is stubbed so the plant
        # below can make the reader rule fail on demand, exactly as the avatar
        # gate stubs m2-geometry.
        PASS_BAKE = "print('self-test: blank-refusal receipt hold')\n"
        renderer.write_text("console.log('PASS self-test: hold');\n")
        bake.write_text(PASS_BAKE)
        reader.write_text("//! holds\n")
        passing_cargo = Path(tmp) / "cargo-ok"
        passing_cargo.write_text(
            "#!/bin/sh\n"
            "echo 'test renders::tests::warm_cache_draws_the_render ... ok'\n"
            "echo 'test result: ok. 7 passed; 0 failed; 0 ignored'\n")
        passing_cargo.chmod(0o755)
        os.environ["NOTTHOTT_CARGO"] = str(passing_cargo)

        if (detail := rule_renderer_green(root)) is not None:
            failures.append(f"clean tree refused by asset-renderer-green: {detail}")
        if (detail := rule_reader_green(root)) is not None:
            failures.append(f"clean tree refused by asset-reader-green: {detail}")
        if (detail := rule_renders_untracked(root)) is not None:
            failures.append(f"clean tree refused by asset-renders-untracked: {detail}")
        if (detail := rule_bake_integrity(root)) is not None:
            failures.append(f"clean tree refused by asset-bake-integrity: {detail}")
        if not failures:
            print("clean tree: green")

        # Plant 1: the renderer's self-test goes red (the whole-mesh camera).
        renderer.write_text("process.exit(1);\n")
        detail = rule_renderer_green(root)
        check(detail is not None and "render_bust.js --self-test" in detail,
              f"planted renderer failure was not refused by name: {detail}")
        renderer.write_text("console.log('PASS self-test: hold');\n")

        # Plant 2: the bake's chain self-test goes red (a refusal that stopped
        # dying by name).
        bake.write_text("import sys\nsys.exit(1)\n")
        detail = rule_renderer_green(root)
        check(detail is not None and "asset_renders.py --self-test" in detail,
              f"planted bake failure was not refused by name: {detail}")
        bake.write_text(PASS_BAKE)

        # Plant 3: the reader's tests go red.
        failing_cargo = Path(tmp) / "cargo-red"
        failing_cargo.write_text(
            "#!/bin/sh\n"
            "echo 'test renders::tests::an_empty_png_is_not_a_render ... FAILED'\n"
            "echo 'test result: FAILED. 6 passed; 1 failed'\n"
            "exit 1\n")
        failing_cargo.chmod(0o755)
        os.environ["NOTTHOTT_CARGO"] = str(failing_cargo)
        detail = rule_reader_green(root)
        check(detail is not None and "cargo test renders::" in detail,
              f"planted reader failure was not refused by name: {detail}")

        # Plant 4: a green-looking run that ran nothing — the silent hole the
        # rule exists for.
        empty_cargo = Path(tmp) / "cargo-empty"
        empty_cargo.write_text(
            "#!/bin/sh\necho 'test result: ok. 0 passed; 0 failed'\n")
        empty_cargo.chmod(0o755)
        os.environ["NOTTHOTT_CARGO"] = str(empty_cargo)
        detail = rule_reader_green(root)
        check(detail is not None and "unverified" in detail,
              f"a zero-test run was not refused by name: {detail}")
        os.environ["NOTTHOTT_CARGO"] = str(passing_cargo)

        # Plant 5: a render committed to the tree (the licence line).
        victim = root / "site/dist/renders/25.png"
        victim.parent.mkdir(parents=True, exist_ok=True)
        victim.write_bytes(b"\x89PNG fake")
        subprocess.run(["git", "-C", str(root), "add", "-f",
                        "site/dist/renders/25.png"], check=True,
                       capture_output=True)
        detail = rule_renders_untracked(root)
        check(detail is not None and "tracked generated render bytes" in detail,
              f"a tracked render was not refused by name: {detail}")
        subprocess.run(["git", "-C", str(root), "rm", "--cached", "-f", "-q",
                        "site/dist/renders/25.png"], check=True,
                       capture_output=True)
        victim.unlink()
        detail = rule_renders_untracked(root)
        check(detail is None, f"the untracked tree was refused: {detail}")

        # Plant 6: the tree stops ignoring the served copy.
        (root / ".gitignore").write_text("wow-sync/\nnode_modules/\n")
        detail = rule_renders_untracked(root)
        check(detail is not None and "not gitignored" in detail,
              f"an unignored served copy was not refused by name: {detail}")

        # Plant 7 (D2): the bake's self-test stops exercising the blank-PNG
        # refusal — a green bake whose coverage check rotted.
        bake.write_text("print('self-test: receipt hold')\n")
        detail = rule_bake_integrity(root)
        check(detail is not None and "blank-refusal" in detail,
              f"a missing blank-refusal check was not refused by name: {detail}")

        # Plant 8 (D5): the self-test stops proving rendered entries carry a
        # non-empty receipt.
        bake.write_text("print('self-test: blank-refusal hold')\n")
        detail = rule_bake_integrity(root)
        check(detail is not None and "receipt" in detail,
              f"a missing receipt check was not refused by name: {detail}")
        bake.write_text(PASS_BAKE)

    for failure in failures:
        print(f"FAIL {failure}")
    if failures:
        return 1
    print("self-test: all 8 planted defects died by name; clean tree survived")
    return 0


def main() -> int:
    if "--self-test" in sys.argv:
        return self_test()
    for name, rule in RULES:
        detail = rule(REPO)
        if detail is not None:
            gates_common.fail("ASSET_RENDER_GATE", name, detail, err=True)
    print("ASSET_RENDER_GATE OK the bake draws a whole model, refuses every "
          "gap by name, and the page-side reader picks render-or-absence")
    return 0


if __name__ == "__main__":
    sys.exit(main())
