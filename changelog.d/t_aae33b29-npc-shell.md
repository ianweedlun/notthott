### Changed

- **The NPC page renders through the shared page shell (t_aae33b29).**
  `render_npc_page` returned a bare-head document (no viewport meta, no
  masthead nav, no skip link, no footer build stamp, no `.prose` measure) —
  the pre-shell template the game used before the CSS externalization. On an
  emulated 390px phone the page laid out at 980px and scrolled sideways to
  481px; axe reported zero serious/critical on it, so no gate could see the
  defect. The page now wraps its body in `<div class="prose">` and returns
  through `design::shell`, the same tail the item page uses.

- **NPC identity rows carry the item page's receipt and claim anchor.**
  Each answered identity value (name, title, level, rank, zone, faction,
  faction template) now renders value + `design::receipt` (verb + age +
  "Prove it", `data-claim="npc/<id>/<field>"`, anchor `id="claim-npc-<id>-<field>"`)
  and a `<tr id="claim-<field>">` row id, instead of a bare source clause.

- **The source clause prints in `.smallprint`, not `.src`.** `.src` has no
  rule in `design.css` and adding one would move the 6 of 76 item pages that
  carry it, so the NPC markup adopts the small-print component that already
  exists. `design.css` is untouched and every item page is byte-identical.

- **Every NPC table sits in a `.table-wrap` scroll container** with
  `tabindex="0" role="region" aria-label="…"`, and every `thead` cell carries
  `scope="col"` — the prove-it ladder and item drops-table patterns. A 390px
  phone now has no sideways scroll on any NPC shape.

### Added

- **`npc-shell` page-gate rule + plant.** Every `/npc/<id>/` page must carry
  the exact viewport meta, the skip link, the masthead header and nav with all
  four hrefs, `main#main.shell-main`, the `.prose` wrapper and the footer build
  stamp; stripping the shell dies by name in `page_gate.py --self-test`.

- **`mobile-layout-viewport` and `mobile-no-overflow` design-gate rules +
  plants.** An `is_mobile` 390x844 context (a viewport-only context cannot see
  a missing viewport meta at all) must lay the page out at 390px and must not
  scroll sideways. `/npc/1/` and `/npc/6110000/` join `ROUTES`, so the 390px
  audit and axe now visit a real NPC page.

### Notes

- `site/golden/npc/**` regenerated (4 pages). `site/golden/item/**`,
  `site/golden/css/**` and every other kind are byte-identical to before:
  `design.css` was not edited, so the `site.css?v=` hash is unchanged.
- NPC design-shell bytes: max 3,395 B against the 8,000 B budget (was 2,103 B
  on `/npc/1/`). A follow-up card is still wanted for the same defect on quest
  and spell pages (quest 0/11, spell 0/6 carry no shell).
