package sitting

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/store"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// choices.go is what the five choosers change: a chart's own
// house system, zodiac and form of the Nodes and Lilith, recorded per chart;
// the aspects and bodies the lens draws; and the chosen view. A chart with no
// file keeps its choice in the sitting until quit; every other choice is in
// what ToWrite gives the session.

// Target names the chart a choice is for: the chart at Index when it still
// holds Chart (Now when Floating), else the open chart that holds Chart.
// Applied only to the consultation it was asked under (Sitting).
type Target struct {
	Index    int
	Chart    store.SessionChart
	Floating bool
	Sitting  uint64
}

// TargetAt is the target for chart i of this sitting; ok is false when there
// is no chart i.
func (s Sitting) TargetAt(i int) (Target, bool) {
	if s.slots == nil || i < 0 || i >= len(s.slots.All()) {
		return Target{}, false
	}
	slot := s.slots.All()[i]
	return Target{Index: i, Chart: slot.Chart, Floating: slot.Floating, Sitting: s.id}, true
}

// slotOf is the chart t names now, nil when it is gone or the sitting is
// another: Now, a chart file by its file or the file it was given since (a
// restore's copy taken, a reread), a chart with no file by its id, name and
// moment.
func (s Sitting) slotOf(t Target) *store.Slot {
	if s.slots == nil || t.Sitting != s.id {
		return nil
	}
	is := func(c *store.Slot) bool {
		switch {
		case t.Floating || c.Floating:
			return t.Floating && c.Floating
		case t.Chart.Source.File != "":
			return c.Chart.Source.File != "" && c.Chart.Source == s.sourceNow(t.Chart.Source)
		}
		return c.Chart.Source.File == "" && c.Chart.ID == t.Chart.ID && c.Chart.Name == t.Chart.Name && c.Chart.When.Equal(t.Chart.When)
	}
	all := s.slots.All()
	if t.Index >= 0 && t.Index < len(all) && is(all[t.Index]) {
		return all[t.Index]
	}
	if i := slices.IndexFunc(all, is); i >= 0 {
		return all[i]
	}
	return nil
}

// sourceNow is the source the open chart that held src holds now: src
// followed through every ChartReplaced since the charts were set up.
func (s Sitting) sourceNow(src store.ChartSource) store.ChartSource {
	for range len(s.moved) {
		next, ok := s.moved[src]
		if !ok {
			break
		}
		src = next
	}
	return src
}

// withMove is moved with from leading to to; to leads nowhere any more, so
// no chain turns back on itself. moved is not changed.
func withMove(moved map[store.ChartSource]store.ChartSource, from, to store.ChartSource) map[store.ChartSource]store.ChartSource {
	if from == to || from.File == "" {
		return moved
	}
	out := make(map[store.ChartSource]store.ChartSource, len(moved)+1)
	for k, v := range moved {
		if k != to {
			out[k] = v
		}
	}
	out[from] = to
	return out
}

// HousesChosen casts the target chart in Houses (the houses chooser's Enter):
// the session's record for it, or, for a chart with no file, a choice held
// until quit.
type HousesChosen struct {
	Target
	Houses recipe.HouseSystem
}

// ZodiacChosen casts the target chart in Zodiac, as HousesChosen does, its
// houses left as they are.
type ZodiacChosen struct {
	Target
	Zodiac recipe.Zodiac
}

// NodesChosen casts the target chart's Nodes and Lilith in Nodes. The chart's
// home form (HomeNodes) removes the session's choice instead; a record left
// with no houses, zodiac or form goes.
type NodesChosen struct {
	Target
	Nodes recipe.NodeForm
}

// AspectsChosen is the aspects the lens counts, every chart's: a tick of the
// aspects chooser, or its close. An explicit policy is the session's own
// choice; the zero policy leaves Astrolog's own set.
type AspectsChosen struct{ Policy recipe.AspectPolicy }

// BodiesChosen is the bodies the lens draws, every chart's: a tick of the
// bodies chooser, or its close. A policy that selects no body is no choice:
// the lens draws its default bodies. The form of the Nodes and Lilith stays
// the lens's.
type BodiesChosen struct{ Policy recipe.ObjectPolicy }

// DefaultBodies is the bodies chooser's Restore row: the lens draws its
// default bodies and the session keeps no choice of its own, the names it
// kept from its `drawn:` line included.
type DefaultBodies struct{}

// DefaultsKept is `,cd` having written the aspects and bodies as the settings
// file's: the defaults become those policies (nil: that part was not kept).
// Whether the session has a choice of its own is not touched.
type DefaultsKept struct {
	Aspects *recipe.AspectPolicy
	Bodies  *recipe.ObjectPolicy
}

// FramesKept records, for open chart files, the fields their records lacked
// (OpenFrames): each record names a chart file and its moment and only the
// fields to add. A record that exists is never changed field by field; one
// made for another moment of the file is replaced.
type FramesKept struct{ Open []store.FrameRecord }

// ViewChosen is the view the sitting is shown in, by its lens's name.
type ViewChosen struct{ Name string }

func (HousesChosen) action()  {}
func (ZodiacChosen) action()  {}
func (NodesChosen) action()   {}
func (AspectsChosen) action() {}
func (BodiesChosen) action()  {}
func (ViewChosen) action()    {}
func (DefaultBodies) action() {}

// volatileFrame is a choice for a chart with no file: it holds until quit.
type volatileFrame struct {
	houses               recipe.HouseSystem
	zodiac               recipe.Zodiac
	nodes                recipe.NodeForm
	hasHouses, hasZodiac bool
	hasNodes             bool
}

// volatileKey names a chart with no file across a rebuild of the slots.
func volatileKey(slot *store.Slot) string {
	return fmt.Sprintf("%s\x00%s\x00%d", slot.Chart.ID, slot.Chart.Name, slot.Time.UnixNano())
}

// HasNoFile says the chart t names has neither a file nor is Now: its choices
// hold until quit and the session does not keep them.
func (s Sitting) HasNoFile(t Target) bool {
	slot := s.slotOf(t)
	return slot != nil && !slot.Floating && SlotFile(slot) == ""
}

// HomeNodes is the form the chart takes with no choice of this session: what
// its file states (fromFile), else the sitting's lens.
func (s Sitting) HomeNodes(slot *store.Slot) (form recipe.NodeForm, fromFile bool) {
	if ff, ok := s.files[SlotFile(slot)]; ok && SlotFile(slot) != "" && ff.nodesStated {
		return ff.nodes, true
	}
	return s.lens.Objects.Nodes, false
}

// chosen is the records and the held choices with one frame choice applied
// to the chart t names: Now's record, a chart file's record
// made for the moment the file holds now (a record made for another moment
// carries nothing over), or a choice held until quit for a chart with no
// file. set changes a record, vol a held choice. Nothing of s is changed.
func (s Sitting) chosen(t Target, set func(*store.FrameRecord), vol func(*volatileFrame)) ([]store.FrameRecord, map[string]volatileFrame) {
	slot := s.slotOf(t)
	if slot == nil {
		return s.records, s.volatile
	}
	var rec store.FrameRecord
	switch file := SlotFile(slot); {
	case slot.Floating:
		rec, _ = s.findRecord("", true)
		rec.Floating, rec.File, rec.When = true, "", time.Time{}
	case file != "":
		var had bool
		rec, had = s.findRecord(file, false)
		moment := s.chartMoment(slot)
		if had && !SameRemembered(rec.When, moment) {
			rec = store.FrameRecord{}
		}
		rec.File, rec.Floating, rec.When = file, false, moment
	default:
		key := volatileKey(slot)
		v := s.volatile[key]
		vol(&v)
		out := make(map[string]volatileFrame, len(s.volatile)+1)
		for k, x := range s.volatile {
			if k != key {
				out[k] = x
			}
		}
		if v.hasHouses || v.hasZodiac || v.hasNodes {
			out[key] = v
		}
		return s.records, out
	}
	set(&rec)
	return withOrWithout(s.records, rec), s.volatile
}

// nodesChosen is chosen for a choice of form: the chart's home form takes the
// session's choice away.
func (s Sitting) nodesChosen(a NodesChosen) ([]store.FrameRecord, map[string]volatileFrame) {
	slot := s.slotOf(a.Target)
	if slot == nil {
		return s.records, s.volatile
	}
	if home, _ := s.HomeNodes(slot); a.Nodes == home {
		return s.chosen(a.Target,
			func(r *store.FrameRecord) { r.Nodes, r.HasNodes = recipe.NodesMean, false },
			func(v *volatileFrame) { v.nodes, v.hasNodes = recipe.NodesMean, false })
	}
	return s.chosen(a.Target,
		func(r *store.FrameRecord) { r.Nodes, r.HasNodes = a.Nodes, true },
		func(v *volatileFrame) { v.nodes, v.hasNodes = a.Nodes, true })
}

// findRecord is the session's record of a chart file, or Now's.
func (s Sitting) findRecord(file string, floating bool) (store.FrameRecord, bool) {
	i := slices.IndexFunc(s.records, func(r store.FrameRecord) bool { return sameRecord(r, file, floating) })
	if i < 0 {
		return store.FrameRecord{}, false
	}
	return s.records[i], true
}

// withOrWithout is records with rec in place of the record of the same chart,
// or added; a record holding no choice at all is taken out instead. records is
// not changed.
func withOrWithout(records []store.FrameRecord, rec store.FrameRecord) []store.FrameRecord {
	out := make([]store.FrameRecord, 0, len(records)+1)
	placed := false
	keep := rec.HasHouses || rec.HasZodiac || rec.HasNodes
	for _, r := range records {
		if sameRecord(r, rec.File, rec.Floating) {
			if keep && !placed {
				out = append(out, rec)
			}
			placed = true
			continue
		}
		out = append(out, r)
	}
	if keep && !placed {
		out = append(out, rec)
	}
	return out
}

// housesChosen and zodiacChosen are chosen for a house system and a zodiac.
func (s Sitting) housesChosen(a HousesChosen) ([]store.FrameRecord, map[string]volatileFrame) {
	if !a.Houses.Valid() {
		return s.records, s.volatile
	}
	return s.chosen(a.Target,
		func(r *store.FrameRecord) { r.Houses, r.HasHouses, r.From = a.Houses, true, store.FrameFromChosen },
		func(v *volatileFrame) { v.houses, v.hasHouses = a.Houses, true })
}

// A zodiac is chosen by name: an offset is a file's own, and a record holds
// none (RecordName).
func (s Sitting) zodiacChosen(a ZodiacChosen) ([]store.FrameRecord, map[string]volatileFrame) {
	if !a.Zodiac.Named() {
		return s.records, s.volatile
	}
	return s.chosen(a.Target,
		func(r *store.FrameRecord) { r.Zodiac, r.HasZodiac = a.Zodiac.RecordName(), true },
		func(v *volatileFrame) { v.zodiac, v.hasZodiac = a.Zodiac, true })
}

// bodiesPolicy is the lens's bodies after BodiesChosen: a policy that selects
// no body is the default bodies, and the form of the Nodes and Lilith stays
// the lens's.
func (s Sitting) bodiesPolicy(p recipe.ObjectPolicy) recipe.ObjectPolicy {
	if p.Baseline == recipe.Explicit && len(p.Selected()) == 0 {
		p = s.DefaultBodies()
	}
	p = cloneObjects(p)
	p.Nodes = s.lens.Objects.Nodes
	return p
}

// DefaultAspects is the aspects counted while the session has no choice of
// its own: the settings file's, else Astrolog's own (the zero policy).
func (s Sitting) DefaultAspects() recipe.AspectPolicy { return cloneAspects(s.defAspects) }

// DefaultBodies is the bodies drawn while the session has no choice of its
// own: the settings file's, else the lens's built-in bodies; the form of the
// Nodes and Lilith is the lens's.
func (s Sitting) DefaultBodies() recipe.ObjectPolicy {
	p := Defaults{Bodies: s.defBodies}.BodiesOrBuiltIn()
	p.Nodes = s.lens.Objects.Nodes
	return p
}

// DefaultBodiesSet says the default bodies are the settings file's (or kept by
// `,cd`), not the lens's built-in ones.
func (s Sitting) DefaultBodiesSet() bool {
	return !Defaults{Bodies: s.defBodies}.bodiesUnset()
}

func (d Defaults) bodiesUnset() bool {
	p := d.Bodies
	return p.Baseline == recipe.AstrologDefault && len(p.Add) == 0 && len(p.Remove) == 0 && len(p.Selection) == 0 && len(p.Only) == 0
}

// BodiesOrBuiltIn is the default bodies, the lens's built-in ones where none
// is set.
func (d Defaults) BodiesOrBuiltIn() recipe.ObjectPolicy {
	p := d.Bodies
	if d.bodiesUnset() {
		p = question.Hellenistic.Objects
	}
	return cloneObjects(p)
}

// AspectsOwn says the session has a choice of aspects of its own: the only
// case its `aspects:` line is written.
func (s Sitting) AspectsOwn() bool { return s.aspectsOwn }

// BodiesOwn is AspectsOwn for the drawn bodies and the `drawn:` line.
func (s Sitting) BodiesOwn() bool { return s.bodiesOwn }

func cloneAspects(p recipe.AspectPolicy) recipe.AspectPolicy {
	return recipe.AspectPolicy{Explicit: p.Explicit, Indices: slices.Clone(p.Indices)}
}

func cloneObjects(p recipe.ObjectPolicy) recipe.ObjectPolicy {
	p.Selection = slices.Clone(p.Selection)
	p.Add, p.Remove, p.Only = maps.Clone(p.Add), maps.Clone(p.Remove), maps.Clone(p.Only)
	return p
}

// sameAspects compares two policies by the aspects they count: an explicit
// policy counting what Astrolog's own set counts is no choice.
func (s Sitting) sameAspects(a, b recipe.AspectPolicy) bool {
	return slices.Equal(s.counted(a), s.counted(b))
}

// counted is the aspects p counts, ascending: its set when explicit, else the
// ones Astrolog counts that can count anything.
func (s Sitting) counted(p recipe.AspectPolicy) []int {
	if p.Explicit {
		return p.Selected()
	}
	var out []int
	for _, r := range s.lens.AspectRegistry.Rows() {
		if r.InForce && r.CountsAnything() {
			out = append(out, r.Kind.Index)
		}
	}
	slices.Sort(out)
	return out
}

// sameObjects compares two policies by what they draw: the profile, the form
// of the Nodes and the selection whatever its order; under a delta baseline
// the deltas.
func sameObjects(a, b recipe.ObjectPolicy) bool {
	if a.Baseline != b.Baseline || a.Nodes != b.Nodes || !slices.Equal(a.Selected(), b.Selected()) {
		return false
	}
	if a.Baseline != recipe.Explicit {
		return slices.Equal(a.Add.Members(), b.Add.Members()) && slices.Equal(a.Remove.Members(), b.Remove.Members())
	}
	return true
}

// OpenFrames is what `,cd` freezes: for every anchored
// chart with a file, the houses, zodiac and form of the Nodes it is shown in,
// for each of the three its record does not hold (none, or made for another
// moment of the file). Now and a chart with no file have none. A chart whose
// houses are not known yet has no houses entry.
func (s Sitting) OpenFrames() []store.FrameRecord {
	if s.slots == nil {
		return nil
	}
	var out []store.FrameRecord
	all := s.slots.All()
	for _, slot := range all[:s.slots.AnchoredCount()] {
		file := SlotFile(slot)
		if file == "" {
			continue
		}
		moment := s.chartMoment(slot)
		rec, had := s.findRecord(file, false)
		if had && !SameRemembered(rec.When, moment) {
			rec = store.FrameRecord{}
		}
		own := s.OwnLens(slot)
		keep := store.FrameRecord{File: file, When: moment}
		if _, bad := s.unresolved(slot); !rec.HasHouses && !bad {
			keep.Houses, keep.HasHouses, keep.From = own.Houses, true, store.FrameFromChosen
		}
		if !rec.HasZodiac && !unnamedOffset(slot) {
			keep.Zodiac, keep.HasZodiac = own.Zodiac.RecordName(), true
		}
		if !rec.HasNodes {
			keep.Nodes, keep.HasNodes = own.Objects.Nodes, true
		}
		if keep.HasHouses || keep.HasZodiac || keep.HasNodes {
			out = append(out, keep)
		}
	}
	return out
}

// unnamedOffset says the chart's file states a sidereal offset that no named
// ayanamsa has. No record can name it, and with none the file's own offset is
// what Astrolog casts in; a record of the zodiac shown would put the
// sitting's zodiac in its place.
func unnamedOffset(slot *store.Slot) bool {
	c := slot.Chart.Clock
	if !c.ZodiacSet {
		return false
	}
	return !c.Zodiac.Named()
}

// framesKept is the records with each of open filled in: a field the chart's
// record holds is not changed.
func (s Sitting) framesKept(open []store.FrameRecord) []store.FrameRecord {
	records := s.records
	for _, o := range open {
		if o.Floating || o.File == "" {
			continue
		}
		rec, had := s.recordIn(records, o.File)
		if had && !SameRemembered(rec.When, o.When) {
			rec = store.FrameRecord{}
		}
		rec.File, rec.Floating, rec.When = o.File, false, o.When
		if o.HasHouses && !rec.HasHouses {
			rec.Houses, rec.HasHouses, rec.From = o.Houses, true, o.From
		}
		if o.HasZodiac && !rec.HasZodiac {
			rec.Zodiac, rec.HasZodiac = o.Zodiac, true
		}
		if o.HasNodes && !rec.HasNodes {
			rec.Nodes, rec.HasNodes = o.Nodes, true
		}
		records = withOrWithout(records, rec)
	}
	return records
}

// recordIn is the record of a chart file in records.
func (s Sitting) recordIn(records []store.FrameRecord, file string) (store.FrameRecord, bool) {
	i := slices.IndexFunc(records, func(r store.FrameRecord) bool { return sameRecord(r, file, false) })
	if i < 0 {
		return store.FrameRecord{}, false
	}
	return records[i], true
}

// viewName is the view held for a lens name: "" for the built-in one.
func viewName(name string) string {
	if name == question.Hellenistic.Name {
		return ""
	}
	return name
}

// volatileLens is l with slot's choice held until quit, for a chart with no
// file; ok is false when it has none.
func (s Sitting) volatileLens(slot *store.Slot, l question.Lens) (question.Lens, bool) {
	if slot.Floating || SlotFile(slot) != "" {
		return l, false
	}
	v, ok := s.volatile[volatileKey(slot)]
	if !ok {
		return l, false
	}
	if v.hasHouses {
		l.Houses, l.HousesChosen = v.houses, true
	}
	if v.hasZodiac {
		l.Zodiac, l.ZodiacChosen = v.zodiac, true
	}
	if v.hasNodes {
		l.Objects.Nodes = v.nodes
	}
	return l, true
}

// View is the chosen view's name: "" for the built-in one.
func (s Sitting) View() string { return s.view }

// drawnNames is the session's `drawn:`: the
// drawn set as Astrolog's names in its number order while the bodies are the
// session's own choice, then the names this Astrolog does not know, kept
// verbatim; nil while the lens draws its default bodies and nothing is kept.
// A drawn set holding a name the line cannot carry is no choice of the
// session's (BodiesNotKept): nil.
func (s Sitting) drawnNames() []string {
	if !s.bodiesOwn || s.BodiesNotKept() != "" {
		return nil
	}
	var names []string
	if o := s.lens.Objects; o.Baseline == recipe.Explicit && !s.bodiesDefaulted {
		for _, n := range o.Selected() {
			if obj, ok := s.lens.Registry.ByNumber(n); ok {
				names = append(names, obj.Name)
			}
		}
	}
	return withKept(names, s.drawnKept)
}

// aspectNames is the session's `aspects:` (decision 0071), in `drawn:`'s form:
// while the aspects are the session's own choice, the counted aspects by
// Astrolog's names in its order, then the names this Astrolog does not know;
// empty but not nil for "none ticked", nil for no choice. A counted set
// holding a name the line cannot carry is no choice of the session's
// (AspectsNotKept): nil.
func (s Sitting) aspectNames() []string {
	p := s.lens.Aspects
	if !s.aspectsOwn || !p.Explicit && len(s.aspectsKept) == 0 || s.AspectsNotKept() != "" {
		return nil
	}
	names := []string{}
	if p.Explicit {
		for _, n := range p.Selected() {
			if r, ok := s.lens.AspectRegistry.ByIndex(n); ok {
				names = append(names, r.Kind.Name)
			}
		}
	}
	return withKept(names, s.aspectsKept)
}

// withKept is names, then each kept name it does not hold already: a name
// twice in a line reads back once, as another line.
func withKept(names, kept []string) []string {
	for _, k := range kept {
		if !slices.Contains(names, k) {
			names = append(names, k)
		}
	}
	return names
}

// LineCarries says a `drawn:` or `aspects:` line can carry name and read it
// back as the one entry it names: count is how many entries of the registry
// carry the name. A name two entries share, one with a comma, or one with a
// space at either end or empty, reads back as something else.
func LineCarries(name string, count int) bool {
	return count == 1 && name != "" && !strings.Contains(name, ",") && strings.TrimSpace(name) == name
}

// AspectsNotKept is the first counted aspect's name the `aspects:` line
// cannot carry (LineCarries) while the aspects are the session's own choice:
// the session then keeps no choice of its own. "" when the choice can be kept.
func (s Sitting) AspectsNotKept() string {
	p := s.lens.Aspects
	if !p.Explicit {
		return ""
	}
	for _, n := range p.Selected() {
		if r, ok := s.lens.AspectRegistry.ByIndex(n); ok && !LineCarries(r.Kind.Name, AspectsNamed(s.lens.AspectRegistry, r.Kind.Name)) {
			return r.Kind.Name
		}
	}
	return ""
}

// BodiesNotKept is AspectsNotKept for the drawn bodies and the `drawn:` line.
func (s Sitting) BodiesNotKept() string {
	o := s.lens.Objects
	if o.Baseline != recipe.Explicit {
		return ""
	}
	for _, n := range o.Selected() {
		if obj, ok := s.lens.Registry.ByNumber(n); ok && !LineCarries(obj.Name, ObjectsNamed(s.lens.Registry, obj.Name)) {
			return obj.Name
		}
	}
	return ""
}

// AspectsNamed is how many aspects of reg carry name: Astrolog lets a renamed
// aspect take another's name.
func AspectsNamed(reg aspect.AspectRegistry, name string) int {
	n := 0
	for _, r := range reg.Rows() {
		if r.Kind.Name == name {
			n++
		}
	}
	return n
}

// ObjectsNamed is how many objects of reg carry name.
func ObjectsNamed(reg aspect.Registry, name string) int {
	n := 0
	for _, o := range reg {
		if o.Name == name {
			n++
		}
	}
	return n
}

// AspectNames are the names of the selected aspects, in Astrolog's order, as
// a list in the settings file writes them, and the first a list cannot carry
// apart from the others (LineCarries), "" when it carries all.
func AspectNames(reg aspect.AspectRegistry, selected []int) (names []string, notCarried string) {
	for _, n := range selected {
		r, ok := reg.ByIndex(n)
		if !ok {
			continue
		}
		if notCarried == "" && !LineCarries(r.Kind.Name, AspectsNamed(reg, r.Kind.Name)) {
			notCarried = r.Kind.Name
		}
		names = append(names, r.Kind.Name)
	}
	return names, notCarried
}

// ObjectNames is AspectNames for bodies, in Astrolog's number order.
func ObjectNames(reg aspect.Registry, selected []int) (names []string, notCarried string) {
	for _, n := range selected {
		o, ok := reg.ByNumber(n)
		if !ok {
			continue
		}
		if notCarried == "" && !LineCarries(o.Name, ObjectsNamed(reg, o.Name)) {
			notCarried = o.Name
		}
		names = append(names, o.Name)
	}
	return names, notCarried
}
