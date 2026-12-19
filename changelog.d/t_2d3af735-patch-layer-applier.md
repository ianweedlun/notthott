### Changed

- **`cdn_assembler.py patch-layer` and `patch_layer.py` (new): price a fid
  through the 71427 patch manifests before any GET.** The command parses the
  decoded patch index (153 entries, 69 patch blobs), the PatchArchive
  manifest (69 entries, including the 1365368 target 56a65a0c with the
  206-byte patch 39ff432d from source 34f4e30c), and the patch-file-index
  f6a8024c (408 content-key/offset records in two tables: 204 x 16+4 and
  204 x 12+8). It prints each hit with the source/target keys and sizes and
  refuses by name any fid no manifest covers. `patch_layer.apply_zbsdiff`
  applies a ZBSDIFF1 patch (the same algorithm as the pinned
  cascette-formats patcher) and the parsers are tested against the clone's
  six triplets (five with old/new; the sixth is patch-only).
- **The three blocker fids are not applicable with the reachable blobs.**
  841631 has 10 base-root content keys; none appears in the patch index, PA
  manifest or patch-file-index. 1108759 has one (07d3fd48...), also absent.
  1365368 (56a65a0c) is a PA target, but its source 34f4e30c (72,862 B) is
  not in the base root and its patch blob 39ff432d (206 B) is not in the 78
  reachable patch archives; the archive that carries them (f6a8024c, 127,748
  B) is not fetchable at `/data/` and is not a member of any `/patch/*.index`.
  The command therefore refuses 841631/1108759 with a named refusal and
  reports 1365368's manifest hit without applying a blob it cannot fetch. No
  stub or pinned subset is substituted.
- **Tests:** `data/importer/scripts/test_patch_layer.py` (unittest) checks the
  ZBSDIFF triplets, the 153-entry patch index, the 69-entry PA, the 408-entry
  patch-file-index, and the exact three-fid coverage above. The existing
  `cdn_assembler.py self-test` still reports all 22 planted lies died by name.