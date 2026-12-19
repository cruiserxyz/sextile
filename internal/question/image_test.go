package question

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// TestTheWheelIsAPictureInTheFormatAskedFor asks the real Astrolog for a
// single wheel and a bi-wheel, in SVG and in PNG: the bi-wheel is another
// picture than its inner chart alone, and a wheel of none or three charts is
// refused.
func TestTheWheelIsAPictureInTheFormatAskedFor(t *testing.T) {
	if _, err := exec.LookPath("astrolog"); err != nil {
		t.Skip("astrolog not on PATH")
	}
	place := location.PlaceInfo{Name: "London", Country: "GB", Lat: 51.5074, Lon: -0.1278, TZ: "Europe/London"}
	at := func(y int) At {
		return AtChart(store.AnchorChart{When: time.Date(y, 1, 1, 12, 0, 0, 0, time.UTC), Place: place})
	}
	pictures := map[recipe.ImageFormat][][]byte{}
	for _, charts := range [][]At{{at(2000)}, {at(2000), at(2010)}} {
		for format, magic := range map[recipe.ImageFormat]string{recipe.ImageSVG: "<?xml ", recipe.ImagePNG: "\x89PNG\r\n\x1a\n"} {
			data, commands, err := Wheel(context.Background(), charts, Hellenistic, format)
			if err != nil {
				t.Fatalf("%d charts: %v", len(charts), err)
			}
			if !bytes.HasPrefix(data, []byte(magic)) || len(data) < 1024 {
				t.Errorf("%d charts, format %v: %d bytes starting %q", len(charts), format, len(data), data[:min(16, len(data))])
			}
			if len(commands) == 0 {
				t.Errorf("%d charts: no command reported", len(charts))
			}
			pictures[format] = append(pictures[format], data)
		}
	}
	for format, p := range pictures {
		if bytes.Equal(p[0], p[1]) {
			t.Errorf("format %v: the bi-wheel is the single wheel's picture", format)
		}
	}
	for _, charts := range [][]At{nil, {at(2000), at(2010), at(2020)}} {
		if _, _, err := Wheel(context.Background(), charts, Hellenistic, recipe.ImageSVG); err == nil {
			t.Errorf("a wheel of %d charts was drawn", len(charts))
		}
	}
}
