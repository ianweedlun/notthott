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

// eventLoopParams reports the looping recurrence of a client Holiday row.
// Measured against the pinned 1.60.1.71619 export (and the 71542 export):
// Looping=1 rows are exactly {1840, 1841, 1842}, the same set carrying
// Duration_1 > 0. The client calendar labels each occurrence on its START and
// END day (Blizzard_Calendar.lua ShouldDisplayEventOnCalendar hides ONGOING
// days); the December 2026 client screenshot matches anchor + k*step with
// span = Duration_0 (168h = 7 days) and step = Duration_0 + Duration_1
// (168 + 336 = 504h = 21 days). Duration_1 is the gap after an occurrence,
// not the cycle length.
func eventLoopParams(rec EventRecord) (spanHours, stepHours int64, ok bool) {
	looping, lok := holidayIntField(rec, "looping")
	if !lok || looping == 0 {
		return 0, 0, false
	}
	d0, ok0 := holidayIntField(rec, "duration")
	d1, ok1 := holidayIntField(rec, "duration_1")
	if !ok0 || !ok1 || d0 <= 0 || d1 <= 0 {
		return 0, 0, false
	}
	return d0, d0 + d1, true
}

// holidayIntField reads an integer-valued statement property off a record.
func holidayIntField(rec EventRecord, prop string) (int64, bool) {
	for _, r := range rec.Fields {
		if r.Property != prop {
			continue
		}
		if v, ok := jsonInt(r.ValueJSON); ok {
			return v, true
		}
	}
	return 0, false
}

func monthDayLabel(t time.Time) string {
	return fmt.Sprintf("%s %d", time.Month(t.Month()).String()[:3], t.Day())
}

// occurrenceRangeLabel renders one expanded looping occurrence, e.g.
// "Dec 1, 08:00 – Dec 8, 08:00". Years are added when the end crosses a year.
func occurrenceRangeLabel(st, end time.Time) string {
	if st.Year() == end.Year() {
		return fmt.Sprintf("%s %d, %02d:%02d – %s %d, %02d:%02d",
			time.Month(st.Month()).String()[:3], st.Day(), st.Hour(), st.Minute(),
			time.Month(end.Month()).String()[:3], end.Day(), end.Hour(), end.Minute())
	}
	return fmt.Sprintf("%s %d, %d, %02d:%02d – %s %d, %d, %02d:%02d",
		time.Month(st.Month()).String()[:3], st.Day(), st.Year(), st.Hour(), st.Minute(),
		time.Month(end.Month()).String()[:3], end.Day(), end.Year(), end.Hour(), end.Minute())
}

// unlistedHolidaySpan explains an internal no-title Holiday row in plain
// English for the closed "Unlisted internal calendar records" drawer, paired
// with raw client field lines that stay inside a nested <details>. It never
// invents a date for sentinel placeholders.
func unlistedHolidaySpan(rec EventRecord) (string, []string) {
	raws, present := eventDates(rec)
	durHours := eventDurationHours(rec)
	durLbl := durationSpanLabel(durHours)

	var rawLines []string
	rawLines = append(rawLines, holidayScheduleDetailLines(raws, present)...)
	rawLines = append(rawLines, fmt.Sprintf("Holidays.Duration_0: %d hours", durHours))
	if rec.FlagsSet {
		rawLines = append(rawLines, "Flags: "+decodeHolidayFlags(rec.Flags))
	}

	var first *DecodedHolidayDate
	sentinels := 0
	if present {
		for _, r := range raws {
			if r == 0 || r > math.MaxUint32 {
				continue
			}
			raw := uint32(r)
			if d, ok := DecodeHolidayDate(raw); ok {
				if first == nil {
					dd := d
					first = &dd
				}
			} else if IsHolidayDateSentinel(raw) {
				sentinels++
			}
		}
	}
	if first == nil {
		if sentinels > 0 {
			return unnamedNoDateNote, rawLines
		}
		return "No calendar dates in client data", rawLines
	}
	baseYear := 2000
	if !first.Recurring {
		baseYear = first.Year
	}
	st := time.Date(baseYear, time.Month(first.Month), first.Day, first.Hour, first.Minute, 0, 0, time.UTC)
	if durHours <= 0 {
		if first.Recurring {
			return fmt.Sprintf("%s each year (no duration, no client title)", monthDayLabel(st)), rawLines
		}
		return fmt.Sprintf("%s, %d (no duration, no client title)", monthDayLabel(st), baseYear), rawLines
	}
	end := st.Add(time.Duration(durHours) * time.Hour)
	if first.Recurring {
		if monthDayLabel(st) == monthDayLabel(end) {
			return fmt.Sprintf("%s each year (%s, no client title)", monthDayLabel(st), durLbl), rawLines
		}
		return fmt.Sprintf("%s – %s each year (%s, no client title)", monthDayLabel(st), monthDayLabel(end), durLbl), rawLines
	}
	if st.Year() == end.Year() {
		if monthDayLabel(st) == monthDayLabel(end) {
			return fmt.Sprintf("%s, %d (%s, no client title)", monthDayLabel(st), st.Year(), durLbl), rawLines
		}
		return fmt.Sprintf("%s – %s, %d (%s, no client title)", monthDayLabel(st), monthDayLabel(end), st.Year(), durLbl), rawLines
	}
	return fmt.Sprintf("%s, %d – %s, %d (%s, no client title)", monthDayLabel(st), st.Year(), monthDayLabel(end), end.Year(), durLbl), rawLines
}

const (
	stranglethornSentinelNote = "Weekly tournament — exact recurring dates are not listed in the client calendar table"
	genericSentinelNote       = "Exact recurring dates are not listed in the client calendar table"
	unnamedNoDateNote         = "No calendar date in client data"
)

// eventSentinelOnly reports a Holiday row whose only nonzero date slots are
// client sentinel placeholders (month=16/day=64): no real date is decodable.
func eventSentinelOnly(rec EventRecord) bool {
	dates, present := eventDates(rec)
	if !present {
		return false
	}
	anySentinel := false
	for _, r := range dates {
		if r == 0 || r > math.MaxUint32 {
			continue
		}
		raw := uint32(r)
		if _, ok := DecodeHolidayDate(raw); ok {
			return false
		}
		if IsHolidayDateSentinel(raw) {
			anySentinel = true
		}
	}
	return anySentinel
}

// sentinelEventNote is the plain player-facing explanation for a named event
// whose client date slot is only a sentinel placeholder (never a fabricated
// recurring day).
func sentinelEventNote(rec EventRecord) string {
	if rec.ID == "301" {
		return stranglethornSentinelNote
	}
	return genericSentinelNote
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
