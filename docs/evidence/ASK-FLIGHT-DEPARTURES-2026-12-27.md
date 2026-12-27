# Ask flight departures — 2026-12-27

Implementation base: `04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e`.

## Behavior and source

`flight.departures` matches only the anchored “flights from”, “flight paths from”, and “where can I/we fly from” phrasings. It calls the same `resolveTaxiPlace` as `route_flight`, using the held taxi-node names. It counts every recorded outgoing path, like Travel, not just paths with drawable waypoints. The engine's internal rows retain destination IDs, names, and nullable copper costs. HTTP uses the shared headline and trace without exposing the internal view kind in the closed OpenAPI view union. The existing SSR renderer supplies the answer and provenance disclosure. Answered destinations are plain text; ambiguous candidates are bracketed links to Travel nodes.

Data workstream: read-only statement-model parity, not a new export or client capture. Provenance for route measurements: `product=wowf build=1.60.1.71619 install=_forever_ interface=16001 locale=enUS layer=client source=public.v_field_provenance (TaxiNodes and TaxiPath) retrieved=2026-12-27 tool=psql+notthott-preview`. Build/locale were checked against the served Ask envelope; PostgreSQL reported `transaction_read_only=on`.

## Regression and frozen CSVs

RED on BASE: all four new hermetic dispatch probes returned `item.fact/not_found` instead of `flight.departures/clarify`; the five controls did not fail. GREEN: all dispatch probes pass. The three eval phrasings returned `answered` on preview before the new fixture was added. The new CSV uses the exact wave-15 header, has three data rows, and contains no CR bytes. No existing fixture changed.

Run from the candidate worktree to reproduce the collision audit:

```python
import csv
import io
import re
import subprocess

base = '04beb30e56c5bdb1de8b776eb5312ac8faa0f63b27c2a6db12438dff969cd31e'
matcher = re.compile(r'^(?:where can (?:i|we) fly from|flights from|flight paths from)\s+.+?\??$', re.I)

def git(*args):
    return subprocess.check_output(['git', *args], text=True)

files = [p for p in git('ls-tree', '-r', '--name-only', base, '--', 'toolkit/validation').splitlines()
         if re.fullmatch(r'toolkit/validation/ask-eval-.*\.csv', p)]
queries = [r['query'] for p in files
           for r in csv.DictReader(io.StringIO(git('show', f'{base}:{p}')))]
hits = [q for q in queries if matcher.fullmatch(q.strip())]
print(len(files), len(queries), len(hits))
assert files and queries and not hits
```

Observed `15 358 0`. The shipped verifier independently runs the same BASE audit. The functional stale-count grep in `scripts/` has zero hits.

## Gates

- `go build ./...`, `go vet ./...`, offline `go test -count=1 ./internal/askengine/...`, `go test -count=1 ./internal/surfaces/apiv1/...`, and full `go test ./...` exited 0 from `head/`. Doc lint (`python3 -m unittest discover -s toolkit/tests -p test_doc_lint.py`) passed 9 tests.
- Read-only package eval: `ASK EVAL ALL 361 LIVE PG: total=361 pass=361 fail=0`, no skips in that eval. The three legacy verifier runs also matched the same raw eval line. Expand2's historical PASS banner still says `358/358` by scope; its actual `eval_live.log` was captured before cleanup and contains the 361-row line.
- `verify_ask_flight_departures.sh`, `PORT=19381`: `SUMMARY pass_count=21 fail_count=0`. SQL, decoded JSON `main`, SSR text, and Travel outgoing count agree on all six probes, across four origins: Stormwind 7, Ironforge 10, Orgrimmar 8, Thunder Bluff 10. The five live controls match production. The miss reports no recorded flight point and no fabricated results; the ambiguous probe renders six working bracketed candidate links without guessing an origin. Port refusal checks rejected `8123`, `1023`, and an occupied preview port.
- `verify_ask_expand2.sh`, `PORT=19382`: `SUMMARY pass=18 fail=0 py_rc=0 port_released=1`, including C5 and C8 unchanged. `verify_ux_copy.sh`, `PORT=19383` with pre-#407 commit `88b445962e6f689e3082cb4c3b18043d623475c80c00c8367b7249bbbac666df` on `19386`: `SUMMARY pass_count=68 fail_count=0`. `verify_ask_quest_chain.sh`, `PORT=19384`: `PASS live_eval_361 (0 skips)` and `SUMMARY pass_count=9 fail_count=0`.
- Live OpenAPI `AskResult` validation passed for answered, ambiguous, and missing departures with no schema changes. Playwright JS-off and Impeccable via CDP passed on answered, ambiguous, and missing pages at 1440×900 and 390×844, with zero primary findings. The detector noted its standard first-60-controls limit on hover checks.

## Density

The verifier evaluates all Ask fixtures from the unmodified deployed Method M budget (deployed SHA `a1e1b3c1b0919f2b1c22c8928030a9fc0d75d34aad79a3208df606d307a91d52`). Both fixtures passed on preview: item level 134/158 and dungeon level 153/164 Reading words, with zero map-label words and zero breaches. Neither fixture's limit applies to the new departure states. Per the density ruling, the verifier uses these separate full-page Reading ceilings and checks that each measured page renders the intended departure state:

| Departure state | Measured baseline | Ceiling | Final measured |
| --- | ---: | ---: | ---: |
| Stormwind | 162 | 165 | 162 |
| Orgrimmar | 163 | 165 | 163 |
| Ironforge | 176 | 180 | 176 |
| Thunder Bluff | 175 | 180 | 175 |
| Transport (ambiguous) | 170 | 175 | 170 |
| ZxqwertyNoPlace999 (miss) | 138 | 145 | 138 |

All six passed with zero breaches. A run with a missing `BUDGET_FILE` exited 1 (`pass_count=20 fail_count=1`) and released its preview port. No budget or manifest was changed.

No production restart, deployment, push, or merge; production HTTP probes were GET-only.
