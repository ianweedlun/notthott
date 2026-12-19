# Ship the bake report with the build; a named refusal must resolve to it

The 335 item/NPC pages that assert "the bake refused to draw it" carried the
resolver's reason in the sentence but shipped no report, so a reader could not
audit the refusal. The build now copies the exact report it classified from
into the root of the tree it builds (`asset-renders.json`), re-hashes the copy
against the source sha and refuses if they differ, and prints the sha and
entity count to the build log:

    asset_renders=/path/to/dist/asset-renders.json sha256=<sha> entities=34699

A cold build (no report) ships none and every page falls back to the honest
"no bake report naming why" sentence. `testing/page_gate.py` gains the
mirror rule: every named absence must resolve to the shipped report's own
`why` for its key — a refusal with no report, a missing entry, a non-refused
entry, or a why that classifies to a different reason is refused by name;
"no report naming why" is allowed only when the report has no entry for the
key. Self-test plants: a named refusal with no shipped report must refuse,
and the same refusal with a matching report why must stay green.
