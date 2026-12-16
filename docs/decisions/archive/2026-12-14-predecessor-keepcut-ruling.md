# Predecessor keep/cut ruling — the full sweep

**Date:** 2026-12-14
**Ruling by:** the owner (Ian), approving the full-sweep review this date.
**Status:** recorded owner decision; merges on green checks.

Every module, page, data asset, gate and doc in the predecessor snapshot
(`~/backups/notthott-public-snapshot-20261205.git`) reviewed once, with a
verdict. Nothing is deleted — the snapshot stays consult-only (#511);
"cut" means not in the reboot's path, each cut carrying its named
return condition.

## Modules

| Predecessor | Verdict | Where / return condition |
|---|---|---|
| `wow-chat` (the site) | **keep — reborn** | `site/` now; ask/chat per the hassil ruling |
| `wow-sync` (data engine) | **keep — reborn** | `data/`; CDN client-build configs and the contentless-FTS rule in active use |
| `wow-timeline` | **keep the capability** | CAPABILITIES `timeline` row; cheap with a versioned KB |
| `wow-learning` (gap ledger) | **cut for now, keep the idea** | returns when visitors leave gaps to transcribe |
| `wow-character` | **cut** | returns with the addon (standing authority R6) |
| `wow-leveling` | **cut from 1.0** | a post-core "plus"; second engine, not the spine |
| `wow-auction` | **cut** | returns when market pages have real house data |
| `wow-assistant` | **cut** | the Hermes crew is this; never visitor-facing |
| `lab/` | **reference only** | mined (chat DESIGN, FTS trap); nothing ships |

## Data assets

- `wow_forever.db` — gone, **replaced**: wago.tools DB2 ETL corpus at
  build 1.60.1.71346 (PR #514).
- Client-build CDN configs — **keep**, update per build.
- Question corpus (63 probes) — **keep**: the ask-engine acceptance bar.
- `ah_cache.db`, character folders, dump corpus — cut with their modules.

## Gate patterns to port (re-derived, never imported)

Port with the capability that needs them: `capability_gate` (route ↔
schema probe; a card not on the surface map is not work) when pages
multiply; `design_gate`'s ship bar (≤2 clicks from a door, a11y measured
in a browser, 390px first-class, empty/error/unknown states, every
refusal offering a next step) with the first styled surface;
`portability` (no home paths — the #510 lesson) soon;
`search_eval`/`ask_eval`, `docs_gate`, `torture_loop` with their
capabilities. Cut with their modules: `money_contract`,
`auction_stress`, `addon_release` (returns with the addon),
`learning_gate`.

## Docs

`data-precedence` reborn (#507); the design-system rulings recorded
(#515); `duplicate-scan-report` was a one-time audit — dropped. Two
owner-only facts from `SUCCESSION.md` stay alive:

1. **`notthott.bot` expires 2027-12-03**, transfer-locked until
   ~2027-02-01 — an owner calendar item; the domain does not fork with
   the licence.
2. The DNS plan (Cloudflare DNS → DDNS → the owner's NPM, only the app
   port public) is the recorded go-live path, consistent with the
   no-reverse-proxy hard line.

The reboot writes its own succession doc when it goes live.
