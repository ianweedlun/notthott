# Item-set members list item icons (`icon_id` sidecar) + hover tooltips

- **Date:** 2026-12-27
- **Base:** `9b959762db76c84788bf03228cf24e0f2a4121644716bda5da4b3a201066223e`
- **Branch:** `feat/itemset-member-icons` (backup ref `backup/is-icons-candidate`)
- **Database:** `oracle_v2_b1_prod_02a730c3` (`statements = 863,001`)

## Summary of change

1. **`head/internal/surfaces/itemsets/itemsets.go`**:
   - Added `IconID int64` to `MemberVM`.
   - Added narrow optional `itemIconQuerier` interface (`MemberIcons(ctx, itemIDs) (map[int64]int64, error)`) implemented on `poolQuerier` with a single batched SQL query against `public.v_field_provenance` (`kind = 'item' AND property = 'icon_id' AND entity_id = ANY($1)`) — 0 N+1 queries and 0 changes to `Querier` or pre-existing test fakes.
   - Mapped `memberIcons[m.ID]` into `MemberVM.IconID` in `buildDetailVM`.
2. **`head/internal/surfaces/itemsets/itemsets.templ` & `itemsets_templ.go`**:
   - In `DetailPage` member `<li>` rows, when `m.IconID > 0`, renders `<img src="/icons/<icon_id>.png" width="28" height="28" loading="lazy" alt="" class="member-item-icon rounded shrink-0 border border-neutral"/>`; when `m.IconID <= 0`, emits no `<img>` (preserving the `ITEM` badge fallback).
   - Added `data-notthott="item:<id>"` on all member `<a href="/items/<id>">` links while preserving `[Name]` and `[(name not available)]` link text and classes unchanged (no `title=` attribute).
   - Loaded `<script src="/embed/tooltips.js" defer></script>` once on `DetailPage`.
   - Regenerated `itemsets_templ.go` with `templ v0.3.1118` (byte-reproducible; 0 other `_templ.go` diffs).
3. **`head/internal/surfaces/itemsets/itemsets_member_icon_test.go`**:
   - Added hermetic unit tests covering `IconID > 0`, `IconID == 0` with `[(name not available)]`, `data-notthott` matching `href`, absence of `/icons/0.png`, single `tooltips.js` script tag, and clean degradation when `itemIconQuerier` is absent.
4. **`scripts/verify_itemset_member_icons.sh`**:
   - Self-starting preview & `EXTERNAL_BASE` read-only verifier checking 5 item sets (`201`, `1577`, `1576`, `161`, `1618`), SQL ground-truth `icon_id` accuracy, HTTP 200 on all 22 distinct `/icons/<id>.png` URLs, and Playwright `naturalWidth > 0` + hover tooltips at `1440x900` and `390x844`.

## Verification results

- **Pre-fix sabotage run (`EXTERNAL_BASE=http://127.0.0.1:8123`):** `SUMMARY pass_count=8 fail_count=14` (exit `1`).
- **`go test -v ./internal/surfaces/itemsets/...`:** 8/8 PASS.
- **`go test -count=1 ./...`:** exit `0` (all packages pass; 0 pre-existing test edits).
- **`bash scripts/verify_itemset_member_icons.sh` (`PORT=18907` & `PORT=18952`):** `SUMMARY pass_count=22 fail_count=0` (exit `0` on both ports; ports released after exit).
- **Density budget (`density_budget.py`):** `breaches: []`, `ok: true` (all 13 rows).
- **Impeccable (`/item-sets/201`, `/item-sets/1577` at `1440x900` & `390x844`):** 0 new non-advisory findings (8 pre-existing warnings on `/item-sets/201` at `1440x900` identical to `:8123`).
