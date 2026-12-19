"""Tests for the patch-layer applier and manifest mapping (t_2d3af735).

The ZBSDIFF applier is tested against the pinned cascette-formats triplets in
the clone.  The 71427 manifest parsers are tested against the decoded blobs
from the blocker state (PATCH_INDEX_71427 etc.); when those blobs are not
present the test skips with the path it needs rather than substituting a
stub or a pinned subset.

Run: python3 -m unittest test_patch_layer -v
"""

from __future__ import annotations

import os
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import patch_layer as pl  # noqa: E402

CLONE = Path("/home/ian/projects/notthott/wow-sync/clones/cascette-rs")
FIXTURES = CLONE / "crates/cascette-formats/test_fixtures/zbsdiff"

# Decoded blobs from the blocker state (see t_61bf18a1-state-and-blocker.md).
PATCH_INDEX_71427 = Path(os.environ.get("PATCH_INDEX_71427", "/tmp/t_61bf18a1_patch-index.dec"))
PATCH_ARCHIVE_71427 = Path(os.environ.get("PATCH_ARCHIVE_71427", "/tmp/t_61bf18a1_patch_archive.bin"))
PATCH_FILE_INDEX_71427 = Path(os.environ.get("PATCH_FILE_INDEX_71427", "/tmp/patchfileindex.index"))

# The three fids and their base-root content keys (verified against the raw
# 71427 root: 841631 has 10 root entries, 1108759/1365368 one each).
FDIDS = {
    841631: ["50e1817eb3607678d48894aba0a2c918", "2136df5ab936f25aee29f080484c640f",
             "6c7a426928135623250b87068e9c216a", "f20fd69ac81c32bcb8d93b73b2957a04",
             "4915ec7b1fe7ca8238d77aff83fd4d73", "4ee0f13a0f72bc264f8c18945a11a3e5",
             "5a8b3fabc0ada0aad9aef3d32f19aa8e", "3489d7becb3bced6e7cd0cac6f0f1a71",
             "a54ab1946c8426d996b93eb12dd5ff81", "6b232c9a50fcac785687a997c8ea3fc1"],
    1108759: ["07d3fd4804e9fa2b304eaac126d34618"],
    1365368: ["56a65a0c4e0d5ef16fa7debbfa9c9146"],
}


def _blob(path: Path) -> bytes:
    if not path.is_file():
        raise unittest.SkipTest(f"71427 blob missing: {path} (set PATCH_INDEX_71427 / "
                               f"PATCH_ARCHIVE_71427 / PATCH_FILE_INDEX_71427)")
    return path.read_bytes()


class PatchLayerTests(unittest.TestCase):
    def test_zbsdiff_applier_matches_pinned_triplets(self):
        patches = [p for p in FIXTURES.glob("*.zbsdiff")
                   if (FIXTURES / (p.name[:-8] + ".old")).is_file()
                   and (FIXTURES / (p.name[:-8] + ".new")).is_file()]
        self.assertGreaterEqual(len(patches), 5, f"no ZBSDIFF triplets in {FIXTURES}")
        for patch in patches:
            base = patch.name[:-8]
            old = (FIXTURES / (base + ".old")).read_bytes()
            new = (FIXTURES / (base + ".new")).read_bytes()
            self.assertEqual(pl.apply_zbsdiff(old, patch.read_bytes()), new, patch.name)

    def test_patch_index_71427_shape(self):
        entries = pl.parse_patch_index(_blob(PATCH_INDEX_71427))
        self.assertEqual(len(entries), 153)
        self.assertTrue(all(e.source_size > 0 and e.target_size > 0 for e in entries))
        self.assertEqual(len({e.patch_ekey for e in entries}), 69)

    def test_patch_archive_71427_shape(self):
        entries = pl.parse_patch_archive(_blob(PATCH_ARCHIVE_71427))
        self.assertEqual(len(entries), 69)
        # The 1365368 content key is a PA target with the 206-byte patch
        # 39ff432d..., sourced from 34f4e30c... (72,862 B), which is not in
        # the base root; the patch blob is not in the 78 reachable archives.
        target = bytes.fromhex("56a65a0c4e0d5ef16fa7debbfa9c9146")
        hits = [e for e in entries if e.target_ekey == target]
        self.assertEqual(len(hits), 1)
        self.assertEqual(hits[0].target_size, 72806)
        self.assertEqual([(p.source_ekey.hex(), p.patch_ekey.hex(), p.patch_size)
                          for p in hits[0].patches],
                         [("34f4e30cddd7c54e343c2a13aaeb34f6",
                           "39ff432d303e5ed942ab9d6b48c0ea12", 206)])

    def test_patch_file_index_71427_shape(self):
        entries = pl.parse_patch_file_index(_blob(PATCH_FILE_INDEX_71427))
        self.assertGreater(len(entries), 0)
        self.assertTrue(all(e.key and e.offset > 0 for e in entries))
        # The index maps patch content keys, not file content keys; none of
        # the three fids' content keys are patch content keys.
        fids = {bytes.fromhex(ck) for cks in FDIDS.values() for ck in cks}
        self.assertFalse(any(e.key in fids for e in entries))

    def test_three_fids_are_not_applicable_with_reachable_blobs(self):
        """The acceptance constraint: no stub/substitute; report the truth."""
        pi = pl.parse_patch_index(_blob(PATCH_INDEX_71427))
        pa = pl.parse_patch_archive(_blob(PATCH_ARCHIVE_71427))
        pfi = pl.parse_patch_file_index(_blob(PATCH_FILE_INDEX_71427))
        for fid, cks in FDIDS.items():
            covered = []
            for ck in map(bytes.fromhex, cks):
                if any(e.source_ekey == ck or e.target_ekey == ck for e in pi):
                    covered.append(("patch-index", ck.hex()))
                if any(e.target_ekey == ck or any(p.source_ekey == ck for p in e.patches)
                       for e in pa):
                    covered.append(("patch-archive", ck.hex()))
                if any(e.key == ck for e in pfi):
                    covered.append(("patch-file-index", ck.hex()))
            # 1365368 is a PA target, but the source 34f4e30c is not in the
            # base root and the patch blob 39ff432d is not in the 78 archives.
            if fid == 1365368:
                self.assertEqual(covered, [("patch-archive", "56a65a0c4e0d5ef16fa7debbfa9c9146")])
            else:
                self.assertEqual(covered, [], (fid, covered))


if __name__ == "__main__":
    unittest.main()