#!/usr/bin/env bash
# Verify SSR and Chromium planner status on the Druid class and Arcane tree.
# PORT defaults to 19260. Optional: DSN, CHROME_BIN, ICONS_DIR, TALENT_BG_DIR.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19260}"
DSN="${DSN:-dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql}"
export CHROME_BIN="${CHROME_BIN:-/home/ian/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome}"
ICONS_DIR="${ICONS_DIR:-/home/ian/notthott-icons}"
export NOTTHOTT_TALENT_BG_DIR="${TALENT_BG_DIR:-/home/ian/notthott-artifacts/talent-tree-bg-71542}"
export PGOPTIONS='-c default_transaction_read_only=on'

server_pid=
work=
finish() {
  local rc=$?
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
  if [[ "$rc" != 0 && "$rc" != 10 ]]; then
    echo 'FAIL verifier did not finish'
    echo 'SUMMARY pass_count=0 fail_count=1'
  fi
  if [[ "$rc" == 10 ]]; then rc=1; fi
  exit "$rc"
}
trap finish EXIT
trap 'exit 1' INT TERM

if [[ ! "$PORT" =~ ^0*([0-9]{1,5})$ ]]; then
  echo "FAIL invalid port: $PORT"
  exit 2
fi
PORT=$((10#${BASH_REMATCH[1]}))
if (( PORT < 1024 || PORT > 65535 || PORT == 8123 )); then
  echo "FAIL refused port: $PORT"
  exit 2
fi
listeners=$(ss -H -tln "sport = :$PORT")
if [[ -n "$listeners" ]]; then
  echo "FAIL occupied port: $PORT"
  exit 2
fi

# Match the prerequisite gate's keyword DSN and verify options did not
# override PGOPTIONS to allow writes before starting the preview.
if [[ "$DSN" != *options=* ]]; then
  DSN="$DSN options='-c default_transaction_read_only=on'"
fi
if [[ "$(psql "$DSN" -XAt -c 'SHOW default_transaction_read_only')" != on ]]; then
  echo 'FAIL preview database session is not read-only'
  exit 1
fi

# Chromium's singleton socket needs a short path on ext4 (not /tmp).
work=$(mktemp -d "$HOME/.cache/tu.XXXXXX")
export TMPDIR="$work" GOTMPDIR="$work"
(cd "$ROOT/head" && go build -o "$work/notthott" ./cmd/notthott)
export BASE_URL="http://127.0.0.1:$PORT"
"$work/notthott" serve --dsn "$DSN" --addr "127.0.0.1:$PORT" --icons-dir "$ICONS_DIR" >"$work/server.log" 2>&1 &
server_pid=$!
ready=0
for _ in $(seq 1 150); do
  kill -0 "$server_pid" 2>/dev/null || break
  if curl -fsS --max-time 2 "$BASE_URL/talents" -o /dev/null 2>/dev/null; then
    ready=1
    break
  fi
  sleep 0.2
done
if [[ "$ready" != 1 ]] || ! kill -0 "$server_pid" 2>/dev/null; then
  echo 'FAIL preview not ready'
  tail -20 "$work/server.log"
  exit 1
fi

if /usr/bin/python3 -c 'import playwright' 2>/dev/null; then
  runner=(/usr/bin/python3 -)
else
  runner=(uv run --with playwright python -)
fi
"${runner[@]}" <<'PY'
import os
import sys
from contextlib import contextmanager
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import sync_playwright

base = os.environ['BASE_URL']
passes = failures = 0


@contextmanager
def check(name):
    global passes, failures
    try:
        yield
    except Exception as exc:
        failures += 1
        print(f'FAIL {name}: {exc}')
    else:
        passes += 1
        print(f'PASS {name}')


def load(page, path):
    response = page.goto(base + path, wait_until='load')
    assert response.status == 200 and page.url == base + path, (response.status, page.url)


def status(page, spent, cap):
    value = page.locator('[data-available-points]')
    actual = (page.locator('[data-total-spent]').inner_text(),
              page.locator('[data-cap-label]').inner_text(), value.inner_text(),
              value.locator('..').inner_text(),
              page.locator('#talent-planner').get_attribute('data-avail-cap'))
    remaining = max(0, cap - spent)
    expected = (str(spent), str(cap), str(remaining), f'Unspent: {remaining}', str(cap))
    assert actual == expected, f'got {actual}, want {expected}'
    print(f'  Points {actual[0]}/{actual[1]}, {actual[3]}')
    return actual


with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ['CHROME_BIN'], args=['--no-sandbox'])
    viewport = {'width': 390, 'height': 844}
    # Chromium parses the response HTML with scripts disabled, checking what SSR alone delivers.
    raw = browser.new_page(java_script_enabled=False, viewport=viewport)
    page = browser.new_page(viewport=viewport)
    raw.set_default_timeout(5000)
    page.set_default_timeout(5000)
    errors = []
    page.on('pageerror', lambda error: errors.append(str(error)))
    for route, talent, panel_kind in (('/talents/druid', '762', '1'), ('/talents/81', '76', None)):
        seeded = f'{route}?b={talent}:5'
        spent = sum(int(pair.split(':')[1]) for pair in parse_qs(urlsplit(seeded).query)['b'][0].split(','))
        seeded_ssr = None
        with check(f'{route} fresh SSR (JS off)'):
            load(raw, route)
            assert raw.locator('#talent-planner').get_attribute('data-class-page') == panel_kind
            status(raw, 0, 51)
        with check(f'{seeded} seeded SSR (JS off)'):
            load(raw, seeded)
            seeded_ssr = status(raw, spent, 51)
        with check(f'{route} left-click and right-click'):
            load(page, route)
            status(page, 0, 51)
            icon = page.locator(f'article[data-talent-id="{talent}"] .ticon-wrap')
            icon.click()
            status(page, 1, 51)
            icon.click(button='right')
            status(page, 0, 51)
        with check(f'{seeded} JS initialization matches SSR before any click'):
            load(page, seeded)
            assert status(page, spent, 51) == seeded_ssr
            assert page.locator('[data-planner-reset]').is_visible(), 'planner JS did not initialize'
            page.evaluate('() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))')
            assert status(page, spent, 51) == seeded_ssr
        with check(f'{route} seeded level change and zero clamp'):
            load(page, seeded)
            level = page.locator('[data-level-input]')
            for new_level in (20, 10):
                level.fill(str(new_level))
                level.press('Tab')
                cap = min(51, max(0, new_level - 9))
                status(page, spent, cap)
        for width, height in ((1440, 900), (390, 844)):
            with check(f'{route} font floor and overflow at {width}x{height}'):
                page.set_viewport_size({'width': width, 'height': height})
                load(page, seeded)
                sizes = page.locator('[data-available-points]').evaluate('''el =>
                    [el.parentElement, el].map(node => parseFloat(getComputedStyle(node).fontSize))''')
                overflow = page.evaluate('document.documentElement.scrollWidth - window.innerWidth')
                print(f'  label/value={sizes}px overflow={overflow}px')
                assert min(sizes) >= 12 and overflow <= 0, (sizes, overflow)
        page.set_viewport_size(viewport)
    with check('#401 SSR rejects 921 without its prerequisite'):
        load(raw, '/talents/druid?b=921:1')
        rank = raw.locator('article[data-talent-id="921"]').get_attribute('data-rank')
        assert rank == '0', rank
        print(f'  rank={rank}')
    with check('no Playwright page errors'):
        assert not errors, errors
    browser.close()

print(f'SUMMARY pass_count={passes} fail_count={failures}')
sys.exit(10 if failures else 0)
PY
