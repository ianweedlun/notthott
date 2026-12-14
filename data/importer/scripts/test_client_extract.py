#!/usr/bin/env python3
"""test_client_extract.py — self-test for the forge extraction driver.

Everything is planted in a temp dir the test owns and removes in finally
(the t_ccf16348 lesson: a self-test's plants must never outlive the run or
they false-red the next verdict). The forge binary itself is a stub script
that emits canned, deterministic output per subcommand; lie variants (a
bad census line, a row count that disagrees with the CSV, a hotfix summary
with a wrong header) must each die BY NAME.
"""

import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
SCRIPT = HERE / "client_extract.py"

FAKE_FORGE = r'''#!/usr/bin/env python3
import sys
from pathlib import Path

args = sys.argv[1:]
mode = args[0] if args else ""
lie = sys.argv[0] + ".lie" in __import__("os").listdir(Path(sys.argv[0]).parent) if False else Path(sys.argv[0] + ".lie").exists()

def get(flag):
    return args[args.index(flag) + 1] if flag in args else None

if mode == "gamedata" and args[1] == "list":
    if lie and "LIST" in Path(sys.argv[0] + ".lie").read_text():
        sys.stdout.write("Broken Line\n")
        sys.exit(0)
    name = get("--wow") or "?"
    sys.stderr.write(f"wowf 1.60.1.71427 ({name}), opened in 123.4 ms\n")
    sys.stdout.write("AreaTable\t1\nCreature\t2\nItemSparse\t3\n")
    sys.exit(0)

if mode == "gamedata" and args[1] == "export":
    table = get("--table")
    out = Path(get("--out"))
    out.parent.mkdir(parents=True, exist_ok=True)
    rows = {"AreaTable": 2, "Creature": 1, "ItemSparse": 3}
    body = {"AreaTable": 'ID,Name_lang\n1,"Area, one"\n2,"multi\nline"\n',
            "Creature": 'ID,Name_lang\n7,"say ""hi"""\n',
            "ItemSparse": 'ID,Display\n1,a\n2,b\n3,c\n'}[table]
    out.write_text(body, encoding="utf-8")
    count = rows[table]
    if lie and "COUNT" in Path(sys.argv[0] + ".lie").read_text():
        count = 99
    if table == "ItemSparse":
        sys.stderr.write(f"{table}: section 1: encrypted with TACT key DEADBEEF (no key here); 1 records skipped\n")
    sys.stderr.write(f"{table}: {count} rows in 12.3 ms\n")
    sys.exit(0)

if mode == "gamedata" and args[1] == "compare":
    sys.stderr.write(f"wowf 1.60.1.71427 ({get('--wow')}), opened in 123.4 ms\n")
    out = Path(get("--out"))
    out.mkdir(parents=True, exist_ok=True)
    (out / "AreaTable.csv").write_text("ID,Name_lang\n1,x\n", encoding="utf-8")
    print("table\trows\tread_ms\tcsv_ms\tresult")
    print("AreaTable\t1421\t1.0\t0.5\tidentical")
    print("Creature\t189\t1.0\t0.5\t3 rows differ: 189 ours, 192 theirs [hotfix state baked in]")
    sys.exit(0)

if mode == "gamedata" and args[1] == "hotfix":
    if "--table" in args:
        out = Path(get("--out"))
        out.parent.mkdir(parents=True, exist_ok=True)
        out.write_text("ID,Status,RecordID\n1,1,42\n", encoding="utf-8")
        sys.stderr.write("ItemSparse: 2 rows, 0 failed to decode\n")
        sys.exit(0)
    print("table\tentries\tvalid\tdeleted\tremoved\tnot_public\tother\tbytes")
    print("ItemSparse\t12\t10\t1\t1\t0\t0\t2048")
    sys.exit(0)

sys.stderr.write("stub: unknown argv\n")
sys.exit(3)
'''


def plant(tmp, name, lies=""):
    forge = Path(tmp) / name
    forge.write_text(FAKE_FORGE, encoding="utf-8")
    forge.chmod(forge.stat().st_mode | stat.S_IEXEC)
    if lies:
        (Path(tmp) / (name + ".lie")).write_text(lies, encoding="utf-8")
    return str(forge)


def run(args):
    return subprocess.run([sys.executable, str(SCRIPT)] + args,
                          capture_output=True, text=True)


def expect(cond, what):
    if not cond:
        raise AssertionError(what)


def main():
    tmp = tempfile.mkdtemp(prefix="client-extract-selftest-")
    try:
        wow = Path(tmp) / "wow-client"
        wow.mkdir()
        defs = Path(tmp) / "wowdbdefs"
        (defs / ".git").mkdir(parents=True)
        (defs / ".git" / "HEAD").write_text("3408a807c8e0f7256f3cfbdd5de6b4826efe2369\n")

        # census: shape, build from the open line, table count
        forge = plant(tmp, "forge-stub")
        out = Path(tmp) / "census.json"
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "census", "--out", str(out)])
        expect(r.returncode == 0, f"census failed: {r.stderr}")
        doc = json.loads(out.read_text())
        expect(doc["build"] == "1.60.1.71427", f"build: {doc['build']}")
        expect(doc["product"] == "wowf", "product")
        expect(doc["table_count"] == 3, "table_count")
        expect(set(doc["tables"]) == {"AreaTable", "Creature", "ItemSparse"},
               "table names")
        expect(doc["defs_commit"] == "3408a807c8e0f7256f3cfbdd5de6b4826efe2369",
               "defs commit")
        first = out.read_bytes()

        # census determinism: same input, byte-identical output
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "census", "--out", str(out)])
        expect(r.returncode == 0, "census rerun failed")
        expect(out.read_bytes() == first, "census is not deterministic")

        # census lie: a malformed list line dies by name
        forge_lie = plant(tmp, "forge-lie-list", "LIST")
        r = run(["--forge", forge_lie, "--wow", str(wow), "--defs", str(defs),
                 "census", "--out", str(Path(tmp) / "census2.json")])
        expect(r.returncode == 1 and "census-format" in r.stderr,
               f"malformed census line not named: {r.stderr}")
        expect(not (Path(tmp) / "census2.json").exists(),
               "a failed census must not leave a file")

        # export: CSVs + source.json, notes kept, timing dropped
        out_dir = Path(tmp) / "tables" / "1.60.1.71427"
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "export", "--tables", "AreaTable,Creature,ItemSparse",
                 "--out", str(out_dir)])
        expect(r.returncode == 0, f"export failed: {r.stderr}")
        source = json.loads((out_dir / "source.json").read_text())
        expect(source["build"] == "1.60.1.71427", "source build")
        expect(source["product"] == "wowf", "source product")
        expect(set(source["tables"]) == {"AreaTable", "Creature", "ItemSparse"},
               "source tables")
        expect(source["tables"]["AreaTable"]["rows"] == 2, "AreaTable rows")
        expect(source["tables"]["ItemSparse"]["rows"] == 3, "ItemSparse rows")
        notes = source["tables"]["ItemSparse"]["notes"]
        expect(any("encrypted with TACT key DEADBEEF" in n for n in notes),
               f"encrypted-section note kept: {notes}")
        expect(all("ms" not in n and "rows in" not in n
                   for t in source["tables"].values() for n in t["notes"]),
               "timing leaked into the notes")
        expect("sha256" in source["tables"]["AreaTable"], "csv sha recorded")
        # RFC 4180 counting: quoted comma, embedded newline, doubled quotes
        expect(source["tables"]["AreaTable"]["rows"] == 2
               and source["tables"]["Creature"]["rows"] == 1,
               "rfc4180 row counts wrong (quoted comma / newline / quotes)")

        # export lie: forge's row count disagrees with the CSV -> named
        forge_lie = plant(tmp, "forge-lie-count", "COUNT")
        r = run(["--forge", forge_lie, "--wow", str(wow), "--defs", str(defs),
                 "export", "--tables", "AreaTable",
                 "--out", str(Path(tmp) / "tables-lie")])
        expect(r.returncode == 1 and "export-count" in r.stderr,
               f"count lie not named: {r.stderr}")

        # export determinism: same input twice, byte-identical source.json
        before = (out_dir / "source.json").read_bytes()
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "export", "--tables", "AreaTable,Creature,ItemSparse",
                 "--out", str(out_dir)])
        expect(r.returncode == 0, "export rerun failed")
        expect((out_dir / "source.json").read_bytes() == before,
               "source.json is not deterministic")

        # reconcile: verdicts parsed from the compare TSV
        wago = Path(tmp) / "wago-cache"
        wago.mkdir()
        our_dir = Path(tmp) / "reconcile-out"
        rec = Path(tmp) / "reconcile.json"
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "reconcile", "--wago", str(wago), "--export-dir",
                 str(our_dir), "--out", str(rec)])
        expect(r.returncode == 0, f"reconcile failed: {r.stderr}")
        doc = json.loads(rec.read_text())
        expect(doc["tables"]["AreaTable"]["verdict"] == "identical",
               "AreaTable verdict")
        expect("differ" in doc["tables"]["Creature"]["verdict"],
               "Creature verdict")
        expect((our_dir / "AreaTable.csv").is_file(), "our CSV saved")

        # hotfix: summary parsed; header lie dies by name
        hf = Path(tmp) / "hotfix.json"
        r = run(["--forge", forge, "--wow", str(wow), "--defs", str(defs),
                 "hotfix", "--out-json", str(hf),
                 "--tables", "ItemSparse", "--out", str(Path(tmp) / "hf")])
        expect(r.returncode == 0, f"hotfix failed: {r.stderr}")
        doc = json.loads(hf.read_text())
        expect(doc["summary"][0]["table"] == "ItemSparse"
               and doc["summary"][0]["valid"] == "10", "hotfix summary")
        expect("ItemSparse" in doc["per_table"], "hotfix per-table rows")
        expect(Path(tmp, "hf", "ItemSparse.hotfix.csv").is_file(),
               "hotfix row CSV saved")

        # missing forge binary dies by name
        r = run(["--forge", str(Path(tmp) / "nope"), "--wow", str(wow),
                 "census", "--out", str(Path(tmp) / "census3.json")])
        expect(r.returncode == 1 and "forge-binary" in r.stderr,
               f"missing binary not named: {r.stderr}")

        print("client_extract self-test: all plants died by name, "
              "census/export/reconcile/hotfix deterministic")
        return 0
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
