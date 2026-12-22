"""Score and merge item/spell search candidates.

The old implementation fetched items first and returned as soon as it hit the
result cap, so a short ID, an item with no sparse row, or a spell could be
hidden behind twenty item name matches. This module scores candidates by
ID/name specificity, de-duplicates by entity, merges both types, and keeps a
balanced share of each type when both exist.
"""


def _score(name: str | None, ident: int, query: str) -> int:
    """Higher is better: exact ID > exact name > prefix > substring > ID-only."""
    q = query.casefold()
    if str(ident) == query:
        return 4
    if not name:
        return 0
    folded = name.casefold()
    if folded == q:
        return 3
    if folded.startswith(q):
        return 2
    if q in folded:
        return 1
    return 0


def merge_search_rows(
    item_candidates: list[tuple[str | None, int]],
    spell_candidates: list[tuple[str | None, int]],
    query: str,
    limit: int,
) -> list[tuple[str, int, str | None]]:
    """Return (kind, id, name) rows capped at *limit*.

    Ordering (owner decision D1, 2026-12-22, "items-first across tiers"):
    exact-ID matches of either kind first (typing an ID means you want that
    entity), then items by tier, then spells by tier — a query like
    "thunderfury" surfaces the item ahead of its identically-named proc spells.

    Both entity types get up to half the cap when both have matches, then the
    remaining slots are filled from the globally best candidates. A type with
    no matches does not crowd out the other.
    """
    best: dict[tuple[str, int], tuple[int, int, str, str | None]] = {}
    for kind, candidates in (("item", item_candidates), ("spell", spell_candidates)):
        for name, ident in candidates:
            row = (_score(name, int(ident), query), int(ident), kind, name)
            key = (row[2], row[1])
            if key not in best or row[0] > best[key][0]:
                best[key] = row

    def _rank(row: tuple[int, int, str, str | None]) -> tuple[int, int, int, int, int]:
        # Exact-ID first, then items before spells, then tier (with deprecated
        # names demoted inside their tier), then stable ID.
        return (
            0 if row[0] == 4 else 1,          # exact-ID matches outrank kind
            0 if row[2] == "item" else 1,     # items-first across tiers (D1)
            -row[0],                          # exact name > prefix > substring
            1 if (row[3] or "").casefold().startswith("deprecated") or " deprecated" in (row[3] or "").casefold() else 0,
            row[1],                           # stable ID within a tier
        )

    scored = sorted(best.values(), key=_rank)
    item_sorted = [row for row in scored if row[2] == "item"]
    spell_sorted = [row for row in scored if row[2] == "spell"]
    half = max(1, limit // 2)

    selected: list[tuple[int, int, str, str | None]] = []
    seen: set[tuple[str, int]] = set()
    for row in item_sorted[:half] + spell_sorted[:half]:
        key = (row[2], row[1])
        if key not in seen:
            selected.append(row)
            seen.add(key)
    for row in scored:
        if len(selected) >= limit:
            break
        key = (row[2], row[1])
        if key not in seen:
            selected.append(row)
            seen.add(key)

    selected.sort(key=_rank)
    return [(row[2], row[1], row[3]) for row in selected[:limit]]