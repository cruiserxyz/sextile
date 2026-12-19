package screen

import (
	"strings"
	"testing"

	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// Rooted names each way the screen can come apart from its statechart, and a
// screen whose text landed through Update is rooted.
func TestRootedNamesEachDisagreement(t *testing.T) {
	landed := answer(wantText(textScreen(), 1), 1, false, question.Result{})
	if c := landed.st.Surfaces()[surfaceText].Content; c.Kind != state.Landed {
		t.Fatalf("the text did not land: %+v", c)
	}
	if err := landed.Rooted(); err != nil {
		t.Fatalf("a screen built by its messages is not rooted: %v", err)
	}
	opened := func() Model {
		next, _ := textScreen().openKeybindings(false)
		return next.(Model)
	}
	for _, c := range []struct {
		name string
		m    func() Model
		want string
	}{
		{"an open popup with no value", func() Model {
			m := textScreen()
			m.st, _ = state.Step(m.st, state.Open{Kind: "help"})
			return m
		}, "0 popup values for 1 open popups"},
		{"a popup value with no open popup", func() Model {
			m := opened()
			m.st, _ = state.Step(m.st, state.Close{Invocation: m.st.Popups()[0].Invocation})
			return m
		}, "1 popup values for 0 open popups"},
		{"a popup value of another kind", func() Model {
			m := opened()
			m.st, _ = state.Step(m.st, state.Replace{Invocation: m.st.Popups()[0].Invocation, Kind: "save"})
			return m
		}, "its value"},
		{"a landed surface with no answer", func() Model {
			m := landed
			m.answered = nil
			return m
		}, "with no answer"},
		{"a landed surface holding another want's answer", func() Model {
			m := landed
			m.answered = map[state.Surface]accepted{surfaceText: {want: 7, value: question.Result{}}}
			return m
		}, "its answer is want 7's"},
		{"a surface the screen names that is not registered", func() Model {
			m := landed
			m.views = map[state.Surface]any{"nowhere": 1}
			return m
		}, "the surface nowhere is not registered"},
	} {
		err := c.m().Rooted()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Rooted says %v, want %q", c.name, err, c.want)
		}
	}
}
