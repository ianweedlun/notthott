#!/usr/bin/env python3
"""The ask-engine eval (card 2 of the ask-engine lane, t_6a1c929e).

Runs the vendored-hassil engine (site/ask/) over the 63-probe corpus
(testing/fixtures/question-corpus/questions.json) and enforces the card's
acceptance:

- probe-count : 63 unique ids, provenance fields present
- pass-rate   : pass=1.000 — every probe's engine outcome matches the
                fixture's tree-native expectation (outcome kind, refusal
                class, intent, slots, capability, route, missing input)
- answer-route: every `answer` outcome names a route of a SHIPPED
                capability row (checked against CAPABILITIES.md, not a
                literal list)
- refusal-shape: every refusal names the missing input and the owning
                capability/route (menu outcomes name the shipped rows)
- determinism : three repeated full-corpus runs are byte-identical
- resolution  : item/quest/spell id resolution through the item-slice
                read-model fixture (the same make_kb +
                read_model_fixture producer the page gate uses): a
                fixture name resolves to its /item/<id>/, /quest/<id>/
                or /spell/<id>/ URL (a recipe probe's name resolves as
                a spell), an unknown name is a named absence

`--self-test` plants each defect class and requires the eval to refuse by
name, then restores pristine bytes and leaves no residue.

No clock, no random, no set iteration in anything rendered or verified.
"""

import importlib.util
import json
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
FIXTURE = REPO / "testing/fixtures/question-corpus/questions.json"
ENGINE_PATH = REPO / "site/ask/engine.py"
PROVENANCE_FIELDS = (
    "id", "src", "url", "date", "family", "path", "title", "quote",
    "intent", "slots",
)
EXPECTED_FIELDS = (
    "expected_intent", "expected_slots", "expected_outcome",
    "refusal_class", "capability", "route", "missing",
)


def fail(rule, detail):
    print(f"ASK_EVAL FAIL {rule}: {detail}")
    sys.exit(1)


def load_engine():
    spec = importlib.util.spec_from_file_location("ask_engine", ENGINE_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def load_fixture():
    try:
        data = json.loads(FIXTURE.read_text(encoding="utf-8"))
    except Exception as exc:  # manifest-parses class
        fail("fixture-parses", f"{FIXTURE}: {exc}")
    questions = data.get("questions")
    if not isinstance(questions, list):
        fail("fixture-parses", "no questions array")
    ids = [q.get("id") for q in questions]
    if len(ids) != 63:
        fail("probe-count", f"expected 63 probes, found {len(ids)}")
    if len(set(ids)) != 63:
        dupes = sorted({i for i in ids if ids.count(i) > 1})
        fail("probe-count", f"duplicate ids: {dupes}")
    for q in questions:
        missing = [f for f in PROVENANCE_FIELDS if f not in q]
        if missing:
            fail("provenance", f"{q.get('id')}: missing {missing}")
        missing = [f for f in EXPECTED_FIELDS if f not in q]
        if missing:
            fail("fixture-schema", f"{q.get('id')}: missing {missing}")
        for field in ("title", "quote"):
            if len(str(q[field]).strip()) < 8:
                fail("provenance", f"{q['id']}: {field} too short")
    return data, questions


def outcome_of(engine_module, pair, probe):
    """The engine outcome flattened to the fixture's expectation shape."""
    o = engine_module.answer(probe["title"], engine=pair)
    if o["kind"] == "answer":
        outcome, refusal_class = "answer", None
    elif o["kind"] == "menu":
        outcome, refusal_class = "refuse", "refuse-no-route"
    else:
        outcome, refusal_class = "refuse", "refuse-missing-capability"
    return {
        "kind": o["kind"],
        "expected_outcome": outcome,
        "refusal_class": refusal_class,
        "intent": o["intent"],
        "slots": o["slots"],
        "capability": o["capability"],
        "route": o["route"],
        "missing": o.get("missing"),
        "raw": o,
    }


def run_corpus(engine_module, pair, questions):
    """One full pass; returns the list of comparison dicts (sorted by id)."""
    results = []
    for probe in sorted(questions, key=lambda q: q["id"]):
        results.append(outcome_of(engine_module, pair, probe))
    return results


def check_expectations(questions, results):
    """Every expectation field dies by its own rule name.

    The self-test plants intent and slots defects and requires the eval to
    refuse BY NAME — a plant that dies as generic pass-rate proves nothing
    about the rule that was supposed to catch it (fry's t_692f5d3c
    residual, fixed here).
    """
    misses = []
    for probe, result in zip(
        sorted(questions, key=lambda q: q["id"]), results
    ):
        pid = probe["id"]
        if result["expected_outcome"] != probe["expected_outcome"]:
            misses.append((pid, "outcome",
                           f"expected {probe['expected_outcome']}, "
                           f"got {result['expected_outcome']}"))
            continue
        if result["refusal_class"] != probe["refusal_class"]:
            misses.append((pid, "refusal-class",
                           f"expected {probe['refusal_class']}, "
                           f"got {result['refusal_class']}"))
            continue
        if result["intent"] != probe["expected_intent"]:
            misses.append((pid, "intent",
                           f"expected {probe['expected_intent']!r}, "
                           f"got {result['intent']!r}"))
            continue
        if result["slots"] != probe["expected_slots"]:
            misses.append((pid, "slots",
                           f"expected {probe['expected_slots']!r}, "
                           f"got {result['slots']!r}"))
            continue
        if result["capability"] != probe["capability"]:
            misses.append((pid, "capability",
                           f"expected {probe['capability']!r}, "
                           f"got {result['capability']!r}"))
            continue
        if result["route"] != probe["route"]:
            misses.append((pid, "route",
                           f"expected {probe['route']!r}, "
                           f"got {result['route']!r}"))
            continue
        if result["missing"] != probe["missing"]:
            misses.append((pid, "missing",
                           f"expected {probe['missing']!r}, "
                           f"got {result['missing']!r}"))
    if misses:
        for pid, field, detail in misses[:10]:
            print(f"  {pid}: {field}: {detail}")
        by_field = {field for _pid, field, _detail in misses}
        if "intent" in by_field:
            rule = "intent-match"
        elif "slots" in by_field:
            rule = "slots-match"
        else:
            rule = "pass-rate"
        fail(rule, f"{len(misses)}/63 probes mismatched — "
                   f"pass={1 - len(misses) / 63:.3f}, need 1.000")


def check_routes(engine_module, results):
    """Every answer names a route of a shipped row; refusals are shaped."""
    shipped_patterns = {
        pattern for (capability, pattern, shipped, _missing)
        in engine_module.ROUTE_TABLE.values()
        if shipped and capability is not None
    }
    for result in results:
        raw = result["raw"]
        if result["expected_outcome"] == "answer":
            pattern = engine_module.ROUTE_TABLE[raw["intent"]][1]
            if pattern not in shipped_patterns:
                fail("answer-route",
                     f"{raw['intent']}: pattern {pattern!r} is not a "
                     f"shipped route pattern")
            if not raw["route"].startswith(pattern.split("{")[0]):
                fail("answer-route",
                     f"route {raw['route']!r} does not start its pattern")
        elif result["refusal_class"] == "refuse-missing-capability":
            if not raw.get("missing"):
                fail("refusal-missing-input",
                     f"intent {raw['intent']}: refusal names no missing "
                     f"input")
            if not raw.get("route") or raw["route"] == "/":
                fail("refusal-route",
                     f"intent {raw['intent']}: refusal names no route")
            # The owning capability, except for intents whose answer has no
            # CAPABILITIES row yet (the route table declares capability
            # None and the missing-input string says so).
            if not raw.get("capability") and \
                    engine_module.ROUTE_TABLE[raw["intent"]][0] is not None:
                fail("refusal-route",
                     f"intent {raw['intent']}: refusal names no owning "
                     f"capability")
        else:  # menu
            menu = raw.get("menu") or []
            if not menu:
                fail("refusal-route", "menu outcome names no shipped rows")
            for entry in menu:
                if entry["route"] not in shipped_patterns:
                    fail("refusal-route",
                         f"menu row {entry['capability']!r} names "
                         f"{entry['route']!r} — not a shipped pattern")


def build_read_model(out_dir: Path) -> Path:
    """The item-slice read model, built the way the page gate builds it."""
    out = out_dir / "kbroot"
    for cmd in (
        ["python3", "testing/fixtures/item-slice/make_kb.py", "--out", str(out)],
        ["python3", "testing/read_model_fixture.py", "--out", str(out)],
    ):
        proc = subprocess.run(cmd, cwd=REPO, capture_output=True, text=True)
        if proc.returncode != 0:
            fail("fixture-build", f"{' '.join(cmd)}: {proc.stderr.strip()}")
    return out / "wow-sync/databases/recipes/wow-forever-db/wow_read.db"


def check_resolution(engine, tmp_root: Path):
    """Item, quest and spell id resolution through the read-model fixture.

    A named row resolves to its concrete /item/<id>/, /quest/<id>/ or
    /spell/<id>/ URL (a recipe probe's name resolves as a spell); an
    unknown name is a named absence (resolved: false), never a guessed
    URL.
    """
    model = build_read_model(tmp_root)
    conn = sqlite3.connect(f"file:{model}?mode=ro", uri=True)
    try:
        item_names = dict(conn.execute(
            "select name, id from r_items where name is not null"))
        quest_names = dict(conn.execute(
            "select name, id from r_quests where name is not null"))
        spell_names = dict(conn.execute(
            "select name, id from r_spells where name is not null"))
    finally:
        conn.close()

    def resolver(name):
        if name in item_names:
            return item_names[name]
        if name in quest_names:
            return quest_names[name]
        if name in spell_names:
            return spell_names[name]
        return None

    engine_inst, statuses = engine.load_engine()
    item_name = sorted(item_names)[0]
    outcome = engine.answer(
        f"{item_name} quest page two versions",
        engine=(engine_inst, statuses), resolver=resolver,
    )
    if outcome["kind"] != "answer" or not outcome.get("resolved"):
        fail("resolution", f"{item_name!r} did not resolve: {outcome}")
    if outcome["route"] != f"/item/{item_names[item_name]}/":
        fail("resolution",
             f"{item_name!r} resolved to {outcome['route']!r}, "
             f"expected /item/{item_names[item_name]}/")
    quest_name = "The Example Bounty"
    if quest_name not in quest_names:
        fail("resolution", f"fixture quest {quest_name!r} missing from "
                           f"the read model")
    outcome = engine.answer(
        f"{quest_name} comment",
        engine=(engine_inst, statuses), resolver=resolver,
    )
    if outcome["kind"] != "answer" or not outcome.get("resolved"):
        fail("resolution", f"{quest_name!r} did not resolve: {outcome}")
    if outcome["route"] != f"/quest/{quest_names[quest_name]}/":
        fail("resolution",
             f"{quest_name!r} resolved to {outcome['route']!r}, "
             f"expected /quest/{quest_names[quest_name]}/")
    spell_name = "Lone Spell"
    if spell_name not in spell_names:
        fail("resolution", f"fixture spell {spell_name!r} missing from "
                           f"the read model")
    outcome = engine.answer(
        f"BoP for {spell_name}?!",
        engine=(engine_inst, statuses), resolver=resolver,
    )
    if outcome["kind"] != "answer" or not outcome.get("resolved"):
        fail("resolution", f"{spell_name!r} did not resolve: {outcome}")
    if outcome["route"] != f"/spell/{spell_names[spell_name]}/":
        fail("resolution",
             f"{spell_name!r} resolved to {outcome['route']!r}, "
             f"expected /spell/{spell_names[spell_name]}/")
    outcome = engine.answer(
        "No Such Item Anywhere quest page two versions",
        engine=(engine_inst, statuses), resolver=resolver,
    )
    if outcome.get("resolved") is not False:
        fail("resolution",
             f"unknown name did not produce a named absence: {outcome}")
    print(f"  resolution: {item_name!r} -> /item/{item_names[item_name]}/; "
          f"{quest_name!r} -> /quest/{quest_names[quest_name]}/; "
          f"{spell_name!r} -> /spell/{spell_names[spell_name]}/; "
          f"unknown -> named absence")


def self_test(engine, questions):
    """Plant each defect class; require refusal by name; leave no residue."""
    original = FIXTURE.read_text(encoding="utf-8")
    data = json.loads(original)

    def expect_fail(rule, mutate, label):
        mutated = mutate(json.loads(original))
        FIXTURE.write_text(
            json.dumps(mutated, ensure_ascii=False, indent=2,
                       sort_keys=True) + "\n")
        proc = subprocess.run(
            [sys.executable, __file__], cwd=REPO,
            capture_output=True, text=True)
        if proc.returncode == 0:
            FIXTURE.write_text(original)
            fail("self-test", f"planted {rule} passed: {label}")
        # A plant must die by the rule that exists to catch it — a plant
        # that dies as generic pass-rate proves nothing about the rule
        # (fry's t_692f5d3c residual: expect_fail checked returncode only).
        if f"ASK_EVAL FAIL {rule}" not in proc.stdout:
            FIXTURE.write_text(original)
            fail("self-test",
                 f"planted {rule} died as the wrong rule ({label}): "
                 f"{proc.stdout.strip().splitlines()[-1] if proc.stdout.strip() else '(no output)'}")
        print(f"  planted {rule}: refused by name ({label})")
        FIXTURE.write_text(original)

    def truncate(d):
        d["questions"] = d["questions"][:10]
        return d

    def dup_id(d):
        d["questions"][5] = dict(d["questions"][4])
        return d

    def strip_quote(d):
        d["questions"][3]["quote"] = ""
        return d

    def flip_outcome(d):
        d["questions"][7]["expected_outcome"] = (
            "refuse"
            if d["questions"][7]["expected_outcome"] == "answer"
            else "answer"
        )
        return d

    def flip_intent(d):
        d["questions"][7]["expected_intent"] = "not-an-intent"
        return d

    def guess_slots(d):
        d["questions"][7]["expected_slots"] = {"guessed": "slots"}
        return d

    expect_fail("probe-count", truncate, "corpus truncated to 10")
    expect_fail("probe-count", dup_id, "duplicate id")
    expect_fail("provenance", strip_quote, "empty quote")
    expect_fail("pass-rate", flip_outcome, "flipped expected outcome")
    expect_fail("intent-match", flip_intent, "wrong expected intent")
    expect_fail("slots-match", guess_slots, "guessed expected slots")

    # The eval must still pass on the restored bytes.
    proc = subprocess.run([sys.executable, __file__, "--no-resolution"],
                          cwd=REPO, capture_output=True, text=True)
    if proc.returncode != 0:
        fail("self-test", f"clean tree not green after restore: "
                          f"{proc.stdout} {proc.stderr}")
    print("  clean tree green after restore")


def main():
    no_resolution = "--no-resolution" in sys.argv
    do_self_test = "--self-test" in sys.argv
    engine = load_engine()
    _data, questions = load_fixture()
    pair = engine.load_engine()

    print("ASK_EVAL: corpus")
    results = run_corpus(engine, pair, questions)
    check_expectations(questions, results)
    check_routes(engine, results)
    print(f"  pass=1.000 (63/63, no guess)")

    print("ASK_EVAL: determinism (3 runs, byte-identical)")
    runs = []
    for _ in range(3):
        runs.append(json.dumps(
            run_corpus(engine, pair, questions),
            ensure_ascii=False, sort_keys=True))
    if len(set(runs)) != 1:
        fail("determinism", "repeated runs differ")
    print("  3 runs byte-identical")

    if not no_resolution:
        print("ASK_EVAL: item-id resolution (item-slice read model)")
        with tempfile.TemporaryDirectory() as tmp:
            check_resolution(engine, Path(tmp))

    if do_self_test:
        print("ASK_EVAL: self-test")
        self_test(engine, questions)

    print("ASK_EVAL OK 63/63 classified; outcomes deterministic; "
          "answers and refusals carry their routes")


if __name__ == "__main__":
    main()
