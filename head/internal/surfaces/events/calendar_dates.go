package events

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"
)

// eventDates reads the already-loaded packed `dates` property array off a record.
func eventDates(rec EventRecord) ([]uint64, bool) {
	for _, r := range rec.Fields {
		if r.Property != "dates" {
			continue
		}
		var arr []uint64
		if err := json.Unmarshal([]byte(r.ValueJSON), &arr); err == nil {
			return arr, true
		}
	}
	return nil, false
}

const (
	holidayClientBuild = "1.60.1.71619"
	// holidayDateDisclosure is the exact client-field disclosure for the provenance drawer.
	holidayDateDisclosure = "Decoded from client Holidays.Date_* (static DBC start dates; year bits = 31 mean every year). Live/current-year server-computed dates and realm calendar offsets are not held."
	// holidayDateVisibleDisclosure carries the same meaning without underscores in <main>.
	holidayDateVisibleDisclosure = "Decoded from client Holidays date fields (static DBC start dates; year bits = 31 mean every year). Live/current-year server-computed dates and realm calendar offsets are not held."
	sentinelScheduleNote         = "no scheduled date (client sentinel)"
)

// DecodedHolidayDate is a packed client Holidays Date_k value decoded into its
// calendar components. Year is 0 (and Recurring is true) when year bits = 31.
type DecodedHolidayDate struct {
	Raw       uint32
	Recurring bool
	Year      int
	Month     int
	Day       int
	Hour      int
	Minute    int
}

// IsHolidayDateSentinel reports the client month=16 / day=64 placeholder marker.
func IsHolidayDateSentinel(raw uint32) bool {
	if raw == 0 {
		return false
	}
	return (raw>>20)&0x0F == 0x0F || (raw>>14)&0x3F == 0x3F
}

// DecodeHolidayDate decodes one packed uint32 from client Holidays.Date_0..25.
// Zero (unfilled slot), sentinel placeholders, and out-of-range clock/calendar
// values return ok=false. The day-of-week bit field is intentionally ignored.
func DecodeHolidayDate(raw uint32) (DecodedHolidayDate, bool) {
	if raw == 0 || IsHolidayDateSentinel(raw) {
		return DecodedHolidayDate{}, false
	}
	minute := int(raw & 0x3F)
	hour := int((raw >> 6) & 0x1F)
	month := int((raw>>20)&0x0F) + 1
	day := int((raw>>14)&0x3F) + 1
	year0 := int((raw >> 24) & 0x1F)
	if month < 1 || month > 12 || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return DecodedHolidayDate{}, false
	}
	out := DecodedHolidayDate{Raw: raw, Month: month, Day: day, Hour: hour, Minute: minute}
	if year0 == 31 {
		// Validate month/day shape in leap year 2000 (permits Feb 29 recurrence).
		chk := time.Date(2000, time.Month(month), day, hour, minute, 0, 0, time.UTC)
		if chk.Month() != time.Month(month) || chk.Day() != day {
			return DecodedHolidayDate{}, false
		}
		out.Recurring = true
		return out, true
	}
	year := 2000 + year0
	if year < 2000 || year > 2030 {
		return DecodedHolidayDate{}, false
	}
	chk := time.Date(year, time.Month(month), day, hour, minute, 0, 0, time.UTC)
	if chk.Year() != year || chk.Month() != time.Month(month) || chk.Day() != day {
		return DecodedHolidayDate{}, false
	}
	out.Year = year
	return out, true
}

// Label renders a recurring date without a Gregorian year, or an exact ISO-like
// local date-time for concrete DBC years.
func (d DecodedHolidayDate) Label() string {
	if d.Recurring {
		return fmt.Sprintf("Every year, %s %02d %02d:%02d", time.Month(d.Month).String()[:3], d.Day, d.Hour, d.Minute)
	}
	return fmt.Sprintf("%04d-%02d-%02d %02d:%02d", d.Year, d.Month, d.Day, d.Hour, d.Minute)
}

// holidayScheduleSummary formats the first three decoded dates for a browse row.
func holidayScheduleSummary(raws []uint64, present bool) (string, int) {
	if !present {
		return "schedule dates not recorded", 0
	}
	var labels []string
	sentinels := 0
	for _, r := range raws {
		if r == 0 || r > math.MaxUint32 {
			continue
		}
		raw := uint32(r)
		if d, ok := DecodeHolidayDate(raw); ok {
			labels = append(labels, d.Label())
		} else if IsHolidayDateSentinel(raw) {
			sentinels++
		}
	}
	if len(labels) == 0 {
		if sentinels > 0 {
			return sentinelScheduleNote, 0
		}
		return "no nonzero schedule dates recorded", 0
	}
	shown := len(labels)
	if shown > 3 {
		shown = 3
	}
	return strings.Join(labels[:shown], "; "), len(labels) - shown
}

// holidayScheduleDetailLines pairs every decoded schedule date with its raw integer.
func holidayScheduleDetailLines(raws []uint64, present bool) []string {
	if !present {
		return nil
	}
	var lines []string
	for _, r := range raws {
		if r == 0 || r > math.MaxUint32 {
			continue
		}
		raw := uint32(r)
		if d, ok := DecodeHolidayDate(raw); ok {
			lines = append(lines, fmt.Sprintf("%s (raw %d)", d.Label(), raw))
		} else if IsHolidayDateSentinel(raw) {
			lines = append(lines, fmt.Sprintf("%s (raw %d)", sentinelScheduleNote, raw))
		} else {
			lines = append(lines, fmt.Sprintf("unrecognized packed schedule value (raw %d)", raw))
		}
	}
	return lines
}
