"""One-time fixture authoring: 63 probes, snapshot provenance + engine-derived expectations.

Run from the repo root. Reads the consult-only snapshot's questions.json
(exported to /tmp/snapshot-questions.json) and the current engine, and
writes testing/fixtures/question-corpus/questions.json. NOT run at test
time; committed for the audit trail.
"""
import importlib.util
import json
from collections import Counter

spec = importlib.util.spec_from_file_location("ask_engine", "site/ask/engine.py")
eng = importlib.util.module_from_spec(spec)
spec.loader.exec_module(eng)
snap = json.load(open("/tmp/snapshot-questions.json"))
engine, statuses = eng.load_engine()

DEVIATIONS = {
    "B02": "Snapshot path=item-page (answer); the item name lives in the quote, not the title — the title-shape grammar reads a crafting-economy question and refuses to guess an item. Tree-native: refuse-missing-capability (market pages).",
    "B04": "Snapshot path=item-page (answer); the title is identical to G02's, and identical text must classify identically. Tree-native: refuse-missing-capability (market pages).",
    "B06": "Snapshot path=item-page (answer); the item names live in the quote. Tree-native: refuse-missing-capability (market pages).",
    "E06": "Snapshot path=recipe; a professions-guide question maps to the character & professions view row, not a spell page. Tree-native: refuse-missing-capability.",
    "E07": "Snapshot path=recipe; a professions tier-list question maps to the character & professions view row. Tree-native: refuse-missing-capability.",
    "F01": "Snapshot path=refuse (no-route menu); the quest-comment grammar reads the title shape and cannot see the parenthetical layering complaint. The shipped quest page for the named quest is the honest route for a quest-shaped question — the complaint itself has no page. Tree-native: answer via /quest/<id>/.",
    "H01": "Snapshot path=quest-sources; 'where do I pick up <item>' is an item-source question and search is shipped. Tree-native: answer via /search/?q=.",
    "B09": "Snapshot path=item-page; the title names a dungeon, not an item — the answer routes through shipped search. Class unchanged (answer); route /search/?q= instead of /item/<id>/.",
    "B03": "Snapshot path=item-page; the title names a set and a dungeon — the answer routes through shipped search. Class unchanged (answer); route /search/?q= instead of /item/<id>/.",
}

out = {
    "corpus": "notthott ask-engine question corpus (63 probes)",
    "captured": snap["captured"],
    "method": snap["method"],
    "source": (
        "consult-only predecessor snapshot "
        "~/backups/notthott-public-snapshot-20261205.git @ 612ed6d6, "
        "testing/fixtures/question-corpus/questions.json — read once at "
        "fixture-authoring time per the predecessor-snapshot ruling; "
        "never read at test time or at runtime"
    ),
    "provenance_fields": (
        "id, src, url, date, family, path, title, quote, intent, slots "
        "(+ note, quote_scope) are preserved verbatim from the snapshot; "
        "they are the harvest's provenance, not the engine's expectation"
    ),
    "tree_native_fields": (
        "expected_intent/expected_slots are what the deterministic engine "
        "(site/ask/templates.yaml + readers) must produce from the TITLE "
        "alone; expected_outcome is answer|refuse; refusal_class is "
        "refuse-no-route (menu) | refuse-missing-capability; "
        "capability/route/missing name the owning row, the declared route "
        "string and the absent input. deviation, when present, records "
        "where the tree-native expectation differs from the snapshot's "
        "human classification and why"
    ),
    "questions": [],
}
for q in snap["questions"]:
    o = eng.answer(q["title"], engine=(engine, statuses))
    if o["kind"] == "answer":
        expected_outcome, refusal_class = "answer", None
    elif o["kind"] == "menu":
        expected_outcome, refusal_class = "refuse", "refuse-no-route"
    else:
        expected_outcome, refusal_class = "refuse", "refuse-missing-capability"
    entry = {
        "id": q["id"], "src": q["src"], "url": q["url"], "date": q["date"],
        "family": q["family"], "path": q["path"], "title": q["title"],
        "quote": q["quote"], "intent": q["intent"], "slots": q["slots"],
        "expected_intent": o["intent"],
        "expected_slots": o["slots"],
        "expected_outcome": expected_outcome,
        "refusal_class": refusal_class,
        "capability": o["capability"],
        "route": o["route"],
        "missing": o.get("missing"),
    }
    if q.get("quote_scope") is not None:
        entry["quote_scope"] = q["quote_scope"]
    if q.get("note") is not None:
        entry["note"] = q["note"]
    if q["id"] in DEVIATIONS:
        entry["deviation"] = DEVIATIONS[q["id"]]
    out["questions"].append(entry)

out["questions"].sort(key=lambda e: e["id"])
text = json.dumps(out, ensure_ascii=False, indent=2, sort_keys=True) + "\n"
open("testing/fixtures/question-corpus/questions.json", "w").write(text)
ids = [e["id"] for e in out["questions"]]
print("wrote", len(ids), "probes; unique:", len(set(ids)))
print(Counter(e["expected_outcome"] for e in out["questions"]))
print(Counter(e["refusal_class"] for e in out["questions"]))
