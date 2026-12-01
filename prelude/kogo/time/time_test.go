package time

import (
	"cmp"
	"context"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Cloud-Limo/kogo/rt"
)

const limit = "ZoneId.of takes a region name, such as Australia/Melbourne; offsets are not supported (prelude/time.kg)"

// A date is read in a named zone, and each type writes itself as
// java.time does.
func TestTime(t *testing.T) {
	at := Instant{Seconds: 1794753000, Nanos: 120_000_000} // 2026-11-15T14:30:00.120Z
	sydney := Instant_AtZone(Clock_Now(FixedClock(at)), ZoneId_Of("Australia/Sydney"))
	for _, c := range [][2]string{
		{rt.ToString(at), "2026-11-15T14:30:00.120Z"},
		{rt.ToString(Instant{Seconds: 1794753000}), "2026-11-15T14:30:00Z"},
		{rt.ToString(ZonedDateTime_ToLocalDate(sydney)), "2026-11-16"},
		{rt.ToString(sydney), "2026-11-16T01:30:00.120+11:00[Australia/Sydney]"},
		{rt.ToString(ZonedDateTime_ToInstant(sydney)), "2026-11-15T14:30:00.120Z"},
		{rt.ToString(Instant_AtZone(Instant{Seconds: 1794753000}, ZoneId_Of("UTC"))), "2026-11-15T14:30Z[UTC]"},
		{rt.ToString(LocalDate{Year: 987, Month: 1, Day: 2}), "0987-01-02"},
		// Years past four digits, or before year 0, and an offset in
		// seconds, as Java 21 writes them.
		{rt.ToString(LocalDate{Year: -1, Month: 1, Day: 2}), "-0001-01-02"},
		{rt.ToString(LocalDate{Year: 10000, Month: 1, Day: 2}) + " " + rt.ToString(LocalDate{Year: -10000, Month: 1, Day: 2}), "+10000-01-02 -10000-01-02"},
		{rt.ToString(Instant{Seconds: -62167219201, Nanos: 120_000_000}), "-0001-12-31T23:59:59.120Z"},
		{rt.ToString(LocalDate_AtStartOfDay(LocalDate{Year: -1, Month: 1, Day: 2}, sydney.Zone)), "-0001-01-02T00:00+10:04:52[Australia/Sydney]"},
		{rt.ToString(LocalDate_AtStartOfDay(LocalDate{Year: 10000, Month: 1, Day: 2}, sydney.Zone)), "+10000-01-02T00:00+11:00[Australia/Sydney]"},
		{rt.ToString(Instant_AtZone(Instant{Seconds: 1794753000}, ZoneId_Of("Etc/GMT+5"))), "2026-11-15T09:30-05:00[Etc/GMT+5]"},
		{rt.ToString(LocalDate_PlusDays(LocalDate{Year: 2028, Month: 2, Day: 28}, 1)), "2028-02-29"},
		{rt.ToString(LocalDate_PlusDays(LocalDate{Year: 2026, Month: 12, Day: 30}, 33)), "2027-02-01"},
		{rt.ToString(LocalDate_PlusDays(LocalDate{Year: 2026, Month: 3, Day: 1}, -1)), "2026-02-28"},
		{rt.ToString(Instant_AtZone(Instant{Seconds: 1794753000}, ZoneId_Of("UT"))), "2026-11-15T14:30Z[UT]"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %s, want %s", c[0], c[1])
		}
	}
	if !rt.Equal(ZoneId_Of("UTC"), ZoneId_Of("UTC")) || rt.Equal(at, Instant{Seconds: 1794753000}) {
		t.Error("two zones of one name are equal, and two instants a fraction apart are not")
	}
	if now := Clock_Now(SystemClock()); now.Seconds < at.Seconds-400_000_000 {
		t.Errorf("the system clock reads %v", now)
	}
	for id, want := range map[string]string{"Mars/Olympus": "Unknown time-zone ID: Mars/Olympus", "EST": "Unknown time-zone ID: EST",
		"Factory": "Unknown time-zone ID: Factory", "a b": "Invalid ID for region-based ZoneId, invalid format: a b",
		// Offset IDs are outside the subset (prelude/time.kg): Kogo refuses them.
		"Z": limit, "+05:30": limit, "-0930": limit, "GMT+1": limit, "UTC+10": limit, "UT-0": limit} {
		func() {
			defer func() {
				if got := recover(); got != want {
					t.Errorf("ZoneId.of(%q) panics with %v, want %s", id, got, want)
				}
			}()
			ZoneId_Of(id)
		}()
	}
}

// Each type writes itself by Go's layout, in the zone for a
// ZonedDateTime, where a date and a time fill only their own pieces.
func TestLayout(t *testing.T) {
	noon := Instant_AtZone(Instant{Seconds: 1795223100}, ZoneId_Of("Australia/Melbourne")) // 2026-11-21T01:05:00Z
	for _, c := range [][2]string{
		{Layout_ZonedDateTime_String(noon, "02 January 2006 - 03:04 pm"), "21 November 2026 - 12:05 pm"},
		{Layout_ZonedDateTime_String(noon, "Mon 2 Jan 06 15:04:05 PM MST -07:00 -0700 -07"), "Sat 21 Nov 26 12:05:00 PM AEDT +11:00 +1100 +11"},
		{Layout_LocalDate_String(ZonedDateTime_ToLocalDate(noon), "Monday, Jan 02"), "Saturday, Nov 21"},
		{Layout_LocalDate_String(LocalDate{Year: 2027, Month: 1, Day: 4}, "1/2/2006"), "1/4/2027"},
		{Layout_LocalTime_String(LocalTime{NanoOfDay: (21*3600 + 7*60 + 9) * 1e9}, "3:04:05 pm, 15:04"), "9:07:09 pm, 21:07"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

// plusDays reaches java.time's last and first dates and panics past
// them, never wrapping round to a wrong date.
func TestPlusDaysRange(t *testing.T) {
	last, first := LocalDate{999999999, 12, 31}, LocalDate{-999999999, 1, 1}
	if got := LocalDate_PlusDays(LocalDate{999999999, 12, 30}, 1); got != last {
		t.Errorf("the day before the last plus 1 is %v", got)
	}
	if got := LocalDate_PlusDays(LocalDate{-999999999, 1, 2}, -1); got != first {
		t.Errorf("the day after the first minus 1 is %v", got)
	}
	for _, c := range []struct {
		from LocalDate
		days int64
	}{{last, 1}, {first, -1}, {LocalDate{2026, 1, 1}, math.MaxInt64}, {LocalDate{2026, 1, 1}, math.MinInt64}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%v plus %d days does not panic", c.from, c.days)
				}
			}()
			LocalDate_PlusDays(c.from, c.days)
		}()
	}
}

// A day starts at its earliest time in the zone, as java.time's does,
// also where midnight is skipped or comes twice.
func TestAtStartOfDay(t *testing.T) {
	for _, c := range []struct {
		zone string
		day  LocalDate
		want string
	}{
		{"Australia/Sydney", LocalDate{2026, 11, 16}, "2026-11-16T00:00+11:00[Australia/Sydney]"},
		{"America/Santiago", LocalDate{2022, 9, 11}, "2022-09-11T01:00-03:00[America/Santiago]"},   // midnight skipped
		{"America/Sao_Paulo", LocalDate{2018, 11, 4}, "2018-11-04T01:00-02:00[America/Sao_Paulo]"}, // midnight skipped
		{"America/Havana", LocalDate{2022, 3, 13}, "2022-03-13T01:00-04:00[America/Havana]"},       // midnight skipped
		{"America/Havana", LocalDate{2022, 11, 6}, "2022-11-06T00:00-04:00[America/Havana]"},       // midnight twice
		{"Africa/Tunis", LocalDate{1977, 9, 24}, "1977-09-24T00:00+02:00[Africa/Tunis]"},           // midnight twice, Go takes the second
		{"UTC", LocalDate{1969, 12, 31}, "1969-12-31T00:00Z[UTC]"},
	} {
		if got := rt.ToString(LocalDate_AtStartOfDay(c.day, ZoneId_Of(c.zone))); got != c.want {
			t.Errorf("%v.atStartOfDay(%s) is %s, want %s", c.day, c.zone, got, c.want)
		}
	}
}

// The wire's texts (spec/15-operations.md 15.4): what reads is written back as
// java.time writes it, and a date outside YYYY-MM-DD, or a field past
// its range, does not read. mise run kotlin holds both to java.time.
func TestReadText(t *testing.T) {
	for _, c := range [][2]string{
		{"2026-11-27", "2026-11-27"}, {"2028-02-29", "2028-02-29"}, {"2000-02-29", "2000-02-29"}, {"0000-01-01", "0000-01-01"}, {"9999-12-31", "9999-12-31"},
		{"2027-02-29", ""}, {"1900-02-29", ""}, {"2026-02-30", ""}, {"2026-04-31", ""}, {"2026-13-01", ""}, {"2026-00-10", ""}, {"2026-01-00", ""},
		{"2026-2-3", ""}, {"+2026-02-03", ""}, {"-0001-01-01", ""}, {"+10000-01-01", ""}, {"10000-01-01", ""}, {"２026-01-01", ""}, {"2026-01-01 ", ""}, {"", ""},
	} {
		d, ok := ReadLocalDate(c[0])
		if got := rt.ToString(d); ok != (c[1] != "") || ok && got != c[1] {
			t.Errorf("the date %q reads as %s, %v; want %q", c[0], got, ok, c[1])
		}
	}
	for _, c := range [][2]string{
		{"10:30", "10:30"}, {"00:00", "00:00"}, {"10:30:00", "10:30"}, {"10:30:45", "10:30:45"}, {"10:30:45.", "10:30:45"}, {"10:30:45.1", "10:30:45.100"},
		{"10:30:45.0001", "10:30:45.000100"}, {"00:00:00.000000001", "00:00:00.000000001"}, {"23:59:59.999999999", "23:59:59.999999999"},
		{"24:00", ""}, {"10:60", ""}, {"23:59:60", ""}, {"9:30", ""}, {"10:3", ""}, {"10:30:", ""}, {"10:30.5", ""}, {"10:30:45,5", ""},
		{"10:30:45.1234567890", ""}, {" 10:30", ""}, {"10:30Z", ""}, {"１0:30", ""}, {"", ""},
	} {
		c2, ok := ReadLocalTime(c[0])
		if got := rt.ToString(c2); ok != (c[1] != "") || ok && got != c[1] {
			t.Errorf("the time %q reads as %s, %v; want %q", c[0], got, ok, c[1])
		}
	}
}

// A time and a length of time come from Postgres's microseconds and
// write themselves as java.time does. What Postgres holds and Kogo
// does not is an error: a null, infinity, an interval with months,
// 24:00; and so is a Duration too long to send.
func TestPostgres(t *testing.T) {
	var span Duration
	var clock LocalTime
	if span.ScanInterval(pgtype.Interval{Days: 1, Microseconds: -500_000, Valid: true}) != nil ||
		clock.ScanTime(pgtype.Time{Microseconds: 32_700_250_000, Valid: true}) != nil {
		t.Fatal("an interval or a time is not read")
	}
	for _, c := range [][2]string{
		{rt.ToString(span), "PT23H59M59.5S"},
		{rt.ToString(Duration{}), "PT0S"},
		{rt.ToString(Duration{Seconds: -90}), "PT-1M-30S"},
		{rt.ToString(Duration{Seconds: -3600, Nanos: 500_000_000}), "PT-59M-59.5S"},
		{rt.ToString(Duration{Seconds: 7200}), "PT2H"},
		{rt.ToString(Duration{Seconds: -2, Nanos: 4}), "PT-1.999999996S"},
		{rt.ToString(Duration{Seconds: -1, Nanos: 999_999_999}), "PT-0.000000001S"},
		{rt.ToString(clock), "09:05:00.250"},
		{rt.ToString(LocalTime{NanoOfDay: 18 * 3600e9}), "18:00"},
		{rt.ToString(LocalTime{NanoOfDay: 86399e9}), "23:59:59"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %s, want %s", c[0], c[1])
		}
	}
	if back, _ := span.IntervalValue(); back != (pgtype.Interval{Microseconds: 86_399_500_000, Valid: true}) {
		t.Errorf("a Duration is sent as %v", back)
	}
	for what, err := range map[string]error{
		"a null timestamptz":       new(Instant).ScanTimestamptz(pgtype.Timestamptz{}),
		"infinity":                 new(Instant).ScanTimestamptz(pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}),
		"a null date":              new(LocalDate).ScanDate(pgtype.Date{}),
		"a date of -infinity":      new(LocalDate).ScanDate(pgtype.Date{InfinityModifier: pgtype.NegativeInfinity, Valid: true}),
		"a null time":              new(LocalTime).ScanTime(pgtype.Time{}),
		"a time of 24:00":          new(LocalTime).ScanTime(pgtype.Time{Microseconds: 86400e6, Valid: true}),
		"a null interval":          new(Duration).ScanInterval(pgtype.Interval{}),
		"an interval with a month": new(Duration).ScanInterval(pgtype.Interval{Months: 1, Valid: true}),
	} {
		if err == nil {
			t.Errorf("%s is read as a value", what)
		}
	}
	const most, least = math.MaxInt64 / 1_000_000, math.MinInt64 / 1_000_000
	for _, d := range []Duration{{Seconds: most, Nanos: 999_999_999}, {Seconds: least - 1, Nanos: 999_999_999}} {
		if _, err := d.IntervalValue(); err == nil {
			t.Errorf("%v is sent as an interval", d)
		}
	}
	for _, d := range []Duration{{Seconds: most, Nanos: 775_807_000}, {Seconds: least}} {
		if _, err := d.IntervalValue(); err != nil {
			t.Errorf("the longest Duration Postgres holds is not sent: %v", err)
		}
	}
}

// Postgres holds a timestamptz from -4713-11-24 to +294276-12-31, and
// a date to +5874897-12-31: the last value at each end is stored as itself,
// and the first past it is an error with nothing stored, never a
// time the driver's microseconds or days wrapped round to.
func TestPostgresRange(t *testing.T) {
	ctx, url := context.Background(), cmp.Or(os.Getenv("KOGO_TEST_DATABASE_URL"), "postgres://kogo:kogo@127.0.0.1/kogo_test")
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	conn.Exec(ctx, "create temp table at (i timestamptz, d date)")
	for v, held := range map[any]bool{
		Instant{-210866803200, 0}: true, Instant{9224318015999, 999_999_000}: true,
		LocalDate{-4713, 11, 24}: true, LocalDate{5874897, 12, 31}: true,
		Instant{-210866803201, 999_999_999}: false, Instant{9224318016000, 0}: false,
		Instant{1700000000000000, 0}: false, Instant{minSecond, 0}: false,
		LocalDate{-4713, 11, 23}: false, LocalDate{5874898, 1, 1}: false, LocalDate{11994002, 9, 10}: false,
		LocalDate{-10000000, 1, 1}: false,
	} {
		sql, back := "insert into at (i) values ($1) returning i", any(new(Instant))
		if _, ok := v.(LocalDate); ok {
			sql, back = "insert into at (d) values ($1) returning d", new(LocalDate)
		}
		err := conn.QueryRow(ctx, sql, v).Scan(back)
		if stored := reflect.ValueOf(back).Elem().Interface(); held != (err == nil) || held && stored != v {
			t.Errorf("%v is stored as %v (%v)", v, stored, err)
		}
	}
	var n int
	if conn.QueryRow(ctx, "select count(*) from at").Scan(&n); n != 4 {
		t.Errorf("%d values are stored, want the 4 Postgres holds", n)
	}
}

// minusDays is plusDays of the negation, but for Long.MIN_VALUE, whose
// negation is itself: for a date after 1970 java.time's says long
// overflow there, as here, where plusDays of it would name the epoch
// day. toEpochDay counts
// from 1970-01-01, negative before it.
func TestMinusDaysToEpochDay(t *testing.T) {
	if got := LocalDate_MinusDays(LocalDate{2026, 3, 1}, 1); got != (LocalDate{2026, 2, 28}) {
		t.Errorf("1 March 2026 minus 1 day is %v", got)
	}
	if a, b := LocalDate_ToEpochDay(LocalDate{1970, 1, 1}), LocalDate_ToEpochDay(LocalDate{1969, 12, 31}); a != 0 || b != -1 {
		t.Errorf("toEpochDay of 1970-01-01 and 1969-12-31 are %d and %d", a, b)
	}
	defer func() {
		if got := recover(); got != "long overflow" {
			t.Errorf("minusDays(Long.MIN_VALUE) panics %v", got)
		}
	}()
	LocalDate_MinusDays(LocalDate{2026, 1, 1}, math.MinInt64)
}
