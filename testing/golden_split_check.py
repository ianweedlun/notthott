#!/usr/bin/env python3
"""The fixture/real split check (runs in CI).

Guards the two things the item gate cannot check on its own:

  1. the committed baseline (site/golden) is the fixture build, stamped
     with it, and a fresh fixture build reproduces it — so the plain gate's
     goldens cannot silently become a real-model or stale tree;
  2. the real gate refuses the fixture model — the real pinning cannot be
     satisfied by a fixture build passing as "real".

Usage:
    python3 testing/golden_split_check.py
"""

import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import item_page_gate as gate  # noqa: E402
import real_model_gate as real  # noqa: E402

BASELINE = gate.REPO / "site" / "golden"


def fail(msg: str) -> None:
    print(f"GOLDEN_SPLIT CHECK FAIL: {msg}")
    sys.exit(1)


def main() -> int:
    manifest_path = BASELINE / "model.json"
    if not manifest_path.is_file():
        fail(f"{BASELINE}/model.json is missing — the baseline must pin its build")
    manifest = json.loads(manifest_path.read_text())
    if manifest.get("kind") != "fixture":
        fail(f"{BASELINE}/model.json kind is {manifest.get('kind')!r}, expected "
             f"'fixture': the committed baseline must not masquerade as the real corpus")

    root = Path(tempfile.mkdtemp(prefix="notthott-split-"))
    try:
        model = gate.build_fixture(root)
        dist = root / "dist"
        gate.render(model, dist)
        built_at, build = gate.model_stamps(model)
        if (manifest.get("build"), manifest.get("built_at")) != (build, built_at):
            fail(f"baseline pins {manifest.get('build')}/{manifest.get('built_at')}, "
                 f"the fixture build is {build}/{built_at}")
        diff = subprocess.run(["diff", "-r", "--exclude=model.json",
                               "--exclude=assets",
                               str(BASELINE), str(dist)],
                              capture_output=True, text=True)
        if diff.returncode != 0:
            fail("the baseline is not a fresh fixture build:\n"
                 + (diff.stdout + diff.stderr)[:2000])
        if "Filler Item" not in (BASELINE / "item" / "100" / "index.html").read_text():
            fail("the baseline has no fixture filler — it is not the fixture build")

        # The real gate must refuse the fixture model by name.
        try:
            real.guard(model)
        except SystemExit:
            pass
        else:
            fail("the real gate accepted the fixture model — the real pinning "
                 "can be faked by a fixture build")
    finally:
        shutil.rmtree(root, ignore_errors=True)

    print("GOLDEN_SPLIT OK: baseline is the stamped fixture build; the real gate "
          "refuses the fixture model; the real corpus is gated in supplied mode "
          "against the model of record")
    return 0


if __name__ == "__main__":
    sys.exit(main())