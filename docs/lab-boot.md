# Lab boot: running the Wow client headless (measured 2026-12-15, wowf 1.60.1.71427)

This is the in-repo port of the host-side lab notes on booting the
Windows client headless on Linux — the factual procedure, no host
state, no secrets. It is the reference for the harness half of the
WDB capture route (`docs/wdb-harvest.md`); the binding coverage rule
lives there and is not restated here. The lab's game-data store does
not need any of this: the oracle is assembled from the CDN
(`docs/CONTRIBUTING-DATA.md`). The boot lane exists to reach
login/char-select and to collect crash dumps, not to produce data.

## Layout that works

`<root>/.build.info` + `<root>/Data/` (the CASC store) +
`<root>/game/Wow.exe` (plus `game/WTF/Config.wtf`). The relaunched
process resolves `Data/` against the **parent of the exe dir**;
`.build.info` and the module logs come from `game/`.

- `.build.info` minimal shape that passes module load — header
  `Branch!STRING:0|Build Key!STRING:0|CDN Key!STRING:0|Product!STRING:0|Version!STRING:0|Active!32:0`,
  one row `us|<BuildConfig>|<CDNConfig>|wowf|<version>|1`. A full
  14-column shape (Install Key / IM Size from the BuildConfig's
  `install`/`install-size`, CDN path `tpr/wow`, hosts, servers, tags)
  behaves identically — the extras do not help.
- `Config.wtf` cvars that skip first-run dialogs:
  `SET portal "US"`, `SET textLocale "enUS"`, `SET audioLocale "enUS"`
  (real names, present in the exe's `.rdata`; `locale`/`installLocale`
  are ignored), plus `showScreenNarrationDialog`,
  `showPhotosensitivityWarning`, `playIntroMovie` = 0.

## Boot harness

- GE-Proton (GE-Proton11-19 measured) via umu:
  `umu-run Wow.exe -console` under a persistent Wine prefix.
- Headless video: Xvfb + `xdotool` for input + ffmpeg screenshots on
  a loop. A black screenshot is not a failure — wait and re-shoot;
  enumerate real windows with `xwininfo -root -tree`.
- Software Vulkan: `VK_ICD_FILENAMES=lvp_icd.json` (llvmpipe).
- Wine modal dialogs: read the OK button's coordinates off a live
  screenshot, never guess them; OK-only modals exit the process (with
  `umu waitforexitandrun` there is no relaunch — the process tree just
  ends).

## The CAS wall (why the client does not boot offline)

Two failure modes, so nobody re-derives them:

1. **Version service reachable** — the client resolves the product as
   RETAIL online, downloads retail content (~437 MB) into `Data/`,
   then dies with
   `ERROR #134 Invalid schema WOWSTATIC_12_1_7_71067 for Table StartupFiles`.
   That schema string is the label of the retail blob it just fetched;
   the wowf content already on disk is fine. The store was
   contaminated, not broken.
2. **All :443 blackholed** (an `LD_PRELOAD` `connect()` hook) — the
   offline fallback WORKS: the UI renders against the local store, no
   retail contamination. But CAS init then fails with an OK-only
   dialog: "The CAS system was unable to initialize: Unable to
   retrieve CAS from build info file. No active install info found",
   plus the failed versions fetch
   (`us.version.battle.net/v2/products/versions`, HTTP 406). OK = clean
   exit, no dump.

Conclusion from the bootable-store card (`t_8fca9135`): the missing
piece is **service-side install info** — Battle.net Agent state;
`.product.db` is the suspect — not any local file. The named successor
lever is a Battle.net lab install as a diff reference (lab scaffolding
only; the CDN-only data ruling stands,
`docs/decisions/2026-12-14-client-oracle-cdn-extraction-ruling.md`).

### Hook notes (the :443 blackhole)

- The version-server IP **rotates** (8.232.70.12, 34.126.228.17
  observed). Blackhole by destination **port 443**, not by IP. CDN
  content rides :80 and must stay open.
- The hook works under umu/pressure-vessel via `LD_PRELOAD` (absolute
  `.so` path). No stdio inside `connect()` — it deadlocks under
  wineserver locks; use raw `open`/`write`/append.
- Wine ignores the prefix's hosts file and wininet proxy for TACT
  (raw sockets, own DNS via 1.1.1.1).

## What the lane yields regardless of boot outcome

- `Errors/*.dmp` minidumps (with `.txt` companions) land in the exe
  dir's `Errors/` and contain the UNPACKED client image — the input
  the disassembly lane needs; the shipped exe is packed on-demand
  (`docs/decisions/archive/2026-12-15-wow-exe-packing-and-disassembly-blocker.md`).
- Any run that reaches a server under the coverage rule can be
  harvested: stamp the `Cache/WDB` flush per `docs/wdb-harvest.md` —
  supervised sessions and vendored datasets only, never a headless
  query farm.
