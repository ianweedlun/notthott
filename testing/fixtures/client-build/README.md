# The client-build fixtures (reboot tree)

The predecessor tree kept `versions-<build>.txt` fixtures: recorded responses
of Blizzard's version service, which its CI diffed to detect client build
bumps. This directory re-establishes that pattern for the reboot (consulted,
not imported): the recording is the product `wowf` — the Blizzard product
whose versions file carries the Forever client's `1.60.1.x` build family —
fetched from `https://us.version.battle.net/v2/products/wowf/versions`.

- `versions-wowf-71427.txt` — the verbatim version-service response recorded
  2026-12-14: the live product was at build `1.60.1.71427`, one build ahead
  of the then oracle pin `1.60.1.71346` (the build the KB carries). The
  t_ddf52eff re-pin (same day) moved the oracle pin to `1.60.1.71427` on a
  measured diff, so the recording now sits at the pin; its sha256 is pinned
  in `data/importer/client-oracle/manifest.json`.

`testing/client_build_watch.py` owns the semantics: `--check` validates the
recording offline against the manifest's pin, `--watch` re-fetches the live
response and flags any movement past the recording (exit 10, named), and
`--self-test` proves each lie dies by name. Do not edit a recording to fit a
gate: re-record from the live service when a bump has been triaged, and note
the triage in the changelog entry that carries the new pin.
