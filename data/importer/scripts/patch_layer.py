"""Patch-layer support for the 71427 CDN oracle: ZBSDIFF1 applier, patch-index
mapping, and PatchArchive (PA v2) manifest parsing.

This is the implementation half of t_2d3af735.  It is deliberately strict:

* a missing/misnamed input is a named refusal (PatchLayerError), never a silent skip;
* the ZBSDIFF1 applier is a direct port of the pinned cascette-formats
  patcher (prior art in wow-sync/clones/cascette-rs, not imported code);
* the patch index / patch-file-index / PA parsers are verified against the
  71427 blobs and the repo's zbsdiff triplets.

Format notes (verified against cascette-formats and the CDN bytes):

ZBSDIFF1
  32-byte little-endian header: signature u64 "ZBSDIFF1", control_size i64,
  diff_size i64, output_size i64; then zlib-compressed control, diff and
  extra blocks (extra runs to EOF).  Control entries are 24 bytes of
  sign-magnitude i64 (diff_size, extra_size, seek_offset).  Application is
  bsdiff semantics: diff bytes are added wrapping-style to the old bytes,
  extra bytes are copied verbatim, then the old cursor seeks by seek_offset.

Patch index (build-config `patch-index`, 9,389 B decoded)
  LE header: header_size u32, version u32, data_size u32, extra_header_len u16,
  then extra header (key_size u8 + key data + extras), then block_count u32,
  then BlockDescriptor{u32 block_type, u32 block_size}.  The data block used
  here is type 8: magic 0x03, key_size u8, offset u16, count u32, then
  count entries of 61 bytes:
      source_ekey[16] | source_size u32 | target_ekey[16] | target_size u32 |
      encoded_size u32 | suffix_offset u8 | patch_ekey[16].

PatchArchive manifest (PA v2, 12,041 B for 2469304a)
  BE 10-byte header: magic "PA", version u8, key sizes 3x u8, block_size_bits
  u8, block_count u16, flags u8.  Optional extended header (flags 0x02).  A
  block table of 36-byte entries (last_key[16], md5[16], offset u32) followed
  by per-block entry lists: count u8, target_key[16], target_size u32, then
  count patches of (source_key[16], source_size u32, patch_ekey[16],
  patch_size u32, patch_index u8), terminated by a zero count.

Patch-file-index (f6a8024c, 127,748 B)
  CDN index (TACT-style) whose payload entries are 20 bytes:
  key[16] | offset u32 BE.  The file contains a sorted key table, a 20-byte
  zero-key separator, and a second table sorted by offset.  Both tables are
  returned so callers can choose the key->offset or offset->key direction.
"""

from __future__ import annotations

import struct
import zlib
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable


class PatchLayerError(Exception):
    """A named refusal inside the patch layer."""

    def __init__(self, reason: str, detail: str = ""):
        super().__init__(reason)
        self.reason = reason
        self.detail = detail

    def __str__(self) -> str:
        return f"{self.reason}: {self.detail}" if self.detail else self.reason


# ---------------------------------------------------------------------------
# ZBSDIFF1
# ---------------------------------------------------------------------------

ZBSDIFF1_SIGNATURE = 0x314446534453425A  # "ZBSDIFF1" little-endian


def _offtin(buf: bytes) -> int:
    magnitude = int.from_bytes(buf[:7] + bytes([buf[7] & 0x7F]), "little")
    return -magnitude if (buf[7] & 0x80) else magnitude


def _offtout(value: int) -> bytes:
    magnitude = abs(value)
    buf = magnitude.to_bytes(8, "little")
    if value < 0:
        buf = buf[:7] + bytes([buf[7] | 0x80])
    return buf


@dataclass(frozen=True)
class ControlEntry:
    diff_size: int
    extra_size: int
    seek_offset: int


@dataclass(frozen=True)
class ZbsdiffHeader:
    control_size: int
    diff_size: int
    output_size: int


def parse_zbsdiff_header(patch: bytes) -> ZbsdiffHeader:
    if len(patch) < 32 or patch[:8] != b"ZBSDIFF1":
        raise PatchLayerError(
            "zbsdiff: bad signature",
            f"expected ZBSDIFF1, got {patch[:8]!r}",
        )
    control_size, diff_size, output_size = struct.unpack("<qqq", patch[8:32])
    if min(control_size, diff_size, output_size) < 0:
        raise PatchLayerError("zbsdiff: negative size", patch[:32].hex())
    if 32 + control_size + diff_size > len(patch):
        raise PatchLayerError(
            "zbsdiff: truncated header blocks",
            f"need {32 + control_size + diff_size} have {len(patch)}",
        )
    return ZbsdiffHeader(control_size, diff_size, output_size)


def parse_zbsdiff_control(patch: bytes, header: ZbsdiffHeader) -> list[ControlEntry]:
    compressed = patch[32:32 + header.control_size]
    try:
        raw = zlib.decompress(compressed)
    except zlib.error as e:
        raise PatchLayerError("zbsdiff: control decompress failed", str(e)) from e
    if len(raw) % 24:
        raise PatchLayerError("zbsdiff: control block size not a multiple of 24", str(len(raw)))
    entries = []
    for off in range(0, len(raw), 24):
        diff_size = _offtin(raw[off:off + 8])
        extra_size = _offtin(raw[off + 8:off + 16])
        seek_offset = _offtin(raw[off + 16:off + 24])
        entries.append(ControlEntry(diff_size, extra_size, seek_offset))
    if not entries:
        raise PatchLayerError("zbsdiff: empty control block", "")
    return entries


def apply_zbsdiff(old: bytes, patch: bytes) -> bytes:
    """Apply a ZBSDIFF1 patch to old data, returning the new bytes."""
    header = parse_zbsdiff_header(patch)
    control = parse_zbsdiff_control(patch, header)
    diff_compressed = patch[32 + header.control_size:32 + header.control_size + header.diff_size]
    extra_compressed = patch[32 + header.control_size + header.diff_size:]
    try:
        diff_data = zlib.decompress(diff_compressed)
        extra_data = zlib.decompress(extra_compressed) if extra_compressed else b""
    except zlib.error as e:
        raise PatchLayerError("zbsdiff: block decompress failed", str(e)) from e

    out = bytearray()
    diff_pos = 0
    extra_pos = 0
    old_pos = 0
    for entry in control:
        for _ in range(entry.diff_size):
            if diff_pos >= len(diff_data):
                raise PatchLayerError("zbsdiff: diff data exhausted", "")
            out.append(((old[old_pos] if old_pos < len(old) else 0) + diff_data[diff_pos]) & 0xFF)
            diff_pos += 1
            old_pos += 1
        for _ in range(entry.extra_size):
            if extra_pos >= len(extra_data):
                raise PatchLayerError("zbsdiff: extra data exhausted", "")
            out.append(extra_data[extra_pos])
            extra_pos += 1
        if entry.seek_offset < 0:
            old_pos = max(0, old_pos - (-entry.seek_offset))
        else:
            old_pos += entry.seek_offset
    if len(out) != header.output_size:
        raise PatchLayerError(
            "zbsdiff: output size mismatch",
            f"expected {header.output_size} got {len(out)}",
        )
    return bytes(out)


# ---------------------------------------------------------------------------
# Patch index (build-config `patch-index`)
# ---------------------------------------------------------------------------

@dataclass(frozen=True)
class PatchIndexEntry:
    source_ekey: bytes
    source_size: int
    target_ekey: bytes
    target_size: int
    encoded_size: int
    suffix_offset: int
    patch_ekey: bytes


def parse_patch_index(blob: bytes) -> list[PatchIndexEntry]:
    if len(blob) < 18:
        raise PatchLayerError("patch-index: too short", str(len(blob)))
    header_size, version, data_size, extra_len = struct.unpack("<IIIH", blob[:14])
    if version != 1:
        raise PatchLayerError("patch-index: unsupported version", str(version))
    if len(blob) < header_size:
        raise PatchLayerError("patch-index: truncated header", f"{header_size}>{len(blob)}")
    # extra header (key_size u8 + key data + extra data) precedes the count
    pos = 14
    if extra_len > 0:
        key_size = blob[pos]
        pos += 1
        pos += key_size
        pos += extra_len - (1 + key_size)
    block_count = struct.unpack("<I", blob[pos:pos + 4])[0]
    pos += 4
    descriptors = []
    for _ in range(block_count):
        if pos + 8 > len(blob):
            raise PatchLayerError("patch-index: truncated block descriptor", "")
        block_type, block_size = struct.unpack("<II", blob[pos:pos + 8])
        pos += 8
        descriptors.append((block_type, block_size))
    # block data starts at header_size and is contiguous
    pos = header_size
    entries = []
    for block_type, block_size in descriptors:
        if block_type != 8:
            pos += block_size
            continue
        if pos + 14 > len(blob):
            raise PatchLayerError("patch-index: truncated block 8 header", "")
        magic, ks, off16, count, _unknown, _pad = struct.unpack("<BBHIIH", blob[pos:pos + 14])
        pos += 14
        entry_size = 3 * ks + 13
        if entry_size != 61:
            raise PatchLayerError("patch-index: unexpected key size", str(entry_size))
        for _ in range(count):
            if pos + entry_size > len(blob):
                raise PatchLayerError("patch-index: truncated entry", "")
            e = blob[pos:pos + entry_size]
            pos += entry_size
            source_ekey = e[0:16]
            source_size = int.from_bytes(e[16:20], "little")
            target_ekey = e[20:36]
            target_size = int.from_bytes(e[36:40], "little")
            encoded_size = int.from_bytes(e[40:44], "little")
            # block 8 entry layout (cascette patch_index/entry.rs, key_size 16):
            #   source_ekey[16] | source_size u32 | target_ekey[16] | target_size u32
            #   | encoded_size u32 | suffix_offset u8 | patch_ekey[16]  = 61 bytes
            # suffix_offset is a single u8 at 44; the patch key is the 16 bytes
            # at 45:61.  Reading e[44:48] as a u32 folds the key's first three
            # bytes into the suffix and shifts every key by three.
            suffix_offset = e[44]
            patch_ekey = e[45:61]
            entries.append(PatchIndexEntry(
                source_ekey, source_size, target_ekey, target_size,
                encoded_size, suffix_offset, patch_ekey,
            ))
    if not entries:
        raise PatchLayerError("patch-index: no type-8 entries", "")
    return entries


# ---------------------------------------------------------------------------
# PatchArchive (PA v2) manifest
# ---------------------------------------------------------------------------

@dataclass(frozen=True)
class PAPatch:
    source_ekey: bytes
    source_size: int
    patch_ekey: bytes
    patch_size: int
    patch_index: int


@dataclass(frozen=True)
class PAEntry:
    target_ekey: bytes
    target_size: int
    patches: tuple[PAPatch, ...]


def _pa_entries_from_block(data: bytes, block_off: int, fks: int, oks: int, pks: int):
    entries = []
    q = block_off
    while True:
        np = data[q]
        q += 1
        if np == 0:
            break
        target = data[q:q + fks]
        q += fks
        dsize = int.from_bytes(data[q:q + 5], "big")
        q += 5
        patches = []
        for _ in range(np):
            src = data[q:q + oks]
            q += oks
            ssize = int.from_bytes(data[q:q + 5], "big")
            q += 5
            pek = data[q:q + pks]
            q += pks
            psize = struct.unpack(">I", data[q:q + 4])[0]
            q += 4
            pidx = data[q]
            q += 1
            patches.append(PAPatch(src, ssize, pek, psize, pidx))
        entries.append(PAEntry(target, dsize, tuple(patches)))
    return entries, q


def parse_patch_archive(blob: bytes) -> list[PAEntry]:
    if blob[:2] != b"PA":
        raise PatchLayerError("patch-archive: bad magic", blob[:8].hex())
    version, fks, oks, pks, bsb, bc, flags = struct.unpack(">BBBBBHB", blob[2:10])
    pos = 10
    if flags & 0x02:
        pos += 2 * fks + 4 + 4 + 1
        espec_len = blob[pos - 1]
        pos += espec_len
    # find the block table: scan for a plausible start
    start = None
    for cand in range(pos, min(pos + 512, len(blob) - 36 * bc + 1)):
        ok = True
        offs = []
        p = cand
        for _ in range(bc):
            if p + 36 > len(blob):
                ok = False
                break
            offs.append(struct.unpack(">I", blob[p + fks + 16:p + fks + 20])[0])
            p += 36
        if not ok:
            continue
        good = True
        for off in offs:
            q = off
            try:
                while True:
                    if q >= len(blob):
                        good = False
                        break
                    np = blob[q]
                    q += 1
                    if np == 0:
                        break
                    q += fks + 5
                    for _ in range(np):
                        q += oks + 5 + pks + 4 + 1
                    if q > len(blob):
                        good = False
                        break
            except IndexError:
                good = False
            if not good:
                break
        if good and p == cand + 36 * bc:
            start = cand
            break
    if start is None:
        raise PatchLayerError("patch-archive: block table not found", "")
    entries = []
    q = start
    for _ in range(bc):
        q += fks + 16 + 4  # last key, md5, offset
        block_off = struct.unpack(">I", blob[q - 4:q])[0]
        block_entries, _ = _pa_entries_from_block(blob, block_off, fks, oks, pks)
        entries.extend(block_entries)
    return entries


# ---------------------------------------------------------------------------
# Patch-file-index (f6a8024c): TACT-style index of key[16] | offset u32 BE
# ---------------------------------------------------------------------------

@dataclass(frozen=True)
class PatchFileIndexEntry:
    key: bytes
    offset: int


def _parse_tact_index_entries(blob: bytes, data_start: int, record_size: int,
                             count: int, ekey_length: int) -> list[PatchFileIndexEntry]:
    out = []
    pos = data_start
    end = data_start + record_size * count
    if end > len(blob):
        raise PatchLayerError("patch-file-index: truncated entries", f"{end}>{len(blob)}")
    while pos + record_size <= end:
        e = blob[pos:pos + record_size]
        key = e[:ekey_length]
        off = int.from_bytes(e[ekey_length:], "big")
        if key == b"\x00" * ekey_length and off == 0:
            break
        out.append(PatchFileIndexEntry(key, off))
        pos += record_size
    return out


def parse_patch_file_index(blob: bytes) -> list[PatchFileIndexEntry]:
    """Parse the f6a8024c index.

    The file is a two-table TACT-style index with a 20-byte record size:
      table 1 (key-sorted): 16-byte key + 4-byte big-endian offset;
      a 20-byte zero-key separator;
      table 2 (offset-sorted): 12-byte key + 8-byte big-endian offset.
    The last 33 bytes are the footer/TOC.  Both tables are returned in file
    order with their true key length/offset width.
    """
    if len(blob) < 28:
        raise PatchLayerError("patch-file-index: too short", str(len(blob)))
    hb = blob[-13]
    footer_size = 20 + hb
    if footer_size > len(blob):
        raise PatchLayerError("patch-file-index: truncated footer", str(footer_size))
    foot = blob[-footer_size:]
    ekey_length = foot[14]
    if ekey_length != 16:
        raise PatchLayerError("patch-file-index: unexpected key length", str(ekey_length))
    limit = len(blob) - footer_size

    def rec(pos: int, klen: int, olen: int) -> PatchFileIndexEntry:
        e = blob[pos:pos + klen + olen]
        if len(e) != klen + olen:
            raise PatchLayerError("patch-file-index: truncated record", "")
        return PatchFileIndexEntry(e[:klen], int.from_bytes(e[klen:], "big"))

    entries = []
    pos = 0
    # table 1: 16+4 until the zero-key separator
    while pos + 20 <= limit:
        key = blob[pos:pos + 16]
        if key == b"\x00" * 16:
            pos += 20  # separator
            break
        entries.append(rec(pos, 16, 4))
        pos += 20
    else:
        raise PatchLayerError("patch-file-index: no zero-key separator", "")
    # table 2: 12+8 until the footer
    while pos + 20 <= limit:
        key = blob[pos:pos + 12]
        if key == b"\x00" * 12:
            # a zero key in table 2 is the end of the data, not a separator
            break
        entries.append(rec(pos, 12, 8))
        pos += 20
    if not entries:
        raise PatchLayerError("patch-file-index: no entries", "")
    return entries