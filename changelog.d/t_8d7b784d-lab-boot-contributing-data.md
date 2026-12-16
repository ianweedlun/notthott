### Added

- **The join-the-project docs (owner order 2026-12-15).**
  `docs/lab-boot.md` ports the lab's headless client boot harness
  in-repo (umu/GE-Proton, Xvfb + xdotool, llvmpipe, the store layout,
  the CAS-wall findings) with the binding coverage rule cross-linked to
  `docs/wdb-harvest.md`, and `docs/CONTRIBUTING-DATA.md` is the single
  derivation quickstart: clone → CDN oracle via `cdn_assembler.py`
  (no auth, hash-pinned) → read model → render → gate battery, with
  every host-local step declared `[STAGED]`.
