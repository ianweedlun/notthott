#!/usr/bin/env python3
"""The no-model gate (card 4 of the ask-engine lane, t_4a8213a7).

The founding hard line: no model in the loop. This gate enforces it over
every Python file the tree ships — tracked or staged-for-commit (`git
ls-files --cached --others --exclude-standard '*.py'`):

- model-import           : an import rooted at a known model/LLM SDK
- non-allowlisted-import : an import whose root is not on the tree's
                           allowlist (the stdlib roots the tree uses, the
                           vendored hassil deps, first-party modules) —
                           any SDK the tree never shipped dies here
- random-import          : the determinism hard line lives beside the model
                           rule — nothing in the tree imports random
- model-url              : a literal model-API endpoint in any scanned file

`--self-test` plants each defect class and requires refusal BY NAME,
plants a clean control file that must NOT trip the gate, and leaves no
residue.

The allowlist is root-based: a marker comment in the file or a hardcoded
per-file exception does not grant it, and the self-test plants both so a
hardcoded or marker-based allowlist fails by name.

No clock, no random, no set iteration in anything rendered or verified.
"""

import ast
import re
import subprocess
import sys
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

# Known model/LLM SDK import roots. Anything on this list dies by name even
# if the allowlist ever grew to include it by mistake.
MODEL_ROOTS = (
    "openai", "anthropic", "cohere", "litellm", "langchain",
    "transformers", "torch", "mistralai", "groq", "huggingface",
    "replicate", "together",
)

# The import allowlist: the stdlib roots the tree actually uses, the
# vendored hassil dependencies, and first-party modules. An import root
# outside this set is a refusal — the tree never grew a dependency without
# a card, so a new root in a diff is exactly what this rule exists to catch.
ALLOWED_ROOTS = frozenset((
    "__future__", "abc", "argparse", "ast", "base64", "binascii", "bisect",
    "codecs",
    "collections", "concurrent", "contextlib", "copy", "copyreg", "csv",
    "dataclasses",
    "datetime", "decimal", "email", "enum", "fractions",
    # stdlib for the lane's untracked-path allowlist glob (t_ab95f30c)
    "fnmatch",
    "functools",
    "hashlib", "html", "http",
    "importlib", "io", "itertools", "json", "logging", "math", "os",
    "pathlib", "re", "shutil", "socket", "sqlite3", "stat", "struct",
    "subprocess", "sys", "tempfile", "time", "types", "typing",
    "unicodedata",
    "unicode_rbnf",
    "urllib", "xml", "zlib", "zoneinfo",
    # real CASC dependency for 4-mode BLTE (not a model); added by t_ba433b23
    "lz4",
    # stdlib the tree grew into: the avatars lane's bounded forge workers
    # (locks + semaphore) and the looks self-test runner
    "threading", "unittest",
    # stdlib the tree grew into: page_gate's fork-pool parallelization
    # (PR #687, owner improvement 2026-12-18) — the per-page gate loops run
    # on a multiprocessing fork pool; stdlib, no new dependency, and the
    # pool's outputs fold deterministically (fail-on-lowest-id preserved)
    "multiprocessing",
    # vendored hassil dependencies
    "hassil", "yaml",
    # browser automation for the design gate (test-only, not a model);
    # added by t_d7b36279's residual PR, whose scope includes design_gate
    "playwright",
    # host-only about-portrait build tool (content/assets/build_portrait.py):
    # needs Pillow to re-export the bust; build tooling, not shipped to the
    # site, so the gate allows the import rather than the tool being hidden
    "PIL",
    # first-party modules
    "armory_parse", "avatar_armour", "avatar_look", "character_render",
    "client_items", "db_paths", "gates_common", "item_page_gate", "looks",
    "page_gate",
    "max_durability_fit", "max_durability_wago_gate",
    "memory", "real_model_gate",
    # the asset resolver the r_npcs join imports (npc_join.py, PR #703 /
    # t_606723c5): first-party and already in the tree since #677, but
    # nothing imported it until the join landed, so the gate never saw it.
    # The module and the join path are shipped; only its data/forge inputs
    # are host-local, so this is a new use of a shipped module, not a new
    # dependency.
    "asset_renders",
    # the WDB parser, imported by its gate for the record constants the
    # encoders must mirror; added by t_79ba32fe
    "wdb_parse",
    # patch-layer applier/parsers (t_2d3af735, PR #706); first-party, no model
    "patch_layer",
    # cdn_assembler ships with its applier: patch_layer and
    # test_patch_layer land in the same PR (t_2d3af735, PR #706) and
    # test_patch_layer imports the sibling module directly — the applier's
    # unit test, not a new dependency; added by t_3c1e3efd
    "cdn_assembler",
    # the vendored docs-governance audit's sibling modules (affaan-m/ecc,
    # MIT) — audit-docs.py imports them from the same directory; the CI docs
    # gate and the vendored skill ship them side by side. Added by
    # t_d3498417 (PR #613 unblock).
    "markdown_links", "module_audit",
))

MODEL_URL_RE = re.compile(
    r"api[.]openai[.]com|api[.]anthropic[.]com|api[.]cohere[.]com"
    r"|generativelanguage[.]googleapis[.]com|api[.]groq[.]com"
    r"|openrouter[.]ai|api[.]together[.](?:ai|xyz)|api[.]mistral[.]ai"
    r"|api[.]deepseek[.]com|dashscope[.]aliyuncs[.]com"
)


def fail(rule, detail):
    gates_common.fail("NO_MODEL_GATE", rule, detail)


def py_files():
    proc = subprocess.run(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard",
         "--", "*.py"],
        cwd=REPO, capture_output=True, text=True)
    if proc.returncode != 0:
        fail("tree", f"git ls-files failed: {proc.stderr.strip()}")
    files = sorted(
        line for line in proc.stdout.splitlines() if line.strip())
    if not files:
        fail("tree", "git ls-files found no Python files")
    return files


def scan(rel, text):
    """One file: import roots by AST, model URLs by literal scan."""
    rel_path = REPO / rel
    try:
        tree = ast.parse(text, filename=str(rel_path))
    except SyntaxError as exc:
        fail("parses", f"{rel}: {exc}")

    def note(root, lineno):
        if root in MODEL_ROOTS:
            fail("model-import (" + root + ")",
                 f"{rel}:{lineno} imports {root!r}")
        if root == "random":
            fail("random-import", f"{rel}:{lineno} imports random")
        if root not in ALLOWED_ROOTS:
            fail("non-allowlisted-import (" + root + ")",
                 f"{rel}:{lineno} imports {root!r} — the tree never "
                 f"shipped this dependency; extend the allowlist by card "
                 f"only")

    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                note(alias.name.split(".")[0], node.lineno)
        elif isinstance(node, ast.ImportFrom):
            if node.level != 0 or not node.module:
                continue  # relative imports are first-party by construction
            note(node.module.split(".")[0], node.lineno)

    for match in sorted(MODEL_URL_RE.finditer(text), key=lambda m: m.start()):
        fail("model-url", f"{rel}: literal model endpoint {match.group(0)!r}")


def run_gate():
    for rel in py_files():
        text = (REPO / rel).read_text(encoding="utf-8")
        scan(rel, text)


def self_test():
    """Plant clean controls first (they must pass), then plant each defect
    class and require refusal by name; leave no residue."""
    # Controls: allowlisted imports must NOT trip the gate. Each positive is
    # the real dependency a card shipped — a second importer, from a file
    # that is not the one the entry was added for — must pass clean. A
    # hardcoded per-file exception (or a marker in the original importer)
    # cannot satisfy this; it refuses by name. Checked first so a missing
    # allowlist entry fails on the positive case, not on an unrelated plant.
    controls = (
        ("testing/_nm_plant_clean_cdn.py",
         "import cdn_assembler\nimport patch_layer\n",
         "cdn_assembler/patch_layer positive control"),
        ("testing/_nm_plant_asset_renders.py",
         "import asset_renders\n",
         "asset_renders positive control"),
        ("testing/_nm_plant_clean.py",
         "import json\nimport sqlite3\nfrom pathlib import Path\n",
         "stdlib control"),
    )
    for rel, body, label in controls:
        path = REPO / rel
        path.write_text(body, encoding="utf-8")
        try:
            proc = subprocess.run(
                [sys.executable, str(Path(__file__).resolve())],
                cwd=REPO, capture_output=True, text=True)
            if proc.returncode != 0:
                fail("self-test", f"{label} tripped the gate: {proc.stdout}")
            print(f"  control ({label}): passed clean")
        finally:
            path.unlink(missing_ok=True)

    plants = (
        ("testing/_nm_plant_model.py", "import openai\n",
         "model-import (openai)", "model SDK import"),
        ("testing/_nm_plant_random.py", "import random\n",
         "random-import", "random import"),
        ("testing/_nm_plant_unknown.py", "import frobnicate_sdk\n",
         "non-allowlisted-import (frobnicate_sdk)", "non-allowlisted import"),
        # (a) a marker comment is not an allowlist entry: the allowlist is
        # extended by card with a comment, and a marker beside a non-allowed
        # import must still die by name
        ("testing/_nm_plant_marker.py",
         "# no_model_gate allow: frobnicate_sdk\n"
         "import frobnicate_sdk\n",
         "non-allowlisted-import (frobnicate_sdk)",
         "marker comment cannot soften the allowlist"),
        # (b) the gate has no per-file exemption: a file named
        # test_patch_layer.py must still get its imports from the root
        # allowlist, and importing the module is not a carve-out either
        ("testing/_nm_plant_carveout/test_patch_layer.py",
         "# per-file carve-out attempt: this file is named test_patch_layer.py\n"
         "import frobnicate_sdk\n",
         "non-allowlisted-import (frobnicate_sdk)",
         "per-file carve-out by filename"),
        ("testing/_nm_plant_carveout.py",
         "# per-file carve-out: data/importer/scripts/test_patch_layer.py\n"
         "import test_patch_layer\n",
         "non-allowlisted-import (test_patch_layer)",
         "per-file carve-out by module name"),
        # (c) allowlist entries are exact: a near-miss root is not allowed
        ("testing/_nm_plant_nearmiss.py",
         "import cdn_assembler_extra\n",
         "non-allowlisted-import (cdn_assembler_extra)",
         "near-miss root cdn_assembler_extra"),
        ("testing/_nm_plant_asset_near_miss.py",
         "import asset_renders_extra\n",
         "non-allowlisted-import (asset_renders_extra)",
         "near-miss root asset_renders_extra"),
        ("testing/_nm_plant_url.py",
         'ENDPOINT = "https://%s/v1/chat/completions"\n'
         % ("api." + "openai" + ".com"),
         "model-url", "model URL literal"),
    )
    for rel, body, rule, label in plants:
        path = REPO / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body, encoding="utf-8")
        try:
            proc = subprocess.run(
                [sys.executable, str(Path(__file__).resolve())],
                cwd=REPO, capture_output=True, text=True)
            if proc.returncode == 0:
                fail("self-test", f"planted {rule} passed: {label}")
            if f"NO_MODEL_GATE FAIL {rule}" not in proc.stdout:
                fail("self-test",
                     f"planted {label} died as the wrong rule: "
                     f"{proc.stdout.strip().splitlines()[-1] if proc.stdout.strip() else '(no output)'}")
            print(f"  planted {rule}: refused by name ({label})")
        finally:
            path.unlink(missing_ok=True)
            try:
                path.parent.rmdir()
            except OSError:
                pass

    # The gate must still be green on the restored tree.
    proc = subprocess.run(
        [sys.executable, str(Path(__file__).resolve())],
        cwd=REPO, capture_output=True, text=True)
    if proc.returncode != 0:
        fail("self-test",
             f"clean tree not green after restore: {proc.stdout} {proc.stderr}")
    print("  clean tree green after restore")


def main():
    if "--self-test" in sys.argv:
        self_test()
    else:
        files = py_files()
        run_gate()
        print(f"NO_MODEL_GATE OK {len(files)} Python files scanned — "
              f"no model imports, no non-allowlisted imports, no random, "
              f"no model URLs")


if __name__ == "__main__":
    main()
