package recipes

import (
	"strings"
	"testing"
)

func TestAPIBuildComparable(t *testing.T) {
	cases := []struct {
		name      string
		namespace string
		target    string
		wantOK    bool
		wantSub   []string
	}{
		{
			name:      "mismatch static 70399 vs client 71619",
			namespace: "static-1.60.1_70399-forever-us",
			target:    "1.60.1.71619",
			wantOK:    false,
			wantSub:   []string{"70399", "71619"},
		},
		{
			name:      "match versioned 71619 vs dotted target",
			namespace: "static-1.60.1_71619-forever-us",
			target:    "1.60.1.71619",
			wantOK:    true,
		},
		{
			name:      "empty namespace fails closed",
			namespace: "",
			target:    "1.60.1.71619",
			wantOK:    false,
			wantSub:   []string{"unparseable namespace"},
		},
		{
			name:      "match 70399 with underscore target form",
			namespace: "static-1.60.1_70399-forever-us",
			target:    "1.60.1_70399-forever-us",
			wantOK:    true,
		},
		{
			name:      "unparseable target fails closed",
			namespace: "static-1.60.1_71619-forever-us",
			target:    "not-a-build",
			wantOK:    false,
			wantSub:   []string{"unparseable target"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, reason := APIBuildComparable(tc.namespace, tc.target)
			if ok != tc.wantOK {
				t.Fatalf("APIBuildComparable(%q, %q) ok = %v, want %v (reason %q)", tc.namespace, tc.target, ok, tc.wantOK, reason)
			}
			if tc.wantOK && reason != "" {
				t.Fatalf("expected empty reason on match, got %q", reason)
			}
			for _, sub := range tc.wantSub {
				if !strings.Contains(reason, sub) {
					t.Fatalf("reason %q missing %q", reason, sub)
				}
			}
		})
	}
}
