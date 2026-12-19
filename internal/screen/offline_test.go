package screen

import (
	"context"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/timeline"
)

// offline is o with no Astrolog behind Details: the Timeline asks nothing,
// and a report reads "Report of <kind> <object>". Tests of other parts use
// it, so Details' own questions never come between them and their answers.
func offline(o Options) Options {
	o.Unlisted = append(o.Unlisted, quietTimeline())
	o.Reports = fromText(fakeReport)
	o.NoLane = true
	return o
}

// withLane is o with the speed lane's asks made: the station probe and the
// Moon's void (the void owner, held months).
func withLane(o Options) Options {
	o.NoLane = false
	return o
}

// quietTimeline is the Timeline's tab asking nothing.
func quietTimeline() door.Feature {
	f := timeline.Feature(timeline.Config{})
	f.Tab.Ask = func(door.Facts) (door.SurfaceAsk, bool) { return door.SurfaceAsk{}, false }
	return f
}

func fakeReport(_ context.Context, _ time.Time, _ location.PlaceInfo, _ question.Lens, req question.RawReportRequest) (string, string, error) {
	return "Astrolog 8.00 chart for report " + req.Object.Name + "\nline 2\n", "astrolog -fake", nil
}

// textReader is a Details report stub that answers with text.
type textReader = func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (string, string, error)

// fromText is read as Options.Reports: its text is Astrolog's printed report,
// colours included when it has them.
func fromText(read textReader) func(context.Context, time.Time, location.PlaceInfo, question.Lens, question.RawReportRequest) (astrologstyle.Report, string, error) {
	if read == nil {
		return nil
	}
	return func(ctx context.Context, when time.Time, place location.PlaceInfo, lens question.Lens, req question.RawReportRequest) (astrologstyle.Report, string, error) {
		text, command, err := read(ctx, when, place, lens, req)
		return astrologstyle.ReportOf(text), command, err
	}
}
