package screen

import (
	"strconv"
	"strings"
	"testing"
)

// Each check of fieldProblems fails by name on a listing that breaks it, and
// passes on the same listing whole (item 7 of Sprint IIa).
func TestTheFieldListChecksFailByName(t *testing.T) {
	have := map[string]string{
		"p.S.owner": "p.Thing",
		"p.S.part":  "bool",
		"p.S.copy":  "p.Thing",
		"p.S.mach":  "func(...)",
	}
	copies := func(n int) string {
		var b strings.Builder
		for i := range n {
			id := "p.C.c" + strconv.Itoa(i)
			have[id] = "p.Other"
			b.WriteString(id + " copy store.Slot.Location N1\n")
		}
		return b.String()
	}
	fill := copies(fieldCopiesCeiling - 1)
	whole := "p.S.owner owns thing\np.S.part part p.S.owner\np.S.copy copy p.S.owner known1\np.S.mach machinery\n" + fill
	if p, _ := fieldProblems(have, whole); len(p) > 0 {
		t.Fatalf("the whole listing: %q", p)
	}
	for _, tc := range []struct{ what, from, to, want string }{
		{"a field with no line", "p.S.mach machinery\n", "", "p.S.mach is not listed"},
		{"a line naming no field", "p.S.mach machinery\n", "p.S.mach machinery\np.S.gone machinery\n", "lists p.S.gone, which is no field"},
		{"a copy of no owner", "copy p.S.owner known1", "copy p.S.mach known1", "p.S.copy copies p.S.mach, which is not an owner"},
		{"a copy with no census line", "copy p.S.owner known1", "copy p.S.owner", "copy names its owner, then its census line"},
		{"a part of no owner", "part p.S.owner", "part p.S.mach", "p.S.part is part of p.S.mach, which owns no fact"},
		{"two owners of one fact", "p.S.mach machinery", "p.S.mach owns thing", `fact "thing" is owned by both p.S.owner and p.S.mach`},
		{"machinery holding an owned fact", "p.S.copy copy p.S.owner known1", "p.S.copy machinery", "p.S.copy is machinery and holds a p.Thing, as p.S.owner does"},
		{"one copy more", "p.S.mach machinery\n", "p.S.mach copy p.S.owner known2\n", "second owners went from " + strconv.Itoa(fieldCopiesCeiling) + " to " + strconv.Itoa(fieldCopiesCeiling+1)},
		{"one copy fewer", "p.S.copy copy p.S.owner known1", "p.S.copy owns other", "lower fieldCopiesCeiling to " + strconv.Itoa(fieldCopiesCeiling-1)},
	} {
		if !strings.Contains(whole, tc.from) {
			t.Fatalf("%s: the listing holds no %q", tc.what, tc.from)
		}
		p, _ := fieldProblems(have, strings.Replace(whole, tc.from, tc.to, 1))
		if !strings.Contains(strings.Join(p, "\n"), tc.want) {
			t.Errorf("%s: %q, want %q", tc.what, p, tc.want)
		}
	}
}
