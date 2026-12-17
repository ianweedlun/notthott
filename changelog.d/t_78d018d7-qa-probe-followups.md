# Tooltip QA: player-word labels, a served script, canonical quality colours

- The strict server now answers `/js/tooltip.js` as `text/javascript;
  charset=utf-8`. It fell through to `application/octet-stream`, and
  `X-Content-Type-Options: nosniff` makes that a script the browser refuses to
  run, so the tooltip could not work in the shipped configuration. `size_gate`
  now requests the asset and fails by name (`serve-js-mime`) if the type or
  the bytes are wrong.
- Tooltip labels are player words. A table row's column name (`data-field`)
  is no longer shown raw: a row header wins, then a small `quest_drop_*` map
  (`quest_drop_kind` → `Kind`), then the name spaced out. An absent row reads
  `<Label>: not recorded` instead of echoing the column identifier from the
  page sentence.
- Night-scope item quality colours are Wowhead's canonical values: uncommon
  `#1eff00`, rare `#0070dd`, epic `#a335ee`, legendary `#ff8000`. Common and
  poor keep the readable gray in both scopes — Wowhead's white common is
  unreadable on the light shell — and the light-scope colours keep their
  contrast-chosen variants.
