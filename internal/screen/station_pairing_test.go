package screen

import (
	"context"
	"testing"
	"time"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// A landed frame's probe is asked for the frame's own chart, at its moment and
// place, as the old screen probed inside the cast: a frame of a chart that is
// no longer under the cursor is not probed at the cursor chart's moment with
// its own positions.
func TestTheProbeIsAskedForTheFramesOwnChart(t *testing.T) {
	probeStub(t, nil)
	d := clockScreen(t, berlinAt(t, 2026, time.October, 24, 9, 0), withLane(offline(Options{})))
	var asked []time.Time
	was := stationProbe
	stationProbe = func(_ context.Context, _ *question.Probers, _ []aspect.Position, at time.Time, _ location.PlaceInfo, _ question.Lens) (map[int]question.Station, []string, error) {
		asked = append(asked, at)
		return nil, nil, nil
	}
	t.Cleanup(func() { stationProbe = was })

	elsewhere := time.Date(1880, time.June, 20, 7, 32, 0, 0, time.UTC)
	q := d.m.textAsk
	q.chart, q.anchored, q.at = "a chart no longer under the cursor", true, elsewhere.Unix()
	d.m = d.m.askStations(q, nil)
	d.settle()
	for _, at := range asked {
		if !at.Equal(elsewhere) {
			t.Errorf("a frame of another chart was probed at %v, the cursor chart's moment, not its own %v", at, elsewhere)
		}
	}
}
