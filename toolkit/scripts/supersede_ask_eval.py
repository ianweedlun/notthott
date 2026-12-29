#!/usr/bin/env python3
"""Apply orchestrator-verified Ask-eval CSV supersessions by the book.

Usage:
  python3 toolkit/scripts/supersede_ask_eval.py --spec /path/supersessions.json \
      --dsn "dbname=<prod_pg> user=notthott host=/var/run/postgresql"

Spec JSON:
{
  "record_file": "toolkit/validation/ASK-EVAL-...-SUPERSESSION.md",
  "title": "Supersession title",
  "context": "Markdown paragraph (PR, merge SHA, amy BLESS id, what changed)",
  "rows": [
    {"file": "ask-eval-02.csv", "query": "who teaches ...", "field": "recorded_count",
     "set": {"expected_value": "9"}, "expected_old": {"expected_value": "11"}, "reason": "..."}
  ]
}

Guarantees:
- Refuses before writing anything if a target row's current `expected_old` values
  do not match (guards stale line/row edits). Matches by (query, field) or (line, field).
- Only matched data lines (plus a one-time `notes` header append if `notes` col is
  missing) change; all other CSV lines stay byte-identical. Line endings preserved.
- Writes the dated supersession record Markdown; never edits historical run reports.
- If --dsn is given, runs TestAskEvalAll302Live BEFORE (records measured fails) and
  AFTER (requires 100% pass, exit 0). Leaves changes uncommitted for orchestrator review.
"""
import argparse, csv, io, json, os, subprocess, sys, datetime

def parse_line(l):
    return next(csv.reader([l]))

def fmt_line(rec):
    b = io.StringIO()
    csv.writer(b, lineterminator='').writerow(rec)
    return b.getvalue()

def run_live_eval(repo_root, dsn, out_log):
    env = dict(os.environ, NOTTHOTT_DSN=dsn,
               TMPDIR=os.environ.get("ORCH_GO_TMPDIR", "/home/ian/notthott-backups/go-tmp"))
    os.makedirs(env["TMPDIR"], exist_ok=True)
    p = subprocess.run(
        ["go", "test", "./internal/askengine", "-run", "^TestAskEvalAll302Live$", "-count=1", "-v", "-timeout", "180s"],
        cwd=os.path.join(repo_root, "head"), env=env, capture_output=True, text=True)
    with open(out_log, "w") as f:
        f.write(p.stdout + "\n" + p.stderr)
    summary = next((ln for ln in (p.stdout + p.stderr).splitlines() if "ASK EVAL ALL" in ln), "NO SUMMARY")
    return p.returncode, summary

def register_record_in_doclint(repo_root, rel_record_path):
    """Register a newly generated supersession record .md in doc-lint manifest (historical).

    Prevents test_doc_lint 'Untracked in manifest' failures on supersession PRs.
    Idempotent; preserves existing manifest formatting (indent=2).
    """
    mp = os.path.join(repo_root, "references", "doc-lint-manifest.json")
    d = json.load(open(mp, encoding="utf-8"))
    docs = d.get("documents", {})
    if docs.get(rel_record_path) == "historical":
        return
    docs[rel_record_path] = "historical"
    d["documents"] = {k: docs[k] for k in sorted(docs)}
    open(mp, "w", encoding="utf-8").write(json.dumps(d, indent=2, ensure_ascii=False) + "\n")

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--spec", required=True)
    ap.add_argument("--dsn", default="")
    ap.add_argument("--repo", default="/home/ian/projects/notthott")
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()
    spec = json.load(open(args.spec))
    val_dir = os.path.join(args.repo, "toolkit", "validation")
    files = sorted({r["file"] for r in spec["rows"]})
    originals = {f: open(os.path.join(val_dir, f), "rb").read() for f in files}
    edited = dict(originals)
    before_info = None
    if args.dsn and not args.dry_run:
        rc, s = run_live_eval(args.repo, args.dsn, "/tmp/supersede-pre.log")
        before_info = s

    audit = []
    for f in files:
        raw = originals[f].decode("utf-8")
        term = "\r\n" if "\r\n" in raw else "\n"
        lines = raw.split(term)
        hdr = parse_line(lines[0])
        added_notes_col = False
        frows = [r for r in spec["rows"] if r["file"] == f]
        for req in frows:
            matches = []
            for i in range(1, len(lines)):
                if not lines[i]:
                    continue
                rec = parse_line(lines[i])
                if "line" in req and (i + 1) != req["line"]:
                    continue
                if req.get("query") is not None and rec[hdr.index("query")] != req["query"]:
                    continue
                if rec[hdr.index("field")] != req["field"]:
                    continue
                matches.append((i, rec))
            if len(matches) != 1:
                sys.exit(f"FAIL: expected 1 match for {req} in {f}, got {len(matches)}")
            idx_line, rec = matches[0]
            for col, want in req.get("expected_old", {}).items():
                cur = rec[hdr.index(col)]
                if cur != want:
                    sys.exit(f"FAIL: {f}:{idx_line+1} expected_old {col}={want!r}, found {cur!r}")
            changes = {}
            for col, val in req["set"].items():
                if col not in hdr:
                    sys.exit(f"FAIL: column {col} not in header of {f}")
                rec[hdr.index(col)] = val
                changes[col] = val
            if "notes" not in hdr and not added_notes_col:
                hdr = hdr + ["notes"]
                lines[0] = lines[0] + ",notes"
                added_notes_col = True
            if "notes" in hdr:
                while len(rec) < len(hdr):
                    rec.append("")
                tag = f"Superseded (see {os.path.basename(spec['record_file'])}): {req['reason']}"
                rec[hdr.index("notes")] = (rec[hdr.index("notes")] + " | " + tag).strip(" |") if rec[hdr.index("notes")] else tag
            lines[idx_line] = fmt_line(rec)
            audit.append((f, idx_line + 1, req["field"], req.get("expected_old", {}), changes, req["reason"]))
        edited[f] = term.join(lines).encode("utf-8")

    if args.dry_run:
        print(f"DRY-RUN OK: {len(audit)} rows validated, 0 writes")
        return

    for f in files:
        open(os.path.join(val_dir, f), "wb").write(edited[f])
    today = datetime.date.today().isoformat()
    rec_path = os.path.join(args.repo, spec["record_file"])
    os.makedirs(os.path.dirname(rec_path), exist_ok=True)
    parts = [f"# Ask-Engine Eval — supersession record ({today})\n\n## Context\n\n{spec['context']}\n\n",
             "| CSV file (line) | Field | Before | After | Reason |\n|---|---|---|---|---|\n"]
    for f, ln, fld, old, new, why in audit:
        parts.append(f"| `{f}` ({ln}) | `{fld}` | `{json.dumps(old, ensure_ascii=False)}` | `{json.dumps(new, ensure_ascii=False)}` | {why} |\n")
    parts.append("\n**Byte-identity:** apart from the rows listed above (and an added `notes` header column where needed to carry the pointer), all other CSV lines are unchanged. Original dated run reports are untouched.\n")
    open(rec_path, "w").write("".join(parts))
    register_record_in_doclint(args.repo, spec["record_file"])

    if args.dsn:
        rc, s = run_live_eval(args.repo, args.dsn, "/tmp/supersede-post.log")
        print("POST LIVE EVAL:", s)
        if rc != 0:
            sys.exit(f"FAIL: live eval after supersession failed rc={rc}; inspect /tmp/supersede-post.log")
        print("SUPERSESSION APPLIED & VERIFIED (files modified uncommitted for review)")
    else:
        print("SUPERSESSION APPLIED (no --dsn eval run; run live eval before merging!)")

if __name__ == "__main__":
    main()
