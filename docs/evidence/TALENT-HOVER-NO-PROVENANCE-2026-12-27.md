# Talent hover: no provenance row or raw formula tokens

Candidate base: `6bec6965e238931f5be816baf6f6513f0f8aec7189758346c29e0ddfb458b685`. The main advance from the tested base `7b9d12c16cd0d808da7c30dd9bb7a47ed8044595f869830bba13983f9866744f` touched only the rare-pin verifier and its evidence. The talent patch ID was unchanged by rebase.

The talent hover no longer creates a provenance row. Both the initial talent description and the spell API fallback omit whole sentences containing unresolved formulas; when no usable sentence remains, the tooltip directs readers to the spell page. The change leaves record-page provenance drawers and calculator allocation logic untouched.

## Chromium verification

- `PORT=19351 bash scripts/verify_talent_clean_hover.sh`: exit 0, `SUMMARY pass_count=34 fail_count=0`.
- `MODE=prefixed PORT=19351 bash scripts/verify_talent_clean_hover.sh`: exit 1 with `PRE_FIX_SIGNATURE: production still renders a Source: provenance row`, `SUMMARY pass_count=0 fail_count=1`. This uses GET only against `127.0.0.1:8123` and starts no server.

| Route | 1440×900 hovers | 390×844 hovers |
| --- | ---: | ---: |
| `/talents/druid` | 8 | 8 |
| `/talents/mage` | 8 | 8 |
| `/talents/warrior` | 8 | 8 |
| `/talents/druid?b=762:5` | 8 | 8 |

Each checked tooltip was visible and inside the viewport, with visible text at least 12px and no provenance element, provenance labels, or raw formula tokens. All 24 unique spell links returned HTTP 200. The seeded talent showed rank 5; a fresh build went from 0 to 1 point, showed rank 1 on hover, and returned to 0 after right-click. No page errors were recorded.

Two full `innerText` samples:

```text
TALENT
Starlight Wrath
Rank 0/5
Description (spell; client talent description empty)
Formula values are shown on the spell page.
Prerequisite: none
[Starlight Wrath] spell #16814
```

```text
TALENT
Nature's Grasp
Rank 0/1
Description (spell; client talent description empty)
Castable while shapeshifted.
Prerequisite: none
[Nature's Grasp] spell #16689
```

## Regression gates

- `PORT=19352 bash scripts/verify_talent_prereq.sh`: exit 0, `SUMMARY pass_count=12 fail_count=0`; Impeccable reported zero findings at 1440×900 and 390×844.
- `PORT=19354 bash scripts/verify_talent_unspent.sh`: exit 0, `SUMMARY pass_count=16 fail_count=0`; includes seeded planner SSR with JavaScript disabled.
- `PORT=19353 bash scripts/verify_talent_ui_parity.sh` under `bwrap` with an ext4 `/tmp` bind and the read-only production DSN: exit 0, `SUMMARY pass_count=46 fail_count=0`. Before the authorized literal corrections, both clean base and candidate had 44 passes and two failures. The corrected level-20 assertion observes `{"avail":"8","cap":"11"}` and still checks the cap and status. The corrected level-10 assertion observes `{"avail":"0","beforeCapRank":"0","afterCapRank":"0"}` and still requires the attempted click not to change rank. The tooltip check passed with `descLen=43` and `prov=""`.
- Go build, vet, targeted talents tests (`ok`, `0.057s`), and the full hermetic Go suite (51 passing packages, four without tests) exited 0. Doc lint passed 9 tests. `node --check`, shell syntax checks, and `git diff --check` exited 0. Direct helper checks passed for `$/1000;S1`, `$s2%`, `$s1`, `$x1`, decimal-safe sentence preservation, and no-token text identity.
- Full-page Method M density on port 19355 matched the deployed base on all four routes (749, 1,581, 796, and 776 reading words, respectively). The budget file at the deployed SHA has no `/talents` rows; no baseline was changed.
- No listeners remained on ports 19350–19359. No production service changes were made.
