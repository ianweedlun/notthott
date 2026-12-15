#!/usr/bin/env python3
"""Gate for the max-durability model.

Runs the committed 33-row fixture against the fitted model and checks the recorded
full-data summary (3,918 joined / 3,848 scored). Fails on:
  - a regression in the recorded full-data numbers (mae > 2, gt5 rate > 2%),
  - any non-exception fixture row with |predicted - server max| > 5,
  - the documented formula not being clearly worse than the fitted model.

The full extract stays local (wow-sync/, gitignored); this gate runs on the fixture.
"""
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import max_durability_fit as m

FIX = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                   'fixtures', 'max-durability', 'fixtures.json')


def main():
    d = json.load(open(FIX))
    model = d['model']
    base = {tuple(int(x) for x in k.split(':')): v for k, v in d['base'].items()}
    fails = []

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
