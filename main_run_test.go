package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

// withArgs runs run() with a fake command line.
func withArgs(t *testing.T, args ...string) error {
	t.Helper()
	orig := os.Args
	os.Args = append([]string{"ocd"}, args...)
	t.Cleanup(func() { os.Args = orig })
	return run()
}

func TestRunHelp(t *testing.T) {
	if err := withArgs(t, "--help"); err != nil {
		t.Fatalf("run(--help): %v", err)
	}
}

func TestRunVersion(t *testing.T) {
	if err := withArgs(t, "--version"); err != nil {
		t.Fatalf("run(--version): %v", err)
	}
}

func TestRunUnknownCommand(t *testing.T) {
	err := withArgs(t, "definitely-not-a-command")
	if err == nil {
		t.Fatal("expected an error for an unknown command")
	}
	if !strings.Contains(err.Error(), "definitely-not-a-command") {
		t.Errorf("error should name the command, got %v", err)
	}
}

func TestRunCleanInTempDir(t *testing.T) {
	// clean touches the cache directory, so run it somewhere harmless.
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	if err := withArgs(t, "clean"); err != nil {
		t.Fatalf("run(clean): %v", err)
	}
}

// withMain runs main() with a fake command line. It swaps the output streams
// so the help text and the error line stay out of the test log, and it
// records the code that the exit seam receives. The recorded code is -1 when
// main returns without exiting.
func withMain(t *testing.T, args ...string) (string, int) {
	t.Helper()
	origArgs := os.Args
	os.Args = append([]string{"ocd"}, args...)
	t.Cleanup(func() { os.Args = origArgs })

	origExit := osExit
	code := -1
	osExit = func(c int) { code = c }
	t.Cleanup(func() { osExit = origExit })

	origOut, origErr := os.Stdout, os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("Pipe: %v", err)
	}
	os.Stdout, os.Stderr = w, w
	t.Cleanup(func() { os.Stdout, os.Stderr = origOut, origErr })

	main()

	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), code
}

func TestMainVersionFlagRunsToCompletion(t *testing.T) {
	out, code := withMain(t, "--version")
	if code != -1 {
		t.Errorf("main() exited with %d, want a normal return", code)
	}
	if !strings.Contains(out, "ocd version") {
		t.Errorf("expected the version line on stdout, got %q", out)
	}
}

func TestMainUnknownCommandExitsWithOne(t *testing.T) {
	out, code := withMain(t, "definitely-not-a-command")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(out, "definitely-not-a-command") {
		t.Errorf("expected the error on stderr, got %q", out)
	}
}
