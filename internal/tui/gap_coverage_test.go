package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/bladeacer/ocd/internal/config"
	"github.com/bladeacer/ocd/internal/models"
)

// gapHlStyles returns plain styles for the render helper parameters.
func gapHlStyles() (lipgloss.Style, lipgloss.AdaptiveColor, lipgloss.AdaptiveColor) {
	return lipgloss.NewStyle(),
		lipgloss.AdaptiveColor{Light: "#4f46e5", Dark: "#6366f1"},
		lipgloss.AdaptiveColor{Light: "#e0e7ff", Dark: "#0f2a3f"}
}

// keyRunes is a small helper for a rune key message.
func keyRunesGap(r string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r)}
}

func sampleDiffResultGap() *models.DiffResult {
	diff := `--- a/app.css
+++ b/app.css
@@ -1,3 +1,4 @@
 body { color: red; }
-removed line
+added line
+extra added line
 context line
`
	return &models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     diff,
	}
}

func newDiffModelGap(t *testing.T, r *models.DiffResult) *diffModel {
	t.Helper()
	m := NewDiffModel(r, config.DiffKeys{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.build()
	m.vp.SetContent(m.content)
	return m
}

func TestGapRenderColumnHeaders(t *testing.T) {
	r := sampleDiffResultGap()
	m := newDiffModelGap(t, r)
	m.sideBySide = true
	m.renderHeader()
	if hdr := m.renderColumnHeaders(); !strings.Contains(hdr, "Old (1.0.0)") {
		t.Errorf("expected the old label in the header, got:\n%s", hdr)
	}

	// Empty version labels fall back to bare Old/New.
	r2 := &models.DiffResult{HasDiff: true, Diff: "x"}
	m2 := newDiffModelGap(t, r2)
	m2.sideBySide = true
	if hdr := m2.renderColumnHeaders(); !strings.Contains(hdr, "Old") || !strings.Contains(hdr, "New") {
		t.Errorf("expected bare labels, got:\n%s", hdr)
	}
}

func TestGapRenderUnifiedFileLine(t *testing.T) {
	r := sampleDiffResultGap()
	m := newDiffModelGap(t, r)

	pl := parsedLine{text: "--- a/app.css", kind: lineFileHeader}

	hl, fileFg, activeBg := gapHlStyles()
	// Active hunk, no search.
	if out := m.renderUnifiedFileLine(pl, 0, true, hl, fileFg, activeBg); out == "" {
		t.Error("expected output for an active file header line")
	}
	// Inactive hunk, no search.
	if out := m.renderUnifiedFileLine(pl, 0, false, hl, fileFg, activeBg); out == "" {
		t.Error("expected output for an inactive file header line")
	}
	// Search matches the line and exercises highlightSubstring.
	m.searchQ = "app.css"
	if out := m.renderUnifiedFileLine(pl, 0, false, hl, fileFg, activeBg); out == "" {
		t.Error("expected highlighted output for a matching file header line")
	}
}

func TestGapRefreshViewport(t *testing.T) {
	r := sampleDiffResultGap()
	m := NewDiffModel(r, config.DiffKeys{})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Empty content forces a build inside refreshViewport.
	m.content = ""
	m.refreshViewport()
	if m.content == "" {
		t.Error("expected content to be built")
	}

	// A non-zero offset must survive the re-render.
	m.vp.LineDown(2)
	off := m.vp.YOffset
	m.refreshViewport()
	if m.vp.YOffset != off {
		t.Errorf("YOffset = %d, want %d", m.vp.YOffset, off)
	}
}

func TestGapBranchEscapeSearchMode(t *testing.T) {
	m := newDiffModelGap(t, sampleDiffResultGap())
	m.branchEnterSearch()
	m.searchIn.SetValue("body")

	model, _ := m.branchEscape()
	_ = model
	if m.searchMode {
		t.Error("search mode should be off after escape")
	}
	if m.searchQ != "" {
		t.Errorf("searchQ = %q, want empty", m.searchQ)
	}
}

func TestGapBranchScrollToHunk(t *testing.T) {
	m := newDiffModelGap(t, sampleDiffResultGap())
	m.vp.Height = 4

	// First press arms pendingZ.
	_, _ = m.branchScrollToHunk()
	if !m.pendingZ {
		t.Fatal("pendingZ should be armed after the first press")
	}

	// Second press scrolls to the hunk top.
	m.vp.LineDown(3)
	_, _ = m.branchScrollToHunk()
	if m.pendingZ {
		t.Error("pendingZ should clear after the second press")
	}
	if m.vp.YOffset != 0 {
		t.Errorf("YOffset = %d, want 0 for a hunk near the top", m.vp.YOffset)
	}

	// A hunk at or below half the viewport height zeroes the offset, so the
	// hunk header stays visible with the file header above it.
	r := sampleDiffResultGap()
	pad := strings.Repeat("context\n", 20)
	r.Diff = "--- a/app.css\n+++ b/app.css\n@@ -1,3 +1,4 @@\n" + pad + "added line\n"
	m2 := NewDiffModel(r, config.DiffKeys{})
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m2.build()
	m2.vp.SetContent(m2.content)
	m2.vp.Height = 4

	_, _ = m2.branchScrollToHunk()
	_, _ = m2.branchScrollToHunk()
	idx := m2.hunkIdx[m2.currentHunk]
	want := idx - m2.vp.Height/2
	if m2.vp.YOffset != want {
		t.Errorf("YOffset = %d, want %d", m2.vp.YOffset, want)
	}
}

// yankGapExercise runs a yank command and swallows its message.
//
// The clipboard error branches inside yankHunk, yankLineContent and yankAll
// depend on the host clipboard failing. That failure cannot be forced in a
// unit test, so the branch is only covered on hosts without a clipboard.
func yankGapExercise(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	_ = cmd()
}

func TestGapYankCommandsWithClipboard(t *testing.T) {
	m := newDiffModelGap(t, sampleDiffResultGap())
	yankGapExercise(t, m.yankHunk())
	yankGapExercise(t, m.yankLineContent())
	yankGapExercise(t, m.yankAll())

	// A hunk header line starting with @@ strips the header parts.
	m.parsed[m.hunkIdx[0]].text = "@@ -1,3 +1,4 @@ body"
	yankGapExercise(t, m.yankLineContent())
}

func TestGapOpenInEditorTempFailure(t *testing.T) {
	r := sampleDiffResultGap()
	m := newDiffModelGap(t, r)

	// A broken TMPDIR makes os.CreateTemp fail, which returns nil.
	t.Setenv("TMPDIR", "/nonexistent-ocd-gap-dir")
	if cmd := m.openInEditor(); cmd != nil {
		t.Error("expected nil when the temp file cannot be created")
	}
}

func TestGapOpenInEditorSelections(t *testing.T) {
	r := sampleDiffResultGap()
	m := newDiffModelGap(t, r)

	// Explicit pager wins.
	t.Setenv("OCD_DIFF_PAGER", "true")
	if cmd := m.openInEditor(); cmd == nil {
		t.Error("expected a command for an explicit pager")
	}

	// EDITOR fallback.
	t.Setenv("OCD_DIFF_PAGER", "")
	t.Setenv("EDITOR", "true")
	if cmd := m.openInEditor(); cmd == nil {
		t.Error("expected a command for the EDITOR fallback")
	}

	// The less path uses less with the -R flag.
	t.Setenv("EDITOR", "less")
	if cmd := m.openInEditor(); cmd == nil {
		t.Error("expected a command for the less path")
	}

	// Notes on uncovered branches: the WriteString failure branch needs a
	// fault injecting file handle and is not reachable through this seam.
	// The tea.ExecProcess terminal handover itself cannot run inside a unit
	// test, so only the command construction is exercised here.
}

func TestGapDiffModelViewBranches(t *testing.T) {
	// Error result path.
	m := newDiffModelGap(t, sampleDiffResultGap())
	m.result = &models.DiffResult{Error: os.ErrInvalid}
	if v := m.View(); !strings.Contains(v, "Error") {
		t.Errorf("expected an error view, got:\n%s", v)
	}

	// No differences path.
	m.result = &models.DiffResult{VersionA: "1.0.0", VersionB: "1.1.0"}
	m.content = ""
	if v := m.View(); !strings.Contains(v, "No differences") {
		t.Errorf("expected the no-difference view, got:\n%s", v)
	}

	// Search bar path.
	m.result = sampleDiffResultGap()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.build()
	m.searchMode = true
	// The styled placeholder puts escape bytes inside the word, so the
	// assertion reads the plain text.
	if v := m.View(); !strings.Contains(stripANSI(v), "Search") {
		t.Errorf("expected a search bar in the view, got:\n%s", v)
	}
}

func TestGapRunDiffViewerExport(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	fp := withFakeProgram(t, []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 30},
		keyRunesGap("e"),
		keyRunesGap("y"),
	}, nil)

	if err := RunDiffViewer(sampleDiffResultGap(), config.DiffKeys{}); err != nil {
		t.Fatalf("RunDiffViewer: %v", err)
	}
	dm := fp.model.(*diffModel)
	if dm.exportFormat != "yaml" {
		t.Errorf("exportFormat = %q, want yaml", dm.exportFormat)
	}
}

func TestGapModelHandleKeyStates(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	m := New(f, false)

	// Confirm state reaches handleConfirmKey through handleKey.
	m.state = stateConfirm
	if _, cmd := m.handleKey(keyRunesGap("y")); cmd == nil {
		t.Error("y in the confirm state should quit")
	}
	m.state = stateConfirm
	if _, cmd := m.handleKey(keyRunesGap("n")); cmd != nil {
		t.Error("n should cancel without quitting")
	}
	if m.state != stateTable {
		t.Errorf("state = %v, want stateTable", m.state)
	}

	// Search state reaches handleSearchKey through handleKey.
	m.state = stateSearch
	m.searchIn.Focus()
	if _, _ = m.handleKey(keyRunesGap("a")); m.searchIn.Value() != "a" {
		t.Error("typing in the search state should update the input")
	}
}

func TestGapModelUpdateSpinnerTick(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	m := New(f, false)

	if _, cmd := m.Update(spinner.TickMsg{}); cmd == nil {
		t.Error("a spinner tick should produce a command")
	}
}

func TestGapModelBuildRows(t *testing.T) {
	dir := t.TempDir()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	if err := os.MkdirAll(filepath.Join(".obsidian_cache", "css", "1.0.0"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(".obsidian_cache", "css", "1.0.0", "app.css"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	f := seededFetcher(t, nil)
	m := New(f, false)
	m.result = &models.FetchResult{
		RSS: []models.RSSVersion{
			{Version: "1.0.0", Type: models.Desktop, Date: "2023-01-01T00:00:00Z", Electron: "28"},
			{Version: "1.0.0", Type: models.Desktop, Date: "2023-01-01T00:00:00Z", Electron: "28"},
			{Version: "1.1.0", Type: models.Desktop, Date: "2023-02-01", Electron: "999"},
			{Version: "1.2.0", Type: models.Desktop, Date: "2023-03-01", Electron: ""},
			{Version: "1.3.0", Type: models.Mobile, Date: "2023-04-01", IsEarly: true},
		},
		Docker:   []models.DockerTag{{Version: "1.0.0"}},
		Electron: models.ElectronMap{"28": "120"},
	}

	m.buildRows()
	if len(m.rows) != 4 {
		t.Fatalf("rows = %d, want 4 after deduplication", len(m.rows))
	}

	// Row for the cached 1.0.0 marks the CSS column and Docker found.
	var found, missing, unknown bool
	for _, row := range m.rows {
		switch row[1] {
		case "1.0.0":
			if row[4] != statusFoundStr || row[7] != "[x]" {
				t.Errorf("1.0.0 row = %v, want Found and [x]", row)
			}
			found = true
		case "1.1.0":
			if row[4] != statusMissingStr {
				t.Errorf("1.1.0 row status = %q, want Missing", row[4])
			}
			if row[6] != naStr {
				t.Errorf("1.1.0 chromium = %q, want %q", row[6], naStr)
			}
			missing = true
		case "1.2.0":
			if row[5] != naStr {
				t.Errorf("1.2.0 electron = %q, want %q", row[5], naStr)
			}
			unknown = true
		}
	}
	if !found || !missing || !unknown {
		t.Errorf("missing rows: found=%v missing=%v unknown=%v", found, missing, unknown)
	}
	if m.rows[0][3] != "2023-03-01" || strings.Contains(m.rows[0][3], "T") {
		t.Logf("date sample: %q", m.rows[0][3])
	}
}

func TestGapModelRunSelectsVersion(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	fp := withFakeProgram(t, []tea.Msg{
		dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}},
		tea.WindowSizeMsg{Width: 100, Height: 30},
		tea.KeyMsg{Type: tea.KeyEnter},
		tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")},
	}, nil)

	sel, err := New(f, false).Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if sel.Version == "" {
		t.Error("expected a selected version after enter and confirm")
	}
	if !fp.ran {
		t.Error("the program should have run")
	}
}

func TestGapSpinnerUpdateDefault(t *testing.T) {
	s := newSpinnerModel([]string{"one", "two"})

	// An unknown message falls through and changes nothing.
	next, cmd := s.Update(tea.WindowSizeMsg{Width: 10, Height: 10})
	if next != s || cmd != nil {
		t.Error("an unknown message should be a no-op")
	}
}

func TestGapPickerUpdateKeyWithoutData(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	p := NewPicker(f, false)

	// Any key while data is unavailable only quits on q.
	if _, cmd := p.Update(keyRunesGap("x")); cmd != nil {
		t.Error("x should not quit while loading")
	}
	if p.done {
		t.Error("x should not finish the picker")
	}
}

func TestGapPickerHandleSearchKeyBranches(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	p := NewPicker(f, false)
	p.result = &models.FetchResult{RSS: sampleRSS()}
	p.buildRows()
	p.searchMode = true
	p.search.Focus()

	// Type then backspace.
	if _, _ = p.handleSearchKey(keyRunesGap("1")); p.searchQ != "1" {
		t.Errorf("searchQ = %q, want 1", p.searchQ)
	}
	if _, _ = p.handleSearchKey(tea.KeyMsg{Type: tea.KeyBackspace}); p.searchQ != "" {
		t.Errorf("searchQ = %q, want empty after backspace", p.searchQ)
	}

	// Enter commits the query.
	if _, _ = p.handleSearchKey(keyRunesGap("1")); p.searchQ != "1" {
		t.Fatalf("searchQ = %q, want 1", p.searchQ)
	}
	if _, _ = p.handleSearchKey(tea.KeyMsg{Type: tea.KeyEnter}); p.searchMode {
		t.Error("enter should leave search mode")
	}
	if p.searchQ != "1" {
		t.Errorf("searchQ = %q, want 1 after enter", p.searchQ)
	}

	// Escape clears the query.
	p.searchMode = true
	if _, _ = p.handleSearchKey(tea.KeyMsg{Type: tea.KeyEscape}); p.searchQ != "" || p.searchMode {
		t.Error("escape should clear the query and leave search mode")
	}

	// Tab commits like enter.
	p.searchMode = true
	if _, _ = p.handleSearchKey(tea.KeyMsg{Type: tea.KeyTab}); p.searchMode {
		t.Error("tab should leave search mode")
	}

	// ? closes search and shows help.
	p.searchMode = true
	if _, _ = p.handleSearchKey(keyRunesGap("?")); p.searchMode || !p.showHelp {
		t.Error("? should close search and show help")
	}

	// A multi byte key that is not a special key is ignored.
	p.searchMode = true
	if _, _ = p.handleSearchKey(tea.KeyMsg{Type: tea.KeyF1}); p.searchQ != "" {
		t.Error("an unhandled key should not change the query")
	}
}

func TestGapPickerBuildRowsVariants(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	p := NewPicker(f, false)

	// No result clears the rows.
	p.buildRows()
	if p.rows != nil {
		t.Error("rows should be nil without a result")
	}

	p.result = &models.FetchResult{RSS: sampleRSS()}
	p.buildRows()
	if len(p.rows) == 0 {
		t.Fatal("expected rows")
	}

	// Second step hides the first picked version.
	p.firstVer = "1.0.0"
	p.step = stepPickSecond
	p.showEarlyAccess = true
	p.buildRows()
	for _, row := range p.rows {
		if row[0] == "1.0.0" {
			t.Error("the first version should be hidden in step two")
		}
	}
}

func TestGapPickerApplyFilterAndViews(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	p := NewPicker(f, false)
	p.result = &models.FetchResult{RSS: sampleRSS()}
	p.buildRows()

	// Search narrows the rows.
	p.searchQ = "1.1.0"
	p.applyFilter()
	if len(p.rows) == 0 || p.searchQ != "1.1.0" {
		t.Errorf("filter state = %d rows, q=%q", len(p.rows), p.searchQ)
	}
	p.searchQ = ""
	p.applyFilter()

	// Mobile versions are hidden by default.
	var hasMobile bool
	for _, row := range p.tbl.Rows() {
		if row[1] == mobileStr {
			hasMobile = true
		}
	}
	if hasMobile {
		t.Error("mobile rows should be filtered out by default")
	}

	// Error view.
	p.err = os.ErrInvalid
	if v := p.View(); !strings.Contains(v, "Error") {
		t.Errorf("expected an error view, got:\n%s", v)
	}
	p.err = nil

	// Help view.
	p.showHelp = true
	if v := p.View(); !strings.Contains(v, "Version Picker Help") {
		t.Errorf("expected the help view, got:\n%s", v)
	}
	p.showHelp = false

	// Second step prompt and search bar.
	p.step = stepPickSecond
	p.firstVer = "1.0.0"
	p.searchMode = true
	v := p.View()
	if !strings.Contains(v, "first: 1.0.0") {
		t.Errorf("expected the second step prompt, got:\n%s", v)
	}
}

func TestGapPickVersionsSelectsTwo(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	fp := withFakeProgram(t, []tea.Msg{
		dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}},
		tea.WindowSizeMsg{Width: 100, Height: 30},
		tea.KeyMsg{Type: tea.KeyEnter},
		tea.KeyMsg{Type: tea.KeyEnter},
	}, nil)

	a, b, err := PickVersions(f, false)
	if err != nil {
		t.Fatalf("PickVersions: %v", err)
	}
	if a == "" || b == "" {
		t.Errorf("picked %q and %q, want two distinct versions", a, b)
	}
	if !fp.ran {
		t.Error("the program should have run")
	}
}

func TestGapModelViewConfirmAndDefault(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	m := New(f, false)

	// Confirm view.
	m.state = stateConfirm
	m.selectedVersion = "1.0.0"
	if v := m.View(); !strings.Contains(v, "Extract CSS") {
		t.Errorf("expected the confirm view, got:\n%s", v)
	}

	// The default branch of View is unreachable in practice: every
	// viewState constant from stateLoading to stateConfirm has its own case.
}

func TestGapModelTableContentViewHelp(t *testing.T) {
	f := seededFetcher(t, sampleRSS())
	m := New(f, false)
	m.Update(dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}})
	m.showHelp = true

	if v := m.tableContentView(); !strings.Contains(v, "ocd -- Help") {
		t.Errorf("expected the help overlay, got:\n%s", v)
	}
}
