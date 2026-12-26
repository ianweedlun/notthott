package apiv1

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestFriendLabelsQuestAdditiveFields(t *testing.T) {
	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "5", Property: "title", ValueJSON: `"A Quest"`},
		{Kind: "quest", EntityID: "5", Property: "classes", ValueJSON: `0`},
		{Kind: "quest", EntityID: "5", Property: "races", ValueJSON: `"4294967373"`},
	}
	fields, missing, gaps := normalizeRecordFields("quest", rows)

	if got := fields["classes"]; !reflect.DeepEqual(got, float64(0)) {
		t.Errorf("raw fields[classes] = %#v, want float64(0)", got)
	}
	if got := fields["races"]; !reflect.DeepEqual(got, "4294967373") {
		t.Errorf("raw fields[races] = %#v, want %q", got, "4294967373")
	}
	if _, ok := fields["classes_text"]; ok {
		t.Errorf("classes_text present for classes=0: %#v", fields["classes_text"])
	}
	if got := fields["races_text"]; got != "Human, Dwarf, Night Elf, Gnome" {
		t.Errorf("fields[races_text] = %#v, want %q", got, "Human, Dwarf, Night Elf, Gnome")
	}
	if len(missing) != 0 {
		t.Errorf("missing changed unexpectedly: %#v", missing)
	}
	if !reflect.DeepEqual(gaps, []string(nil)) {
		t.Errorf("gaps = %#v, want nil", gaps)
	}

	// Numeric string form (JSON number) also decodes to Warlock and preserves raw type.
	rows[1].ValueJSON = `256`
	rows[2].ValueJSON = `4294967373`
	fields, _, _ = normalizeRecordFields("quest", rows)
	if got := fields["classes"]; !reflect.DeepEqual(got, float64(256)) {
		t.Errorf("raw fields[classes] numeric = %#v, want float64(256)", got)
	}
	if got := fields["classes_text"]; got != "Warlock" {
		t.Errorf("fields[classes_text] = %#v, want Warlock", got)
	}
	if got := fields["races_text"]; got != "Human, Dwarf, Night Elf, Gnome" {
		t.Errorf("numeric fields[races_text] = %#v, want Human, Dwarf, Night Elf, Gnome", got)
	}
}

func TestFriendLabelsNPCLevelDisplay(t *testing.T) {
	rows := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "1252", Property: "name", ValueJSON: `"Kobold"`},
		{Kind: "npc", EntityID: "1252", Property: "level", ValueJSON: `[8,12]`},
	}
	fields, _, _ := normalizeRecordFields("npc", rows)
	rawJSON, err := json.Marshal(fields["level"])
	if err != nil || string(rawJSON) != `[8,12]` {
		t.Errorf("raw fields[level] JSON = %s (%v), want [8,12]", rawJSON, err)
	}
	if got := fields["level_display"]; got != "8-12" {
		t.Errorf("fields[level_display] = %#v, want %q", got, "8-12")
	}

	rows[1].ValueJSON = `[55,55]`
	fields, _, _ = normalizeRecordFields("npc", rows)
	if got := fields["level_display"]; got != "55" {
		t.Errorf("point fields[level_display] = %#v, want %q", got, "55")
	}

	rows[1].ValueJSON = `"weird"`
	fields, _, _ = normalizeRecordFields("npc", rows)
	if _, ok := fields["level_display"]; ok {
		t.Errorf("level_display set on unparseable level: %#v", fields["level_display"])
	}
	if got := fields["level"]; got != "weird" {
		t.Errorf("raw fallback fields[level] = %#v, want %q", got, "weird")
	}
}
