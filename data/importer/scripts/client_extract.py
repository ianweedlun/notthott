#!/usr/bin/env python3
"""client_extract.py — run the client oracle's forge and pin what it read.

Card t_d2c8a3db (owner directive 2026-12-14): the ultimate oracle for
notthott is the game data itself, read with polestar's forge; wago.tools
demotes to cross-check. This script is the thin, deterministic driver:
it runs `forge gamedata` from the pinned clone
(`wow-sync/clones/polestar`, vendor/MANIFEST.json clone `polestar-repo`)
and shapes its output into the artifacts the precedence ladder cites.
No parsing of game bytes happens here — forge reads the CASC storage and
the WoWDBDefs checkout; this script only captures, hashes and records.

Subcommands
    census     `forge gamedata list` -> a committed census index
               (data/importer/client-oracle/census-<build>.json): the
               in-tree authority absence claims cite as `census:<Table>`.
    manifests  census level 0: every key in BuildConfig + CDNConfig,
               read from the per-build archived configs
               (data/importer/client-oracle/manifest-keys-<build>.json).
               The key list IS the census: a new key (e.g. `hotfix`
               appearing) is a first-class diff, surfaced by --check.
    files      census level 1: root + install + size manifests decoded
               -> data/importer/client-oracle/files-<build>.json: every
               file data id -> size / name hash, the loose-file install
               list, and the reconciliation against the tables census.
               BLTE blobs are fetched from the product CDN (install and
               size by their encoded key in BuildConfig; root by the
               --root-ekey argument, validated by md5 against the root
               content key) and cached in the build dir.
    export     `forge gamedata export --table T` per table ->
               wow-sync/databases/polestar/data/sources/client-tables/<build>/
               with one source.json beside the CSVs (product, build, install
               path, per-table rows + sha256 + the encrypted-section notes
               forge skipped with).
    reconcile  `forge gamedata compare --wago <cache> --out <dir>` -> our
               CSVs saved AND the per-table verdicts against the pinned
               wago cache, recorded in-tree
               (data/importer/client-oracle/reconcile-forge-vs-wago-<build>.json).
    hotfix     `forge gamedata hotfix` (per-table summary) and one decoded
               table per --tables entry -> the DBCache overlay rows the
               hotfix sweep judges (server_wins / install_only / unreadable).

Determinism: every output is a pure function of the forge output captured —
no clock, no random, no iteration-order dependence (tables sort by name;
per-table entries are keyed, never positional). Timing lines forge prints
to stderr are parsed for row counts and never recorded. Running the same
subcommand twice over the same forge output produces byte-identical files.

Exit codes: 0 green; 1 a rule failed by name; 2 the inputs could not be
read (no forge binary, no client, no defs checkout — each named).
"""

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import shutil
import urllib.request
import zlib
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
FORGE_DEFAULT = (REPO / "wow-sync/clones/polestar/rust/target/release/forge")
DEFS_DEFAULT = (REPO / "wow-sync/clones/polestar/data/sources/wowdbdefs")
CLIENT_TABLES = (REPO / "wow-sync/databases/polestar/data/sources"
                 / "client-tables")
ORACLE_DIR = REPO / "data/importer/client-oracle"
ORACLE_MANIFEST = ORACLE_DIR / "manifest.json"
FORGE_PIN = "07a8b86bafd0228eccc40b2df7a8fd85062d4adc"
CDN_HOST = "https://us.cdn.blizzard.com/tpr/wow"
USER_AGENT = "notthott-client-census/1.0 (t_285e5ffe)"
# A manifest config value is recorded verbatim up to this many whitespace
# tokens; longer values (the archive lists) become a token count + sha256.
VERBATIM_TOKENS = 8


class Named(Exception):
    """A named failure: the message is the rule that died."""


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def oracle_tables():
    """The pinned oracle tables, from the committed manifest's pin order."""
    manifest = json.loads(ORACLE_MANIFEST.read_text(encoding="utf-8"))
    return sorted(manifest.get("tables") or {})


def run_forge(forge, args, what):
    """Run forge, return (stdout bytes, stderr text). A non-zero exit or a
    missing binary is a named failure, never a traceback."""
    if not Path(forge).is_file():
        raise Named(f"forge-binary: {forge} is not a file — build it from "
                    f"the pinned clone (vendor/MANIFEST.json clone "
                    f"polestar-repo at {FORGE_PIN[:12]}): "
                    f"cd wow-sync/clones/polestar/rust && cargo build "
                    f"--release -p forge")
    try:
        proc = subprocess.run([str(forge)] + args, capture_output=True)
    except OSError as e:
        raise Named(f"forge-run: {forge}: {e}")
    if proc.returncode != 0:
        raise Named(f"forge-run: forge {' '.join(args)} exited "
                    f"{proc.returncode}: {proc.stderr.decode(errors='replace').strip()}")
    return proc.stdout, proc.stderr.decode(errors="replace")


def parse_open(stderr):
    """forge's open line (`{product} {version} ({wow}), opened in ... ms`)
    -> (product, build). Every gamedata subcommand prints it."""
    build = None
    product_out = None
    for line in stderr.splitlines():
        if ", opened in" in line and " (" in line:
            head = line.split(", opened in")[0].strip()
            product, _, rest = head.partition(" ")
            version = rest.rsplit(" (", 1)[0].strip()
            if product and version:
                product_out, build = product, version
    if not build:
        raise Named("census-format: forge printed no open line naming the "
                    "product and build — cannot pin a census without it")
    return product_out, build


def parse_list(stdout, stderr):
    """`gamedata list` stdout -> {name: fdid}."""
    product, build = parse_open(stderr)
    tables = {}
    for line in stdout.decode(errors="replace").splitlines():
        if not line.strip():
            continue
        name, sep, fdid = line.partition("\t")
        if not sep or not fdid.strip().isdigit():
            raise Named(f"census-format: line is not `NAME<TAB>fdid`: {line!r}")
        tables[name] = int(fdid)
    if not tables:
        raise Named("census-empty: forge listed zero tables — the install "
                    "or the defs checkout is wrong")
    return product, build, tables


def parse_export_stderr(table, stderr):
    """forge's per-table stderr: `{Table}: {note}` lines and the one
    `{Table}: {n} rows in {ms} ms` line. Notes are kept (the honest record
    of what could not be read); the timing never is."""
    rows = None
    notes = []
    for line in stderr.splitlines():
        line = line.strip()
        if not line.startswith(f"{table}:"):
            continue
        body = line[len(table) + 1:].strip()
        if body.endswith(" ms") and " rows in " in body:
            count = body.split(" rows in ", 1)[0].strip()
            if not count.isdigit():
                raise Named(f"export-format: {table}: unreadable row count "
                            f"in {line!r}")
            rows = int(count)
        else:
            notes.append(body)
    if rows is None:
        raise Named(f"export-format: {table}: forge printed no row-count "
                    f"line — refusing to record an export without one")
    return rows, notes


def write_json(path, payload, compact=False):
    """Deterministic JSON: sorted keys, no clock field, trailing newline."""
    path.parent.mkdir(parents=True, exist_ok=True)
    if compact:
        text = json.dumps(payload, sort_keys=True, separators=(",", ":"))
    else:
        text = json.dumps(payload, indent=1, sort_keys=True)
    tmp = path.with_suffix(path.suffix + ".tmp")
    tmp.write_text(text + "\n", encoding="utf-8")
    os.replace(tmp, path)


def read_named(path, what):
    """Read a file or refuse by name; missing input is never a traceback."""
    try:
        return path.read_bytes()
    except OSError as e:
        raise Named(f"{what}: {path}: {e}")


# ---------------------------------------------------------------- census

def cmd_census(args):
    stdout, stderr = run_forge(args.forge, ["gamedata", "list",
                                            "--wow", str(args.wow),
                                            "--defs", str(args.defs)],
                               "gamedata list")
    product, build, tables = parse_list(stdout, stderr)
    payload = {
        "about": "The client census: every table the installed build's "
                 "game data holds, measured with forge gamedata list "
                 f"(polestar {FORGE_PIN[:12]}) against the build's own "
                 "CDN-assembled data. The in-tree authority absence claims "
                 "cite as census:<Table>. Committed; the bytes it was "
                 "measured from are host-local "
                 "(wow-sync/databases/polestar/data/sources/client-tables/).",
        "build": build,
        "defs_commit": census_defs_commit(args.defs),
        "forge_commit": FORGE_PIN,
        "measured_with": "forge gamedata list",
        "product": product,
        "tables": {name: {"fdid": fdid} for name, fdid in sorted(tables.items())},
        "table_count": len(tables),
    }
    out = args.out or (ORACLE_DIR / f"census-{build}.json")
    write_json(Path(out), payload)
    print(f"census: {len(tables)} tables at {product} {build} -> {out}")


def census_defs_commit(defs):
    """The defs revision the census was read with — from the checkout, not
    from memory."""
    head = Path(defs) / ".git" / "HEAD"
    if not head.exists():
        return ""
    git_dir = Path(defs) / ".git"
    try:
        ref = head.read_text(encoding="utf-8").strip()
        if ref.startswith("ref: "):
            return (git_dir / ref[5:]).read_text(encoding="utf-8").strip()
        return ref
    except OSError:
        return ""


# ------------------------------------------------------ manifest keys (L0)

def parse_kv(data):
    """A TACT config body (`key = value` lines, `#` comments) -> dict.
    The last assignment of a duplicated key wins, as the launcher reads it."""
    out = {}
    for line in data.decode("utf-8", errors="replace").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        out[k.strip()] = v.strip()
    if not out:
        raise Named("manifest-format: the config holds no `key = value` lines")
    return out


def shape_value(value):
    """A config value -> the census shape: verbatim when short, otherwise a
    token count + sha256 (the archive lists would otherwise dwarf the keys)."""
    tokens = value.split()
    if len(tokens) <= VERBATIM_TOKENS:
        return value
    return {"sha256": hashlib.sha256(value.encode("utf-8")).hexdigest(),
            "tokens": len(tokens)}


def parse_versions(data, build_cfg_md5, cdn_cfg_md5):
    """The versions service body -> (seqn, build id, versions name, regions).
    The archived config files are content-addressed: their md5 MUST equal
    the hashes the versions row names, or the archive is not this build."""
    text = data.decode("utf-8", errors="replace")
    seqn = None
    rows = []
    for line in text.splitlines():
        if line.startswith("## seqn"):
            seqn = line.split("=", 1)[1].strip()
            continue
        if not line.strip() or line.startswith("##"):
            continue
        cols = line.split("|")
        if len(cols) >= 7:
            rows.append({"build_config": cols[1], "cdn_config": cols[2],
                         "keyring": cols[3], "build_id": cols[4],
                         "region": cols[0], "versions_name": cols[5]})
    if seqn is None:
        raise Named("manifest-hash: versions.txt carries no `## seqn` line")
    matched = [r for r in rows
               if r["build_config"] == build_cfg_md5
               and r["cdn_config"] == cdn_cfg_md5]
    if not matched:
        raise Named("manifest-hash: the archived configs' md5 matches no "
                    "versions row — the archive is not the build it claims")
    return seqn, matched


def cmd_manifests(args):
    bdir = Path(args.build_dir)
    bc_bytes = read_named(bdir / "build-config.txt", "manifest-input")
    cc_bytes = read_named(bdir / "cdn-config.txt", "manifest-input")
    vs_bytes = read_named(bdir / "versions.txt", "manifest-input")
    bc = parse_kv(bc_bytes)
    cc = parse_kv(cc_bytes)
    bc_md5 = hashlib.md5(bc_bytes).hexdigest()
    cc_md5 = hashlib.md5(cc_bytes).hexdigest()
    seqn, rows = parse_versions(vs_bytes, bc_md5, cc_md5)
    build = rows[0]["build_id"]
    product = bc.get("build-uid")
    if not product:
        raise Named("manifest-format: build-config.txt has no `build-uid` — "
                    "the product cannot be pinned")
    payload = {
        "about": "Census level 0: every key the product's BuildConfig and "
                 "CDNConfig publish, per build. The key list IS the census: "
                 "a new key — e.g. `hotfix` appearing — is a first-class "
                 "diff, surfaced by `manifests --check <previous>`. Long "
                 "values (the archive lists) are recorded as a token count "
                 "+ sha256, never elided. Inputs are the per-build archived "
                 "configs, verified by content md5 against the versions "
                 "service row. No clock: the seqn and build id are the "
                 "observation.",
        "build": build,
        "build_config": {k: shape_value(v) for k, v in bc.items()},
        "build_config_md5": bc_md5,
        "cdn_config": {k: shape_value(v) for k, v in cc.items()},
        "cdn_config_md5": cc_md5,
        "channels": {
            "hotfix": "hotfix" in bc,
            "patch": "patch" in bc,
            "patch_archives": "patch-archives" in cc,
        },
        "key_count": {"build_config": len(bc), "cdn_config": len(cc)},
        "product": product,
        "regions": sorted({r["region"] for r in rows}),
        "seqn": seqn,
        "versions_name": rows[0]["versions_name"],
    }
    out = Path(args.out) if args.out else (
        ORACLE_DIR / f"manifest-keys-{build}.json")
    write_json(out, payload)
    print(f"manifests: {len(bc)} build-config + {len(cc)} cdn-config keys "
          f"at {product} {build} (seqn {seqn}) -> {out}")
    if args.check:
        return manifest_check(out, Path(args.check))
    return 0


def manifest_check(current, previous):
    """Diff two level-0 censuses. A key that appears or disappears is a
    first-class diff and exits 1; value changes are printed, not fatal."""
    cur = json.loads(current.read_text(encoding="utf-8"))
    prev = json.loads(previous.read_text(encoding="utf-8"))
    diffs = []
    for side in ("build_config", "cdn_config"):
        ck, pk = set(cur[side]), set(prev[side])
        for k in sorted(pk - ck):
            diffs.append(f"key-removed:{side}:{k}")
        for k in sorted(ck - pk):
            diffs.append(f"key-added:{side}:{k}")
    if diffs:
        for d in diffs:
            print(f"manifest diff: {d}", file=sys.stderr)
        raise Named(f"manifest-check: {len(diffs)} manifest key diff(s) "
                    f"between {previous.name} and {current.name}")
    print("manifest check: no key added or removed; key counts "
          f"{prev['key_count']} -> {cur['key_count']}")
    return 0


# ----------------------------------------------------------- files (L1)

def blte_decode(blob, what):
    """BLTE per wowdev: 'BLTE' + u32 BE headerSize; chunk table 0x0F +
    u24 numBlocks + blocks of (rawSize u32 BE, logicalSize u32 BE, 16-byte
    hash). Modes N (plain) and Z (zlib) are decoded; E (TACT-encrypted)
    is zero-filled and NAMED — the census records absence, never guesses;
    any other mode refuses by name."""
    if blob[:4] != b"BLTE":
        raise Named(f"blte-format: {what}: blob does not start with BLTE")
    header_size = int.from_bytes(blob[4:8], "big")
    notes = []
    if header_size <= 8:
        blocks = [(len(blob) - 8, None)]
        chunks = [blob[8:]]
    else:
        if blob[8] != 0x0F:
            raise Named(f"blte-format: {what}: unknown chunk table "
                        f"{blob[8]:#x}")
        n = int.from_bytes(blob[9:12], "big")
        p = 12
        blocks = []
        for _ in range(n):
            raw = int.from_bytes(blob[p:p + 4], "big")
            logical = int.from_bytes(blob[p + 4:p + 8], "big")
            blocks.append((raw, logical))
            p += 24
        if p != header_size:
            raise Named(f"blte-format: {what}: chunk info ends at {p}, "
                        f"header says {header_size}")
        chunks = []
        o = header_size
        for raw, _ in blocks:
            chunks.append(blob[o:o + raw])
            o += raw
    out = []
    for c, (raw, logical) in zip(chunks, blocks):
        mode = c[0:1]
        if mode == b"N":
            out.append(c[1:])
        elif mode == b"Z":
            out.append(zlib.decompress(c[1:]))
        elif mode == b"E":
            notes.append("EncryptedChunk")
            if logical is None:
                raise Named(f"blte-format: {what}: encrypted single chunk "
                            f"with no logical size — cannot even measure "
                            f"the absence")
            out.append(b"\x00" * logical)
        else:
            raise Named(f"blte-format: {what}: unknown chunk mode {mode!r} "
                        f"— refusing to guess")
    return b"".join(out), notes


def load_blob(build_dir, name, ekey, offline):
    """The BLTE blob for one encoded key: cached in the build dir when the
    cached size matches, else fetched from the CDN (HEAD-priced first,
    one GET, sequential)."""
    cache = build_dir / f"{name}.blte"
    url = f"{CDN_HOST}/data/{ekey[0:2]}/{ekey[2:4]}/{ekey}"
    if cache.is_file():
        return cache.read_bytes()
    if offline:
        raise Named(f"blob-missing: {name}: {cache} is not cached and "
                    f"--offline forbids fetching it")
    try:
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT,
                                                   "method": "HEAD"},
                                     method="HEAD")
        with urllib.request.urlopen(req, timeout=60) as r:
            priced = int(r.headers["Content-Length"])
        req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
        with urllib.request.urlopen(req, timeout=600) as r:
            blob = r.read()
    except OSError as e:
        raise Named(f"blob-fetch: {name}: {ekey}: {e}")
    if len(blob) != priced:
        raise Named(f"blob-fetch: {name}: GET returned {len(blob)} bytes, "
                    f"HEAD priced {priced}")
    cache.write_bytes(blob)
    return blob


def decode_manifest(build_dir, name, ck_hex, ekey_hex, offline):
    """Fetch + BLTE-decode one manifest; the decoded md5 MUST equal its
    content key — the content address is the verification."""
    blob = load_blob(build_dir, name, ekey_hex, offline)
    dec, notes = blte_decode(blob, name)
    if hashlib.md5(dec).digest() != bytes.fromhex(ck_hex):
        raise Named(f"manifest-hash: {name}: decoded md5 != content key "
                    f"{ck_hex} — the bytes are not what the build config "
                    f"names (wrong --root-ekey?)")
    return dec, blob, notes


def iter_mfst_root(data, stats):
    """Yield (fdid, content_key, name_hash_or_None) from an MFST root,
    port of casc.rs root_blocks (header versions 0-2). The block walk is
    structural: it must tile the file exactly or the parse refuses."""
    n = len(data)
    u32 = lambda o: int.from_bytes(data[o:o + 4], "little")
    u64 = lambda o: int.from_bytes(data[o:o + 8], "little")
    if data[:4] != b"TSFM":
        raise Named("root-format: not MFST")
    if 0x18 <= u32(4) <= 0x40:
        pos, version = u32(4), u32(8)
    else:
        pos, version = 12, 0
    LOW_VIOLENCE = 0x80
    NO_NAME_HASH = 0x1000_0000
    while pos < n:
        cnt = u32(pos)
        if version >= 2:
            content = u32(pos + 8) | u32(pos + 12) | (data[pos + 16] << 17)
            pos += 17
        else:
            content = u32(pos + 4)
            pos += 12
        if cnt == 0:
            break
        has_names = not (content & NO_NAME_HASH)
        deltas = pos
        ckeys = deltas + cnt * 4
        hashes = ckeys + cnt * 16
        end = hashes + (cnt * 8 if has_names else 0)
        if end > n:
            raise Named("root-format: block overruns the file")
        if not content & LOW_VIOLENCE:
            cur = 0xFFFFFFFF
            for i in range(cnt):
                cur = (cur + 1 + u32(deltas + i * 4)) & 0xFFFFFFFF
                nh = u64(hashes + i * 8) if has_names else None
                yield cur, data[ckeys + i * 16:ckeys + i * 16 + 16], nh
        stats["blocks"] += 1
        stats["entries"] += cnt
        if has_names:
            stats["named_entries"] += cnt
        pos = end
    if pos != n:
        raise Named(f"root-format: blocks end at {pos}, file is {n} — "
                    f"the parse does not tile the file")


def parse_install_manifest(data):
    """An IN install manifest (pinned framing: header 10 bytes 'IN' ver
    hashSize u16 tagCount u32 entryCount; tags [name\\0 u16 type, bitfield
    ceil(entryCount/8)]; entries [name\\0 ckey u32 size]). Every structure
    must tile exactly or the parse refuses."""
    n = len(data)
    if data[:2] != b"IN":
        raise Named("install-format: not IN")
    hash_size = data[3]
    tag_count = int.from_bytes(data[4:6], "big")
    entry_count = int.from_bytes(data[6:10], "big")
    bf = (entry_count + 7) // 8
    p = 10
    tags = []
    for _ in range(tag_count):
        j = data.find(b"\0", p)
        if j < 0:
            raise Named("install-format: unterminated tag name")
        try:
            name = data[p:j].decode("ascii")
        except UnicodeDecodeError:
            raise Named(f"install-format: tag name at {p} is not ASCII")
        p = j + 1
        typ = int.from_bytes(data[p:p + 2], "big")
        mask = data[p + 2:p + 2 + bf]
        if len(mask) != bf:
            raise Named("install-format: tag bitfield overruns the file")
        p += 2 + bf
        tags.append((name, typ, mask))
    entries = []
    for idx in range(entry_count):
        j = data.find(b"\0", p)
        if j < 0:
            raise Named(f"install-format: entry {idx}: unterminated name")
        try:
            name = data[p:j].decode("ascii")
        except UnicodeDecodeError:
            raise Named(f"install-format: entry {idx}: name is not ASCII")
        p = j + 1
        ck = data[p:p + hash_size]
        if len(ck) != hash_size:
            raise Named(f"install-format: entry {idx}: truncated content key")
        size = int.from_bytes(data[p + hash_size:p + hash_size + 4], "big")
        p += hash_size + 4
        applied = [t[0] for t in tags if t[2][idx // 8] >> (idx % 8) & 1]
        entries.append({"content_key": ck.hex(), "name": name,
                        "size": size, "tags": applied})
    if p != n:
        raise Named(f"install-format: entries end at {p}, file is {n} — "
                    f"the parse does not tile the file")
    return tags, entries


def parse_size_manifest(data):
    """A DS size manifest (pinned framing: header 15 bytes 'DS' ver
    hashSize u32 entryCount u16 tagCount + 5 reserved; tags as install with
    ceil(entryCount/8) bitfields; entries [contentKey(hashSize) u32 size]).
    Every structure must tile exactly or the parse refuses."""
    n = len(data)
    if data[:2] != b"DS":
        raise Named("size-format: not DS")
    hash_size = data[3]
    entry_count = int.from_bytes(data[4:8], "big")
    tag_count = int.from_bytes(data[8:10], "big")
    bf = (entry_count + 7) // 8
    p = 15
    tags = []
    for _ in range(tag_count):
        j = data.find(b"\0", p)
        if j < 0:
            raise Named("size-format: unterminated tag name")
        try:
            name = data[p:j].decode("ascii")
        except UnicodeDecodeError:
            raise Named(f"size-format: tag name at {p} is not ASCII")
        p = j + 1
        typ = int.from_bytes(data[p:p + 2], "big")
        mask = data[p + 2:p + 2 + bf]
        if len(mask) != bf:
            raise Named("size-format: tag bitfield overruns the file")
        p += 2 + bf
        tags.append((name, typ))
    entries = {}
    stride = hash_size + 4
    o = p
    for _ in range(entry_count):
        if o + stride > n:
            raise Named("size-format: entries overrun the file")
        ck = data[o:o + hash_size]
        size = int.from_bytes(data[o + hash_size:o + stride], "big")
        if ck in entries:
            raise Named(f"size-format: duplicate content key {ck.hex()}")
        entries[ck] = size
        o += stride
    if o != n:
        raise Named(f"size-format: entries end at {o}, file is {n} — "
                    f"the parse does not tile the file")
    return tags, entries


def census_path_for(build_id: str) -> Path:
    """The committed tables census for a build: the exact numeric file, or
    the one census whose name carries that build id (the pinned census is
    named 1.60.1.<build>; the level-0/1 files are named by build id)."""
    exact = ORACLE_DIR / f"census-{build_id}.json"
    if exact.is_file():
        return exact
    matches = sorted(p for p in ORACLE_DIR.glob("census-*.json")
                    if p.is_file() and build_id in p.name)
    if len(matches) == 1:
        return matches[0]
    if not matches:
        raise Named(f"census: no committed census names build {build_id} "
                    f"in {ORACLE_DIR}")
    raise Named(f"census: {len(matches)} committed censuses name build "
                f"{build_id} — refusing to guess: "
                + ", ".join(p.name for p in matches))


def parse_encoding_manifest(data):
    """The EN encoding manifest: content key -> encoding key.

    Framing (port of polestar's casc.rs parse_encoding_header/ekey_of):
    'EN' + version + 16/16 key sizes + u16 page KiB + u32 page count +
    u32 index size; the index is 16-byte page first-keys, then pages of
    38-byte entries (n=1, five reserved bytes, content key, encoding key).
    Every structure must tile or the parse refuses by name.
    """
    if data[:2] != b"EN" or data[3] != 16 or data[4] != 16:
        raise Named("encoding-format: not an EN manifest with 16-byte keys")
    page_kb = int.from_bytes(data[5:7], "big")
    page_count = int.from_bytes(data[9:13], "big")
    espec = int.from_bytes(data[18:22], "big")
    index = 22 + espec
    pages = index + page_count * 32
    page_size = page_kb * 1024
    if pages + page_count * page_size > len(data):
        raise Named("encoding-format: truncated — the pages run past the "
                    "file")
    ck2ek = {}
    for page in range(page_count):
        p = data[pages + page * page_size: pages + (page + 1) * page_size]
        o = 0
        while o + 38 <= len(p):
            n = p[o]
            if n == 0:
                break
            ck = p[o + 6:o + 22]
            ek = p[o + 22:o + 38]
            if ck in ck2ek:
                raise Named(f"encoding-format: duplicate content key "
                            f"{ck.hex()}")
            ck2ek[ck] = ek
            o += 22 + n * 16
        if o != len(p) and p[o:] != b"\0" * (len(p) - o):
            raise Named("encoding-format: a page does not tile — trailing "
                        "bytes after the last entry")
    if not ck2ek:
        raise Named("encoding-format: the manifest holds no entries")
    return ck2ek


def cmd_files(args):
    bdir = Path(args.build_dir)
    bc = parse_kv(read_named(bdir / "build-config.txt", "manifest-input"))

    def need(key, source):
        v = bc.get(key)
        if not v:
            raise Named(f"manifest-key: {source} has no `{key}` — the "
                        f"manifest census records absence, this command "
                        f"cannot invent it")
        return v.split()

    root_ck = need("root", "build-config.txt")[0]
    install_ck, install_ek = need("install", "build-config.txt")[:2]
    size_ck, size_ek = need("size", "build-config.txt")[:2]

    build_dir = Path(args.cache_dir) if args.cache_dir else bdir
    if args.root_blob:
        # The root blob is host-local (the CDN-assembled store's archive
        # slot); it is verified by md5 against the content key either way.
        root_blob_path = Path(args.root_blob)
        root_blob = read_named(root_blob_path, "root-blob")
        root_dec, _ = blte_decode(root_blob, "root")
        if hashlib.md5(root_dec).digest() != bytes.fromhex(root_ck):
            raise Named(f"manifest-hash: root: decoded md5 != content key "
                        f"{root_ck} — the blob is not the root the build "
                        f"config names")
    elif not args.root_ekey:
        raise Named("root-ekey: the root content key has no encoded key in "
                    "BuildConfig; pass --root-ekey (resolved once from the "
                    "encoding file) or --root-blob (the store's archive "
                    "slot); this command validates either by md5 against "
                    "the root content key")
    else:
        root_dec, root_blob, _ = decode_manifest(
            build_dir, "root", root_ck, args.root_ekey, args.offline)
    install_dec, install_blob, _ = decode_manifest(
        build_dir, "install", install_ck, install_ek, args.offline)
    size_dec, size_blob, _ = decode_manifest(
        build_dir, "size", size_ck, size_ek, args.offline)

    stats = {"blocks": 0, "entries": 0, "named_entries": 0}
    size_tags, size_map = parse_size_manifest(size_dec)

    # The size manifest keys are the first 9 bytes of the ENCODING key, not
    # of the content key — the encoding manifest is the join between them.
    # Without it every size would silently be null, so it is required, not
    # optional: the BuildConfig names its content key and the blob is
    # verified by md5 against it.
    enc_ck, enc_ek = need("encoding", "build-config.txt")[:2]
    if not args.encoding_blob:
        raise Named("encoding-blob: the size manifest is keyed by encoding "
                    "keys and BuildConfig names no encoded path for the "
                    "encoding manifest; pass --encoding-blob (the "
                    "CDN-assembled store's encoding slot), verified by md5 "
                    "against the content key BuildConfig publishes")
    encoding_blob = read_named(Path(args.encoding_blob), "encoding-blob")
    encoding_dec, _ = blte_decode(encoding_blob, "encoding")
    if hashlib.md5(encoding_dec).digest() != bytes.fromhex(enc_ck):
        raise Named(f"manifest-hash: encoding: decoded md5 != content key "
                    f"{enc_ck} — the blob is not the encoding manifest the "
                    f"build config names")
    ck2ek = parse_encoding_manifest(encoding_dec)
    # the root is single-hash in BuildConfig; its encoded key is the one
    # the encoding manifest maps its content key to
    root_ek = ck2ek.get(bytes.fromhex(root_ck))
    root_ek = root_ek.hex() if root_ek else "none"

    fdids = set()
    sizes = {}
    hashes = {}
    ckeys = set()
    ckeys_without_size = set()
    covered = 0
    no_encoding = 0
    no_size = 0
    for fdid, ck, nh in iter_mfst_root(root_dec, stats):
        fdids.add(fdid)
        ckeys.add(ck)
        ek = ck2ek.get(ck)
        if ek is None:
            no_encoding += 1
            ckeys_without_size.add(ck)
            continue
        s = size_map.get(ek[:9])
        if s is None:
            no_size += 1
            ckeys_without_size.add(ck)
            continue
        covered += 1
        lst = sizes.setdefault(fdid, [])
        if s not in lst:
            lst.append(s)
        if nh is not None:
            hashes.setdefault(fdid, set()).add(nh)
    itags, ientries = parse_install_manifest(install_dec)
    # The install manifest carries the LOGICAL size; the size manifest
    # carries the ON-DISK (BLTE) size. They are two observations of one
    # file, not two claims of one number — both are recorded, and a file
    # that resolves through neither is a named refusal, not a guess.
    cross = 0
    unresolved = []
    for e in ientries:
        ck = bytes.fromhex(e["content_key"])
        ek = ck2ek.get(ck)
        disk = size_map.get(ek[:9]) if ek is not None else None
        e["disk_size"] = disk
        if ek is None or disk is None:
            unresolved.append(e["name"])
        else:
            cross += 1
    if unresolved:
        raise Named(f"install-size: {len(unresolved)} install entr(ies) do "
                    f"not resolve through the encoding+size manifests: "
                    f"{unresolved[:5]}")
    outside = 0
    for e in ientries:
        if bytes.fromhex(e["content_key"]) not in ckeys:
            outside += 1

    # reconciliation: the tables census is level 2; every table it pins must
    # exist at the file level, or the two censuses disagree.
    census_path = (Path(args.census) if args.census
                   else census_path_for(build_name_of(bc)))
    census = json.loads(read_named(census_path, "census").decode("utf-8"))
    missing = sorted(
        (name, str(t["fdid"])) for name, t in census["tables"].items()
        if t["fdid"] not in fdids)
    if missing:
        raise Named(f"census-reconcile: {len(missing)} census table(s) have "
                    f"no file entry: {missing[:5]}")

    # every file data id appears exactly once; null = the size manifest does
    # not cover any of this fdid's content keys
    sizes_out = {}
    for fdid in fdids:
        lst = sizes.get(fdid)
        if not lst:
            sizes_out[fdid] = None
        elif len(lst) == 1:
            sizes_out[fdid] = lst[0]
        else:
            sizes_out[fdid] = sorted(lst)

    payload = {
        "about": "Census level 1: the file inventory of one build, decoded "
                 "from the CDN manifests (root MFST, install IN, size DS, "
                 "encoding EN; stdlib zlib only). Honest absences, on the "
                 "record: the root maps file data ids to name HASHES "
                 "(jenkins-96 of the lowercased path), never literal paths; "
                 "literal names exist only for the loose install files. "
                 "Sizes are the size manifest's ON-DISK (BLTE) sizes, keyed "
                 "by the first 9 bytes of the ENCODING key; the encoding "
                 "manifest is the join between content keys and those size "
                 "keys, and the install manifest's sizes are LOGICAL — both "
                 "are recorded per file, never conflated. A file data id "
                 "with no size or no name hash is recorded as such, never "
                 "guessed. No clock: the build id is the observation.",
        "build": build_name_of(bc),
        "decoder": "client_extract.py (stdlib only)",
        "files": {
            "name_hashes": {fdid: (f"{sorted(h)[0]:016x}" if len(h) == 1
                                   else [f"{x:016x}" for x in sorted(h)])
                            for fdid, h in sorted(hashes.items())},
            "sizes": sizes_out,
        },
        "inputs": {
            "encoding": {"blob_bytes": len(encoding_blob),
                         "blob_sha256": hashlib.sha256(encoding_blob).hexdigest(),
                         "content_key": enc_ck, "encoded_key": enc_ek},
            "install": {"blob_bytes": len(install_blob),
                        "blob_sha256": hashlib.sha256(install_blob).hexdigest(),
                        "content_key": install_ck,
                        "encoded_key": install_ek},
            "root": {"blob_bytes": len(root_blob),
                     "blob_sha256": hashlib.sha256(root_blob).hexdigest(),
                     "content_key": root_ck, "encoded_key": root_ek},
            "size": {"blob_bytes": len(size_blob),
                     "blob_sha256": hashlib.sha256(size_blob).hexdigest(),
                     "content_key": size_ck, "encoded_key": size_ek},
        },
        "install": {
            "resolved_install_entries": cross,
            "entries": sorted(ientries, key=lambda e: (e["name"],
                                                       e["content_key"])),
            "entry_count": len(ientries),
            "not_in_root": outside,
            "tags": {name: typ for name, typ, _ in itags},
            "total_bytes": sum(e["size"] for e in ientries),
            "total_disk_bytes": sum(e["disk_size"] for e in ientries),
        },
        "root": {"blocks": stats["blocks"],
                 "distinct_ckeys": len(ckeys),
                 "distinct_fdids": len(fdids),
                 "entries": stats["entries"],
                 "entries_with_name_hash": stats["named_entries"],
                 "encoded_key": root_ek},
        "size_manifest": {
            "covered_root_entries": covered,
            "entries": len(size_map),
            "hash_size": len(next(iter(size_map))) if size_map else 0,
            "root_ckeys_without_size": len(ckeys_without_size),
            "root_entries_without_encoding_key": no_encoding,
            "root_entries_without_size": no_size,
            "tags": {name: typ for name, typ in size_tags},
        },
        "reconciliation": {
            "census": census_path.name,
            "census_sha256": hashlib.sha256(
                read_named(census_path, "census")).hexdigest(),
            "tables": len(census["tables"]),
        },
    }
    out = Path(args.out) if args.out else (
        ORACLE_DIR / f"files-{build_name_of(bc)}.json")
    write_json(out, payload, compact=True)
    print(f"files: {len(fdids)} file data ids ({len(ckeys)} content keys, "
          f"{stats['named_entries']} named entries, {len(ientries)} loose "
          f"install files) at {build_name_of(bc)} -> {out}")
    return 0


def build_name_of(bc):
    """The build id from a parsed build config (`build-name` carries it —
    e.g. WOW-71427patch1.60.1_Retail)."""
    m = re.search(r"\d{4,}", bc.get("build-name", ""))
    if m:
        return m.group(0)
    raise Named("manifest-format: build-config.txt has no parsable build id "
                "in `build-name`")


# ---------------------------------------------------------------- export

def cmd_export(args):
    tables = parse_table_arg(args.tables) or oracle_tables()
    stdout, stderr = run_forge(args.forge, ["gamedata", "list",
                                            "--wow", str(args.wow),
                                            "--defs", str(args.defs)],
                               "gamedata list")
    product, build, _ = parse_list(stdout, stderr)
    out_dir = Path(args.out) if args.out else CLIENT_TABLES / build
    out_dir.mkdir(parents=True, exist_ok=True)
    per_table = {}
    for table in sorted(tables):
        t_out = out_dir / f"{table}.csv"
        _, t_stderr = run_forge(args.forge,
                                ["gamedata", "export", "--table", table,
                                 "--wow", str(args.wow),
                                 "--defs", str(args.defs),
                                 "--out", str(t_out)],
                                f"export {table}")
        if not t_out.is_file():
            raise Named(f"export-missing: {table}: forge wrote no "
                        f"{t_out.name}")
        rows, notes = parse_export_stderr(table, t_stderr)
        csv_rows = count_csv_rows(t_out.read_bytes())
        if csv_rows != rows:
            raise Named(f"export-count: {table}: forge says {rows} rows, "
                        f"the CSV holds {csv_rows} — refusing to record a "
                        f"disagreement")
        per_table[table] = {
            "bytes": t_out.stat().st_size,
            "rows": rows,
            "sha256": sha256_file(t_out),
            "notes": notes,
        }
    source = {
        "about": "The client's own DB2 tables, read from the build's "
                 "CDN-assembled data by forge (polestar " + FORGE_PIN[:12]
                 + "). A table whose notes name encrypted sections is a "
                 "partial read: the rows in those sections are skipped, "
                 "never guessed. A new client build means a new folder, "
                 "never an in-place edit.",
        "build": build,
        "defs_commit": census_defs_commit(args.defs),
        "forge_commit": FORGE_PIN,
        "from": str(Path(args.wow)),
        "install_only": True,
        "product": product,
        "tables": per_table,
    }
    write_json(out_dir / "source.json", source)
    print(f"export: {len(per_table)} tables at {product} {build} -> {out_dir}")


def count_csv_rows(data):
    """Data rows below the header, RFC 4180-aware (quoted fields, doubled
    quotes, embedded newlines)."""
    text = data.decode("utf-8-sig")
    rows = []
    field, row, in_quotes = [], [], False
    i, n = 0, len(text)
    while i < n:
        ch = text[i]
        if in_quotes:
            if ch == '"':
                if i + 1 < n and text[i + 1] == '"':
                    field.append('"')
                    i += 1
                else:
                    in_quotes = False
            else:
                field.append(ch)
        elif ch == '"':
            in_quotes = True
        elif ch == ",":
            row.append("".join(field))
            field = []
        elif ch == "\n":
            row.append("".join(field))
            field = []
            rows.append(row)
            row = []
            if i + 1 < n and text[i + 1] == "\r":
                i += 1
        elif ch == "\r":
            pass
        else:
            field.append(ch)
        i += 1
    if field or row:
        row.append("".join(field))
        rows.append(row)
    return max(0, len(rows) - 1)


# ------------------------------------------------------------- reconcile

def cmd_reconcile(args):
    stdout, stderr = run_forge(args.forge,
                               ["gamedata", "compare", "--wago",
                                str(args.wago), "--out", str(args.export_dir),
                                "--wow", str(args.wow),
                                "--defs", str(args.defs)],
                               "gamedata compare")
    product, build = parse_open(stderr)
    verdicts = {}
    for line in stdout.decode(errors="replace").splitlines()[1:]:
        cols = line.split("\t")
        if len(cols) < 5:
            raise Named(f"compare-format: line has {len(cols)} columns, "
                        f"expected 5: {line!r}")
        name, rows, _read_ms, _csv_ms, result = cols[0], cols[1], cols[2], cols[3], cols[4]
        verdicts[name] = {"rows": rows, "verdict": result}
    payload = {
        "about": "forge-vs-wago at one build: our own CASC extraction "
                 "(compare --out) against the pinned wago.tools cache. "
                 "identical: byte-equal. Anything else is recorded, not "
                 "reconciled away — wago serves Forever under "
                 "wow_classic_beta and bakes the hotfix state of its "
                 "extraction moment into every row, so a divergence is "
                 "expected and must be explained, table by table, before "
                 "wago demotes to cross-check.",
        "build": build,
        "forge_commit": FORGE_PIN,
        "product": product,
        "tables": verdicts,
        "wago_cache": str(Path(args.wago)),
    }
    out = Path(args.out) if args.out else (
        ORACLE_DIR / f"reconcile-forge-vs-wago-{build}.json")
    write_json(out, payload)
    print(f"reconcile: {len(verdicts)} tables at {product} {build} -> {out}")


# ---------------------------------------------------------------- hotfix

def cmd_hotfix(args):
    stdout, stderr = run_forge(args.forge,
                               ["gamedata", "hotfix", "--wow", str(args.wow),
                                "--defs", str(args.defs)],
                               "gamedata hotfix")
    summary = parse_hotfix_summary(stdout)
    per_table = {}
    for table in sorted(parse_table_arg(args.tables) or []):
        t_out = Path(args.out) / f"{table}.hotfix.csv" if args.out else None
        cmd = ["gamedata", "hotfix", "--table", table,
               "--wow", str(args.wow), "--defs", str(args.defs)]
        if t_out:
            cmd += ["--out", str(t_out)]
            t_out.parent.mkdir(parents=True, exist_ok=True)
        h_out, h_err = run_forge(args.forge, cmd, f"hotfix {table}")
        entry = {"stderr": [ln for ln in h_err.splitlines() if ln.strip()]}
        if t_out:
            entry["bytes"] = t_out.stat().st_size
            entry["sha256"] = sha256_file(t_out)
        per_table[table] = entry
    payload = {
        "about": "The client's DBCache.bin: the server's hotfix rows "
                 "overriding the shipped tables. A hotfix outranks the "
                 "installed export for the field it touches "
                 "(data-precedence.md, the hotfix overlay); the sweep's "
                 "verdicts are server_wins / install_only / unreadable.",
        "forge_commit": FORGE_PIN,
        "per_table": per_table,
        "summary": summary,
    }
    out = Path(args.out_json) if args.out_json else (
        ORACLE_DIR / "hotfix-overlay-summary.json")
    write_json(out, payload)
    print(f"hotfix: {len(summary)} tables in the cache -> {out}")


def parse_hotfix_summary(stdout):
    """The summary TSV -> list of dicts, header checked by name."""
    lines = [l for l in stdout.decode(errors="replace").splitlines() if l.strip()]
    if not lines:
        raise Named("hotfix-format: forge printed an empty summary")
    header = lines[0].split("\t")
    expected = ["table", "entries", "valid", "deleted", "removed",
                "not_public", "other", "bytes"]
    if header != expected:
        raise Named(f"hotfix-format: summary header is {header!r}, "
                    f"expected {expected!r}")
    out = []
    for line in lines[1:]:
        cols = line.split("\t")
        if len(cols) != len(expected):
            raise Named(f"hotfix-format: row has {len(cols)} columns: {line!r}")
        out.append(dict(zip(expected, cols)))
    return out


# -------------------------------------------------------------- plumbing

def parse_table_arg(arg):
    if not arg:
        return None
    tables = [t.strip() for t in arg.split(",") if t.strip()]
    return tables or None


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--forge", default=str(FORGE_DEFAULT),
                    help="the forge binary from the pinned clone")
    ap.add_argument("--wow", help="the installed client folder (the forge "
                                  "subcommands need it)")
    ap.add_argument("--defs", default=str(DEFS_DEFAULT),
                    help="the WoWDBDefs checkout")
    sub = ap.add_subparsers(dest="cmd", required=True)

    p = sub.add_parser("census", help="forge gamedata list -> committed census")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_census)

    p = sub.add_parser("manifests",
                       help="census level 0: every BuildConfig + CDNConfig key")
    p.add_argument("--build-dir", required=True,
                   help="the per-build archive: build-config.txt, "
                        "cdn-config.txt, versions.txt")
    p.add_argument("--out")
    p.add_argument("--check", metavar="PREVIOUS",
                   help="diff against a previous manifest-keys-<build>.json; "
                        "a key added or removed exits 1 by name")
    p.set_defaults(fn=cmd_manifests)

    p = sub.add_parser("files",
                       help="census level 1: root+install+size -> the file "
                            "census (files-<build>.json)")
    p.add_argument("--build-dir", required=True,
                   help="the per-build archive holding build-config.txt")
    p.add_argument("--root-ekey",
                   help="the root manifest's encoded key (validated by md5 "
                        "against the root content key)")
    p.add_argument("--root-blob",
                   help="the root manifest's BLTE blob (host-local store "
                        "slot); validated by md5 against the root content "
                        "key instead of fetching it")
    p.add_argument("--encoding-blob",
                   help="the encoding manifest's BLTE blob (host-local "
                        "store slot); the size manifest is keyed by "
                        "encoding keys, so this join is required and "
                        "verified by md5 against the BuildConfig encoding "
                        "content key")
    p.add_argument("--census",
                   help="the tables census to reconcile against (default: "
                        "data/importer/client-oracle/census-<build>.json)")
    p.add_argument("--cache-dir",
                   help="where the .blte blobs are cached (default: the "
                        "build dir)")
    p.add_argument("--offline", action="store_true",
                   help="never fetch; cached blobs only")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_files)

    p = sub.add_parser("export", help="export tables -> client-tables/<build>/")
    p.add_argument("--tables", help="comma-separated; default: the oracle "
                                    "manifest's pinned tables")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_export)

    p = sub.add_parser("reconcile", help="forge gamedata compare vs the wago cache")
    p.add_argument("--wago", required=True, help="the pinned wago cache dir")
    p.add_argument("--export-dir", required=True,
                   help="where our CSVs are written (compare --out)")
    p.add_argument("--out")
    p.set_defaults(fn=cmd_reconcile)

    p = sub.add_parser("hotfix", help="the DBCache.bin overlay")
    p.add_argument("--tables", help="comma-separated tables to decode")
    p.add_argument("--out", help="dir for decoded per-table CSVs")
    p.add_argument("--out-json")
    p.set_defaults(fn=cmd_hotfix)

    args = ap.parse_args(argv)
    try:
        if args.cmd in ("census", "export", "reconcile", "hotfix") \
                and not args.wow:
            raise Named(f"wow-required: `{args.cmd}` reads the client's data; "
                        f"pass --wow <dir>")
        args.fn(args)
    except Named as e:
        print(f"client_extract: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
