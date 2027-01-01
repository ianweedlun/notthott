package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/cookbook/provenance"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

const pinnedClientSHA256 = "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"

func gitRemote(dir string) string {
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitHead(dir string) string {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func streamSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type datapackage struct {
	Version        string `json:"version"`
	ProducerCommit string `json:"producerCommit"`
}

func loadDatapackage(polestarDir string) datapackage {
	for _, p := range []string{
		filepath.Join(polestarDir, "forever-db", "datapackage.json"),
		filepath.Join(polestarDir, "datapackage.json"),
	} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var dp datapackage
		if json.Unmarshal(b, &dp) == nil {
			return dp
		}
	}
	return datapackage{}
}

func main() {
	dsnFlag := flag.String("dsn", "", "PostgreSQL connection string (fallback NOTTHOTT_DSN / DATABASE_URL; never printed)")
	apply := flag.Bool("apply", false, "apply to PostgreSQL (default: dry-run, writes nothing)")
	questieDir := flag.String("questie-dir", "/home/ian/notthott-data/questiedb-clean-5a68449a377a", "QuestieDB checkout dir")
	foreverLicense := flag.String("forever-license", "/home/ian/forever-db/LICENSE-DATA.txt", "ForeverDB LICENSE-DATA.txt path")
	polestarDir := flag.String("polestar-dir", "/home/ian/notthott-external/polestar", "Polestar checkout dir")
	clientSQLite := flag.String("client-sqlite", "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite", "client DB2 SQLite snapshot")
	classicSQLite := flag.String("classic-sqlite", "/home/ian/notthott-data/classicera-1.15.9.71313.sqlite", "classic-era SQLite snapshot")
	diffSQLite := flag.String("diff-sqlite", "/home/ian/notthott-data/diff-forever-1601-71619-vs-era-1159.sqlite", "diff SQLite artifact")
	heldSQLite := flag.String("held-sqlite", "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite", "held oracle SQLite")
	flag.Parse()

	questiePath := filepath.Join(*questieDir, "LICENSE.md")
	questieText, err := readText(questiePath)
	if err != nil {
		log.Fatalf("read questie license: %v", err)
	}
	foreverText, err := readText(*foreverLicense)
	if err != nil {
		log.Fatalf("read forever license: %v", err)
	}
	polestarLicensePath := filepath.Join(*polestarDir, "LICENSE")
	polestarText, err := readText(polestarLicensePath)
	if err != nil {
		log.Fatalf("read polestar license: %v", err)
	}
	exceptionPath := filepath.Join(*polestarDir, "LICENSE-EXCEPTION.md")
	exceptionText, err := readText(exceptionPath)
	if err != nil {
		log.Fatalf("read polestar exception: %v", err)
	}
	foreverDir := filepath.Dir(*foreverLicense)
	dp := loadDatapackage(*polestarDir)

	var snapshots []provenance.SnapshotInput
	snapSpecs := []struct {
		origin, label, path, build string
		pin                        string
	}{
		{"client-db2", "Client DB2 SQLite snapshot", *clientSQLite, "1.60.1.71619", pinnedClientSHA256},
		{"classic-era-client", "classicera-1.15.9.71313.sqlite", *classicSQLite, "1.15.9.71313", ""},
		{"diff-forever-1601-71619-vs-era-1159", "diff-forever-1601-71619-vs-era-1159.sqlite", *diffSQLite, "", ""},
		{"oracle-v1.4-2026-12-23", "oracle-v1.4-2026-12-23.sqlite", *heldSQLite, "1.60.1.71619", ""},
	}
	for _, s := range snapSpecs {
		if s.path == "" {
			continue
		}
		if _, err := os.Stat(s.path); err != nil {
			continue // only include snapshot paths whose files exist
		}
		sum, err := streamSHA256(s.path)
		if err != nil {
			log.Fatalf("hash snapshot %s: %v", s.path, err)
		}
		if s.pin != "" && sum != s.pin {
			log.Fatalf("client sqlite sha256 mismatch: got %s want pinned %s", sum, s.pin)
		}
		snapshots = append(snapshots, provenance.SnapshotInput{
			OriginKey: s.origin, ArtifactLabel: s.label, SourceFilePath: s.path,
			ArtifactSHA256: sum, BuildPin: s.build,
		})
	}

	plan, err := provenance.BuildPlan(provenance.PlanInput{
		QuestieLicenseText: questieText, QuestieLicensePath: questiePath,
		QuestieRepoURL: gitRemote(*questieDir), QuestieGitCommit: gitHead(*questieDir),
		ForeverLicenseText: foreverText, ForeverLicensePath: *foreverLicense,
		ForeverRepoURL: gitRemote(foreverDir), ForeverGitCommit: gitHead(foreverDir),
		PolestarLicenseText: polestarText, PolestarLicensePath: polestarLicensePath,
		PolestarExceptionText: exceptionText, PolestarExceptionPath: exceptionPath,
		PolestarRepoURL: gitRemote(*polestarDir), PolestarGitCommit: gitHead(*polestarDir),
		PolestarDatapackageVersion: dp.Version, PolestarDatapackageProducerCommit: dp.ProducerCommit,
		Snapshots: snapshots,
	})
	if err != nil {
		log.Fatalf("build plan: %v", err)
	}

	summary := map[string]any{
		"applied":                  false,
		"content_digest":           plan.ContentDigest,
		"registry_rows_planned":    len(plan.Registry),
		"evidence_rows_planned":    len(plan.Evidence),
		"component_rows_planned":   len(plan.Components),
		"registry_origin_keys":     registryKeys(plan),
		"component_keys":           provenance.ComponentKeys(),
		"snapshot_evidence_labels": snapshotLabels(plan),
	}

	if !*apply {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(summary); err != nil {
			log.Fatal(err)
		}
		return
	}

	dsn := *dsnFlag
	if dsn == "" {
		dsn = os.Getenv("NOTTHOTT_DSN")
	}
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		log.Fatal("with --apply, -dsn or NOTTHOTT_DSN / DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()
	res, err := provenance.ApplyPlan(ctx, pool, plan, true)
	if err != nil {
		log.Fatalf("apply plan: %v", err)
	}
	summary["applied"] = res.Applied
	summary["registry_inserted"] = res.RegistryInserted
	summary["registry_skipped"] = res.RegistrySkipped
	summary["evidence_rows"] = res.EvidenceRows
	summary["component_rows"] = res.ComponentRows
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(summary); err != nil {
		log.Fatal(err)
	}
	fmt.Fprintln(os.Stderr, "provenance-reg apply complete")
}

func registryKeys(p provenance.Plan) []string {
	out := []string{}
	for _, r := range p.Registry {
		out = append(out, r.OriginKey)
	}
	return out
}

func snapshotLabels(p provenance.Plan) []string {
	out := []string{}
	for _, e := range p.Evidence {
		if e.ArtifactKind == "source_snapshot" {
			out = append(out, e.ArtifactLabel)
		}
	}
	return out
}
