### Added

- **`cdn_assembler.py wow-exe` fetches and pins a `Wow.exe` install entry (t_a67e4186).**
  Resolves the entry by name + the fixed tag rule (Windows, x86_64, enUS, US),
  refuses ambiguous variants without `--variant big|small|<content key>`, fetches
  through the priced CDN path (encoding key, chunked ranges, fixed retries),
  BLTE-decodes, and checks the on-disk length, md5/content key, and decoded
  length against the manifest before writing the PE. Writes a deterministic pin
  (sha256, content key, both sizes, build, tags) and checks it on later runs.
  Verified on 1.60.1.71427: 91,862,328 → 104,846,032 (sha256
  c30e1b3dbf991e37cc6e0d6482e52416f0c0620ba3f40bfbae74cae3786da795) and
  68,592,082 → 81,810,640 (sha256 29f3c0aacbafc8e7d80d22776c59b21b46fb843cf17f84d7f563c613ad70e351),
  identical on repeat runs. The PEs stay in the gitignored local store; only
  pins and records land in-tree. Both shipped variants are packed (encrypted
  `.text`; the large imports only USER32.dll), so the disassembly tiebreaker
  needs the documented unpack route — see
  `docs/decisions/2026-12-15-wow-exe-packing-and-disassembly-blocker.md`.

### Fixed

- **`cdn_assembler.py indices` wrote `base-indices.bin` in download-completion
  order, scrambling archive N onto index N when two workers raced.** The BIN1
  writer now emits key order; `blob-size validation` is 8/8.
- **The loose-file cache hardcoded 9-byte keys, but 71427 uses 16-byte keys,
  so the second run refused with "trailing bytes".** The cache is now LIC2 with
  the real key length and a size check before parse.
- **`indices` HEAD validation doubled the `/tpr/wow` path prefix (always 404)
  and a transient 404 killed the step after the indices were written.** Fixed
  the URL and added three fixed retries with no sleep.