package state

import (
	"go/ast"
	"go/token"
	"sort"
	"strings"
	"testing"
)

// unsetFields are the event fields no sender outside the tests sets, each with
// why. The list may only shrink: a field a sender sets comes off it. The
// events on notSentYet are left out whole.
var unsetFields = map[string]string{
	"Answer.Moment": "the pressed anchor of 0036, not built (0121), with Press",
}

// TestEveryEventFieldIsSet holds that every field of every event is set by a
// sender that is not a test, or is listed in unsetFields with its reason. It
// reads the senders' literals, so it says a field is set, not that it
// matters: a field no sender sets is a fact the statechart is told to keep
// and never is.
func TestEveryEventFieldIsSet(t *testing.T) {
	fields := eventFields(t)
	if len(fields) == 0 {
		t.Fatal("read no event field of the statechart: the reader is broken")
	}
	set := readEventFlow(t, moduleRoot(t)).set
	var problems []string
	for _, f := range fields {
		event := strings.SplitN(f, ".", 2)[0]
		if _, unsent := notSentYet[event]; unsent {
			continue
		}
		_, listed := unsetFields[f]
		switch {
		case !set[f] && !listed:
			problems = append(problems, "the event field "+f+" is set by no sender outside the tests")
		case set[f] && listed:
			problems = append(problems, "the event field "+f+" is set now: take it off unsetFields")
		}
	}
	known := map[string]bool{}
	for _, f := range fields {
		known[f] = true
	}
	for f := range unsetFields {
		if !known[f] {
			problems = append(problems, "unsetFields names "+f+", which is no event field")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// eventFields are "Event.Field" for every field of every event type of this
// package.
func eventFields(t *testing.T) []string {
	t.Helper()
	events := map[string]bool{}
	for _, e := range eventTypes(t) {
		events[e] = true
	}
	var out []string
	for _, f := range parseDir(t, ".") {
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.TYPE {
				continue
			}
			for _, sp := range g.Specs {
				ts := sp.(*ast.TypeSpec)
				st, ok := ts.Type.(*ast.StructType)
				if !ok || !events[ts.Name.Name] {
					continue
				}
				for _, fl := range st.Fields.List {
					for _, n := range fl.Names {
						out = append(out, ts.Name.Name+"."+n.Name)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}
