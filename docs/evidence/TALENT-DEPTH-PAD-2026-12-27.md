# Talent depth: seeded list padding — 2026-12-27

- Task `t_c8483c43`, branch `feat/talent-depth`, pre-fix `353e3bc4404a61b99f4c18a5fc1e08a5b251848e04983f4e343f9e6beed1238f`.
- Druid: `/talents/druid?b=761:1,762:4,921:2,763:1`.
- Mage: `/talents/mage?b=74:2,76:3,75:2`.

## CSS change

The shipped `head/static/app.css` has no `.py-1\.5` selector. The list rows had no vertical inset, and the rows met the list frame without an outer inset. Use inline `padding:8px` on both lists and `padding:10px 14px;line-height:1.5` on their rows rather than relying on new utility classes. No text, links, DOM semantics, data markers, planner logic, or tests changed. Playwright with JS off measured 8px list padding and 10px × 14px row padding, with 12px type and 18px row line height, at both sizes. All rendered rows fit horizontally.

## Seeded Impeccable results

Impeccable engine `0.1.55` via Playwright Chromium CDP. Totals include advisories; `cramped-padding` is counted on the whole page. The only allowed baseline findings are `dark-glow` on talent-tree icons and the pre-existing advisory `straggler` on `p.disclaimer.leading-relaxed`.

| Build | Viewport | Before: total / cramped | After: total / cramped | After: new Talent Order list findings |
| --- | --- | ---: | ---: | ---: |
| Druid | 1440×900 | 13 / 8 | 5 / 0 | 0 |
| Druid | 390×844 | 12 / 8 | 4 / 0 | 0 |
| Mage | 1440×900 | 172 / 168 | 4 / 0 | 0 |
| Mage | 390×844 | 171 / 168 | 3 / 0 | 0 |

Before the fix, Mage had 7 findings in Talent Order and 161 in Highest Trainable Ranks (list plus flagged rows). After the fix, the Druid scans retained four icon glows each and the Mage scans retained three each; both desktop scans retained the shared-footer advisory from the branch's pinned base. GET-only scans against current production on `:8123` found the same icon glows on both builds at both sizes, no cramped padding, and no footer advisory following the independent footer fix.

`PORT=19220 bash scripts/verify_talent_depth.sh` passed (`pass_count=17 fail_count=0`, exit 0) on the candidate preview against the read-only `oracle_v3_f1_b777b9da` DSN. The same script in external GET-only mode against the pre-fix preview on `19222` failed all four seeded detector checks (`pass_count=13 fail_count=4`, exit 1), with the original 13 checks still passing. Go build, Go vet, the targeted talent tests, and the full Go suite passed. The JS-off checks found zero page overflow and no visible text under 12px. The seeded Druid density check measured 808 reading words (no applicable route cap).
