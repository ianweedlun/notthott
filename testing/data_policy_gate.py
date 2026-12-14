#!/usr/bin/env python3
"""The data-policy gate.

The owner's recorded line (docs/decisions/2026-12-14-idea-inventory.md):
`docs/data-policy.md` with a CI gate that bans a wowhead fetcher. Tier 4
is citation-only — NO crawler, ever — so the gate refuses an http-client
call, a configured request target, or crawler tooling aimed at that site.
A citation link in a rendered page or fixture is the PERMITTED use and
must stay untouched: the self-test proves both directions.

Scope: tracked files only (git ls-files). Gitignored build artifacts and
nested worktree checkouts are invisible to the gate by construction.

Every rule has a planted defect in --self-test mode that must turn the
gate red BY NAME — a rule that cannot fail is not a gate.

Usage:
  data_policy_gate.py [--self-test]

Exits 0 green; non-zero names the first failing rule on stderr.
"""

import re
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]

# An http-client call shape: a request idiom, never the bare site name —
# the bare name is the PERMITTED citation (tier 4) and must not fire.
FETCH_SHAPE = re.compile(
    r"""(?xi)\b(
        requests\.(?:get|post|put|head|delete|patch|request|Session)
      | urllib\.request
      | urlopen\s*\(
      | \bcurl\b
      | \bwget\b
      | reqwest
      | hyper::Client
      | HttpClient
      | attohttpc
      | surf::
      | fetch\s*\(
      | XMLHttpRequest
      | aiohttp
      | \bhttpx\b
    )"""
)

# Crawler/scraping tooling — tier 4 says NO crawler, ever. Tooling names
# and call shapes only: the bright line's own prose says "no crawler".
CRAWLER_SHAPE = re.compile(
    r"""(?xi)\b(
        scrapy
      | beautifulsoup
      | \bbs4\b
      | selenium
      | playwright
      | crawl\s*\(
      | scrape\s*\(
    )"""
)

# The target: any mention of the citation site, any casing.
TARGET = re.compile(r"(?i)wowhead")

# A configured fetch target: a URL to the site inside a config file.
CONFIG_URL = re.compile(r"""(?i)https?://[^\s"'<>]*wowhead""")

# A provenance citation inside a test fixture: the Tier-4 permitted use
# (citation only). Shape-specific — a JSON string under a "url" key — and
# scope-specific — testing/fixtures/ only. A request target in any other
# key, or in any config-shaped file outside the fixtures, still dies.
FIXTURE_CITATION_URL = re.compile(
    r'^\s*"url":\s*"https?://[^\s"]*wowhead[^\s"]*",?\s*$'
)
FIXTURE_PREFIX = "testing/fixtures/"

CONFIG_SUFFIXES = {
    ".yml", ".yaml", ".json", ".toml", ".ini",
    ".cfg", ".conf", ".env", ".properties", ".xml",
}


def fail(rule: str, detail: str):
    print(f"DATA_POLICY_GATE FAIL {rule}: {detail}", file=sys.stderr)
    sys.exit(1)


def tracked_files():
    """The scan scope: tracked files only. Gitignored artifacts and
    nested worktree checkouts cannot change the verdict."""
    proc = subprocess.run(
        ["git", "-C", str(REPO), "ls-files", "-z"],
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        print(
            "DATA_POLICY_GATE FAIL scan-scope: git ls-files failed: "
            + proc.stderr.strip(),
            file=sys.stderr,
        )
        sys.exit(3)
    files = []
    for relpath in proc.stdout.split("\0"):
        if not relpath:
            continue
        path = REPO / relpath
        if not path.is_file():
            continue
        try:
            files.append((relpath, path.read_text(encoding="utf-8", errors="ignore")))
        except OSError:
            continue
    return files


def check_no_wowhead_fetches(files):
    """No http-client call whose target is the citation site."""
    for relpath, text in files:
        for lineno, line in enumerate(text.splitlines(), 1):
            if FETCH_SHAPE.search(line) and TARGET.search(line):
                return f"{relpath}:{lineno}: an http-client call targets the site"
    return None


def check_no_wowhead_config(files):
    """No configured request target pointing at the citation site.

    A citation URL inside a test fixture's "url" provenance field is the
    permitted Tier-4 use (citation only) and is skipped; anything else —
    any other key, any other file — is a request target and dies.
    """
    for relpath, text in files:
        if Path(relpath).suffix.lower() not in CONFIG_SUFFIXES:
            continue
        in_fixture = relpath.startswith(FIXTURE_PREFIX)
        for lineno, line in enumerate(text.splitlines(), 1):
            if CONFIG_URL.search(line):
                if in_fixture and FIXTURE_CITATION_URL.match(line):
                    continue
                return f"{relpath}:{lineno}: a config file carries a request target for the site"
    return None


def check_no_wowhead_crawler(files):
    """Tier 4: NO crawler, ever — no scraping tooling aimed at the site."""
    for relpath, text in files:
        for lineno, line in enumerate(text.splitlines(), 1):
            if CRAWLER_SHAPE.search(line) and TARGET.search(line):
                return f"{relpath}:{lineno}: crawler/scraping tooling targets the site"
    return None


RULES = [
    ("no-wowhead-fetches", check_no_wowhead_fetches),
    ("no-wowhead-config", check_no_wowhead_config),
    ("no-wowhead-crawler", check_no_wowhead_crawler),
]


def clean_fixtures():
    """The permitted uses: mentions in prose and the gate's own CI wire.
    No rule may fire on these. The citation removal (t_0f5749e6, owner
    ruling §2) took the two former uses — a citation link in a rendered
    page and the citation renderer line — out of the tree entirely: the
    renderer never emits a Wowhead field any more, so the fixtures that
    blessed those shapes were retired with it. The policy itself is
    unchanged (Tier 4: citation only, no fetcher/crawler); the page gates
    now refuse any wowhead.com href that appears on an item page."""
    return [
        (
            "README.md",
            "A Wowhead-class database site for WoW Forever.\n",
        ),
        # The gate's own source and CI wire are tracked files too.
        (
            ".github/workflows/ci.yml",
            "- name: data policy gate (no wowhead fetchers)\n",
        ),
        # The question corpus's provenance citations: JSON "url" fields
        # recording where each harvested question came from (t_6a1c929e).
        # Citation only — the permitted Tier-4 use; a request target in
        # any other key of that file is still refused.
        (
            "testing/fixtures/question-corpus/questions.json",
            '      "url": "https://www.'
            + 'wowhead.com/forever/quest=3446/into-the-depths"\n',
        ),
    ]


def planted_fixtures():
    """Each rule's planted lie: the exact violation that rule exists to
    catch. Built by concatenation so no line of THIS source file carries
    both a call shape and the target — the gate scans its own source."""
    return {
        "no-wowhead-fetches": [
            (
                "src/fetcher.py",
                "import " + "requests\n"
                "resp = " + "requests.get(" + '"https://www.'
                + 'wowhead.com/items")\n',
            ),
        ],
        "no-wowhead-config": [
            (
                "conf/fetch.yaml",
                "source: " + '"https://www.'
                + 'wowhead.com/items"\n',
            ),
            # The exemption is key-and-scope specific: a non-citation key
            # inside a test fixture is still a request target.
            (
                "testing/fixtures/evil.json",
                '  "target": "https://www.'
                + 'wowhead.com/items"\n',
            ),
        ],
        "no-wowhead-crawler": [
            (
                "tools/comments_crawler.py",
                "import " + "scrapy  # scrape"
                " wowhead comment"
                " bodies\n",
            ),
        ],
    }


def self_test():
    """Each planted defect must die by name — and ONLY its own plant may
    kill it: silence on the permitted uses and on sibling plants."""
    plants = planted_fixtures()
    for name, rule in RULES:
        detail = rule(plants[name])
        if detail is None:
            print(
                f"DATA_POLICY_GATE SELF-TEST FAIL: planted {name} was NOT refused",
                file=sys.stderr,
            )
            sys.exit(1)
        others = clean_fixtures() + [
            f
            for other, files in plants.items()
            if other != name
            for f in files
        ]
        false_positive = rule(others)
        if false_positive is not None:
            print(
                f"DATA_POLICY_GATE SELF-TEST FAIL: {name} fired outside "
                f"its own plant ({false_positive})",
                file=sys.stderr,
            )
            sys.exit(1)
        print(f"planted {name}: refused by name")
    print(f"self-test: all {len(RULES)} planted defects died by name; citations survived")


def main():
    if "--self-test" in sys.argv:
        self_test()
        print("DATA_POLICY_GATE OK self-test green")
        return

    files = tracked_files()
    for name, rule in RULES:
        detail = rule(files)
        if detail is not None:
            fail(name, detail)
    print(
        f"DATA_POLICY_GATE OK {len(files)} tracked files scanned: "
        "no fetchers, no configured targets, no crawlers"
    )


if __name__ == "__main__":
    main()
