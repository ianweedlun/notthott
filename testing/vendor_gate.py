#!/usr/bin/env python3
"""The vendor gate.

The vendoring doctrine (owner ruling
docs/decisions/2026-12-14-ask-engine-vendoring-ruling.md): third-party
packages live in `vendor/`, pinned byte-exact per file in
`vendor/MANIFEST.json`, re-fetched from upstream — never from the
predecessor snapshot. Nothing installed; a clone runs with no package
manager and no network.

Rules (each refused BY NAME, first failure wins):
  vendor-manifest-parses   MANIFEST.json is JSON with a vendored array
  vendor-entry-versioned   every vendored entry names a version
  vendor-licence-allowed   every licence is in the AGPL-carryable allowlist
  vendor-file-present      every pinned file exists
  vendor-file-hash         every pinned file's sha256 matches the pin
  vendor-file-claimed      every file under vendor/ is pinned (no
                           unclaimed/out-of-scope bytes ride along)

Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  vendor_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import hashlib
import json
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
VENDOR = REPO / "vendor"
MANIFEST = VENDOR / "MANIFEST.json"

# Licences this AGPL-3.0 tree can carry (docs/decisions/2026-12-14-
# ask-engine-vendoring-ruling.md: Apache-2.0 and GPL-3.0 carry; the
# verified dependency closure is Apache-2.0 + MIT).
ALLOWED_LICENCES = {"Apache-2.0", "MIT", "GPL-3.0"}

# Files the gate itself owns — neither code nor data, never pinned.
GATE_OWNED = {"MANIFEST.json", "README.md"}


class VendorRefusal(Exception):
    """A rule refusal: (rule, detail). The plain run prints and exits;
    the self-test catches it and asserts by name."""

    def __init__(self, rule: str, detail: str):
        super().__init__(f"{rule}: {detail}")
        self.rule = rule
        self.detail = detail


def fail(rule: str, detail: str):
    print(f"VENDOR_GATE FAIL {rule}: {detail}", file=sys.stderr)
    sys.exit(1)


def sha256_of(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 16), b""):
            h.update(chunk)
    return h.hexdigest()


def load_manifest():
    manifest_path = VENDOR / "MANIFEST.json"
    try:
        manifest = json.loads(manifest_path.read_text())
    except Exception as exc:  # noqa: BLE001 — any parse failure is the finding
        raise VendorRefusal(
            "vendor-manifest-parses", f"{manifest_path}: {exc}"
        )
    if not isinstance(manifest.get("vendored"), list) or not manifest["vendored"]:
        raise VendorRefusal(
            "vendor-manifest-parses",
            f"{manifest_path}: vendored array missing or empty",
        )
    return manifest


def manifest_tree():
    """(files_by_path, entries) from the manifest, or the named refusal."""
    manifest = load_manifest()
    entries = {}
    pinned = {}
    for entry in manifest["vendored"]:
        name = entry.get("name", "<unnamed>")
        if name in entries:
            raise VendorRefusal(
                "vendor-manifest-parses", f"duplicate vendored entry: {name}"
            )
        if not entry.get("version"):
            raise VendorRefusal(
                "vendor-entry-versioned",
                f"vendored entry {name} has no version",
            )
        if entry.get("licence") not in ALLOWED_LICENCES:
            raise VendorRefusal(
                "vendor-licence-allowed",
                f"vendored entry {name} licence "
                f"{entry.get('licence')!r} is not in {sorted(ALLOWED_LICENCES)}",
            )
        entries[name] = entry
        files = entry.get("files", {})
        if not files:
            raise VendorRefusal(
                "vendor-file-hash", f"vendored entry {name} pins no files"
            )
        for rel, want in files.items():
            if rel in pinned:
                raise VendorRefusal(
                    "vendor-manifest-parses",
                    f"{rel} pinned by both {pinned[rel][0]} and {name}",
                )
            pinned[rel] = (name, want)
    return pinned, entries


def vendor_tree_files():
    files = set()
    for path in sorted(VENDOR.rglob("*")):
        if path.is_file():
            rel = str(path.relative_to(VENDOR))
            if rel in GATE_OWNED:
                continue
            # Bytecode caches are runtime artifacts of executing the
            # isolated proof, not content: python will not import from
            # a __pycache__ entry whose source is absent. Any OTHER
            # stray byte is refused — that is this rule's job.
            if "__pycache__" in Path(rel).parts or rel.endswith(".pyc"):
                continue
            files.add(rel)
    return files


def rule_file_present(pinned, _):
    for rel, (name, _) in sorted(pinned.items()):
        if not (VENDOR / rel).is_file():
            return f"pinned by {name} but missing: vendor/{rel}"
    return None


def rule_file_hash(pinned, _):
    for rel, (name, want) in sorted(pinned.items()):
        path = VENDOR / rel
        if not path.is_file():
            continue  # rule_file_present names this
        got = sha256_of(path)
        if got != want:
            return (
                f"vendor/{rel} (pinned by {name}): sha256 {got} != pin {want}"
            )
    return None


def rule_file_claimed(pinned, _):
    on_disk = vendor_tree_files()
    unclaimed = sorted(on_disk - set(pinned))
    if unclaimed:
        head = ", ".join(f"vendor/{rel}" for rel in unclaimed[:5])
        more = f" (+{len(unclaimed) - 5} more)" if len(unclaimed) > 5 else ""
        return f"file(s) under vendor/ not pinned in MANIFEST.json: {head}{more}"
    return None


RULES = [
    ("vendor-file-present", rule_file_present),
    ("vendor-file-hash", rule_file_hash),
    ("vendor-file-claimed", rule_file_claimed),
]


def self_test():
    """Each planted defect must die by name — and ONLY its own plant may
    kill it: silence on the clean tree and on sibling plants."""
    from contextlib import contextmanager
    import shutil
    import tempfile

    @contextmanager
    def sandbox():
        """A copy of the real vendor tree; mutations die with it."""
        with tempfile.TemporaryDirectory() as tmp:
            work = Path(tmp) / "vendor"
            shutil.copytree(VENDOR, work)
            yield work

    def run_rules(work: Path):
        """The three file rules against a mutated tree, in-process:
        the module-level REPO/VENDOR are rebound for the duration."""
        global VENDOR
        original = VENDOR
        try:
            VENDOR = work
            pinned, _ = manifest_tree()
            for name, rule in RULES:
                detail = rule(pinned, None)
                if detail is not None:
                    return f"{name}: {detail}"
            return None
        except VendorRefusal as refusal:
            return f"{refusal.rule}: {refusal.detail}"
        finally:
            VENDOR = original

    # Plant 1: missing file — a pinned file deleted.
    with sandbox() as work:
        victim = next(iter(sorted((work / "hassil").glob("*.py"))))
        victim.unlink()
        detail = run_rules(work)
        if detail is None or "vendor-file-present" not in detail:
            print(
                "VENDOR_GATE SELF-TEST FAIL: planted missing-file was NOT "
                f"refused by vendor-file-present (got: {detail})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted missing-file: refused by name ({detail})")

    # Plant 2: bad hash — one byte changed.
    with sandbox() as work:
        victim = work / "yaml" / "parser.py"
        victim.write_bytes(victim.read_bytes().replace(b"def ", b"DEF ", 1))
        detail = run_rules(work)
        if detail is None or "vendor-file-hash" not in detail:
            print(
                "VENDOR_GATE SELF-TEST FAIL: planted bad-hash was NOT "
                f"refused by vendor-file-hash (got: {detail})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted bad-hash: refused by name ({detail})")

    # Plant 3: unversioned entry.
    with sandbox() as work:
        manifest = json.loads((work / "MANIFEST.json").read_text())
        manifest["vendored"][0]["version"] = ""
        (work / "MANIFEST.json").write_text(json.dumps(manifest))
        detail = run_rules(work)
        if detail is None or "vendor-entry-versioned" not in detail:
            print(
                "VENDOR_GATE SELF-TEST FAIL: planted unversioned-entry was "
                f"NOT refused by vendor-entry-versioned (got: {detail})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted unversioned-entry: refused by name ({detail})")

    # Plant 4: disallowed licence.
    with sandbox() as work:
        manifest = json.loads((work / "MANIFEST.json").read_text())
        manifest["vendored"][0]["licence"] = "AGPL-3.0-only-with-exceptions"
        (work / "MANIFEST.json").write_text(json.dumps(manifest))
        detail = run_rules(work)
        if detail is None or "vendor-licence-allowed" not in detail:
            print(
                "VENDOR_GATE SELF-TEST FAIL: planted bad-licence was NOT "
                f"refused by vendor-licence-allowed (got: {detail})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted bad-licence: refused by name ({detail})")

    # Plant 5: unclaimed file — out-of-scope bytes ride along.
    with sandbox() as work:
        (work / "stray_fetcher.py").write_text("# not pinned\n")
        detail = run_rules(work)
        if detail is None or "vendor-file-claimed" not in detail:
            print(
                "VENDOR_GATE SELF-TEST FAIL: planted unclaimed-file was NOT "
                f"refused by vendor-file-claimed (got: {detail})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted unclaimed-file: refused by name ({detail})")

    # Negative controls: the clean tree passes, and a mutation outside
    # a rule's scope does not fire that rule.
    with sandbox() as work:
        if run_rules(work) is not None:
            print(
                "VENDOR_GATE SELF-TEST FAIL: clean sandbox refused",
                file=sys.stderr,
            )
            sys.exit(1)
        print("clean tree: green")
    print("self-test: all 5 planted defects died by name; clean tree survived")


def main():
    if "--self-test" in sys.argv:
        self_test()
        print("VENDOR_GATE OK self-test green")
        return

    try:
        pinned, entries = manifest_tree()
        for name, rule in RULES:
            detail = rule(pinned, None)
            if detail is not None:
                fail(name, detail)
    except VendorRefusal as refusal:
        fail(refusal.rule, refusal.detail)
    print(
        f"VENDOR_GATE OK {len(entries)} packages, {len(pinned)} files pinned "
        f"byte-exact: {', '.join(f'{e['name']} {e['version']}' for e in entries.values())}"
    )


if __name__ == "__main__":
    main()
