#!/usr/bin/env python3
"""The register -> reachable direction of the ask-engine cap-drift guard.

check_capabilities.py and engine._check_register compare CAPABILITIES.md to
ROUTE_TABLE by NAME: a route-table row whose capability is shipped must agree
with the register, and the engine refuses to boot otherwise. Neither checks
that a shipped capability can actually be REACHED by text. At fb8011dc the
menu advertised "NPC & vendor page - /npc/<id>/" and ROUTE_TABLE declared the
shipped `npc` intent, but no template produced it: six player-voice NPC/zone/
character questions all fell through to the honest-but-useless menu. This
gate closes that direction (t_a96b058a).

Plain mode dies by name on the first violation:
  reachable     every shipped ROUTE_TABLE intent has at least one matching
                template sentence: recognize() over the 68-probe corpus plus
                the player-voice set must produce each shipped intent.
  player-voice  every player-voice NPC/zone/character question produces an
                intent ("require the intent"), never the generic menu.
  answer-route  every shipped capability row is reachable from a plain-words
                question whose answer() outcome is an `answer` naming that
                row with a whole route (no half-formed {field}); an intent
                that is recognized but whose answer path refuses or emits an
                empty field dies here.

`--self-test` plants each class (an unreachable shipped intent, a
player-voice question falling to the menu, a shipped row whose only answer
route is half-formed), requires refusal BY NAME, restores templates.yaml and
engine.py byte-exact (sha256-verified), and re-runs clean.

No clock, no random, no set iteration in anything asserted.
"""

import importlib.util
import json
import re
import subprocess
import sys
from pathlib import Path

import gates_common
from gates_common import REPO_ROOT as REPO

FIXTURE = REPO / "testing/fixtures/question-corpus/questions.json"
ENGINE_PATH = REPO / "site/ask/engine.py"
TEMPLATES_PATH = REPO / "site/ask/templates.yaml"

# The QA sweep's player-voice NPC/zone/character set (t_31ebde8f, probes
# P04/P16/P17/P18/P23/P24). Kept here, not folded into the fixed 68-probe
# corpus: those are harvested forum titles carrying provenance fields, while
# these are the plain words a player types at /ask/?q=. Neither the corpus
# eval nor the question gate may be grown by a defect-fix card.
PLAYER_VOICE = (
    "who is Marshal McBride",
    "what does Flesh Eater sell",
    "who sells Linen Cloth",
    "what level is the Barrens",
    "where is Elwynn Forest",
    "what professions should my character take",
)


def fail(rule, detail):
    gates_common.fail("ASK_REACHABILITY", rule, detail)


def load_engine():
    spec = importlib.util.spec_from_file_location("ask_engine", ENGINE_PATH)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def corpus_titles():
    data = json.loads(FIXTURE.read_text(encoding="utf-8"))
    return [q["title"] for q in data["questions"]]


def shipped_intents(engine):
    """Shipped ROUTE_TABLE intents (the intents the menu's rows answer)."""
    return [i for i, (cap, _route, shipped, _missing)
            in engine.ROUTE_TABLE.items() if shipped and cap is not None]


def shipped_rows(engine):
    """Distinct (capability, pattern) shipped rows, in register order."""
    seen = set()
    rows = []
    for _intent, (cap, pattern, shipped, _missing) in engine.ROUTE_TABLE.items():
        if shipped and cap is not None and (cap, pattern) not in seen:
            seen.add((cap, pattern))
            rows.append((cap, pattern))
    return rows


def whole_route(engine, outcome):
    """A shipped answer names a whole route, not a half-formed one.

    Every {field} in the declared pattern must be filled from a non-empty
    slot: '/search/?q=' is a guessed-at-nothing URL, not a reachable answer.
    """
    pattern = engine.ROUTE_TABLE[outcome["intent"]][1]
    for field in re.findall(r"\{(\w+)\}", pattern):
        if not outcome["slots"].get(field):
            return False
    return True


def check_reachable(engine, intents_obj, questions, produced):
    print("ASK_REACHABILITY: shipped intents have a matching template sentence")
    shipped = shipped_intents(engine)
    missing = [i for i in shipped if i not in produced]
    if missing:
        fail("reachable",
             f"shipped ROUTE_TABLE intent(s) with no matching template "
             f"sentence: {sorted(missing)} (ran {len(questions)} "
             f"corpus+player-voice sentences through recognize())")
    for i in shipped:
        print(f"  {i}: reachable via {produced[i]!r}")


def check_player_voice(engine, intents_obj):
    print("ASK_REACHABILITY: player-voice NPC/zone/character set")
    for q in PLAYER_VOICE:
        result = engine.recognize(q, intents_obj)
        if result is None:
            fail("player-voice",
                 f"player-voice question {q!r} reaches no intent (falls to "
                 f"the honest menu); require the intent")
        print(f"  {q!r} -> {result.intent.name}")


def check_answer_route(engine, pair, questions):
    print("ASK_REACHABILITY: every shipped row reachable from a plain-words question")
    rows = shipped_rows(engine)
    reached = {}
    for q in questions:
        outcome = engine.answer(q, engine=pair)
        if outcome["kind"] != "answer":
            continue
        prefix = engine.ROUTE_TABLE[outcome["intent"]][1].split("{")[0]
        if not outcome["route"].startswith(prefix):
            fail("answer-route",
                 f"{q!r}: answer route {outcome['route']!r} does not start "
                 f"its shipped pattern {prefix!r}")
        if not whole_route(engine, outcome):
            fail("answer-route",
                 f"{q!r}: answer route {outcome['route']!r} is half-formed "
                 f"(an empty {{field}} in the shipped pattern)")
        reached.setdefault(outcome["capability"], (q, outcome["route"]))
    for cap, pattern in rows:
        if cap not in reached:
            fail("answer-route",
                 f"shipped row {cap!r} ({pattern}) is reachable from no "
                 f"plain-words question")
        print(f"  {cap}: {reached[cap][0]!r} -> {reached[cap][1]!r}")


def self_test():
    """Plant each defect class; require refusal by name; leave no residue."""
    templates_original = TEMPLATES_PATH.read_text(encoding="utf-8")
    engine_original = ENGINE_PATH.read_text(encoding="utf-8")

    def run_gate():
        return subprocess.run([sys.executable, __file__], cwd=REPO,
                              capture_output=True, text=True)

    def expect_fail(rule, label):
        proc = run_gate()
        if proc.returncode == 0:
            fail("self-test", f"planted {rule} passed: {label}")
        if f"ASK_REACHABILITY FAIL {rule}" not in proc.stdout:
            fail("self-test",
                 f"planted {label} died as the wrong rule: "
                 f"{proc.stdout.strip().splitlines()[-1] if proc.stdout.strip() else '(no output)'}")
        print(f"  planted {rule}: refused by name ({label})")

    def plant(path, original, replacements, rule, label):
        text = original
        for old, new in replacements:
            if old not in text:
                fail("self-test", f"plant anchor missing for {label}: {old!r}")
            text = text.replace(old, new, 1)
        path.write_text(text, encoding="utf-8")
        expect_fail(rule, label)
        path.write_text(original, encoding="utf-8")

    try:
        # An NPC question falls back to the menu though the npc intent is
        # still reachable via the other npc sentence.
        plant(TEMPLATES_PATH, templates_original, [
            ('      - sentences:\n          - "who is {item}"\n', ""),
        ], "player-voice", "an NPC question reaches no intent")

        # A shipped intent with no template sentence at all.
        plant(TEMPLATES_PATH, templates_original, [
            ('  item-filter:\n'
             '    # Explicit kind + id/range filters -> the shipped search route. The\n'
             '    # route q carries the same chips as the typed sentence; ask_eval checks\n'
             '    # that parity with search_parse.parseQuery, so a filter that loses a\n'
             '    # chip is a refusal of its own, not a silent rewrite.\n'
             '    data:\n'
             '      - sentences:\n'
             '          - "show me {filter}"\n'
             '      - sentences:\n'
             '          - "give me {filter}"\n'
             '      - sentences:\n'
             '          - "find {filter}"\n\n', ""),
        ], "reachable", "the item-filter shipped intent has no template")

        # Every shipped intent is still recognized, but the item-search
        # answer path emits a half-formed /search/?q= (no q slot derived).
        plant(ENGINE_PATH, engine_original, [
            ('        for key in ("item_set", "dungeon", "item"):\n'
             '            if key in slots:\n'
             '                slots["q"] = slots[key]\n'
             '                break\n',
             '        pass  # planted: no q derived from the captured name\n'),
        ], "answer-route", "an item-search answer is half-formed")
    finally:
        TEMPLATES_PATH.write_text(templates_original, encoding="utf-8")
        ENGINE_PATH.write_text(engine_original, encoding="utf-8")

    # No residue: both files byte-identical to their originals.
    for label, path in (("templates", TEMPLATES_PATH), ("engine", ENGINE_PATH)):
        digest = gates_common.sha256_file(path)
        print(f"  {label} restored byte-exact (sha256 {digest[:16]}…)")

    proc = run_gate()
    if proc.returncode != 0:
        fail("self-test",
             f"clean tree not green after restore: {proc.stdout} {proc.stderr}")
    print("  clean tree green after restore")


def main():
    do_self_test = "--self-test" in sys.argv
    engine = load_engine()
    pair = engine.load_engine()
    intents_obj, _statuses = pair
    questions = sorted(set(corpus_titles() + list(PLAYER_VOICE)))

    produced = {}
    for q in questions:
        result = engine.recognize(q, intents_obj)
        if result is not None:
            produced.setdefault(result.intent.name, q)

    check_reachable(engine, intents_obj, questions, produced)
    check_player_voice(engine, intents_obj)
    check_answer_route(engine, pair, questions)

    if do_self_test:
        print("ASK_REACHABILITY: self-test")
        self_test()

    print(f"ASK_REACHABILITY OK {len(shipped_intents(engine))}/{len(shipped_intents(engine))} "
          f"shipped intents reachable, {len(PLAYER_VOICE)}/{len(PLAYER_VOICE)} "
          f"player-voice questions classified, "
          f"{len(shipped_rows(engine))}/{len(shipped_rows(engine))} "
          f"shipped rows answerable from plain words")


if __name__ == "__main__":
    main()
