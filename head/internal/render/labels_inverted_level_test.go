package render

import "testing"

func TestFormatNPCLevelDisplayInverted(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"[51, 50]", "50-51", true},
		{"[51,50]", "50-51", true},
		{"[12, 8]", "8-12", true},
		{"[12,8]", "8-12", true},
		{"[-2, -5]", "", false},
		{"[0, 5]", "", false},
		{"[5, 0]", "", false},
		{"[-5, 5]", "", false},
		{"[8, 12]", "8-12", true},
		{"[55, 55]", "55", true},
	}
	for _, tc := range cases {
		got, ok := FormatNPCLevelDisplay(tc.raw)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("FormatNPCLevelDisplay(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}
