package save

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/state"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/store"
)

// SavedChart is what one successful save produced. Name is the name Astrolog
// recorded, read back from the file it wrote, not the text that was typed:
// Astrolog rewrites a double quote to a single one, so the two can differ and
// the astrologer is shown the one on disk.
type SavedChart struct {
	ID       string // the slug, and the id the charts folder lists it by
	Name     string // the label Astrolog recorded
	File     string // base name within the charts folder
	Path     string // the full path it was written to
	PlaceCut string // non-empty: the place label was cut to this to fit Astrolog's bound
	Wrote    []byte // the bytes the write put in the file
}

// ErrEmptySlug means the typed name has no character a file name can be built
// from.
var ErrEmptySlug = errors.New("save: that name has no letters or digits to save under")

// ErrSlugTaken means a chart in the charts folder already owns the slug. It
// carries the file it found.
type ErrSlugTaken struct {
	Slug string
	File string
}

func (e *ErrSlugTaken) Error() string {
	return fmt.Sprintf("a chart is already saved as %q (%s)", e.Slug, e.File)
}

// beforePlace runs between the collision scan and the exclusive create; a test
// lands another window's save of the same name there.
var beforePlace = func() {}

// saveChart writes the given moment and place, with the house system and zodiac
// they are shown in, into dir as an Astrolog .as file under a slug made from
// name, and returns what it saved. making is what the astrologer agreed to for
// a folder that does not exist.
//
// It refuses rather than replacing: a slug the folder already owns is an
// error and nothing is written, here, where the refusal can name the file it
// collided with, and again in the door's Place as an exclusive create, which
// is the half that cannot be raced.
func saveChart(ctx context.Context, record func(context.Context, astrolog.ChartToSave) ([]byte, error), dir, name string, when time.Time, place location.PlaceInfo, houses recipe.HouseSystem, zodiac recipe.Zodiac, making store.Making) (SavedChart, error) {
	slug := store.Slugify(name)
	if slug == "" {
		return SavedChart{}, ErrEmptySlug
	}
	if file, err := chartOwning(dir, slug); err != nil {
		return SavedChart{}, err
	} else if file != "" {
		return SavedChart{}, &ErrSlugTaken{Slug: slug, File: file}
	}
	// The place is the chart's, never typed in the prompt, so an over-long one
	// is cut where reports cut theirs and the line says so; a name is the
	// astrologer's and is refused by the record instead.
	placeLabel, placeCut := savedPlaceLabel(place)
	// The file states the moment in the place's own clock, whatever zone the
	// instant arrived in: a search hands it over in UT.
	zone, err := time.LoadLocation(place.TZ)
	if err != nil || place.TZ == "" {
		return SavedChart{}, fmt.Errorf("save: the place %q has no zone that loads", place.Display())
	}
	rec, err := record(ctx, astrolog.ChartToSave{Name: name, Place: placeLabel, When: when.In(zone), Lon: place.Lon, Lat: place.Lat, Houses: houses, Zodiac: zodiac})
	if err != nil {
		return SavedChart{}, err
	}
	beforePlace()
	path, err := store.OriginalsDoor(dir).Making(making).Place(slug, rec)
	if err != nil {
		return SavedChart{}, err
	}
	saved := SavedChart{ID: slug, Name: name, File: filepath.Base(path), Path: path, PlaceCut: placeCut, Wrote: rec}
	// The label Astrolog recorded, taken from the file rather than from the
	// argv it was handed.
	if h, err := astrolog.ReadChartFileHeader(path); err == nil && h.Name != "" {
		saved.Name = h.Name
	}
	return saved, nil
}

// chartOwning names the chart already holding slug in dir, or "" when it is
// free. It reads the folder, not the list: the list drops a chart it cannot
// place, and such a file still owns its name. A chart owns the slug of its
// file stem, whether or not Astrolog can read it; a file that opens with no
// chart header owns nothing, and one that cannot be read at all might be a
// chart, so it owns its slug too.
func chartOwning(dir, slug string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil // nothing is saved yet, so nothing is taken
		}
		return "", fmt.Errorf("save: reading the chart folder: %w", err)
	}
	for _, e := range entries {
		name := e.Name()
		if store.Slugify(strings.TrimSuffix(name, filepath.Ext(name))) != slug {
			continue
		}
		kind, err := entryKind(dir, e)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil && kind != astrolog.FileChart {
			continue
		}
		return name, nil
	}
	return "", nil
}

// entryKind is what one entry of the charts folder is, by its first bytes: a
// dot name, a folder and anything not a regular file once a link is followed
// is never a chart.
func entryKind(dir string, e os.DirEntry) (astrolog.FileKind, error) {
	if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
		return astrolog.FileOther, nil
	}
	path := filepath.Join(dir, e.Name())
	fi, err := os.Stat(path)
	if err != nil {
		return astrolog.FileOther, err
	}
	if !fi.Mode().IsRegular() {
		return astrolog.FileOther, nil
	}
	return astrolog.SniffFile(path)
}

// savedPlaceLabel is the place label a save writes: the place's Display, cut
// where reports cut theirs. cut is the label as Astrolog records it when the
// cut changed it, else "".
func savedPlaceLabel(place location.PlaceInfo) (label, cut string) {
	label = place.Display()
	if c := astrolog.CutLabel(label); c != label {
		return c, astrolog.RecordLabel(c)
	}
	return label, ""
}

// saveKey is what a write asks: one per invocation and name.
type saveKey struct {
	inv  uint64
	name string
}

// start hands the typed name to the write, in the folder the prompt was
// opened on: the prompt it returns is saving, and Enter and typing wait.
// Everything the write needs is resolved now: the consultation it is for and
// Now's moment, place, house system and zodiac.
func (p Prompt) start(f door.Facts, inv uint64, making store.Making, t *door.Act) Prompt {
	p.saving, p.refusal = true, ""
	sit := f.Sitting()
	now := sit.Slots().Floating()
	id, when, place, lens := sit.ID(), now.Time, now.Location, sit.OwnLens(&now)
	c, dir, name, prompt := p.c, p.dest, p.Typed(), p
	t.Ask(door.Ask{Key: saveKey{inv, name}, Run: func(ctx context.Context) func(*door.Act) {
		saved, err := saveChart(ctx, c.Record, dir, name, when, place, lens.Houses, lens.Zodiac, making)
		if err != nil {
			return func(t *door.Act) { c.refused(t, inv, prompt, name, err) }
		}
		return func(t *door.Act) {
			// Saved: one line says so. While the prompt is open it closes and
			// the new chart opens as Ctrl+O opens a chart; a prompt closed
			// during the write hears only the line, and nothing of the view
			// moves.
			open := t.Facts().Open(inv)
			t.Close(inv)
			t.Say(door.GroupChart, fmt.Sprintf("%q saved as %s", saved.Name, saved.Path))
			if saved.PlaceCut != "" {
				t.Say(door.GroupChart, "the place name was too long, saved as "+saved.PlaceCut)
			}
			if !open {
				return
			}
			// The opening is a pick, as the old screen's was: a newer pick or
			// opening, anything that opened, removed or moved to a chart
			// meanwhile, supersedes it, and it then lands as nothing.
			was := picked(t.Facts().Sitting())
			t.Ask(door.Ask{Key: openKey{inv, saved.Path}, Run: func(ctx context.Context) func(*door.Act) {
				land := c.open(ctx, dir, saved, id)
				return func(t *door.Act) {
					if picked(t.Facts().Sitting()) == was {
						land(t)
					}
				}
			}})
		}
	}})
	return p
}

// picked is what a pick changes in the sitting: the charts open, by their
// files, and the one under the cursor.
func picked(sit sitting.Sitting) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d", sit.Cursor())
	if s := sit.Slots(); s != nil {
		for _, sl := range s.All() {
			fmt.Fprintf(&b, "\x00%s\x00%s", sl.Chart.ID, sl.Chart.Source.File)
		}
	}
	return b.String()
}

// openKey is the opening of what one save wrote.
type openKey struct {
	inv  uint64
	path string
}

// refused is a write that failed: the prompt, while it is open, stays with
// the typed name and the refusal under it, and the Log says the save failed,
// so a write the astrologer backed out of is still said once.
func (c Config) refused(t *door.Act, inv uint64, p Prompt, name string, err error) {
	p.saving = false
	var taken *ErrSlugTaken
	switch {
	case errors.Is(err, store.ErrOriginalsProtected):
		p.refusal = protectedRefusal(refusalSaving, p.dest)
		t.SayError(door.GroupChart, fmt.Sprintf("%q was not saved, %s", name, c.reason(err, firstLine(err.Error()))))
	case errors.As(err, &taken):
		p.refusal = fmt.Sprintf("%q is taken — try another name", taken.Slug)
		t.SayError(door.GroupChart, fmt.Sprintf("%q was not saved, a chart has that name", name))
	case errors.Is(err, ErrEmptySlug):
		p.refusal = "That name has no letters or digits to save under."
		t.SayError(door.GroupChart, fmt.Sprintf("%q was not saved, the name has no letters or digits", name))
	case errors.Is(err, astrolog.ErrSavedOther):
		p.refusal = "Astrolog reads another chart from this file, so it was not saved."
		t.SayError(door.GroupChart, fmt.Sprintf("%q was not saved, Astrolog reads another chart from its file", name))
	default:
		p.refusal = firstLine(err.Error())
		t.SayError(door.GroupChart, fmt.Sprintf("%q was not saved, %s", name, c.reason(err, firstLine(err.Error()))))
	}
	if errors.Is(err, store.ErrJournalUncorrected) {
		t.Say(door.GroupSession, "its last line names a write to "+slugFile(name)+" that did not happen")
	}
	t.Replace(inv, p)
}

func (c Config) reason(err error, fallback string) string {
	if c.Reason == nil {
		return fallback
	}
	return c.Reason(err, fallback)
}

func (c Config) quote(title string) string {
	if c.Quote == nil {
		return fmt.Sprintf("%q", title)
	}
	return c.Quote(title)
}

// notOpened is the line for a chart whose file in the charts folder changed
// while it was read.
func notOpened(quoted string) string {
	return quoted + " was not opened, its file kept changing while it was read"
}

// notTheSaved is the line for a chart whose file in the charts folder is not
// the bytes this save wrote (decision 0088).
func notTheSaved(quoted string) string {
	return "The file of " + quoted + " in the charts folder is not the one Sextile saved. It was not opened"
}

// errNotTheSaved is a file read back that is not the bytes this save wrote.
var errNotTheSaved = errors.New("the file is not the one this save wrote")

// pickFallback is what a chart read that fails for no named cause says.
const pickFallback = "Astrolog could not read the file"

// open is the saved chart opened by the path Ctrl+O takes: a window that
// holds a session copies the file into it first and reads the copy; any other
// reads the file in the folder. It returns how the opening lands, applied
// only to the consultation the save was asked under.
func (c Config) open(ctx context.Context, dir string, saved SavedChart, under uint64) func(*door.Act) {
	chart := store.NamedChart{ID: saved.ID, Name: saved.Name, Source: store.ChartSource{Kind: store.ChartKindFile, File: saved.File}}
	say := func(line string) func(*door.Act) { return func(t *door.Act) { t.Say(door.GroupChart, line) } }
	readDir := dir
	var raw []byte
	if h := c.Session; h != nil && filepath.Clean(dir) == filepath.Clean(store.ChartsDir()) {
		// The session holds one charts folder, fixed when it was first opened;
		// what it holds under this name must be what this save wrote, or the
		// chart is not opened.
		if held, err := h.ReadPoolStable(saved.File); err == nil && !bytes.Equal(held.Bytes, saved.Wrote) {
			return say(notTheSaved(c.quote(saved.Name)))
		}
		cp, err := h.Admit(saved.File, func(path string) error {
			if b, err := os.ReadFile(path); err == nil && !bytes.Equal(b, saved.Wrote) {
				return errNotTheSaved
			}
			return question.CheckStaged(ctx, path)
		})
		var note *store.AfterCommitError
		if errors.As(err, &note) {
			err = nil // past the commit point the copy stands
		}
		switch {
		case errors.Is(err, errNotTheSaved):
			return say(notTheSaved(c.quote(saved.Name)))
		case errors.Is(err, store.ErrPoolUnstable):
			return say(notOpened(c.quote(saved.Name)))
		case err != nil:
			return say("the chart was not opened, " + c.reason(err, pickFallback))
		}
		if note == nil {
			// A copy the session already held is not what the check above
			// read: what will be opened must be the bytes this save wrote.
			if b, err := os.ReadFile(h.CopyPath(cp.File)); err != nil || !bytes.Equal(b, saved.Wrote) {
				return say(notTheSaved(c.quote(saved.Name)))
			}
		}
		chart.Source.File, readDir = cp.File, h.Dir()
		if note != nil && !note.Finished {
			raw = note.Bytes // the copy's file need not stand yet: the bytes committed are read
		}
	}
	var p question.PickedChart
	var err error
	if raw != nil {
		p, err = question.ResolvePickedChartBytes(ctx, chart.Source.File, raw)
	} else {
		p, err = question.ResolvePickedChartIn(ctx, readDir, chart)
	}
	if err != nil {
		return say("the chart was not opened, " + c.reason(err, pickFallback))
	}
	rec := store.SessionChart{ID: chart.ID, Name: chart.Name, When: p.When, Place: p.Place, Source: chart.Source, Label: p.Label, Record: p.Record, Clock: p.Clock}
	if p.Label.Name != "" {
		rec.Name = p.Label.Name
	}
	if reason := rec.UnusableReason(); reason != "" {
		return say("the chart was not opened, it has " + reason)
	}
	return func(t *door.Act) {
		t.Sitting(sitting.FileRead{File: filepath.Base(chart.Source.File), Read: p, Sitting: under})
		t.Sitting(sitting.ChartOpened{Chart: rec, Sitting: under})
		t.Focus(state.PanelChart)
	}
}
