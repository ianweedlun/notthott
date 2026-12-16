# Lab-only REA; published work is reproducible from oracle sources (owner ruling, 2026-12-15)

**Decided by:** Ian, this chat, 2026-12-15 ("let's run it in the lab. I'm
trying to keep separation of church and state — avoid you turning my
installation as much as possible. Remember we are trying to only publish
reproducible work and relying on cache files that other people may or may
not have violates that.")
**Relates to:** `2026-12-15-wow-exe-packing-and-disassembly-blocker.md`
(the packed-exe finding this recon answers), `docs/wdb-harvest.md`
(the capture procedure this ruling constrains),
`2026-12-15-blizzard-source-ruling.md`, `docs/data-precedence.md`.

## The decision

1. **Reverse-engineering work runs in the lab only.** The dynamic-unpack
   lane (and any future REA on Wow.exe) uses the host-local Wine/lab
   store — never the owner's installed client. Church and state: the
   owner's machine is not an instrument of the pipeline.

2. **Published work must be reproducible.** A published artifact may
   depend only on sources anyone can obtain and verify the same way —
   the pinned CDN oracle (and documented client-file extracts). **The
   client's runtime Cache/WDB captures are not a publishable source:**
   another person's cache contains whatever they happened to encounter,
   so an artifact built on it is not reproducible. Captures are a
   **private validation tier** — they check the oracle-derived data
   against live server answers, and they feed nothing to the public site
   unless independently re-derivable.

## Consequences

- The dynamic-unpack recon (successor to the packing-blocker ruling) is
  cut as a **lab-only, timeboxed** discovery card.
- `docs/data-precedence.md` and `docs/wdb-harvest.md` gain the tier line:
  captures validate, they do not publish.
- The addon-recorder idea inherits the same constraint: in-game exports
  are the owner's private evidence, not a public source, unless the
  underlying value is also derivable from the oracle.
