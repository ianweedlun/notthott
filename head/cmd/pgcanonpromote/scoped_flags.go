package main

import (
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/pgcanonpromote"
)

// validateScopeFlags parses scopes and validates reprohash expectations
// without changing the existing validateFlags signature.
func validateScopeFlags(scopesStr string, apply bool, expectHash string, expectUnchanged bool) ([]string, error) {
	scopes, err := pgcanonpromote.ParseScopes(scopesStr)
	if err != nil {
		return nil, err
	}
	if expectHash != "" {
		if !apply {
			return nil, fmt.Errorf("--expect-reprohash is valid only with --apply")
		}
		if !hex64Re.MatchString(expectHash) {
			return nil, fmt.Errorf("--expect-reprohash must be a 64-hex SHA-256")
		}
	}
	if expectUnchanged && !apply {
		return nil, fmt.Errorf("--expect-reprohash-unchanged is valid only with --apply")
	}
	return scopes, nil
}

// resolveMode reports whether scoped mode is selected and enforces
// mutual exclusion with explicit layer selection.
func resolveMode(layersExplicit, scopesExplicit bool) (bool, error) {
	if scopesExplicit && layersExplicit {
		return false, fmt.Errorf("--scopes and --layers are mutually exclusive")
	}
	return scopesExplicit, nil
}
