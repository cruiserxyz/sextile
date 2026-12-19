package state

import "testing"

// A failure keeps the content drawn only when that content is of the chart
// that failed: the last landed or leading answer's chart, not the chart the
// surface last landed for. Here X landed, Y's older want led (Y's rows are
// drawn, dimmed), and the newest want, X's, fails: Y's rows are not drawn
// under X's name.
func TestAFailureKeepsOnlyTheFailedChartsRows(t *testing.T) {
	s := steps(fresh(), Want{Surface: text, W: 1}, Answer{Surface: text, W: 1, OK: true, Chart: "X"},
		Want{Surface: text, W: 2}, Want{Surface: text, W: 3}, Answer{Surface: text, W: 2, OK: true, Leading: true, Chart: "Y"})
	if s.surfaces[text].Drawn != "Y" {
		t.Fatalf("the leading answer drew %q, want Y", s.surfaces[text].Drawn)
	}
	if kept := FailedKeeps(steps(s, Answer{Surface: text, W: 3, Chart: "X"}), text); kept {
		t.Error("X failed and Y's rows were kept")
	}
	if kept := FailedKeeps(steps(s, Answer{Surface: text, W: 3, Chart: "Y"}), text); !kept {
		t.Error("Y failed and Y's own rows were not kept")
	}
}

// Two pairs of one chart are two things: a failure of the second keeps nothing
// of the first, and a failure of the same pair keeps its rows.
func TestAFailureOfAnotherPairKeepsNothing(t *testing.T) {
	s := steps(fresh(), Want{Surface: text, W: 1, Identity: true}, Answer{Surface: text, W: 1, OK: true, Chart: "X", Of: "X with Y"},
		Want{Surface: text, W: 2, Identity: true})
	if FailedKeeps(steps(s, Answer{Surface: text, W: 2, Chart: "X", Of: "X with Z"}), text) {
		t.Error("X with Z failed, the rows of X with Y are kept")
	}
	if !FailedKeeps(steps(s, Answer{Surface: text, W: 2, Chart: "X", Of: "X with Y"}), text) {
		t.Error("X with Y failed again, its own rows are not kept")
	}
	led := steps(s, Want{Surface: text, W: 3}, Answer{Surface: text, W: 2, OK: true, Leading: true, Chart: "X", Of: "X with Z"})
	if !FailedKeeps(steps(led, Answer{Surface: text, W: 3, Chart: "X", Of: "X with Z"}), text) {
		t.Error("X with Z led and then failed, its own rows are not kept")
	}
	if FailedKeeps(steps(led, Answer{Surface: text, W: 3, Chart: "X", Of: "X with Y"}), text) {
		t.Error("X with Z led and X with Y failed, the rows of X with Z are kept")
	}
}
