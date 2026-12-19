package main

import (
	"errors"
	"flag"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cruiserxyz/sextile/internal/astrolog"
	"github.com/cruiserxyz/sextile/internal/preview"
)

// The end of the run leaves nothing of it behind: the program run to its end
// through runMain, a screen that made its run folder and showed the wheel's
// picture at an address; after it the address answers nothing, no picture
// is shown again, and the run's folder is gone. Deleting either end call
// from runMain fails this test by name.
func TestTheEndOfTheRunLeavesNothingBehind(t *testing.T) {
	home := t.TempDir()
	inHome(t, home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("SEXTILE_ORIGINALS_SET", "")
	t.Setenv("SEXTILE_ORIGINALS_CREATED", "")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("SEXTILE_PREVIEW_MODE", "serve")
	t.Setenv("SEXTILE_PREVIEW_ADDR", addr)

	var folder, url string
	run := func(tea.Model) ran {
		var err error
		if folder, err = astrolog.PrivateTempBase(); err != nil {
			t.Fatalf("the run folder: %v", err)
		}
		if err := os.WriteFile(filepath.Join(folder, "chart.as"), []byte("a client's chart"), 0o600); err != nil {
			t.Fatal(err)
		}
		if url, err = preview.Show([]byte(`<svg id="client"/>`)); err != nil {
			t.Fatalf("the wheel's picture: %v", err)
		}
		if r, err := http.Get(url + "chart.svg"); err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("the picture is not served during the run: %v %v", r, err)
		} else {
			r.Body.Close()
		}
		return ran{status: 3}
	}
	opts := registerFlags(flag.NewFlagSet("sextile", flag.ContinueOnError))
	if status := runMain(opts, nil, run); status != 3 {
		t.Errorf("runMain answered %d, want the screen's 3", status)
	}
	if folder == "" {
		t.Fatal("the screen did not run")
	}
	if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the run's folder %s is left after the end: %v", folder, err)
	}
	if r, err := http.Get(url + "chart.svg"); err == nil {
		r.Body.Close()
		t.Errorf("the wheel's picture is still served after the end: %s", r.Status)
	}
	if _, err := preview.Show([]byte(`<svg/>`)); !errors.Is(err, preview.ErrSessionEnded) {
		t.Errorf("a picture shown after the end: %v, want %v", err, preview.ErrSessionEnded)
	}
}
