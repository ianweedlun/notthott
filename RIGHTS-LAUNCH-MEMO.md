# Notthott — Public Launch Rights Decision Memo

**Status:** Draft for owner/counsel review — 2026-12-21  
**Scope:** WoW: Forever `1.60.1.71542` (enUS); public website/API/data pages derived from client data. No Retail/Classic mixing. Private/internal builds are out of scope.  
**Status of gate:** Public launch: **NO-GO**. Private/internal build: **CONDITIONAL GO**.  
**Not legal advice.** This memo records product-rights decisions; it is not a legal opinion.

## 1. Decision requested

1. Choose the data strategy: **(a)** written permission for client data, **(b)** registered API-only, or **(c)** original/user-generated only. No silent mixing.
2. Decide public launch: proceed only when G1–G8 clear, or explicitly accept risk with counsel.
3. Approve optional client art under the owner’s recorded risk acceptance, with no asset pack/downloads, and keep a text-only fallback.

## 2. Bottom line

The public terms do not clearly grant a public-website right over client-derived data.

- **EULA (2024-03-21):** revocable, non-sublicensable, non-exclusive license for personal/non-commercial entertainment; Blizzard owns virtual content, data, and communications.
- **Legal FAQ (undated):** one copy, home/noncommercial/personal use, retain notices, no alteration, revocable.
- A public site serving many users a normalized/searchable index is not clearly one “home” copy or unaltered. Text-only pages reduce art/icon exposure, but names, levels, and item text are still client data.
- **Wowhead FAQ** says Wowhead is in the official fansite program, but only self-attests; its terms, date, and application process are not public.
- **Developer API ToU (2019-10-01)** is a separate, narrower license for registered applications; it is not a backdoor to client DB2 data.
- No written Blizzard permission or fansite agreement has been obtained.

## 3. Gates that must clear before public launch

| Gate | Clears when | If not |
|---|---|---|
| **G1. Written permission / fansite agreement** | Blizzard or authorized program covers public display, derived/indexed data, API distribution, art/screenshots, duration, revocation, territory, attribution/trademarks | No public client-data site or API |
| **G2. Data strategy** | Choose and document one path: written permission, registered API-only, or original/user-generated only | Private/local only; no launch |
| **G3. Art/icon policy** | Art optional under owner risk acceptance; approved icons/screenshots only; outside repo/build/source; no asset pack/downloads | Takedown/rollback or no public pages |
| **G4. API compliance** | Registered app; full ToU; rate limits; no premium/monetization; privacy policy; breach notice; attribution; deletion/revocation | No public API |
| **G5. Licenses** | Contributor agreement (CC BY 4.0 proposed); code license decision; schema license; third-party notices | No public code/annotation release under a clear license |
| **G6. Name/domain/trademark** | Clearance search; domain check; avoid Blizzard marks in title/URL; disclaimer | Another name/domain |
| **G7. Takedown/revocation and self-host boundary** | Fast removal; no irreversible bulk mirrors; self-host code/schema only, data under separate permission; no bulk export | Delay launch |
| **G8. Official text/news** | Short quotes/fair use; no bulk; retrieval dates; Website Terms reviewed | API/own summaries only; no quoted bulk |

## 4. Low-risk posture if pursuing public launch

- Text-only fallback; optional client art/icons/screenshots only under the owner’s recorded risk acceptance, kept outside repo/build/source; no asset pack/downloads.
- No bulk export, data dump, asset pack, or mirror.
- No premium, paywall, ads tied to data, or data sales.
- Attribution, non-endorsement disclaimer, build/locale/hotfix provenance, privacy policy, takedown path.
- If using the API: registered application, full ToU, rate limits, no monetization, no bulk, delete on termination.
- Official news: short attributed quotes only; no bulk; record retrieval dates.
- Community annotations: contributor agreement required; they never override oracles.
- Do not describe “display-only” as a legal basis; it does not solve the client-data question.

## 5. Risk acceptance

The owner may choose to launch despite open gates. That is a business/legal risk decision, **not** rights clearance. If accepted, record:

- who accepts, date, and exact scope;
- what is accepted and what remains forbidden (bulk export, asset pack, monetization); client art only within the approved scope;
- counsel review or explicit deferral;
- takedown/rollback and incident plan;
- review triggers (new terms, takedown request, legal complaint, launch scope change).

Without that record, public launch remains **NO-GO**.

## 6. Recommendation

1. Build the private ask-engine spike now.
2. Decide data strategy, code license, and name/domain.
3. Get counsel review or explicit risk acceptance.
4. If written permission arrives, update the rights matrix/legal gate and re-run the verdict.
5. If API-only, build against the official API and do not use client DB2/index data.
6. If original-only, use no client data at all.

## 7. Sign-off

**Owner:** ____________________  **Date:** ____________  
**Counsel (if used):** ____________________  **Date:** ____________

**Decision:**  
- [ ] Public launch approved when G1–G8 clear  
- [ ] Risk accepted with limits documented  
- [ ] No public launch