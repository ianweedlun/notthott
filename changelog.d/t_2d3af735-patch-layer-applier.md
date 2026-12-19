### Changed

- **`cdn_assembler.py patch-layer --apply-store`** (new): fetch/verify and
  write only satisfied content into a copy of `--store` at `--out-store`.
  For each fid it checks every base-root content key: if the base slot's
  decoded md5 equals the content key, the slot is satisfied and no patch is
  fetched; otherwise a planned patch is applied only when the source/patch
  blobs are reachable or supplied via `--blobs-json`, and the output md5 must
  equal the content key. Anything else is a named refusal. It writes
  `patch-layer-manifest.json` with per-fid status, key sizes, md5,
  TACT/encrypted residue counts, and a stub label (build string/header field)
  when the CDN bytes are a WDC5 static stub. `--plan` remains manifest-only,
  no GET.
- **1365368**: the base slot already carries the PA target 56a65a0c
  (34,755 encoded / 72,806 decoded, md5 match, 0 encrypted chunks); the
  39ff432d/34f4e30c triplet is still priced in the plan. The target is a
  WDC5 static stub (build WOWSTATIC_1_60_1_70399, header field 1,174) — the
  CDN's bytes, labelled a stub, not full CreatureModelData.
- **841631 / 1108759 refused**: no manifest coverage. Their base slots are
  TACT/encrypted residues (6 / 10 encrypted chunks; md5 != content key;
  e.g. 11,813 B / 220,358 B decoded). No stub or substitute is written.
- **Tests:** `test_patch_layer.py` now has 9 tests (BLTE roundtrip, stub
  label, base-satisfied vs TACT refusal, and the patch path applying only
  with supplied blobs and verifying the output md5). The existing
  `cdn_assembler.py self-test` still reports all 22 planted lies died by
  name.