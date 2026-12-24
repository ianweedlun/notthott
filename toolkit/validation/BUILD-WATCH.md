# Build watch — WoW: Forever live build (pinned 1.60.1.71619)

**Updated:** 2026-12-23 (supersedes the 2026-12-22 1.60.1.71542 / `build-watch.json` / 6-hour crontab wiring)
**Script:** `scripts/watch_build.py` (stdlib only, no install step, stateless)
**Pinned export:** `/home/ian/notthott-data/wowf-1.60.1.71619.sqlite` (`_meta.build_version = 1.60.1.71619`, `_meta.product = wowf`, `_meta.build_key = 2544a6cbf19971cf97258bcc87b3285c`)
**Spec & rulings:** `docs/evidence/BUILD-WATCH-RECIPE-2026-12-23.md` (§4, §5, §9) and `DECISIONS-LOG.md` entry **"2026-12-23 — Build-watch wake rulings (owner, batch): single poller, 15-min monitor, TLS-only, Gate X threshold policy"** (D1–D6).

## Design — single poller, TLS-only, stateless

Per rulings D1–D4:

1. **Single poller (`--monitor`):** Hermes cron job `1a2f567f19fa` (`notthott-build-watch`, `default` profile) runs every **15 minutes** (`every 15m`, 96 GETs/day × 752 B) via `~/.hermes/scripts/notthott-watch-build.py`, which is a thin Python shim `os.execv`ing `/home/ian/projects/notthott/scripts/watch_build.py --monitor` (repo copy is the single source of truth; kills stale-copy defect D3).
2. **Monitor-hash watermark only:** `scripts/watch_build.py` is **stateless** in both `--monitor` and `--status` modes. The shared `/home/ian/notthott-data/build-watch.json` watermark and the system `crontab` `5 */6 * * *` line are retired (kills double-wake D1 and two-poller race D2).
   - `--monitor` prints one stable line `BUILD-CURRENT <live>` every tick (exit 0) and does **not** read the baseline manifest (immune to manifest moves during a re-pin). Hermes cron hashes stdout in `jobs.json` `monitor_state.last_output_hash` and wakes the agent **once** when the build string changes.
   - `--status` (operator CLI) reads `_meta.build_version` + `_meta.build_key` from the pinned manifest (read-only, fail-closed if missing/corrupt) and prints `BUILD-UNCHANGED <live>` or `BUILD-CHANGED <live> (served <pin>, build_config <hex>)` (exit 0).
3. **TLS-only fail-closed (D4):** polls only:
   ```
   https://us.version.battle.net/v2/products/wowf/versions   (primary, TLS)
   https://eu.version.battle.net/v2/products/wowf/versions   (fallback, TLS)
   ```
   Plaintext `http://{us,eu}.patch.battle.net:1119` fallback URLs are removed from the wake path so a spoofed plaintext response cannot trigger a re-pin chain.
4. **Comparison key:** `VersionsName` (`^\d+\.\d+\.\d+\.\d+$`), `BuildId` (int), and `BuildConfig` (32-hex) from the `us` row. `## seqn` and `CDNConfig` are ignored (prevents false alerts on config-only rewrites like `seqn 4207043`).

## Wake path & failure semantics (`docs/evidence/BUILD-WATCH-RECIPE-2026-12-23.md` §4.5)

- **Normal change:** `--monitor` output flips from `BUILD-CURRENT 1.60.1.71619` to `BUILD-CURRENT <new>`. Hermes cron (`1a2f567f19fa`, `deliver: inbox`, `skills: [notthott]`) wakes the `default`-profile agent, which dedupes against the kanban board and cuts `fry` assessment → `dwight` Gate X (standing churn threshold per D5) → `bender` pre-authorized re-pin. Third-party mirrors (wago/BlizzTrack) are not polled on the wake hot path (D6).
- **Fetch / parse / schema / baseline error (F1, F2, F8):** exits **2** with one line `BUILD-UNKNOWN <reason>` on **stderr** and nothing on stdout. In monitor mode, Hermes raises `⚠ Cron monitor 'notthott-build-watch' source failed`, leaves `last_output_hash` untouched, and retries on the next 15-min tick. Never emits `BUILD-CURRENT` or `BUILD-UNCHANGED` on error.
- **Edge cache (`stale-if-error=86400`, F3):** an edge outage can serve the prior versions table for up to 24 h; `BUILD-UNCHANGED` / `BUILD-CURRENT` means the version service still advertises that build.
- **PTR (`wow_classic_beta`) & region split (F9, F10):** PTR is a separate NGDP product and is not watched; the script reads the `us` row only.
- **Rollback (F11):** any `live != pin` alerts honestly in `--status` and flips `--monitor` output.

## Test evidence (T1–T9, 2026-12-23)

Run against `scripts/watch_build.py` (sha256 `4a82bff88dc9bd1fc773ee7c2059338f2070dd7297ba8a5ed303d9d7480a8fa8`) and live host state:

```text
### T1: Live --monitor (2 consecutive runs)
run1: rc=0 stdout='BUILD-CURRENT 1.60.1.71619\n' stderr='' sha256=97e4035b6991621fd334031efdf093821b969327d5add98d77ae80f562ccb528
run2: rc=0 stdout='BUILD-CURRENT 1.60.1.71619\n' stderr='' sha256=97e4035b6991621fd334031efdf093821b969327d5add98d77ae80f562ccb528
byte_identical=True

### T2: Live --status
rc=0 stdout='BUILD-UNCHANGED 1.60.1.71619\n' stderr=''

### T3: Synthetic 71620 (local mock HTTP endpoint)
monitor run1: rc=0 stdout='BUILD-CURRENT 1.60.1.71620\n' sha256=50ffef3a32ea5ae189c746c14a18f3c638d36bd11cbe5de8757da5b47a83f562 (changed_vs_T1=True)
monitor run2: rc=0 stdout='BUILD-CURRENT 1.60.1.71620\n' sha256=50ffef3a32ea5ae189c746c14a18f3c638d36bd11cbe5de8757da5b47a83f562 (changed_vs_run1=False)
status: rc=0 stdout='BUILD-CHANGED 1.60.1.71620 (served 1.60.1.71619, build_config aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa)\n' stderr=''

### T4: Junk / missing column / non-int BuildId
/junk: rc=2 stdout='' stderr='BUILD-UNKNOWN fetch failed: http://127.0.0.1:40827/junk: empty or headerless versions response\n'
/missing-col: rc=2 stdout='' stderr='BUILD-UNKNOWN fetch failed: http://127.0.0.1:40827/missing-col: versions response missing column(s): BuildConfig, BuildId, CDNConfig, ProductConfig\n'
/bad-bid: rc=2 stdout='' stderr="BUILD-UNKNOWN fetch failed: http://127.0.0.1:40827/bad-bid: unexpected BuildId value: 'notanint'\n"

### T5: Unreachable TLS endpoints
rc=2 stdout='' stderr='BUILD-UNKNOWN fetch failed: https://127.0.0.1:1/versions: <urlopen error [Errno 111] Connection refused>; https://127.0.0.1:2/versions: <urlopen error [Errno 111] Connection refused>\n'

### T6: Baseline manifest missing
--status: rc=2 stdout='' stderr='BUILD-UNKNOWN baseline unreadable (/nonexistent/nope.sqlite): file not found\n'
--monitor: rc=0 stdout='BUILD-CURRENT 1.60.1.71619\n' stderr=''

### T7: CDNConfig + seqn changed, same BuildId/BuildConfig/VersionsName
--monitor: rc=0 stdout='BUILD-CURRENT 1.60.1.71619\n' sha256=97e4035b6991621fd334031efdf093821b969327d5add98d77ae80f562ccb528 (same_as_T1=True)
--status: rc=0 stdout='BUILD-UNCHANGED 1.60.1.71619\n' stderr=''

### T8: Shim + no state watermark
~/.hermes/scripts/notthott-watch-build.py (sha256 e375866d57f4270e3ac6016857bd24d3c0e5b844c40196df2305d07fd6083820) execs /home/ian/projects/notthott/scripts/watch_build.py --monitor.
grep http:// scripts/watch_build.py -> 0 matches.
grep -r build-watch.json ~/.hermes/scripts/ scripts/ -> 0 matches.

### T9: Cron & crontab state
hermes -p default cron list -> 1a2f567f19fa [active] notthott-build-watch, Schedule: every 15m, Monitor: notthott-watch-build.py, Deliver: inbox
crontab -l -> no build-watch line (removed 5 */6 * * * ... watch_build.py)
/home/ian/notthott-data/build-watch.json -> moved to build-watch.json.retired-2026-12-23
/home/ian/notthott-data/build-watch-cron.log (0 B) -> removed
```

## Historical baseline (2026-12-22, pin 1.60.1.71542)

Prior evidence for the initial `1.60.1.71542` watcher (including `wow_classic_beta` PTR vs `wowf` live endpoint survey and `wago.tools` / `wow.tools` / `cascette-rs` source evaluation) is preserved in git history prior to this update.
