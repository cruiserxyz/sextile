package question

import (
	"context"

	"github.com/cruiserxyz/sextile/internal/astrolog"
)

// searchedVoids is the void search run by search: the void source of a test
// that reads the marks from the same searches as the sky (the screen hands
// its void owner instead).
func searchedVoids(search TimelineSearcher) astrolog.VoidSource {
	return func(ctx context.Context, r astrolog.VoidRequest) (astrolog.VoidResult, bool, error) {
		var run astrolog.TimelineSearcher
		if search != nil {
			run = astrolog.TimelineSearcher(search)
		}
		res, err := astrolog.RunVoidSearch(ctx, r, run)
		return res, true, err
	}
}

// voidedTimelineWith is TimelineWith for a test, its sky's void source
// searchedVoids(search) unless the request names one.
func voidedTimelineWith(ctx context.Context, req TimelineRequest, search TimelineSearcher, defaults DefaultSetReader) (TimelineResult, error) {
	if req.Voids == nil {
		req.Voids = searchedVoids(search)
	}
	return TimelineWith(ctx, req, search, defaults)
}

// voidedTimeline is Timeline with the same void source.
func voidedTimeline(ctx context.Context, req TimelineRequest) (TimelineResult, error) {
	return voidedTimelineWith(ctx, req, nil, nil)
}
