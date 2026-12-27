# Ask provenance below answer card — 2026-12-27

Candidate base: `dc106c4c0134d1133ea2c65f6862e8ff5bc8d341e0bde6f51aab49215f085182`. Main advanced with the trainer fix during verification; the template patch ID was unchanged by the rebase, and all candidate gates below were rerun.
Scope: Ask answer disclosure placement only. Production was used only for GET comparisons and read-only database queries; no deploy.

## DOM before and after

- Before: `#ask-result > section[data-ask-status] > details` contains the summary “Where this came from”.
- Candidate: the same collapsed disclosure follows the closed answer section as a sibling inside `#ask-result`, before the page footer. The disclosure component and its contents were not edited.
- At 390×844, an independent Playwright probe opened the Westfall disclosure and submitted `mana cost of Frostbolt` using the Ask button. The HTMX request returned 200, the old card detached, and the new result had exactly one collapsed provenance disclosure, outside the answer card. The in-card “Show all … matches” control remained. A JavaScript-disabled page confirmed the same placement on full-page responses.

## Gate output

| Gate | Result |
| --- | --- |
| `go build ./...` and `go vet ./...` | Both exit 0 |
| `go test -count=1 ./internal/surfaces/ask/...` | Exit 0 |
| `go test -count=1 -v -run '^TestProvenanceDisclosureAndStatusBadgeBehavior$' ./internal/surfaces/ask/` | `--- PASS: TestProvenanceDisclosureAndStatusBadgeBehavior (0.00s)` |
| `go test -count=1 ./...` | Exit 0: 51 packages passed; 4 with no test files |
| `toolkit/tests/test_doc_lint.py` | Exit 0: 9 passed |
| Unmodified `verify_ask_templates.sh` (`PORT=19452`, `EXTERNAL_BASE` loopback preview, `RUN_IMPECCABLE=1`) | Exit 0: `SUMMARY pass_count=18 fail_count=0 openapi_valid=20/20`; browser checks 30/30 and Impeccable 8/8 without primary findings |
| Unmodified `verify_ask_flight_departures.sh` (`PORT=19453`) | Exit 0: `SUMMARY pass_count=21 fail_count=0`; deployed Ask fixtures and departure density checks passed |
| New `verify_ask_prov_below_answer.sh` on the base (`PORT=19454`) | Exit 1: `SUMMARY pass_count=0 fail_count=16`; all checks reported `provenance details inside answer card` |
| New verifier on the candidate (`PORT=19451`) | Exit 0: `SUMMARY pass_count=16 fail_count=0`; ten HTTP pages and six Playwright cases |
| `templ generate` from `head/`; `git diff --check` | Regeneration produced no further diff; whitespace check exited 0 |

## Provenance-only check

The approved assertion checks for no provenance details, `details.prov-drawer`, `.ask-prov-footer`, or disclosure-label text inside the answer card. Unrelated controls such as “Show all … matches” and “Turn-in quests” remain in the card. At both 1440×900 and 390×844, Playwright opened the disclosure on three answers, measured a 12 px minimum font in the main content and the open disclosure, and submitted a different query through the actual Ask form. All six HTMX responses returned 200, replaced the old card, and left exactly one collapsed disclosure below the new card. Scroll width at mobile was 390 px, including after the swap.
