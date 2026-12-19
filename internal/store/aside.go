package store

import (
	"errors"
	"io/fs"
	"slices"
)

// A chart the session could not bring back is set aside, never lost: its
// entry moves from `charts:` to `aside:`, written back unchanged by every
// later write, until the same chart is opened again. Two things set a chart
// aside: the open, for a copy the index names that is no longer in the
// folder; and the screen, for a chart its restore could not stand up
// (PutAside).

// setAsideMissing is s with each copy the index names that the folder no
// longer holds taken out, and every chart naming it set aside, renamed to the
// charts-folder file the copy was taken from: the file a reopen takes. Only
// that case degrades. A copy with earlier versions kept stays refused (its
// versions would name a copy the index no longer has), as does every other
// fault checkChartFiles finds.
func (h *SessionHandle) setAsideMissing(s Session) (Session, []SessionSlot) {
	var aside []SessionSlot
	s.Aside = cloneSlots(s.Aside)
	copies := slices.Clone(s.Copies)
	for _, c := range s.Copies {
		_, err := h.fs.root.Lstat(c.File)
		if !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if slices.ContainsFunc(s.Revisions, func(r RevisionEntry) bool { return r.Of == c.File }) {
			continue
		}
		copies = slices.DeleteFunc(copies, func(k CopyEntry) bool { return k.File == c.File })
		var kept []SessionSlot
		for _, slot := range s.Slots {
			if slot.Chart.Source.Kind == ChartKindFile && slot.Chart.Source.File == c.File {
				slot.Chart.Source.File = c.OriginFile
				aside = append(aside, slot)
				continue
			}
			kept = append(kept, slot)
		}
		s.Slots = kept
		for i, a := range s.Aside {
			if a.Chart.Source.Kind == ChartKindFile && a.Chart.Source.File == c.File {
				s.Aside[i].Chart.Source.File = c.OriginFile
			}
		}
	}
	if len(copies) == len(s.Copies) {
		return s, nil
	}
	s.Copies = copies
	s.Aside = append(s.Aside, aside...)
	return s, aside
}

// SetAsideAtOpen are the charts this open set aside because their copy was
// gone: the restore says them once.
func (h *SessionHandle) SetAsideAtOpen() []SessionSlot {
	h.mu.Lock()
	defer h.mu.Unlock()
	return cloneSlots(h.openedAside)
}

// PutAside sets slot aside: the screen's restore could not stand it up. It is
// written by the next Write, whatever that Write is handed. A slot the index
// could not read back is refused, so no write is ever stopped by it. A chart
// whose copy is in the session's trash by now is named by the charts-folder
// file it was taken from, as a gone copy is.
func (h *SessionHandle) PutAside(slot SessionSlot) error {
	if err := readsBack([]byte(formatIndex(Session{Aside: []SessionSlot{slot}}))); err != nil || !slot.Usable {
		return errors.New("a chart entry the session cannot hold")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if f := slot.Chart.Source.File; slot.Chart.Source.Kind == ChartKindFile {
		if !slices.ContainsFunc(h.session.Copies, func(c CopyEntry) bool { return c.File == f }) {
			if i := slices.IndexFunc(h.session.Trash, func(t TrashEntry) bool { return t.Of == f }); i >= 0 {
				slot.Chart.Source.File = h.session.Trash[i].OriginFile
			}
		}
	}
	h.session.Aside = append(cloneSlots(h.session.Aside), cloneSlots([]SessionSlot{slot})...)
	return nil
}

// asideAfter is the records still set aside once s's charts are on screen: a
// record whose chart is open again through a copy in the session (the same
// copy, or one taken from its file, at the same moment, by the same name) is
// cleared, one record for each chart open; every other one stays, whatever s
// holds. A chart still waiting for its copy is not open again, and a twin on
// screen clears no record of another name.
func asideAfter(aside []SessionSlot, s Session) []SessionSlot {
	file := func(f string) string {
		if i := slices.IndexFunc(s.Copies, func(c CopyEntry) bool { return c.File == f }); i >= 0 {
			return s.Copies[i].OriginFile
		}
		return f
	}
	copied := func(f string) bool {
		return slices.ContainsFunc(s.Copies, func(c CopyEntry) bool { return c.File == f })
	}
	var kept []SessionSlot
	clearing := slices.Clone(s.Slots)
	for _, a := range aside {
		i := slices.IndexFunc(clearing, func(slot SessionSlot) bool {
			c := slot.Chart
			return c.Source.Kind == a.Chart.Source.Kind && copied(c.Source.File) && file(c.Source.File) == file(a.Chart.Source.File) &&
				c.ID == a.Chart.ID && c.When.Equal(a.Chart.When) && c.Name == a.Chart.Name
		})
		if i < 0 {
			kept = append(kept, a)
			continue
		}
		clearing = slices.Delete(clearing, i, i+1)
	}
	return kept
}
