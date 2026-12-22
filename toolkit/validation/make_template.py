"""Emit a 60-entity expected-CSV template with blank expected values.

Fill every row from an official source before running the harness. Do not run
the template as-is: blank values are placeholders, not expected data.
"""

from __future__ import annotations

import argparse
import csv
from pathlib import Path

COLUMNS = ["kind", "id", "field", "expected", "source", "url", "retrieved_at"]


def build_rows(entities: int) -> list[dict[str, str]]:
    if entities < 2:
        raise ValueError("entities must be at least 2")
    per_kind = max(1, entities // 2)
    rows: list[dict[str, str]] = []
    for index in range(entities):
        kind = "item" if index < per_kind else "spell"
        ident = (index % per_kind) + 1
        rows.append(
            {
                "kind": kind,
                "id": str(ident),
                "field": "name",
                "expected": "",
                "source": "",
                "url": "",
                "retrieved_at": "",
            }
        )
    return rows


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Write a blank 50-100 entity expected CSV template")
    parser.add_argument("--entities", type=int, default=60)
    parser.add_argument("--out", default="expected.template.csv")
    args = parser.parse_args(argv)

    rows = build_rows(args.entities)
    path = Path(args.out)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=COLUMNS)
        writer.writeheader()
        writer.writerows(rows)
    print(f"wrote {len(rows)} placeholder rows to {path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
