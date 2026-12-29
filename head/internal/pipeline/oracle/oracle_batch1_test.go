package oracle

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func TestItemAllowableClassEmissionAndRulesVersion(t *testing.T) {
	// Pin code<->spec consistency rather than a literal version string so bumps edit
	// oracle.go + ORACLE.md only (no test churn).
	if !regexp.MustCompile(`^\d+\.\d+(\.\d+)?$`).MatchString(RulesVersion) {
		t.Fatalf("RulesVersion %q is not a semver-like version", RulesVersion)
	}
	ormd, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "ORACLE.md"))
	if err != nil {
		t.Fatalf("read ORACLE.md: %v", err)
	}
	if !strings.Contains(string(ormd), `"`+RulesVersion+`"`) {
		t.Fatalf("RulesVersion %q is not recorded in ORACLE.md", RulesVersion)
	}
	if layerForSource("client:ItemSparse.AllowableClass") != "client" {
		t.Fatalf("layerForSource(client:ItemSparse.AllowableClass) = %q, want client", layerForSource("client:ItemSparse.AllowableClass"))
	}

	b := newBuilder(DefaultTargetBuild)
	// Same guard + call shape as the item loop in oracle.go.
	cl := &client.Data{ItemAllowableClass: map[int64]int64{22011: -1, 2589: 32767}}
	for _, iid := range []int64{22011, 2589} {
		if val, ok := cl.ItemAllowableClass[iid]; ok {
			if err := b.addBase("item", iid, "allowable_class", val, "client:ItemSparse.AllowableClass"); err != nil {
				t.Fatalf("addBase: %v", err)
			}
		}
	}
	if len(b.stmts) != 2 {
		t.Fatalf("len(stmts) = %d, want 2", len(b.stmts))
	}
	s0 := b.stmts[0]
	if s0.Kind != "item" || s0.EntityID != "22011" || s0.Property != "allowable_class" {
		t.Errorf("unexpected statement key: %+v", s0)
	}
	if s0.ValueJSON != "-1" {
		t.Errorf("allowable_class value_json = %s, want raw signed -1", s0.ValueJSON)
	}
	src, _ := s0.Source.(string)
	if s0.Layer != "client" || src != "client:ItemSparse.AllowableClass" {
		t.Errorf("layer/source = %q / %v, want client / client:ItemSparse.AllowableClass", s0.Layer, s0.Source)
	}
	if s0.TargetBuild != "1.60.1.71619" {
		t.Errorf("target_build = %q, want 1.60.1.71619", s0.TargetBuild)
	}
	if b.stmts[1].ValueJSON != "32767" {
		t.Errorf("second value_json = %s, want 32767", b.stmts[1].ValueJSON)
	}
}
