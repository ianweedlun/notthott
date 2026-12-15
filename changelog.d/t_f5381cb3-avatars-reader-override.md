### Fixed

- The documented `NOTTHOTT_AVATARS` reader override now exists:
  `site/render/src/avatars.rs` `cache_dir()` honours the variable (an empty
  value falls back to the default cache), so a gate or a re-bake of the
  fixture goldens can point the reader at a throwaway directory and
  byte-match a bare tree on a host with a warm bake store. The writer
  (`archive_avatars.py`) is unchanged — a bake always writes the default
  `wow-sync/databases/comment-avatars`, exactly as its header documents.
- `site/golden/` is re-baked for the avatars lane. The committed goldens
  predated the always-present avatar slot (last touched before the lane
  landed), so CI's bare-tree render emitted the `comment-avatar--initial`
  fallback disc where the golden still had the pre-lane plain comment-head;
  PR #585's contract job failed on it. Re-baked with the override pointed at
  an empty directory — the CI-equivalent render — and verified green both
  ways: the gate passes with the override empty (CI-equivalent) and a render
  pointed at the real store draws the busts (`<img src="/avatars/hester.png">`)
  exactly as the design intends for the served site.
