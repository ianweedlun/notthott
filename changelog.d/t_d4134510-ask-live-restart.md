### Fixed

- **The deploy lane restarts the :8765 serve unit after a swap, so a process
  started before the new head cannot keep serving stale `/ask/` bytes
  (3rd stale-serve occurrence, `t_d4134510`).** #693's stamp reload only
  works when the running process already carries that reload code; on the
  first boot it did not, and the lane refused `aabdbbbe` on
  `serve-process-stale` and rolled back. `verify_live()` now restarts
  `notthott-site` after the swap and before the live smoke, so the serving
  process is on the checked-out head and the new stamp before grading; if the
  restart does not land green, the swap still rolls back. The unit's own
  stamp reload remains for swaps the lane does not perform.