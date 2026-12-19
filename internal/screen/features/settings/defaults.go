package settings

import (
	"slices"
	"strings"

	"github.com/cruiserxyz/sextile/internal/location"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/door"
	"github.com/cruiserxyz/sextile/internal/screen/features/choosers"
	file "github.com/cruiserxyz/sextile/internal/settings"
	"github.com/cruiserxyz/sextile/internal/sitting"
	"github.com/cruiserxyz/sextile/internal/ui/dialog"
)

// The five default rows (decisions 0086, 0097): Enter opens that chooser over
// the popup, titled as a default, and what is chosen there is written to the
// settings file at once and holds for every chart with no choice of its own;
// the charts that are open keep what they show.

// defaultChange is one change of a default, as a chooser hands it over.
type defaultChange struct {
	// same: the choice is the default in force, and the file sets the key or
	// not as before. Nothing is done.
	same bool
	// notCarried is a name the file's list cannot hold apart from the others.
	notCarried string
	// hold is the frame field the open charts keep.
	hold sitting.FramesHeld
	// pairs are the keys and values written, in one write; unset is the key
	// taken out instead.
	pairs [][2]string
	unset string
	// say is a line for the Log once the change is in force.
	say string
	// fault is why the change cannot be written at all; "" when it can.
	fault string
}

// keys are the keys the change writes.
func (c defaultChange) keys() []string {
	if c.unset != "" {
		return []string{c.unset}
	}
	out := make([]string, len(c.pairs))
	for i, kv := range c.pairs {
		out[i] = kv[0]
	}
	return out
}

// openDefault pushes the default chooser of the row key, false for a row that
// has none. A chooser that cannot open yet (Astrolog's lists not in) opens
// nothing.
func (p popup) openDefault(f door.Facts, inv uint64, key string, t *door.Act) bool {
	sit := f.Sitting()
	lens := sit.Lens()
	held := f.Settings()
	apply := func(f door.Facts, c defaultChange, t *door.Act) { p.applyDefault(f, inv, c, t) }
	// a frame default is unchanged when it is the one the settings held say,
	// the file's or the built-in one: what the row shows (an absent key stays
	// absent when its built-in value is chosen)
	heldHouses, _ := held.Houses()
	heldZodiac, _ := held.Zodiac()
	heldNodes, _ := held.Nodes()
	switch key {
	case file.KeyPlace:
		p.pushCity(f, inv, t, "")
	case "keys.leader":
		was := held.Leader()
		t.Push(choosers.CommandsKey(f, p.cfg.CommandsKeys, was, func(f door.Facts, k string, t *door.Act) {
			apply(f, defaultChange{same: k == was, pairs: [][2]string{{key, k}}}, t)
		}))
	case "colours.focus", "colours.cursor_row":
		kind, title, was := choosers.KindFocusColour, dialog.TitleFocusColour, held.FocusColour()
		if key == "colours.cursor_row" {
			kind, title, was = choosers.KindCursorRowColour, dialog.TitleCursorRowColour, held.CursorRowColour()
		}
		if was == "" {
			was = file.BuiltIn(key)
		}
		t.Push(choosers.Colour(f, kind, title, was, func(f door.Facts, c string, t *door.Act) {
			apply(f, defaultChange{same: c == was, pairs: [][2]string{{key, c}}}, t)
		}))
	case "chart.houses":
		t.Push(choosers.DefaultHouses(f, func(f door.Facts, h recipe.HouseSystem, t *door.Act) {
			apply(f, defaultChange{same: h == heldHouses, hold: sitting.FramesHeld{Houses: true},
				pairs: [][2]string{{"chart.houses", question.HouseName(h)}}}, t)
		}))
	case "chart.zodiac":
		t.Push(choosers.DefaultZodiac(f, func(f door.Facts, z recipe.Zodiac, t *door.Act) {
			apply(f, defaultChange{same: z == heldZodiac || !z.Valid(), hold: sitting.FramesHeld{Zodiac: true},
				pairs: [][2]string{{"chart.zodiac", z.Name()}}}, t)
		}))
	case "chart.nodes":
		t.Push(choosers.DefaultNodes(f, func(f door.Facts, n recipe.NodeForm, t *door.Act) {
			node, lilith := n.Words()
			apply(f, defaultChange{same: n == heldNodes, hold: sitting.FramesHeld{Nodes: true},
				pairs: [][2]string{{"chart.nodes", node}, {"chart.lilith", lilith}}}, t)
		}))
	case "chart.aspects":
		// what the chooser opens ticked: the default in force, resolved as the
		// chart resolves it (Astrolog's own while the file sets none)
		opened := choosers.OpenAspects(lens.AspectRegistry.Rows(), sit.DefaultAspects()).Policy().Selected()
		pop, ok := choosers.DefaultAspects(f, func(f door.Facts, a recipe.AspectPolicy, t *door.Act) {
			names, notCarried := sitting.AspectNames(lens.AspectRegistry, a.Selected())
			apply(f, defaultChange{
				same:       slices.Equal(a.Selected(), opened),
				notCarried: notCarried,
				pairs:      [][2]string{{"chart.aspects", strings.Join(names, ",")}},
			}, t)
		})
		if ok {
			t.Push(pop)
		}
	case "chart.bodies":
		pop, ok := choosers.DefaultBodies(f, func(f door.Facts, r choosers.BodiesResult, t *door.Act) {
			set := held.Set("chart.bodies")
			switch {
			case r.Unchanged:
				apply(f, defaultChange{same: true}, t)
			case r.Restore:
				apply(f, defaultChange{same: !set, unset: "chart.bodies"}, t)
			case len(r.Policy.Selected()) == 0:
				// a list of no bodies is no default: the built-in set is drawn
				apply(f, defaultChange{same: !set, unset: "chart.bodies", say: choosers.NoBodiesChosen}, t)
			default:
				names, notCarried := sitting.ObjectNames(lens.Registry, r.Policy.Selected())
				apply(f, defaultChange{
					same:       set && slices.Equal(r.Policy.Selected(), sit.DefaultBodies().Selected()),
					notCarried: notCarried,
					pairs:      [][2]string{{"chart.bodies", strings.Join(names, ",")}},
				}, t)
			}
		})
		if ok {
			t.Push(pop)
		}
	default:
		return false
	}
	return true
}

// applyDefault is one default change, in the order that never shows a chart
// in a frame it did not show: the open charts' holds into the session first
// (a hold only restates what a chart shows, and is never taken back), then
// the file in one write, then the settings held and the sitting's defaults.
// A write that returned nil is in force by what it wrote, the file not read
// again; after one that returned an error the file is read, and the change is
// in force only when it holds the choice, else the foot gives the write's
// cause. The popup inv takes the foot, or the Log does while inv is 0.
func (p popup) applyDefault(f door.Facts, inv uint64, c defaultChange, t *door.Act) {
	p.foot = ""
	defer func() {
		if f.Open(inv) {
			t.Replace(inv, p)
		} else if p.foot != "" {
			// a popup with no invocation yet has no foot to take it
			t.Say(door.GroupSettings, "Settings: "+p.foot)
		}
	}()
	if c.same {
		if c.say != "" {
			t.Say(door.GroupSettings, c.say)
		}
		return
	}
	if c.fault != "" {
		p.foot = "Not saved: " + c.fault
		return
	}
	if c.notCarried != "" {
		p.foot = "Not saved: your settings file cannot hold the name “" + c.notCarried + "” apart from the others"
		return
	}
	if c.hold != (sitting.FramesHeld{}) {
		sit := f.Sitting()
		if len(sit.Held(c.hold)) > 0 && p.cfg.Write != nil {
			if err := p.cfg.Write(sitting.Apply(sit, c.hold)); err != nil {
				p.foot = NotSaved(err)
				return
			}
		}
		t.Sitting(c.hold)
	}
	var err error
	if c.unset != "" {
		err = p.cfg.Unset(c.unset)
	} else {
		err = p.cfg.SetAll(c.pairs)
	}
	if err == nil {
		// published: the write itself says what the file holds now
		written, werr := file.Written(c.pairs)
		if werr != nil {
			p.foot = NotSaved(werr)
			return
		}
		t.SettingsWritten(written, c.keys()...)
		if c.say != "" {
			t.Say(door.GroupSettings, c.say)
		}
		return
	}
	// the write said it failed: the file says whether it holds the choice
	read, _, rerr := p.cfg.Read()
	if rerr != nil || !c.heldBy(read) {
		p.foot = NotSaved(err)
		return
	}
	t.SettingsWritten(read, c.keys()...)
	if c.say != "" {
		t.Say(door.GroupSettings, c.say)
	}
}

// heldBy says the file read holds what the change wrote.
func (c defaultChange) heldBy(read file.Settings) bool {
	if c.unset != "" {
		return !read.Set(c.unset)
	}
	for _, kv := range c.pairs {
		if !read.Holds(kv[0], kv[1]) {
			return false
		}
	}
	return true
}

// pushCity opens Now's city chooser over the popup inv, typed already
// searched. inv is 0 when the popup is pushed in the same act, before it has
// an invocation (Config.open).
func (p popup) pushCity(f door.Facts, inv uint64, t *door.Act, typed string) {
	held := f.Settings()
	t.Push(choosers.City(f, f.Atlas(), typed, func(f door.Facts, c location.PlaceInfo, t *door.Act) {
		p.applyDefault(f, inv, p.cityChange(held, c), t)
	}))
}

// cityChange is Now's city chosen as c: the place keys together
// (file.Settings.PlaceKeys), unchanged when c is the city the file holds.
// The screen moves Now once the file holds it (door.Act.SettingsWritten).
func (p popup) cityChange(held file.Settings, c location.PlaceInfo) defaultChange {
	pairs, fault := held.PlaceKeys(c)
	same := false
	if was, ok := held.Place(); ok {
		w := was.Place
		same = w.Name == c.Name && w.Country == c.Country && w.TZ == c.TZ && w.Lat == c.Lat && w.Lon == c.Lon
	}
	return defaultChange{same: same, fault: fault, pairs: pairs}
}
