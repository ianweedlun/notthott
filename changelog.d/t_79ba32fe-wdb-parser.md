### Added

- The WDB miner's parser scope (t_79ba32fe): a deterministic parser for
  the client's `Cache/WDB/<locale>/*.wdb` runtime caches
  (`data/importer/scripts/wdb_parse.py`) — 24-byte header check,
  record walk by the length-prefix framing alone, and payload decoders
  for questcache v12, creaturecache v4 and gameobjectcache v4 ported
  from the pinned polestar clone. Every structural fault is refused by
  name (truncated record, zero-length marker mid-file, wrong signature,
  build mismatch, record version mismatch, leftover payload bytes); a
  per-record decode refusal is named in both the JSON and on stderr and
  fails the run.
- `testing/wdb_parse_gate.py`: 15 hermetic cases — golden round-trips
  for the three decoders plus planted defects, each of which dies by
  name; wired into CI's importer job.
- `data/importer/scripts/wdb_harvest.py`: stamps a capture (explicit
  build, locale, session date, origin, injected `--now` — never a
  clock) into a pinned capture dir with a per-file sha256 meta.json;
  `--verify` recomputes and refuses drift by name. Never overwrites a
  capture.
- `docs/wdb-harvest.md`: the harvest procedure — where the cache lands
  under the install root, the supervised-session and headless-run
  shapes, the binding coverage rule (no server mass-querying), and the
  stamp-before-parse rule.
- `docs/data-precedence.md`: the runtime-cache capture tier ("the
  client captured from the server at build 71427") — field-scoped,
  ranked above the server dump and KB for captured fields, and answering
  nothing until the first real flush passes the decode-validation gate
  against the oracle-derived world DB.
- `testing/no_model_gate.py`: `wdb_parse` joins the first-party import
  allowlist — its gate imports the parser for the record constants the
  encoders must mirror (added by card t_79ba32fe).
