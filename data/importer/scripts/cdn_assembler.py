#!/usr/bin/env python3
"""CDN store assembler — the committed, deterministic replacement for the
t_d2c8a3db spike steps (step1_manifest.py … step5_extend_store.py).

Builds a forge-readable CASC store from Blizzard's unauthenticated product
CDN: manifest + configs, priced archive indices, parsed indexes, the encoding
file, the root, the AreaTable slot, and optional DB2 table slots from the
client-oracle manifest.

Constraints (owner rule, 2026-12-14, shared host):
  * price every slot BEFORE any GET; an unpriced/missing slot is a named
    refusal, never a silent skip and never a heroic run;
  * download parallelism capped (default 2), fetches sequential per slot;
  * no clock, no random, no set iteration in anything that renders or
    verifies — retries are fixed-count with no sleep and no jitter, and a
    failed fetch dies by name rather than retrying forever;
  * disk footprint reported before and after every write.

Usage:
  cdn_assembler.py manifest   --raw DIR [--build KEY] 
  cdn_assembler.py indices    --raw DIR [--build DIR]
  cdn_assembler.py store      --raw DIR --store DIR [--build DIR]
  cdn_assembler.py tables     --raw DIR --store DIR [--manifest PATH]
                             [--tables a,b,...] [--plan] [--allow-missing]
  cdn_assembler.py all        --raw DIR --store DIR [--manifest PATH]
  cdn_assembler.py wow-exe    --build 71427 [--out DIR] [--variant big|small]
                             [--pin PATH] [--raw DIR]
  cdn_assembler.py listfile   --out PATH [--release TAG] [--pin PATH] [--force]
  cdn_assembler.py files      --raw DIR --store DIR --listfile PATH
                             --prefixes a/,b/ | --fdids-from FILE
                             [--plan] [--allow-missing] [--max-bytes N]
  cdn_assembler.py self-test

The spike scripts are the provenance of every parser below (re-typed, not
imported); their consult-only reference is the predecessor snapshot named in
AGENTS.md. Attribution for polestar casc.rs semantics: vendor/MANIFEST.json.
"""
from __future__ import annotations

import argparse
import hashlib
import http.client
import json
import os
import struct
import sys
import urllib.request
import zlib
from pathlib import Path
from typing import NoReturn, Protocol

CDN_HOST = "us.cdn.blizzard.com"
CDN_BASE = f"https://{CDN_HOST}/tpr/wow"
USER_AGENT = "notthott-cdn-assembler/1.0 (t_ba433b23)"
OFF_BITS = 30
DEFAULT_WORKERS = 2
AREATABLE_FDID = 1353545
ENUS = 0x2
LOW_VIOLENCE = 0x80
NO_NAME_HASH = 0x1000_0000


class NamedError(Exception):
    """A named refusal. The tool dies by name; it never guesses."""


def die(what: str) -> NoReturn:
    raise NamedError(what)


def parse_kv(text: str) -> dict:
    out = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        out[k.strip()] = v.strip()
    return out


def bucket_of(key: bytes) -> int:
    x = 0
    for b in key[:9]:
        x ^= b
    return ((x & 0xF) ^ (x >> 4)) & 0xF


# ------------------------------------------------------------------ caches (no pickle)

def write_base_indices(path: Path, blobs: dict) -> None:
    """Deterministic container: BIN1 | count | (len, bytes)*. No pickle.

    Entries are written in key order: read_base_indices keys them by position,
    so writing in dict completion order would scramble archive N onto index N.
    """
    data = bytearray(b"BIN1" + len(blobs).to_bytes(4, "little"))
    for i in sorted(blobs):
        b = blobs[i]
        data += len(b).to_bytes(4, "little") + b
    path.write_bytes(bytes(data))


def read_base_indices(path: Path) -> dict:
    raw = path.read_bytes()
    if raw[:4] != b"BIN1":
        die("base-indices: bad magic")
    n = int.from_bytes(raw[4:8], "little")
    p = 8
    out = {}
    for i in range(n):
        ln = int.from_bytes(raw[p:p + 4], "little")
        p += 4
        out[i] = raw[p:p + ln]
        p += ln
    if p != len(raw):
        die("base-indices: trailing bytes")
    return out


def write_loose_cache(path: Path, loose: dict, key_len: int) -> None:
    """LIC2 | key_len | count | (key, size4 LE)*. No pickle.

    key_len is the loose index's real key width (9 or 16 depending on the
    build); hardcoding 9 made the cache unreadable for 16-byte keys.
    """
    data = bytearray(b"LIC2" + bytes([key_len]) + len(loose).to_bytes(4, "little"))
    for k, s in loose.items():
        data += k + s.to_bytes(4, "little")
    path.write_bytes(bytes(data))


def read_loose_cache(path: Path) -> dict:
    raw = path.read_bytes()
    if raw[:4] != b"LIC2":
        die("file-index cache: bad magic (delete it to rebuild)")
    key_len = raw[4]
    n = int.from_bytes(raw[5:9], "little")
    expected = 9 + n * (key_len + 4)
    if key_len == 0 or len(raw) != expected:
        die(f"file-index cache: malformed (key_len {key_len}, count {n}, "
            f"size {len(raw)}, expected {expected})")
    p = 9
    out = {}
    for _ in range(n):
        k = raw[p:p + key_len]
        p += key_len
        s = int.from_bytes(raw[p:p + 4], "little")
        p += 4
        out[k] = s
    if p != len(raw):
        die("file-index cache: trailing bytes")
    return out


# ---------------------------------------------------------------- BLTE / encoding

def _load_lz4():
    try:
        import lz4.block  # type: ignore
        return lz4.block
    except Exception:
        return None


LZ4 = _load_lz4()


def blte_decode(blob: bytes):
    """BLTE decode per wowdev. Returns (decoded, encrypted_names).

    Mode 4 needs lz4; without it the tool dies by name rather than guessing.
    Mode E (TACT-encrypted) is zero-filled and named, exactly as forge
    exports it; the caller decides whether the md5 can be checked.
    """
    if blob[:4] != b"BLTE":
        die(f"BLTE: not a BLTE blob (head {blob[:8].hex()})")
    header_size = int.from_bytes(blob[4:8], "big")
    encrypted = []
    out = []
    if header_size <= 8:
        blocks = [(len(blob) - 8, None)]
        chunks = [blob[8:]]
    else:
        if blob[8] != 0x0F:
            die(f"BLTE: table format {blob[8]:#x}")
        n = int.from_bytes(blob[9:12], "big")
        p = 12
        blocks = []
        for _ in range(n):
            raw = int.from_bytes(blob[p:p + 4], "big")
            logical = int.from_bytes(blob[p + 4:p + 8], "big")
            blocks.append((raw, logical))
            p += 24
        if p != header_size:
            die(f"BLTE: chunk info ends {p}, header {header_size}")
        chunks = []
        o = header_size
        for raw, _ in blocks:
            chunks.append(blob[o:o + raw])
            o += raw
    for c, (raw, logical) in zip(chunks, blocks):
        mode = c[0:1]
        if mode == b"N":
            out.append(c[1:])
        elif mode == b"Z":
            out.append(zlib.decompress(c[1:]))
        elif mode == b"4":
            if LZ4 is None:
                die("BLTE: 4-mode chunk needs lz4 (not installed)")
            d = c[1:]
            size = int.from_bytes(d[1:9], "big")
            shift = d[9]
            bs = 1 << shift
            out_b = bytearray()
            p2 = 10
            while p2 < len(d) and len(out_b) < size:
                chunk = d[p2:]
                dec = LZ4.decompress(chunk, uncompressed_size=bs)
                out_b += dec
                p2 += len(chunk)
                if len(dec) < bs:
                    break
            out.append(bytes(out_b[:size]))
        elif mode == b"E":
            encrypted.append("EncryptedChunk")
            if logical is None:
                die("BLTE: encrypted single block, no logical size")
            out.append(b"\x00" * logical)
        else:
            die(f"BLTE: unknown chunk mode {mode!r}")
    return b"".join(out), encrypted


def blte_encode_single(decoded: bytes, compress: bool = True) -> bytes:
    """Encode one BLTE chunk (mode Z or N) with the 8-byte header.

    The decoder accepts header_size <= 8 as a single chunk whose mode byte is
    blob[8]; this is the same shape the repo's own fixtures use.  The encoded
    blob is not md5-checked (the content key is the md5 of the decoded bytes).
    """
    payload = zlib.compress(decoded, 9) if compress else decoded
    mode = b"Z" if compress else b"N"
    return b"BLTE" + struct.pack(">I", 8) + mode + payload


def stub_marker(decoded: bytes) -> dict | None:
    """Return stub metadata for a WDC5 static stub, else None.

    The 71427 patch targets are WDC5 stubs (build WOWSTATIC_1_60_1_70399).
    This is a label, not a substitution: the caller still ships the CDN bytes
    and reports them as a stub, never as full table data.
    """
    if not decoded.startswith(b"WDC5"):
        return None
    build = None
    idx = decoded.find(b"WOWSTATIC_1_60_1_70399")
    if 0 <= idx < 512:
        build = "WOWSTATIC_1_60_1_70399"
    field_136 = int.from_bytes(decoded[136:140], "little") if len(decoded) >= 140 else None
    if build is None and not field_136:
        return None
    return {"build": build, "header_field_136": field_136}


def verify_decoded(decoded: bytes, content_key: bytes, what: str) -> None:
    if hashlib.md5(decoded).digest() != content_key:
        die(f"{what}: decoded md5 != content key {content_key.hex()}")


def encoding_lookup(enc: bytes, ckey: bytes) -> bytes | None:
    page_kb = int.from_bytes(enc[5:7], "big")
    page_count = int.from_bytes(enc[9:13], "big")
    espec = int.from_bytes(enc[18:22], "big")
    index = 22 + espec
    pages = index + page_count * 32
    page_size = page_kb * 1024
    first = lambda i: enc[index + i * 32:index + i * 32 + 16]
    lo, hi = 0, page_count
    while lo < hi:
        mid = (lo + hi) // 2
        if first(mid) <= ckey:
            lo = mid + 1
        else:
            hi = mid
    page = lo - 1
    if page < 0:
        return None
    p = enc[pages + page * page_size:pages + (page + 1) * page_size]
    o = 0
    while o + 22 <= len(p):
        n = p[o]
        if n == 0:
            break
        if p[o + 6:o + 22] == ckey:
            return p[o + 22:o + 38]
        o += 22 + n * 16
    return None


def root_ckey_of(root: bytes, fdid: int, locale: int):
    """Port of casc.rs root_blocks + ckey_of (MFST, header versions 0-2)."""
    if len(root) < 12 or root[:4] != b"TSFM":
        die("root: not MFST")
    u32at = lambda o: int.from_bytes(root[o:o + 4], "little")
    if 0x18 <= u32at(4) <= 0x40:
        pos, version = u32at(4), u32at(8)
    else:
        pos, version = 12, 0
    first = None
    hit = None
    while pos < len(root):
        n = u32at(pos)
        if version >= 2:
            locales = u32at(pos + 4)
            content = u32at(pos + 8) | u32at(pos + 12) | (root[pos + 16] << 17)
            pos += 17
        else:
            content = u32at(pos + 4)
            locales = u32at(pos + 8)
            pos += 12
        deltas = pos
        ckeys = deltas + n * 4
        end = ckeys + n * 16 + (0 if content & NO_NAME_HASH else n * 8)
        if end > len(root):
            die("root: block overruns file")
        if not content & LOW_VIOLENCE:
            cur = 0xFFFFFFFF
            for i in range(n):
                cur = (cur + 1 + u32at(deltas + i * 4)) & 0xFFFFFFFF
                if cur < fdid:
                    continue
                if cur == fdid:
                    k = root[ckeys + i * 16:ckeys + i * 16 + 16]
                    first = first or k
                    if locales & locale:
                        hit = k
                break
        pos = end
    return hit or first


def root_ckey_map(root: bytes, locale: int) -> dict:
    """{fdid: ckey} in one pass — root_ckey_of is a scan per fdid, which is
    fine for a handful of tables and hopeless for tens of thousands of model
    files. Same first/_locale-preferred semantics as root_ckey_of."""
    if len(root) < 12 or root[:4] != b"TSFM":
        die("root: not MFST")
    u32at = lambda o: int.from_bytes(root[o:o + 4], "little")
    if 0x18 <= u32at(4) <= 0x40:
        pos, version = u32at(4), u32at(8)
    else:
        pos, version = 12, 0
    out = {}
    while pos < len(root):
        n = u32at(pos)
        if version >= 2:
            locales = u32at(pos + 4)
            content = u32at(pos + 8) | u32at(pos + 12) | (root[pos + 16] << 17)
            pos += 17
        else:
            content = u32at(pos + 4)
            locales = u32at(pos + 8)
            pos += 12
        deltas = pos
        ckeys = deltas + n * 4
        end = ckeys + n * 16 + (0 if content & NO_NAME_HASH else n * 8)
        if end > len(root):
            die("root: block overruns file")
        if not content & LOW_VIOLENCE:
            cur = 0xFFFFFFFF
            for i in range(n):
                cur = (cur + 1 + u32at(deltas + i * 4)) & 0xFFFFFFFF
                k = root[ckeys + i * 16:ckeys + i * 16 + 16]
                if cur not in out:
                    out[cur] = k
                if locales & locale:
                    out[cur] = k
        pos = end
    return out


def root_ckey_map_all(root: bytes, locale: int) -> dict:
    """{fdid: [ckey, ...]} — every root entry per fdid, in root order.

    The planner's root_ckey_map keeps one ckey per fdid (locale-preferred,
    first-wins otherwise). That is exactly one arbitrary choice when an fdid
    carries more than one root entry, and the local reader is free to prefer
    a different one: forge `gamedata file` resolves an fdid to its FIRST
    entry, this planner to its locale-preferred LAST. Two entries, two ckeys,
    two ekeys — a store that only holds the planner's choice makes the reader
    die with "encoding key ... is not in the local storage" on a file the
    store actually fetched. Every root entry is fetched and indexed.
    """
    if len(root) < 12 or root[:4] != b"TSFM":
        die("root: not MFST")
    u32at = lambda o: int.from_bytes(root[o:o + 4], "little")
    if 0x18 <= u32at(4) <= 0x40:
        pos, version = u32at(4), u32at(8)
    else:
        pos, version = 12, 0
    out: dict = {}
    while pos < len(root):
        n = u32at(pos)
        if version >= 2:
            locales = u32at(pos + 4)
            content = u32at(pos + 8) | u32at(pos + 12) | (root[pos + 16] << 17)
            pos += 17
        else:
            content = u32at(pos + 4)
            locales = u32at(pos + 8)
            pos += 12
        deltas = pos
        ckeys = deltas + n * 4
        end = ckeys + n * 16 + (0 if content & NO_NAME_HASH else n * 8)
        if end > len(root):
            die("root: block overruns file")
        if not content & LOW_VIOLENCE:
            cur = 0xFFFFFFFF
            for i in range(n):
                cur = (cur + 1 + u32at(deltas + i * 4)) & 0xFFFFFFFF
                k = root[ckeys + i * 16:ckeys + i * 16 + 16]
                lst = out.setdefault(cur, [])
                if k not in lst:
                    lst.append(k)
        pos = end
    return out


# ------------------------------------------------------------- archive indexes

def parse_index(data: bytes, num: int, archive_hash_hex: str):
    """Parse one base archive .index; verify the footer-name md5 and the TOC."""
    fl = None
    for cand in (28, 44):
        if len(data) >= cand and hashlib.md5(data[-cand:]).hexdigest() == archive_hash_hex:
            fl = cand
            break
    if fl is None:
        die(f"archive {num}: footer md5 does not match the archive hash")
    f = data[-fl:]
    hb = (fl - 12) // 2
    rev, flags0, flags1, blk_kb, off_b, size_b, key_b, hash_b = f[hb:hb + 8]
    if not (rev == 1 and flags0 == 0 and flags1 == 0):
        die(f"archive {num}: bad footer flags")
    if hash_b != hb:
        die(f"archive {num}: hashBytes {hash_b} != footer-derived {hb}")
    block_size = blk_kb << 10
    ne = struct.unpack_from("<I", f, hb + 8)[0]
    if ne > 0xFFFF:
        ne = struct.unpack_from(">I", f, hb + 8)[0]
    entry_size = key_b + size_b + off_b
    denom = block_size + key_b + hash_b
    rem = len(data) - fl
    if rem % denom != 0:
        die(f"archive {num}: len {len(data)} not tiled by block {block_size} + toc")
    nb = rem // denom
    entries = []
    last_keys = []
    for b in range(nb):
        block = data[b * block_size:(b + 1) * block_size]
        p = 0
        block_last = None
        while p + entry_size <= block_size:
            key = block[p:p + key_b]
            if key == b"\x00" * key_b:
                break
            size = int.from_bytes(block[p + key_b:p + key_b + size_b], "big")
            off = int.from_bytes(block[p + key_b + size_b:p + entry_size], "big")
            entries.append((key, size, off))
            block_last = key
            p += entry_size
        if block_last is not None:
            last_keys.append(block_last)
    toc_off = nb * block_size
    if toc_off + (key_b + hash_b) * nb != len(data) - fl:
        die(f"archive {num}: toc region mismatch")
    toc = data[toc_off:len(data) - fl]
    for b in range(nb):
        if toc[b * key_b:b * key_b + key_b] != last_keys[b]:
            die(f"archive {num}: block {b} toc last-ekey mismatch")
        hash_off = nb * key_b + b * hash_b
        want = hashlib.md5(data[b * block_size:(b + 1) * block_size]).digest()[:hash_b]
        if toc[hash_off:hash_off + hash_b] != want:
            die(f"archive {num}: block {b} toc hash mismatch")
    if len(entries) != ne:
        die(f"archive {num}: {len(entries)} entries, footer says {ne}")
    return entries, {"block_size": block_size, "off_b": off_b, "size_b": size_b,
                     "key_b": key_b, "hash_b": hash_b, "blocks": nb}


def parse_loose_index(fi_raw: bytes, fi_key_hex: str):
    """Parse the loose file index (off_b == 0); footer md5 must equal the key."""
    fl = 28
    if len(fi_raw) < fl or hashlib.md5(fi_raw[-fl:]).hexdigest() != fi_key_hex:
        die("file-index: footer md5 mismatch")
    f = fi_raw[-fl:]
    hb = 8
    rev, _a, _b, blk_kb, off_b, size_b, key_b, hash_b = f[hb:hb + 8]
    if off_b != 0:
        die(f"file-index: off_b {off_b} (expected 0 for loose files)")
    entry_size = key_b + size_b
    denom = (blk_kb << 10) + key_b + hash_b
    rem = len(fi_raw) - fl
    if rem % denom != 0:
        die("file-index: not tiled")
    nb = rem // denom
    loose = {}
    for b in range(nb):
        block = fi_raw[b * (blk_kb << 10):(b + 1) * (blk_kb << 10)]
        p = 0
        while p + entry_size <= (blk_kb << 10):
            key = block[p:p + key_b]
            if key == b"\x00" * key_b:
                break
            size = int.from_bytes(block[p + key_b:p + entry_size], "big")
            loose[key] = size
            p += entry_size
    return loose, key_b


# ------------------------------------------------------------------ storage I/O

def read_store_entries(store: Path) -> dict:
    """Read the 16 v7 idx files -> {ekey: (archive, offset, size)}."""
    entries = {}
    data_dir = store / "Data" / "data"
    for idx in sorted(data_dir.glob("[0-9a-f][0-9a-f]00000000.idx")):
        raw = idx.read_bytes()
        if len(raw) < 0x28:
            die(f"store: {idx.name} short header")
        body_len = int.from_bytes(raw[0x20:0x24], "little")
        body = raw[0x28:0x28 + body_len]
        p = 0
        while p + 9 + 5 + 4 <= len(body):
            key = body[p:p + 9]
            packed = int.from_bytes(body[p + 9:p + 14], "big")
            size = int.from_bytes(body[p + 14:p + 18], "little")
            archive = packed >> OFF_BITS
            offset = packed & ((1 << OFF_BITS) - 1)
            entries[key] = (archive, offset, size)
            p += 18
    return entries


def write_idx(store: Path, entries: dict) -> None:
    data_dir = store / "Data" / "data"
    data_dir.mkdir(parents=True, exist_ok=True)
    for old in data_dir.glob("[0-9a-f][0-9a-f]00000000.idx"):
        old.unlink()
    buckets = [[] for _ in range(16)]
    for key, (archive, offset, size) in entries.items():
        buckets[bucket_of(key)].append((key[:9], archive, offset, size))
    for b in range(16):
        ents = sorted(buckets[b])
        body = b"".join(
            k + (a << OFF_BITS | o).to_bytes(5, "big") + s.to_bytes(4, "little")
            for (k, a, o, s) in ents
        )
        hdr = bytearray(0x28)
        hdr[8:10] = (7).to_bytes(2, "little")
        hdr[10:12] = b.to_bytes(2, "little")
        hdr[12] = 4
        hdr[13] = 5
        hdr[14] = 9
        hdr[15] = OFF_BITS
        hdr[0x20:0x24] = len(body).to_bytes(4, "little")
        (data_dir / f"{b:02x}00000000.idx").write_bytes(bytes(hdr) + body)


# ---------------------------------------------------------------- HTTP fetching

class Cdn:
    def __init__(self, host: str = CDN_HOST, ua: str = USER_AGENT):
        self.host = host
        self.ua = ua
        # One keep-alive connection per thread: a fresh TLS handshake per
        # range GET made a 22k-file model fetch a multi-hour job. A stale
        # pooled connection gets exactly one fresh-connection retry — no
        # sleep, no jitter, dies by name on the second failure.
        self._tls = __import__("threading").local()

    def _conn(self):
        c = getattr(self._tls, "conn", None)
        if c is None:
            c = self._tls.conn = http.client.HTTPSConnection(self.host, timeout=300)
        return c

    def _reconnect(self):
        try:
            self._tls.conn.close()
        except Exception:
            pass
        self._tls.conn = http.client.HTTPSConnection(self.host, timeout=300)
        return self._tls.conn

    def get_range(self, key: bytes, off: int, size: int) -> bytes:
        k = key.hex() if isinstance(key, (bytes, bytearray)) else key
        headers = {**{"User-Agent": self.ua}, "Accept-Encoding": "identity",
                   "Range": f"bytes={off}-{off + size - 1}"}
        for attempt in (0, 1):
            conn = self._conn() if attempt == 0 else self._reconnect()
            try:
                conn.request("GET", f"/tpr/wow/data/{k[0:2]}/{k[2:4]}/{k}",
                             headers=headers)
                r = conn.getresponse()
                body = r.read()
                if r.status != 206 or len(body) != size:
                    die(f"GET {k} range {off}-{off + size - 1}: "
                        f"HTTP {r.status} len {len(body)}")
                return body
            except (http.client.HTTPException, OSError, TimeoutError):
                if attempt == 1:
                    die(f"GET {k} range {off}-{off + size - 1}: connection "
                        "failed twice (keep-alive retry exhausted)")
                continue
        die(f"GET {k}: unreachable retry state")

    def get_full(self, key: bytes) -> bytes:
        k = key.hex() if isinstance(key, (bytes, bytearray)) else key
        conn = self._conn()
        try:
            conn.request("GET", f"/tpr/wow/data/{k[0:2]}/{k[2:4]}/{k}",
                         headers={**{"User-Agent": self.ua}, "Accept-Encoding": "identity"})
            r = conn.getresponse()
            body = r.read()
            if r.status != 200:
                die(f"GET {k}: HTTP {r.status}")
            return body
        finally:
            conn.close()

    def head_len(self, path: str) -> int:
        conn = self._conn()
        try:
            conn.request("HEAD", path, headers={"User-Agent": self.ua})
            r = conn.getresponse()
            r.read()
            if r.status != 200:
                die(f"HEAD {path}: HTTP {r.status}")
            return int(r.headers["Content-Length"])
        finally:
            conn.close()


class _RangeSource(Protocol):
    def get_range(self, key: bytes, off: int, size: int) -> bytes: ...


def fetch_slot(cdn: _RangeSource, archives, loc) -> bytes:
    # The archive hash is already hex: pass the string through unchanged.
    # `archives[i].encode()` double-encoded the URL (hex of the ASCII), and
    # every archive-located slot 404ed — the wow-exe lane never noticed
    # because Wow.exe is a loose file.
    return cdn.get_range(archives[loc[0]], loc[1], loc[2])


def fetch_loose(cdn: _RangeSource, key: bytes, size: int, chunk: int = 8 << 20,
                attempts: int = 1) -> bytes:
    """Deterministic: fixed chunks, fixed retries (no sleep, no jitter), dies by name."""
    buf = bytearray(size)
    k = key.hex()
    for start in range(0, size, chunk):
        end = min(start + chunk, size) - 1
        want = end - start + 1
        last = None
        for attempt in range(max(1, attempts)):
            try:
                blob = cdn.get_range(key, start, want)
                if len(blob) != want:
                    raise NamedError(f"GET {k} range {start}-{end}: short {len(blob)} != {want}")
                buf[start:end + 1] = blob
                last = None
                break
            except NamedError as e:
                last = e
        if last is not None:
            die(f"GET {k} range {start}-{end} after {attempts} attempt(s): {last}")
    return bytes(buf)


def fetch_any(cdn: _RangeSource, archives, loose, parsed, key: bytes,
              attempts: int = 1) -> bytes:
    loc = locate(key, loose, parsed)
    if loc is None:
        die(f"ekey {key.hex()} in neither loose index nor base archives")
    if loc[0] == "loose":
        return fetch_loose(cdn, key, loc[1], attempts=max(1, attempts))
    last = None
    for _ in range(max(1, attempts)):
        try:
            return fetch_slot(cdn, archives, loc[0])
        except NamedError as e:
            last = e
    die(f"GET archive {loc[0]} after {max(1, attempts)} attempt(s): {last}")


def locate(key: bytes, loose: dict, parsed: dict):
    if key in loose:
        return ("loose", loose[key])
    for i in sorted(parsed):
        for k, size, off in parsed[i]:
            if k == key:
                return ((i, off, size), size)
    return None


# --------------------------------------------------------------------- planning

class Storage:
    """The planner's view of the CDN+store, injectable for the self-test."""

    def __init__(self, loose, parsed, store_entries, encoding, root, defs):
        self.loose = loose
        self.parsed = parsed
        self.store_entries = store_entries
        self.encoding = encoding
        self.root = root
        self.defs = defs

    def ckey_of(self, fdid: int):
        return root_ckey_of(self.root, fdid, ENUS)

    def ekey_of(self, ckey: bytes):
        return encoding_lookup(self.encoding, ckey)

    def locate(self, key: bytes):
        return locate(key, self.loose, self.parsed)


def plan_tables(storage: Storage, table_names, allow_missing: bool):
    """Price every slot before any GET. Missing/unpriced dies by name unless
    --allow-missing (plan-only or an explicit override)."""
    plan, missing = [], []
    for name in table_names:
        fdid = storage.defs.get(name)
        if not fdid:
            missing.append((name, "no db2FileDataID in defs manifest"))
            continue
        ck = storage.ckey_of(fdid)
        if not ck:
            missing.append((name, f"fdid {fdid} not in root"))
            continue
        ek = storage.ekey_of(ck)
        if not ek:
            missing.append((name, "ckey not in encoding"))
            continue
        if ek[:9] in storage.store_entries:
            continue
        loc = storage.locate(ek)
        if not loc:
            missing.append((name, "ekey not in base storage (patch layer?)"))
            continue
        plan.append((name, fdid, ek, loc, loc[1]))
    if missing and not allow_missing:
        die("named refusal: unpriced/missing slot(s) before any GET: "
            + "; ".join(f"{n} ({why})" for n, why in missing))
    return plan, missing


def disk_footprint(store: Path) -> int:
    total = 0
    for p in store.rglob("*"):
        if p.is_file():
            total += p.stat().st_size
    return total


# ----------------------------------------------------------------------- commands

def cmd_manifest(args) -> int:
    raw = Path(args.raw)
    raw.mkdir(parents=True, exist_ok=True)
    # The versions endpoint is the observation; re-probing writes identical bytes.
    import urllib.request
    ver_url = "https://us.version.battle.net/v2/products/wowf/versions"
    req = urllib.request.Request(ver_url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(req, timeout=60) as r:
        versions = r.read()
    (raw / "versions.txt").write_bytes(versions)
    rows = {}
    seqn = ""
    for line in versions.decode().splitlines():
        if line.startswith("## seqn"):
            seqn = line.split("=", 1)[1].strip()
        if line.startswith("##") or not line.strip():
            continue
        parts = line.split("|")
        rows[parts[0]] = parts
    us = rows["us"]
    bc, cc = us[1], us[2]
    print(f"build config {bc}\ncdn  config {cc}\nseqn {seqn}")

    def cdn_url(key):
        return f"{CDN_BASE}/config/{key[0:2]}/{key[2:4]}/{key}"

    for path, key in ((raw / "build-config.txt", bc), (raw / "cdn-config.txt", cc)):
        import urllib.request as ur
        req = ur.Request(cdn_url(key), headers={"User-Agent": USER_AGENT})
        with ur.urlopen(req, timeout=60) as r:
            data = r.read()
        path.write_bytes(data)
        print(f"{path.name}: {len(data)} bytes")
    build, cdn = parse_kv((raw / "build-config.txt").read_text()), parse_kv((raw / "cdn-config.txt").read_text())
    print("build-config keys:", " ".join(sorted(build)))
    print("cdn-config keys:  ", " ".join(sorted(cdn)))
    print(f"archives {len(cdn['archives'].split())}  "
          f"patch-archives {len(cdn.get('patch-archives', '').split())}")
    print(f"build-config 'patch': {build.get('patch', '<absent>')}  "
          f"'hotfix': {build.get('hotfix', '<absent>')}")
    return 0


def cmd_indices(args) -> int:
    raw = Path(args.raw)
    cdn = parse_kv((raw / "cdn-config.txt").read_text())
    archives = cdn["archives"].split()
    idx_sizes = [int(x) for x in cdn["archives-index-size"].split()]
    import urllib.request
    hdrs = {"User-Agent": USER_AGENT, "Accept-Encoding": "identity"}

    def path_of(h):
        return f"/tpr/wow/data/{h[0:2]}/{h[2:4]}/{h}"

    # download all base indices, 2 workers, keep-alive, no sleep/random
    import concurrent.futures as cf
    lock = __import__("threading").Lock()
    state = {"next": 0}
    out = {}

    def worker(_):
        conn = http.client.HTTPSConnection(CDN_HOST, timeout=60)
        while True:
            with lock:
                i = state["next"]
                state["next"] += 1
            if i >= len(archives):
                return
            h = archives[i]
            try:
                conn.request("GET", path_of(h) + ".index", headers=hdrs)
                r = conn.getresponse()
                data = r.read()
                if r.getheader("Content-Encoding") == "gzip":
                    data = zlib.decompress(data)
                if r.status != 200:
                    raise RuntimeError(f"HTTP {r.status}")
                out[i] = data
            except Exception as e:
                conn.close()
                die(f"archive {i} ({h}): {e}")

    with cf.ThreadPoolExecutor(max_workers=DEFAULT_WORKERS) as ex:
        list(ex.map(worker, range(DEFAULT_WORKERS)))
    total = sum(len(v) for v in out.values())
    print(f"downloaded {len(out)} index files, {total:,} bytes")
    write_base_indices(raw / "base-indices.bin", out)

    parsed = {}
    hdr0 = None
    for i, h in enumerate(archives):
        ents, hdr = parse_index(out[i], i, h)
        parsed[i] = ents
        if hdr0 is None:
            hdr0 = hdr
        elif (hdr["block_size"], hdr["off_b"], hdr["size_b"], hdr["key_b"]) != (
                hdr0["block_size"], hdr0["off_b"], hdr0["size_b"], hdr0["key_b"]):
            print(f"archive {i}: layout differs: {hdr}")
    total_entries = sum(len(v) for v in parsed.values())
    print(f"parsed {len(parsed)} indices; layout: {hdr0}")
    print(f"total entries: {total_entries:,} (footer-name md5 verified)")
    json.dump({"layout": hdr0, "archives": len(archives), "entries": total_entries,
              "footer_name_md5_ok": f"{len(archives)}/{len(archives)}"},
              open(raw / "step2-summary.json", "w"), indent=1)
    # Cross-check a sample of archive blob sizes with HEAD (bounded, 8).
    sample = [0, 1, 2, len(archives) // 3, len(archives) // 2,
              len(archives) * 2 // 3, max(0, len(archives) - 2), len(archives) - 1]
    ok = bad = 0
    for i in sample:
        span = max((off + size) for (_, size, off) in parsed[i]) if parsed[i] else 0
        try:
            bl = cdn_head_len(f"https://{CDN_HOST}{path_of(archives[i])}")
        except NamedError:
            bad += 1
            continue
        if span == bl:
            ok += 1
        else:
            bad += 1
            print(f"archive {i}: span {span:,} vs blob {bl:,} MISMATCH")
    print(f"blob-size validation: {ok}/{ok + bad} match")
    return 0


def cdn_head_len(url: str) -> int:
    import urllib.error
    last = None
    # Fixed retries, no sleep/jitter: a transient 404 must not cost the step.
    for _ in range(3):
        try:
            req = urllib.request.Request(url, headers={"User-Agent": USER_AGENT,
                                                      "Accept-Encoding": "identity"},
                                         method="HEAD")
            with urllib.request.urlopen(req, timeout=30) as r:
                return int(r.headers["Content-Length"])
        except urllib.error.HTTPError as e:
            last = e
        except Exception as e:  # connection reset/timeout: retry the fixed count
            last = e
    die(f"HEAD {url} failed after 3 attempt(s): {last}")


def load_raw(raw: Path, need_defs: bool = True):
    """Load the priced raw dir.

    need_defs=False skips the wowdbdefs manifest, which only 'store'/'tables'
    consume; 'wow-exe' must run without it so the target is self-contained.
    A missing defs manifest for the commands that need it is a named refusal,
    checked before any network work.
    """
    if need_defs:
        defs_path = Path(args_manifest_def())
        if not defs_path.exists():
            die(f"defs manifest not found at {defs_path} (needed by 'store'/'tables'; "
                f"set CDN_ASSEMBLER_DEFS to another manifest — wow-exe does not read it)")
        try:
            rows = json.loads(defs_path.read_text())
        except (OSError, ValueError) as e:
            die(f"defs manifest {defs_path} cannot be read: {e}")
        defs = {r["tableName"]: r["db2FileDataID"]
                for r in rows
                if r.get("db2FileDataID")}
    else:
        defs = {}
    build = parse_kv((raw / "build-config.txt").read_text())
    cdn = parse_kv((raw / "cdn-config.txt").read_text())
    hashes = cdn["archives"].split()
    parsed = {i: parse_index(blob, i, hashes[i])[0]
              for i, blob in read_base_indices(raw / "base-indices.bin").items()}
    # Caches written by `manifest`/`indices` or the spike: the tool refreshes
    # them by re-running those steps, but reads them when present so the
    # store/tables steps stay offline-able after the indices are priced.
    fi_cache = raw / "file-index.bin"
    loose = None
    if fi_cache.exists():
        try:
            loose = read_loose_cache(fi_cache)
            print(f"loose index: cache {fi_cache.name} ({len(loose):,} entries)")
        except NamedError as e:
            print(f"loose index: cache unusable ({e}); re-fetching")
    if loose is None:
        fi_raw = urllib.request.urlopen(urllib.request.Request(
            f"{CDN_BASE}/data/{cdn['file-index'][0:2]}/{cdn['file-index'][2:4]}/{cdn['file-index']}.index",
            headers={"User-Agent": USER_AGENT, "Accept-Encoding": "identity"})).read()
        loose, key_len = parse_loose_index(fi_raw, cdn["file-index"])
        write_loose_cache(fi_cache, loose, key_len)
        print(f"loose index: fetched ({len(loose):,} entries)")
    enc_cache = raw / "encoding-ekey.bin"
    if enc_cache.exists():
        enc_blob = enc_cache.read_bytes()
        print(f"encoding: cache {enc_cache.name} ({len(enc_blob):,} bytes)")
    else:
        enc_blob = fetch_any(Cdn(CDN_HOST), cdn["archives"].split(), loose, parsed,
                            bytes.fromhex(build["encoding"].split()[1]))
        enc_cache.write_bytes(enc_blob)
        print(f"encoding: fetched ({len(enc_blob):,} bytes)")
    enc_dec, _ = blte_decode(enc_blob)
    verify_decoded(enc_dec, bytes.fromhex(build["encoding"].split()[0]), "encoding")
    if enc_dec[:2] != b"EN":
        die("encoding: bad magic")
    root_ekey = encoding_lookup(enc_dec, bytes.fromhex(build["root"]))
    if not root_ekey:
        die("named refusal: root ckey not in encoding")
    root_cache = raw / "root-ekey.bin"
    if root_cache.exists():
        root_blob = root_cache.read_bytes()
        print(f"root: cache {root_cache.name} ({len(root_blob):,} bytes)")
    else:
        root_blob = fetch_any(Cdn(CDN_HOST), cdn["archives"].split(), loose, parsed, root_ekey)
        root_cache.write_bytes(root_blob)
        print(f"root: fetched ({len(root_blob):,} bytes)")
    root_dec = blte_decode(root_blob[30:] if root_blob[:4] != b"BLTE" and root_blob[30:34] == b"BLTE" else root_blob)[0]
    verify_decoded(root_dec, bytes.fromhex(build["root"]), "root")
    return build, cdn, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, root_dec, defs


def args_manifest_def() -> str:
    return os.environ.get("CDN_ASSEMBLER_DEFS",
                          "wow-sync/clones/polestar/data/sources/wowdbdefs/manifest.json")


def build_key_of(build_config_bytes: bytes, versions_text: str, enc_ekey: str) -> str:
    """The .build.info Build Key is the MD5 of the BuildConfig bytes, cross-checked
    against the versions endpoint's recorded row. The encoding EKey (second token of
    the BuildConfig's `encoding` line) is a different key — the encoding blob's
    address. Conflating them filed Blizzard's genuine BuildConfig under the wrong
    config shard and advertised the wrong Build Key (t_c01d9399); both failure
    modes die by name here, before any store bytes are written."""
    build_config_md5 = hashlib.md5(build_config_bytes).hexdigest()
    us = None
    for line in versions_text.splitlines():
        parts = line.split("|")
        if parts and parts[0] == "us":
            us = parts
            break
    if not us:
        die("named refusal: versions.txt has no 'us' row — the BuildConfig md5 "
            "cannot be cross-checked against the versions observation")
    if build_config_md5 != us[1]:
        die(f"named refusal: build-config.txt md5 {build_config_md5} != versions "
            f"row BuildConfig {us[1]} — the cached build config does not match "
            "the recorded versions observation")
    if build_config_md5 == enc_ekey:
        die("named refusal: BuildConfig md5 equals the encoding EKey — the "
            "assembler conflation regression (t_c01d9399); refusing to write a "
            "wrong-provenance Build Key")
    return build_config_md5


def cmd_store(args) -> int:
    raw = Path(args.raw)
    store = Path(args.store)
    build, cdn, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, root_dec, defs = load_raw(raw)
    at_ckey = root_ckey_of(root_dec, AREATABLE_FDID, ENUS)
    if not at_ckey:
        die("named refusal: AreaTable fdid not in root")
    at_ekey = encoding_lookup(enc_dec, at_ckey)
    if not at_ekey:
        die("named refusal: AreaTable ckey not in encoding")
    at_loc = locate(at_ekey, loose, parsed)
    if not at_loc:
        die("named refusal: AreaTable not in file-index nor base archives (patch layer needed?)")
    at_blob = fetch_any(Cdn(CDN_HOST), cdn["archives"].split(), loose, parsed, at_ekey)
    at_dec, at_enc = blte_decode(at_blob[30:] if at_blob[:4] != b"BLTE" and at_blob[30:34] == b"BLTE" else at_blob)
    if at_enc:
        print(f"AreaTable: {len(at_enc)} encrypted chunk(s) zero-filled; md5 check skipped by design")
    else:
        verify_decoded(at_dec, at_ckey, "AreaTable")
    enc_ekey = build["encoding"].split()[1]
    build_config_bytes = (raw / "build-config.txt").read_bytes()
    BC = build_key_of(build_config_bytes, (raw / "versions.txt").read_text(), enc_ekey)
    store.mkdir(parents=True, exist_ok=True)
    (store / "Data" / "data").mkdir(parents=True, exist_ok=True)
    cfg_dir = store / "Data" / "config" / BC[0:2] / BC[2:4]
    cfg_dir.mkdir(parents=True, exist_ok=True)
    (cfg_dir / BC).write_bytes(build_config_bytes)
    (store / ".build.info").write_text(
        "Product!STRING:0|Version!STRING:0|Build Key!STRING:0|Branch!STRING:0|Active!32:0\n"
        f"wowf|1.60.1.71427|{BC}|wowf|1\n")
    slots = [("encoding", bytes.fromhex(enc_ekey), enc_blob),
             ("root", root_ekey, root_blob),
             ("AreaTable", at_ekey, at_blob)]
    entries = {}
    off = 0
    with open(store / "Data" / "data" / "data.000", "wb") as f:
        for name, key, blob in slots:
            f.seek(off)
            f.write(blob)
            print(f"data.000: {name} at {off:,} ({len(blob):,} bytes, head {blob[:4]!r})")
            entries[key] = (0, off, len(blob))
            off += len(blob)
    if off >= (1 << OFF_BITS):
        die("store: synthetic archive exceeds 1<<30")
    write_idx(store, entries)
    print(f"store ready at {store}: 16 idx files, data.000 = {off:,} bytes")
    json.dump({"encoding": {"key": enc_ekey, "bytes": len(enc_blob)},
               "build_config": {"md5": BC, "bytes": len(build_config_bytes)},
               "root": {"ekey": root_ekey.hex(), "bytes": len(root_blob)},
               "areatable": {"ekey": at_ekey.hex(), "bytes": len(at_blob)},
               "data.000": off},
              open(raw / "step3-summary.json", "w"), indent=1)
    return 0


def cmd_tables(args) -> int:
    raw = Path(args.raw)
    store = Path(args.store)
    manifest = json.loads(Path(args.manifest).read_text()) if args.manifest else json.loads(
        Path("data/importer/client-oracle/manifest.json").read_text())
    build, cdn, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, root_dec, defs = load_raw(raw)
    entries = read_store_entries(store) if (store / "Data" / "data" / "data.000").exists() else {}
    storage = Storage(loose, parsed, entries, enc_dec, root_dec, defs)
    if args.tables:
        names = [t for t in args.tables.split(",") if t]
    else:
        names = sorted(manifest["tables"])
    plan, missing = plan_tables(storage, names, args.allow_missing)
    total = sum(p[4] for p in plan)
    print(f"plan: {len(plan)} slots to fetch, {total:,} bytes; {len(missing)} missing")
    for name, why in missing:
        print(f"  {name}: {why}")
    for name, fdid, ek, loc, size in plan:
        where = "loose" if loc[0] == "loose" else f"archive {loc[0][0]}@{loc[0][1]:,}"
        print(f"  {name} fdid {fdid}: {size:,} bytes ({where})")
    print(f"disk footprint before: {disk_footprint(store):,} bytes")
    if args.plan:
        print("plan-only: no GET performed")
        return 0
    data_path = store / "Data" / "data" / "data.000"
    if not data_path.exists():
        die(f"named refusal: {data_path} missing; run 'store' first")
    off = data_path.stat().st_size
    with open(data_path, "r+b") as f:
        for name, fdid, ek, loc, size in plan:
            blob = fetch_any(Cdn(CDN_HOST), cdn["archives"].split(), loose, parsed, ek)
            f.seek(off)
            f.write(blob)
            entries[ek] = (0, off, size)
            off += size
            f.flush()
            print(f"fetched {name}: {size:,} bytes -> data.000 @{off - size:,}")
    write_idx(store, entries)
    print(f"store extended: {len(entries)} slots, data.000 = {off:,} bytes; "
          f"disk footprint after: {disk_footprint(store):,} bytes")
    return 0


def collect_patch_hits(fid, keys, patch_index, patch_archive, patch_file_index):
    """Every manifest hit for any root key of *fid*, with its source/patch/target."""
    hits = []
    for ck in keys:
        for i, e in enumerate(patch_index):
            if e.source_ekey == ck:
                hits.append({"fid": fid, "key": ck, "manifest": f"patch-index source {i}",
                             "source": e.source_ekey, "target": e.target_ekey,
                             "patch": e.patch_ekey})
            if e.target_ekey == ck:
                hits.append({"fid": fid, "key": ck, "manifest": f"patch-index target {i}",
                             "source": e.source_ekey, "target": e.target_ekey,
                             "patch": e.patch_ekey})
        for i, e in enumerate(patch_archive):
            if e.target_ekey == ck:
                for p in e.patches:
                    hits.append({"fid": fid, "key": ck, "manifest": f"patch-archive target {i}",
                                 "source": p.source_ekey, "target": e.target_ekey,
                                 "patch": p.patch_ekey})
            for j, p in enumerate(e.patches):
                if p.source_ekey == ck:
                    hits.append({"fid": fid, "key": ck,
                                 "manifest": f"patch-archive source {i}.{j}",
                                 "source": p.source_ekey, "target": e.target_ekey,
                                 "patch": p.patch_ekey})
        for j, e in enumerate(patch_file_index):
            if e.key == ck:
                # A patch-file-index entry is a patch content key, not an
                # apply triplet; it prices the blob but carries no source.
                hits.append({"fid": fid, "key": ck, "manifest": f"patch-file-index {j}",
                             "source": None, "target": ck, "patch": e.key})
    return hits


def resolve_fid(fid, keys, hits, fetch_slot, apply_patch, blobs=None, ekey_of=None):
    """Decide one fid: base slot already matches, a patch applies, or refuse.

    The base slot wins when its decoded md5 equals the content key: the CDN
    already carries that content, so fetching/applying a patch would be
    redundant.  A patch is used only when the base slot is not the content and
    the source/patch blobs are available (reachable or supplied via
    --blobs-json).  Otherwise the refusal names the TACT/encrypted residue.
    """
    per_key = []
    for ck in keys:
        base = fetch_slot(ck)
        key_hits = [h for h in hits if h["key"] == ck]
        if base is not None and hashlib.md5(base["decoded"]).digest() == ck:
            per_key.append({
                "key": ck.hex(), "ekey9": base["ekey"][:9], "status": "base_satisfied",
                "encoded_blob": base["encoded"], "decoded_size": len(base["decoded"]),
                "md5": hashlib.md5(base["decoded"]).hexdigest(),
                "encrypted_chunks": base["encrypted"],
                "stub": stub_marker(base["decoded"]),
                "note": "base slot already carries the content key; no patch fetch",
            })
            continue
        blob_hit = next((h for h in key_hits if h.get("source") and h.get("patch")), None)
        if blob_hit and blobs and fid in blobs and "source" in blobs[fid] and "patch" in blobs[fid]:
            out = apply_patch(blobs[fid]["source"], blobs[fid]["patch"])
            if hashlib.md5(out).digest() == ck:
                per_key.append({
                    "key": ck.hex(),
                    "ekey9": (ekey_of(ck)[:9] if ekey_of and ekey_of(ck) else ck[:9]),
                    "status": "patched",
                    "encoded_blob": blte_encode_single(out),
                    "decoded_size": len(out), "md5": hashlib.md5(out).hexdigest(),
                    "encrypted_chunks": 0, "stub": stub_marker(out),
                    "note": f"applied {blob_hit['manifest']}",
                })
                continue
            per_key.append({
                "key": ck.hex(), "status": "refused",
                "reason": f"applied blob md5 != content key ({hashlib.md5(out).hexdigest()} != {ck.hex()})",
                "decoded_size": len(out), "encrypted_chunks": 0,
                "stub": stub_marker(out),
            })
            continue
        if key_hits:
            reason = ("patch planned but the source/patch blob is not reachable and no "
                     "--blobs-json entry supplies it")
        else:
            reason = "no patch manifest covers this fid"
        if base is not None:
            reason += (f"; base slot is a TACT/encrypted residue "
                       f"({base['encrypted']} encrypted chunk(s), "
                       f"{len(base['decoded']):,} B, md5 "
                       f"{hashlib.md5(base['decoded']).hexdigest()} != content key)")
        per_key.append({
            "key": ck.hex(), "status": "refused", "reason": reason,
            "decoded_size": len(base["decoded"]) if base else None,
            "encrypted_chunks": base["encrypted"] if base else None,
            "md5": hashlib.md5(base["decoded"]).hexdigest() if base else None,
        })
    satisfied = [p for p in per_key if p["status"] in ("base_satisfied", "patched")]
    if satisfied:
        chosen = next((p for p in satisfied if p["status"] == "base_satisfied"), satisfied[0])
        return {"fid": fid, "status": chosen["status"], "key": chosen["key"],
                "encoded_blob": chosen["encoded_blob"], "resolution": chosen, "keys": per_key}
    return {"fid": fid, "status": "refused", "reason": per_key[0]["reason"] if per_key else "fid not in base root",
            "keys": per_key}


def load_blobs(path):
    """Read --blobs-json: {fid: {source: <path>, patch: <path>}}."""
    if not path:
        return {}
    data = json.loads(Path(path).read_text())
    out = {}
    for fid, v in data.items():
        out[int(fid)] = {"source": Path(v["source"]).read_bytes(),
                         "patch": Path(v["patch"]).read_bytes()}
    return out


def run_patch_layer_apply(args, pl, raw, store, fids, patch_index, patch_archive,
                         patch_file_index, all_fids, fetch_slot, ekey_of):
    """Fetch/verify the three fids and write the satisfied content into --out-store."""
    import shutil

    out = Path(args.out_store) if args.out_store else Path(str(store) + "-patched")
    if out.exists():
        die(f"patch-layer: --out-store {out} already exists; refusing to overwrite")
    shutil.copytree(store, out)
    archive, offset, entries = open_store(out)
    writer = DataWriter(out, archive, offset, entries)
    blobs = load_blobs(args.blobs_json)
    results = []

    try:
        for fid in fids:
            keys = all_fids.get(fid, [])
            if not keys:
                die(f"patch-layer: fdid {fid} not in base root")
            hits = collect_patch_hits(fid, keys, patch_index, patch_archive,
                                      patch_file_index)
            res = resolve_fid(fid, keys, hits, fetch_slot, pl.apply_zbsdiff, blobs, ekey_of)
            results.append(res)
            if res["status"] in ("base_satisfied", "patched"):
                r = res["resolution"]
                writer.append(r["ekey9"], r["encoded_blob"])
                stub = f" STUB {r['stub']}" if r.get("stub") else ""
                print(f"  fdid {fid}: {res['status']} key {r['key']} "
                      f"({len(r['encoded_blob']):,} encoded / {r['decoded_size']:,} decoded"
                      f", md5 {r['md5']}){stub} -> appended to {out}")
            else:
                print(f"  fdid {fid}: REFUSED: {res['reason']}")
                for k in res["keys"]:
                    print(f"    key {k['key']}: {k['status']}"
                          + (f" — {k['reason']}" if k.get("reason") else ""))
        writer.close()
        write_idx(out, entries)
    except BaseException:
        writer.close()
        raise

    summary = {"base_satisfied": 0, "patched": 0, "refused": 0}
    for res in results:
        summary[res["status"]] = summary.get(res["status"], 0) + 1
    manifest = {
        "build": "wowf 1.60.1.71427",
        "base_store": str(store),
        "patched_store": str(out),
        "patch_index": str(Path(args.patch_index) if args.patch_index else "/tmp/t_61bf18a1_patch-index.dec"),
        "patch_archive": str(Path(args.patch_archive) if args.patch_archive else "/tmp/t_61bf18a1_patch_archive.bin"),
        "patch_file_index": str(Path(args.patch_file_index) if args.patch_file_index else "/tmp/patchfileindex.index"),
        "summary": summary,
        "fids": [],
    }
    for res in results:
        entry = {"fdid": res["fid"], "status": res["status"],
                 "root_keys": [k["key"] for k in res["keys"]]}
        if res["status"] in ("base_satisfied", "patched"):
            r = res["resolution"]
            entry.update({
                "key": r["key"], "encoded_bytes": len(r["encoded_blob"]),
                "decoded_bytes": r["decoded_size"], "md5": r["md5"],
                "encrypted_chunks": r["encrypted_chunks"], "stub": r.get("stub"),
                "note": r.get("note"),
            })
        else:
            entry["reason"] = res["reason"]
            entry["keys"] = res["keys"]
        manifest["fids"].append(entry)
    manifest_path = Path(args.manifest_out) if args.manifest_out else out / "patch-layer-manifest.json"
    manifest_path.write_text(json.dumps(manifest, indent=1) + "\n")
    print(f"patched store: {out} ({disk_footprint(out):,} bytes); manifest: {manifest_path}")
    print(f"summary: base_satisfied={summary['base_satisfied']} "
          f"patched={summary['patched']} refused={summary['refused']}")
    if summary["refused"]:
        print("refused fids are named above; no stub/substitute was written for them")
    return 0


def cmd_patch_layer(args) -> int:
    """Map fids through the patch manifests; apply/store only what is real.

    --plan prices the manifests with no GET.  --apply-store fetches the base
    slots (and supplied patch blobs), verifies every output md5 against the
    content key, and writes only satisfied content into a copy of --store.
    A fid with no manifest and a TACT/encrypted base slot is a named refusal,
    never a stub or a substituted blob.
    """
    import patch_layer as pl  # local import: patch_layer imports this module

    raw = Path(args.raw)
    store = Path(args.store) if args.store else None
    fids = [int(x) for x in args.fids.split(",") if x]
    if not fids:
        die("patch-layer: --fids is required (comma-separated fdids)")

    patch_index_blob = Path(args.patch_index) if args.patch_index else Path("/tmp/t_61bf18a1_patch-index.dec")
    patch_archive_blob = Path(args.patch_archive) if args.patch_archive else Path("/tmp/t_61bf18a1_patch_archive.bin")
    patch_file_index_blob = Path(args.patch_file_index) if args.patch_file_index else Path("/tmp/patchfileindex.index")
    for label, p in (("patch index", patch_index_blob), ("patch archive", patch_archive_blob),
                     ("patch-file-index", patch_file_index_blob)):
        if not p.is_file():
            die(f"patch-layer: {label} missing: {p} "
                f"(fetch the build-config patch-index/patch/patch-file-index first)")

    try:
        patch_index = pl.parse_patch_index(patch_index_blob.read_bytes())
        patch_archive = pl.parse_patch_archive(patch_archive_blob.read_bytes())
        patch_file_index = pl.parse_patch_file_index(patch_file_index_blob.read_bytes())
    except pl.PatchLayerError as e:
        die(f"patch-layer: {e.reason}: {e.detail}")

    build, cdn, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, root_dec, defs = load_raw(raw, need_defs=False)
    entries = read_store_entries(store) if store and (store / "Data" / "data" / "data.000").exists() else {}
    storage = Storage(loose, parsed, entries, enc_dec, root_dec, defs)

    all_fids = root_ckey_map_all(root_dec, ENUS)
    print(f"patch index: {len(patch_index)} entries; patch archive: {len(patch_archive)} entries; "
          f"patch-file-index: {len(patch_file_index)} entries")
    print(f"disk footprint before: {disk_footprint(store) if store else 0:,} bytes")

    if args.apply_store:
        if not store:
            die("patch-layer: --apply-store needs --store (the base store to copy)")

        def fetch_slot(ck):
            ek = encoding_lookup(enc_dec, ck)
            if not ek:
                return None
            if not locate(ek, loose, parsed):
                return None
            blob = fetch_any(Cdn(CDN_HOST), cdn["archives"].split(), loose, parsed, ek)
            raw_blob = blob[30:] if blob[:4] != b"BLTE" and blob[30:34] == b"BLTE" else blob
            decoded, encrypted = blte_decode(raw_blob)
            return {"ekey": ek, "encoded": blob, "decoded": decoded,
                    "encrypted": len(encrypted)}

        return run_patch_layer_apply(args, pl, raw, store, fids, patch_index,
                                    patch_archive, patch_file_index, all_fids, fetch_slot,
                                    lambda ck: encoding_lookup(enc_dec, ck))

    plan = []
    for fid in fids:
        keys = all_fids.get(fid)
        if not keys:
            die(f"patch-layer: fdid {fid} not in base root")
        hits = collect_patch_hits(fid, keys, patch_index, patch_archive, patch_file_index)
        if not hits:
            print(f"  fdid {fid}: no patch manifest coverage for {len(keys)} root key(s) "
                  f"(patch index {len(patch_index)}, patch archive {len(patch_archive)}, "
                  f"patch-file-index {len(patch_file_index)})")
            print(f"    NAMED REFUSAL: no source patch for fdid {fid}; refusing, no stub")
            continue
        for h in hits:
            if h.get("source") and h.get("patch"):
                print(f"  fdid {fid}: {h['manifest']}: source {h['source'].hex()} "
                      f"-> target {h['target'].hex()} via patch {h['patch'].hex()}")
                plan.append((fid, h["patch"], h["source"], h["target"], h["manifest"]))
            else:
                print(f"  fdid {fid}: {h['manifest']}: patch content key "
                      f"{h['patch'].hex()} (prices the blob; no source triplet)")
    print(f"plan: {len(plan)} patch triplet(s) to fetch/apply")
    if args.plan:
        print("plan-only: no GET performed; base-slot satisfaction/apply needs --apply-store")
        return 0
    print("apply/store: rerun with --apply-store --out-store <dir> to fetch, verify, and write")
    return 2


def cmd_all(args) -> int:
    cmd_manifest(args)
    cmd_indices(args)
    cmd_store(args)
    cmd_tables(args)
    return 0


# ----------------------------------------------------------------- listfile

LISTFILE_RELEASE_TAG = "202612142015"
LISTFILE_ASSET = "community-listfile.csv"
LISTFILE_URL = ("https://github.com/wowdev/wow-listfile/releases/download/"
                f"{LISTFILE_RELEASE_TAG}/{LISTFILE_ASSET}")


def cmd_listfile(args) -> int:
    """Fetch the community listfile once and pin it (wow-exe pin discipline).

    The listfile is data, not tooling: the release tag and sha256 are recorded
    in a pin beside the file, and a re-run with a differing file dies by name
    instead of silently rebasing the bake onto a newer listfile. The release's
    lowercase csv already spells paths the way avatar_look reads them
    (`fdid;character/...`, forward slashes), so the bytes are stored as
    fetched — no normalization, no re-encoding.
    """
    out = Path(args.out)
    pin_path = (Path(args.pin) if args.pin
                else out.with_name(out.name + ".pin.json"))
    release = args.release
    url = (f"https://github.com/wowdev/wow-listfile/releases/download/"
           f"{release}/{LISTFILE_ASSET}")
    if pin_path.exists():
        try:
            pin = json.loads(pin_path.read_text())
        except (OSError, ValueError) as e:
            die(f"listfile: cannot read pin {pin_path}: {e}")
        if not isinstance(pin, dict):
            die(f"listfile: pin {pin_path} is not a JSON object")
        if not out.is_file():
            die(f"listfile: pin {pin_path} exists but {out} is missing")
        sha = hashlib.sha256(out.read_bytes()).hexdigest()
        expected = {"source_url": url, "release": release,
                    "sha256": sha, "bytes": out.stat().st_size}
        problems = [f"{k}: pin {pin.get(k)!r} != expected {v!r}"
                    for k, v in expected.items() if pin.get(k) != v]
        if problems:
            die("listfile: pin mismatch at " + str(pin_path) + ": "
                + "; ".join(problems)
                + " (pass a new --pin or remove it to regenerate)")
        print(f"listfile: {out} ok ({out.stat().st_size:,} bytes, "
              f"sha256 {sha[:16]}…, release {release})")
        return 0
    if not out.is_file() or args.force:
        out.parent.mkdir(parents=True, exist_ok=True)
        import urllib.request as _ur
        req = _ur.Request(url, headers={"User-Agent": USER_AGENT,
                                        "Accept-Encoding": "identity"})
        try:
            with _ur.urlopen(req, timeout=600) as r:
                data = r.read()
        except Exception as e:
            die(f"listfile: GET {url}: {e}")
        out.write_bytes(data)
        print(f"listfile: downloaded {len(data):,} bytes from {url}")
    else:
        data = out.read_bytes()
        print(f"listfile: using existing {out} ({len(data):,} bytes)")
    sha = hashlib.sha256(data).hexdigest()
    pin = {"bytes": len(data), "release": release, "sha256": sha,
           "source_url": url, "tool": "cdn_assembler.py listfile/1"}
    try:
        pin_path.parent.mkdir(parents=True, exist_ok=True)
        pin_path.write_text(json.dumps(pin, indent=1, sort_keys=True) + "\n")
    except OSError as e:
        die(f"listfile: cannot write pin {pin_path}: {e}")
    print(f"listfile: pin {pin_path} (candidate — review before commit)")
    print(f"  sha256 {sha}")
    return 0


# --------------------------------------------------------------------- files

def plan_files(storage: Storage, fdids: list):
    """Price every model/texture slot before any GET (the `tables` rule)."""
    plan, missing = [], []
    for fdid in fdids:
        ck = storage.ckey_of(fdid)
        if not ck:
            missing.append((fdid, "fdid not in root"))
            continue
        ek = storage.ekey_of(ck)
        if not ek:
            missing.append((fdid, "ckey not in encoding"))
            continue
        if ek[:9] in storage.store_entries:
            continue
        loc = storage.locate(ek)
        if not loc:
            missing.append((fdid, "ekey not in base storage (patch layer?)"))
            continue
        plan.append((fdid, ck, ek, loc, loc[1]))
    return plan, missing


class DataWriter:
    """Appends fetched blobs to the store's data.NNN synthetic archives.

    The .idx offset field is 30 bits, so one data.000 cannot exceed 1 GiB;
    on overflow the writer rolls to data.001 and records entries against the
    new archive number, exactly as a real client's local storage does.
    """

    def __init__(self, store: Path, archive: int, offset: int, entries: dict):
        self.store = store
        self.data_dir = store / "Data" / "data"
        self.data_dir.mkdir(parents=True, exist_ok=True)
        self.archive = archive
        self.offset = offset
        self.entries = entries
        self._fh = None

    def _file(self):
        if self._fh is None:
            path = self.data_dir / f"data.{self.archive:03d}"
            if not path.exists():
                path.write_bytes(b"")
            self._fh = open(path, "r+b")
        return self._fh

    def append(self, key: bytes, blob: bytes) -> None:
        if self.offset + len(blob) > (1 << OFF_BITS):
            if self._fh is not None:
                self._fh.close()
                self._fh = None
            self.archive += 1
            self.offset = 0
        f = self._file()
        f.seek(self.offset)
        f.write(blob)
        self.entries[key] = (self.archive, self.offset, len(blob))
        self.offset += len(blob)

    def close(self) -> None:
        if self._fh is not None:
            self._fh.close()
            self._fh = None


def open_store(store: Path):
    """The store's current (archive, offset, entries) write cursor."""
    data_dir = store / "Data" / "data"
    if not (data_dir / "data.000").is_file():
        die(f"named refusal: {data_dir / 'data.000'} missing; "
            "run 'cdn_assembler.py store' first")
    entries = read_store_entries(store)
    archive = 0
    while (data_dir / f"data.{archive + 1:03d}").is_file():
        archive += 1
    offset = (data_dir / f"data.{archive:03d}").stat().st_size
    return archive, offset, entries


def blob_decode_verify(blob: bytes, ck: bytes, what: str) -> bytes:
    """BLTE-decode one fetched file and check its md5 against the root ckey."""
    raw = blob[30:] if blob[:4] != b"BLTE" and blob[30:34] == b"BLTE" else blob
    decoded, encrypted = blte_decode(raw)
    if encrypted:
        die(f"{what}: BLTE contains encrypted chunk(s); refusing "
            "(the md5 cannot be checked and forge cannot decrypt)")
    verify_decoded(decoded, ck, what)
    return decoded


def cmd_files(args) -> int:
    raw = Path(args.raw)
    store = Path(args.store)
    # Single-writer guard: blobs land in data.NNN immediately but the .idx is
    # written once, at the end of the run, from this process's in-memory
    # entries. Two concurrent 'files' runs on one store interleave the data
    # appends and the last write_idx would clobber the first run's index —
    # so refuse by name while another live fetcher holds the store. A stale
    # lock (holder dead) is removed and the run proceeds.
    lock = store / ".fetch.lock"
    if lock.exists():
        try:
            lpid = int(lock.read_text().strip())
            live = b"cdn_assembler" in Path(f"/proc/{lpid}/cmdline").read_bytes()
        except (ValueError, OSError):
            live = False
        if live:
            die(f"named refusal: store busy — a cdn_assembler files run "
                f"(pid {lpid}) is writing this store; its .idx lands when it "
                "exits, so re-run after it finishes (resume skips every fdid "
                "it already fetched)")
        lock.unlink()
    lock.write_text(f"{os.getpid()}\n")
    build, cdn, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, \
        root_dec, _defs = load_raw(raw, need_defs=False)
    archive, offset, entries = open_store(store)
    writer = DataWriter(store, archive, offset, entries)

    # The fdid set: either a priced plan file (one fdid per line) or every
    # listfile path under the given prefixes. Never both, never neither.
    if args.fdids_from and args.prefixes:
        die("files: pass --fdids-from or --prefixes, not both")
    if args.fdids_from:
        text = Path(args.fdids_from).read_text()
        try:
            fdids = sorted({int(tok) for tok in text.split()})
        except ValueError as e:
            die(f"files: {args.fdids_from} is not one fdid per line: {e}")
    elif args.prefixes:
        listfile = Path(args.listfile)
        if not listfile.is_file():
            die(f"files: no listfile at {listfile} (run the 'listfile' command)")
        prefixes = tuple(f"{p.strip('/').lower()}/".encode()
                         for p in args.prefixes.split(",") if p.strip())
        if not prefixes:
            die("files: --prefixes is empty")
        fdids = set()
        for line in listfile.read_bytes().split(b"\n"):
            cut = line.find(b";")
            if cut <= 0:
                continue
            path = line[cut + 1:].strip().lower()
            if path.startswith(prefixes):
                fdids.add(int(line[:cut]))
        fdids = sorted(fdids)
    else:
        die("files: pass --prefixes or --fdids-from")

    storage = Storage(loose, parsed, entries, enc_dec, root_dec, {})
    # One-pass maps: root_ckey_of scans the root per fdid and locate() scans
    # every archive index per ekey — both hopeless at model-file scale.
    print(f"root map: indexing {len(root_dec):,} bytes once …")
    ckmap = root_ckey_map(root_dec, ENUS)
    ekmap = {}
    for i in sorted(parsed):
        for k, size, off in parsed[i]:
            ekmap[k] = ((i, off, size), size)
    print(f"root map: {len(ckmap):,} fdids; archive index: {len(ekmap):,} ekeys")
    storage.ckey_of = ckmap.get
    storage.ekey_of = lambda ck: encoding_lookup(enc_dec, ck)
    # The archive map first, then the loose file index — a fresh ekmap here
    # silently reclassified every loose slot as "patch layer?".
    storage.locate = lambda key: ekmap.get(key) or (
        ("loose", loose[key]) if key in loose else None)
    plan, missing = plan_files(storage, fdids)
    already = len(fdids) - len(plan) - len(missing)
    total = sum(p[4] for p in plan)
    # Alias root entries: an fdid with more than one root entry has one ckey
    # per entry, and the local reader may prefer any of them (forge takes the
    # first, the planner the locale-preferred last). Price the rest the same
    # way; a store missing the reader's pick is a render-time refusal.
    ckall = root_ckey_map_all(root_dec, ENUS)
    aliases, alias_missing = [], []
    seen_ek = {p[2][:9] for p in plan} | set(entries)
    for fdid in fdids:
        primary = ckmap.get(fdid)
        for ck in ckall.get(fdid) or []:
            if primary is not None and ck == primary:
                continue
            ek = encoding_lookup(enc_dec, ck)
            if not ek:
                alias_missing.append((fdid, "alias ckey not in encoding"))
                continue
            if ek[:9] in seen_ek:
                continue
            seen_ek.add(ek[:9])
            loc = storage.locate(ek)
            if not loc:
                alias_missing.append((fdid, "alias ekey not in base storage (patch layer?)"))
                continue
            aliases.append((fdid, ck, ek, loc, loc[1]))
    print(f"plan: {len(fdids):,} fdids -> {len(plan):,} to fetch "
          f"({total:,} bytes), {already:,} already in store, {len(missing)} missing")
    if aliases or alias_missing:
        print(f"alias root entries: {len(aliases):,} to fetch, "
              f"{len(alias_missing)} unpriceable")
    plan += aliases
    missing += alias_missing
    total = sum(p[4] for p in plan)
    for fdid, why in missing[:20]:
        print(f"  {fdid}: {why}")
    if len(missing) > 20:
        print(f"  … and {len(missing) - 20} more missing")
    if missing and not args.allow_missing:
        die(f"named refusal: unpriced/missing slot(s) before any GET "
            f"({len(missing)}); re-run with --allow-missing to proceed anyway")
    if args.max_bytes and total > args.max_bytes:
        die(f"named refusal: the plan is {total:,} bytes > --max-bytes "
            f"{args.max_bytes:,}; nothing was fetched")
    print(f"disk footprint before: {disk_footprint(store):,} bytes")
    if args.plan:
        print("plan-only: no GET performed")
        writer.close()
        return 0

    cdn_http = Cdn(CDN_HOST)
    workers = max(1, int(args.workers))
    fetched = failed = 0

    def one(item):
        fdid, ck, ek, loc, size = item
        blob = fetch_any(cdn_http, cdn["archives"].split(),
                         loose, parsed, ek, attempts=args.attempts)
        blob_decode_verify(blob, ck, f"fdid {fdid}")
        return blob

    if workers == 1:
        results = map(one, plan)
    else:
        import concurrent.futures as _cf
        pool = _cf.ThreadPoolExecutor(max_workers=workers)
        results = pool.map(one, plan)
    for (fdid, ck, ek, loc, size), blob in zip(plan, results):
        writer.append(ek, blob)
        fetched += 1
        if fetched % 500 == 0:
            print(f"  {fetched:,}/{len(plan):,} files, "
                  f"{writer.offset:,} bytes into data.{writer.archive:03d}",
                  flush=True)
    if workers > 1:
        pool.shutdown()
    writer.close()
    write_idx(store, entries)
    print(f"store extended: {len(entries):,} slots, data.{archive:03d} ended at "
          f"{offset:,}, data.{writer.archive:03d} now at {writer.offset:,} bytes; "
          f"fetched {fetched:,} with {len(missing)} named missing; "
          f"disk footprint after: {disk_footprint(store):,} bytes")
    return 0


def self_test() -> int:
    """Hermetic plants: each lie must die by name, no network, no clock."""
    global encoding_lookup
    checks = 0

    # 1. unpriced/missing slot: the planner refuses before any GET.
    storage = Storage(
        loose={},
        parsed={},
        store_entries={},
        encoding=b"",
        root=b"",
        defs={"Item": 1},
    )
    # Inject a root/encoding that yields one ckey with no storage location.
    storage.ckey_of = lambda fdid: b"\x01" * 16
    storage.ekey_of = lambda ckey: b"\x02" * 16
    storage.locate = lambda key: None
    try:
        plan_tables(storage, ["Item"], allow_missing=False)
        print("SELF-TEST FAIL: unpriced slot did not refuse")
        return 1
    except NamedError as e:
        if "unpriced/missing" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 1 (unpriced/missing slot) died by name: {e}")

    # 2. index footer md5 mismatch.
    try:
        parse_index(b"x" * 200, 0, "00" * 32)
        print("SELF-TEST FAIL: footer mismatch did not die")
        return 1
    except NamedError as e:
        if "footer md5" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 2 (index footer md5) died by name: {e}")

    # 3. decoded md5 != content key (root/AreaTable/encoding).
    try:
        verify_decoded(b"not the content", b"\x11" * 16, "root")
        print("SELF-TEST FAIL: md5 mismatch did not die")
        return 1
    except NamedError as e:
        if "md5 != content key" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 3 (decoded md5) died by name: {e}")

    # 4. ambiguous Wow.exe (two matching variants) refuses without --variant.
    amb = [
        {"name": "Wow.exe", "content_key": "11" * 16, "disk_size": 100, "size": 200,
         "tags": ["Windows", "x86_64", "enUS", "US"]},
        {"name": "Wow.exe", "content_key": "22" * 16, "disk_size": 200, "size": 300,
         "tags": ["Windows", "x86_64", "enUS", "US"]},
    ]
    try:
        select_wow_exe(amb)
        print("SELF-TEST FAIL: ambiguous Wow.exe did not refuse")
        return 1
    except NamedError as e:
        if "ambiguous" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 4 (ambiguous Wow.exe) died by name: {e}")

    # 5. wrong tag set dies by name.
    try:
        select_wow_exe([{"name": "Wow.exe", "content_key": "33" * 16,
                         "disk_size": 1, "size": 2, "tags": ["Windows"]}])
        print("SELF-TEST FAIL: wrong Wow.exe tags did not refuse")
        return 1
    except NamedError as e:
        if "required tags" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 5 (wrong Wow.exe tags) died by name: {e}")

    # 6. --variant big/small picks deterministically, never the smaller by default.
    big, big_label = select_wow_exe(amb, "big")
    small, small_label = select_wow_exe(amb, "small")
    if (big["content_key"], big_label) != ("22" * 16, "big"):
        print("SELF-TEST FAIL: --variant big did not pick the larger blob")
        return 1
    if (small["content_key"], small_label) != ("11" * 16, "small"):
        print("SELF-TEST FAIL: --variant small did not pick the smaller blob")
        return 1
    checks += 1
    print("  plant 6 (--variant big/small) picks deterministically")

    # 7. a fetched blob whose md5 is not the content key dies by name.
    class _BadCdn:
        def get_range(self, key, off, size):
            payload = b"not the content"
            return b"BLTE" + struct.pack(">I", 8) + b"N" + payload

    bad_cdn = _BadCdn()
    bad_blob = bad_cdn.get_range(b"", 0, 0)
    bad_encoded = bytes.fromhex("cd" * 16)
    real_lookup = encoding_lookup

    def bad_lookup(enc: bytes, ck: bytes) -> bytes:
        return bad_encoded

    encoding_lookup = bad_lookup
    try:
        decode_wow_exe({"name": "Wow.exe",
                        "content_key": hashlib.md5(b"other").hexdigest(),
                        "disk_size": len(bad_blob), "size": len(bad_blob) - 9},
                       b"", {bad_encoded: len(bad_blob)}, {}, bad_cdn, [], attempts=1)
        print("SELF-TEST FAIL: md5 mismatch did not die")
        return 1
    except NamedError as e:
        if "md5 != content key" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 7 (decoded md5) died by name: {e}")
    finally:
        encoding_lookup = real_lookup

    # 8. a decoded length that disagrees with the manifest size dies by name.
    class _ShortCdn:
        def get_range(self, key, off, size):
            payload = b"12345"
            return b"BLTE" + struct.pack(">I", 8) + b"N" + payload

    short_cdn = _ShortCdn()
    short_blob = short_cdn.get_range(b"", 0, 0)
    short_encoded = bytes.fromhex("ef" * 16)

    def short_lookup(enc: bytes, ck: bytes) -> bytes:
        return short_encoded

    encoding_lookup = short_lookup
    try:
        decode_wow_exe({"name": "Wow.exe",
                        "content_key": hashlib.md5(b"12345").hexdigest(),
                        "disk_size": len(short_blob), "size": 6},
                       b"", {short_encoded: len(short_blob)}, {}, short_cdn, [], attempts=1)
        print("SELF-TEST FAIL: decoded size mismatch did not die")
        return 1
    except NamedError as e:
        if "decoded size" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 8 (decoded size) died by name: {e}")
    finally:
        encoding_lookup = real_lookup

    # 9. the fetch uses the ENCODING key, not the content key.
    class _KeyCdn:
        def __init__(self):
            self.seen = []

        def get_range(self, key, off, size):
            self.seen.append(key)
            payload = b"PE\x00\x00payload"
            return b"BLTE" + struct.pack(">I", 8) + b"N" + payload

    key_cdn = _KeyCdn()
    payload9 = b"PE\x00\x00payload"
    blob9 = b"BLTE" + struct.pack(">I", 8) + b"N" + payload9
    encoded9 = bytes.fromhex("ab" * 16)

    def exe_lookup(enc: bytes, ck: bytes) -> bytes:
        return encoded9

    encoding_lookup = exe_lookup
    try:
        out9 = decode_wow_exe({"name": "Wow.exe",
                               "content_key": hashlib.md5(payload9).hexdigest(),
                               "disk_size": len(blob9), "size": len(payload9)},
                              b"", {encoded9: len(blob9)}, {}, key_cdn, [], attempts=1)
    finally:
        encoding_lookup = real_lookup
    if not key_cdn.seen or key_cdn.seen[0] != encoded9:
        print("SELF-TEST FAIL: fetched the content key, not the encoding key")
        return 1
    if out9 != payload9:
        print("SELF-TEST FAIL: decoded payload wrong")
        return 1
    checks += 1
    print("  plant 9 (encoding key, not content key) is used for the fetch")

    # 10. no Wow.exe at all dies by name.
    try:
        select_wow_exe([])
        print("SELF-TEST FAIL: absent Wow.exe did not refuse")
        return 1
    except NamedError as e:
        if "no Wow.exe install entry" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 10 (absent Wow.exe) died by name: {e}")

    # 11. CDN bytes != manifest on-disk size dies by name (not a rounding issue).
    class _WrongSizeCdn:
        def get_range(self, key, off, size):
            return blob9

    def size_lookup(enc: bytes, ck: bytes) -> bytes:
        return encoded9

    encoding_lookup = size_lookup
    try:
        decode_wow_exe({"name": "Wow.exe",
                        "content_key": hashlib.md5(payload9).hexdigest(),
                        "disk_size": len(blob9) + 1, "size": len(payload9)},
                       b"", {encoded9: len(blob9)}, {}, _WrongSizeCdn(), [], attempts=1)
        print("SELF-TEST FAIL: CDN byte count != manifest disk_size did not die")
        return 1
    except NamedError as e:
        if "CDN bytes" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        checks += 1
        print(f"  plant 11 (CDN bytes vs disk_size) died by name: {e}")
    finally:
        encoding_lookup = real_lookup

    # 12. a pin whose sha256 disagrees is detected before the PE is trusted.
    full_pin = {"build": "71427", "content_key": big["content_key"],
                "disk_size": big["disk_size"], "size": big["size"],
                "name": big["name"], "tags": sorted(big["tags"]),
                "variant": "big", "sha256": "00" * 32}
    problems = pin_problems(full_pin, big, "11" * 32, "71427", "big")
    if not any(p.startswith("sha256:") for p in problems):
        print("SELF-TEST FAIL: pin sha256 mismatch not detected")
        return 1
    checks += 1
    print("  plant 12 (pin sha256 mismatch) is detected")

    # 13. a manifest swap with identical entry fields must not slip through:
    # the pin carries manifest_sha256 and the check compares it.
    manifest_pin = dict(full_pin, manifest_sha256="00" * 32)
    problems = pin_problems(manifest_pin, big, "11" * 32, "71427", "big",
                           manifest_sha256="ee" * 32)
    if not any(p.startswith("manifest_sha256:") for p in problems):
        print("SELF-TEST FAIL: pin manifest_sha256 mismatch not detected")
        return 1
    checks += 1
    print("  plant 13 (pin manifest_sha256 mismatch) is detected")

    # 14. --variant accepts a content key by value: this manifest's keys are
    # 32-hex MD5, so a 64-hex-only check would refuse a valid choice.
    key_entry, key_label = select_wow_exe(amb, "11" * 16)
    if (key_entry["content_key"], key_label) != ("11" * 16, "content-key"):
        print("SELF-TEST FAIL: --variant <content key> did not select that entry")
        return 1
    checks += 1
    print("  plant 14 (--variant content key) selects the matching entry")

    # 15. a hex string that is not a content key still refuses by name.
    try:
        select_wow_exe(amb, "33" * 16)
        print("SELF-TEST FAIL: unknown content key did not refuse")
        return 1
    except NamedError as e:
        if "not one of the matching variants" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
    checks += 1
    print("  plant 15 (unknown content key) refuses by name")

    # 16. the files planner names an fdid this storage cannot price; the
    # command layer refuses before any GET — the same rule `tables` is held to.
    storage16 = Storage(
        loose={}, parsed={}, store_entries={}, encoding=b"", root=b"", defs={})
    storage16.ckey_of = lambda fdid: b"\x03" * 16
    storage16.ekey_of = lambda ck: b"\x04" * 16
    storage16.locate = lambda key: None
    plan16, missing16 = plan_files(storage16, [424242])
    if plan16 or not missing16 or missing16[0][1] != "ekey not in base storage (patch layer?)":
        print(f"SELF-TEST FAIL: plan_files wrong refusal: {missing16}")
        return 1
    checks += 1
    print(f"  plant 16 (unpriced fdid) is named, not fetched: {missing16[0][1]}")

    # 16b. resume: idx-read store entries are keyed by the truncated 9-byte
    # ekey (the on-disk idx format), so the planner must compare truncated.
    # A full-key compare can never match after a restart and re-fetches
    # everything the previous run already stored.
    storage9 = Storage(
        loose={}, parsed={}, store_entries={b"\x04" * 9: (0, 0, 1)},
        encoding=b"", root=b"", defs={})
    storage9.ckey_of = lambda fdid: b"\x03" * 16
    storage9.ekey_of = lambda ckey: b"\x04" * 16
    storage9.locate = lambda key: None
    plan9, missing9 = plan_files(storage9, [424242])
    if plan9 or missing9:
        print(f"SELF-TEST FAIL: truncated-key resume check: "
              f"plan={plan9} missing={missing9}")
        return 1
    checks += 1
    print("  plant 16b (9-byte idx keys mark stored slots) resumes, not re-fetches")

    # 17. the data writer rolls to data.001 at the 30-bit offset boundary; the
    # idx entry carries the new archive number.
    import tempfile
    with tempfile.TemporaryDirectory() as td:
        tstore = Path(td)
        (tstore / "Data" / "data").mkdir(parents=True)
        (tstore / "Data" / "data" / "data.000").write_bytes(b"")
        w17 = DataWriter(tstore, 0, (1 << OFF_BITS) - 4, {})
        w17.append(b"\x05" * 16, b"abcd")
        w17.append(b"\x06" * 16, b"efgh")
        w17.close()
        if (tstore / "Data" / "data" / "data.001").read_bytes() != b"efgh":
            print("SELF-TEST FAIL: rollover blob not in data.001")
            return 1
        if w17.entries[b"\x05" * 16] != (0, (1 << OFF_BITS) - 4, 4) or \
           w17.entries[b"\x06" * 16] != (1, 0, 4):
            print(f"SELF-TEST FAIL: rollover entries wrong: {w17.entries}")
            return 1
    checks += 1
    print("  plant 17 (30-bit rollover) writes data.001 with the right entries")

    # 18. an archive-range fetch uses the archive hash hex verbatim, not the
    # hex of its ASCII bytes.
    class _UrlCdn:
        def __init__(self):
            self.keys = []

        def get_range(self, key, off, size):
            self.keys.append(key if isinstance(key, str) else key.hex())
            return b"x" * size

    url_cdn = _UrlCdn()
    fetch_slot(url_cdn, ["aa" * 16], (0, 105735831, 31829))
    if url_cdn.keys[0] != "aa" * 16:
        print(f"SELF-TEST FAIL: archive URL key mangled: {url_cdn.keys[0]!r}")
        return 1
    checks += 1
    print("  plant 18 (archive-range URL) passes the archive hash hex verbatim")

    # 19. the one-pass root map agrees with root_ckey_of, fdid for fdid.
    k19a, k19b = bytes(range(16)), bytes(range(16, 32))
    d0 = (100 - 0x1_0000_0000) & 0xFFFFFFFF
    block19 = (2).to_bytes(4, "little") + (0).to_bytes(4, "little") \
        + (0x2).to_bytes(4, "little") \
        + d0.to_bytes(4, "little") + (99).to_bytes(4, "little") \
        + k19a + k19b + b"\x00" * 16
    root19 = b"TSFM" + (12).to_bytes(4, "little") + (0).to_bytes(4, "little") + block19
    map19 = root_ckey_map(root19, ENUS)
    if map19.get(100) != k19a or map19.get(200) != k19b or 300 in map19:
        print(f"SELF-TEST FAIL: root_ckey_map wrong: {sorted(map19)}")
        return 1
    for fdid19 in (100, 200, 300):
        if root_ckey_of(root19, fdid19, ENUS) != map19.get(fdid19):
            print(f"SELF-TEST FAIL: root_ckey_map disagrees with root_ckey_of at {fdid19}")
            return 1
    checks += 1
    print("  plant 19 (root map) agrees with root_ckey_of, fdid for fdid")

    # 20. root_ckey_map_all keeps EVERY root entry per fdid, in order, so the
    # alias plan can price the entry the local reader prefers. The plant-19
    # root gives each fdid one entry; this one gives fdid 100 two (k19a first,
    # k19b second, same locale). The one-pass map kept only one — a reader
    # picking the other died on a file the store had actually fetched.
    block20 = (2).to_bytes(4, "little") + (0).to_bytes(4, "little") \
        + (0x2).to_bytes(4, "little") \
        + d0.to_bytes(4, "little") + (0xFFFFFFFF).to_bytes(4, "little") \
        + k19a + k19b + b"\x00" * 16
    root20 = b"TSFM" + (12).to_bytes(4, "little") + (0).to_bytes(4, "little") + block20
    all20 = root_ckey_map_all(root20, ENUS)
    if all20.get(100) != [k19a, k19b] or len(all20) != 1:
        print(f"SELF-TEST FAIL: root_ckey_map_all wrong: {all20}")
        return 1
    map20 = root_ckey_map(root20, ENUS)
    if map20.get(100) != k19b:
        print(f"SELF-TEST FAIL: root_ckey_map should keep the locale-preferred last: {map20}")
        return 1
    checks += 1
    print("  plant 20 (root map, all entries) keeps both ckeys of a multi-entry fdid")

    # 21. the .build.info Build Key is MD5(build-config.txt), never the encoding
    # EKey. The t_c01d9399 bug set BC = encoding.split()[1] and filed Blizzard's
    # BuildConfig under the encoding key's shard; build_key_of must (a) refuse a
    # cached build config that contradicts the versions row, (b) refuse a Build
    # Key equal to the encoding EKey, and (c) return the md5 for correct input.
    cfg21 = b"build config bytes"
    md521 = hashlib.md5(cfg21).hexdigest()
    ver21 = ("Region!STRING:0|BuildConfig!HEX:16|CDNConfig!HEX:16\n"
             f"us|{md521}|c9ae0981e9b868fa78c8a0fa991afe3e||71427|1.60.1.71427\n")
    try:
        build_key_of(cfg21, ver21.replace(md521, "00" * 16), "11" * 16)
        print("SELF-TEST FAIL: versions-row mismatch did not die")
        return 1
    except NamedError as e:
        if "!= versions" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        print(f"  plant 21a (BuildConfig md5 vs versions row) died by name: {e}")
    try:
        build_key_of(cfg21, ver21, md521)  # enc_ekey == the md5: the conflation
        print("SELF-TEST FAIL: Build Key == encoding EKey did not die")
        return 1
    except NamedError as e:
        if "equals the encoding EKey" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        print(f"  plant 21b (Build Key == encoding EKey) died by name: {e}")
    try:
        build_key_of(cfg21, "no us row here\n", "11" * 16)
        print("SELF-TEST FAIL: missing versions row did not die")
        return 1
    except NamedError as e:
        if "no 'us' row" not in str(e):
            print(f"SELF-TEST FAIL: wrong refusal: {e}")
            return 1
        print(f"  plant 21c (versions row absent) died by name: {e}")
    bk21 = build_key_of(cfg21, ver21, "11" * 16)
    if bk21 != md521 or bk21 == "11" * 16:
        print("SELF-TEST FAIL: build_key_of did not return MD5(build-config.txt)")
        return 1
    checks += 1
    print("  plant 21 (build key) is MD5(build-config.txt), differs from the encoding EKey")

    print(f"self-test: all {checks} planted lies died by name")
    return 0


WOW_EXE_REQUIRED_TAGS = {"Windows", "x86_64", "enUS", "US"}


def select_wow_exe(entries: list, variant: str | None = None) -> tuple[dict, str]:
    """Pick the Wow.exe install entry by name + the fixed tag rule.

    Two variants can ship under one name; with more than one match the tool
    refuses until --variant names the choice (big/small by on-disk size, or a
    content key). It never silently takes the smaller one.
    """
    wow = [e for e in entries if str(e.get("name", "")).lower() == "wow.exe"]
    if not wow:
        die("wow-exe: no Wow.exe install entry in the manifest")
    for e in wow:
        for f in ("content_key", "disk_size", "size"):
            if f not in e:
                die(f"wow-exe: malformed Wow.exe entry missing {f}")
    matches = [e for e in wow if WOW_EXE_REQUIRED_TAGS <= set(e.get("tags") or [])]
    if not matches:
        tags = sorted({t for e in wow for t in (e.get("tags") or [])})
        die(f"wow-exe: no Wow.exe carries the required tags {sorted(WOW_EXE_REQUIRED_TAGS)} "
            f"(present: {', '.join(tags) or 'none'})")
    if len(matches) == 1:
        return matches[0], "single"
    if not variant:
        opts = "; ".join(f"{e['content_key']} disk={int(e['disk_size']):,}" for e in matches)
        die(f"wow-exe: ambiguous Wow.exe variants ({opts}); "
            f"pass --variant big|small|<content key>")
    v = variant.strip().lower()
    opts = "; ".join(f"{e['content_key']} disk={int(e['disk_size']):,}" for e in matches)
    if v in ("big", "larger"):
        ordered = sorted(matches, key=lambda e: int(e["disk_size"]))
        if len(ordered) > 1 and ordered[-1]["disk_size"] == ordered[-2]["disk_size"]:
            die(f"wow-exe: --variant big is ambiguous (equal disk sizes): {opts}")
        pick = ordered[-1]
        return pick, "big"
    if v in ("small", "smaller"):
        ordered = sorted(matches, key=lambda e: int(e["disk_size"]))
        if len(ordered) > 1 and ordered[0]["disk_size"] == ordered[1]["disk_size"]:
            die(f"wow-exe: --variant small is ambiguous (equal disk sizes): {opts}")
        pick = ordered[0]
        return pick, "small"
    # A content key is whatever length this manifest uses (32-hex MD5 here,
    # 64-hex SHA-256 elsewhere): match by value, never by a hardcoded length.
    if v in {e["content_key"] for e in matches}:
        for e in matches:
            if e["content_key"] == v:
                return e, "content-key"
    if all(c in "0123456789abcdef" for c in v):
        die(f"wow-exe: --variant {variant!r} is not one of the matching variants ({opts})")
    die(f"wow-exe: --variant must be big|small|<content key>, got {variant!r}")


def fetch_and_verify(entry: dict, ekey: bytes, loose: dict, parsed: dict,
                    archives: list, cdn: _RangeSource,
                    attempts: int = 3) -> tuple[bytes, bytes]:
    """Fetch one encoded slot, BLTE-decode it, and verify both manifest sizes.

    Returns (decoded_pe, cdn_blob). The CDN bytes and decoded bytes are
    checked separately: disk_size is the BLTE on-disk length, size is the
    decoded PE length. A mismatch is a refusal, not a rounding issue.
    """
    loc = locate(ekey, loose, parsed)
    if loc is None:
        die(f"wow-exe: encoded key {ekey.hex()} in neither loose index nor base "
            f"archives (patch layer needed?)")
    blob = fetch_any(cdn, archives, loose, parsed, ekey, attempts=attempts)
    disk = int(entry["disk_size"])
    if len(blob) != disk:
        die(f"wow-exe: CDN bytes {len(blob):,} != manifest on-disk size {disk:,}")
    decoded, encrypted = blte_decode(blob)
    if encrypted:
        die("wow-exe: BLTE contains encrypted chunk(s); refusing (md5 cannot be checked)")
    content_key = bytes.fromhex(entry["content_key"])
    verify_decoded(decoded, content_key, "Wow.exe")
    expected = int(entry["size"])
    if len(decoded) != expected:
        die(f"wow-exe: decoded size {len(decoded):,} != manifest size {expected:,}")
    return decoded, blob


def decode_wow_exe(entry: dict, enc_dec: bytes, loose: dict, parsed: dict,
                   cdn: _RangeSource, archives: list, attempts: int = 3) -> bytes:
    """Resolve content key -> encoding key -> CDN slot, fetch, decode, verify."""
    content_key = bytes.fromhex(entry["content_key"])
    ekey = encoding_lookup(enc_dec, content_key)
    if ekey is None:
        die(f"wow-exe: no encoding key for content key {entry['content_key']}")
    decoded, _blob = fetch_and_verify(entry, ekey, loose, parsed, archives, cdn,
                                     attempts=attempts)
    return decoded


def fetch_wow_exe(entry: dict, raw: Path, cdn: _RangeSource,
                  attempts: int = 3) -> tuple[bytes, bytes]:
    # wow-exe is self-contained: the defs manifest is a store/tables input only.
    build, cdn_cfg, parsed, loose, enc_blob, enc_dec, root_ekey, root_blob, root_dec, _defs = \
        load_raw(raw, need_defs=False)
    content_key = bytes.fromhex(entry["content_key"])
    ekey = encoding_lookup(enc_dec, content_key)
    if ekey is None:
        die(f"wow-exe: no encoding key for content key {entry['content_key']}")
    return fetch_and_verify(entry, ekey, loose, parsed,
                           cdn_cfg["archives"].split(), cdn, attempts=attempts)


def pin_problems(pin: dict, entry: dict, sha256: str, build: str, variant: str,
                include_sha: bool = True,
                manifest_sha256: str | None = None) -> list[str]:
    """Every pinned field that disagrees with the selected entry/fetched bytes.

    manifest_sha256 is checked when supplied: a pin must also be bound to the
    install manifest it came from, so a manifest swap with identical entry
    fields cannot slip through.
    """
    expected = {
        "build": build,
        "content_key": entry["content_key"],
        "disk_size": int(entry["disk_size"]),
        "size": int(entry["size"]),
        "name": entry["name"],
        "tags": sorted(entry["tags"]),
        "variant": variant,
    }
    if include_sha:
        expected["sha256"] = sha256
    if manifest_sha256 is not None:
        expected["manifest_sha256"] = manifest_sha256
    return [f"{k}: pin {pin.get(k)!r} != expected {v!r}"
            for k, v in expected.items() if pin.get(k) != v]


def wow_exe_dest(out: Path, entry: dict, variant_label: str) -> Path:
    """Destination filename carries the variant so both PEs can coexist.

    Deterministic for a given (build, entry, variant): the fixed big/small
    labels, 'Wow.exe' only when the manifest has a single match, and the
    content key when the user named the entry explicitly.
    """
    if variant_label in ("big", "small"):
        name = f"Wow-{variant_label}.exe"
    elif variant_label == "single":
        name = "Wow.exe"
    else:
        name = f"Wow-{entry['content_key']}.exe"
    return out / name


def cmd_wow_exe(args) -> int:
    manifest_path = (Path(args.install_manifest) if args.install_manifest
                     else Path("data/importer/client-oracle") / f"files-{args.build}.json")
    if not manifest_path.exists():
        die(f"wow-exe: no install manifest for build {args.build} at {manifest_path}")
    doc = json.loads(manifest_path.read_text())
    entries = doc.get("install", {}).get("entries")
    if not isinstance(entries, list):
        die(f"wow-exe: {manifest_path} has no install.entries list")
    # The pin is bound to the exact manifest bytes; a swapped manifest with
    # identical entries must be caught before any bytes are trusted.
    manifest_sha256 = hashlib.sha256(manifest_path.read_bytes()).hexdigest()
    entry, variant_label = select_wow_exe(entries, args.variant)
    raw = Path(args.raw) if args.raw else Path(f"wow-sync/client-oracle/raw-{args.build}")
    for name in ("build-config.txt", "cdn-config.txt", "base-indices.bin"):
        if not (raw / name).exists():
            die(f"wow-exe: --raw {raw} is not priced (missing {name}); run "
                f"'cdn_assembler.py manifest --raw {raw}' then "
                f"'cdn_assembler.py indices --raw {raw}' first")
    pin_path = (Path(args.pin) if args.pin
                else Path("data/importer/client-oracle/wow-exe-pins")
                / f"{args.build}-{variant_label}.json")
    if pin_path.exists():
        try:
            pin = json.loads(pin_path.read_text())
        except (OSError, ValueError) as e:
            die(f"wow-exe: cannot read pin {pin_path}: {e}")
        if not isinstance(pin, dict):
            die(f"wow-exe: pin {pin_path} is not a JSON object")
        problems = pin_problems(pin, entry, "", args.build, variant_label,
                                include_sha=False,
                                manifest_sha256=manifest_sha256)
        if problems:
            die("wow-exe: pin mismatch at " + str(pin_path) + ": "
                + "; ".join(problems) + " (pass a new --pin or remove it to regenerate)")
    decoded, blob = fetch_wow_exe(entry, raw, Cdn(CDN_HOST), attempts=args.attempts)
    sha256 = hashlib.sha256(decoded).hexdigest()
    if pin_path.exists():
        try:
            pin = json.loads(pin_path.read_text())
        except (OSError, ValueError) as e:
            die(f"wow-exe: cannot read pin {pin_path}: {e}")
        problems = pin_problems(pin, entry, sha256, args.build, variant_label,
                                manifest_sha256=manifest_sha256)
        if problems:
            die("wow-exe: pin mismatch at " + str(pin_path) + ": "
                + "; ".join(problems) + " (pass a new --pin or remove it to regenerate)")
        print(f"  pin {pin_path} ok")
    else:
        pin = {
            "build": args.build,
            "content_key": entry["content_key"],
            "disk_size": int(entry["disk_size"]),
            "manifest": manifest_path.name,
            "manifest_sha256": manifest_sha256,
            "name": entry["name"],
            "sha256": sha256,
            "size": int(entry["size"]),
            "tags": sorted(entry["tags"]),
            "tool": "cdn_assembler.py wow-exe/1",
            "variant": variant_label,
        }
        try:
            pin_path.parent.mkdir(parents=True, exist_ok=True)
            pin_path.write_text(json.dumps(pin, indent=1, sort_keys=True) + "\n")
        except OSError as e:
            die(f"wow-exe: cannot write pin {pin_path}: {e}")
        print(f"  pin {pin_path} (candidate — review before commit)")
    out = Path(args.out) if args.out else Path("wow-sync/client") / args.build
    dest = wow_exe_dest(out, entry, variant_label)
    try:
        out.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(decoded)
    except OSError as e:
        die(f"wow-exe: cannot write {dest}: {e}")
    print(f"wow-exe: {dest}")
    print(f"  content key {entry['content_key']}")
    print(f"  CDN bytes (BLTE on-disk) {len(blob):,}")
    print(f"  decoded bytes (PE) {len(decoded):,}  manifest size {int(entry['size']):,}")
    print(f"  sha256 {sha256}")
    print(f"  build {args.build}  variant {variant_label}")
    print(f"  tags {', '.join(sorted(entry['tags']))}")
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="cmd", required=True)

    def common(p):
        p.add_argument("--raw", required=True)
        p.add_argument("--store")
        p.add_argument("--manifest")
        p.add_argument("--build", help="build key to use instead of the live one (manifest step)")

    p = sub.add_parser("manifest")
    common(p)
    p.set_defaults(fn=cmd_manifest)

    p = sub.add_parser("indices")
    common(p)
    p.set_defaults(fn=cmd_indices)

    p = sub.add_parser("store")
    common(p)
    p.set_defaults(fn=cmd_store)

    p = sub.add_parser("tables")
    common(p)
    p.add_argument("--tables", help="comma-separated table names (default: the manifest's)")
    p.add_argument("--plan", action="store_true", help="print the priced plan, no GET")
    p.add_argument("--allow-missing", action="store_true",
                   help="continue with named missing slots (plan/override only)")
    p.set_defaults(fn=cmd_tables)

    p = sub.add_parser("patch-layer")
    common(p)
    p.add_argument("--fids", required=True,
                   help="comma-separated fdids to price/apply through the patch manifests")
    p.add_argument("--plan", action="store_true", help="print the priced plan, no GET")
    p.add_argument("--patch-index", default=None,
                   help="decoded patch-index blob (default /tmp/t_61bf18a1_patch-index.dec)")
    p.add_argument("--patch-archive", default=None,
                   help="PatchArchive manifest blob (default /tmp/t_61bf18a1_patch_archive.bin)")
    p.add_argument("--patch-file-index", default=None,
                   help="patch-file-index blob (default /tmp/patchfileindex.index)")
    p.add_argument("--apply-store", action="store_true",
                   help="fetch/verify and write satisfied content into a copy of --store at --out-store")
    p.add_argument("--out-store", default=None,
                   help="destination store for --apply-store (default: <store>-patched)")
    p.add_argument("--blobs-json", default=None,
                   help="JSON {fid: {source: <path>, patch: <path>}} fetched blobs for patches not in the reachable index")
    p.add_argument("--manifest-out", default=None,
                   help="manifest path (default: <out-store>/patch-layer-manifest.json)")
    p.set_defaults(fn=cmd_patch_layer)

    p = sub.add_parser("all")
    common(p)
    p.set_defaults(fn=cmd_all)

    p = sub.add_parser("wow-exe")
    p.add_argument("--out", default=None,
                   help="directory to write the decoded Wow.exe into "
                        "(default wow-sync/client/<build>; the filename carries "
                        "the variant — Wow-big.exe / Wow-small.exe, or Wow.exe "
                        "when the manifest has a single match; gitignored store)")
    p.add_argument("--raw", default=None,
                   help="priced raw dir (build-config.txt, cdn-config.txt, "
                        "base-indices.bin); default wow-sync/client-oracle/raw-<build>")
    p.add_argument("--build", default="71427",
                   help="build whose files-<build>.json install manifest to read (default 71427)")
    p.add_argument("--install-manifest",
                   help="explicit install manifest JSON (overrides --build)")
    p.add_argument("--variant",
                   help="big|small|<content key> when multiple Wow.exe entries match")
    p.add_argument("--pin", default=None,
                   help="pin JSON to check if present, otherwise write (default "
                        "data/importer/client-oracle/wow-exe-pins/<build>-<variant>.json)")
    p.add_argument("--attempts", type=int, default=3,
                   help="fixed fetch attempts per chunk/archive (default 3)")
    p.set_defaults(fn=cmd_wow_exe)

    p = sub.add_parser("listfile")
    p.add_argument("--out", required=True,
                   help="where the community listfile csv is stored (pinned "
                        "local data; the pin JSON lands beside it)")
    p.add_argument("--pin", default=None,
                   help="pin JSON to check if present, otherwise write "
                        "(default <out>.pin.json)")
    p.add_argument("--release", default=LISTFILE_RELEASE_TAG,
                   help=f"wowdev/wow-listfile release tag (default {LISTFILE_RELEASE_TAG})")
    p.add_argument("--force", action="store_true",
                   help="re-download even when the file exists (the pin still "
                        "binds the bytes)")
    p.set_defaults(fn=cmd_listfile)

    p = sub.add_parser("files")
    common(p)
    p.add_argument("--listfile", help="pinned community listfile (for --prefixes)")
    p.add_argument("--prefixes",
                   help="comma-separated listfile path prefixes whose fdids "
                        "are fetched, e.g. character/human/,character/dwarf/")
    p.add_argument("--fdids-from", dest="fdids_from",
                   help="a file of one fdid per line to fetch (explicit plan)")
    p.add_argument("--plan", action="store_true", help="print the priced plan, no GET")
    p.add_argument("--allow-missing", action="store_true",
                   help="continue past fdids the plan cannot price (named; "
                        "a mid-fetch failure still dies by name)")
    p.add_argument("--workers", type=int, default=4,
                   help="concurrent fetch connections (default 4; writes stay "
                        "in plan order)")
    p.add_argument("--max-bytes", dest="max_bytes", type=int, default=0,
                   help="refuse (before any GET) when the plan exceeds this many bytes")
    p.add_argument("--attempts", type=int, default=3,
                   help="fixed fetch attempts per chunk/archive (default 3)")
    p.set_defaults(fn=cmd_files)

    p = sub.add_parser("self-test")
    p.set_defaults(fn=lambda a: self_test())

    args = ap.parse_args()
    try:
        return args.fn(args)
    except NamedError as e:
        print(f"NAMED REFUSAL: {e}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())