# Notthott — New Session Goal

## Project goal (all sessions)

Make Notthott reproducible and shippable without pretending completeness. It is a provenance-first Forever reference product, not a perfect Wowhead replacement. The public layer is free, noncommercial, and display-only; code/community annotations can be open; Blizzard data/art are not open-licensed or redistributed without review/permission.

## Use this in a new session

**This session's objective:** Run the local install/`DBCache.bin` hotfix spike for Forever `1.60.1.71542` (enUS) and produce a manifest/report. Do not attempt the full schema/toolkit/legal/vertical-slice cycle in one session unless the local install is already available.

1. Verify the install path and `.build.info` (`wowf`, build, locale, build key).
2. Export with `DBCache.bin`; record `dbcache_status`, hotfix upserts/deletes/reverts/errors.
3. Compare build-only vs hotfix-applied counts and ID/field overlap; check whether the 4,656 CDN skipped rows are recovered.
4. Write a manifest: build/locale/hotfix/tool/definitions, table/row counts, skipped/encrypted rows, runtime/storage, and clear hotfix status.
5. Keep the spike DB private; do not publish it.

**Done when:** the manifest exists and is internally consistent; hotfix status is explicit; and, if the local install/`DBCache.bin` is unavailable, you stop and report the blocker instead of faking results.

## If the local install is already available

Proceed with the same steps. Then produce the build-only vs hotfix comparison and a short recommendation for the schema/toolkit spike.

## Reference

Read `PLAN.md` for scope, spike results, phases, open decisions, and the legal position. Do not treat “finish PLAN.md” as a single task: it is a living plan with open decisions, not a one-session deliverable.

## Guardrails

No fake completeness; no bulk client data/asset packs; display-only by default; spike before public site; community annotations never override oracles; stop and ask when scope/legal/version is unclear.
