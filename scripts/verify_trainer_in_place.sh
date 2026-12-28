#!/usr/bin/env bash
# Verify profession-trainer Ask routing against a loopback preview and read-only SQL.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19500}"
DSN="${DSN:-dbname=oracle_v3_mega_2dbf92d8 user=notthott host=/var/run/postgresql}"
export PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=15000'

refuse() {
  printf 'FAIL %s\nSUMMARY pass_count=0 fail_count=1\n' "$1"
  exit 1
}
[[ "$PORT" =~ ^[1-9][0-9]{3,4}$ ]] && (( PORT >= 1024 && PORT <= 65535 && PORT != 8123 )) || refuse 'invalid or production port'
[[ "$DSN" != postgres://* && "$DSN" != postgresql://* ]] || refuse 'DSN must use keyword/value syntax'
listeners="$(ss -H -tln "sport = :$PORT")" || refuse 'could not inspect listening ports'
[[ -z "$listeners" ]] || refuse 'preview port already in use'
work="$(mktemp -d "${TMPDIR:-$HOME}/verify-trainer-in-place.XXXXXX")" || refuse 'mktemp failed'
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

DSN_RO="$DSN options='$PGOPTIONS'"
read_only=$(psql -XAt -v ON_ERROR_STOP=1 "$DSN_RO" -c 'SHOW transaction_read_only' 2>"$work/sql.log") || refuse 'could not check SQL session'
[[ "$read_only" == on ]] || refuse 'SQL session is not read-only'
psql -XAt -v ON_ERROR_STOP=1 "$DSN_RO" >"$work/oracle.json" 2>"$work/sql.log" <<'SQL' || refuse 'read-only SQL oracle failed'
WITH pairs(skill, place, zone_id) AS (VALUES
  ('Mining', 'Stormwind', 1519), ('Fishing', 'Stormwind', 1519), ('Herbalism', 'Stormwind', 1519),
  ('Mining', 'Ironforge', 1537), ('Fishing', 'Ironforge', 1537), ('Herbalism', 'Ironforge', 1537),
  ('Mining', 'Orgrimmar', 1637), ('Fishing', 'Orgrimmar', 1637), ('Herbalism', 'Orgrimmar', 1637),
  ('Mining', 'Elwynn Forest', 12), ('Fishing', 'Elwynn Forest', 12), ('Herbalism', 'Elwynn Forest', 12)
), labels AS (
  SELECT sub.entity_id, lower(sub.value_json #>> '{}') AS label, z.value_json #>> '{}' AS zone_id
  FROM public.v_field_provenance sub
  JOIN public.v_field_provenance z
    ON z.kind = 'npc' AND z.entity_id = sub.entity_id AND z.property = 'zone'
  WHERE sub.kind = 'npc' AND sub.property = 'subname'
)
SELECT json_agg(counts ORDER BY place, skill) FROM (
  SELECT p.skill, p.place, p.zone_id, count(DISTINCT labels.entity_id) AS total
  FROM pairs p LEFT JOIN labels ON labels.label = lower(p.skill || ' Trainer')
   AND labels.zone_id = p.zone_id::text
  GROUP BY p.skill, p.place, p.zone_id
) counts;
SQL

(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott) || refuse 'preview build failed'
"$work/notthott" serve --dsn "$DSN_RO" --addr "127.0.0.1:$PORT" \
  --icons-dir "${ICONS_DIR:-/home/ian/notthott-icons}" >"$work/server.log" 2>&1 &
pid=$!
url="http://127.0.0.1:$PORT"
ready=0
for _ in $(seq 1 150); do
  kill -0 "$pid" 2>/dev/null || break
  if curl --fail --silent --max-time 1 --output /dev/null "$url/ask"; then
    ready=1
    break
  fi
  sleep 0.2
done
[[ "$ready" == 1 ]] || refuse 'preview did not become ready'

/usr/bin/python3 - "$url" "$work/oracle.json" "$ROOT/toolkit/validation" <<'PY'
import csv
import json
from html.parser import HTMLParser
from pathlib import Path
import sys
from urllib.parse import urlencode
from urllib.request import urlopen

base, oracle, validation = sys.argv[1:]
prod = "http://127.0.0.1:8123"
intent = "trainer.profession_in_zone"
counts = {"pass": 0, "fail": 0}


def check(name, probe, *args):
    try:
        detail = probe(*args)
    except (AssertionError, KeyError, TypeError, ValueError, OSError) as exc:
        counts["fail"] += 1
        print(f"FAIL {name}: {exc}")
    else:
        counts["pass"] += 1
        print(f"PASS {name}: {detail}")


def fetch(host, route, query):
    with urlopen(f"{host}{route}?{urlencode({'q': query})}", timeout=20) as res:
        assert res.status == 200, res.status
        return res.read().decode("utf-8")


def api(query, host=base):
    return json.loads(fetch(host, "/api/v1/ask", query))


class AnswerHTML(HTMLParser):
    def __init__(self):
        super().__init__()
        self.answers = []
        self.links = set()
        self.rows = 0
        self.text = []

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if "data-ask-status" in attrs:
            self.answers.append((attrs["data-ask-status"], attrs["data-ask-intent"]))
        if tag == "a" and "href" in attrs:
            self.links.add(attrs["href"])
        if tag == "tr" and "data-rows-view-row" in attrs:
            self.rows += 1

    def handle_data(self, text):
        self.text.append(text)


def html(query, answer):
    page = AnswerHTML()
    page.feed(fetch(base, "/ask", query))
    assert page.answers == [(answer["status"], answer["intent"])], page.answers
    # The generic item miss has different API and SSR copy.
    if answer.get("main") and answer["intent"] != "item.fact":
        assert answer["main"] in " ".join(page.text), answer["main"]
    if answer.get("reason"):
        assert answer["reason"] in [text.strip() for text in page.text], answer["reason"]
    return page


def total(view):
    return view.get("total_matching", view.get("total_match"))


def profession(query, count, zone=None, npc=None, reason=None, check_html=False):
    answer = api(query)
    want_status = "answered" if count else "not_found"
    got = (answer["status"], answer["intent"], answer.get("reason"))
    assert got == (want_status, intent, reason), got
    if count:
        assert answer["main"].strip(), "empty headline"
        view = answer["view"]
        assert (view["kind"], view["mode"]) == ("trainer_profession_in_zone", "profession_trainers"), view
        assert view["zone"]["id"] == zone and total(view) == count, (view["zone"], total(view))
        assert view["provenance"], "empty provenance"
        assert all(row["label_basis"] == "npc.subname" and row["zone_id"] == zone for row in view["rows"])
        if npc is not None:
            assert [row["npc_id"] for row in view["rows"]] == [npc], view["rows"]
    else:
        assert not answer.get("view") and not answer.get("candidates"), "unexpected match payload"
    if check_html:
        page = html(query, answer)
        if count:
            assert page.rows == count, page.rows
            assert all(row["href"] in page.links for row in view["rows"]), "missing NPC link"
        else:
            assert page.rows == 0, page.rows
    return f"{want_status}, zone={zone}, count={count}, reason={reason}"


for q, zone, npc in [
    ("where is the mining trainer in Stormwind", 1519, 5513),
    ("who trains Mining in Stormwind", 1519, 5513),
    ("who trains Mining in Stormwind City", 1519, 5513),
    ("who trains Fishing in Stormwind City?", 1519, 5493),
    ("fishing trainer in stormwind", 1519, 5493),
    ("who trains Herbalism in Elwynn Forest", 12, 1218),
    ("who trains Mining in Orgrimmar?", 1637, 3357),
    ("where is the mining trainer in Ironforge", 1537, None),
    ("fishing trainer in #1519", 1519, 5493),
]:
    check(q, profession, q, 1, zone, npc, None, True)
for q, reason in [
    ("fishing trainer in elwynn forest", "profession_trainer_not_recorded"),
    ("who trains Mining in Atlantis?", "zone_not_found"),
    ("fishing trainer in storm_ind", "zone_not_found"),
]:
    check(q, profession, q, 0, None, None, reason, True)


def frozen(query):
    with (Path(validation) / "ask-eval-02.csv").open(newline="", encoding="utf-8") as stream:
        expected, = [row for row in csv.DictReader(stream) if row["query"] == query]
    actual = api(query)
    assert actual["intent"] == expected["intent"], actual["intent"]
    html(query, actual)
    return actual["intent"]


for q in ("where do I train Frostbolt rank 1?", "who teaches Divine Shield rank 2?"):
    check(q, frozen, q)


def parity(query, area=False):
    actual, expected = api(query), api(query, prod)
    assert (actual["status"], actual["intent"]) == (expected["status"], expected["intent"])
    assert actual["intent"] != intent, actual["intent"]
    if area:
        assert actual["intent"] == "area" and actual["status"] == "answered"
        assert type(total(expected["view"])) is int and total(expected["view"]) > 0
        assert total(actual["view"]) == total(expected["view"]) and actual["main"] == expected["main"]
    html(query, actual)
    return f"{actual['status']} / {actual['intent']}: {actual['main']}"


check("unranked Divine Shield production parity", parity, "trainers teaching Divine Shield")
check("area production parity", parity, "quests in stormwind", True)
check("plural trainer query production parity", parity, "trainers in stormwind")


def check_oracle():
    pairs = json.loads(Path(oracle).read_text(encoding="utf-8"))
    assert len({(p["skill"], p["zone_id"]) for p in pairs}) == len(pairs) >= 12
    assert any(p["total"] == 0 for p in pairs) and any(p["total"] > 0 for p in pairs)
    for p in pairs:
        q = f"who trains {p['skill']} in {p['place']}"
        n = p["total"]
        check(f"SQL {p['skill']} / {p['place']} ({p['zone_id']}) count={n}",
              profession, q, n, p["zone_id"], None, None if n else "profession_trainer_not_recorded")
    return f"{len(pairs)} distinct pairs"


check("oracle coverage", check_oracle)
print(f"SUMMARY pass_count={counts['pass']} fail_count={counts['fail']}")
sys.exit(counts["fail"] != 0)
PY
