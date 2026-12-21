# Notthott — New Session Goal

**Goal:** Make Notthott reproducible and shippable without pretending completeness.

**Start here:** Read `PLAN.md`. Then run the local install/DBCache hotfix spike for Forever `1.60.1.71542` (enUS), followed by the schema/toolkit spike and legal/rights matrix. Only then build one vertical slice.

**Definition of done for this cycle:**

- Local export with `DBCache.bin` and a manifest: build/locale/hotfix/tool/definitions, table/row counts, skipped/encrypted rows, runtime/storage, and hotfix status.
- Tested hotfix upserts/deletes/reverts; comparison against CDN-only build extraction.
- Schema/toolkit spike for `client`/`api`/`world`/`derived` layers and a gap registry.
- Legal/rights matrix for API data, official text, screenshots, art/icons, trademarks, and any future export.
- A validated vertical-slice plan: one build, item/spell search/detail, provenance, corrections, audit log, self-host docs.
- No bulk Blizzard data, no asset pack, no fake completeness, no Wowhead-replacement claim.

**Guardrails:** display-only by default; code/annotations open; Blizzard data/art not open-licensed or redistributed without review/permission; community annotations never override oracles; stop and ask when scope/legal/version is unclear.
