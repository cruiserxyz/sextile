package panel

// Station is the mark a slow, direct body carries in Bodies' speed lane
// (the specification, D38). A value only: the marks are worked out by their owner, not here.
type Station uint8

const (
	// StationNone is no mark: the bar shows as it always has.
	StationNone Station = iota
	// StationRetro is `S/R`: the body is about to turn retrograde (its speed
	// is falling toward Astrolog's R).
	StationRetro
	// StationDirect is `S/D`: the body has just turned direct (its speed is
	// rising away from zero).
	StationDirect
	// StationUnknown is `?`: the search for a station failed.
	StationUnknown
)

// String is the text the Bodies lane prints; StationNone is "".
func (s Station) String() string {
	switch s {
	case StationRetro:
		return "S/R"
	case StationDirect:
		return "S/D"
	case StationUnknown:
		return "?"
	}
	return ""
}
