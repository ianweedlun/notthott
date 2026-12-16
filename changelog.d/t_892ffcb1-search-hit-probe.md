### Fixed

- **testing:** the page gate's supplied-tree mode now proves the loaded search index is USED, not merely flagged: the zero-state harness runs a second probe — a name taken deterministically from the shipped index, from the end, outside the bounded slice — and requires the loaded run to render that entry's link (a shell that sets `loaded` but discards the fetched rows passed every miss probe and then answered a real name with "not in the KB"), and the degraded run to stay qualified for that same out-of-slice name (t_892ffcb1, the discovery seat's residual from the #525 verification).
- **testing:** the self-test grows the matching plant — the discarded-index lie dies `FAIL search-zero-state` by name (31 plants, was 30).
- **ci:** the page-gate step runs `--also-supplied`, exercising the supplied-tree rules over the fixture tree it just rendered; real-scale supplied runs stay manual by construction.
