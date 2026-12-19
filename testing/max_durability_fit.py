#!/usr/bin/env python3
"""Max-durability model: fit against the server extract, validate, and report.

Local, study-only. The inputs are never committed:

  --cmangos  item_template_durability.csv from the CMaNGOS classic-db extract
             (entry,name,class,subclass,InventoryType,ItemLevel,RequiredLevel,MaxDurability)
  --client   the 1.60.1.71427 client-tables directory (Item.csv / ItemSparse.csv)
  --live     optional eg-link durability.json (item id -> {max, sources}) from live play

Model (fitted; see constitution law 6b, tier-2 oracle and the four-part
formula validation):

  base(cls, inv, subclass, quality) = modal server MaxDurability among ilvl >= 28
  max = round(base * ramp(cls, ilvl))

  ramp armor   (class 4): 0.45 + 0.50 * ilvl/28  (1.0 at ilvl 28)
  ramp weapon  (class 2): 0.25 + 0.70 * ilvl/28  (1.0 at ilvl 28)

The base table carries the armor-material (subclass) factor that the documented
Wowpedia formula omits, and the ramps replace its plain ilvl/28 scaling.

Exit codes: 0 ok, 1 regression (only with --strict).
"""
import argparse
import collections
import csv
import json
import os
import sys

# fitted on the 3,918 strict-joined rows (see the decision doc)
RAMPS = {4: (0.45, 0.50), 2: (0.25, 0.70)}
GATE_MAE = 2.0
GATE_GT5 = 0.02


def load_csv(path):
    with open(path, newline='', encoding='utf-8', errors='replace') as f:
        return list(csv.DictReader(f))


def load_client_tables(root):
    def load(name):
        return load_csv(os.path.join(root, name))
    sparse = {x['ID']: x for x in load('ItemSparse.csv')}
    items = {x['ID']: x for x in load('Item.csv')}
    return sparse, items


def join(rows, sparse, items, require_attrs=True):
    """Join the server extract to client attributes; require class/subclass/inv agreement."""
    out = []
    for r in rows:
        md = int(r['MaxDurability'])
        if md <= 0:
            continue
        s = sparse.get(r['entry'])
        it = items.get(r['entry'])
        if not s or not it:
            continue
        if require_attrs and not (int(it['ClassID']) == int(r['class'])
                                  and int(it['SubclassID']) == int(r['subclass'])
                                  and int(it['InventoryType']) == int(r['InventoryType'])):
            continue
        out.append(dict(entry=int(r['entry']), max=md, q=int(s['OverallQualityID']),
                        ilvl=int(r['ItemLevel']), inv=int(r['InventoryType']),
                        cls=int(r['class']), sub=int(r['subclass'])))
    return out


def join_live(live_path, sparse, items):
    live = json.load(open(live_path))['items']
    out = []
    for k, v in live.items():
        i = str(k)
        s = sparse.get(i)
        it = items.get(i)
        if not s or not it:
            continue
        out.append(dict(entry=int(k), max=int(v['max']), q=int(s['OverallQualityID']),
                        ilvl=int(s['ItemLevel']), inv=int(s['InventoryType']),
                        cls=int(it['ClassID']), sub=int(it['SubclassID'])))
    return out


def build_base(recs):
    g = collections.defaultdict(list)
    for r in recs:
        if r['ilvl'] >= 28:
            g[(r['cls'], r['inv'], r['sub'], r['q'])].append(r['max'])
    return {k: collections.Counter(v).most_common(1)[0][0] for k, v in g.items()}


def ramp(cls, ilvl):
    a, b = RAMPS.get(cls, (0.45, 0.50))
    if ilvl >= 28:
        return 1.0
    return max(0.0, a + b * ilvl / 28.0)


def predict(base, r):
    b = base.get((r['cls'], r['inv'], r['sub'], r['q']))
    if b is None:
        return None
    return max(1, round(b * ramp(r['cls'], r['ilvl'])))


def score(recs, base):
    errs, miss = [], 0
    for r in recs:
        p = predict(base, r)
        if p is None:
            miss += 1
            continue
        errs.append(abs(p - r['max']))
    n = len(errs)
    if not n:
        return dict(n=0, miss=miss)
    return dict(n=n, miss=miss,
                exact=sum(1 for e in errs if e == 0),
                within5=sum(1 for e in errs if e <= 5),
                gt5=sum(1 for e in errs if e > 5),
                mae=round(sum(errs) / n, 3),
                max_err=max(errs))


# documented Wowpedia formula: 5*round(25*Cq*Ct) armor / 5*round(17*Cq*Cw) weapon,
# no material factor, plain ilvl/28 scaling below 28.
CQ = {0: 1.00, 1: 1.00, 2: 1.00, 3: 1.20, 4: 1.43, 5: 1.76}
ARMOR_C = {1: 0.55, 3: 0.55, 4: 0.92, 5: 0.32, 6: 0.66, 7: 0.32, 8: 0.32,
           9: 0.32, 10: 0.44, 14: 0.55, 20: 0.32}
WEAPON_C = {13: 1.00, 14: 0.90, 15: 0.90, 16: 0.90, 17: 1.00, 18: 1.00,
            19: 1.00, 20: 1.00, 21: 0.90, 22: 0.90, 25: 0.65, 26: 1.00}


def documented(r):
    c = (ARMOR_C if r['cls'] == 4 else WEAPON_C).get(r['inv'])
    if c is None:
        return None
    v = 5 * round((25 if r['cls'] == 4 else 17) * CQ[r['q']] * c)
    return v if r['ilvl'] >= 28 else max(1, round(v * r['ilvl'] / 28))


def documented_score(recs):
    errs = []
    for r in recs:
        p = documented(r)
        if p is not None:
            errs.append(abs(p - r['max']))
    if not errs:
        return None
    return dict(n=len(errs), exact=sum(1 for e in errs if e == 0),
                within5=sum(1 for e in errs if e <= 5),
                mae=round(sum(errs) / len(errs), 2))


def exceptions(recs, base, limit=None):
    out = []
    for r in recs:
        p = predict(base, r)
        if p is not None and abs(p - r['max']) > 5:
            out.append(dict(entry=r['entry'], cls=r['cls'], inv=r['inv'], sub=r['sub'], q=r['q'],
                            ilvl=r['ilvl'], max=r['max'], pred=p, err=r['max'] - p))
    out.sort(key=lambda x: -abs(x['err']))
    return out[:limit] if limit else out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--cmangos', required=True)
    ap.add_argument('--client', required=True)
    ap.add_argument('--live')
    ap.add_argument('--out')
    ap.add_argument('--strict', action='store_true')
    a = ap.parse_args()

    sparse, items = load_client_tables(a.client)
    recs = join(load_csv(a.cmangos), sparse, items)
    base = build_base(recs)
    rep = dict(
        cmangos_rows=len(load_csv(a.cmangos)),
        joined=len(recs),
        base_entries=len(base),
        model=score(recs, base),
        documented=documented_score(recs),
        exceptions_gt5=len(exceptions(recs, base)),
    )

    if a.live:
        live_recs = join_live(a.live, sparse, items)
        rep['live'] = dict(observed=len(live_recs), score=score(live_recs, base))

    exc = exceptions(recs, base)
    rep['exception_rate'] = round(rep['exceptions_gt5'] / max(1, rep['model']['n']), 4)
    rep['exceptions_sample'] = exc[:20]

    print(json.dumps(rep, indent=1))
    if a.out:
        with open(a.out, 'w') as f:
            json.dump(rep, f, indent=1)

    if a.strict:
        m = rep['model']
        ok = m['mae'] <= GATE_MAE and m['gt5'] / max(1, m['n']) <= GATE_GT5
        if not ok:
            print(f"REGRESSION: mae={m['mae']} gt5={m['gt5']}/{m['n']}", file=sys.stderr)
            sys.exit(1)


if __name__ == '__main__':
    main()
