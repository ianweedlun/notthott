#!/usr/bin/env python3
"""The client-build watcher: the oracle never silently rots.

Owner decision (t_1c332ad4, 2026-12-14): the wow-client data is the oracle —
the highest tier in the precedence ladder. The oracle is pinned at build
`1.60.1.71427` — the live `wowf` product's build at the t_ddf52eff re-pin
(it started at the KB's `1.60.1.71346` and was re-pinned on a measured
diff; the product ships the Forever client from the version service at
`https://us.version.battle.net/v2/products/wowf/versions` and moves without
asking). A build bump does not invalidate the pin (a newer build is a re-pin
decision, never a silent upgrade), but it must be *seen*: this gate diffs the
live version-service response against a committed recording
(`testing/fixtures/client-build/versions-wowf-<build>.txt`) and flags any
movement, so the day the product moves, CI is red by name and the re-pin is a
card, not a surprise.

Three modes:

--check --fixture F [--manifest M]   offline: the recording parses, all its
                                     regions agree on one build, its sha256
                                     matches the manifest's pin, and — the
                                     t_d2c8a3db wiring — the committed forge
                                     census (data/importer/client-oracle/
                                     census-<build>.json) exists, parses,
                                     and names the same build as the
                                     recording. The census is the oracle's
                                     tier-1 measurement; a pin whose census
                                     is missing or disagrees is a refusal,
                                     not a pass.
  --watch --fixture F                  live: re-fetch the version service
                                       (3 retries) and compare the build rows
                                       against the recording. Equal: green.
                                       A newer build in the same family:
                                       `build-bump`, exit 10, named. The
                                       family gone from the live response:
                                       `family-gone`, exit 10, named. The
                                       service unreachable after the retries:
                                       exit 3, loud — an unverifiable oracle
                                       is a finding, not a shrug.
  --self-test                          plants each lie offline (a doctored
                                       live bump, a doctored family-gone, a
                                       tampered recording) and requires each
                                       to die by name.

Exit codes: 0 green; 1 a check/self-test rule failed by name; 10 the live
build moved (the flag this gate exists for); 3 the inputs could not be read
or verified.
"""
import argparse
import hashlib
import json
import sys
import time
import urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
DEFAULT_FIXTURE = (Path("testing") / "fixtures" / "client-build"
                   / "versions-wowf-71427.txt")
DEFAULT_MANIFEST = Path("data/importer/client-oracle/manifest.json")
# The t_d2c8a3db wiring: the committed forge census is the oracle's tier-1
# measurement; --check proves it exists and agrees with the pinned build.
CENSUS_DIR = Path("data/importer/client-oracle")
VERSIONS_URL = "https://us.version.battle.net/v2/products/wowf/versions"
# The oracle's pin: the live product's build at the t_ddf52eff re-pin
# (2026-12-14). A live build above this is a re-pin decision (flagged, not
# failed); a recording at this build is the re-pinned, triage-free state.
PIN_BUILD = 71427
PIN_FAMILY = "1.60.1."
RETRIES = 3


class WatchError(Exception):
    """A named failure: the message is the rule that died."""


def parse_versions(text: str) -> dict:
    """Parse a versions response into {seqn, builds: {region: row}}.

    A recording that is not a wowf versions file is a named error, never a
    silent pass.
    """
    lines = text.strip().splitlines()
    if not lines or "!STRING:0|" not in lines[0] or "VersionsName" not in lines[0]:
        raise WatchError("recording-format: not a versions response (header)")
    seqn = None
    builds = {}
    for line in lines[1:]:
        if line.startswith("## seqn = "):
            seqn = int(line.rsplit("=", 1)[1])
            continue
        parts = line.split("|")
        if len(parts) < 6:
            raise WatchError("recording-format: short row " + line[:40])
        region, _build_config, _cdn_config, _keyring, build_id, name = parts[:6]
        if region in builds:
            raise WatchError("recording-format: duplicate region " + region)
        builds[region] = {"build_id": int(build_id), "versions_name": name}
    if seqn is None:
        raise WatchError("recording-format: no seqn line")
    if not builds:
        raise WatchError("recording-empty: no region rows")
    ids = {b["build_id"] for b in builds.values()}
    if len(ids) != 1:
        raise WatchError("recording-format: regions disagree on the build "
                         + str(sorted(ids)))
    return {"seqn": seqn, "build_id": ids.pop(),
            "versions_name": next(iter(builds.values()))["versions_name"],
            "rows": builds}


def fetch_versions(retries: int = RETRIES) -> str:
    """Fetch the live response; the last failure after the retries is raised."""
    last = None
    for attempt in range(retries):
        try:
            req = urllib.request.Request(
                VERSIONS_URL, headers={"User-Agent": "notthott-oracle-watch/1.0"})
            with urllib.request.urlopen(req, timeout=30) as resp:
                return resp.read().decode("utf-8")
        except Exception as exc:  # noqa: BLE001 — the kind is named below
            last = exc
            if attempt + 1 < retries:
                time.sleep(2)
    raise WatchError(f"service-unreachable after {retries} attempts: {last}")


def compare(recorded: dict, live: dict) -> tuple:
    """Verdict + detail for a recording/live pair. Pure; the self-test feeds it."""
    if live["build_id"] == recorded["build_id"]:
        return "no-bump", (f"the live product is still at the recorded build "
                           f"{recorded['versions_name']}")
    family = [r["versions_name"] for r in live["rows"].values()]
    if not all(name.startswith(PIN_FAMILY) for name in family):
        return "family-gone", (f"the live product no longer ships the "
                               f"{PIN_FAMILY}x family: {sorted(set(family))}")
    direction = ("ahead" if live["build_id"] > recorded["build_id"]
                 else "behind")
    return "build-bump", (f"the live product moved from "
                          f"{recorded['versions_name']} to "
                          f"{live['versions_name']} (the recording is "
                          f"{direction}); the oracle pin {PIN_FAMILY}{PIN_BUILD} "
                          f"is {live['build_id'] - PIN_BUILD} build(s) behind "
                          f"the live product — a re-pin is a decision")


def check_census(census: Path | None, recorded: dict) -> int:
    """The committed forge census agrees with the recording (t_d2c8a3db):
    it exists, parses, names the recording's build, and holds tables."""
    path = (census if census is not None
            else REPO / CENSUS_DIR / f"census-{recorded['versions_name']}.json")
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except OSError as exc:
        print(f"CLIENT_BUILD_WATCH FAIL census-pin: cannot read the committed "
              f"census {path}: {exc} — a pin whose census is missing is a "
              "re-pin gap, never a silent pass")
        return 1
    except ValueError as exc:
        print(f"CLIENT_BUILD_WATCH FAIL census-pin: the committed census "
              f"{path} does not parse: {exc}")
        return 1
    build = data.get("build")
    count = data.get("table_count")
    if build != recorded["versions_name"]:
        print(f"CLIENT_BUILD_WATCH FAIL census-pin: the census names build "
              f"{build!r}, the recording pins "
              f"{recorded['versions_name']!r} ({path}) — a census that "
              "disagrees with its pin is red by name")
        return 1
    if not isinstance(count, int) or count <= 0:
        print(f"CLIENT_BUILD_WATCH FAIL census-pin: the census's table_count "
              f"{count!r} is not a positive count ({path})")
        return 1
    print(f"CLIENT_BUILD_WATCH census OK: {path.name} holds {count} tables "
          f"at {build}, the recording's build")
    return 0


def check_fixture(fixture: Path, manifest: Path | None,
                  census: Path | None = None) -> int:
    """Offline: the recording is parseable, self-consistent, pinned."""
    try:
        text = fixture.read_text(encoding="utf-8")
    except OSError as exc:
        print(f"CLIENT_BUILD_WATCH FAIL inputs: cannot read the recording: {exc}")
        return 3
    try:
        parsed = parse_versions(text)
    except WatchError as exc:
        print(f"CLIENT_BUILD_WATCH FAIL {exc}")
        return 1
    if manifest is not None:
        try:
            pin = json.loads(manifest.read_text(encoding="utf-8"))["watcher"]
            recorded_sha = hashlib.sha256(text.encode("utf-8")).hexdigest()
            if recorded_sha != pin["fixture_sha256"]:
                print("CLIENT_BUILD_WATCH FAIL fixture-pin: the recording's "
                      f"sha256 {recorded_sha[:12]}... does not match the "
                      f"manifest pin {pin['fixture_sha256'][:12]}... "
                      "(a recording is re-recorded with a triage note, "
                      "never hand-edited)")
                return 1
        except (OSError, KeyError, ValueError) as exc:
            print(f"CLIENT_BUILD_WATCH FAIL inputs: cannot read the manifest "
                  f"pin: {exc}")
            return 3
    rc = check_census(census, parsed)
    if rc:
        return rc
    lag = parsed["build_id"] - PIN_BUILD
    state = ("at the pin" if lag == 0 else
             f"{lag} build(s) above the pin — triaged, see the manifest")
    print(f"CLIENT_BUILD_WATCH check OK: recording={parsed['versions_name']} "
          f"seqn={parsed['seqn']} oracle_pin={PIN_FAMILY}{PIN_BUILD} "
          f"(recording is {state})")
    return 0


def watch(fixture: Path) -> int:
    """Live: flag any movement past the recording."""
    try:
        recorded = parse_versions(fixture.read_text(encoding="utf-8"))
    except (OSError, WatchError) as exc:
        print(f"CLIENT_BUILD_WATCH FAIL inputs: {exc}")
        return 3
    try:
        live = parse_versions(fetch_versions())
    except WatchError as exc:
        print(f"CLIENT_BUILD_WATCH FAIL {exc}")
        return 3
    verdict, detail = compare(recorded, live)
    print(f"CLIENT_BUILD_WATCH {verdict}: {detail}")
    if verdict == "no-bump":
        return 0
    return 10


def self_test() -> int:
    """Each planted lie dies by name, offline."""
    fixture = REPO / DEFAULT_FIXTURE
    recorded = parse_versions(fixture.read_text(encoding="utf-8"))

    # 1. no-bump: the recording against itself is green.
    verdict, _ = compare(recorded, dict(recorded))
    if verdict != "no-bump":
        print(f"SELF-TEST FAIL: the recording against itself is {verdict}")
        return 1

    # 2. build-bump: a doctored live response one build ahead must die by name.
    bumped = dict(recorded)
    bumped["rows"] = {r: {**row, "build_id": row["build_id"] + 1,
                          "versions_name": f"{PIN_FAMILY}{row['build_id'] + 1}"}
                      for r, row in recorded["rows"].items()}
    bumped["build_id"] = recorded["build_id"] + 1
    bumped["versions_name"] = f"{PIN_FAMILY}{bumped['build_id']}"
    verdict, detail = compare(recorded, bumped)
    if verdict != "build-bump" or "moved from" not in detail:
        print(f"SELF-TEST FAIL: a doctored bump answered {verdict}")
        return 1

    # 3. family-gone: a doctored live response on another family must die.
    gone = dict(recorded)
    gone["rows"] = {r: {**row, "build_id": 71317,
                        "versions_name": "5.5.4.71317"}
                    for r, row in recorded["rows"].items()}
    gone["build_id"] = 71317
    gone["versions_name"] = "5.5.4.71317"
    verdict, detail = compare(recorded, gone)
    if verdict != "family-gone" or PIN_FAMILY not in detail:
        print(f"SELF-TEST FAIL: a doctored family-gone answered {verdict}")
        return 1

    # 4. recording-format: a tampered recording must be named by --check.
    import tempfile
    with tempfile.TemporaryDirectory() as td:
        bad = Path(td) / "bad.txt"
        bad.write_text("not a versions file\n", encoding="utf-8")
        rc = check_fixture(bad, None)
        if rc != 1:
            print(f"SELF-TEST FAIL: a tampered recording answered rc={rc}")
            return 1

    # 5. census-pin (t_d2c8a3db): a missing committed census must die by name.
    with tempfile.TemporaryDirectory() as td:
        rc = check_fixture(fixture, None, census=Path(td) / "absent.json")
        if rc != 1:
            print(f"SELF-TEST FAIL: a missing census answered rc={rc}")
            return 1
        # 5b. a census that disagrees with the pin must die by name.
        lier = Path(td) / "lier.json"
        lier.write_text(json.dumps({"build": "1.60.1.99999",
                                    "table_count": 1}), encoding="utf-8")
        rc = check_fixture(fixture, None, census=lier)
        if rc != 1:
            print(f"SELF-TEST FAIL: a disagreeing census answered rc={rc}")
            return 1

    print("SELF-TEST OK: no-bump green; build-bump, family-gone, "
          "recording-format and census-pin each die by name")
    return 0


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    g = ap.add_mutually_exclusive_group(required=True)
    g.add_argument("--check", action="store_true")
    g.add_argument("--watch", action="store_true")
    g.add_argument("--self-test", action="store_true")
    ap.add_argument("--fixture", type=Path, default=REPO / DEFAULT_FIXTURE)
    ap.add_argument("--manifest", type=Path, default=None)
    args = ap.parse_args(argv)
    if args.self_test:
        return self_test()
    if args.check:
        return check_fixture(args.fixture,
                             args.manifest or (REPO / DEFAULT_MANIFEST))
    return watch(args.fixture)


if __name__ == "__main__":
    sys.exit(main())
