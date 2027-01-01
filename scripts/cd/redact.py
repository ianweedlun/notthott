"""Secret/DSN redaction helpers for public GitHub Actions logs and receipts.

Usage:
    from redact import redact, register_secret

    register_secret(svc_dsn)          # also masked verbatim anywhere it appears
    safe = redact(untrusted_output)   # URLs, --dsn values, password= and known DSNs masked

`redact` is pure and idempotent. It masks:
- postgres:// and postgresql:// URLs -> [REDACTED_DSN]
- `--dsn <value>` / `--dsn=<value>` values -> --dsn [REDACTED_DSN]
- keyword conninfo `password=...` (bare or quoted) -> password=[REDACTED]
- any strings registered via `register_secret` (e.g. RO and SVC DSNs read from disk/proc)
"""
from __future__ import annotations

import re

RO_DSN_PATH = "/home/ian/notthott-serve/agent-ro-dsn"

_REDS_PLACEHOLDER = "[REDACTED_DSN]"
_SECRETS: set[str] = set()
_URL_RE = re.compile(r"postgres(?:ql)?://[^\s'\"]+", re.IGNORECASE)
_DSN_FLAG_RE = re.compile(r"(--dsn)(?:=|\s+)(?:'[^']*'|\"[^\"]*\"|\S+)")
_PASSWORD_RE = re.compile(r"(password=)(?:'[^']*'|\"[^\"]*\"|\S+)", re.IGNORECASE)


def register_secret(value: str | None) -> None:
    """Register a literal secret string (such as a DSN read from file/proc) to mask."""
    if value and isinstance(value, str) and len(value.strip()) >= 8:
        _SECRETS.add(value.strip())


def clear_registered_secrets() -> None:
    """Test helper to reset the in-memory secret registry."""
    _SECRETS.clear()


def redact(text: object, extra_secrets: tuple[str, ...] | list[str] = ()) -> str:
    """Return a copy of text with DSNs, passwords, and registered secrets masked."""
    if text is None:
        return ""
    s = text if isinstance(text, str) else str(text)
    secrets = sorted({v.strip() for v in list(_SECRETS) + list(extra_secrets) if v and len(v.strip()) >= 8}, key=len, reverse=True)
    for secret in secrets:
        s = s.replace(secret, _REDS_PLACEHOLDER)
    s = _DSN_FLAG_RE.sub(r"\1 " + _REDS_PLACEHOLDER, s)
    s = _URL_RE.sub(_REDS_PLACEHOLDER, s)
    s = _PASSWORD_RE.sub("password=" + _REDS_PLACEHOLDER, s)
    return s
