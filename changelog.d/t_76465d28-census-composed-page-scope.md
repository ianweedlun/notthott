### Fixed

- The refusal census stops handing one market section's refusal to the route
  beside it. `/flip-scan` and `/vendor-watch` are one page with a section each,
  and when one engine was stale while the other answered, the route that
  answered was recorded with its neighbour's code and bound. The hourly census
  then filed `age-arithmetic` against `/flip-scan` for reporting the vendor
  file's 70-minute bound, which it had never reported: the book was inside 180
  and its section was drawn normally. A page that tags its refusals per section
  and carries none for the route being read is now read as answering, and the
  stale section is still censused under its own route (#478).
