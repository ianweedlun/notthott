# Phase 3 — Legal/rights gate

**Status:** complete 2026-12-21  
**Full matrix:** `../wow-kb/notthott-legal-rights-matrix.md` (working copy outside the repo)  
**Scope:** WoW: Forever only; build `1.60.1.71542`, enUS.  
**Not legal advice.** This is a product-rights gate, not a legal opinion. No written Blizzard permission or fansite agreement has been obtained.

## Verdict

- **Phase 4 vertical slice: CONDITIONAL GO** — spec, private/local build, and docs only. No public site, public API, data dump, art pack, or bulk export.
- **Public launch: NO-GO** until G1–G8 clear.
- **Phase 5 validation: CONDITIONAL GO** for internal comparison against official public sources; no launch or public API until G1–G8 clear.

The plan's earlier line that the Legal FAQ "supports a noncommercial, fansite-style public display layer" was too strong. The FAQ grants one copy for **home, noncommercial, personal use** and bans alteration. A public site serving many users a derived search index is not clearly one home copy or unaltered. Wowhead's official fansite status is the only public precedent, but Wowhead only self-attests and its terms are not public. The Developer API is a separate, narrower license.

## What the record says

- **EULA (last revised 2024-03-21):** license, not sale; Blizzard owns virtual content, data, and communications; personal/non-commercial entertainment only; revocable, non-sublicensable, non-exclusive; no transfer; no unauthorized mining/interception.
- **Legal FAQ (undated):** one copy; home, noncommercial, personal use; retain notices; no sublicense/assign/transfer; no alter/decompile/reverse engineer; revocable; no hacks/cheats; no emulated servers; patches/demos mirroring only; no merch/adaptations; no unsolicited submissions.
- **Wowhead FAQ (undated):** "We certainly are! Wowhead is part of the official fansite program." Self-attestation only; no terms, date, or application process located. The historical Fan Site Program was revamped in 2011; current terms are not public.
- **Developer API ToU (last updated 2019-10-01):** limited, revocable license for registered Applications to distribute Data to end users for personal use; no premium/charges/monetization; no selling/licensing; no physical product; no data mining outside the API; 36,000 calls/hour, 100/sec, 50 clients; attribution; privacy policy; breach notice; no Blizzard trademark in title/URL; no implied endorsement; revocable.
- **Code:** repo `LICENSE` is AGPL-3.0. MIT/Apache-2.0 is a proposal, not adopted. AGPL's network source obligation is a real operational commitment; choose deliberately before shipping.
- **Name:** "Notthott" is already in use by the owner's other projects. A formal clearance/domain check is still required; avoid Blizzard marks in title/URL; include a non-endorsement disclaimer.

## Gates

| Gate | Clears when | If not |
|---|---|---|
| G1 Written permission/fansite agreement for public client-data display and derived data | Blizzard or authorized program covers public display, derived data, API, art/screenshots, duration, revocation, territory, attribution | No public client-data site/API |
| G2 Data strategy | Choose and document: written permission, registered API-only, or original/user-generated only; no silent mixing | Private/local only |
| G3 Art/icon policy | Art optional under owner risk acceptance; approved icons/screenshots only; outside repo/build/source; no asset pack/downloads | Takedown/rollback or no public pages |
| G4 API compliance | Registered app; full ToU; rate limits; no premium/monetization; privacy policy; breach notice; attribution; deletion/revocation | No public API |
| G5 Licenses | Contributor agreement (CC BY 4.0 proposed); code license decision; schema license; third-party notices | No public code/annotation release under a clear license |
| G6 Name/domain/trademark | Clearance search; domain check; avoid Blizzard marks; disclaimer | Another name/domain |
| G7 Takedown/revocation and self-host boundary | Fast removal; no irreversible bulk mirrors; self-host code/schema only, data under separate permission; no bulk export | Delay launch |
| G8 Official text/news | Short quotes/fair use; no bulk; retrieval dates; Website Terms reviewed | API/own summaries only |

## What phase 4 may and must not do

**May:** design/build privately with the private spike DB or synthetic fixtures; implement the canonical read model, provenance, availability, correction flow, audit log, and self-host docs; use public official sources for validation with short quotes; keep spike DBs private.

**Must not:** publish a site/API/data dump/art pack; serve client-derived data publicly; claim "display-only" as a legal basis; serve client art from repo/build/source or without owner approval; provide bulk export; let annotations override oracles.

Text-only pages reduce art/icon exposure but do **not** solve the client-data display question. Names, levels, and item text are still client data.

## Definition of done / next

- Matrix written; this summary committed; `PLAN.md` updated with the go/no-go.
- Owner decisions recorded: data strategy, code license, name/domain.
- Counsel review scheduled or risk explicitly accepted.
- **Next gate:** phase 4 spec and private build; public launch stays blocked until G1–G8 clear. If written permission arrives, update this gate and re-run the verdict.