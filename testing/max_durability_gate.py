#!/usr/bin/env python3
"""Gate for the max-durability model.

Runs the committed 33-row fixture against the fitted model and checks the recorded
full-data summary (3,918 joined / 3,848 scored). Also runs the wago.tools/db2
cross-check fixture (94 export gaps, 61 server >5, 9 live >5 register) against the
fitted base; see max_durability_wago_gate.py. Fails on:
  - a regression in the recorded full-data numbers (mae > 2, gt5 rate > 2%),
  - any non-exception fixture row with |predicted - server max| > 5,
  - the documented formula not being clearly worse than the fitted model,
  - any wago-fixture drift/unexplained row (count/ID/prediction/gap classification).

The full extract stays local (wow-sync/, gitignored); this gate runs on the fixtures.
"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import max_durability_fit as m
import max_durability_wago_gate as wago_gate

FIX = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                   'fixtures', 'max-durability', 'fixtures.json')


def main():
    # The wago.tools/db2 cross-check fixture is part of this gate: it re-runs the
    # committed disagreement register (94 export gaps, 61 server >5, 9 live >5)
    # against the fitted model and fails on any unexplained row.
    if wago_gate.check_offline() != 0:
        sys.exit(1)

    d = json.load(open(FIX))
    model = d['model']
    base = {tuple(int(x) for x in k.split(':')): v for k, v in d['base'].items()}
    fails = []

    # The committed base must be the rebuilt base, not a truncated subset. The
    # rebuilt count is recorded in fixtures.json as base_expected_keys with the
    # rebuild note; a drift fails here so CI cannot pass on a partial base again
    # (t_e1faf5a7: 24 committed vs 263 rebuilt, invisible to the 33 rows).
    expected = d.get('base_expected_keys')
    if expected is not None and len(base) != expected:
        fails.append(f"committed base has {len(base)} keys; rebuilt count is {expected} "
                     f"— drift (update base_expected_keys only with a recorded reason)")

    fd = model['full_data']
    if fd['mae'] > 2.0 or fd['gt5'] / fd['scored'] > 0.02:
        fails.append(f"full-data regression: mae={fd['mae']} gt5={fd['gt5']}/{fd['scored']}")

    for r in d['rows']:
        rec = dict(entry=r['entry'], cls=r['cls'], inv=r['inv'], sub=r['sub'],
                   q=r['q'], ilvl=r['ilvl'], max=r['max'])
        p = m.predict(base, rec)
        if p is None:
            fails.append(f"entry {r['entry']}: no base for key")
            continue
        err = abs(p - r['max'])
        if r['kind'] == 'known-exception':
            continue
        if err > 5:
            fails.append(f"entry {r['entry']} ({r['kind']}): pred {p} max {r['max']} err {err}")

    doc = model['documented']
    if doc['mae'] <= fd['mae']:
        fails.append("documented formula is not worse than the fitted model (guard)")

    if fails:
        print("FAIL")
        for f in fails:
            print(" -", f)
        sys.exit(1)

    print(f"PASS: {len(d['rows'])} fixture rows; full-data mae={fd['mae']} "
          f"gt5={fd['gt5']}/{fd['scored']}; documented mae={doc['mae']}")


if __name__ == '__main__':
    main()
