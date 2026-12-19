package question

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
)

func momentFields(y, mo, d, h, mi int) astrolog.Fields {
	return astrolog.Fields{Year: y, Month: mo, Day: d, Hour: h, Minute: mi}
}

var (
	momentBerlin    = location.PlaceInfo{Name: "Berlin", Lat: 52.5167, Lon: 13.4, TZ: "Europe/Berlin"}
	momentUTC       = location.PlaceInfo{Name: "Greenwich", Lat: 51.4667, Lon: 0, TZ: "UTC"}
	momentMoscow    = location.PlaceInfo{Name: "Moscow", Lat: 55.75, Lon: 37.6167, TZ: "Europe/Moscow"}
	momentLordHowe  = location.PlaceInfo{Name: "Lord Howe", Lat: -31.55, Lon: 159.0833, TZ: "Australia/Lord_Howe"}
	momentKathmandu = location.PlaceInfo{Name: "Kathmandu", Lat: 27.7167, Lon: 85.3167, TZ: "Asia/Kathmandu"}
	momentApia      = location.PlaceInfo{Name: "Apia", Lat: -13.8333, Lon: -171.7333, TZ: "Pacific/Apia"}
	momentTokyo     = location.PlaceInfo{Name: "Tokyo", Lat: 35.7, Lon: 139.7667, TZ: "Asia/Tokyo"}
	momentNewYork   = location.PlaceInfo{Name: "New York", Lat: 40.7167, Lon: -74, TZ: "America/New_York"}
)

// A typed date and clock time is one moment, by the instant.
func TestMomentAt(t *testing.T) {
	utc := func(y, mo, d, h, mi, s int) time.Time {
		return time.Date(y, time.Month(mo), d, h, mi, s, 0, time.UTC)
	}
	for _, c := range []struct {
		name  string
		f     astrolog.Fields
		place location.PlaceInfo
		at    time.Time
		twice bool
	}{
		{"winter", momentFields(1987, 3, 14, 16, 30), momentBerlin, utc(1987, 3, 14, 15, 30, 0), false},
		{"summer", momentFields(2026, 7, 1, 12, 0), momentBerlin, utc(2026, 7, 1, 10, 0, 0), false},
		{"the hour that comes twice", momentFields(2026, 10, 25, 2, 30), momentBerlin, utc(2026, 10, 25, 0, 30, 0), true},
		{"twice on standard time", momentFields(2014, 10, 26, 1, 30), momentMoscow, utc(2014, 10, 25, 21, 30, 0), true},
		{"the last minute before the gap", momentFields(2026, 3, 29, 1, 59), momentBerlin, utc(2026, 3, 29, 0, 59, 0), false},
		{"the first after it", momentFields(2026, 3, 29, 3, 0), momentBerlin, utc(2026, 3, 29, 1, 0, 0), false},
		// local mean time of the place's own longitude: 13°24'E is 53 min 36 s
		{"before standard time", momentFields(1800, 1, 1, 12, 0), momentBerlin, utc(1800, 1, 1, 11, 6, 24), false},
		{"a Julian leap day", momentFields(1500, 2, 29, 12, 0), momentUTC, utc(1500, 3, 10, 12, 0, 0), false},
		{"the last Julian day", momentFields(1582, 10, 4, 12, 0), momentUTC, utc(1582, 10, 14, 12, 0, 0), false},
		{"the first Gregorian day", momentFields(1582, 10, 15, 12, 0), momentUTC, utc(1582, 10, 15, 12, 0, 0), false},
		{"45 BC", momentFields(-44, 3, 15, 12, 0), momentUTC, utc(-44, 3, 13, 12, 0, 0), false},
		{"a minute past Julian Day 0", momentFields(-4712, 1, 1, 12, 1), momentUTC, utc(-4713, 11, 24, 12, 1, 0), false},
		{"after it west of Greenwich", momentFields(-4712, 1, 1, 7, 5), momentNewYork, utc(-4713, 11, 24, 12, 1, 0), false},
		{"Tokyo in the reform's days", momentFields(1582, 10, 15, 0, 0), momentTokyo, utc(1582, 10, 14, 14, 40, 56), false},
		// 37°37' E is 2:30:28; the zone file's own mean time is 2:30:17
		{"Moscow by its longitude", momentFields(1500, 2, 29, 6, 1), momentMoscow, utc(1500, 3, 10, 3, 30, 32), false},
		// Go's zone bounds go back a day here
		{"the last day of 2040", momentFields(2040, 12, 31, 12, 0), momentBerlin, utc(2040, 12, 31, 11, 0, 0), false},
		{"the day before", momentFields(2040, 12, 30, 12, 0), momentNewYork, utc(2040, 12, 30, 17, 0, 0), false},
		{"new year's day after it", momentFields(2045, 1, 1, 12, 0), momentLordHowe, utc(2045, 1, 1, 1, 0, 0), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := MomentAt(c.f, c.place)
			if got.Fault != MomentOK || !got.At.Equal(c.at) || got.Twice != c.twice {
				t.Errorf("MomentAt(%v) = %+v, want %v, twice %v", c.f, got, c.at, c.twice)
			}
		})
	}
}

// What is no moment says why, with what a person needs to mend it.
func TestMomentAtRefuses(t *testing.T) {
	wall := func(y, mo, d, h, mi, s int) WallClock {
		return WallClock{Fields: momentFields(y, mo, d, h, mi), Second: s}
	}
	for _, c := range []struct {
		name  string
		f     astrolog.Fields
		place location.PlaceInfo
		want  WallMoment
	}{
		{"month 13", momentFields(1987, 13, 1, 0, 0), momentBerlin, WallMoment{Fault: MomentNoMonth}},
		{"30 February", momentFields(1987, 2, 30, 0, 0), momentBerlin, WallMoment{Fault: MomentNoDay, Days: 28}},
		{"31 April", momentFields(1987, 4, 31, 0, 0), momentBerlin, WallMoment{Fault: MomentNoDay, Days: 30}},
		{"29 February 1700", momentFields(1700, 2, 29, 0, 0), momentBerlin, WallMoment{Fault: MomentNoDay, Days: 28}},
		{"hour 24", momentFields(1987, 3, 14, 24, 0), momentBerlin, WallMoment{Fault: MomentNoHour}},
		{"minute 60", momentFields(1987, 3, 14, 12, 60), momentBerlin, WallMoment{Fault: MomentNoMinute}},
		{"5 October 1582", momentFields(1582, 10, 5, 12, 0), momentUTC, WallMoment{Fault: MomentReformed}},
		{"14 October 1582", momentFields(1582, 10, 14, 12, 0), momentUTC, WallMoment{Fault: MomentReformed}},
		{"summer time starts", momentFields(2026, 3, 29, 2, 30), momentBerlin,
			WallMoment{Fault: MomentSkipped, Before: wall(2026, 3, 29, 1, 59, 59), After: wall(2026, 3, 29, 3, 0, 0)}},
		{"half an hour", momentFields(2024, 10, 6, 2, 15), momentLordHowe,
			WallMoment{Fault: MomentSkipped, Before: wall(2024, 10, 6, 1, 59, 59), After: wall(2024, 10, 6, 2, 30, 0)}},
		{"a quarter, no summer time", momentFields(1986, 1, 1, 0, 5), momentKathmandu,
			WallMoment{Fault: MomentSkipped, Before: wall(1985, 12, 31, 23, 59, 59), After: wall(1986, 1, 1, 0, 15, 0)}},
		{"a whole day", momentFields(2011, 12, 30, 12, 0), momentApia,
			WallMoment{Fault: MomentSkipped, Before: wall(2011, 12, 29, 23, 59, 59), After: wall(2011, 12, 31, 0, 0, 0)}},
		// standard time began at 0:00 Berlin's own mean time, 8 seconds behind
		// that of 13°24'E
		{"the end of local mean time", momentFields(1893, 4, 1, 0, 3), momentBerlin,
			WallMoment{Fault: MomentSkipped, Before: wall(1893, 4, 1, 0, 0, 7), After: wall(1893, 4, 1, 0, 6, 32)}},
		{"Julian Day 0, the empty moment of a cast", momentFields(-4712, 1, 1, 12, 0), momentUTC, WallMoment{Fault: MomentTooEarly}},
		{"a zone that does not load", momentFields(1987, 3, 14, 16, 30), location.PlaceInfo{Name: "Berlin", Lat: 52.5167, Lon: 13.4, TZ: "Europe/Brln"}, WallMoment{Fault: MomentNoZone}},
		{"a minute before Julian Day 0", momentFields(-4712, 1, 1, 11, 59), momentUTC, WallMoment{Fault: MomentTooEarly}},
		{"east of it at noon", momentFields(-4712, 1, 1, 12, 30), momentBerlin, WallMoment{Fault: MomentTooEarly}},
		{"Go's empty time", momentFields(1, 1, 3, 0, 0), momentUTC, WallMoment{Fault: MomentUnheld}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := MomentAt(c.f, c.place); got != c.want {
				t.Errorf("MomentAt(%v) = %+v, want %+v", c.f, got, c.want)
			}
		})
	}
}

var reMomentJD = regexp.MustCompile(`Julian Day: +(-?[0-9.]+)`)

// Astrolog, given the same date, clock time and zone, casts for the same
// Julian Day, from Julian Day 0 to 3000.
func TestMomentAtMatchesAstrolog(t *testing.T) {
	needAstrolog(t)
	dates := []astrolog.Fields{momentFields(-4712, 1, 3, 0, 1), momentFields(-4711, 1, 1, 0, 0), momentFields(0, 2, 29, 12, 0), momentFields(1500, 2, 29, 6, 1),
		momentFields(1582, 10, 4, 23, 59), momentFields(1582, 10, 15, 0, 0), momentFields(1582, 10, 24, 23, 30), momentFields(1900, 2, 28, 12, 0)}
	r := rand.New(rand.NewPCG(1582, 10))
	for range 8 {
		dates = append(dates, momentFields(-4711+r.IntN(7711), 1+r.IntN(12), 1+r.IntN(28), r.IntN(24), r.IntN(60)))
	}
	compared := 0
	for _, place := range []location.PlaceInfo{momentBerlin, momentUTC, momentMoscow, momentLordHowe, momentKathmandu, momentApia, momentNewYork, momentTokyo} {
		for _, f := range dates {
			got := MomentAt(f, place)
			if got.Fault != MomentOK {
				t.Errorf("%s %v is refused: %+v", place.Name, f, got)
				continue
			}
			off, side := offsetAt(got.At, place), "E"
			if off < 0 {
				off, side = -off, "W"
			}
			zone := fmt.Sprintf("%d:%02d:%02d%s", off/3600, off%3600/60, off%60, side)
			out, err := exec.Command("astrolog", "-qa", strconv.Itoa(f.Month), strconv.Itoa(f.Day), strconv.Itoa(f.Year),
				fmt.Sprintf("%d:%02d", f.Hour, f.Minute), zone, "0E", "0N", "-w", "-R0").CombinedOutput()
			m := reMomentJD.FindSubmatch(out)
			if err != nil || m == nil {
				t.Fatalf("%s %v: astrolog: %v\n%.300s", place.Name, f, err, out)
			}
			want, _ := strconv.ParseFloat(string(m[1]), 64)
			if jd := float64(got.At.Unix())/86400 + 2440587.5; math.Abs(jd-want) > 6e-6 {
				t.Errorf("%s %v at %s is JD %.5f, Astrolog reads %.5f", place.Name, f, zone, jd, want)
			}
			compared++
		}
	}
	if compared != 8*len(dates) {
		t.Errorf("compared %d moments, want %d", compared, 8*len(dates))
	}
}
