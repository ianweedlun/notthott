#!/usr/bin/env python3
"""Write or check the committed fixture baseline (`site/golden`).

The baseline is the fixture build — the same tree the item/page gates build
in CI — not the real corpus. The real corpus is gated in full by the
supplied-tree gate against the model of record (see
testing/real_model_gate.py); a committed real baseline is not maintained
because the full real render is ~569 MB and the 76-page slice that was
committed before was not coherent (23 fixture ids do not exist in the real
corpus, spells 500-505 are fixture-only, and a faithful slice needs a
905-item/987-quest closure with residual gaps).

Usage:
    python3 testing/make_fixture_golden.py            # rewrite site/golden
    python3 testing/make_fixture_golden.py --check     # verify it is current
"""

import argparse
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import item_page_gate as gate  # noqa: E402

BASELINE = gate.REPO / "site" / "golden"


def manifest_for(model: Path) -> dict:
    built_at, build = gate.model_stamps(model)
    conn = gate.sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        meta = dict(conn.execute("select key, value from read_model_meta").fetchall())
        counts = json.loads(meta["counts"])
    finally:
        conn.close()
    return {
        "kind": "fixture",
        "build": build,
        "built_at": built_at,
        "source": "testing/fixtures/item-slice/make_kb.py + testing/read_model_fixture.py",
        "source_sha256": meta.get("source_sha256"),
        "counts": counts,
        "note": "CI fixture baseline, NOT the real corpus. The real model is "
                "gated in full by testing/real_model_gate.py (supplied tree, "
                "no golden). Constitution law 2 owns the seam contract; the "
                "fixture-baseline recipe is git history.",
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--out", type=Path, default=BASELINE)
    ap.add_argument("--check", action="store_true", help="verify the baseline is current")
    args = ap.parse_args()

    root = Path(tempfile.mkdtemp(prefix="notthott-fixture-golden-"))
    try:
        model = gate.build_fixture(root)
        dist = root / "dist"
        gate.render(model, dist)
        manifest = manifest_for(model)

        if args.check:
            if not args.out.is_dir():
                print(f"FIXTURE_GOLDEN CHECK FAIL: {args.out} is missing")
                return 1
            result = subprocess.run(
                ["diff", "-r", "--exclude=model.json",
                 "--exclude=assets",
                 str(args.out), str(dist)],
                capture_output=True, text=True)
            result = result.stdout + result.stderr
            if result:
                print(f"FIXTURE_GOLDEN CHECK FAIL: {args.out} differs from a fresh "
                      f"fixture build:\n{result[:2000]}")
                return 1
            recorded = args.out / "model.json"
            if not recorded.is_file():
                print(f"FIXTURE_GOLDEN CHECK FAIL: {args.out}/model.json is missing")
                return 1
            saved = json.loads(recorded.read_text())
            # source_sha256 is recorded but never asserted: it hashes the
            # fixture KB *file*, and a sqlite file's bytes are environment-
            # bound (page layout differs per host's sqlite), so the hash
            # cannot pin anything across machines — asserting it made the
            # check red on CI for every byte-identical baseline (the
            # t_bf6e4c02 F1 observation was this, not real drift). The pin
            # is the byte-exact goldens tree above plus the stable
            # manifest keys here; the sha stays in model.json as
            # provenance for the host that cut the baseline.
            for key in ("kind", "build", "built_at", "counts"):
                if saved.get(key) != manifest[key]:
                    print(f"FIXTURE_GOLDEN CHECK FAIL: model.json {key} is "
                          f"{saved.get(key)!r}, the fixture build has {manifest[key]!r}")
                    return 1
            print("FIXTURE_GOLDEN OK: the committed baseline is the current fixture build")
            return 0

        if args.out.exists():
            shutil.rmtree(args.out)
        shutil.copytree(dist, args.out)
        # The portrait is a binary page asset, not markup: the about gate
        # builds with it, grades it and checks the built copy byte-identical,
        # so the committed baseline stays reviewable text.
        portrait_out = args.out / "assets" / "douglas-about-portrait.png"
        if portrait_out.is_file():
            portrait_out.unlink()
        (args.out / "model.json").write_text(json.dumps(manifest, indent=2) + "\n")
        print(f"FIXTURE_GOLDEN: wrote {args.out} "
              f"({manifest['build']}, {manifest['built_at']}, "
              f"{manifest['counts']['items']} items)")
        return 0
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())