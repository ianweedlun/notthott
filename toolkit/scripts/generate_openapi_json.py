#!/usr/bin/env python3
"""Generate ``notthott/data/openapi.json`` from ``toolkit/openapi.yaml``.

Dev-only helper (needs PyYAML from the test extras); the runtime server is
stdlib-only and serves the checked-in generated JSON at
``/api/v1/openapi.json``. Re-run after every ``openapi.yaml`` change; the
contract tests fail if the generated file drifts from the YAML.
"""

from __future__ import annotations

import json
from pathlib import Path

TOOLKIT = Path(__file__).resolve().parents[1]
SOURCE = TOOLKIT / "openapi.yaml"
DEST = TOOLKIT / "notthott" / "data" / "openapi.json"


def main() -> int:
    try:
        import yaml
    except ImportError as exc:  # pragma: no cover - dev helper guard
        raise SystemExit(
            "PyYAML required: pip install -e './toolkit[test]'"
        ) from exc
    spec = yaml.safe_load(SOURCE.read_text(encoding="utf-8"))
    DEST.write_text(
        json.dumps(spec, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    print(f"wrote {DEST} ({len(spec['paths'])} paths)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
