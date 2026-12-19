#!/usr/bin/env python3
"""The question gate (card 4 of the ask-engine lane, t_4a8213a7).

The ask & chat capability's enforcing gate: the probe corpus classifies
pass=1.000, every refusal carries its reason and its route, an unresolvable
name is a named absence (never a guessed answer), and repeated runs are
byte-identical. It re-runs the ask_eval harness's own checks (same fixture,
same engine, no second corpus) and adds the rules the CAPABILITIES flip
stands on.

Plain mode dies by rule name on the first violation:
  probe-count / provenance / fixture-schema / pass-rate / intent-match /
  slots-match / answer-route / refusal-missing-input / refusal-route /
  resolution / no-guess / determinism

`--self-test` plants each defect class — three in the corpus fixture, four
in a mutated copy of the engine on disk — and requires refusal BY NAME,
then restores pristine bytes and leaves no residue.

No clock, no random, no set iteration in anything rendered or verified.
"""

import hashlib
import importlib.util
import json
import subprocess
import sys
import tempfile
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO
EVAL_PATH = REPO / "testing/ask_eval.py"
ENGINE_PATH = REPO / "site/ask/engine.py"


def fail(rule, detail):
    gates_common.fail("QUESTION_GATE", rule, detail)


def load_eval():
    spec = importlib.util.spec_from_file_location("ask_eval", EVAL_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    # The eval's own refusals must die under THIS gate's name — a plant
    # that dies as "ASK_EVAL FAIL" proves nothing about the gate.
    module.fail = fail
    return module


def load_engine_module():
    """The ask engine MODULE (same by-path load the eval harness uses)."""
    spec = importlib.util.spec_from_file_location("ask_engine", ENGINE_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check_refusal_shapes(eval_mod, questions, results):
    """Pre-expectation shape scan over the corpus results.

    Every expected refusal of the refuse-missing class must carry a
    missing-input reason and a non-root route — checked BEFORE the
    expectation diff, so a dropped reason or emptied route dies by its own
    rule name instead of masquerading as a pass-rate mismatch.
    """
    for probe, result in zip(
        sorted(questions, key=lambda q: q["id"]), results
    ):
        if probe["expected_outcome"] != "refuse":
            continue
        if result["refusal_class"] == "refuse-no-route":
            continue  # menu outcome: shape is check_routes' business
        raw = result["raw"]
        if not str(raw.get("missing") or "").strip():
            fail("refusal-reason",
                 f"{probe['id']}: refusal names no missing input")
        if (raw.get("route") or "") in ("", "/"):
            fail("refusal-route",
                 f"{probe['id']}: refusal names no route")


def check_no_guess(eval_mod, engine_mod, pair, tmp_root: Path):
    """Resolution and the no-guess rule, over the item-slice read model.

    A named fixture row resolves to its concrete page URL; an unknown name
    is a named absence (resolved: false, refuse) — NEVER an answer with a
    fabricated route. This is the rule the CAPABILITIES flip stands on:
    a menu, never a guess.
    """
    model = eval_mod.build_read_model(tmp_root)
    import sqlite3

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

    def resolver(name, kind=None):
        if kind == "item":
            return item_names.get(name)
        if kind == "quest":
            return quest_names.get(name)
        if kind == "spell":
            return spell_names.get(name)
        if kind is None:
            if name in item_names:
                return item_names[name]
            if name in quest_names:
                return quest_names[name]
            if name in spell_names:
                return spell_names[name]
        return None

    item_name = sorted(item_names)[0]
    outcome = engine_mod.answer(
        f"{item_name} quest page two versions", engine=pair,
        resolver=resolver)
    if outcome.get("kind") != "answer" or not outcome.get("resolved"):
        fail("resolution", f"{item_name!r} did not resolve: {outcome}")
    if outcome["route"] != f"/item/{item_names[item_name]}/":
        fail("resolution",
             f"{item_name!r} resolved to {outcome['route']!r}")
    print(f"  {item_name!r} -> /item/{item_names[item_name]}/")

    unknown = "No Such Item Anywhere"
    outcome = engine_mod.answer(
        f"{unknown} quest page two versions", engine=pair,
        resolver=resolver)
    if outcome.get("resolved") is not False:
        fail("no-guess",
             f"unknown name {unknown!r} did not produce a named absence "
             f"(resolved: false): {outcome}")
    if "<" not in outcome.get("route", ""):
        fail("no-guess",
             f"unknown name {unknown!r} resolved to the concrete route "
             f"{outcome.get('route')!r} — the engine guessed an id")
    print(f"  unknown {unknown!r} -> named absence (resolved: false), "
          f"never a guessed id")


def self_test(eval_mod, fixture_original, engine_original, questions):
    """Plant each defect class; require refusal by name; leave no residue."""

    def run_gate():
        return subprocess.run(
            [sys.executable, __file__], cwd=REPO,
            capture_output=True, text=True)

    def expect_fail(rule, label):
        proc = run_gate()
        if proc.returncode == 0:
            fail("self-test", f"planted {rule} passed: {label}")
        if f"QUESTION_GATE FAIL {rule}" not in proc.stdout:
            fail("self-test",
                 f"planted {label} died as the wrong rule: "
                 f"{proc.stdout.strip().splitlines()[-1] if proc.stdout.strip() else '(no output)'}")
        print(f"  planted {rule}: refused by name ({label})")

    def restore():
        eval_mod.FIXTURE.write_text(fixture_original, encoding="utf-8")
        ENGINE_PATH.write_text(engine_original, encoding="utf-8")

    try:
        def plant_fixture(mutate, rule, label):
            data = json.loads(fixture_original)
            eval_mod.FIXTURE.write_text(
                json.dumps(mutate(data), ensure_ascii=False, indent=2,
                           sort_keys=True) + "\n", encoding="utf-8")
            expect_fail(rule, label)
            eval_mod.FIXTURE.write_text(fixture_original, encoding="utf-8")

        def plant_engine(replacements, rule, label):
            text = engine_original
            for old, new in replacements:
                if old not in text:
                    fail("self-test",
                         f"plant anchor missing for {label}: {old!r}")
                text = text.replace(old, new, 1)
            ENGINE_PATH.write_text(text, encoding="utf-8")
            expect_fail(rule, label)
            ENGINE_PATH.write_text(engine_original, encoding="utf-8")

        # --- fixture plants ---

        def flip_intent(d):
            d["questions"][7]["expected_intent"] = "not-an-intent"
            return d

        def guess_slots(d):
            d["questions"][7]["expected_slots"] = {"guessed": "slots"}
            return d

        def truncate_dup(d):
            d["questions"] = d["questions"][:10]
            d["questions"][1] = dict(d["questions"][0])
            return d

        plant_fixture(flip_intent, "intent-match", "wrong expected intent")
        plant_fixture(guess_slots, "slots-match", "guessed expected slots")
        plant_fixture(truncate_dup, "probe-count",
                    "truncated corpus with a duplicate id")

        # --- engine plants ---

        # guessed answer: an unresolvable name still yields an answer with
        # a (fabricated) concrete route — the no-guess rule must catch it.
        plant_engine([(
            "                if found is not None:\n"
            "                    route = f\"/{kind}/{found}/\"\n"
            "                    resolved = True\n",
            "                if True:\n"
            "                    route = f\"/{kind}/{found}/\"\n"
            "                    resolved = True\n",
        )], "no-guess", "guessed answer for an unknown name")

        # missing refusal reason: the refusal names no missing input.
        plant_engine([(
            "        \"missing\": missing,\n    }\n",
            "    }\n",
        )], "refusal-reason", "refusal reason dropped")

        # missing refusal route: the refusal names no route.
        plant_engine([(
            "        \"route\": _format_route(pattern, slots),\n"
            "        \"missing\": missing,\n",
            "        \"route\": \"/\",\n        \"missing\": missing,\n",
        )], "refusal-route", "refusal route emptied")

        # nondeterministic parse: repeated runs diverge. The phantom slot
        # rides a counter modulo 3 — the read_slots call count per run is
        # even (most probes match a template), so a modulo-2 plant
        # would realign every run and prove nothing.
        plant_engine([
            (
                "import re\nimport sys\n",
                "import re\nimport sys\n"
                "_GATE_COUNTER = [0]\n"
                "def _gate_nondet():\n"
                "    _GATE_COUNTER[0] += 1\n"
                "    return _GATE_COUNTER[0] % 3 == 0\n",
            ),
            (
                "    slots = {}\n"
                "    for name, entity in result.entities.items():\n",
                "    slots = {}\n"
                "    if _gate_nondet():\n"
                "        slots[\"_phantom\"] = \"planted-nondeterminism\"\n"
                "    for name, entity in result.entities.items():\n",
            ),
        ], "determinism", "nondeterministic slot reader")
    finally:
        restore()

    # No residue: both files byte-identical to their originals.
    for label, path, original in (
        ("fixture", eval_mod.FIXTURE, fixture_original),
        ("engine", ENGINE_PATH, engine_original),
    ):
        if path.read_text(encoding="utf-8") != original:
            fail("self-test", f"{label} not restored byte-exact")
        digest = hashlib.sha256(
            path.read_bytes()).hexdigest()
        print(f"  {label} restored byte-exact (sha256 {digest[:16]}…)")

    # The gate must still pass on the restored tree.
    proc = run_gate()
    if proc.returncode != 0:
        fail("self-test",
             f"clean tree not green after restore: {proc.stdout} {proc.stderr}")
    print("  clean tree green after restore")


EXPECTED_PROBES = 68


def check_probe_count(questions):
    """The corpus is a fixed size; truncation or a duplicate id must die by
    name, not slip through a smaller corpus."""
    ids = [q.get("id") for q in questions]
    if len(ids) != EXPECTED_PROBES or len(set(ids)) != EXPECTED_PROBES:
        fail("probe-count",
             f"expected {EXPECTED_PROBES} probes, found {len(ids)} "
             f"(unique {len(set(ids))})")


def main():
    do_self_test = "--self-test" in sys.argv
    eval_mod = load_eval()
    data, questions = eval_mod.load_fixture()
    fixture_original = eval_mod.FIXTURE.read_text(encoding="utf-8")
    engine_original = ENGINE_PATH.read_text(encoding="utf-8")

    # The corpus is a fixed size; truncation or a duplicate id must die by
    # name before any classification runs (the ask eval owns the same rule).
    check_probe_count(questions)

    print("QUESTION_GATE: corpus")
    engine_mod = load_engine_module()
    pair = engine_mod.load_engine()

    # Determinism FIRST: three full-corpus runs, byte-identical. A
    # nondeterministic parse must die as "determinism", not masquerade as
    # an expectation mismatch.
    print("QUESTION_GATE: determinism (3 runs, byte-identical)")
    runs = []
    for _ in range(3):
        runs.append(json.dumps(
            eval_mod.run_corpus(engine_mod, pair, questions),
            ensure_ascii=False, sort_keys=True))
    if len(set(runs)) != 1:
        fail("determinism", "repeated runs differ")
    print("  3 runs byte-identical")

    results = eval_mod.run_corpus(engine_mod, pair, questions)
    check_refusal_shapes(eval_mod, questions, results)
    eval_mod.check_expectations(questions, results)
    print(f"  pass=1.000 ({len(questions)}/{len(questions)}, no guess)")

    print("QUESTION_GATE: refusal shapes (reason + route on every refusal)")
    eval_mod.check_routes(engine_mod, results)

    print("QUESTION_GATE: no-guess (resolution over the read model)")
    with tempfile.TemporaryDirectory() as tmp:
        check_no_guess(eval_mod, engine_mod, pair, Path(tmp))

    if do_self_test:
        print("QUESTION_GATE: self-test")
        self_test(eval_mod, fixture_original, engine_original, questions)

    print(f"QUESTION_GATE OK {len(questions)}/{len(questions)} classified pass=1.000; "
          "refusals carry reason and route; unknown names are named absences; "
          "outcomes deterministic")


if __name__ == "__main__":
    main()
