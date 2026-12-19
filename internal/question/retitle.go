package question

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/store"
)

// retitle.go gives a chart in the session's copies a title and a place name.
//
// Astrolog writes the record with the new labels. reapplyName puts back every
// line of the source except the -zi line Astrolog wrote, the result is read
// back through Astrolog and checked to cast as the same chart with the new
// labels, and only then does the session replace the copy, keeping the version
// it replaces in its revisions. Every failure leaves the copy as it was.

// Retitled is what one successful retitle produced.
type Retitled struct {
	ID         string // the chart's library id; unchanged by a retitle
	Name       string // the title Astrolog recorded, read back from the file
	PlaceLabel string // the place label Astrolog recorded
	File       string // the chart's file name after the write
	Record     string // the file's text after the write, as Astrolog read it back
	// Clock is the chart's moment as Astrolog read the written file back, for
	// its row: the moment is unchanged, the place may be new.
	Clock store.ChartClock

	// AfterCommit is set when the copy was changed and a later step failed: the
	// change stands (or the next start finishes it); the caller keeps the error
	// for the large log only.
	AfterCommit *store.AfterCommitError

	// Row is the chart as the library now lists it, read back after the
	// write: what a caller anchors, so the anchor and the session carry what
	// the file holds. Zero when the library cannot list it, e.g. without an
	// atlas.
	Row store.NamedChart
}

// ErrBadReadBack means the record Astrolog wrote does not read back to the
// chart it was made from. The sentence names which fields.
var ErrBadReadBack = errors.New("the changed file would cast another chart, so nothing was written")

// Test seams. Production never reassigns them.
var (
	// afterAstrologWrite sees Astrolog's record before the re-apply step.
	afterAstrologWrite = func(b []byte) []byte { return b }
	// beforeVerify sees the re-applied record before it is read back.
	beforeVerify = func(b []byte) []byte { return b }
)

// retitleRecord is the record of the file at path (whose bytes are original)
// with the new labels, as Astrolog writes it, re-applied over the original and
// read back: it must cast the same chart with the new labels. It writes
// nothing where the file is.
func retitleRecord(ctx context.Context, path, file string, original []byte, title, place string) ([]byte, astrolog.ChartFile, error) {
	if path == "" {
		path = file
	}
	if astrolog.KindOfPrefix(original) != astrolog.FileChart {
		return nil, astrolog.ChartFile{}, fmt.Errorf("question: %s is not a chart record", file)
	}
	before, err := astrolog.ResolveChartBytes(ctx, original, path)
	if err != nil {
		return nil, astrolog.ChartFile{}, err
	}
	written, err := astrolog.RetitleRecordBytes(ctx, original, title, place)
	if err != nil {
		return nil, astrolog.ChartFile{}, err
	}
	written = afterAstrologWrite(written)
	record, err := reapplyName(file, original, written)
	if err != nil {
		return nil, astrolog.ChartFile{}, err
	}
	record = beforeVerify(record)
	after, err := astrolog.ResolveChartBytes(ctx, record, path)
	if err != nil {
		return nil, astrolog.ChartFile{}, fmt.Errorf("question: Astrolog cannot read back the record it wrote: %w", err)
	}
	if err := sameRecord(after, before, title, place); err != nil {
		return nil, astrolog.ChartFile{}, err
	}
	return record, after, nil
}

// SessionCopies is what a rename needs of the session: *store.SessionHandle.
type SessionCopies interface {
	CopyOf(poolName string) (store.CopyEntry, bool)
	ReadPoolStable(name string) (store.PoolRead, error)
	Admit(poolName string, check store.CheckFn) (store.CopyEntry, error)
	ReadCopy(file string) ([]byte, error)
	CopyPath(file string) string
	Rewrite(file, was string, data []byte, check store.CheckFn) error
}

// RetitleCopy gives the chart c a title and a place name in the SESSION's copy
// of it, never in the charts folder: the copy is taken first when the session
// holds none. The bytes of the copy are read once; Astrolog reads the new
// record back (the check of the swap) and the version it replaces goes to the
// session's `.revisions/`. It asks nothing.
func RetitleCopy(ctx context.Context, h SessionCopies, c store.NamedChart, title, place string) (Retitled, error) {
	for _, l := range []struct{ what, s string }{{"title", title}, {"place", place}} {
		if i := strings.IndexFunc(l.s, unicode.IsControl); i >= 0 {
			return Retitled{}, fmt.Errorf("%w: the %s contains a control character at position %d",
				astrolog.ErrLabelHasControlChar, l.what, i)
		}
	}
	if strings.TrimSpace(title) == "" || strings.TrimSpace(place) == "" {
		return Retitled{}, errors.New("question: a title and a place are both needed")
	}
	if c.Source.Kind != store.ChartKindFile {
		return Retitled{}, fmt.Errorf("question: RetitleCopy: %q has no readable source", c.Name)
	}
	check := func(path string) error { return CheckStaged(ctx, path) }
	base := filepath.Base(c.Source.File)
	var committed *store.AfterCommitError
	note := func(err error) error {
		var ac *store.AfterCommitError
		if errors.As(err, &ac) {
			committed = ac
			return nil
		}
		return err
	}
	// One retitle: the bytes the chart holds now (the copy's, or the pool file's
	// as the held folder gives them) are retitled once and read back once. A
	// refusal there leaves nothing in the session.
	cp, held := h.CopyOf(base)
	var original []byte
	if held {
		b, err := h.ReadCopy(cp.File)
		if err != nil {
			return Retitled{}, err
		}
		original = b
	} else {
		pool, err := h.ReadPoolStable(base)
		if err != nil {
			return Retitled{}, err
		}
		original = pool.Bytes
	}
	record, after, err := retitleRecord(ctx, "", base, original, title, place)
	if err != nil {
		return Retitled{}, err
	}
	if !held {
		var aerr error
		cp, aerr = h.Admit(base, check)
		if err := note(aerr); err != nil {
			return Retitled{}, err
		}
		// The copy must be the very bytes that were retitled.
		if got, err := h.ReadCopy(cp.File); err != nil {
			return Retitled{}, err
		} else if store.SumOf(got) != store.SumOf(original) {
			return Retitled{}, fmt.Errorf("question: %s changed while it was retitled. Nothing was changed", base)
		}
	}
	if err := note(h.Rewrite(cp.File, store.SumOf(original), record, check)); err != nil {
		return Retitled{}, err
	}
	r := Retitled{ID: c.ID, Name: after.Name, PlaceLabel: after.PlaceLabel, File: cp.File, Record: after.Record, Clock: ClockOfRead(after), AfterCommit: committed}
	r.Row = store.NamedChart{ID: c.ID, Name: after.Name, PlaceLabel: after.PlaceLabel, Place: filePlace(after.PlaceLabel, after.Lon, after.Lat, true), Source: store.ChartSource{Kind: store.ChartKindFile, File: cp.File}}
	return r, nil
}

// sameRecord is the check on a read-back of the re-applied file: the moment,
// the coordinates and the house system as cast must equal the source's
// exactly, as must the form of the Nodes and Lilith the file states and every
// switch Astrolog reads but the title's (the zodiac with it), and both
// labels must be the new ones after Astrolog's documented
// quote rewrite. Any difference refuses the write.
func sameRecord(got, before astrolog.ChartFile, title, place string) error {
	var bad []string
	if got.JD != before.JD || got.Clock != before.Clock {
		bad = append(bad, "moment")
	}
	if got.Lon != before.Lon || got.Lat != before.Lat {
		bad = append(bad, "coordinates")
	}
	if got.HasHouses != before.HasHouses || got.Houses != before.Houses {
		bad = append(bad, "houses")
	}
	if got.NodesStated != before.NodesStated || got.Nodes != before.Nodes {
		bad = append(bad, "form of the Nodes and Lilith")
	}
	if len(bad) == 0 && !slices.Equal(astrolog.RecordSettings(got.Record), astrolog.RecordSettings(before.Record)) {
		bad = append(bad, "settings")
	}
	if got.Name != astrolog.RecordLabel(title) {
		bad = append(bad, "title")
	}
	if got.PlaceLabel != astrolog.RecordLabel(place) {
		bad = append(bad, "place")
	}
	if len(bad) > 0 {
		return fmt.Errorf("%w (%s). Nothing was written", ErrBadReadBack, strings.Join(bad, ", "))
	}
	return nil
}

// reapplyName returns source with the title and place of its one -zi line
// replaced by those of the one -zi line in written, every other byte kept, the
// rest of that line included. A source with no -zi line gets Astrolog's
// line directly after the last line that sets its moment (-qb, -qa, -qc or
// -qj). file names the chart in a refusal. It reads and writes no file.
func reapplyName(file string, source, written []byte) ([]byte, error) {
	src := splitLines(source)
	mine := linesOf(src, "-zi")
	if len(mine) > 1 {
		return nil, fmt.Errorf("%s has more than one -zi line. Nothing was written", file)
	}
	after := -1
	for _, sw := range []string{"-qb", "-qa", "-qc", "-qj"} {
		for _, l := range linesOf(src, sw) {
			after = max(after, l.index)
		}
	}
	if len(mine) == 0 && after < 0 {
		return nil, fmt.Errorf("%s sets no moment. Nothing was written", file)
	}
	theirs := linesOf(splitLines(written), "-zi")
	if len(theirs) != 1 {
		return nil, errors.New("Astrolog did not write the -zi line as expected. Nothing was written")
	}
	line := bytes.TrimRight(theirs[0].text, "\r\n")

	var out bytes.Buffer
	for i, l := range src {
		switch {
		case len(mine) == 1 && i == mine[0].index:
			start, end, ok := astrolog.TitleSpan(string(l.text))
			if !ok {
				return nil, fmt.Errorf("the -zi line of %s has no title and place. Nothing was written", file)
			}
			out.Write(l.text[:start])
			out.Write(line)
			out.Write(l.text[end:])
		case len(mine) == 0 && i == after:
			// The inserted line follows the moment. A line that ends the file
			// without a line end gets one, and the inserted line ends the
			// file without one in its place.
			end := terminator(l.text, source)
			out.Write(l.text)
			if bytes.HasSuffix(l.text, end) {
				out.Write(line)
				out.Write(end)
			} else {
				out.Write(end)
				out.Write(line)
			}
		default:
			out.Write(l.text)
		}
	}
	return out.Bytes(), nil
}

type line struct {
	index int
	text  []byte // the line with its own terminator, if it has one
}

// splitLines cuts b after every LF, so each line keeps its CRLF or LF and a
// last line without one stays without one.
func splitLines(b []byte) []line {
	var out []line
	for len(b) > 0 {
		n := bytes.IndexByte(b, '\n') + 1
		if n == 0 {
			n = len(b)
		}
		out = append(out, line{index: len(out), text: b[:n]})
		b = b[n:]
	}
	return out
}

// linesOf returns the lines whose first token, after leading spaces and
// tabs, is exactly sw. Only a space, a tab or the line end ends the token.
func linesOf(ls []line, sw string) []line {
	var out []line
	for _, l := range ls {
		t := bytes.TrimLeft(l.text, " \t")
		if bytes.HasPrefix(t, []byte(sw)) {
			rest := t[len(sw):]
			if len(rest) == 0 || bytes.IndexByte([]byte(" \t\r\n"), rest[0]) >= 0 {
				out = append(out, l)
			}
		}
	}
	return out
}

// terminator is the line end to give a line inserted after l: l's own, or
// else the file's first one, or else LF.
func terminator(l, file []byte) []byte {
	switch {
	case bytes.HasSuffix(l, []byte("\r\n")):
		return []byte("\r\n")
	case bytes.HasSuffix(l, []byte("\n")):
		return []byte("\n")
	}
	if i := bytes.IndexByte(file, '\n'); i > 0 && file[i-1] == '\r' {
		return []byte("\r\n")
	}
	return []byte("\n")
}
