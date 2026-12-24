# QA Round 26 — Reputation R1 hub: /reputation + /api/v1/reputation + nav link (live)

Date: 2026-12-23 · Assignee: dwight (card t_561f04a7) · Verdict: **PASS (1 YELLOW, no RED)**

## Deploy gate (check-sha.sh, target = card sha afa74ea from t_c4ffb9b9 landing handoff)

```
deployed_sha   afa74ea9c2d2cd29d7983910373fa7f0e20f4b0bd4c55a293dbc90e72fca79e3
target_sha     afa74ea
manifest_code  afa74ea9c2d2cd29d7983910373fa7f0e20f4b0bd4c55a293dbc90e72fca79e3
site_build     1.60.1.71542 (key 8974db196b2e67b4609f41ce1a88f552)
live_http      200  https://notthott.weedlun.me
verdict        MATCH
```

Data provenance: site build 1.60.1.71542 (key 8974db19…); hotfix applied
(5408a3ff…, 172,532 entries); defs wowdbdefs 3a7954cf. First gate invocation printed
MISMATCH with three identical SHAs (transient script race); immediate re-run against the
card target: MATCH, all three SHA sources identical. Post-round note: origin/main gained
`5d199a2` (QA-23 report + brief/FEATURES docs, PR #95) after the gate ran — `git diff
afa74ea 5d199a2 --stat` = 3 doc files, 0 code, so the verdict is unaffected.

## Ruled semantics (brief §4.2/§5/§8/§11.1) — all verified live

| Ruling | Expected | Live (afa74ea) | |
|---|---|---|---|
| R1 factions default | default view = factions | `/reputation` renders 253-row faction table | ✓ |
| page split | 50/page, 6 pages, last 3 | pages=6; p6 rows=[2819,2826,2827]; p7 → 200 `rows:[]` per §5.2 | ✓ |
| `?view=quests` | 2,644 rows, 53 pages, last 44 | total 2,644, pages=53, p53 = 44 rows | ✓ |
| internal rows kept + quiet marker | IDs 1–9, 14, 2794, 2795 | 12 rows `internal_template: true` in API; page-1 HTML shows all 12 with quiet `<span class="rep-internal">internal/template</span>` | ✓ |
| 41 / 212 split | 41 factions >0 rep quests, 212 zero | API `counts`: 41 + 212 (sums 253); page-1 HTML carries 145 "none recorded" cells | ✓ |
| world-only marker | 443 quests "Not in this client export" | full API sweep: 2,201 in-client + 443 world-only; `?view=quests&in_client=0` HTML shows the `rep-gap` marker on every row | ✓ |
| conflict = boolean/count ONLY | no ledger values in API/pages | full-corpus scan of all 59 API pages (both views): `conflict` is bool on every row (1,850 true); grep for `other_value`/`polestar`/`ledger_value`/`other_amount`/`world_value` → 0 hits. HTML chip is text-only "ledger conflict" (43 on quests p1), no amounts | ✓ |
| pair reconciliation | per-faction pair sums = 8,370 | summed `rep_pair_count` over all 253 rows = 8,370 | ✓ |
| scope sentence + provenance | §4.2 chrome | "253 factions in the client export; 2,644 quests carry a reputation-reward list in the Oracle synthesis." + "Where this came from" disclosure + breadcrumb present | ✓ |
| page_size | 50 default / 100 max | 50 default; 100 accepted (100 rows); 101 → 400 `invalid_page_size`; unknown `view` → 400 `invalid_view`; unknown faction filter → 400 `invalid_faction` with rep-less rationale | ✓ |
| nav link ships with R1 (post-QA) | present, 200 | `href="/reputation"` on home; `/reputation` → 200 | ✓ |
| OpenAPI documents path | §5.3 | `/api/v1/openapi.json` (125 KB) has `/api/v1/reputation` GET with params view/faction/q/parent/min_rep_quests/in_client/conflict/sort/page/page_size, 200/400/503, envelope schema `ReputationList` (view,total,page,page_size,pages,counts,rows); YAML at `toolkit/openapi.yaml` on afa74ea parses and matches | ✓ |

Escape check: data values HTML-escaped (`Chen&#x27;s Empty Keg`, `Jitters'`-style apostrophes);
zone column resolves name + ID ("The Barrens (ID 17)"). SSR/JS-off parity: both views are
static server-rendered `<table class="rep-table">` with `data-label` cells and `scope="col"`
headers — full content present in raw HTML, no JS dependency.

Full-corpus sweeps: all 6 faction pages + all 53 quest pages fetched and row-accounted
(253 and 2,644 rows, exact). Site rate limit (429) is aggressive — bursts of >10 req/s trip
it; QA probes were paced. Not filed: it protected itself correctly and recovered.

## Tickets

### YELLOW-1 — `#` column is not a link to `/factions/{id}` (afa74ea)
Brief §4.2 specifies the `#` column as "mono ID, link to `/factions/{id}`". Live markup is
`<span class="rep-id">1</span>` — no anchor — and `/factions/1` → 404 on this deploy.
Assessment: §9 scopes faction detail out of R1, so linking today would produce 53+ dead
links to a 404 — omitting the link is the honest choice, but it deviates from the §4.2
column contract and nothing on the page says the detail route is pending. Action for R2:
ship `/factions/{id}` and flip the span to the ruled link; do not add a "coming soon" fake.
Evidence: raw HTML p1 row 1; `curl -o /dev/null -w %{http_code} /factions/1` → 404.

### WHITE (discarded)
- `h1` carries inline `style="margin-top:20px"` — cosmetic; detector is clean, leave it.
- First check-sha run self-contradicted (MISMATCH with equal SHAs) — noted above, second
  run clean; no site defect.

GREEN: none this round.

## Impeccable gate

Detector (bundled CLI): `https://notthott.weedlun.me/reputation` and
`.../reputation?view=quests` at 1440x900 and 390x844 → **0 findings on all four**
(pre-existing 390 footer-padding baseline advisory not present on this surface).
TMPDIR=/tmp/imp-tmp; prior known advisories on other routes not re-checked (out of scope).

## Check count

24 checks (12 ruling rows + 400-validation trio + page-beyond-end + leak sweep + pair sum
+ escaping + SSR parity + nav + OpenAPI + 4 detector runs). Verdict: **PASS**.
