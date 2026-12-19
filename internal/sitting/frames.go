package sitting

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
)

// frames.go is each chart's own house system, zodiac and form of the Nodes
// and Lilith, with where each came from: the session's records, and what each
// open chart file said
// about itself when it was last read. The sitting's lens holds the
// preferences default or the fallback, so every rule's last step is the
// sitting's lens.

// fileFrame is what a chart file said about itself when it was last read.
type fileFrame struct {
	when        time.Time
	houses      recipe.HouseSystem
	hasHouses   bool
	nodes       recipe.NodeForm
	nodesStated bool
}

// FileRead is what one read of a chart file said, applied wherever a read
// lands: the pick, the restore, the refresh. Applied only to the consultation
// it was asked under.
type FileRead struct {
	// File is the chart file's base name, as a chart names it (SlotFile).
	File    string
	Read    question.PickedChart
	Sitting uint64
}

// FramesRekeyed moves the records of the chart file From to the chart file To: a chart the session copied keeps what was chosen for it under
// the name of its pool file. A record of To that exists already wins.
type FramesRekeyed struct{ From, To string }

// FileUnreadable says the read of a restored chart's file failed, and why. A
// later FileRead of the file clears it. Applied only to the consultation it was
// asked under.
type FileUnreadable struct {
	File, Why string
	Sitting   uint64
}

func (FileRead) action()       {}
func (FramesRekeyed) action()  {}
func (FileUnreadable) action() {}

// SlotFile is the chart file a slot was read from, as a base name; "" for
// Now and for a chart with no file.
func SlotFile(s *store.Slot) string {
	if s == nil || s.Floating || s.Chart.Source.Kind != store.ChartKindFile || s.Chart.Source.File == "" {
		return ""
	}
	return filepath.Base(s.Chart.Source.File)
}

// SameRemembered says whether a moment a session remembers for a chart is the
// chart's moment now: the same instant, or that instant rounded to the
// minute, as Sextile 0.1.3 remembered a chart file's moment.
func SameRemembered(remembered, now time.Time) bool {
	return remembered.Equal(now) || remembered.Equal(now.Round(time.Minute))
}

func sameRecord(r store.FrameRecord, file string, floating bool) bool {
	return r.Floating == floating && (floating || r.File == file)
}

// record is the session's record of s, when it was made for this chart: Now's
// always, a chart file's only for the moment the file holds now.
func (s Sitting) record(slot *store.Slot) (store.FrameRecord, bool) {
	if slot == nil {
		return store.FrameRecord{}, false
	}
	file := SlotFile(slot)
	if !slot.Floating && file == "" {
		return store.FrameRecord{}, false
	}
	i := slices.IndexFunc(s.records, func(r store.FrameRecord) bool { return sameRecord(r, file, slot.Floating) })
	if i < 0 {
		return store.FrameRecord{}, false
	}
	rec := s.records[i]
	if !slot.Floating && !SameRemembered(rec.When, s.chartMoment(slot)) {
		return store.FrameRecord{}, false
	}
	return rec, true
}

// chartMoment is the birth moment the chart in slot's file has: what the
// file's last read said, else the slot's own.
func (s Sitting) chartMoment(slot *store.Slot) time.Time {
	if ff, ok := s.files[SlotFile(slot)]; ok && !ff.when.IsZero() {
		return ff.when
	}
	return slot.Time
}

// ShownObjects is chart i's shown planets: o narrowed to the chart's marks,
// or o with no narrowing when it has none. Every surface that draws one
// chart's planets reads it (its Aspects, its report, its own wheel, its
// Timeline searches, its side of a pair); nothing else reads a chart's marks
// to decide what is drawn.
func (s Sitting) ShownObjects(i int, o recipe.ObjectPolicy) recipe.ObjectPolicy {
	o.Only = nil
	if s.slots == nil {
		return o
	}
	if sel := s.slots.SelectedObjects(i); len(sel) > 0 {
		nums := make([]int, len(sel))
		for j, ob := range sel {
			nums[j] = ob.Number
		}
		o.Only = recipe.NewObjectSet(nums...)
	}
	return o
}

// ShownLens is chart i's own lens with its shown planets (ShownObjects): the
// lens of every surface that draws that chart alone. Out of range, the
// sitting's lens.
func (s Sitting) ShownLens(i int) question.Lens {
	if s.slots == nil || i < 0 || i >= len(s.slots.All()) {
		return s.lens
	}
	l := s.OwnLens(s.slots.All()[i])
	l.Objects = s.ShownObjects(i, l.Objects)
	return l
}

// OwnLens is the sitting's lens with slot's own house system, zodiac and form
// of the Nodes and Lilith. A chart with no file takes what was chosen for it
// until quit, else the sitting's. Houses: the session's record made for this chart's
// moment, else the system the chart's file names, else the sitting's. Zodiac:
// the record, else the zodiac the file names, else the sitting's. Nodes: the
// record, else the form the file states, else the sitting's. Every chart is
// shown in its own, selected or not; only a comparison borrows another's
// (PairLens). A nil slot has the sitting's.
func (s Sitting) OwnLens(slot *store.Slot) question.Lens {
	l := s.lens
	if slot == nil {
		return l
	}
	if v, ok := s.volatileLens(slot, l); ok {
		return v
	}
	rec, found := s.record(slot)
	ff, read := s.files[SlotFile(slot)]
	switch {
	case found && rec.HasHouses:
		l.Houses, l.HousesChosen = rec.Houses, true
	case read && ff.hasHouses:
		l.Houses = ff.houses
	}
	if found && rec.HasZodiac {
		if z, ok := recipe.ParseZodiacRecord(rec.Zodiac); ok {
			l.Zodiac, l.ZodiacChosen = z, !slot.Floating
		}
	}
	if !l.ZodiacChosen && !slot.Floating && slot.Chart.Clock.ZodiacSet {
		l.Zodiac = slot.Chart.Clock.Zodiac
	}
	switch {
	case found && rec.HasNodes:
		l.Objects.Nodes = rec.Nodes
	case read && ff.nodesStated:
		l.Objects.Nodes = ff.nodes
	}
	return l
}

// PairLens is the lens a comparison is cast in: the frame's own, the base the
// cursor's chart is read in ("② in ①" on ② is ②'s bodies in ①'s houses), and
// outside a pair the cursor's own. Now is never a base.
func (s Sitting) PairLens(sc Scene) question.Lens {
	if sc.Comparing && sc.Frame != nil {
		return s.OwnLens(sc.Frame)
	}
	return s.OwnLens(sc.Cursor)
}

// ShownZodiac is the one zodiac on screen: while a pair is shown its base's
// (PairLens), which its columns, a body's Details and the Timeline all speak;
// otherwise the cursor's chart's own (operator, 2026-12-12).
// MonthsLens is the lens the Moon's months are searched in, one for every
// reader of them (the Timeline, the Moon's void in Bodies, the phase keys):
// the cursor chart's own, in the zodiac on screen.
func (s Sitting) MonthsLens() question.Lens {
	l := s.CursorLens()
	l.Zodiac = s.ShownZodiac()
	return l
}

func (s Sitting) ShownZodiac() recipe.Zodiac { return s.PairLens(s.Scene()).Zodiac }

// CursorLens is the lens of the chart under the cursor.
func (s Sitting) CursorLens() question.Lens {
	if s.slots == nil || s.cursor < 0 || s.cursor >= len(s.slots.All()) {
		return s.lens
	}
	return s.OwnLens(s.slots.All()[s.cursor])
}

// withFile is files with the read of file replaced; files is not changed.
func withFile(files map[string]fileFrame, file string, ff fileFrame) map[string]fileFrame {
	out := make(map[string]fileFrame, len(files)+1)
	for k, v := range files {
		out[k] = v
	}
	out[file] = ff
	return out
}

// rekeyed is records with those of from moved to to; a record of to that
// exists already wins. records is not changed.
func rekeyed(records []store.FrameRecord, from, to string) []store.FrameRecord {
	if from == to || from == "" || to == "" {
		return records
	}
	has := slices.ContainsFunc(records, func(r store.FrameRecord) bool { return sameRecord(r, to, false) })
	out := make([]store.FrameRecord, 0, len(records))
	for _, r := range records {
		if sameRecord(r, from, false) {
			if has {
				continue
			}
			r.File = to
		}
		out = append(out, r)
	}
	return out
}

// unresolved is why slot's chart has no house system yet: its file could not be
// read and no record made for its moment names its houses.
func (s Sitting) unresolved(slot *store.Slot) (why string, ok bool) {
	why, bad := s.failed[SlotFile(slot)]
	if !bad || SlotFile(slot) == "" {
		return "", false
	}
	if rec, found := s.record(slot); found && rec.HasHouses {
		return "", false
	}
	return why, true
}

// UnresolvedCursor is the file and the reason when the chart under the cursor
// has no house system yet.
func (s Sitting) UnresolvedCursor() (file, why string, ok bool) {
	if s.slots == nil || s.cursor < 0 || s.cursor >= len(s.slots.All()) {
		return "", "", false
	}
	slot := s.slots.All()[s.cursor]
	why, ok = s.unresolved(slot)
	return SlotFile(slot), why, ok
}

// Unresolved is the file and the reason of the first chart the scene needs
// that has no house system yet: the cursor's and, while comparing, every shown
// chart's (each is cast in its own, and the frame's carries the comparison).
func (s Sitting) Unresolved(sc Scene) (file, why string, ok bool) {
	need := []*store.Slot{sc.Cursor}
	if sc.Comparing {
		need = append(need, sc.Shown...)
	}
	for _, slot := range need {
		if why, ok := s.unresolved(slot); ok {
			return SlotFile(slot), why, true
		}
	}
	return "", "", false
}

// withFailure is failed with file's reason set, or cleared when set is false;
// failed is not changed.
func withFailure(failed map[string]string, file, why string, set bool) map[string]string {
	out := make(map[string]string, len(failed)+1)
	for k, v := range failed {
		if k != file {
			out[k] = v
		}
	}
	if set {
		out[file] = why
	}
	return out
}
