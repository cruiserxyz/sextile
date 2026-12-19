package astrolog

import "context"

// searchedVoids is the void search run by search: the void source of a test
// that reads the marks from the same scripted searches as the sky (the screen
// hands question's void owner instead).
func searchedVoids(search TimelineSearcher) VoidSource {
	return func(ctx context.Context, r VoidRequest) (VoidResult, bool, error) {
		res, err := RunVoidSearch(ctx, r, search)
		return res, true, err
	}
}

// computeTimeline is ComputeTimeline for a test, its sky's void source
// searchedVoids(search) unless the request names one.
func computeTimeline(ctx context.Context, req TimelineRequest, srcs []TimelineSource, search TimelineSearcher) ([]TimelineRow, []string, error) {
	if req.Voids == nil {
		req.Voids = searchedVoids(search)
	}
	return ComputeTimeline(ctx, req, srcs, search)
}

// computeTimelineCalls is ComputeTimelineCalls with the same void source.
func computeTimelineCalls(ctx context.Context, req TimelineRequest, src TimelineSource, search TimelineSearcher) ([]TimelineCallResult, error) {
	if req.Voids == nil {
		req.Voids = searchedVoids(search)
	}
	return ComputeTimelineCalls(ctx, req, src, search)
}
