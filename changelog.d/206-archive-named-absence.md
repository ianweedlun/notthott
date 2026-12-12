### Fixed

- **A creature page no commenter can seat names its empty Archive (card
  t_78d70c9f, #206).** `comments.block` answered two different states with one
  `return None`: no template fits the page, *and* templates fit but nobody is
  left to speak them. The second is not silence — the roster is a committed
  hundred people capped at level 60, and a page with a higher floor is not
  allowed to promote one — so `/npc/10184` (Onyxia, level 63) drew neither an
  Archive nor a reason, along with the 575 other live creature pages above the
  cap. `block` now keeps `None` for the unfittable page (the silence
  `comments-silent` pins) and returns `archive_absence` for the unseatable one:
  one labelled non-data `notice` naming which filter emptied the room, with the
  page's own floor and the roster's cap in the sentence, riding the existing
  `_render_blocks` path so the plain-text NON-DATA marker still prints above it.
  A bare `0 comments` was the other candidate contract and was rejected: the
  count would answer *whether* the region is empty and leave *why* it is empty
  drawn nowhere, against the site's own rule that a derived surface names its
  absence. Lost roster, level floor and unmatched voice each state their own
  cause. The gate's `comments-absence` case plants a level-63 creature in a
  throwaway copy of the fixture, requires the marker, the sentence and zero
  comment items, requires the same row planted back inside the cap to draw a
  normal 3-6 comment thread, and `--self-test`'s `comments-absence canary`
  restores the shared `return None` and requires the case red. Item pages gain
  the same line where the knowledge base carries a requirement above the cap
  (87 live rows, mostly `[PH]` placeholders, and the fixture's `DEPRECATED`
  Thunderfury twin at 100), which is why the two sweeps that read a block's
  `items` (`comments-world`, `comment-era`) now step over a non-thread shape
  instead of assuming every truthy block is a thread.
