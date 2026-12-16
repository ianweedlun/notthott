#!/usr/bin/env python3
"""The client-art gate.

The client's icons are Blizzard's art: display-only, extracted per host,
never committed (the licence posture recorded in
data/importer/icons/README.md and the founding intent's "attribution is a
deliverable"). The rendered tree carries the bytes a page draws — that is
`site/dist/`, host-local by the same rule as the cache — but version
control never does.

Rules (each refused BY NAME; a rule that cannot fail is not a gate):

  client-art-tracked      no .blp is tracked, and no PNG under any
                          client-tables directory is tracked
  icon-cache-ignored      the icons cache path is gitignored
  icon-decoder-attributed the committed decoder's attribution trail is
                          complete: data/blp-decode/NOTICE names the
                          vendored crate, its upstream, its pinned
                          commit and its licence, and the icons README
                          carries the trail plus the art posture

Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME, exercised over a scratch git repo — never the live
index.

Usage:
  client_art_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO
ICONS = REPO / "data/importer/icons"

# The cache the exporter fills, under the gitignored wow-sync/ tree.
CACHE_REL = "wow-sync/databases/polestar/data/sources/client-tables/1.60.1.71427/icons/probe.png"


def git(repo: Path, *args: str) -> str:
    return subprocess.run(
        ["git", "-C", str(repo), *args],
        capture_output=True, text=True, check=True,
    ).stdout


class Refusal(Exception):
    def __init__(self, rule: str, detail: str):
        super().__init__(f"{rule}: {detail}")
        self.rule = rule
        self.detail = detail


def fail(rule: str, detail: str):
    gates_common.fail("CLIENT_ART_GATE", rule, detail, err=True)


def rule_art_tracked(repo: Path) -> str | None:
    tracked = git(repo, "ls-files").splitlines()
    blp = [f for f in tracked if f.endswith(".blp")]
    if blp:
        return f"tracked client art (.blp): {', '.join(blp[:5])}"
    tables_png = [f for f in tracked
                  if "client-tables" in Path(f).parts and f.endswith(".png")]
    if tables_png:
        return (f"tracked extracted icons under client-tables/: "
                f"{', '.join(tables_png[:5])}")
    node = [f for f in tracked if "node_modules" in Path(f).parts]
    if node:
        return f"tracked node_modules bytes: {', '.join(node[:5])}"
    return None


def rule_cache_ignored(repo: Path) -> str | None:
    proc = subprocess.run(
        ["git", "-C", str(repo), "check-ignore", "-q", CACHE_REL],
        capture_output=True,
    )
    if proc.returncode != 0:
        return f"{CACHE_REL} is not gitignored — the cache would commit"
    return None


def rule_decoder_attributed(repo: Path) -> str | None:
    # The vendored crate's pin lives in vendor/MANIFEST.json (the warcraft-rs
    # clone entry); this rule demands the decoder's own files carry the
    # same trail, so a re-pin that forgets the attribution is refused here.
    pin = "8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588"
    try:
        notice = (repo / "data/blp-decode/NOTICE").read_text()
    except OSError as exc:
        return f"data/blp-decode/NOTICE unreadable: {exc}"
    for needed in ("wowemulation-dev/warcraft-rs", "wow-blp", pin,
                  "MIT OR Apache-2.0", "vendor/MANIFEST.json"):
        if needed not in notice:
            return (f"data/blp-decode/NOTICE does not name {needed!r}; the "
                    f"decoder's attribution trail is incomplete")
    try:
        readme = (repo / "data/importer/icons/README.md").read_text()
    except OSError as exc:
        return f"data/importer/icons/README.md unreadable: {exc}"
    if "warcraft-rs" not in readme or "MIT OR Apache-2.0" not in readme:
        return ("the decoder README does not attribute warcraft-rs "
                "(MIT OR Apache-2.0)")
    if "Blizzard" not in readme or "never committed" not in readme:
        return ("the decoder README does not record Blizzard's art as "
                "display-only, never committed")
    return None


RULES = [
    ("client-art-tracked", rule_art_tracked),
    ("icon-cache-ignored", rule_cache_ignored),
    ("icon-decoder-attributed", rule_decoder_attributed),
]


def self_test() -> int:
    """Each planted defect dies by name, over a scratch git repo."""
    failures = []

    with tempfile.TemporaryDirectory() as tmp:
        repo = Path(tmp) / "repo"
        (repo / "wow-sync/databases/polestar/data/sources/client-tables/x/icons").mkdir(parents=True)
        (repo / "data/blp-decode").mkdir(parents=True)
        (repo / "data/importer/icons").mkdir(parents=True)
        (repo / "data/blp-decode/NOTICE").write_text(
            "Upstream: https://github.com/wowemulation-dev/warcraft-rs "
            "(crate wow-blp at file-formats/graphics/wow-blp, 0.7.0). "
            "Pinned commit 8b73333eae1d5ec568ea9d6d5c20e4c1edfc3588, recorded "
            "in vendor/MANIFEST.json. Licence: MIT OR Apache-2.0.\n")
        (repo / "data/importer/icons/README.md").write_text(
            "warcraft-rs / wow-blp 0.7.0, MIT OR Apache-2.0. "
            "Blizzard's art is display-only: extracted from the client, "
            "never committed, never redistributed.\n")
        (repo / ".gitignore").write_text("wow-sync/\nnode_modules/\n")
        for command in (
            ["init", "-q"],
            ["config", "user.email", "gate@example.invalid"],
            ["config", "user.name", "gate"],
        ):
            subprocess.run(["git", "-C", str(repo), *command], check=True,
                           capture_output=True)

        def run(repo_path: Path):
            for name, rule in RULES:
                detail = rule(repo_path)
                if detail is not None:
                    return f"{name}: {detail}"
            return None

        if run(repo) is not None:
            failures.append("the clean scratch repo was refused")
        print("clean scratch repo: green")

        # Plant 1: a tracked .blp.
        (repo / "icon.blp").write_bytes(b"BLP2fake")
        subprocess.run(["git", "-C", str(repo), "add", "icon.blp"], check=True,
                       capture_output=True)
        detail = run(repo)
        if detail is None or "client-art-tracked" not in detail:
            failures.append(f"planted tracked .blp: {detail}")
        else:
            print(f"planted tracked .blp: refused by name ({detail})")
        subprocess.run(["git", "-C", str(repo), "rm", "--cached", "-q", "icon.blp"],
                       check=True, capture_output=True)
        (repo / "icon.blp").unlink()

        # Plant 2: a tracked icon PNG under client-tables/.
        victim = repo / CACHE_REL
        victim.parent.mkdir(parents=True, exist_ok=True)
        victim.write_bytes(b"\x89PNG fake")
        subprocess.run(["git", "-C", str(repo), "add", "-f",
                        str(victim.relative_to(repo))], check=True,
                       capture_output=True)
        detail = run(repo)
        if detail is None or "client-art-tracked" not in detail:
            failures.append(f"planted tracked client-tables PNG: {detail}")
        else:
            print(f"planted tracked client-tables PNG: refused by name ({detail})")
        subprocess.run(["git", "-C", str(repo), "rm", "--cached", "-f", "-q",
                        str(victim.relative_to(repo))], check=True,
                       capture_output=True)
        victim.unlink()

        # Plant 3: a tree whose .gitignore stopped covering the cache.
        (repo / ".gitignore").write_text("node_modules/\n")
        detail = run(repo)
        if detail is None or "icon-cache-ignored" not in detail:
            failures.append(f"planted unignored cache: {detail}")
        else:
            print(f"planted unignored cache: refused by name ({detail})")
        (repo / ".gitignore").write_text("wow-sync/\nnode_modules/\n")

        # Plant 4: the decoder's attribution scrubbed.
        readme = repo / "data/importer/icons/README.md"
        keep = readme.read_text()
        readme.write_text("icons.\n")
        detail = run(repo)
        if detail is None or "icon-decoder-attributed" not in detail:
            failures.append(f"planted scrubbed attribution: {detail}")
        else:
            print(f"planted scrubbed attribution: refused by name ({detail})")
        readme.write_text(keep)

    for failure in failures:
        print(f"FAIL {failure}")
    if failures:
        return 1
    print("self-test: all 4 planted defects died by name; clean tree survived")
    return 0


def main() -> int:
    if "--self-test" in sys.argv:
        return self_test()
    for name, rule in RULES:
        detail = rule(REPO)
        if detail is not None:
            fail(name, detail)
    print("CLIENT_ART_GATE OK no client art is tracked, the cache is "
          "ignored, the decoder is attributed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
