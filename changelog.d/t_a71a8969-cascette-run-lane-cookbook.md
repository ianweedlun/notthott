# Run-lane cookbook: ItemSparse CASC half (cascette-rs)

Added:

- `docs/cookbooks/itemsparse-casc-half.md` — the run-lane cookbook for the
  ItemSparse CASC half at cascette-rs pin `2d1294b9d8eba0c0d0ffc6387f0777f36ecae671`
  (R1 archive sha256 `392124f5805b149901c91429bea40883b33df8239796e0717e150bde39c9f1e1`),
  with the receipt schema, the fail-closed forge gate (ItemSparse sha256
  `42ccd049d01c4f4fdbd245355b463be801a18b72f34d02b111ca0719a4d2fca7` plus an E>0
  sample), the TACT zero-fill policy, and an acceptance checklist. Locale G4 is
  recorded open: the cookbook does not hard-code the first-copy vs
  locale-preferred choice.
- `docs/cookbooks/README.md` — the index row links the cookbook; the format now
  says the acceptance checklist is part of the entry.

No code changes; no fork, no in-tree vendor, no wow-cdbc WDC5 work.