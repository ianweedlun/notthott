# Item-Set Bonus Spell Link Hover Tooltips (2026-12-27)

- **Base:** `438c89a4527936ec56f7de5eb3e673cf2a051bae7e388fcd5b2e94cdd3bcd706`
- **Branch:** `feat/itemset-bonus-tooltips`
- **Backup ref:** `backup/isbonus-candidate`

## Summary

Extended house embed hover/focus tooltips (`data-notthott="<kind>:<id>"`) on `/item-sets/{id}` to the bonus spell links in the "Set bonuses" table. Each bonus spell `<a href="/spells/<id>">` now carries `data-notthott="spell:<id>"` whose numeric ID matches the href; link text (`[Name]` / `[(name not available)]`), class, href, table markup, member item icons, `ITEM` badges, and the single `<script src="/embed/tooltips.js" defer></script>` tag are unchanged.

## Changes

- `head/internal/surfaces/itemsets/itemsets.templ`: Replaced the bonus-spell `@render.RecordLink(sp.Href, sp.Name, nil)` call with the equivalent `<a class="link link-hover font-medium text-base-content" href={ templ.SafeURL(sp.Href) } data-notthott={ "spell:" + sp.ID }>…</a>` rendering (same `render.BracketName` name / `[(name not available)]` fallback), guarded on `sp.ID != ""` so no empty `data-notthott=""` is ever emitted (falls back to `render.RecordLink`). No `title=` attribute added; no other template region touched.
- `head/internal/surfaces/itemsets/itemsets_templ.go`: Regenerated with `templ generate` (`v0.3.1118`, byte-identical on re-run; unrelated sibling `_templ.go` drift reverted with explicit `git checkout --` paths).
- `head/internal/surfaces/itemsets/itemset_bonus_tooltip_test.go`: New hermetic tests `TestDetailBonusSpellLinksTooltipAttrsAndScript` (fixture VM with 2 bonus spell rows + 1 member item row: every `/spells/<id>` link carries `data-notthott="spell:<id>"` matching href, member `/items/` link keeps `item:`, script count == 1, no empty/mismatched `data-notthott`, link texts unchanged) and `TestDetailBonusSpellEmptyIDNoEmptyNotthott` (empty ID guard).
- `scripts/verify_itemset_bonus_tooltips.sh` (100755): Self-start preview / `EXTERNAL_BASE` read-only verification script (universal `PORT` gate 1024–65535 except 8123 + `ss -tln` refusal; inline Python `PYTHONDONTWRITEBYTECODE=1`; trap-kill preview + port-free check). Checks item sets `201`, `1577` and 3 SQL-picked random sets (`1705`, `1706`, `1707`) for `<main>` outside `<details>` bonus spell link coverage, rendered spell IDs == SQL bonus IDs, member `item:` attrs, all-page `data-notthott` / href agreement, script count == 1, `(href, text)` link-list preservation vs live prod, API `fields` deep-equality vs prod, 5 distinct spell IDs in SQL provenance, and Playwright spell + item hover / Escape / fetch-200 / 0 pageerrors / no overflow at 1440x900 and 390x844.
- `docs/evidence/ITEMSET-BONUS-TOOLTIPS-2026-12-27.md`: This evidence record.

## Verification

- `cd head && gofmt -l internal/surfaces/itemsets/` clean; `go build ./... && go vet ./internal/surfaces/itemsets/...`: exit 0.
- `cd head && go test -count=1 ./...`: exit 0 (all packages pass; pre-existing tests unmodified). New tests `-v`: `TestDetailBonusSpellLinksTooltipAttrsAndScript` PASS, `TestDetailBonusSpellEmptyIDNoEmptyNotthott` PASS.
- `templ generate` reproducibility: `itemsets_templ.go` sha256 `185b1d2dc27b9b36070f02983fc63c10afbaccd676b2952a6f6547686ea39909` before and after re-run.
- DB `public.statements` count: `863,001` (read-only query).
- `PORT=19023 bash scripts/verify_itemset_bonus_tooltips.sh`: exit 0, `SUMMARY pass_count=50 fail_count=0` (sets `201,1577,1705,1706,1707`, 14 bonus spell links covered, `href_kind_mismatches=0`, `script_tag_count=1`, link lists equal prod, API `fields` equal prod, `spell_hover_ok=true`, `item_hover_ok=true`, `cleanup_port_released` PASS).
- `PORT=19142 bash scripts/verify_itemset_bonus_tooltips.sh`: exit 0, `SUMMARY pass_count=50 fail_count=0`, port released.
- Pre-fix sabotage `EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_itemset_bonus_tooltips.sh`: exit 1, `SUMMARY pass_count=40 fail_count=9` (all 14 prod bonus links lack `data-notthott`: 3+2+3+3+3 misses; spell hover/escape checks fail at both viewports; clean failure, no traceback).
- Raw HTML parity: candidate HTML vs live prod HTML byte-identical after stripping `data-notthott` attributes on both sides for `/item-sets/201`, `/item-sets/1577`, `/item-sets/1705` (only the added attributes differ).
- `python3 toolkit/scripts/density_budget.py --base <preview> --json`: exit 0, `breaches: []` across 13 rows (attribute adds 0 words).
- `impeccable detect --json --no-advisory` candidate vs live prod: 0 new non-advisory findings (`/item-sets/201`: 8 vs 8 at 1440x900, 0 vs 0 at 390x844; `/item-sets/1577`: 6 vs 6 at 1440x900, 0 vs 0 at 390x844; all findings identical warnings).
- `cd toolkit && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest tests.test_doc_lint`: 9 tests OK, exit 0. `git diff --check` clean; 0 pre-existing `*_test.go` edits; 0 `.py` files; worktree clean after commit; previews stopped, ports 19023/19024/19142 free.
