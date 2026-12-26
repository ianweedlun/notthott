#!/usr/bin/env python3
"""Deterministic, stdlib-only Markdown hygiene checker for classified live docs.

Checks ONLY the four agreed hygiene rules on explicitly classified living,
live-stale, or live-open Markdown documents:
  - missing-final-newline
  - duplicate-blank-lines
  - unclosed-fenced-code-block
  - broken-relative-link

Never auto-fixes files, never discovers arbitrary .md files, and always
excludes immutable historical evidence (docs/evidence/** and historical entries).
"""

from __future__ import annotations

import argparse
import fnmatch
import json
import re
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable

REPO_ROOT = Path(__file__).resolve().parents[1]
DEFAULT_MANIFEST = REPO_ROOT / "references" / "doc-lint-manifest.json"

VALID_STATES = frozenset({"living", "live-stale", "live-open", "historical"})
DEFAULT_CHECKED_STATES = frozenset({"living", "live-stale", "live-open"})

_FENCE_RE = re.compile(r"^\s{0,3}(`{3,}|~{3,})(.*)$")
_INLINE_CODE_RE = re.compile(r"`[^`]*`")
_LINK_RE = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")
_EXTERNAL_SCHEME_RE = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")


@dataclass(frozen=True)
class Finding:
    path: str
    line: int
    rule: str
    message: str

    def format(self) -> str:
        return f"{self.path}:{self.line}: {self.rule}: {self.message}"


def _is_excluded(rel_path: str, exclusions: Iterable[str]) -> bool:
    norm = rel_path.replace("\\", "/")
    for pattern in exclusions:
        if pattern.endswith("/**"):
            prefix = pattern[:-3].rstrip("/") + "/"
            if norm.startswith(prefix):
                return True
        if fnmatch.fnmatch(norm, pattern):
            return True
    return False


def load_manifest(manifest_path: Path) -> tuple[list[str], list[str], list[str]]:
    """Return (checked_paths, historical_paths, immutable_exclusions)."""
    data = json.loads(manifest_path.read_text(encoding="utf-8"))
    exclusions = list(data.get("immutable_exclusions", ["docs/evidence/**"]))
    checked_states = set(data.get("checked_states", sorted(DEFAULT_CHECKED_STATES)))
    documents = data.get("documents", {})
    if not isinstance(documents, dict) or not documents:
        raise ValueError(f"Manifest {manifest_path} has no 'documents' mapping")

    checked: list[str] = []
    historical: list[str] = []

    for rel_path in sorted(documents):
        state = documents[rel_path]
        if state not in VALID_STATES:
            raise ValueError(f"Invalid state {state!r} for {rel_path!r}")
        if _is_excluded(rel_path, exclusions):
            if state in checked_states:
                raise ValueError(
                    f"Immutable excluded path {rel_path!r} cannot have checked state {state!r}"
                )
            historical.append(rel_path)
            continue
        if state == "historical":
            historical.append(rel_path)
        elif state in checked_states:
            checked.append(rel_path)

    return checked, historical, exclusions


def _extract_link_target(raw_target: str) -> str:
    target = raw_target.strip()
    if not target:
        return ""
    if target.startswith("<"):
        end = target.find(">")
        if end != -1:
            return target[1:end].strip()
    # Strip optional title: path "title" or path 'title'
    return target.split()[0]


def check_markdown_text(
    text: str,
    rel_path: str,
    *,
    doc_dir: Path,
    repo_root: Path = REPO_ROOT,
) -> list[Finding]:
    """Check a single Markdown document's text and return sorted findings."""
    findings: list[Finding] = []
    lines = text.splitlines()

    # Rule 1: missing-final-newline (for non-empty files)
    if text and not text.endswith("\n"):
        findings.append(
            Finding(
                path=rel_path,
                line=max(1, len(lines)),
                rule="missing-final-newline",
                message="file does not end with a newline",
            )
        )

    in_fence = False
    fence_char = ""
    fence_len = 0
    fence_start_line = 0
    prev_blank = False

    for line_no, line in enumerate(lines, start=1):
        fence_match = _FENCE_RE.match(line)
        if fence_match:
            marker = fence_match.group(1)
            rest = fence_match.group(2)
            if not in_fence:
                # Backtick info strings cannot contain backticks per CommonMark.
                if not (marker[0] == "`" and "`" in rest):
                    in_fence = True
                    fence_char = marker[0]
                    fence_len = len(marker)
                    fence_start_line = line_no
                    prev_blank = False
                    continue
            elif (
                marker[0] == fence_char
                and len(marker) >= fence_len
                and rest.strip() == ""
            ):
                in_fence = False
                fence_char = ""
                fence_len = 0
                fence_start_line = 0
                prev_blank = False
                continue

        if in_fence:
            continue

        # Rule 2: duplicate-blank-lines (outside fenced code blocks)
        is_blank = line == ""
        if is_blank and prev_blank:
            findings.append(
                Finding(
                    path=rel_path,
                    line=line_no,
                    rule="duplicate-blank-lines",
                    message="consecutive blank lines",
                )
            )
        prev_blank = is_blank

        # Rule 4: broken-relative-link (outside fenced code blocks & inline code)
        scrubbed = _INLINE_CODE_RE.sub("", line)
        for match in _LINK_RE.finditer(scrubbed):
            target = _extract_link_target(match.group(1))
            if not target or target.startswith("#"):
                continue
            if _EXTERNAL_SCHEME_RE.match(target):
                continue
            path_part = target.split("#", 1)[0].split("?", 1)[0]
            if not path_part:
                continue
            if path_part.startswith("/"):
                resolved = (repo_root / path_part.lstrip("/")).resolve()
            else:
                resolved = (doc_dir / path_part).resolve()
            if not resolved.exists():
                findings.append(
                    Finding(
                        path=rel_path,
                        line=line_no,
                        rule="broken-relative-link",
                        message=f"target does not exist: {target}",
                    )
                )

    # Rule 3: unclosed-fenced-code-block
    if in_fence:
        findings.append(
            Finding(
                path=rel_path,
                line=fence_start_line,
                rule="unclosed-fenced-code-block",
                message="fenced code block opened here is never closed",
            )
        )

    findings.sort(key=lambda f: (f.path, f.line, f.rule, f.message))
    return findings


def check_manifest(
    manifest_path: Path = DEFAULT_MANIFEST,
    repo_root: Path = REPO_ROOT,
) -> list[Finding]:
    checked_paths, _historical, _exclusions = load_manifest(manifest_path)
    all_findings: list[Finding] = []
    for rel_path in checked_paths:
        full_path = repo_root / rel_path
        if not full_path.exists():
            all_findings.append(
                Finding(
                    path=rel_path,
                    line=1,
                    rule="missing-manifest-file",
                    message="classified live document does not exist",
                )
            )
            continue
        text = full_path.read_text(encoding="utf-8")
        all_findings.extend(
            check_markdown_text(
                text,
                rel_path,
                doc_dir=full_path.parent,
                repo_root=repo_root,
            )
        )
    all_findings.sort(key=lambda f: (f.path, f.line, f.rule, f.message))
    return all_findings


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Check classified living/open Markdown docs for mechanical hygiene."
    )
    parser.add_argument(
        "--manifest",
        type=Path,
        default=DEFAULT_MANIFEST,
        help="Path to the explicit doc-lint classification manifest JSON.",
    )
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=REPO_ROOT,
        help="Repository root for resolving manifest and relative link paths.",
    )
    parser.add_argument(
        "--list-checked",
        action="store_true",
        help="Print the classified live/open paths that will be checked and exit.",
    )
    args = parser.parse_args(argv)

    try:
        checked_paths, _historical, _exclusions = load_manifest(args.manifest)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        print(f"doc_lint: manifest error: {exc}", file=sys.stderr)
        return 2

    if args.list_checked:
        for p in checked_paths:
            print(p)
        return 0

    findings = check_manifest(args.manifest, repo_root=args.repo_root)
    for finding in findings:
        print(finding.format())

    return 1 if findings else 0


if __name__ == "__main__":
    raise SystemExit(main())
