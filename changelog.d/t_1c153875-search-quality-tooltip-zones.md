# Search & lookup: quality-colored preview rows, tooltips, zones lookup

- `r_items.quality_id` carries the client's OverallQualityID beside the KB's
  designation; a text-only KB maps through the canonical names and an
  unnamed quality stays NULL, which renders as the default colour (a named
  absence, never a guessed one).
- The suggest index and the `/js/search-index.json` slice carry an additive
  `quality` field; the preview colours item names with one Wowhead palette
  lookup (6/7 stay default and are marked `data-quality="unmapped"`).
- `site/render/src/tooltip.js` is the site's one tooltip behaviour: hover
  and focus open it, Esc/focusout close it, tap toggles on touch. Every
  field traces to rendered attributes; nothing is fetched or invented.
- `r_zones` carries a trigram FTS and the read model exposes the map rows;
  the site renders no `/zone/<id>/` page and indexes no `zone` kind in this
  change — the pinned corpus carries no zone rows, so that stays a named
  absence until a source exists.
