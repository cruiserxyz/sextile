// All chart values in this file are constructed synthetic test inputs.
package astrolog

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/recipe"
)

func savedAs(houses recipe.HouseSystem, zodiac recipe.Zodiac) ChartToSave {
	return ChartToSave{Name: "Saved", Place: "Amsterdam", When: time.Date(1987, 3, 14, 16, 30, 0, 0, amsterdam()),
		Lon: 4.9, Lat: 52.3667, Houses: houses, Zodiac: zodiac}
}

// A saved chart states the house system and the zodiac it was shown in, each
// one Sextile offers, and reads back in them.
func TestASavedChartKeepsItsHousesAndZodiac(t *testing.T) {
	ctx := context.Background()
	keeps := func(c ChartToSave) {
		t.Helper()
		record, err := ChartRecord(ctx, c)
		if err != nil {
			t.Fatalf("%v %v: %v", c.Houses, c.Zodiac, err)
		}
		cf, err := ResolveChartBytes(ctx, record, "saved.as")
		if err != nil {
			t.Fatalf("%v %v: %v", c.Houses, c.Zodiac, err)
		}
		set, z := FileZodiac(cf.Record)
		if !cf.HasHouses || cf.Houses != c.Houses || !set || z != c.Zodiac {
			t.Errorf("saved in %v %v, reads back in %v (%v) %v (%v)", c.Houses, c.Zodiac, cf.Houses, cf.HasHouses, z, set)
		}
		if len(cf.Notes) != 0 {
			t.Errorf("%v %v: Sextile leaves out lines of its own file: %+v", c.Houses, c.Zodiac, cf.Notes)
		}
	}
	for h := range recipe.HouseSystemCount {
		keeps(savedAs(recipe.HouseSystem(h), recipe.Lahiri))
	}
	for _, z := range append(recipe.NamedZodiacs(), recipe.SiderealAt(1.25)) {
		keeps(savedAs(recipe.Koch, z))
	}
}

// A record that casts another chart than the one asked for, in anything, or
// holds another label, is refused.
func TestASavedRecordThatCastsAnotherChartIsRefused(t *testing.T) {
	ctx := context.Background()
	c := savedAs(recipe.Koch, recipe.Lahiri)
	b, err := ChartRecord(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	frame, _ := savedFrame(c)
	record := string(b)
	if err := checkSaved(ctx, t.TempDir(), c, record, frame); err != nil {
		t.Fatalf("the record itself: %v", err)
	}
	for what, change := range map[string][2]string{
		"a second":     {"4:30:00pm", "4:30:01pm"},
		"a day":        {"Mar 14", "Mar 15"},
		"zone":         {"ST 2:00E", "ST 1:00E"},
		"longitude":    {"4:54'00E", "4:55'00E"},
		"latitude":     {"52:22'00N", "52:23'00N"},
		"houses":       {"\n-c 1\n", "\n-c 3\n"},
		"no houses":    {"\n-c 1\n", "\n"},
		"zodiac":       {"=s ", "=s 1"},
		"no zodiac":    {"=s ", "; =s "},
		"the Nodes":    {"=s ", "=Yn\n=s "},
		"name":         {`"Saved"`, `"Other"`},
		"a place name": {`"Amsterdam"`, `"Utrecht"`},
	} {
		other := strings.Replace(record, change[0], change[1], 1)
		if other == record {
			t.Errorf("%s: %q is not in the record:\n%s", what, change[0], record)
			continue
		}
		if err := checkSaved(ctx, t.TempDir(), c, other, frame); !errors.Is(err, ErrSavedOther) {
			t.Errorf("%s: %v, want a refusal", what, err)
		}
	}
}

// No true record is refused for the last digits of its figures: moments and
// places by chance, in zones of every kind.
func TestASavedRecordIsNotRefusedForItsRounding(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	zones := []string{"Europe/Amsterdam", "America/New_York", "Asia/Kolkata", "Pacific/Kiritimati", "UTC"}
	for i := range 60 {
		zone, err := time.LoadLocation(zones[rnd.Intn(len(zones))])
		if err != nil {
			t.Fatal(err)
		}
		c := savedAs(recipe.HouseSystem(rnd.Intn(recipe.HouseSystemCount)), recipe.NamedZodiacs()[rnd.Intn(len(recipe.NamedZodiacs()))])
		c.When = time.Unix(rnd.Int63n(10e9)-6e9, rnd.Int63n(1e9)).In(zone)
		if i%2 == 1 {
			c.When = time.Unix(rnd.Int63n(150e9)-170e9, 0).In(zone) // 3400 BC to 1350
		}
		c.Lon, c.Lat = rnd.Float64()*360-180, rnd.Float64()*178-89
		if _, err := ChartRecord(context.Background(), c); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// A moment in the evening Astrolog's calendar changes, east of Greenwich and
// before standard time, is saved at its own instant: at places on either side
// of their zone's city, each second around both ends of the span.
func TestASavedChartKeepsItsInstantAtTheCalendarChange(t *testing.T) {
	for _, p := range []struct {
		zone string
		lon  float64
	}{{"Europe/Berlin", 13.41}, {"Europe/Berlin", 14.98}, {"Europe/Berlin", 7.1}, {"Asia/Kolkata", 72.87}, {"Europe/London", 1.3}} {
		zone, err := time.LoadLocation(p.zone)
		if err != nil {
			t.Fatal(err)
		}
		change := time.Date(1582, 10, 25, 0, 0, 0, 0, time.UTC)
		_, own := change.In(zone).Zone()
		sent := zoneOffset(change.In(meanTimeZone(p.lon)))
		for _, offset := range []int{own, sent, 0} {
			for _, by := range []int{-61, -2, 0, 3, 61} {
				c := savedAs(recipe.Koch, recipe.Lahiri)
				c.When, c.Lon = change.Add(time.Duration(by-offset)*time.Second).In(zone), p.lon
				record, err := ChartRecord(context.Background(), c)
				if err != nil {
					t.Errorf("%s %v, %s: %v", p.zone, p.lon, c.When.UTC(), err)
					continue
				}
				cf, err := ResolveChartBytes(context.Background(), record, "saved.as")
				if err != nil || !cf.WhenUTC.Equal(c.When) {
					t.Errorf("%s %v: saved at %s, opens at %s, %v", p.zone, p.lon, c.When.UTC(), cf.WhenUTC, err)
				}
			}
		}
	}
}

// A zone with seconds, as a chart file may state one, is sent rounded to the
// minute: a moment only the rounded zone puts in that evening keeps its instant.
func TestASavedChartKeepsItsInstantInAZoneRoundedIntoTheCalendarChange(t *testing.T) {
	change := time.Date(1582, 10, 25, 0, 0, 0, 0, time.UTC)
	for _, offset := range []int{5*3600 + 45*60 + 31, 5*3600 + 45*60 + 29, 29, 31} {
		for _, at := range []int{offset, (offset + 30) / 60 * 60} {
			for _, by := range []int{-2, 0, 1, 10, 61} {
				c := savedAs(recipe.Koch, recipe.Lahiri)
				c.When = change.Add(time.Duration(by-at) * time.Second).In(time.FixedZone("", offset))
				record, err := ChartRecord(context.Background(), c)
				if err != nil {
					t.Errorf("%d s east, %s: %v", offset, c.When.UTC(), err)
					continue
				}
				cf, err := ResolveChartBytes(context.Background(), record, "saved.as")
				if err != nil || !cf.WhenUTC.Equal(c.When) {
					t.Errorf("%d s east: saved at %s, opens at %s, %v", offset, c.When.UTC(), cf.WhenUTC, err)
				}
			}
		}
	}
}

// A save whose file Sextile could not open again is refused, not returned: this
// offset is written longer than the reader of chart files takes.
func TestASaveThatWouldNotOpenAgainIsRefused(t *testing.T) {
	if _, err := ChartRecord(context.Background(), savedAs(recipe.Koch, recipe.SiderealAt(1e-31))); err == nil {
		t.Error("a file that does not open was returned")
	}
}
