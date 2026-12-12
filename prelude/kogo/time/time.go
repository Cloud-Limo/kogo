// Package time is the Go behind Kogo's package kogo.time, in
// prelude/time.kg. Its types are small ones of our own: Go's time
// value carries a location and a monotonic reading, which break
// comparison by value.
package time

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	gotime "time"
	"unicode/utf16"

	"github.com/jackc/pgx/v5/pgtype"
)

// A Clock gives the time. A program is handed one: SystemClock in
// use, FixedClock in a test.
type Clock struct{ now func() Instant }

func SystemClock() Clock {
	return Clock{func() Instant { t := gotime.Now(); return Instant{t.Unix(), int32(t.Nanosecond())} }}
}

func FixedClock(at Instant) Clock { return Clock{func() Instant { return at }} }

// An Instant is a moment: seconds since 1970 in UTC, and the
// nanoseconds past that second.
type Instant struct {
	Seconds int64
	Nanos   int32
}

func (i Instant) utc() gotime.Time { return gotime.Unix(i.Seconds, int64(i.Nanos)).UTC() }
func (i Instant) String() string {
	t := i.utc()
	return year(t.Year()) + t.Format("-01-02T15:04:05") + fraction(i.Nanos) + "Z"
}

// year writes a year as java.time does: four digits at least, with a
// sign before a negative one and before one of five digits or more.
func year(y int) string {
	switch {
	case y > 9999:
		return "+" + strconv.Itoa(y)
	case y < 0:
		return fmt.Sprintf("-%04d", -y)
	}
	return fmt.Sprintf("%04d", y)
}

// fraction writes the nanoseconds of a second as java.time does: in
// groups of three digits, as many as are needed.
func fraction(nanos int32) string {
	switch {
	case nanos == 0:
		return ""
	case nanos%1e6 == 0:
		return fmt.Sprintf(".%03d", nanos/1e6)
	case nanos%1e3 == 0:
		return fmt.Sprintf(".%06d", nanos/1e3)
	}
	return fmt.Sprintf(".%09d", nanos)
}

type LocalDate struct{ Year, Month, Day int32 }

func (d LocalDate) epochDay() int64 {
	return gotime.Date(int(d.Year), gotime.Month(d.Month), int(d.Day), 0, 0, 0, 0, gotime.UTC).Unix() / 86400
}

func (d LocalDate) String() string {
	return fmt.Sprintf("%s-%02d-%02d", year(int(d.Year)), d.Month, d.Day)
}

// A LocalTime is a time of day: the nanoseconds since midnight.
type LocalTime struct{ NanoOfDay int64 }

// String is java.time's text: seconds are left out when they are zero.
func (t LocalTime) String() string {
	s, nanos := t.NanoOfDay/1e9, int32(t.NanoOfDay%1e9)
	text := fmt.Sprintf("%02d:%02d", s/3600, s/60%60)
	if s%60 != 0 || nanos != 0 {
		text += fmt.Sprintf(":%02d", s%60) + fraction(nanos)
	}
	return text
}

// The texts the wire reads (spec/15-operations.md 15.4): a date as YYYY-MM-DD, four
// digits of year, and a time as java.time's LocalTime.parse reads one,
// HH:mm, HH:mm:ss or HH:mm:ss and a fraction of up to nine digits.
// Each field is checked here: a pattern lets 2026-02-30 and 24:00 by.
var dateText = regexp.MustCompile(`^([0-9]{4})-([0-9]{2})-([0-9]{2})$`)
var timeText = regexp.MustCompile(`^([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\.([0-9]{0,9}))?)?$`)

// ReadLocalDate gives the day s names, or false where s is no day of
// that form, as 2026-02-30 and 2026-2-3 are. A signed or longer year,
// which LocalDate.parse reads, is outside the form: so every date read
// is one Postgres holds.
func ReadLocalDate(s string) (LocalDate, bool) {
	m := dateText.FindStringSubmatch(s)
	if m == nil {
		return LocalDate{}, false
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	d, _ := strconv.Atoi(m[3])
	if mo < 1 || mo > 12 || d < 1 || gotime.Date(y, gotime.Month(mo), d, 0, 0, 0, 0, gotime.UTC).Day() != d {
		return LocalDate{}, false
	}
	return LocalDate{int32(y), int32(mo), int32(d)}, true
}

// ReadLocalTime gives the time of day s names, or false where s is
// none, as 24:00 and 10:60 are.
func ReadLocalTime(s string) (LocalTime, bool) {
	m := timeText.FindStringSubmatch(s)
	if m == nil {
		return LocalTime{}, false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	sec, _ := strconv.Atoi(m[3]) // 0 where there is none
	nanos, _ := strconv.Atoi((m[4] + "000000000")[:9])
	if h > 23 || mi > 59 || sec > 59 {
		return LocalTime{}, false
	}
	return LocalTime{(int64(h*3600+mi*60+sec))*1e9 + int64(nanos)}, true
}

// A Duration is a length of time: seconds, and the nanoseconds past
// that second, from 0 up, as java.time holds one.
type Duration struct {
	Seconds int64
	Nanos   int32
}

// String is java.time's text, PT8H6M12.345S: each part has the sign
// of the whole, and a part that is zero is left out.
func (d Duration) String() string {
	secs, nanos := d.Seconds, int64(d.Nanos)
	if secs < 0 && nanos > 0 {
		secs, nanos = secs+1, nanos-1e9
	}
	text := "PT"
	if h := secs / 3600; h != 0 {
		text += fmt.Sprintf("%dH", h)
	}
	if m := secs % 3600 / 60; m != 0 {
		text += fmt.Sprintf("%dM", m)
	}
	if s := secs % 60; s != 0 || nanos != 0 || text == "PT" {
		if s == 0 && nanos < 0 {
			text += "-"
		}
		text += strconv.FormatInt(s, 10)
		if nanos != 0 { // the digits, exactly: a float64 rounds them
			text += "." + strings.TrimRight(fmt.Sprintf("%09d", max(nanos, -nanos)), "0")
		}
		text += "S"
	}
	return text
}

// To and from Postgres (spec.md 10.4), which keeps microseconds: an
// Instant is a timestamptz, a LocalDate a date, a LocalTime a time
// and a Duration an interval. Postgres's infinity is none of them,
// and an interval with months has no length: each is an error, as a
// null is, which the caller panics with, and so is a time of 24:00,
// which Postgres holds and a LocalTime does not. An interval's day is
// 24 hours, and a Duration is sent as microseconds alone: one too long
// for an int64 of them is an error too. So is an Instant or a
// LocalDate past what Postgres holds, which the driver's microseconds
// or days would wrap round to another time.

func (i *Instant) ScanTimestamptz(v pgtype.Timestamptz) error {
	if !v.Valid || v.InfinityModifier != pgtype.Finite {
		return errors.New("null or infinity is not an Instant")
	}
	*i = Instant{v.Time.Unix(), int32(v.Time.Nanosecond())}
	return nil
}

// Postgres's range of a timestamptz, in seconds since 1970, and of a
// date, in days: from -4713-11-24 to the first it does not hold,
// +294277-01-01 and +5874898-01-01.
const pgMinSecond, pgEndSecond, pgMinDay, pgEndDay = -210866803200, 9224318016000, -2440588, 2145042906

func (i Instant) TimestamptzValue() (pgtype.Timestamptz, error) {
	if i.Seconds < pgMinSecond || i.Seconds >= pgEndSecond {
		return pgtype.Timestamptz{}, fmt.Errorf("%s is outside a timestamptz's range, -4713-11-24 to +294276-12-31", i)
	}
	return pgtype.Timestamptz{Time: i.utc(), Valid: true}, nil
}

func (d *LocalDate) ScanDate(v pgtype.Date) error {
	if !v.Valid || v.InfinityModifier != pgtype.Finite {
		return errors.New("null or infinity is not a LocalDate")
	}
	y, m, day := v.Time.Date()
	*d = LocalDate{int32(y), int32(m), int32(day)}
	return nil
}

func (d LocalDate) DateValue() (pgtype.Date, error) {
	t := gotime.Date(int(d.Year), gotime.Month(d.Month), int(d.Day), 0, 0, 0, 0, gotime.UTC)
	if day := t.Unix() / 86400; day < pgMinDay || day >= pgEndDay {
		return pgtype.Date{}, fmt.Errorf("%s is outside a date's range, -4713-11-24 to +5874897-12-31", d)
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func (t *LocalTime) ScanTime(v pgtype.Time) error {
	if !v.Valid || v.Microseconds >= 86400e6 {
		return errors.New("null or 24:00 is not a LocalTime")
	}
	*t = LocalTime{v.Microseconds * 1000}
	return nil
}

func (t LocalTime) TimeValue() (pgtype.Time, error) {
	return pgtype.Time{Microseconds: t.NanoOfDay / 1000, Valid: true}, nil
}

func (d *Duration) ScanInterval(v pgtype.Interval) error {
	if !v.Valid || v.Months != 0 {
		return errors.New("null, or an interval with months, is not a Duration")
	}
	secs, micros := v.Microseconds/1e6, v.Microseconds%1e6
	if micros < 0 {
		secs, micros = secs-1, micros+1e6
	}
	*d = Duration{int64(v.Days)*86400 + secs, int32(micros * 1000)}
	return nil
}

func (d Duration) IntervalValue() (pgtype.Interval, error) {
	if d.Seconds > (math.MaxInt64-int64(d.Nanos)/1000)/1_000_000 || d.Seconds < math.MinInt64/1_000_000 {
		return pgtype.Interval{}, fmt.Errorf("%s is too long for an interval", d)
	}
	return pgtype.Interval{Microseconds: d.Seconds*1e6 + int64(d.Nanos)/1000, Valid: true}, nil
}

// A ZoneId is a region of the tz database, as java.time's ZoneId.of
// names it. Offset IDs are outside Kogo's subset (prelude/time.kg).
type ZoneId struct {
	Name string
	loc  *gotime.Location
}

func (z ZoneId) String() string { return z.Name }

// ZoneId_Of is ZoneId.of(id) for a region name, with java.time's
// messages for an unknown or malformed one. An offset ID, which
// java.time reads, panics with Kogo's limit instead.
func ZoneId_Of(id string) ZoneId {
	if offsetID.MatchString(id) {
		panic("ZoneId.of takes a region name, such as Australia/Melbourne; offsets are not supported (prelude/time.kg)")
	}
	if len(utf16.Encode([]rune(id))) <= 1 {
		panic("Invalid ID for ZoneOffset, invalid format: " + id)
	}
	if id == "UT" { // java.time's alias of UTC, which the tz database lacks
		return ZoneId{id, gotime.UTC}
	}
	if !regionID.MatchString(id) {
		panic("Invalid ID for region-based ZoneId, invalid format: " + id)
	}
	loc, err := gotime.LoadLocation(id)
	if err != nil || notJava[id] || strings.HasPrefix(id, "posix/") || strings.HasPrefix(id, "right/") {
		panic("Unknown time-zone ID: " + id)
	}
	return ZoneId{id, loc}
}

// offsetID is java.time's rule for an ID that ZoneId.of reads as an
// offset: Z, a sign, or UTC, GMT or UT and then a sign.
var offsetID = regexp.MustCompile(`^(Z$|[+-]|(UTC|GMT|UT)[+-])`)

var regionID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9~/._+-]+$`)

// notJava are the names Go loads, from the host or time/tzdata, that
// java.time's tz database lacks.
var notJava = map[string]bool{"EST": true, "HST": true, "MST": true, "ROC": true, "Factory": true, "posixrules": true, "localtime": true, "Local": true}

type ZonedDateTime struct {
	Instant Instant
	Zone    ZoneId
}

func (z ZonedDateTime) local() gotime.Time { return z.Instant.utc().In(z.Zone.loc) }

// String is java.time's text: seconds are left out when they are zero,
// and so are the offset's.
func (z ZonedDateTime) String() string {
	t, layout := z.local(), "-01-02T15:04"
	if t.Second() != 0 || z.Instant.Nanos != 0 {
		layout += ":05"
	}
	text := year(t.Year()) + t.Format(layout) + fraction(z.Instant.Nanos)
	_, secs := t.Zone()
	return text + offsetText(secs) + "[" + z.Zone.Name + "]"
}

// offsetText writes an offset from UTC as java.time does: Z for none,
// and the seconds only where there are some, as in local mean time.
func offsetText(secs int) string {
	if secs == 0 {
		return "Z"
	}
	sign := "+"
	if secs < 0 {
		sign, secs = "-", -secs
	}
	s := fmt.Sprintf("%s%02d:%02d", sign, secs/3600, secs/60%60)
	if secs%60 != 0 {
		s += fmt.Sprintf(":%02d", secs%60)
	}
	return s
}

func Clock_Now(this Clock) Instant                       { return this.now() }
func ZonedDateTime_ToInstant(this ZonedDateTime) Instant { return this.Instant }

// The days since 1970-01-01 of java.time's first and last LocalDate,
// in years -999999999 and 999999999.
const minEpochDay, maxEpochDay = -365243219162, 365241780471

func checkEpochDay(day int64) {
	if day < minEpochDay || day > maxEpochDay {
		panic(fmt.Sprintf("Invalid value for EpochDay (valid values %d - %d): %d", minEpochDay, maxEpochDay, day))
	}
}

// LocalDate_MinusDays is plusDays of the negation, as java.time's,
// which subtracts Long.MIN_VALUE in two steps.
func LocalDate_MinusDays(this LocalDate, daysToSubtract int64) LocalDate {
	if daysToSubtract == math.MinInt64 {
		return LocalDate_PlusDays(LocalDate_PlusDays(this, math.MaxInt64), 1)
	}
	return LocalDate_PlusDays(this, -daysToSubtract)
}

func LocalDate_ToEpochDay(this LocalDate) int64 { return this.epochDay() }

// Instant_AtZone panics, as java.time's does, where the date in zone
// is past a LocalDate's range.
func Instant_AtZone(this Instant, zone ZoneId) ZonedDateTime {
	_, offset := this.utc().In(zone.loc).Zone()
	local := this.Seconds + int64(offset)
	day := local / 86400
	if local%86400 < 0 {
		day--
	}
	checkEpochDay(day)
	return ZonedDateTime{this, zone}
}

// LocalDate_PlusDays counts across months and years, and panics past
// a LocalDate's range, as java.time's does: in December of its last
// year, a sum inside 59 days is a year past it.
func LocalDate_PlusDays(this LocalDate, daysToAdd int64) LocalDate {
	if dom := int64(this.Day) + daysToAdd; this.Year == 999999999 && this.Month == 12 && dom > 31 && dom <= 59 {
		panic("Invalid value for Year (valid values -999999999 - 999999999): 1000000000")
	}
	day := addExact(this.epochDay(), daysToAdd)
	checkEpochDay(day)
	y, m, d := gotime.Unix(day*86400, 0).UTC().Date()
	return LocalDate{int32(y), int32(m), int32(d)}
}

// ZonedDateTime_PlusSeconds adds to the moment and keeps the zone, so
// the offset is the zone's at the new moment. It takes java.time's
// steps, adding to the local date and time at the old offset, so that
// it panics where java.time's does, with its message.
func ZonedDateTime_PlusSeconds(this ZonedDateTime, seconds int64) ZonedDateTime {
	t := this.local()
	_, offset := t.Zone()
	days, nod := seconds/86400, seconds%86400*1e9+int64(t.Hour()*3600+t.Minute()*60+t.Second())*1e9+int64(t.Nanosecond())
	if nod < 0 {
		days, nod = days-1, nod+86400e9
	} else if nod >= 86400e9 {
		days, nod = days+1, nod-86400e9
	}
	day := LocalDate_PlusDays(ZonedDateTime_ToLocalDate(this), days).epochDay()
	return Instant_AtZone(Instant_OfEpochSecond(day*86400+nod/1e9-int64(offset), nod%1e9), this.Zone)
}

func ZonedDateTime_ToLocalDate(this ZonedDateTime) LocalDate {
	y, m, d := this.local().Date()
	return LocalDate{int32(y), int32(m), int32(d)}
}

// LocalDate_AtStartOfDay is the earliest time of the date in zone, as
// java.time's: where a change of offset skips midnight, the time the
// gap ends; where midnight comes twice, the first.
func LocalDate_AtStartOfDay(this LocalDate, zone ZoneId) ZonedDateTime {
	y, m, d := int(this.Year), gotime.Month(this.Month), int(this.Day)
	t := gotime.Date(y, m, d, 0, 0, 0, 0, zone.loc)
	if ty, tm, td := t.Date(); ty != y || tm != m || td != d {
		_, t = t.ZoneBounds()
	} else if start, _ := t.ZoneBounds(); !start.IsZero() {
		_, before := start.Add(-1).Zone()
		if p := gotime.Date(y, m, d, 0, 0, 0, 0, gotime.FixedZone("", before)); p.Before(start) {
			t = p
		}
	}
	return ZonedDateTime{Instant{t.Unix(), int32(t.Nanosecond())}, zone}
}

// java.time's range of an Instant, in seconds since 1970: the years
// -1000000000 and 1000000000.
const minSecond, maxSecond = -31557014167219200, 31556889864403199

// The arithmetic below is java.time's, step by step, so that it
// overflows where java.time's does and panics with its message.

func addExact(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b || b < 0 && a < math.MinInt64-b {
		panic("long overflow")
	}
	return a + b
}

// multiplyExact is java.time's Math.multiplyExact.
func multiplyExact(a, b int64) int64 {
	p := a * b
	if a != 0 && (p/a != b || a == -1 && b == math.MinInt64) {
		panic("long overflow")
	}
	return p
}

// floorDiv splits nanos into whole seconds and the nanoseconds past them.
func floorDiv(nanos int64) (int64, int64) {
	s, n := nanos/1e9, nanos%1e9
	if n < 0 {
		s, n = s-1, n+1e9
	}
	return s, n
}

func Instant_OfEpochSecond(epochSecond, nanoAdjustment int64) Instant {
	s, n := floorDiv(nanoAdjustment)
	if s = addExact(epochSecond, s); s < minSecond || s > maxSecond {
		panic("Instant exceeds minimum or maximum instant")
	}
	return Instant{s, int32(n)}
}

func Duration_OfSeconds(seconds, nanoAdjustment int64) Duration {
	s, n := floorDiv(nanoAdjustment)
	return Duration{addExact(seconds, s), int32(n)}
}

func Duration_OfDays(days int64) Duration { return Duration{multiplyExact(days, 86400), 0} }

func Duration_OfHours(hours int64) Duration { return Duration{multiplyExact(hours, 3600), 0} }

func Duration_OfMinutes(minutes int64) Duration { return Duration{multiplyExact(minutes, 60), 0} }

// Duration_Between is end less start, exactly: an Instant's seconds
// are too few to overflow.
func Duration_Between(startInclusive, endExclusive Instant) Duration {
	return Duration_OfSeconds(endExclusive.Seconds-startInclusive.Seconds, int64(endExclusive.Nanos-startInclusive.Nanos))
}

func Duration_Seconds(this Duration) int64 { return this.Seconds }

// Duration_ToMinutes is java.time's: the whole seconds over 60, toward
// zero, so a fraction below zero counts as its second's floor.
func Duration_ToMinutes(this Duration) int64 { return this.Seconds / 60 }

func Instant_IsBefore(this, other Instant) bool {
	return this.Seconds < other.Seconds || this.Seconds == other.Seconds && this.Nanos < other.Nanos
}

func Instant_IsAfter(this, other Instant) bool { return Instant_IsBefore(other, this) }

// Instant_CompareTo is java.time's: the seconds' order, or else the
// difference of the nanoseconds.
func Instant_CompareTo(this, other Instant) int32 {
	if c := cmp.Compare(this.Seconds, other.Seconds); c != 0 {
		return int32(c)
	}
	return this.Nanos - other.Nanos
}

// plus is java.time's Instant.plus(seconds, nanos).
func (i Instant) plus(seconds, nanos int64) Instant {
	if seconds == 0 && nanos == 0 {
		return i
	}
	return Instant_OfEpochSecond(addExact(addExact(i.Seconds, seconds), nanos/1e9), int64(i.Nanos)+nanos%1e9)
}

// Instant_Plus adds the seconds and then the nanoseconds, as java.time
// does, so a sum past the range part way through panics.
func Instant_Plus(this Instant, d Duration) Instant {
	return this.plus(d.Seconds, 0).plus(0, int64(d.Nanos))
}

func Instant_Minus(this Instant, d Duration) Instant {
	if d.Seconds == math.MinInt64 {
		this = this.plus(math.MaxInt64, 0).plus(1, 0)
	} else {
		this = this.plus(-d.Seconds, 0)
	}
	return this.plus(0, -int64(d.Nanos))
}

func LocalDate_Year(this LocalDate) int32       { return this.Year }
func LocalDate_MonthValue(this LocalDate) int32 { return this.Month }
func LocalDate_DayOfMonth(this LocalDate) int32 { return this.Day }

// ZonedDateTime_Hour and ZonedDateTime_Minute read the time in the
// zone, at the offset in force at the instant.
func ZonedDateTime_Hour(this ZonedDateTime) int32   { return int32(this.local().Hour()) }
func ZonedDateTime_Minute(this ZonedDateTime) int32 { return int32(this.local().Minute()) }

func Instant_EpochSecond(this Instant) int64 { return this.Seconds }

// Layout, Layout_LocalDate_String and
// Layout_LocalTime_String write a value by Go's reference layout, in
// English; kogo check has read the example (prelude/time.kg).
func Layout(at ZonedDateTime, example string) string {
	return at.local().Format(example)
}

func Layout_LocalDate_String(at LocalDate, example string) string {
	return gotime.Date(int(at.Year), gotime.Month(at.Month), int(at.Day), 0, 0, 0, 0, gotime.UTC).Format(example)
}

func Layout_LocalTime_String(at LocalTime, example string) string {
	return gotime.Date(2000, 1, 1, 0, 0, 0, 0, gotime.UTC).Add(gotime.Duration(at.NanoOfDay)).Format(example)
}

// Moment is moment(text), whose text kogo check has read already with
// this same call; it panics only on a text that never passed it.
func Moment(text string) Instant {
	t, err := gotime.Parse(gotime.RFC3339, text)
	if err != nil {
		panic(err.Error())
	}
	return Instant{t.Unix(), int32(t.Nanosecond())}
}

// DayOfWeek is prelude/time.kg's, written here as the emitter would
// write it.
type DayOfWeek string

const (
	DayOfWeek_MONDAY    DayOfWeek = "MONDAY"
	DayOfWeek_TUESDAY   DayOfWeek = "TUESDAY"
	DayOfWeek_WEDNESDAY DayOfWeek = "WEDNESDAY"
	DayOfWeek_THURSDAY  DayOfWeek = "THURSDAY"
	DayOfWeek_FRIDAY    DayOfWeek = "FRIDAY"
	DayOfWeek_SATURDAY  DayOfWeek = "SATURDAY"
	DayOfWeek_SUNDAY    DayOfWeek = "SUNDAY"
)

var DayOfWeek_entries = []DayOfWeek{DayOfWeek_MONDAY, DayOfWeek_TUESDAY, DayOfWeek_WEDNESDAY, DayOfWeek_THURSDAY, DayOfWeek_FRIDAY, DayOfWeek_SATURDAY, DayOfWeek_SUNDAY}

// DayOfWeek_Value is java.time's: 1 for Monday to 7 for Sunday.
func DayOfWeek_Value(this DayOfWeek) int32 { return int32(slices.Index(DayOfWeek_entries, this)) + 1 }

// LocalDate_DayOfWeek counts from 1970-01-01, a Thursday.
func LocalDate_DayOfWeek(this LocalDate) DayOfWeek {
	return DayOfWeek_entries[((this.epochDay()+3)%7+7)%7]
}

func ZonedDateTime_WithHour(this ZonedDateTime, hour int32) ZonedDateTime {
	return this.with(0, "HourOfDay", 23, hour)
}

func ZonedDateTime_WithMinute(this ZonedDateTime, minute int32) ZonedDateTime {
	return this.with(1, "MinuteOfHour", 59, minute)
}

func ZonedDateTime_WithSecond(this ZonedDateTime, second int32) ZonedDateTime {
	return this.with(2, "SecondOfMinute", 59, second)
}

func ZonedDateTime_WithNano(this ZonedDateTime, nanoOfSecond int32) ZonedDateTime {
	return this.with(3, "NanoOfSecond", 999999999, nanoOfSecond)
}

// with sets part i of the time of day, the hour, minute, second or
// nanosecond, to v, panicking with java.time's message where v is out
// of range. It finds the moment as java.time does, from the local date
// and time: at the old offset where that is still one of the zone's
// there, at the earlier of the two in an hour that comes twice, and
// moved on by the gap in an hour a change skips.
func (z ZonedDateTime) with(i int, field string, most, v int32) ZonedDateTime {
	if v < 0 || v > most {
		panic(fmt.Sprintf("Invalid value for %s (valid values 0 - %d): %d", field, most, v))
	}
	t := z.local()
	_, old := t.Zone()
	parts := [4]int64{int64(t.Hour()), int64(t.Minute()), int64(t.Second()), int64(t.Nanosecond())}
	parts[i] = int64(v)
	local := ZonedDateTime_ToLocalDate(z).epochDay()*86400 + parts[0]*3600 + parts[1]*60 + parts[2]
	offsetAt := func(second int64) int64 { _, o := gotime.Unix(second, 0).In(z.Zone.loc).Zone(); return int64(o) }
	// An offset is within 18 hours, so these are the offsets before
	// and after any change near the local time.
	before, after := offsetAt(local-18*3600), offsetAt(local+18*3600)
	offset := before // in a gap: the local time moved on by it
	for _, o := range []int64{after, before, int64(old)} {
		if offsetAt(local-o) == o {
			offset = o
		}
	}
	return ZonedDateTime{Instant{local - offset, int32(parts[3])}, z.Zone}
}

// LocalTime_Of, LocalTime_Hour and LocalTime_Minute are java.time's,
// with its messages out of range.
func LocalTime_Of(hour, minute int32) LocalTime {
	if hour < 0 || hour > 23 {
		panic(fmt.Sprintf("Invalid value for HourOfDay (valid values 0 - 23): %d", hour))
	}
	if minute < 0 || minute > 59 {
		panic(fmt.Sprintf("Invalid value for MinuteOfHour (valid values 0 - 59): %d", minute))
	}
	return LocalTime{int64(hour*3600+minute*60) * 1e9}
}

func LocalTime_Hour(this LocalTime) int32   { return int32(this.NanoOfDay / 3600e9) }
func LocalTime_Minute(this LocalTime) int32 { return int32(this.NanoOfDay / 60e9 % 60) }

// LocalDate_Parse and LocalTime_Parse read the wire's forms, and panic
// with the start of java.time's message, which goes on to say why.
func LocalDate_Parse(text string) LocalDate {
	d, ok := ReadLocalDate(text)
	if !ok {
		panic("Text '" + text + "' could not be parsed")
	}
	return d
}

func LocalTime_Parse(text string) LocalTime {
	t, ok := ReadLocalTime(text)
	if !ok {
		panic("Text '" + text + "' could not be parsed")
	}
	return t
}

// LocalDate_MinusYears is java.time's plusYears of the negation, whose
// sum wraps as Java's long does, and keeps the day where the month has
// it, or else takes the month's last.
func LocalDate_MinusYears(this LocalDate, yearsToSubtract int64) LocalDate {
	if yearsToSubtract == math.MinInt64 {
		yearsToSubtract = -math.MaxInt64 // java.time's first step, which panics
	}
	y := int64(this.Year) - yearsToSubtract
	if y < -999999999 || y > 999999999 {
		panic(fmt.Sprintf("Invalid value for Year (valid values -999999999 - 999999999): %d", y))
	}
	return LocalDate{int32(y), this.Month, min(this.Day, monthDays(int32(y), this.Month))}
}

// LocalDate_WithDayOfMonth panics with java.time's messages on a day
// the month lacks.
func LocalDate_WithDayOfMonth(this LocalDate, dayOfMonth int32) LocalDate {
	if dayOfMonth < 1 || dayOfMonth > 31 {
		panic(fmt.Sprintf("Invalid value for DayOfMonth (valid values 1 - 28/31): %d", dayOfMonth))
	}
	if dayOfMonth > monthDays(this.Year, this.Month) {
		month := gotime.Month(this.Month).String()
		if dayOfMonth == 29 {
			panic(fmt.Sprintf("Invalid date 'February 29' as '%d' is not a leap year", this.Year))
		}
		panic(fmt.Sprintf("Invalid date '%s %d'", strings.ToUpper(month), dayOfMonth))
	}
	return LocalDate{this.Year, this.Month, dayOfMonth}
}

// monthDays is the number of days in month of year.
func monthDays(year, month int32) int32 {
	return int32(gotime.Date(int(year), gotime.Month(month)+1, 0, 0, 0, 0, 0, gotime.UTC).Day())
}

// A TemporalAdjuster is one of java.time's two that Kogo has: the
// next or the previous day of the week, never today. Its fields are
// unexported, so == and its text panic (rt's isHandle): Kotlin compares
// an adjuster by identity and writes no text of its own.
type TemporalAdjuster struct {
	day  DayOfWeek
	next bool
}

func TemporalAdjusters_Next(dayOfWeek DayOfWeek) TemporalAdjuster {
	return TemporalAdjuster{dayOfWeek, true}
}

func TemporalAdjusters_Previous(dayOfWeek DayOfWeek) TemporalAdjuster {
	return TemporalAdjuster{dayOfWeek, false}
}

// LocalDate_With moves by java.time's steps, 1 to 7 days, through
// plusDays and minusDays, so it panics where theirs do.
func LocalDate_With(this LocalDate, adjuster TemporalAdjuster) LocalDate {
	diff := int64(DayOfWeek_Value(LocalDate_DayOfWeek(this)) - DayOfWeek_Value(adjuster.day))
	if !adjuster.next {
		diff = -diff
	}
	days := 7 - diff
	if diff < 0 {
		days = -diff
	}
	if adjuster.next {
		return LocalDate_PlusDays(this, days)
	}
	return LocalDate_MinusDays(this, days)
}
