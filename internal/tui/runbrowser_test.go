package tui

import (
	"errors"
	"testing"
)

var errFakeProgram = errors.New("no tty")

// RunBrowser is the default interact runner. With a fake program it must
// return without a terminal and report that nothing was selected, because
// the fake program runs the real model body through Run.
func TestRunBrowserReturnsWithoutTerminal(t *testing.T) {
	fp := withFakeProgram(t, nil, nil)

	sel, err := RunBrowser(seededFetcher(t, sampleRSS()), false)
	if err != nil {
		t.Fatalf("RunBrowser: %v", err)
	}
	if sel.Version != "" {
		t.Errorf("expected an empty selection, got %q", sel.Version)
	}
	if !fp.ran {
		t.Error("expected the fake program to run")
	}
}

// An error from the program passes through untouched.
func TestRunBrowserPropagatesProgramError(t *testing.T) {
	withFakeProgram(t, nil, errFakeProgram)

	if _, err := RunBrowser(seededFetcher(t, sampleRSS()), false); err != errFakeProgram {
		t.Errorf("expected the program error, got %v", err)
	}
}
