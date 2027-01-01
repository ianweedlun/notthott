package main

import (
	"strings"
	"testing"
)

func TestValidateScopeFlags(t *testing.T) {
	if _, err := validateScopeFlags("client:spell:name", false, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := validateScopeFlags("client:spell:name", false, "0000000000000000000000000000000000000000000000000000000000000000", false); err == nil {
		t.Fatal("expect-reprohash with dry-run accepted")
	}
	if _, err := validateScopeFlags("client:spell:name", false, "", true); err == nil {
		t.Fatal("expect-unchanged with dry-run accepted")
	}
	if _, err := validateScopeFlags("client:spell:name", true, "nothex", false); err == nil {
		t.Fatal("non-hex accepted")
	}
	if _, err := validateScopeFlags("bogus", true, "", false); err == nil {
		t.Fatal("unregistered scope accepted")
	}
	if _, err := validateScopeFlags("", true, "", false); err == nil {
		t.Fatal("empty scopes accepted")
	}
	got, err := validateScopeFlags("client:spell:name,client:spell:icon_id", true, "1ebb912efe4db3f65935ef1259280dcbf85e8767ab89314d60ff7c9c91a07341", true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "client:spell:icon_id,client:spell:name" {
		t.Fatalf("got %v", got)
	}
}

func TestResolveModeMutualExclusion(t *testing.T) {
	if _, err := resolveMode(true, true); err == nil {
		t.Fatal("both explicit accepted")
	}
	if scoped, err := resolveMode(false, true); err != nil || !scoped {
		t.Errorf("scopes only: scoped=%v err=%v", scoped, err)
	}
	if scoped, err := resolveMode(true, false); err != nil || scoped {
		t.Errorf("layers only: scoped=%v err=%v", scoped, err)
	}
	if scoped, err := resolveMode(false, false); err != nil || scoped {
		t.Errorf("neither: scoped=%v err=%v want layer mode", scoped, err)
	}
}
