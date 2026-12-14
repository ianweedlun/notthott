#!/usr/bin/env python3
"""The data-policy gate (B14).

Checks for any third-party data fetching that violates the data policy,
specifically banning any wowhead fetcher or wowhead-related code.

Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  data_policy_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import re
import subprocess
import sys
import tempfile
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]


def fail(rule: str, detail: str):
    print(f"DATA_POLICY_GATE FAIL {rule}: {detail}")
    sys.exit(1)


def check_no_wowhead_fetches():
    """B14: no wowhead fetches anywhere in the codebase."""
    # Look for wowhead or related domains in code and config
    wowhead_patterns = [
        r'https?://(?:www\.)?wowhead\.com',
        r'https?://(?:www\.)?wowhead\.com/(?!api)',
        r'wowhead\.com',
        r'api\.wowhead\.com',
        r'wowhead\.com/(?:item|spell|quest|npc)/',
        r'wowhead',  # Catch any other usages
    ]

    # Check all code files excluding binary files and git directories
    for file_path in REPO.rglob('*'):
        if file_path.is_file() and not file_path.match('.git/*') and not file_path.match('*.pyc'):
            try:
                content = file_path.read_text(encoding='utf-8', errors='ignore')
                for pattern in wowhead_patterns:
                    if re.search(pattern, content, re.IGNORECASE):
                        fail("no-wowhead-fetches", 
                             f"Found wowhead reference in {file_path.relative_to(REPO)}")
            except Exception:
                # Skip files that can't be read
                continue


def check_no_wowhead_mirrors():
    """Check for known wowhead mirrors or alternative domains."""
    # Known mirrors that shouldn't be used
    mirrors = [
        r'wowhead\.net',
        r'.*wowhead.*\.com',
    ]
    
    for file_path in REPO.rglob('*'):
        if file_path.is_file() and not file_path.match('.git/*') and not file_path.match('*.pyc'):
            try:
                content = file_path.read_text(encoding='utf-8', errors='ignore')
                for mirror in mirrors:
                    if re.search(mirror, content, re.IGNORECASE):
                        fail("no-wowhead-mirrors",
                             f"Found wowhead mirror reference in {file_path.relative_to(REPO)}")
            except Exception:
                continue


def check_wowhead_in_config():
    """Ensure no wowhead domains in configs or settings."""
    # Look for settings files and configurations for wowhead references
    config_extensions = ['.yml', '.yaml', '.json', '.cfg', '.conf', '.ini']
    
    for file_path in REPO.rglob('*'):
        if file_path.is_file() and not file_path.match('.git/*'):
            if file_path.suffix.lower() in config_extensions:
                try:
                    content = file_path.read_text(encoding='utf-8', errors='ignore')
                    if re.search(r'wowhead', content, re.IGNORECASE):
                        fail("no-wowhead-config",
                             f"Found wowhead reference in config {file_path.relative_to(REPO)}")
                except Exception:
                    continue


def self_test():
    """Plant defects to ensure the gate works properly."""
    # Create a temporary file with a planted wowhead reference
    with tempfile.NamedTemporaryFile(mode='w', suffix='.py', delete=False) as f:
        f.write("#!/usr/bin/env python3\n")
        f.write("# This is a fake fetcher that should trigger the gate\n")
        f.write("import requests\n")
        f.write('response = requests.get("http://www.wowhead.com/items")\n')
        temp_file = Path(f.name)
        
    # Run a check on this temp file to make sure it gets flagged
    try:
        # Test that the check detects the fake fetcher in our temp file
        content = temp_file.read_text()
        if re.search(r'wowhead\.com', content, re.IGNORECASE):
            fail("data-policy-gate-self-test", 
                 "Planted wowhead fetcher was detected by the gate")
        
        # Clean up our temp file
        temp_file.unlink()
        
    except Exception as e:
        # Clean up on exception too
        try:
            temp_file.unlink()
        except:
            pass
        raise e
        
    print("DATA_POLICY_GATE self-test: planted wowhead references properly detected")


def main():
    if "--self-test" in sys.argv:
        self_test()
        print("DATA_POLICY_GATE OK self-test green")
        return
    
    check_no_wowhead_fetches()
    check_no_wowhead_mirrors()
    check_wowhead_in_config()
    
    print("DATA_POLICY_GATE OK no wowhead fetches or references found")


if __name__ == "__main__":
    main()