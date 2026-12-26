# Friend Labels — Omit Unrestricted Classes/Races Rows (2026-12-26)

- Base: `3838c852295254f02a21ce1872c3efd4d8e8e725ea7732ac8fb4ef0b59596166` (`origin/main`).
- Scope: on quest detail pages, a zero/unrestricted `classes` or `races` mask no longer renders a visible `Classes`/`Races` row with `empty — present, no text`.
- Implementation: `records.go` field assembly skips appending a formatted `classes`/`races` row only when `Status == "empty"`; `formatRow` itself and all other `"empty"` properties (e.g. `givers`, `finishers`) are unchanged.
- API JSON (`classes`, `races` raw keys plus `classes_text`/`races_text`) and `normalizeRecordFields` are untouched; full per-row provenance stays in `/api/v1` and statements (orchestrator-approved).
- `friend_labels_test.go` asserts `vm.Fields`/DOM omit `classes` for mask `0` while `races=4294967373` renders `Human, Dwarf, Night Elf, Gnome`, and `classes=256` stays present as `Warlock`.
- Narrow orchestrator-approved `records_test.go` change: stub quest `classes` `ValueJSON` at line 121 changed from `0` to `256` so generic-row assertion at lines 440-442 is unchanged.
- Gates: `gofmt -l` clean on touched `.go` files; `go vet ./internal/surfaces/records/...` exit 0; `go test -count=1 ./...` exit 0 (39 `ok`, 0 `FAIL`).
- Read-only local preview (`127.0.0.1:18293`, `dbname=oracle_v2_v151_84888808 user=notthott host=/var/run/postgresql`, read-only txn): `GET /quests/5` visible `data-field` rows omit `classes`, include `races` with cell text `Races Human, Dwarf, Night Elf, Gnome`, and have no `Classes` outside `<details>`; server stopped cleanly and port freed.
