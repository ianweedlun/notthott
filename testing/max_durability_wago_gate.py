#!/usr/bin/env python3
"""Gate for the max-durability formula's wago.tools cross-check.

Offline (default): re-runs the committed fixture against the fitted model and
checks the disagreement register. Fails on:
  - a count/ID mismatch in the fixture,
  - any exception row whose recomputed prediction/error no longer matches,
  - any >5 row missing from the exception register,
  - any export gap flagged as present in the server durable set or live data,
  - the 1.60.1.71346 wago-only IDs not being a subset of the same-build gaps
    (a build difference masquerading as an export quirk),
  - an unexplained classification, or a stale epic-carve-out number.

--full re-runs the whole comparison from the local source data (wago 1.60.1.71346
and 1.60.1.71427 CSV exports, the 1.60.1.71427 client tables, the 1.12.1 CMaNGOS
extract, and the live 1.60.1.71346 observations) and diffs it against the
fixture; any drift or unexplained disagreement fails. The raw inputs stay local
(gitignored); the fixture is what CI runs.

Exit codes: 0 pass, 1 fail.
"""
import argparse
import csv
import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import max_durability_fit as m

HERE = os.path.dirname(os.path.abspath(__file__))
FIX = os.path.join(HERE, 'fixtures', 'max-durability', 'wago-crosscheck.json')
MODEL_FIX = os.path.join(HERE, 'fixtures', 'max-durability', 'fixtures.json')


def load_json(path):
    with open(path) as f:
        return json.load(f)


def base_from_fixture(d):
    return {tuple(int(x) for x in k.split(':')): v for k, v in d['base'].items()}


def load_wago(item_csv, sparse_csv):
    """wago CSVs -> (items, sparse) in the shape max_durability_fit.join expects."""
    def rows(path):
        with open(path, newline='', encoding='utf-8', errors='replace') as f:
            return list(csv.DictReader(f))

    items = {r['ID']: {'ID': r['ID'], 'ClassID': r.get('ClassID', ''),
                      'SubclassID': r.get('SubclassID', ''),
                      'InventoryType': r.get('InventoryType', ''),
                      'Material': r.get('Material', '')}
             for r in rows(item_csv)}
    sparse = {r['ID']: {'ID': r['ID'], 'OverallQualityID': r.get('OverallQualityID', ''),
                       'ItemLevel': r.get('ItemLevel', ''),
                       'InventoryType': r.get('InventoryType', ''),
                       'Material': r.get('Material', '')}
              for r in rows(sparse_csv)}
    return items, sparse


def field_diffs(a, b, fields):
    out = []
    for k in sorted(set(a) & set(b), key=int):
        for f in fields:
            if (a[k].get(f) or '') != (b[k].get(f) or ''):
                out.append((k, f, a[k].get(f), b[k].get(f)))
    return out


def server_subtype(e):
    if e['inv'] == 14 and e['sub'] == 6 and e['ilvl'] < 28:
        return 'low-ilvl-shield'
    if e['ilvl'] == 54 and e['inv'] in (1, 7, 8):
        return 'crafted-armor-ilvl54'
    return 'weapon-item-override'


def check_offline(fixture_path=FIX):
    d = load_json(fixture_path)
    model = load_json(MODEL_FIX)
    base = base_from_fixture({'base': d['base']}) if 'base' in d else base_from_fixture(model)
    fails = []
    notes = []

    def need(cond, msg):
        if not cond:
            fails.append(msg)

    # counts
    cx = d['crosscheck_1346']
    ctrl = d['control_1427']
    need(cx['item']['common'] == 31984 and cx['item']['field_diffs'] == 0
         and cx['item']['wago_only'] == 27 and cx['item']['ours_only'] == 0,
         f"1346 Item crosscheck changed: {cx['item']}")
    need(cx['sparse']['common'] == 19377 and cx['sparse']['field_diffs'] == 0
         and cx['sparse']['wago_only'] == 26 and cx['sparse']['ours_only'] == 0,
         f"1346 Sparse crosscheck changed: {cx['sparse']}")
    need(ctrl['item']['common'] == 31984 and ctrl['item']['field_diffs'] == 0
         and ctrl['item']['missing_from_our_export'] == 94 and ctrl['item']['ours_only'] == 0,
         f"1427 Item control changed: {ctrl['item']}")
    need(ctrl['sparse']['common'] == 19377 and ctrl['sparse']['field_diffs'] == 0
         and ctrl['sparse']['missing_from_our_export'] == 89 and ctrl['sparse']['ours_only'] == 0,
         f"1427 Sparse control changed: {ctrl['sparse']}")

    # the 1346 wago-only IDs are export gaps, not build differences
    need(set(cx['wago_only_ids_item']) <= set(ctrl['missing_ids_item']),
         "1346 Item wago-only IDs are not a subset of the 1427 export gaps (build diff?)")
    need(set(cx['wago_only_ids_sparse']) <= set(ctrl['missing_ids_sparse']),
         "1346 Sparse wago-only IDs are not a subset of the 1427 export gaps (build diff?)")

    # export gaps: all export quirks, none in the durable/live sets, none duplicate
    gaps = d['export_gaps']
    need(len(gaps) == 94, f"export gap count {len(gaps)} != 94")
    need(len({g['id'] for g in gaps}) == len(gaps), "duplicate export gap IDs")
    for g in gaps:
        need(g['kind'] == 'export-quirk', f"gap {g['id']}: kind {g['kind']!r} is not export-quirk")
        need(not g['in_server_durable'], f"gap {g['id']}: flagged in the server durable set")
        need(not g['in_live'], f"gap {g['id']}: flagged in the live observations")
        need(not any(e['entry'] == g['id'] for e in d['exceptions']['server_gt5']),
             f"gap {g['id']}: also a server >5 exception (should be a gap, not an exception)")
    need({g['id'] for g in gaps} == set(ctrl['missing_ids_item']),
         "export_gaps IDs != control_1427 missing_ids_item")

    # exception register: counts, predictions, classifications
    srv = d['exceptions']['server_gt5']
    live = d['exceptions']['live_gt5']
    need(len(srv) == 61, f"server >5 register {len(srv)} != 61")
    need(len(live) == 9, f"live >5 register {len(live)} != 9")
    need(len({e['entry'] for e in srv}) == 61, "duplicate server exception entries")
    need(len({e['entry'] for e in live}) == 9, "duplicate live exception entries")

    for label, reg in (('server', srv), ('live', live)):
        for e in reg:
            rec = dict(entry=e['entry'], cls=e['cls'], inv=e['inv'], sub=e['sub'],
                       q=e['q'], ilvl=e['ilvl'], max=e['max'])
            p = m.predict(base, rec)
            need(p is not None, f"{label} {e['entry']}: no base for key")
            if p is None:
                continue
            need(p == e['pred'],
                 f"{label} {e['entry']}: recomputed pred {p} != recorded {e['pred']}")
            need(e['max'] - p == e['err'],
                 f"{label} {e['entry']}: recomputed err {e['max'] - p} != recorded {e['err']}")
            need(abs(e['err']) > 5, f"{label} {e['entry']}: |err| {abs(e['err'])} <= 5 (stale fixture)")
            need(e['kind'] == 'formula-exception',
                 f"{label} {e['entry']}: kind {e['kind']!r} is not a formula exception")
            need(e['direction'] == 'lower', f"{label} {e['entry']}: direction {e['direction']!r}")
            want = server_subtype(e) if label == 'server' else 'low-ilvl-shield'
            need(e['subtype'] == want, f"{label} {e['entry']}: subtype {e['subtype']!r} != {want!r}")

    # live/server overlap: 7 shared, 2 live-only, all low-ilvl shields
    overlap = set(d['live_overlap']['server_and_live'])
    live_only = set(d['live_overlap']['live_only'])
    need(len(overlap) == 7 and len(live_only) == 2,
         f"live overlap {sorted(overlap)} / live-only {sorted(live_only)} != 7/2")
    by_entry = {e['entry']: e for e in srv}
    for e in live:
        if e['entry'] in by_entry:
            o = by_entry[e['entry']]
            need((e['pred'], e['err']) == (o['pred'], o['err']),
                 f"live {e['entry']}: pred/err differ from the server register")
        else:
            need(e['entry'] in live_only, f"live {e['entry']}: not in live_only")
            need(e['inv'] == 14 and e['sub'] == 6 and e['ilvl'] < 28,
                 f"live-only {e['entry']}: not a low-ilvl inv14/sub6 shield")

    # the epic 2H/shield offset: q4 base 120, q5 2H 145 (documented 150)
    for key, want in (((2, 17, 5, 3), 100), ((2, 17, 5, 4), 120), ((2, 17, 5, 5), 145),
                     ((4, 14, 6, 4), 120)):
        need(base.get(key) == want, f"base {key}: {base.get(key)} != {want} (epic carve-out moved?)")
    note = d.get('epic_carveout_note', {})
    need(note.get('q4_inv17_14_base') == 120 and note.get('q5_inv17_base') == 145
         and note.get('q5_documented') == 150,
         "epic carve-out note changed; update the note and the base check together")

    # the documented baseline is still clearly worse than the fitted model
    t = d['totals']
    need(t['documented']['within5'] < t['server']['within5'],
         "documented formula is not worse than the fitted model (guard)")
    need(t['documented']['mae'] > t['server']['mae'], "documented MAE is not worse (guard)")
    need(t['server']['gt5'] == 61 and t['live']['gt5'] == 9, "recorded gt5 counts changed")

    if fails:
        print("FAIL (wago cross-check gate)")
        for f in fails:
            print(" -", f)
        return 1
    print(f"PASS (wago cross-check gate): 1346 vs 1427 0 field diffs on "
          f"{cx['item']['common']}/{cx['sparse']['common']} common rows; "
          f"94 export gaps, 0 in server/live; 61 server + 9 live >5, all formula exceptions; "
          f"7 overlap / 2 live-only; epic q4 120 / q5 145 vs doc 150.")
    return 0


def check_full(args):
    d = load_json(FIX)
    fails = []
    notes = []

    def need(cond, msg):
        if not cond:
            fails.append(msg)

    sparse1427, items1427 = m.load_client_tables(args.client)
    rows = m.load_csv(args.cmangos)
    recs = m.join(rows, sparse1427, items1427)
    base = m.build_base(recs)
    live = json.load(open(args.live))['items']
    live_recs = m.join_live(args.live, sparse1427, items1427)

    # wago 1346 / 1427 attribute tables
    wi1346, ws1346 = load_wago(args.wago1346_item, args.wago1346_sparse)
    wi1427, ws1427 = load_wago(args.wago1427_item, args.wago1427_sparse)

    def compare(ours_i, ours_s, wago_i, wago_s, label):
        diffs_i = field_diffs(ours_i, wago_i, ['ClassID', 'SubclassID', 'Material', 'InventoryType'])
        diffs_s = field_diffs(ours_s, wago_s, ['ItemLevel', 'OverallQualityID', 'InventoryType', 'Material'])
        miss_i = sorted(set(wago_i) - set(ours_i), key=int)
        miss_s = sorted(set(wago_s) - set(ours_s), key=int)
        print(f"{label}: Item common {len(set(ours_i) & set(wago_i))} diffs {len(diffs_i)} "
              f"wago-only {len(miss_i)}; Sparse common {len(set(ours_s) & set(wago_s))} "
              f"diffs {len(diffs_s)} wago-only {len(miss_s)}")
        need(not diffs_i, f"{label} Item field diffs: {diffs_i[:5]}")
        need(not diffs_s, f"{label} Sparse field diffs: {diffs_s[:5]}")
        return miss_i, miss_s

    miss1346_i, miss1346_s = compare(items1427, sparse1427, wi1346, ws1346, "1346 vs 1427")
    miss1427_i, miss1427_s = compare(items1427, sparse1427, wi1427, ws1427, "1427 vs wago 1427 (control)")
    need(len(miss1346_i) == 27 and len(miss1346_s) == 26,
         f"1346 wago-only counts {len(miss1346_i)}/{len(miss1346_s)} != 27/26")
    need(len(miss1427_i) == 94 and len(miss1427_s) == 89,
         f"1427 export-gap counts {len(miss1427_i)}/{len(miss1427_s)} != 94/89")
    need(set(miss1346_i) <= set(miss1427_i) and set(miss1346_s) <= set(miss1427_s),
         "1346 wago-only IDs are not a subset of the 1427 export gaps")

    srv_ids = {str(r['entry']) for r in rows if int(r['MaxDurability']) > 0}
    live_ids = set(live)
    for label, miss_i, miss_s in (('1346', miss1346_i, miss1346_s),
                                 ('1427', miss1427_i, miss1427_s)):
        need(not (set(miss_i) & srv_ids), f"{label} export gaps hit the server durable set")
        need(not (set(miss_s) & srv_ids), f"{label} Sparse export gaps hit the server durable set")
        need(not (set(miss_i) & live_ids), f"{label} export gaps hit the live observations")
        need(not (set(miss_s) & live_ids), f"{label} Sparse export gaps hit the live observations")

    # fixture gap table matches the recomputed 1427 gaps
    fixture_gaps = {g['id']: g for g in d['export_gaps']}
    need(set(fixture_gaps) == set(int(x) for x in miss1427_i),
         "fixture export_gaps != recomputed 1427 Item gaps")
    for iid in miss1427_i:
        g = fixture_gaps.get(int(iid))
        if g is None:
            continue
        need(not g['in_server_durable'] and not g['in_live'], f"gap {iid}: flagged in a durability set")

    # refit with the independent 1346 attributes: must be identical
    items1346, sparse1346 = load_wago(args.wago1346_item, args.wago1346_sparse)
    recs1346 = m.join(rows, sparse1346, items1346)
    base1346 = m.build_base(recs1346)
    s1427, s1346 = m.score(recs, base), m.score(recs1346, base1346)
    need(s1427 == s1346, f"1346-attribute refit differs: {s1427} vs {s1346}")
    need(len(recs1346) == len(recs) == 3918, f"1346 refit joined {len(recs1346)} != 3918")
    need(len(base1346) == len(base) == 263, f"1346 refit base keys {len(base1346)} != 263")
    ex1427 = {(e['entry'], e['pred'], e['err']) for e in m.exceptions(recs, base)}
    ex1346 = {(e['entry'], e['pred'], e['err']) for e in m.exceptions(recs1346, base1346)}
    need(ex1427 == ex1346, "1346-attribute refit exception tuples differ")

    # fixture server register matches the recomputed fit
    reg = {e['entry']: e for e in d['exceptions']['server_gt5']}
    need(set(reg) == {e['entry'] for e in m.exceptions(recs, base)},
         "fixture server_gt5 register != recomputed 61")
    for e in m.exceptions(recs, base):
        f = reg.get(e['entry'])
        if f is None:
            continue
        need((f['pred'], f['err']) == (e['pred'], e['err']),
             f"server {e['entry']}: pred/err {f['pred'], f['err']} != recomputed {e['pred'], e['err']}")
        need(f['subtype'] == server_subtype(e), f"server {e['entry']}: subtype mismatch")

    # live register and score
    lreg = {e['entry']: e for e in d['exceptions']['live_gt5']}
    need(set(lreg) == {e['entry'] for e in m.exceptions(live_recs, base)},
         "fixture live_gt5 register != recomputed 9")
    for e in m.exceptions(live_recs, base):
        f = lreg.get(e['entry'])
        if f is None:
            continue
        need((f['pred'], f['err']) == (e['pred'], e['err']),
             f"live {e['entry']}: pred/err {f['pred'], f['err']} != recomputed {e['pred'], e['err']}")
    need(m.score(live_recs, base)['n'] == d['totals']['live']['scored']
         and all(m.score(live_recs, base)[k] == d['totals']['live'][k]
                 for k in ('exact', 'within5', 'gt5', 'mae')),
         f"live score {m.score(live_recs, base)} != fixture {d['totals']['live']}")
    need(m.score(recs, base)['n'] == d['totals']['server']['scored']
         and all(m.score(recs, base)[k] == d['totals']['server'][k]
                 for k in ('exact', 'within5', 'gt5', 'mae')),
         f"server score {m.score(recs, base)} != fixture {d['totals']['server']}")
    need(m.documented_score(recs) == d['totals']['documented'],
         f"documented score {m.documented_score(recs)} != fixture {d['totals']['documented']}")

    if fails:
        print("FAIL (wago cross-check gate --full)")
        for f in fails:
            print(" -", f)
        return 1
    print(f"PASS (wago cross-check gate --full): 1346/1427 exports reproduce the fit "
          f"({len(recs)} joined, {len(base)} base keys, {s1427['gt5']} >5, MAE {s1427['mae']}); "
          f"94/89 export gaps disjoint from server/live; 61 server + 9 live register exact.")
    return 0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--fixture', default=FIX,
                    help='cross-check fixture to test (default: the committed one)')
    ap.add_argument('--full', action='store_true',
                    help='re-run from local source data instead of the committed fixture')
    ap.add_argument('--cmangos')
    ap.add_argument('--client')
    ap.add_argument('--live')
    ap.add_argument('--wago1346-item')
    ap.add_argument('--wago1346-sparse')
    ap.add_argument('--wago1427-item')
    ap.add_argument('--wago1427-sparse')
    a = ap.parse_args()
    if a.full:
        missing = [k for k in ('cmangos', 'client', 'live', 'wago1346_item', 'wago1346_sparse',
                              'wago1427_item', 'wago1427_sparse') if not getattr(a, k)]
        if missing:
            print("FAIL --full missing: " + ', '.join(missing), file=sys.stderr)
            return 1
        return check_full(a)
    return check_offline(a.fixture)


if __name__ == '__main__':
    sys.exit(main())