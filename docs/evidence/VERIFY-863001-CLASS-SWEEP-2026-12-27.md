# Statement-count verifier class sweep — 2026-12-27

Base: `a1e1b3c1b0919f2b1c22c8928030a9fc0d75d34aad79a3208df606d307a91d52` (fetched `origin/main`). The two extracted baseline scripts were byte-identical to this base after rebase; the verifier patch ID was unchanged. No product code or existing evidence changed.

Both verifiers compare a positive count from read-only `SELECT count(*)::bigint FROM public.statements` with the exact JSON integer at `export.statement_count` from the verifier's own target `/api/v1/manifest` (HTTP 200 only). The check labels are unchanged. Search has the separately authorized two-line self-start port gate change; the old ranges in the header were left unchanged to honor the line allowlist.

## Class sweep

```sh
git grep -n -E '== ?"?86[0-9]{4}"?|== ?"?87[0-9]{4}"?' origin/main -- scripts/
git grep -n -E '863001|870588|867[0-9]{3}' origin/main -- scripts/
```

Both commands matched only `scripts/verify_home_trust.sh:255` and `scripts/verify_search_kind_labels.sh:266`. No other script pinned a matching statement total.

## Live checks

Commands from the candidate worktree (`ev` is a scratch directory with the two unmodified `git show "$BASE:scripts/…"` files under `$ev/base/scripts/` and a `$ev/base/toolkit` symlink to the worktree toolkit):

```sh
export DSN="dbname=oracle_v3_f1_b777b9da user=notthott host=/var/run/postgresql options='-c default_transaction_read_only=on'"
export PGOPTIONS='-c default_transaction_read_only=on' BASELINE_BASE=http://127.0.0.1:8123
psql -X -At "$DSN" -c 'SHOW transaction_read_only; SELECT count(*)::bigint FROM public.statements;'
curl -fsS http://127.0.0.1:8123/api/v1/manifest | python3 -c 'import json,sys; print(json.load(sys.stdin)["export"])'
PORT=19390 EXTERNAL_BASE=http://127.0.0.1:8123 bash "$ev/base/scripts/verify_home_trust.sh"
PORT=19391 EXTERNAL_BASE=http://127.0.0.1:8123 bash "$ev/base/scripts/verify_search_kind_labels.sh"
PORT=19390 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_home_trust.sh
PORT=19391 EXTERNAL_BASE=http://127.0.0.1:8123 bash scripts/verify_search_kind_labels.sh
env -u EXTERNAL_BASE PORT=19390 bash scripts/verify_home_trust.sh
env -u EXTERNAL_BASE PORT=19391 bash scripts/verify_search_kind_labels.sh
PORT=8123 EXTERNAL_BASE= bash scripts/verify_search_kind_labels.sh
PORT=1023 EXTERNAL_BASE= bash scripts/verify_search_kind_labels.sh
```

SQL returned `on` for read-only mode and count `870588`. The manifest independently returned `{'statement_count': 870588}`. Production was accessed only by HTTP GET and read-only SQL. The previews were built with `TMPDIR` on ext4.

The home verifier still exits **1** because of four known `external_src_href_*` failures. The external run improved from 7 pass / 5 fail to 8 pass / 4 fail. Comparing exact labels with `awk '/^FAIL / {print $2}' | sort -u` and `diff -u` proved that the candidate failure set is the base failure set minus `served_db_statements_count`. `grep -c '^FAIL external_src_href_'` on the candidate external run returned `4`, equal to `fail_count`. The self-start run had the same four labels and passed the count check. Neither the link rules nor the assertions were changed. The four remaining labels are:

```text
external_src_href_/
external_src_href_/ask?q=Frostbolt
external_src_href_/items/19019
external_src_href_/spells/116
```

Last 12 lines of each verifier run (or full output where shorter):

### Base home, external (exit 1)

```text
FAIL external_src_href_/items/19019 external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
INFO claim_truth route=/spells/116 scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/spells/116 bad=[] local=2
FAIL external_src_href_/spells/116 external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
INFO claim_truth route=/ask?q=Frostbolt scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/ask?q=Frostbolt bad=[] local=2
FAIL external_src_href_/ask?q=Frostbolt external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
FAIL served_db_statements_count count=870588 rc=0
PASS density_budget_cli_13_rows rows=13 breaches=[]
PASS home_reading_within_budget before=223 after=223 max_reading=235
INFO density_home_reading before=223 after=223 delta=0
SUMMARY pass_count=7 fail_count=5
```

### Base search, external (exit 1)

```text
PASS option_labels_no_underscore /search underscored=[]
PASS item_detail_label_human /search label='Item detail rows' item_label='Items'
PASS taxi_path_label_human /search label='Taxi flight paths'
PASS item_labels_exact /search item='Items' item_detail='Item detail rows'
PASS intro_summary_no_raw_kinds /search snippet='ts, Rare NPC records, NPC spawns, Object spawn rows, Quest relations, Races, Talents, Talent tabs, Flight points, Taxi flight paths, Titles, Trainer services) .'
PASS intro_summary_human_names /search
PASS result_links_parity /search?q=Frostbolt&kind=item_detail code=200 live=200 links=0 live_links=0 same=True
PASS result_links_parity /search?q=linen&kind=npc code=200 live=200 links=1 live_links=1 same=True
PASS result_links_parity /search?q=Frostbolt&kind=spell code=200 live=200 links=50 live_links=50 same=True
PASS kind_npc_selected_and_labeled opt={'value': 'npc', 'selected': True, 'label': 'NPCs'}
FAIL statements_count_readonly_sql statements=870588
SUMMARY pass_count=22 fail_count=1
```

### Candidate home, external (exit 1)

```text
FAIL external_src_href_/items/19019 external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
INFO claim_truth route=/spells/116 scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/spells/116 bad=[] local=2
FAIL external_src_href_/spells/116 external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
INFO claim_truth route=/ask?q=Frostbolt scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/ask?q=Frostbolt bad=[] local=2
FAIL external_src_href_/ask?q=Frostbolt external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
PASS served_db_statements_count count=870588 rc=0 manifest=870588
PASS density_budget_cli_13_rows rows=13 breaches=[]
PASS home_reading_within_budget before=223 after=223 max_reading=235
INFO density_home_reading before=223 after=223 delta=0
SUMMARY pass_count=8 fail_count=4
```

### Candidate search, external (exit 0)

```text
PASS option_labels_no_underscore /search underscored=[]
PASS item_detail_label_human /search label='Item detail rows' item_label='Items'
PASS taxi_path_label_human /search label='Taxi flight paths'
PASS item_labels_exact /search item='Items' item_detail='Item detail rows'
PASS intro_summary_no_raw_kinds /search snippet='ts, Rare NPC records, NPC spawns, Object spawn rows, Quest relations, Races, Talents, Talent tabs, Flight points, Taxi flight paths, Titles, Trainer services) .'
PASS intro_summary_human_names /search
PASS result_links_parity /search?q=Frostbolt&kind=item_detail code=200 live=200 links=0 live_links=0 same=True
PASS result_links_parity /search?q=linen&kind=npc code=200 live=200 links=1 live_links=1 same=True
PASS result_links_parity /search?q=Frostbolt&kind=spell code=200 live=200 links=50 live_links=50 same=True
PASS kind_npc_selected_and_labeled opt={'value': 'npc', 'selected': True, 'label': 'NPCs'}
PASS statements_count_readonly_sql statements=870588 manifest=870588
SUMMARY pass_count=23 fail_count=0
```

### Candidate home, self-start (exit 1)

```text
INFO claim_truth route=/spells/116 scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/spells/116 bad=[] local=2
FAIL external_src_href_/spells/116 external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
INFO claim_truth route=/ask?q=Frostbolt scripts_total=3 script_src_local=2 script_inline_first_party=1 non_first_party_script_src=0 external_src_href=2
PASS non_first_party_scripts_/ask?q=Frostbolt bad=[] local=2
FAIL external_src_href_/ask?q=Frostbolt external=[('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md'), ('a', 'href', 'https://github.com/ianweedlun/notthott/blob/main/docs/evidence/SELF-HOST.md')]
PASS served_db_statements_count count=870588 rc=0 manifest=870588
PASS density_budget_cli_13_rows rows=13 breaches=[]
PASS home_reading_within_budget before=223 after=223 max_reading=235
INFO density_home_reading before=223 after=223 delta=0
PASS cleanup_port_released port=19390
SUMMARY pass_count=8 fail_count=4
```

### Candidate search, self-start (exit 0)

```text
PASS item_detail_label_human /search label='Item detail rows' item_label='Items'
PASS taxi_path_label_human /search label='Taxi flight paths'
PASS item_labels_exact /search item='Items' item_detail='Item detail rows'
PASS intro_summary_no_raw_kinds /search snippet='ts, Rare NPC records, NPC spawns, Object spawn rows, Quest relations, Races, Talents, Talent tabs, Flight points, Taxi flight paths, Titles, Trainer services) .'
PASS intro_summary_human_names /search
PASS result_links_parity /search?q=Frostbolt&kind=item_detail code=200 live=200 links=0 live_links=0 same=True
PASS result_links_parity /search?q=linen&kind=npc code=200 live=200 links=1 live_links=1 same=True
PASS result_links_parity /search?q=Frostbolt&kind=spell code=200 live=200 links=50 live_links=50 same=True
PASS kind_npc_selected_and_labeled opt={'value': 'npc', 'selected': True, 'label': 'NPCs'}
PASS statements_count_readonly_sql statements=870588 manifest=870588
PASS cleanup_port_released port=19391
SUMMARY pass_count=23 fail_count=0
```

### Search refusal: port 8123 (exit 2)

```text
FAIL refused_port port=8123 (allowed self-start port: >=1024 and != 8123)
SUMMARY pass_count=0 fail_count=1
```

### Search refusal: port 1023 (exit 2)

```text
FAIL refused_port port=1023 (allowed self-start port: >=1024 and != 8123)
SUMMARY pass_count=0 fail_count=1
```

## Fail-closed check

A scratch-only Python probe executed each candidate comparison block with real read-only SQL and a stub for only the manifest HTTP response (`python3 "$ev/probe-count.py" home_trust mismatch` and `python3 "$ev/probe-count.py" search_kind_labels mismatch`). With `manifest_count = SQL count + 1`, both reported failure:

```text
mismatch: FAIL served_db_statements_count count=870588 rc=0 manifest=870589
exit=1
mismatch: FAIL statements_count_readonly_sql statements=870588 manifest=870589
exit=1
```

Both probes exited 0 with matching integer counts. Each also exited 1 for HTTP 503 with a matching integer, transport error, malformed JSON, missing count, and string, float, or boolean counts. No mocks were committed.

## Repository and cleanup gates

- `bash -n` on each script and `git diff --check` exited 0. Both script modes are unchanged (`100755`); diff review found only the two count checks (including their SQL inputs) and the authorized search port lines.
- `python3 toolkit/tests/test_doc_lint.py`: exit 0.
- `(cd head && NOTTHOTT_DSN= go test -mod=readonly -count=1 ./...)`: 51 package passes, 4 packages with no tests, 0 failures; exit 0.
- `ss -tln 'sport >= :19390 and sport <= :19399'`: header only; neither preview left a listener.
