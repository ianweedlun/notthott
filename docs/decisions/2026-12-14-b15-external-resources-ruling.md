# Decision — B15 is "no external resources", not "no styling"

- **Date:** 2026-12-14
- **Status:** accepted (ruling on the record during PR #506 site/ verification)
- **Drivers:** the owner's recorded message of 2026-12-14 ~02:23 ET ("if this
  doesn't feel like a website at all... this is done"), the t_89026187 /
  t_081e3ecf verification thread

## Context

The item-page-slice brief's no-styling letter ("no CSS, no fonts, no
scripts") collided with the owner's demand that the site feel like a
website. The first fix over-corrected toward the letter; the verifier held
the line and the discrepancy was ruled on rather than argued around.

## Ruling

1. **The invariant is: a page is self-contained bytes.** No `<link>`, no
   `<script src>`, no `<img src>`, no `<iframe>` — nothing that reaches
   off-page for rendering. This is what the gate's `external-resources`
   rule enforces, over item pages **and** the landing.
2. **An inline `<style>` block in a single deterministic page is not an
   SSG choice and stays.** Styling is wanted; external fetches are not.
3. The brief documents (§4/§8) carry the superseded letter; this decision
   supersedes it there. The gate, not the prose, is the enforced form.

## Consequences

- `testing/item_page_gate.py` plants an off-page `<script src>` on an item
  page and on the landing; both must die by name.
- CI runs the plain gate (which executes the goldens and search-index
  rules), not only `--self-test`.
