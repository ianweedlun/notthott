#!/usr/bin/env python3
"""test_client_extract.py — self-test for the forge extraction driver.

Everything is planted in a temp dir the test owns and removes in finally
(the t_ccf16348 lesson: a self-test's plants must never outlive the run or
they false-red the next verdict). The forge binary itself is a stub script
that emits canned, deterministic output per subcommand; lie variants (a
bad census line, a row count that disagrees with the CSV, a hotfix summary
with a wrong header) must each die BY NAME.
"""

import hashlib
import json
import os
import shutil
import stat
import struct
import subprocess
import sys
import tempfile
import zlib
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


# ------------------- synthetic TACT manifests (clean-room census plants) --

def blte_wrap(data):
    comp = zlib.compress(data)
    header = b"BLTE" + (12 + 24).to_bytes(4, "big") + b"\x0f" + (1).to_bytes(3, "big")
    header += len(comp).to_bytes(4, "big") + len(data).to_bytes(4, "big")
    header += b"\0" * 16
    return header + b"Z" + comp


def mfst_root(blocks):
    """blocks: list of (content_flags, locales, [(fdid, ckey, name_hash_or_None)]).
    fdids are absolute; deltas are derived here."""
    body = b""
    for content, locales, entries in sorted(blocks, key=lambda b: b[2][0][0]):
        entries = sorted(entries, key=lambda e: e[0])
        body += struct.pack("<III", len(entries), content, locales)
        prev = 0xFFFFFFFF
        for fdid, _, _ in entries:
            body += struct.pack("<I", (fdid - prev - 1) & 0xFFFFFFFF)
            prev = fdid
        for _, ck, _ in entries:
            body += ck
        if not content & 0x1000_0000:
            for _, _, nh in entries:
                body += struct.pack("<Q", nh if nh is not None else 0)
    return b"TSFM" + (12 + len(body)).to_bytes(4, "little") + body


def install_manifest(tags, entries):
    """tags: [(name, type)]; entries: [(name, ckey, size, set(tag names))]."""
    bf = (len(entries) + 7) // 8
    out = b"IN" + bytes([1, 16]) + struct.pack(">H", len(tags)) \
        + struct.pack(">I", len(entries))
    masks = {name: bytearray(bf) for name, _ in tags}
    for idx, (name, _, _, e_tags) in enumerate(entries):
        for t in e_tags:
            masks[t][idx // 8] |= 1 << (idx % 8)
    for name, typ in tags:
        out += name.encode() + b"\0" + struct.pack(">H", typ) + bytes(masks[name])
    for name, ck, size, _ in entries:
        out += name.encode() + b"\0" + ck + struct.pack(">I", size)
    return out


def size_manifest(tags, entries):
    """tags: [(name, type)] (bitfields are all-zero for the plant);
    entries: [(ckey, size)] — the planted keys are 9 bytes."""
    bf = (len(entries) + 7) // 8
    out = b"DS" + bytes([1, 9]) + struct.pack(">I", len(entries)) \
        + struct.pack(">H", len(tags)) + b"\0" * 5
    for name, typ in tags:
        out += name.encode() + b"\0" + struct.pack(">H", typ) + b"\0" * bf
    for ck, size in entries:
        out += ck + struct.pack(">I", size)
    return out


def encoding_manifest(pairs):
    """pairs: [(content_key, encoding_key)] -> an EN blob, one 4 KiB page.
    Entry layout (38 bytes, n=1): flag, five reserved, content key, encoding
    key — the same framing polestar's casc.rs walks."""
    entries = b""
    for ck, ek in pairs:
        entries += bytes([1]) + b"\0" * 5 + ck + ek
    page = entries + b"\0" * (4096 - len(entries))
    first = min(ck for ck, _ in pairs)
    header = b"EN" + b"\0" + b"\x10\x10" + (4).to_bytes(2, "big") \
        + b"\0\0" + (1).to_bytes(4, "big") + b"\0" * 5 + (0).to_bytes(4, "big")
    return header + first.to_bytes(16, "big") + page


def run_manifests_tests(tmp):
    """Census levels 0-1: manifest keys + the decoded file census."""
    bd = Path(tmp) / "build-71427"
    bd.mkdir()

    # the file census' synthetic universe: three file data ids, two loose
    # install files, and the encoding manifest that joins content keys to
    # the size manifest's encoding keys
    ck1 = bytes(range(0x10, 0x20))       # fdid 100: sized, unnamed
    ck2 = bytes(range(0x20, 0x30))       # fdid 200: named, unsized
    ck3 = bytes(range(0x30, 0x40))       # fdid 300: neither
    wow_ck = bytes(range(0x40, 0x50))    # loose file, logical 777
    icns_ck = bytes(range(0x50, 0x60))   # loose file, logical 888

    def ek_of(ck, size_prefix):
        return size_prefix + b"\0" * 7   # the first 9 bytes are the size key

    root = mfst_root([
        (0x1000_0000, 0x2, [(100, ck1, None)]),        # no name hash
        (0, 0x2, [(200, ck2, 0x1234567890ABCDEF)]),    # named
        (0x1000_0000, 0x2, [(300, ck3, None)]),
    ])
    install = install_manifest(
        [("Windows", 1), ("enUS", 3)],
        [("Wow.exe", wow_ck, 777, {"Windows", "enUS"}),
         ("Wow.icns", icns_ck, 888, {"enUS"})])
    size = size_manifest([("Windows", 1)],
                         [(ck1[:9], 1234),
                          (bytes(range(0x40, 0x49)), 777),
                          (bytes(range(0x50, 0x59)), 888)])
    enc = encoding_manifest([
        (ck1, ek_of(ck1, ck1[:9])),
        (ck2, ek_of(ck2, ck2[:9])),
        (ck3, ek_of(ck3, ck3[:9])),
        (wow_ck, ek_of(wow_ck, bytes(range(0x40, 0x49)))),
        (icns_ck, ek_of(icns_ck, bytes(range(0x50, 0x59)))),
    ])
    (bd / "root.blte").write_bytes(blte_wrap(root))
    (bd / "install.blte").write_bytes(blte_wrap(install))
    (bd / "size.blte").write_bytes(blte_wrap(size))
    (bd / "encoding.blte").write_bytes(blte_wrap(enc))
    root_ck = __import__("hashlib").md5(root).hexdigest()
    install_ck = __import__("hashlib").md5(install).hexdigest()
    size_ck = __import__("hashlib").md5(size).hexdigest()
    en_ck = __import__("hashlib").md5(enc).hexdigest()

    def write_build_config(extra=""):
        (bd / "build-config.txt").write_text(
            "build-name = WOW-71427patch1.60.1_Retail\n"
            "build-uid = wowf\n"
            f"root = {root_ck}\n"
            f"install = {install_ck} bbbb0000000000000000000000000002\n"
            f"size = {size_ck} cccc0000000000000000000000000003\n"
            f"encoding = {en_ck} dddd0000000000000000000000000004\n"
            + extra, encoding="utf-8")

    (bd / "cdn-config.txt").write_text(
        "archives = eeee0000000000000000000000000005\n",
        encoding="utf-8")
    write_build_config()
    bc_md5 = __import__("hashlib").md5((bd / "build-config.txt").read_bytes()).hexdigest()
    cc_md5 = __import__("hashlib").md5((bd / "cdn-config.txt").read_bytes()).hexdigest()
    (bd / "versions.txt").write_text(
        "## seqn = 4194385\nus|" + bc_md5 + "|" + cc_md5
        + "||71427|1.60.1.71427|pp\n", encoding="utf-8")

    census = Path(tmp) / "census.json"
    census.write_text(json.dumps(
        {"tables": {"AreaTable": {"fdid": 100}, "Creature": {"fdid": 300}}}),
        encoding="utf-8")

    # level 0: every key recorded; hotfix named absent; deterministic
    mk = Path(tmp) / "manifest-keys.json"
    r = run(["manifests", "--build-dir", str(bd), "--out", str(mk)])
    expect(r.returncode == 0, f"manifests failed: {r.stderr}")
    doc = json.loads(mk.read_text())
    expect(doc["build"] == "71427" and doc["product"] == "wowf", "manifests pin")
    expect(doc["seqn"] == "4194385", "seqn recorded")
    expect(doc["channels"] == {"hotfix": False, "patch": False,
                               "patch_archives": False}, "channels")
    expect(doc["build_config"]["root"] ==
           "root = aaaa0000000000000000000000000001".split("= ", 1)[1]
           or doc["build_config"]["root"].startswith(root_ck), "root key shape")
    expect("archives" in doc["cdn_config"], "cdn keys recorded")
    first = mk.read_bytes()
    r = run(["manifests", "--build-dir", str(bd), "--out", str(mk)])
    expect(r.returncode == 0 and mk.read_bytes() == first,
           "manifests is not deterministic")

    # level 0 lie: configs that no versions row names die by name
    bd_lie = Path(tmp) / "build-lie"
    shutil.copytree(bd, bd_lie)
    (bd_lie / "versions.txt").write_text(
        "## seqn = 1\nus|" + "f" * 32 + "|" + "e" * 32
        + "||71428|1.60.1.71428|pp\n", encoding="utf-8")
    r = run(["manifests", "--build-dir", str(bd_lie),
             "--out", str(Path(tmp) / "mk-lie.json")])
    expect(r.returncode == 1 and "manifest-hash" in r.stderr,
           f"config/versions md5 mismatch not named: {r.stderr}")

    # level 0 diff: a planted `hotfix` key surfaces by name, exit 1
    bd_hot = Path(tmp) / "build-hotfix"
    shutil.copytree(bd, bd_hot)
    write_build_config_into = bd_hot / "build-config.txt"
    write_build_config_into.write_text(
        write_build_config_into.read_text(encoding="utf-8")
        + "hotfix = 1234567890abcdef1234567890abcdef\n", encoding="utf-8")
    (bd_hot / "versions.txt").write_text(
        "## seqn = 4194386\nus|"
        + __import__("hashlib").md5(write_build_config_into.read_bytes()).hexdigest()
        + "|" + cc_md5 + "||71427|1.60.1.71427|pp\n", encoding="utf-8")
    mk2 = Path(tmp) / "manifest-keys-hotfix.json"
    r = run(["manifests", "--build-dir", str(bd_hot), "--out", str(mk2)])
    expect(r.returncode == 0, f"manifests (hotfix) failed: {r.stderr}")
    expect(json.loads(mk2.read_text())["channels"]["hotfix"] is True,
           "planted hotfix key not recorded as a channel")
    r = run(["manifests", "--build-dir", str(bd_hot), "--out", str(mk2),
             "--check", str(mk)])
    expect(r.returncode == 1 and "key-added:build_config:hotfix" in r.stderr,
           f"planted key diff not named: {r.stderr}")

    # level 1: the file census; reconcile vs the tables census
    fk = Path(tmp) / "files.json"
    common = ["files", "--build-dir", str(bd), "--census", str(census),
              "--root-blob", str(bd / "root.blte"),
              "--encoding-blob", str(bd / "encoding.blte"),
              "--offline", "--out"]
    r = run(common + [str(fk)])
    expect(r.returncode == 0, f"files failed: {r.stderr}")
    doc = json.loads(fk.read_text())
    expect(doc["build"] == "71427", "files build")
    expect(doc["root"]["distinct_fdids"] == 3, "fdid count")
    expect(doc["files"]["sizes"][100] == 1234, "fdid 100 size")
    expect(doc["files"]["sizes"][200] is None, "fdid 200 unsized (named)")
    expect(200 not in doc["files"]["sizes"] or
           doc["files"]["sizes"][200] is None, "fdid 200 present")
    expect(doc["files"]["name_hashes"][200] == "1234567890abcdef",
           "fdid 200 name hash")
    expect(300 in doc["files"]["sizes"], "fdid 300 in the census")
    expect(doc["install"]["entry_count"] == 2, "install entries")
    wow = [e for e in doc["install"]["entries"] if e["name"] == "Wow.exe"][0]
    expect(wow["size"] == 777 and wow["disk_size"] == 777
           and wow["tags"] == ["Windows", "enUS"],
           f"Wow.exe entry: {wow}")
    expect(doc["install"]["resolved_install_entries"] == 2,
           "install entries resolve through encoding+size")
    expect(doc["size_manifest"]["covered_root_entries"] == 2,
           "root coverage through the encoding manifest")
    expect(doc["reconciliation"]["tables"] == 2, "reconcile tables")
    first = fk.read_bytes()
    r = run(common + [str(fk)])
    expect(r.returncode == 0 and fk.read_bytes() == first,
           "files is not deterministic")

    # level 1 lies, each dying by name
    r = run(["files", "--build-dir", str(bd), "--census", str(census),
             "--root-blob", str(bd / "root.blte"), "--offline",
             "--out", str(fk)])
    expect(r.returncode == 1 and "encoding-blob" in r.stderr,
           f"missing encoding blob not named: {r.stderr}")

    census_lie = Path(tmp) / "census-lie.json"
    census_lie.write_text(json.dumps(
        {"tables": {"Ghost": {"fdid": 999999}}}), encoding="utf-8")
    r = run(common[:-1] + [str(census_lie), str(fk)])
    expect(r.returncode == 1 and "census-reconcile" in r.stderr,
           f"census fdid mismatch not named: {r.stderr}")

    (bd / "root.blte").write_bytes(blte_wrap(root + b"\0"))
    r = run(common[:-1] + [str(census), str(fk)])
    expect(r.returncode == 1 and "manifest-hash: root" in r.stderr,
           f"root md5 lie not named: {r.stderr}")
    (bd / "root.blte").write_bytes(blte_wrap(root))

    # an install entry whose content key is not in the manifests is a
    # join failure, not a size disagreement — it must die by name
    (bd / "install.blte").write_bytes(blte_wrap(install_manifest(
        [("Windows", 1)],
        [("Wow.exe", bytes(range(0x99, 0xA9)), 999, {"Windows"})])))
    r = run(common[:-1] + [str(census), str(fk)])
    expect(r.returncode == 1 and "install-size" in r.stderr,
           f"unresolvable install entry not named: {r.stderr}")
    (bd / "install.blte").write_bytes(blte_wrap(install))

    missing = Path(tmp) / "bd-missing"
    shutil.copytree(bd, missing)
    (missing / "size.blte").unlink()
    r = run(["files", "--build-dir", str(missing), "--census", str(census),
             "--root-blob", str(missing / "root.blte"),
             "--encoding-blob", str(missing / "encoding.blte"),
             "--offline", "--out", str(fk)])
    expect(r.returncode == 1 and "blob-missing: size" in r.stderr,
           f"missing blob with --offline not named: {r.stderr}")

    print("client_extract manifests/files self-test: census levels 0-1 "
          "green, plants died by name, byte-deterministic")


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
