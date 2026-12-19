package screen

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/preview"
	"github.com/cruiserxyz/sextile/internal/question"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/internal/screen/state"
)

// wheelSeam is the wheel's seams stubbed: each render, publish, open and close
// the screen asks for, and what the publish answers. A run the screen cancelled
// still draws to its end here, so the last picture drawn may be one it left:
// shown holds the pictures it published, in order.
type wheelSeam struct {
	mu        sync.Mutex
	drawing   sync.WaitGroup
	late      chan struct{} // when set, a picture of one chart ends only once this is closed
	begun     chan struct{} // told, when a picture waits for late, that its drawing began
	shown     []wheelDrawn
	renders   [][]question.At
	formats   []recipe.ImageFormat
	published []uint64
	numbers   []uint64
	lenses    []question.Lens
	opened    []uint64
	closed    int
	ended     int
	addr      string
	pubErr    error
	renderErr error
	viewerEnd <-chan error
}

// wheelDrawn is one picture: what it was drawn from.
type wheelDrawn struct {
	charts []question.At
	lens   question.Lens
}

// pictures is the pictures shown so far, oldest first.
func (w *wheelSeam) pictures() []wheelDrawn {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.shown)
}

func stubWheel(t *testing.T) *wheelSeam {
	t.Helper()
	w := &wheelSeam{}
	render, publish, open, close, end := wheelRender, wheelPublish, wheelOpen, wheelClose, wheelEnd
	t.Cleanup(func() { wheelRender, wheelPublish, wheelOpen, wheelClose, wheelEnd = render, publish, open, close, end })
	wheelEnd = func() error { w.ended++; return nil }
	wheelRender = func(_ context.Context, charts []question.At, l question.Lens, f recipe.ImageFormat) ([]byte, []string, error) {
		w.drawing.Add(1)
		defer w.drawing.Done()
		if w.late != nil && len(charts) == 1 {
			select {
			case w.begun <- struct{}{}:
			default:
			}
			select {
			case <-w.late:
			case <-time.After(5 * time.Second):
				t.Error("no picture of the pair was drawn while one of a chart left behind was on its way")
			}
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		w.renders, w.formats, w.lenses = append(w.renders, charts), append(w.formats, f), append(w.lenses, l)
		return []byte(strconv.Itoa(len(w.renders) - 1)), []string{"astrolog"}, w.renderErr
	}
	wheelPublish = func(seq, n uint64, picture []byte) (string, <-chan error, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		i, err := strconv.Atoi(string(picture))
		if err != nil {
			t.Errorf("published %q, not a picture drawn here", picture)
			return "", nil, err
		}
		w.shown = append(w.shown, wheelDrawn{w.renders[i], w.lenses[i]})
		w.published, w.numbers = append(w.published, seq), append(w.numbers, n)
		return w.addr, w.viewerEnd, w.pubErr
	}
	wheelOpen = func(seq uint64) { w.opened = append(w.opened, seq) }
	wheelClose = func() error { w.closed++; return nil }
	return w
}

func wheelScreen(t *testing.T) (*chartsDriver, *wheelSeam) {
	t.Helper()
	t.Setenv("SEXTILE_PREVIEW_MODE", "")
	w := stubWheel(t)
	d, _ := chartsScreen(t, true, nil)
	d.m.st, _ = state.Step(d.m.st, state.StartDone{OK: true})
	d.m = withCharts(t, d.m, "Anna", "Bruno")
	d.settle()
	return d, w
}

func (d *chartsDriver) pressWheel() {
	d.t.Helper()
	d.key(runes(","), runes("x"))
	d.settle()
}

func logHas(m Model, line string) bool { return slices.Contains(m.Reports(), line) }

// The wheel follows what the screen shows (the-wheel-image.md): `, x` opens
// it on the chart under the cursor, served at an address the Log names once;
// a move to another chart draws that chart; `, x` again closes it, and a
// closed wheel asks for nothing.
func TestTheWheelFollowsTheScreenUntilClosed(t *testing.T) {
	d, w := wheelScreen(t)
	w.addr = "http://localhost:5307/"
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")

	d.pressWheel()
	if !slices.Equal(w.opened, []uint64{1}) || len(w.renders) != 1 || !slices.Equal(w.published, []uint64{1}) {
		t.Fatalf("after , x: opened %v, %d renders, published %v", w.opened, len(w.renders), w.published)
	}
	if d.m.st.Wheel().Kind != state.WheelOpen || !logHas(d.m, "the picture is at http://localhost:5307") {
		t.Fatalf("the wheel is %v; the Log says %q", d.m.st.Wheel().Kind, d.m.Reports())
	}
	if w.formats[0] != recipe.ImageSVG {
		t.Errorf("served at an address the picture is %v, want SVG", w.formats[0])
	}

	d.key(tea.KeyMsg{Type: tea.KeyUp})
	d.settle()
	if len(w.renders) != 2 || len(w.published) != 2 {
		t.Fatalf("a move to another chart: %d renders, %d publishes, want 2 and 2", len(w.renders), len(w.published))
	}
	if n := strings.Count(strings.Join(d.m.Reports(), "\n"), "the picture is at"); n != 1 {
		t.Errorf("the address is said %d times, want once", n)
	}

	d.pressWheel()
	if d.m.st.Wheel().Kind != state.WheelClosed || w.closed != 1 || !logHas(d.m, "the picture is no longer served") {
		t.Fatalf("after the second , x: the wheel is %v, closed %d times; the Log says %q", d.m.st.Wheel().Kind, w.closed, d.m.Reports())
	}
	d.key(tea.KeyMsg{Type: tea.KeyUp})
	d.settle()
	if len(w.renders) != 2 {
		t.Errorf("a closed wheel asked for a picture: %d renders", len(w.renders))
	}
}

// The terminal way has no address: the picture is PNG, the Log names none,
// and a second `, x` opens the viewer again rather than closing it.
func TestTheTerminalWheelOpensAgain(t *testing.T) {
	d, w := wheelScreen(t)
	d.pressWheel()
	if w.formats[0] != recipe.ImagePNG {
		t.Errorf("the terminal way's picture is %v, want PNG", w.formats[0])
	}
	if d.m.st.Wheel().Kind != state.WheelOpening || strings.Contains(strings.Join(d.m.Reports(), "\n"), "the picture is at") {
		t.Fatalf("the terminal wheel is %v; the Log says %q", d.m.st.Wheel().Kind, d.m.Reports())
	}
	d.pressWheel()
	if !slices.Equal(w.opened, []uint64{1, 2}) || w.closed != 0 || d.m.st.Wheel().Kind != state.WheelOpening {
		t.Errorf("a second , x: opened %v, closed %d, the wheel %v", w.opened, w.closed, d.m.st.Wheel().Kind)
	}
}

// A viewer the user closed, or a picture that cannot be drawn or shown, stops
// the following: nothing more is asked until the next `, x`. A failure is
// said; a closed viewer is the user's own doing and is not.
func TestTheWheelStopsWhenItCannotShow(t *testing.T) {
	for _, c := range []struct {
		name            string
		pubErr, rendErr error
		line            string
	}{
		{"closed viewer", preview.ErrViewerClosed, nil, ""},
		{"publish failed", errors.New("the terminal did not start"), nil, "the picture did not open in an image viewer"},
		{"render failed", nil, errors.New("astrolog stopped"), "the picture was not drawn, Astrolog could not render it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, w := wheelScreen(t)
			w.pubErr, w.renderErr = c.pubErr, c.rendErr
			before := len(d.m.Reports())
			d.pressWheel()
			if d.m.st.Wheel().Kind != state.WheelStopped {
				t.Fatalf("the wheel is %v, want stopped", d.m.st.Wheel().Kind)
			}
			if w.closed != 1 {
				t.Errorf("the preview was closed %d times at the stop, want once: a stopped wheel serves nothing", w.closed)
			}
			lines := d.m.Reports()[before:]
			if c.line == "" && len(lines) != 0 || c.line != "" && !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, c.line) }) {
				t.Errorf("the Log says %q, want %q", lines, c.line)
			}
			n := len(w.renders)
			d.key(tea.KeyMsg{Type: tea.KeyUp})
			d.settle()
			if len(w.renders) != n {
				t.Errorf("a stopped wheel asked for a picture")
			}
			w.pubErr, w.renderErr = nil, nil
			d.pressWheel()
			if len(w.renders) != n+1 {
				t.Errorf("a press after the stop asked %d pictures, want one", len(w.renders)-n)
			}
		})
	}
}

// The terminal viewer's end reaches the screen when it happens, not at the
// next picture: the wheel stops at once, and a viewer that never showed the
// picture is said in the Log; one the user closed is not.
func TestTheTerminalViewersEndStopsTheWheelAtOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		end  error
		line string
	}{
		{"never shown", &preview.ViewerFailed{Status: 4}, "the picture did not open in an image viewer, the viewer stopped with error 4"},
		{"closed", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, w := wheelScreen(t)
			end := make(chan error, 1)
			w.viewerEnd = end
			d.pressWheel()
			if d.m.st.Wheel().Kind != state.WheelOpening {
				t.Fatalf("setup: the wheel is %v, want opening", d.m.st.Wheel().Kind)
			}
			before := len(d.m.Reports())
			end <- c.end
			for len(d.cmds) > 0 {
				d.step()
			}
			if d.m.st.Wheel().Kind != state.WheelStopped || w.closed != 1 {
				t.Fatalf("after the viewer's end the wheel is %v, closed %d; want stopped, closed once", d.m.st.Wheel().Kind, w.closed)
			}
			lines := d.m.Reports()[before:]
			if c.line == "" && len(lines) != 0 || c.line != "" && !slices.Contains(lines, c.line) {
				t.Errorf("the Log says %q, want %q", lines, c.line)
			}
		})
	}
}

// A second press on a live viewer reuses it, and a publish of it that is
// fenced hands nothing: its end still stops the press that follows now. The
// end of a viewer since replaced does nothing.
func TestTheViewersEndStopsWhicheverPressFollows(t *testing.T) {
	d, w := wheelScreen(t)
	end := make(chan error, 1)
	w.viewerEnd = end
	d.pressWheel()
	// the watch waits for the viewer's end, as it does beside the program
	if len(d.cmds) != 1 {
		t.Fatalf("setup: %d commands out after the first press, want the watch alone", len(d.cmds))
	}
	watch := d.cmds[0]
	d.cmds = nil
	d.pressWheel()
	if d.m.st.Wheel().Seq != 2 || d.m.st.Wheel().Kind != state.WheelOpening {
		t.Fatalf("setup: the wheel is %+v, want press 2 opening", d.m.st.Wheel())
	}
	if len(d.cmds) != 0 {
		t.Fatalf("the second publish of the same viewer started %d more commands, want none", len(d.cmds))
	}
	end <- &preview.ViewerFailed{Status: 4}
	d.deliver(watch())
	if d.m.st.Wheel().Kind != state.WheelStopped || !logHas(d.m, "the picture did not open in an image viewer, the viewer stopped with error 4") {
		t.Fatalf("after the viewer's end the wheel is %v, the Log %q", d.m.st.Wheel().Kind, d.m.Reports())
	}

	// a new viewer replaces the watch; the old one's end does nothing then
	newer := make(chan error, 1)
	w.viewerEnd = newer
	d.pressWheel()
	if d.m.viewerEnd != (<-chan error)(newer) {
		t.Fatalf("the screen did not watch the new viewer")
	}
	before := len(d.m.Reports())
	d.m = d.m.onViewerEnded(viewerEndedMsg{ended: end, err: &preview.ViewerFailed{Status: 4}})
	if d.m.st.Wheel().Kind != state.WheelOpening || len(d.m.Reports()) != before {
		t.Fatalf("the end of a viewer since replaced acted: the wheel %v, the Log %q", d.m.st.Wheel().Kind, d.m.Reports()[before:])
	}

	// a failure is said even when a refresh found the viewer closed first
	d.m = d.m.stopWheel(d.m.st.Wheel().Seq)
	d.m = d.m.onViewerEnded(viewerEndedMsg{ended: newer, err: &preview.ViewerFailed{Status: 5}})
	if !logHas(d.m, "the picture did not open in an image viewer, the viewer stopped with error 5") {
		t.Fatalf("a failure after a refresh's stop went unsaid: %q", d.m.Reports())
	}
}

// A pair is drawn as its bi-wheel, the base first (Astrolog's inner ring),
// and the Log says which chart is read in which, once.
// The pictures of the charts passed on the way end after the pair's, and are
// not shown.
func TestTheWheelDrawsThePairAsABiWheel(t *testing.T) {
	d, w := wheelScreen(t)
	d.pressWheel()
	w.late, w.begun = make(chan struct{}), make(chan struct{}, 1)
	render := wheelRender
	var pairDrawn sync.Once
	wheelRender = func(ctx context.Context, charts []question.At, l question.Lens, f recipe.ImageFormat) ([]byte, []string, error) {
		img, argv, err := render(ctx, charts, l, f)
		if len(charts) == 2 {
			pairDrawn.Do(func() { close(w.late) })
		}
		return img, argv, err
	}
	up, down := tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}
	d.key(up, up, up)
	select {
	case <-w.begun:
	case <-time.After(5 * time.Second):
		t.Fatal("no picture of a chart passed on the way was begun")
	}
	d.key(spaceKey, down, spaceKey)
	d.settle()
	w.drawing.Wait()
	d.settle()
	if len(w.renders[len(w.renders)-1]) != 1 {
		t.Fatal("no picture of one chart ended after the pair's: the order this test is about did not happen")
	}
	shown := w.pictures()
	last := shown[len(shown)-1].charts
	if len(last) != 2 {
		t.Fatalf("with Anna and Bruno selected and the cursor on Bruno the wheel shows %d charts, want the pair's two", len(last))
	}
	if last[0].JD >= last[1].JD {
		t.Errorf("the pair's charts are drawn Bruno first: %v", last)
	}
	var shows []string
	for _, l := range d.m.Reports() {
		if strings.Contains(l, "Bruno in") && strings.Contains(l, "Anna") {
			shows = append(shows, l)
		}
	}
	if len(shows) != 1 {
		t.Errorf("the Log says what the pair's picture shows %d times: %q", len(shows), d.m.Reports())
	}
}

// A chart's own wheel draws only the bodies marked in it, as its own tab
// shows them; a chart with none marked draws them all.
func TestTheWheelOfAMarkedChartDrawsItsMarks(t *testing.T) {
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")
	w := stubWheel(t)
	w.addr = "http://localhost:5307/"
	d, _ := removeScreen(t, openChart{file: "anna.as", text: annaPool, bodies: []string{"Mars"}},
		openChart{file: "bob.as", text: bobPool})
	for _, c := range []struct {
		name string
		want []int
	}{{"Anna", []int{mars.Number}}, {"Bob", nil}} {
		n := len(w.pictures())
		d.cursorOn(c.name)
		if d.m.st.Wheel().Kind == state.WheelClosed {
			d.key(",").key("x")
		}
		d.settle()
		shown := w.pictures()
		if len(shown) == n {
			t.Fatalf("%s: no picture shown", c.name)
		}
		if got := shown[len(shown)-1].lens.Objects.Only.Members(); !slices.Equal(got, c.want) {
			t.Errorf("%s's wheel draws %v, want %v", c.name, got, c.want)
		}
	}
}

// Quit ends the preview at the key, its viewer and file with it, so a
// picture on its way is not shown after the key.
func TestQuitClosesTheWheel(t *testing.T) {
	d, w := wheelScreen(t)
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")
	w.addr = "http://localhost:5307/"
	d.pressWheel()
	d.m.quit()
	if w.ended != 1 {
		t.Fatalf("quit ended the preview %d times, want once", w.ended)
	}
}

// A switch to another session closes the wheel and its preview at once: the
// session left is another client's, and its picture is not served on.
func TestASwitchClosesTheWheel(t *testing.T) {
	d, w := wheelScreen(t)
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")
	w.addr = "http://localhost:5307/"
	d.pressWheel()
	closed := w.closed
	m, _ := d.m.beginSwitch("s_b")
	d.m = m.(Model)
	if d.m.st.Wheel().Kind != state.WheelClosed || w.closed != closed+1 {
		t.Fatalf("after the switch began: the wheel is %v, the preview closed %d times", d.m.st.Wheel().Kind, w.closed-closed)
	}
}
