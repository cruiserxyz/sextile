package astrolog

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// searchSides is the two lists of a search over a birth: the objects cast for
// the birth (-R0) and the ones moved through the month (-RT0). Both are whole:
// Astrolog's default set where the band lists none.
type searchSides struct {
	birth, moving []int
	// apart says an object may stand on one side alone. A transit's may; a
	// return's may not: it is an object come back to its own place.
	apart bool
}

// sidesOfBand reads a search's two sides from its band, d filling in a side the
// band leaves to Astrolog.
func sidesOfBand(b Band, d DefaultSets, apart bool) *searchSides {
	s := searchSides{birth: d.Main, moving: d.Transit, apart: apart}
	var side *[]int
	for _, t := range b.tokens {
		n, err := strconv.Atoi(t)
		switch {
		case t == flagMainShow:
			s.birth, side = nil, &s.birth
		case t == flagTransitShow:
			s.moving, side = nil, &s.moving
		case side != nil && err == nil:
			*side = append(*side, n)
		default:
			side = nil
		}
	}
	return &s
}

// objects is every object either side draws, ascending.
func (s *searchSides) objects() []int {
	all := slices.Concat(s.birth, s.moving)
	slices.Sort(all)
	return slices.Compact(all)
}

// onSides is the call with its two lists written out as given. The rest of the
// band, and everything else the call carries, stays.
func (c BodyCall) onSides(birth, moving []int) BodyCall {
	at := runIndex(c.argv, c.band.tokens)
	if at < 0 {
		return BodyCall{} // the seam refuses it, as it would c
	}
	tokens := slices.Concat(emitShowList(flagMainShow, birth), emitShowList(flagTransitShow, moving))
	inList := false
	for _, t := range c.band.tokens {
		if t == flagMainShow || t == flagTransitShow {
			inList = true
			continue
		}
		if _, err := strconv.Atoi(t); inList && err == nil {
			continue
		}
		inList = false
		tokens = append(tokens, t)
	}
	out := c
	out.argv = slices.Concat(c.argv[:at], tokens, c.argv[at+len(c.band.tokens):])
	out.band = Band{tokens: tokens, issued: c.band.issued}
	out.sides = &searchSides{birth: birth, moving: moving, apart: c.sides.apart}
	out.Objects = out.sides.objects()
	return out
}

// spawnSides answers a transit search in which Astrolog cannot place nums,
// each on at least one of its two dates. Its warning does not say which, so a
// body on both is asked about at the birth alone, with nothing moving: it
// leaves the birth when Astrolog warns there, the month searched when not.
// Astrolog says its first warning only, so the search is then asked again, and
// what it warns about next is answered the same way until it warns no more.
func spawnSides(ctx context.Context, c BodyCall, nums []int) (out, command string, err error) {
	birth, moving := slices.Clone(c.sides.birth), slices.Clone(c.sides.moving)
	for _, n := range nums {
		atBirth := slices.Contains(birth, n)
		if atBirth && slices.Contains(moving, n) {
			var heard []string
			alone := c.onSides([]int{n}, nil).probingCall()
			alone.heard, alone.leftOut, alone.leftOutLines = &heard, nil, nil
			if out, command, err = spawn(ctx, alone); err != nil {
				return "", command, err
			}
			if len(heard) > 0 {
				if _, _, ok := unplaceable(heard, out, alone, []int{n}); !ok {
					return "", command, &WarnedError{Stderr: strings.Join(heard, "\n")}
				}
			}
			atBirth = len(heard) > 0
		}
		side := &moving
		if atBirth {
			side = &birth
		}
		*side = slices.DeleteFunc(*side, func(m int) bool { return m == n })
	}
	return spawn(ctx, c.onSides(birth, moving))
}
