package screen

import (
	"bufio"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/ui/keys"
)

// The key-spelling table: what st, xterm and tmux send for every
// non-printable key Sextile binds, read through Bubble Tea's own input reader
// and each screen's normalising step. A spelling the old screen took that the
// new one misses is a parity break and fails; a spelling neither takes waits
// for the operator's ruling in the table, and fails nothing.

var spellingTerminals = []string{"st", "xterm", "tmux"}

const spellingTable = "testdata/key-spellings.txt"

// oldNormalise is the old screen's step between Bubble Tea and the key match,
// copied as the reference (old model.go:2323, play c4607bad).
func oldNormalise(msg tea.Msg) tea.Msg {
	if s, ok := msg.(fmt.Stringer); ok &&
		fmt.Sprintf("%T", msg) == "tea.unknownCSISequenceMsg" &&
		s.String() == "?CSI[80]?" {
		return tea.KeyMsg{Type: tea.KeyDelete}
	}
	return msg
}

// newNormalise is the step Model.update applies to every message.
func newNormalise(msg tea.Msg) tea.Msg { return deleteFromKeypadNumericMode(msg) }

type spellingRow struct {
	line                    int
	terminal, name, bytes   string
	source, outcome, ruling string
}

func (r spellingRow) String() string {
	return fmt.Sprintf("%s:%d %s %q as %q", spellingTable, r.line, r.terminal, r.name, r.bytes)
}

func readSpellings(t *testing.T) []spellingRow {
	t.Helper()
	f, err := os.Open(spellingTable)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []spellingRow
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 5 {
			t.Fatalf("%s:%d: want 5 tab-separated fields, have %d", spellingTable, n, len(fields))
		}
		name, err1 := strconv.Unquote(fields[1])
		bytes, err2 := strconv.Unquote(fields[2])
		if err1 != nil || err2 != nil {
			t.Fatalf("%s:%d: the key name and the bytes are Go quoted strings", spellingTable, n)
		}
		r := spellingRow{line: n, terminal: fields[0], name: name, bytes: bytes, source: fields[3]}
		switch out := fields[4]; {
		case out == "takes" || out == "new-only":
			r.outcome = out
		case strings.HasPrefix(out, "neither: ") && strings.TrimSpace(out[len("neither: "):]) != "":
			r.outcome, r.ruling = "neither", strings.TrimSpace(out[len("neither: "):])
		default:
			t.Fatalf("%s:%d: the outcome is takes, new-only or `neither: <ruling or pending>`, not %q", spellingTable, n, out)
		}
		if r.source == "" {
			t.Fatalf("%s:%d: a row names its source", spellingTable, n)
		}
		rows = append(rows, r)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return rows
}

// spellingKeySet is every key name the table must cover: each key of
// keys.DefaultKeys() that is not one printable character, and every name
// pressedKey turns into its own key. A printable character is the same byte
// in every terminal.
func spellingKeySet() []string {
	set := map[string]bool{}
	km := reflect.ValueOf(keys.DefaultKeys())
	for i := 0; i < km.NumField(); i++ {
		b, ok := km.Field(i).Interface().(key.Binding)
		if !ok {
			continue
		}
		for _, k := range b.Keys() {
			if r, size := utf8.DecodeRuneInString(k); size == len(k) && strconv.IsPrint(r) {
				continue
			}
			set[k] = true
		}
	}
	for kt := tea.KeyType(-200); kt <= 127; kt++ {
		if kt == tea.KeyRunes {
			continue
		}
		if name := (tea.KeyMsg{Type: kt}).String(); pressedKey(name).Type == kt {
			set[name] = true
		}
	}
	names := make([]string, 0, len(set))
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// keyName is what a screen makes of the bytes: the key's name, or the type
// of the message when it is not a key.
func keyName(t *testing.T, bytes string, normalise func(tea.Msg) tea.Msg) string {
	t.Helper()
	msg := normalise(readOneInputMsg(t, bytes))
	if k, ok := msg.(tea.KeyMsg); ok {
		return k.String()
	}
	return fmt.Sprintf("(%T %v)", msg, msg)
}

func TestTheSpellingTableCoversTheKeySet(t *testing.T) {
	rows := readSpellings(t)
	set := spellingKeySet()
	known := map[string]bool{}
	for _, k := range set {
		known[k] = true
	}
	terminals := map[string]bool{}
	for _, term := range spellingTerminals {
		terminals[term] = true
	}
	have := map[string]bool{}
	for _, r := range rows {
		if !terminals[r.terminal] {
			t.Errorf("%v: no terminal of %v", r, spellingTerminals)
		}
		if !known[r.name] {
			t.Errorf("%v: %q is not in the key set", r, r.name)
		}
		have[r.terminal+"\x00"+r.name] = true
	}
	for _, term := range spellingTerminals {
		for _, k := range set {
			if !have[term+"\x00"+k] {
				t.Errorf("%s: no row for %q", term, k)
			}
		}
	}
}

func TestEveryKeySpellingTheOldScreenTookStillMatches(t *testing.T) {
	for _, r := range readSpellings(t) {
		old, cur := keyName(t, r.bytes, oldNormalise), keyName(t, r.bytes, newNormalise)
		if old != r.name {
			if r.outcome == "takes" {
				t.Errorf("%v says takes, but the old screen reads %s", r, old)
			}
			continue
		}
		if r.outcome != "takes" {
			t.Errorf("%v says %s, but the old screen takes it", r, r.outcome)
		}
		if cur != r.name {
			t.Errorf("%v: the old screen reads %q, the new one %s", r, r.name, cur)
		}
	}
}

func TestARowNeitherScreenTakesIsMarked(t *testing.T) {
	for _, r := range readSpellings(t) {
		old, cur := keyName(t, r.bytes, oldNormalise), keyName(t, r.bytes, newNormalise)
		neither := old != r.name && cur != r.name
		switch {
		case neither && r.outcome != "neither":
			t.Errorf("%v says %s, but neither screen takes it (old %s, new %s): mark it `neither: pending`", r, r.outcome, old, cur)
		case !neither && r.outcome == "neither":
			t.Errorf("%v says neither, but the old screen reads %s and the new one %s", r, old, cur)
		}
	}
}

func TestARowOnlyTheNewScreenTakesIsMarked(t *testing.T) {
	for _, r := range readSpellings(t) {
		old, cur := keyName(t, r.bytes, oldNormalise), keyName(t, r.bytes, newNormalise)
		newOnly := old != r.name && cur == r.name
		switch {
		case newOnly && r.outcome != "new-only":
			t.Errorf("%v says %s, but only the new screen takes it", r, r.outcome)
		case !newOnly && r.outcome == "new-only":
			t.Errorf("%v says new-only, but the old screen reads %s and the new one %s", r, old, cur)
		}
	}
}
