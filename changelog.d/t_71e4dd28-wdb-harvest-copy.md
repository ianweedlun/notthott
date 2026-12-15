### Fixed

- **The WDB capture stamper copies instead of moving (t_71e4dd28).** PR
  #591 (squash 85fe129a54) merged with `wdb_harvest.py --stamp` doing
  `path.replace(dest / path.name)` — it **moved** the live
  `Cache/WDB/<locale>/*.wdb` files out of the client's cache dir while
  the docstring, `docs/wdb-harvest.md` and the t_79ba32fe changelog all
  say **copy**; running `--stamp` as documented destroyed the client's
  cross-session cache accumulator. The two changes t_79ba32fe review
  round 315 requested never landed before the merge. This fixes the
  site (`shutil.copy2`, capture-exists refusal and digest-before-write
  order kept), rewords `wdb_parse.py --out`'s help to match the code
  (one combined NDJSON file, one line per input), and **closes the
  class**: `testing/wdb_harvest_gate.py` (CI importer job) holds the
  stamper's contract — `stamp-moves-source` (fails on 85fe129a54,
  passes here), `stamp-dest-contract` (copies + meta digests + `--verify`
  clean), `stamp-overwrite-refusal`, and byte-identical meta
  determinism.
