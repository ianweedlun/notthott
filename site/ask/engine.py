"""The ask engine: free text -> (intent, slots) -> answer or refusal.

Owner ruling 2026-12-14-ask-engine-vendoring-ruling.md: the engine is the
vendored hassil template matcher (vendor/, pinned byte-exact) plus
deterministic slot readers and a route table. Zero inference, no model
anywhere, no clock, no random, no set iteration in anything rendered.

This module is loaded BY PATH (importlib.util.spec_from_file_location), not
imported as a package: the stdlib already owns the name `site`, so `import
site.ask` would resolve to stdlib site, not this tree. Card 3's serve seam
and the eval harness both load it by path.

Outcome kinds (the whole vocabulary — a menu, never a guess):
  answer          matched intent maps to a SHIPPED capability; the outcome
                  names the route (pattern, or concrete URL when a resolver
                  resolves the slot value).
  refuse_missing  matched intent maps to a not-yet capability (or one that
                  has no CAPABILITIES row yet); the outcome names the row
                  (when one exists), the declared route, and the missing
                  input/data. No link until shipped.
  menu            nothing matched; the outcome lists the shipped
                  capabilities and their routes. This is the full-rule
                  refusal class (`refuse-no-route`): for removed chains,
                  uncarried mechanics and complaints the menu is the honest
                  answer.

The shipped/not-yet status of every capability is parsed from the tree's own
register (CAPABILITIES.md) at load time; if this module's route table and
the register disagree, load REFUSES with a named error (cap-drift) — the
engine never silently serves a stale notion of "shipped".
"""

import re
import sys
from pathlib import Path

_REPO_ROOT = Path(__file__).resolve().parents[2]
_VENDOR = str(_REPO_ROOT / "vendor")
if _VENDOR not in sys.path:
    sys.path.insert(0, _VENDOR)

from hassil import Intents, recognize  # noqa: E402 (vendored, path set above)

TEMPLATES_PATH = Path(__file__).resolve().parent / "templates.yaml"
CAPABILITIES_PATH = _REPO_ROOT / "CAPABILITIES.md"

# intent -> (capability row in CAPABILITIES.md or None, route pattern,
#            shipped?, missing description for refusals)
# `shipped?` is cross-checked against CAPABILITIES.md at load (cap-drift).
ROUTE_TABLE = {
    "route": (
        None,
        "/route?level={level}&faction={faction}",
        False,
        "leveling route data (no CAPABILITIES row yet)",
    ),
    "item": ("item page", "/item/<id>/", True, None),
    "item-search": ("search & suggest", "/search/?q={q}", True, None),
    "item-filter": ("search & suggest", "/search/?q={q}", True, None),
    "recipe": ("spell & recipe page", "/spell/<id>/", True, None),
    "quest": ("quest page", "/quest/<id>/", True, None),
    "npc": ("NPC & vendor page", "/npc/<id>/", True, None),
    "economy": ("market pages", "/market/", False, "market price data"),
    "profession": (
        "character & professions view",
        "/professions/",
        False,
        "profession data",
    ),
}

# Slot values that may carry a concrete id resolution (answer outcomes):
# intent -> (the slot whose value a resolver resolves to a page id, the
# page kind of the resolved route). Recipe probes carry the crafted
# thing's name in the `item` slot and resolve to /spell/<id>/; npc probes
# carry the NPC's name in the same `item` slot and resolve to /npc/<id>/.
_RESOLVABLE = {
    "item": ("item", "item"),
    "quest": ("quest", "quest"),
    "recipe": ("item", "spell"),
    "npc": ("item", "npc"),
}

# kind_word values from the ask templates -> the index's canonical kind.
KIND_WORDS = {
    "item": "item",
    "items": "item",
    "spell": "spell",
    "spells": "spell",
    "quest": "quest",
    "quests": "quest",
}

_FILTER_RE = re.compile(
    r"^(items|item|spells|spell|quests|quest)\s+(\d+(?:[-\u2013/]\d+)?)$",
    re.I,
)


def _filter_slots(raw):
    """Parse an explicit kind + id/range filter. None when the span is not
    one: the caller refuses by name, never guesses a route."""
    if raw is None:
        return None
    match = _FILTER_RE.match(str(raw).strip())
    if not match:
        return None
    kind = KIND_WORDS[match.group(1).lower()]
    return {"kind": kind, "id_range": match.group(2),
            "q": f"{match.group(1).lower()} {match.group(2)}"}

# Follow-up slot overrides (card 3): the follow-up URL re-runs the last
# intent with these slots overridden as plain query params. Any other
# query key is ignored — never a guess. The numeric keys go through the
# level reader; every other key is the raw param text.
_OVERRIDE_NUMERIC = ("level", "level_max", "skill")
SLOT_OVERRIDE_KEYS = _OVERRIDE_NUMERIC + (
    "faction", "zone", "item", "item_set", "quest", "dungeon", "goal",
    "set", "activity",
)


class CapDriftError(RuntimeError):
    """The route table and CAPABILITIES.md disagree about shipped status."""


def parse_capabilities(path=CAPABILITIES_PATH):
    """Parse the capability register: {row name: status}.

    Deterministic line parse of the markdown table; a row without a known
    status cell is a named error, never a default.
    """
    statuses = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line.startswith("|"):
            continue
        cells = [c.strip() for c in line.strip("|").split("|")]
        if len(cells) < 2 or cells[0] in ("capability", "---"):
            continue
        if cells[1] not in ("shipped", "not-yet"):
            raise CapDriftError(
                f"cap-status: CAPABILITIES.md row {cells[0]!r} has "
                f"status {cells[1]!r}; expected shipped|not-yet"
            )
        statuses[cells[0]] = cells[1]
    if not statuses:
        raise CapDriftError("cap-status: no rows parsed from CAPABILITIES.md")
    return statuses


def _check_register(statuses):
    """The cap-drift guard: route table vs the register, by name."""
    for intent, (capability, _route, shipped, _missing) in ROUTE_TABLE.items():
        if capability is None:
            continue
        register_status = statuses.get(capability)
        if register_status is None:
            raise CapDriftError(
                f"cap-drift: intent {intent!r} names capability "
                f"{capability!r} which has no CAPABILITIES.md row"
            )
        if register_status != ("shipped" if shipped else "not-yet"):
            raise CapDriftError(
                f"cap-drift: intent {intent!r} declares shipped={shipped} "
                f"but CAPABILITIES.md says {capability!r} is "
                f"{register_status!r}"
            )


def load_engine():
    """Load templates + the register. Raises CapDriftError on drift."""
    statuses = parse_capabilities()
    _check_register(statuses)
    intents = Intents.from_files([str(TEMPLATES_PATH)])
    return intents, statuses


def _first_int(text):
    """First integer in the captured span, or None."""
    match = re.search(r"\d+", text)
    return int(match.group(0)) if match else None


def _read_level(raw):
    """Deterministic level reader for a captured span.

    A leading number pair ("33/34", "1-60", "50 to 60") -> "a-b"; a leading
    plain number -> int; otherwise the first integer in the span; otherwise
    the raw text, trimmed. Never a guess: the value traces to the span.
    """
    text = raw.strip()
    lead = re.match(r"(\d+)(?:\s*[-–/]\s*(\d+))?", text)
    if lead:
        if lead.group(2):
            return f"{lead.group(1)}-{lead.group(2)}"
        return int(lead.group(1))
    first = _first_int(text)
    return first if first is not None else text


def _clean_span(raw):
    """Trim whitespace and surrounding punctuation from a captured span.

    Surrounding only — an apostrophe inside a name (Quel'Serrar) survives.
    """
    return raw.strip(" \t-\"'!?.,()[]").strip()


def read_slots(intent, result):
    """Deterministic slot readers over the matched entities.

    Readers parse values, they never guess: a slot the grammar captured is
    read by rule; anything else stays absent.
    """
    slots = {}
    for name, entity in result.entities.items():
        if name.startswith("noise"):
            continue  # filler captures: matched, never read
        raw = _clean_span(entity.text)
        if name in ("level", "level_raw"):
            slots["level"] = _read_level(raw)
        elif name == "level_max":
            first = _first_int(raw)
            if first is not None:
                slots["level_max"] = first
        elif name == "skill":
            first = _first_int(raw)
            if first is not None:
                slots["skill"] = first
        elif name == "zone":
            # A route "after <zone>" names a done zone.
            if intent == "route":
                slots.setdefault("done_zones", []).append(raw)
            else:
                slots["zone"] = raw
        elif name == "q":
            continue  # search-query slot is derived from other slots below
        else:
            slots[name] = raw
    if intent == "item-filter":
        parsed = _filter_slots(slots.pop("filter", None))
        if parsed is not None:
            slots.update(parsed)
    if intent == "item-search":
        # The shipped search route takes the most specific captured name.
        for key in ("item_set", "dungeon", "item"):
            if key in slots:
                slots["q"] = slots[key]
                break
    return slots


def _format_route(pattern, slots):
    """Fill a route pattern from slots; unfilled named fields stay named.

    A slot the player never gave is left as its {name} placeholder, so a
    refusal declares the route shape honestly instead of rendering an
    empty `=<slot>` field that reads as a destination. Never a guess.
    """
    route = pattern
    for key in sorted(re.findall(r"\{(\w+)\}", pattern)):
        value = slots.get(key)
        route = route.replace(
            "{" + key + "}", str(value) if value else "{" + key + "}")
    return route


def _npc_remainder(text, intent):
    """The exact name an npc template's trailing wildcard carried.

    hassil's wildcard drops . , and closing delimiters while it captures,
    so the slot text can lose characters that are part of the index name
    ("Mr. Smite" -> "Mr Smite", "Riding Horse (Brown)" -> "...(Brown").
    For an npc question the remainder of the sentence *is* the name, so the
    engine can re-resolve that exact string instead of reporting a row the
    index does carry. None when the text is not one of the npc shapes.
    """
    if intent != "npc":
        return None
    patterns = (
        r"^who\s+is\s+(?P<name>.+?)\s*$",
        r"^what\s+does\s+(?P<name>.+)\s+sell\s*$",
    )
    for pattern in patterns:
        match = re.match(pattern, text.strip(), re.I | re.S)
        if match:
            return match.group("name").strip()
    return None


def _outcome(intent, slots, statuses, resolver, text=None):
    """The route table applied to one (intent, slots) classification.

    `resolver` is called as resolver(name, kind) with the page kind the
    intent resolves to, so a name shared by several kinds (a quest and an
    NPC, a squirrel and two spells) resolves to the asked page rather than
    being discarded as ambiguous. The resolver returns None for a name it
    does not carry; the outcome then names the absence instead of guessing.
    """
    capability, pattern, shipped, missing = ROUTE_TABLE[intent]
    if shipped:
        route = _format_route(pattern, slots)
        resolved = None
        if resolver is not None and intent in _RESOLVABLE:
            slot_name, kind = _RESOLVABLE[intent]
            name = slots.get(slot_name)
            if name is not None:
                found = resolver(name, kind)
                if found is None and intent == "npc" and text is not None:
                    # The wildcard dropped punctuation; the sentence
                    # remainder is the exact name. Re-resolve it and keep
                    # it in the slot so the absence (if any) names it too.
                    raw = _npc_remainder(text, intent)
                    if raw and raw != name:
                        slots[slot_name] = raw
                        name = raw
                        found = resolver(raw, kind)
                if found is not None:
                    route = f"/{kind}/{found}/"
                    resolved = True
                else:
                    resolved = False
        outcome = {
            "kind": "answer",
            "intent": intent,
            "slots": slots,
            "capability": capability,
            "route": route,
        }
        if resolved is not None:
            outcome["resolved"] = resolved
        return outcome
    return {
        "kind": "refuse_missing",
        "intent": intent,
        "slots": slots,
        "capability": capability,
        "route": _format_route(pattern, slots),
        "missing": missing,
    }


def answer(text, engine=None, resolver=None):
    """Classify one probe text.

    resolver: optional callable(name, kind) -> id for item/quest/spell/npc
                  lookups; when it resolves, the route becomes the concrete
                  URL; when it returns None the outcome carries
                  `resolved: false` and names the absence.
                  Never a guess.
    """
    if engine is None:
        engine, statuses = load_engine()
    else:
        engine, statuses = engine
    result = recognize(text, engine)
    if result is None:
        return {
            "kind": "menu",
            "intent": None,
            "slots": {},
            "capability": None,
            "route": "/",
            "missing": "no template matched",
            "menu": _menu(statuses),
        }
    intent = result.intent.name
    slots = read_slots(intent, result)
    if intent == "item-filter" and "q" not in slots:
        return _filter_refusal(statuses)
    return _outcome(intent, slots, statuses, resolver, text)


def answer_with_overrides(text, overrides, engine=None, resolver=None):
    """Re-run one probe's intent with URL slot overrides (card 3).

    The follow-up URL carries the original text in `q` plus slot params;
    a matched intent's slots are overridden before route formatting and
    resolution, so the answer equals the fresh equivalent's. An unmatched
    text stays a menu — with no matched intent there is no last turn to
    re-run, and inventing one would be a guess.

    `resolver` has the same `resolver(name, kind)` contract as
    `answer`.
    """
    if engine is None:
        engine, statuses = load_engine()
    else:
        engine, statuses = engine
    result = recognize(text, engine)
    if result is None:
        return {
            "kind": "menu",
            "intent": None,
            "slots": {},
            "capability": None,
            "route": "/",
            "missing": "no template matched",
            "menu": _menu(statuses),
        }
    intent = result.intent.name
    slots = read_slots(intent, result)
    for key in SLOT_OVERRIDE_KEYS:
        value = overrides.get(key)
        if value is None or value == "":
            continue
        if key in _OVERRIDE_NUMERIC:
            slots[key] = _read_level(value)
        else:
            slots[key] = value
    if intent == "item-filter":
        parsed = _filter_slots(slots.pop("filter", None))
        if parsed is not None:
            slots.update(parsed)
    if intent == "item-search":
        # The shipped search route takes the most specific captured name,
        # re-derived over the overridden slots.
        for key in ("item_set", "dungeon", "item"):
            if key in slots:
                slots["q"] = slots[key]
                break
    if intent == "item-filter" and "q" not in slots:
        return _filter_refusal(statuses)
    # An overridden npc name is the answer, not a template artefact: do not
    # let the sentence remainder override the URL's slot value.
    return _outcome(
        intent, slots, statuses, resolver,
        None if "item" in overrides else text)


def _filter_refusal(statuses):
    """An explicit filter that is not a kind + id/range is a menu, never a
    guessed route."""
    return {
        "kind": "menu",
        "intent": None,
        "slots": {},
        "capability": None,
        "route": "/",
        "missing": "explicit kind/id filter",
        "menu": _menu(statuses),
    }


def shipped_menu():
    """The distinct shipped (capability, route) rows, in route-table order.

    Several intents can lead to one capability (item-search and item-filter
    both serve "search & suggest"); the menu names each shipped capability
    once, never once per intent. The cap-drift guard already checks every
    capability here against CAPABILITIES.md at load. Set membership only,
    never set iteration: the rendered order is ROUTE_TABLE's own.
    """
    menu = []
    seen = set()
    for capability, pattern, shipped, _missing in ROUTE_TABLE.values():
        if not shipped or capability is None:
            continue
        key = (capability, pattern)
        if key in seen:
            continue
        seen.add(key)
        menu.append({"capability": capability, "route": pattern})
    return menu


def _menu(statuses):
    """The shipped rows and their routes, in register order."""
    return shipped_menu()
