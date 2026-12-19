package recipe

// the specification C2 and C6: the eleven zodiacs, in C2's order, with
// the record form a session and the preferences carry.

import "testing"

func TestZodiacRecordForms(t *testing.T) {
	want := []string{
		"tropical", "sidereal Fagan-Bradley", "sidereal Lahiri", "sidereal Deluce",
		"sidereal Raman", "sidereal Usha-Shasi", "sidereal Krishnamurti",
		"sidereal Djwhal Khul", "sidereal Yukteshwar", "sidereal J.N. Bhasin",
		"sidereal Galactic Center",
	}
	if ZodiacCount != len(want) {
		t.Fatalf("ZodiacCount = %d, want %d", ZodiacCount, len(want))
	}
	for i, w := range want {
		z := NamedZodiacs()[i]
		if got := z.RecordName(); got != w {
			t.Errorf("zodiac %d RecordName = %q, want %q", i, got, w)
		}
		back, ok := ParseZodiacRecord(w)
		if !ok || back != z {
			t.Errorf("ParseZodiacRecord(%q) = %v, %v; want %v", w, back, ok, z)
		}
	}
	for _, bad := range []string{"", "Tropical", "Lahiri", "sidereal", "sidereal lahiri", "sidereal Nonsense", "tropical Lahiri", " tropical"} {
		if z, ok := ParseZodiacRecord(bad); ok {
			t.Errorf("ParseZodiacRecord(%q) = %v, true; want a refusal", bad, z)
		}
	}
	if Sidereal != FaganBradley || Tropical.IsSidereal() || !Lahiri.IsSidereal() || (Zodiac{id: ZodiacCount}).Valid() {
		t.Error("Sidereal must alias Fagan-Bradley; Tropical is not sidereal; the count is not a zodiac")
	}
	if Lahiri.Name() != "Lahiri" || Tropical.Name() != "Tropical" {
		t.Errorf("names: %q %q", Lahiri.Name(), Tropical.Name())
	}
}

// A sidereal offset is the named ayanamsa that has it, else a zodiac of its
// own: valid, sidereal, not named, with no record form, and equal to the same
// offset made again.
func TestASiderealOffsetIsOneZodiac(t *testing.T) {
	if z := SiderealAt(0.883208); z != Lahiri {
		t.Errorf("SiderealAt(Lahiri's offset) = %v, want Lahiri", z)
	}
	if z := SiderealAt(0); z != FaganBradley {
		t.Errorf("SiderealAt(0) = %v, want Fagan-Bradley", z)
	}
	// Near is not the same: an offset is cast as written, so one a millionth
	// from Lahiri's is its own zodiac, and the pair pins what the file casts.
	if z := SiderealAt(0.8832089); z == Lahiri || z.Named() {
		t.Errorf("SiderealAt(0.8832089) = %v, want its own offset", z)
	} else if off, _ := z.Offset(); off != 0.8832089 {
		t.Errorf("SiderealAt(0.8832089) keeps the offset %v, want it as written", off)
	}
	// Astrolog takes an offset within a circle.
	if SiderealAt(361).Valid() || SiderealAt(-361).Valid() || !SiderealAt(-360).Valid() {
		t.Error("an offset beyond a circle is valid, or a full circle is not")
	}
	z := SiderealAt(2.5)
	if !z.Valid() || z.Named() || !z.IsSidereal() || z == Tropical || z != SiderealAt(2.5) || z == SiderealAt(2.25) {
		t.Errorf("the offset form 2.5: valid %v named %v sidereal %v", z.Valid(), z.Named(), z.IsSidereal())
	}
	if off, ok := z.Offset(); !ok || off != 2.5 {
		t.Errorf("Offset = %v, %v; want 2.5", off, ok)
	}
	if off, ok := Lahiri.Offset(); !ok || off != 0.883208 {
		t.Errorf("Lahiri's Offset = %v, %v", off, ok)
	}
	if _, ok := Tropical.Offset(); ok {
		t.Error("Tropical has an offset")
	}
	if _, named := z.Index(); named {
		t.Error("the offset form has a place among the named")
	}
	if got := z.Name(); got != "Sidereal, Fagan-Bradley + 2.5\u00b0" {
		t.Errorf("Name = %q", got)
	}
	if got := SiderealAt(-1.25).Name(); got != "Sidereal, Fagan-Bradley \u2212 1.25\u00b0" {
		t.Errorf("Name = %q", got)
	}
	if z.RecordName() != "" {
		t.Errorf("the offset form has the record form %q", z.RecordName())
	}
}
