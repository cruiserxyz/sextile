package screen

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/preview"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
)

// served is what the preview's server answers at path.
func served(t *testing.T, addr, path string) string {
	t.Helper()
	r, err := http.Get(strings.TrimSuffix(addr, "/") + path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

// The wheel served to a browser follows the screen: with the wheel shown, a
// step of Now's date, and a change of the comparison, each serves a new
// version and the new picture.
func TestTheServedWheelFollowsADateStepAndAComparisonChange(t *testing.T) {
	servedWheelFollows(t, false)
}

// The same, with the pictures Astrolog draws.
func TestTheServedWheelFollowsAstrologsPictures(t *testing.T) {
	servedWheelFollows(t, true)
}

// servedWheelFollows shows the wheel at an address, steps Now's date, then
// changes the comparison, and reads what the address serves after each; real
// has Astrolog draw the pictures.
func servedWheelFollows(t *testing.T, real bool) {
	t.Helper()
	d := selectAnnaThenNow(t)
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")
	t.Cleanup(func() { _ = preview.Reset() })
	render := wheelRender
	t.Cleanup(func() { wheelRender = render })
	renders := 0
	wheelRender = func(ctx context.Context, charts []question.At, l question.Lens, f recipe.ImageFormat) ([]byte, []string, error) {
		renders++
		if real {
			return render(ctx, charts, l, f)
		}
		return []byte(fmt.Sprintf("<svg>picture %d of %d charts</svg>", renders, len(charts))), nil, nil
	}
	d.key(",").key("x").settle()
	addr := d.m.st.Wheel().Addr
	if addr == "" {
		t.Fatalf("the wheel is not served: %v, the Log says %q", d.m.st.Wheel().Kind, d.m.Reports())
	}
	version, picture := served(t, addr, "/version"), served(t, addr, "/chart.svg")
	if !strings.Contains(picture, "svg") {
		t.Fatalf("the first picture is not served: %q", picture)
	}
	for _, change := range []struct{ what, key string }{
		{"a step of Now's date", "d"},
		{"a change of the comparison", " "},
	} {
		d.key(change.key).settle()
		v, p := served(t, addr, "/version"), served(t, addr, "/chart.svg")
		if v == version || p == picture {
			t.Errorf("after %s: version %q (was %q), picture %q (was %q); %d renders", change.what, v, version, p, picture, renders)
		}
		version, picture = v, p
	}
}
