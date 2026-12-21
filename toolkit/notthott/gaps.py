"""Gap registry loading."""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

DATA = Path(__file__).parent / "data" / "gaps.json"


def load_gaps() -> list[dict[str, Any]]:
    return json.loads(DATA.read_text(encoding="utf-8"))["gaps"]


def by_status(status: str) -> list[dict[str, Any]]:
    return [g for g in load_gaps() if g["status"] == status]


def ids() -> list[str]:
    return [g["id"] for g in load_gaps()]