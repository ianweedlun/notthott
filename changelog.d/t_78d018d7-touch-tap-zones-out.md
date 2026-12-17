# Tooltip: a touch tap toggles once; the zone surface comes out

- A tap on a field no longer double-flips the tooltip. The browser delivers
  a tap as `touchstart`, `touchend`, mouseover, focus and `click`; the hover
  and focus paths used to open the row and the same tap's click closed it,
  so tap 1 hid and tap 2 opened. Those passive opens now stand down while a
  tap is in flight and the click alone decides the state: tap 1 opens, tap 2
  closes. A mouse never fires a touch event, so desktop hover, keyboard
  focus, Esc and focusout are unchanged.
- The dormant zone surface is removed: no `SuggestKind::Zone`, no zone
  suggest/URL arm, no `r_zones_fts` search table and `SUGGEST_KIND_ORDER`
  is back to the four linkable kinds. The plain `r_zones` importer table
  stays as it is on main.
