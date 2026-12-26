"""Tests for scripts/doc_lint.py and references/doc-lint-manifest.json."""

from __future__ import annotations

import importlib.util
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

TOOLKIT = Path(__file__).resolve().parents[1]
REPO_ROOT = TOOLKIT.parent
SCRIPT_PATH = REPO_ROOT / "scripts" / "doc_lint.py"
MANIFEST_PATH = REPO_ROOT / "references" / "doc-lint-manifest.json"


def _load_doc_lint():
    spec = importlib.util.spec_from_file_location("doc_lint", SCRIPT_PATH)
    module = importlib.util.module_from_spec(spec)
    sys.modules["doc_lint"] = module
    spec.loader.exec_module(module)
    return module


doc_lint = _load_doc_lint()


class DocLintRulesTest(unittest.TestCase):
    def test_clean_document_and_hard_breaks(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "docs").mkdir()
            target = root / "other.md"
            target.write_text("# Other\n", encoding="utf-8")

            clean_text = (
                "# Title\n\n"
                "Line with intentional hard break  \n"
                "Second line.\n\n"
                "```python\n"
                "x = 1\n\n\n"
                "y = 2\n"
                "```\n\n"
                "Valid [up](../other.md#anchor) and [external](https://example.com).\n"
                "Inline `[not a link](missing.md)` is ignored.\n"
            )
            findings = doc_lint.check_markdown_text(
                clean_text,
                "docs/clean.md",
                doc_dir=root / "docs",
                repo_root=root,
            )
            self.assertEqual(findings, [])

    def test_missing_final_newline(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = doc_lint.check_markdown_text(
                "# Title\n\nBody without newline",
                "README.md",
                doc_dir=root,
                repo_root=root,
            )
            self.assertEqual(len(findings), 1)
            self.assertEqual(findings[0].path, "README.md")
            self.assertEqual(findings[0].line, 3)
            self.assertEqual(findings[0].rule, "missing-final-newline")

    def test_duplicate_blank_lines(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = doc_lint.check_markdown_text(
                "# Title\n\n\nNext paragraph.\n",
                "PLAN.md",
                doc_dir=root,
                repo_root=root,
            )
            self.assertEqual(len(findings), 1)
            self.assertEqual(findings[0].path, "PLAN.md")
            self.assertEqual(findings[0].line, 3)
            self.assertEqual(findings[0].rule, "duplicate-blank-lines")

    def test_unclosed_fenced_code_block(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = doc_lint.check_markdown_text(
                "# Title\n\n```bash\necho hi\n",
                "GUIDE.md",
                doc_dir=root,
                repo_root=root,
            )
            self.assertEqual(len(findings), 1)
            self.assertEqual(findings[0].path, "GUIDE.md")
            self.assertEqual(findings[0].line, 3)
            self.assertEqual(findings[0].rule, "unclosed-fenced-code-block")

    def test_relative_link_resolution_including_parent_dirs(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            sub = root / "a" / "b"
            sub.mkdir(parents=True)
            (root / "a" / "sibling.md").write_text("# Sibling\n", encoding="utf-8")

            text = (
                "Ok [up](../sibling.md#heading)\n"
                "Bad [missing](../../nope.md)\n"
                "Anchor [self](#section)\n"
            )
            findings = doc_lint.check_markdown_text(
                text,
                "a/b/doc.md",
                doc_dir=sub,
                repo_root=root,
            )
            self.assertEqual(len(findings), 1)
            self.assertEqual(findings[0].path, "a/b/doc.md")
            self.assertEqual(findings[0].line, 2)
            self.assertEqual(findings[0].rule, "broken-relative-link")


class DocLintManifestAndCliTest(unittest.TestCase):
    def test_cli_nonzero_exit_and_historical_exclusion(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "docs" / "evidence").mkdir(parents=True)
            (root / "toolkit" / "validation").mkdir(parents=True)

            # Live doc with a deliberate finding
            (root / "LIVE.md").write_text("# Live\n\nNo newline", encoding="utf-8")
            # Immutable evidence docs with deliberate findings that MUST be ignored
            (root / "docs" / "evidence" / "QA-UX-ROUND-99.md").write_text(
                "# Historical\n\n\n[broken](missing.md)", encoding="utf-8"
            )
            (root / "toolkit" / "validation" / "VALIDATION-RUN-99.md").write_text(
                "# Historical validation\n\n\nNo newline", encoding="utf-8"
            )

            manifest = {
                "version": 1,
                "states": ["living", "live-stale", "live-open", "historical"],
                "checked_states": ["living", "live-stale", "live-open"],
                "immutable_exclusions": ["docs/evidence/**"],
                "documents": {
                    "LIVE.md": "living",
                    "docs/evidence/QA-UX-ROUND-99.md": "historical",
                    "toolkit/validation/VALIDATION-RUN-99.md": "historical",
                },
            }
            manifest_file = root / "manifest.json"
            manifest_file.write_text(json.dumps(manifest), encoding="utf-8")

            proc = subprocess.run(
                [
                    sys.executable,
                    str(SCRIPT_PATH),
                    "--manifest",
                    str(manifest_file),
                    "--repo-root",
                    str(root),
                ],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(proc.returncode, 1)
            self.assertIn("LIVE.md:3: missing-final-newline:", proc.stdout)
            self.assertNotIn("QA-UX-ROUND-99.md", proc.stdout)
            self.assertNotIn("VALIDATION-RUN-99.md", proc.stdout)

            # Fix LIVE.md -> exit 0 even though historical files still have issues
            (root / "LIVE.md").write_text("# Live\n\nNow clean.\n", encoding="utf-8")
            proc_clean = subprocess.run(
                [
                    sys.executable,
                    str(SCRIPT_PATH),
                    "--manifest",
                    str(manifest_file),
                    "--repo-root",
                    str(root),
                ],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(proc_clean.returncode, 0, proc_clean.stdout + proc_clean.stderr)
            self.assertEqual(proc_clean.stdout, "")

    def test_rejects_checked_state_on_excluded_evidence_path(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            manifest_file = Path(tmp) / "bad-manifest.json"
            manifest_file.write_text(
                json.dumps(
                    {
                        "version": 1,
                        "immutable_exclusions": ["docs/evidence/**"],
                        "documents": {
                            "docs/evidence/QA-UX-ROUND-01.md": "living",
                        },
                    }
                ),
                encoding="utf-8",
            )
            with self.assertRaises(ValueError):
                doc_lint.load_manifest(manifest_file)

    def test_repo_manifest_excludes_historical_and_covers_tracked_non_evidence(self) -> None:
        checked, historical, exclusions = doc_lint.load_manifest(MANIFEST_PATH)
        self.assertIn("docs/evidence/**", exclusions)
        for path in checked:
            self.assertFalse(path.startswith("docs/evidence/"), path)
        for expected_hist in (
            "CLIENT-DISCOVERY-2.md",
            "toolkit/validation/VALIDATION-RUN-01.md",
            "toolkit/validation/scorecard-run01.md",
            "toolkit/validation/PHASE5-CLOSURE.md",
            "toolkit/validation/ASK-EVAL-RUN-01.md",
        ):
            self.assertIn(expected_hist, historical)
            self.assertNotIn(expected_hist, checked)

        tracked = subprocess.check_output(
            ["git", "-C", str(REPO_ROOT), "ls-files", "*.md"],
            text=True,
        ).splitlines()
        classified = set(checked) | set(historical)
        for rel in tracked:
            if rel.startswith("docs/evidence/"):
                self.assertNotIn(rel, checked)
            else:
                self.assertIn(rel, classified, f"Untracked in manifest: {rel}")

    def test_repo_live_docs_pass_doc_lint(self) -> None:
        proc = subprocess.run(
            [sys.executable, str(SCRIPT_PATH)],
            cwd=str(REPO_ROOT),
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)


if __name__ == "__main__":
    unittest.main()
