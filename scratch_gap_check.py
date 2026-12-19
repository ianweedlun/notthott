import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "testing"))
import page_gate as pg

root = Path(tempfile.mkdtemp(prefix="notthott-gap-focus-"))
model = pg.build_fixture(root)
dist = root / "dist"
pg.render(model, dist)
pg.save_expected(root, pg.expected_from_model(model))
print("fixture rendered:", len(list((dist / "npc").iterdir())), "npc pages")

gap = root / "gap"
gap.mkdir()
shutil.copytree(dist, gap / "dist")
shutil.copy(root / "expected.json", gap / "expected.json")
(gap / "report.json").write_text(json.dumps({"entities": {
    "npc/2": {"entity": "npc/2", "state": "refused",
              "why": "no Creature row names NPC 2"}}}))
npc_gap = gap / "dist" / "npc" / "2" / "index.html"
npc_gap.write_text(pg.plant((dist / "npc" / "2" / "index.html").read_text(),
                            "render-absence-data-gap"))
print("planted client sentence on npc/2 with a data-gap report entry and no HTML id")

env = dict(os.environ, **{pg.ROOT_ENV: str(gap)})
proc = subprocess.run([sys.executable, str(Path(__file__).resolve()),
                       "--from-self-test"], capture_output=True, text=True, env=env)
out = proc.stdout + proc.stderr
print("exit", proc.returncode)
for line in out.splitlines():
    if "render-absence" in line or "FAIL" in line:
        print(line)
print("HAS_TARGET_LINE:", "FAIL render-absence-data-gap:" in out)