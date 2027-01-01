package main

import "testing"

func TestAllowWriteInterlock(t *testing.T) {
	cases := []struct {
		name         string
		db           string
		apply, allow bool
		confirm      string
		wantErr      bool
	}{
		{"dry-run scratch", "orch_test_x", false, false, "", false},
		{"apply scratch", "orch_test_x", true, false, "", false},
		{"apply prod no flags", prodDBName, true, false, "", true},
		{"apply prod allow only", prodDBName, true, true, "", true},
		{"apply prod confirm only", prodDBName, true, false, prodDBName, true},
		{"apply prod wrong confirm", prodDBName, true, true, "oracle_v3", true},
		{"apply prod both flags", prodDBName, true, true, prodDBName, false},
		{"dry-run prod no flags", prodDBName, false, false, "", false},
		{"dry-run prod both flags", prodDBName, false, true, prodDBName, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := AllowWrite(tc.db, tc.apply, tc.allow, tc.confirm)
			if (err != nil) != tc.wantErr {
				t.Errorf("AllowWrite(%q,%v,%v,%q) err=%v wantErr=%v", tc.db, tc.apply, tc.allow, tc.confirm, err, tc.wantErr)
			}
		})
	}
}
