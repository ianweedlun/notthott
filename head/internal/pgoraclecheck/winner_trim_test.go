package pgoraclecheck

import "testing"

func TestMaterializeWinnerValueTextNameOuterSpaceTrim(t *testing.T) {
	cases := []struct {
		name     string
		property string
		in       string
		want     string
	}{
		{
			name:     "leading ascii space bandage",
			property: "name",
			in:       `" Heavy Mageweave Bandage"`,
			want:     `"Heavy Mageweave Bandage"`,
		},
		{
			name:     "trailing ascii space faction",
			property: "name",
			in:       `"PLAYER, Tauren "`,
			want:     `"PLAYER, Tauren"`,
		},
		{
			name:     "both sides multiple spaces",
			property: "name",
			in:       `"  Padded Name  "`,
			want:     `"Padded Name"`,
		},
		{
			name:     "internal spaces preserved",
			property: "name",
			in:       `"  Two  Words  "`,
			want:     `"Two  Words"`,
		},
		{
			name:     "non-name title not trimmed",
			property: "title",
			in:       `" has space "`,
			want:     `" has space "`,
		},
		{
			name:     "non-name description not trimmed",
			property: "description",
			in:       `" has space "`,
			want:     `" has space "`,
		},
		{
			name:     "non-name uimap_name not trimmed",
			property: "uimap_name",
			in:       `" Zone Label "`,
			want:     `" Zone Label "`,
		},
		{
			name:     "name json null untouched",
			property: "name",
			in:       `null`,
			want:     `null`,
		},
		{
			name:     "name json number untouched",
			property: "name",
			in:       `42`,
			want:     `42`,
		},
		{
			name:     "name json array untouched",
			property: "name",
			in:       `[" spaced "]`,
			want:     `[" spaced "]`,
		},
		{
			name:     "name json object untouched",
			property: "name",
			in:       `{"text": " spaced "}`,
			want:     `{"text": " spaced "}`,
		},
		{
			name:     "name json bool untouched",
			property: "name",
			in:       `true`,
			want:     `true`,
		},
		{
			name:     "tab and newline not stripped by btrim parity",
			property: "name",
			in:       `" \tTabbed Name\n "`,
			want:     `"\tTabbed Name\n"`,
		},
		{
			name:     "non-ascii nbsp not stripped like pg btrim",
			property: "name",
			in:       "\" \u00a0NBSP Name\u00a0 \"",
			want:     `"\u00a0NBSP Name\u00a0"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := materializeWinnerValueText(tc.property, tc.in)
			if tc.name == "non-ascii nbsp not stripped like pg btrim" {
				// Compare decoded string: JSON encoder may emit raw UTF-8 for NBSP,
				// which is valid JSON; the semantic value must keep U+00A0.
				gv, gok := decodeWinnerValueJSON(got)
				wv, wok := decodeWinnerValueJSON(tc.want)
				gs, gsok := gv.(string)
				ws, wsok := wv.(string)
				if !gok || !wok || !gsok || !wsok || gs != ws || gs != "\u00a0NBSP Name\u00a0" {
					t.Fatalf("materializeWinnerValueText(%q, %s) = %s, want string %q", tc.property, tc.in, got, "\u00a0NBSP Name\u00a0")
				}
				return
			}
			gv, gok := decodeWinnerValueJSON(got)
			wv, wok := decodeWinnerValueJSON(tc.want)
			if !gok || !wok {
				t.Fatalf("invalid JSON: got %q ok=%v want %q ok=%v", got, gok, tc.want, wok)
			}
			gs, gsok := gv.(string)
			ws, wsok := wv.(string)
			if gsok && wsok {
				if gs != ws {
					t.Fatalf("materializeWinnerValueText(%q, %s) string = %q, want %q", tc.property, tc.in, gs, ws)
				}
				return
			}
			if got != tc.want {
				t.Fatalf("materializeWinnerValueText(%q, %s) = %s, want %s", tc.property, tc.in, got, tc.want)
			}
		})
	}
}

func TestWinnerMatValueMatchesParityHelper(t *testing.T) {
	if !winnerMatValueMatches("name", `"Heavy Mageweave Bandage"`, `"Heavy Mageweave Bandage"`) {
		t.Error("expected exact match to pass")
	}
	if winnerMatValueMatches("name", `"Heavy Mageweave Bandage"`, `" Heavy Mageweave Bandage"`) {
		t.Error("expected untrimmed mat string to fail parity after trim rule")
	}
	if !winnerMatValueMatches("title", `" has space "`, `" has space "`) {
		t.Error("expected non-name value with spaces to pass unchanged")
	}
}
