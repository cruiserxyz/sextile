package screen

// comparisonWords is a comparison's line in the large Log: plain words,
// never a command, the baseline's name first ("Anna with Now, comparison").
// Nothing of a comparison's calls is kept to paste: its probe and its
// casts are Sextile's own.
func comparisonWords(base, other string) string {
	return base + " with " + other + ", comparison"
}

// noStarsLine is the large Log's line under a chart report whose chart shows
// fixed stars: Astrolog's influence chart miscounts them, so the report is
// asked without them.
const noStarsLine = "No fixed stars in this report, Astrolog miscounts them"
