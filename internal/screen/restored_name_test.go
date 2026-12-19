package screen

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/screen/ask"
)

// A restored chart's read row is named by the charts-folder file its copy was
// taken from, the same on every run, not by the copy's random name: the
// judge orders the engine's work by row name (decision 0045).
func TestARestoredReadIsNamedByItsChartsFolderFile(t *testing.T) {
	sessionSandbox(t)
	h := open(t)
	pool(t, "Kepler.as", "@AI800\n-qb Dec 27 1571 14:37 ST LMT 8:52E 48:45N\n")
	cp, err := h.Admit("Kepler.as", func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	m := Model{opt: Options{Session: h}}
	if !strings.HasPrefix(cp.File, "c_") || m.restoredName(cp.File) != "Kepler.as" {
		t.Errorf("the copy %s is named %q, want Kepler.as", cp.File, m.restoredName(cp.File))
	}
	if m.restoredName("Other.as") != "Other.as" {
		t.Errorf("a file no copy holds is named %q", m.restoredName("Other.as"))
	}
}

// keyRunner keeps the keys it is handed and runs nothing.
type keyRunner struct{ keys []ask.Key }

func (k *keyRunner) Go(key ask.Key, _ func()) { k.keys = append(k.keys, key) }
func (k *keyRunner) After(key ask.Key, _ time.Duration, _ func()) func() bool {
	k.keys = append(k.keys, key)
	return func() bool { return false }
}
func (k *keyRunner) Closing() {}

// The key a restored read hands the engine carries that name: the name itself
// is not enough, the row must use it.
func TestARestoredReadsKeyCarriesTheName(t *testing.T) {
	sessionSandbox(t)
	h := open(t)
	pool(t, "Kepler.as", "@AI800\n-qb Dec 27 1571 14:37 ST LMT 8:52E 48:45N\n")
	cp, err := h.Admit("Kepler.as", func(string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	k := &keyRunner{}
	m := Model{opt: Options{Session: h}, eng: ask.NewRun[tea.Msg](k)}
	m, row := m.fileRow(cp.File)
	row.Want(1, func(context.Context) (rechecked, error) { return rechecked{}, nil })
	if len(k.keys) != 1 || k.keys[0].Row != "read Kepler.as" {
		t.Errorf("the restored read's keys %+v, want the row read Kepler.as", k.keys)
	}
}
