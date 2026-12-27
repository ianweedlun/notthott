#!/usr/bin/env bash
# Verify server-rendered discovery and reachability on a loopback preview.
# Usage: PORT=19310 DSN='<PostgreSQL connection string>' ./scripts/verify_nav_rpt.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19310}"
if [[ ! "$PORT" =~ ^0*([0-9]{1,5})$ ]]; then
  echo "FAIL invalid preview port" >&2
  exit 2
fi
PORT=$((10#${BASH_REMATCH[1]}))
if (( PORT < 1024 || PORT > 65535 || PORT == 8123 )); then
  echo "FAIL refused preview port $PORT" >&2
  exit 2
fi
listeners=$(ss -H -tln "sport = :$PORT")
if [[ -n "$listeners" ]]; then
  echo "FAIL preview port $PORT already in use" >&2
  exit 2
fi

export PGOPTIONS='-c default_transaction_read_only=on'
DEFAULT_DSN="dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='$PGOPTIONS'"
DSN="${DSN:-$DEFAULT_DSN}"
# Explicit DSN options override PGOPTIONS. Refuse a DSN that does not yield a
# read-only session before starting the preview; SHOW does not modify the DB.
if [[ "$(psql -XAt -w -d "$DSN" -c 'SHOW transaction_read_only')" != on ]]; then
  echo "FAIL preview database session is not confirmed read-only" >&2
  exit 1
fi

work=$(mktemp -d)
pid=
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

(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott)
NOTTHOTT_CODE_SOURCE=preview "$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" >"$work/server.log" 2>&1 &
pid=$!
for ((i = 0; i < 150; i++)); do
  kill -0 "$pid" 2>/dev/null || break
  if [[ "$(curl --noproxy '*' -s --max-time 1 -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT/healthz" || true)" == 200 ]] && kill -0 "$pid" 2>/dev/null; then
    break
  fi
  sleep 0.2
done
if (( i == 150 )) || ! kill -0 "$pid" 2>/dev/null; then
  echo "FAIL preview did not start on port $PORT" >&2
  tail -20 "$work/server.log" >&2
  exit 1
fi

python3 - "$PORT" <<'PY'
import sys
import xml.etree.ElementTree as ET
from html.parser import HTMLParser
from http.client import HTTPConnection
from urllib.parse import urlsplit


class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.hrefs = set()

    def handle_starttag(self, tag, attrs):
        if tag == 'a':
            self.hrefs.add(dict(attrs).get('href'))


def get(path):
    conn = HTTPConnection('127.0.0.1', int(sys.argv[1]), timeout=15)
    try:
        conn.request('GET', path)
        response = conn.getresponse()
        if response.status != 200:
            sys.exit(f'FAIL GET {path}: HTTP {response.status}, expected 200')
        print(f'PASS GET {path}: HTTP 200')
        return response.read()
    finally:
        conn.close()


def require_links(source, hrefs):
    missing = sorted(routes - hrefs)
    if missing:
        sys.exit(f'FAIL {source} missing links: {", ".join(missing)}')
    print(f'PASS {source}: links to {", ".join(sorted(routes))}')


routes = {'/races', '/pets', '/travel'}
for path in ('/', '/sitemap'):
    links = Links()
    links.feed(get(path).decode('utf-8'))
    links.close()
    require_links(path, links.hrefs)

xml_path = '/sitemap-pages.xml'
xml = get(xml_path).decode('utf-8')
if '<!DOCTYPE' in xml:
    sys.exit(f'FAIL {xml_path}: unexpected DTD')
root = ET.fromstring(xml)
ns = '{http://www.sitemaps.org/schemas/sitemap/0.9}'
if root.tag != ns + 'urlset':
    sys.exit(f'FAIL {xml_path}: expected a sitemap urlset')
require_links(xml_path, {urlsplit(loc.text or '').path for loc in root.findall(f'{ns}url/{ns}loc')})

for path in sorted(routes):
    get(path)
print('PASS nav discoverability: 6 HTTP checks, 3 link checks, 0 failures')
PY
