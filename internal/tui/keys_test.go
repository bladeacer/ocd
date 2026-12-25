package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/bladeacer/ocd/internal/config"
	"github.com/bladeacer/ocd/internal/models"
)

// keyRunes builds a KeyMsg from a plain string so tests read like the keys
// a user presses.
func keyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// --- table key branches -------------------------------------------------

func TestKeysHandleTableKeyBranch(t *testing.T) {
	m := New(seededFetcher(t, sampleRSS()), false)
	m.Update(dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}})

	// Help toggle and close.
	_, _ = m.handleTableKeyBranch("?", keyRunes("?"))
	if !m.showHelp {
		t.Error("? should open help")
	}
	// The showHelp gate lives in handleTableKey, so any key closes help
	// through the real dispatch path.
	_, _ = m.handleKey(keyRunes("x"))
	if m.showHelp {
		t.Error("any key should close help")
	}
	m.showHelp = true
	m.handleTableKeyBranch(keyEscape, tea.KeyMsg{Type: tea.KeyEsc})
	if m.showHelp {
		t.Error("esc should close help")
	}

	// Quit.
	if _, cmd := m.handleTableKeyBranch("q", keyRunes("q")); cmd == nil {
		t.Error("q should quit")
	}
	if _, cmd := m.handleTableKeyBranch(keyCtrlC, tea.KeyMsg{Type: tea.KeyCtrlC}); cmd == nil {
		t.Error("ctrl+c should quit")
	}

	// Search entry.
	_, _ = m.handleTableKeyBranch("/", keyRunes("/"))
	if m.state != stateSearch {
		t.Error("/ should enter search state")
	}
	m.state = stateTable

	// Filter and sort toggles.
	before := m.showMobile
	m.handleTableKeyBranch("m", keyRunes("m"))
	if m.showMobile == before {
		t.Error("m should toggle showMobile")
	}
	before = m.showEarlyAccess
	m.handleTableKeyBranch("e", keyRunes("e"))
	if m.showEarlyAccess == before {
		t.Error("e should toggle showEarlyAccess")
	}
	before = m.foundOnly
	m.handleTableKeyBranch("f", keyRunes("f"))
	if m.foundOnly == before {
		t.Error("f should toggle foundOnly")
	}
	before = m.sortByPriority
	m.handleTableKeyBranch("s", keyRunes("s"))
	if m.sortByPriority == before {
		t.Error("s should toggle sortByPriority")
	}

	// Enter opens confirm when a row is selected.
	m.handleTableKeyBranch(keyEnter, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateConfirm {
		t.Error("enter should reach confirm state with a selected row")
	}
	m.state = stateTable
	m.handleTableKeyBranch(keyTab, tea.KeyMsg{Type: tea.KeyTab}) // unhandled key reaches the table
}

// --- search key branches ------------------------------------------------

func TestKeysHandleSearchKeyBranch(t *testing.T) {
	m := New(seededFetcher(t, sampleRSS()), false)
	m.Update(dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}})
	m.state = stateSearch
	m.searchIn.Focus()

	// Character input.
	m.handleSearchKeyBranch("1", keyRunes("1"))
	if m.searchQuery != "1" {
		t.Errorf("expected searchQuery 1, got %q", m.searchQuery)
	}

	// Backspace shortens the query.
	m.handleSearchKeyBranch("backspace", tea.KeyMsg{Type: tea.KeyBackspace})
	if m.searchQuery != "" {
		t.Errorf("backspace should empty the query, got %q", m.searchQuery)
	}
	m.handleSearchKeyBranch("backspace", tea.KeyMsg{Type: tea.KeyBackspace}) // empty value path

	// Enter commits the query and returns to the table.
	m.searchIn.SetValue("1.2")
	m.handleSearchKeyBranch(keyEnter, tea.KeyMsg{Type: tea.KeyEnter})
	if m.state != stateTable || m.searchQuery != "1.2" {
		t.Errorf("enter should commit the query, state %v query %q", m.state, m.searchQuery)
	}

	// Tab behaves like enter.
	m.state = stateSearch
	m.searchIn.Focus()
	m.searchIn.SetValue("1.1")
	m.handleSearchKeyBranch(keyTab, tea.KeyMsg{Type: tea.KeyTab})
	if m.state != stateTable || m.searchQuery != "1.1" {
		t.Errorf("tab should commit the query, state %v query %q", m.state, m.searchQuery)
	}

	// Escape clears the query.
	m.state = stateSearch
	m.searchIn.Focus()
	m.handleSearchKeyBranch(keyEscape, tea.KeyMsg{Type: tea.KeyEsc})
	if m.state != stateTable || m.searchQuery != "" {
		t.Error("esc should clear the query and return to the table")
	}

	// ? closes search and opens help.
	m.state = stateSearch
	m.searchIn.Focus()
	m.handleSearchKeyBranch("?", keyRunes("?"))
	if m.state != stateTable || !m.showHelp {
		t.Error("? should return to the table and open help")
	}

	// A multi byte unhandled key does nothing.
	m.state = stateSearch
	if _, cmd := m.handleSearchKeyBranch("pgup", tea.KeyMsg{Type: tea.KeyPgUp}); cmd != nil {
		t.Error("unhandled key should not return a command")
	}
}

// --- confirm key branches -----------------------------------------------

func TestKeysHandleConfirmKeyBranch(t *testing.T) {
	m := &model{state: stateConfirm, selectedVersion: "1.0.0"}
	if _, cmd := m.handleConfirmKeyBranch("y"); cmd == nil {
		t.Error("y should quit")
	}
	m = &model{state: stateConfirm, selectedVersion: "1.0.0"}
	if _, cmd := m.handleConfirmKeyBranch(keyEnter); cmd == nil {
		t.Error("enter should quit")
	}
	m = &model{state: stateConfirm, selectedVersion: "1.0.0"}
	m.handleConfirmKeyBranch("n")
	if m.state != stateTable || m.selectedVersion != "" {
		t.Error("n should cancel the selection")
	}
	m = &model{state: stateConfirm, selectedVersion: "1.0.0"}
	m.handleConfirmKeyBranch(keyEscape)
	if m.state != stateTable {
		t.Error("esc should cancel the selection")
	}
	m = &model{state: stateConfirm, selectedVersion: "1.0.0"}
	m.handleConfirmKeyBranch("q")
	if m.state != stateTable {
		t.Error("q should cancel the selection")
	}
	m = &model{state: stateConfirm, selectedVersion: "1.0.0"}
	m.handleConfirmKeyBranch("x")
	if m.state != stateConfirm {
		t.Error("an unhandled key should keep the confirm state")
	}
}

// --- model.Update uncovered paths ---------------------------------------

func TestKeysModelUpdateSpinnerAndTick(t *testing.T) {
	m := New(seededFetcher(t, sampleRSS()), false)

	// A spinner tick message flows through the spinner model.
	if _, cmd := m.Update(spinner.TickMsg{}); cmd == nil {
		t.Error("a spinner tick should return a command")
	}

	// A tick while not loading returns no command.
	m.Update(dataLoadedMsg{result: &models.FetchResult{RSS: sampleRSS()}})
	if _, cmd := m.Update(tickMsg{}); cmd != nil {
		t.Error("a tick outside loading should be inert")
	}

	// Ticks during loading advance the load messages and cap the index.
	m2 := New(seededFetcher(t, sampleRSS()), false)
	m2.state = stateLoading
	for i := 0; i < len(m2.loadMessages)+2; i++ {
		if _, cmd := m2.Update(tickMsg{}); cmd == nil {
			t.Fatal("a tick during loading should reschedule the ticker")
		}
	}
	if m2.loadIndex != len(m2.loadMessages)-1 {
		t.Errorf("load index should cap at the last message, got %d", m2.loadIndex)
	}

	// Key messages dispatch through handleKey in each state.
	m2.state = stateLoading
	if _, cmd := m2.Update(keyRunes("q")); cmd == nil {
		t.Error("q while loading should quit")
	}
	m2.state = stateTable
	m2.Update(keyRunes("?"))
	if !m2.showHelp {
		t.Error("? in the table state should open help")
	}
}

// --- diffmodel normal key branches --------------------------------------

func TestKeysDiffNormalBranches(t *testing.T) {
	m := newReadyDiffModel()

	// Help toggle and close.
	_, _ = m.branchToggleHelp()
	if !m.showHelp {
		t.Error("help branch should open help")
	}
	_, _ = m.branchCloseHelp()
	if m.showHelp {
		t.Error("close help should hide help")
	}

	// Quit and escape.
	if _, cmd := m.branchQuit(); cmd == nil {
		t.Error("quit branch should quit")
	}
	if _, cmd := m.branchEscape(); cmd != nil {
		t.Error("escape branch should not return a command")
	}

	// Search entry.
	_, _ = m.branchEnterSearch()
	if !m.searchMode {
		t.Error("search branch should enter search mode")
	}
	m.searchMode = false

	// Hunks and scroll.
	if _, cmd := m.branchNextHunk(); cmd != nil {
		t.Error("next hunk should not return a command")
	}
	if _, cmd := m.branchPrevHunk(); cmd != nil {
		t.Error("prev hunk should not return a command")
	}
	if _, cmd := m.branchScrollDown(); cmd != nil {
		t.Error("scroll down should not return a command")
	}
	if _, cmd := m.branchScrollUp(); cmd != nil {
		t.Error("scroll up should not return a command")
	}

	// Side by side toggle keeps or resets the offset.
	m.vp.YOffset = 1
	_, _ = m.branchToggleSide()
	if !m.sideBySide {
		t.Error("toggle side should flip the layout")
	}
	m.branchToggleSide()

	// g/G and half page.
	_, _ = m.branchPendingG()
	if !m.pendingG {
		t.Error("first g should set pendingG")
	}
	_, _ = m.branchPendingG()
	if m.pendingG {
		t.Error("second g should clear pendingG and jump to the top")
	}
	_, _ = m.branchGotoBottom()
	if m.pendingG {
		t.Error("G should clear pendingG")
	}
	if _, cmd := m.branchHalfUp(); cmd != nil {
		t.Error("half up should not return a command")
	}
	if _, cmd := m.branchHalfDown(); cmd != nil {
		t.Error("half down should not return a command")
	}

	// Yank sequences: y then y yanks the line, Y yanks everything.
	_, _ = m.branchYank()
	if !m.pendingY {
		t.Error("first y should set pendingY")
	}
	if _, cmd := m.branchYank(); cmd == nil {
		t.Error("second y should return the yank command")
	}
	if _, cmd := m.branchYankAll(); cmd == nil {
		t.Error("yank all should return a command")
	}

	// Export prompt opens.
	_, _ = m.branchExport()
	if !m.exportAsk {
		t.Error("export branch should open the prompt")
	}
	m.exportAsk = false

	// Digits build the count argument.
	if _, cmd := m.handleNormalKeyBranch("3", keyRunes("3")); cmd != nil || m.count != 3 {
		t.Errorf("a digit should build the count, got %d", m.count)
	}
	if _, cmd := m.handleNormalKeyBranch("5", keyRunes("5")); cmd != nil || m.count != 35 {
		t.Errorf("digits should accumulate, got %d", m.count)
	}
}

func TestKeysDiffExportAskBranches(t *testing.T) {
	for _, tc := range []struct{ key, want string }{
		{"t", "toml"}, {"T", "toml"},
		{"j", "json"}, {"J", "json"},
		{"y", "yaml"}, {"Y", "yaml"},
	} {
		m := newReadyDiffModel()
		m.exportAsk = true
		_, cmd := m.branchExportAsk(tc.key)
		if m.exportFormat != tc.want {
			t.Errorf("key %q set format %q, want %q", tc.key, m.exportFormat, tc.want)
		}
		if m.exportAsk {
			t.Errorf("key %q should close the prompt", tc.key)
		}
		if cmd == nil {
			t.Errorf("key %q should quit after computing the TLDR", tc.key)
		}
	}

	m := newReadyDiffModel()
	m.exportAsk = true
	if _, cmd := m.branchExportAsk(keyEscape); cmd != nil || m.exportAsk {
		t.Error("esc should close the prompt without quitting")
	}
	m.exportAsk = true
	if _, cmd := m.branchExportAsk("q"); cmd == nil || m.exportAsk {
		t.Error("q should close the prompt and quit")
	}
	m.exportAsk = true
	if _, cmd := m.branchExportAsk("x"); cmd != nil {
		t.Error("an unhandled key in the prompt should do nothing")
	}
}

func TestKeysDiffPendingZBranches(t *testing.T) {
	// z then t scrolls to the top of the current hunk.
	m := newReadyDiffModel()
	_, _ = m.branchScrollToHunk()
	if !m.pendingZ {
		t.Error("first z should set pendingZ")
	}
	_, _ = m.branchPendingZ("t")
	if m.pendingZ {
		t.Error("the second key should clear pendingZ")
	}
	if m.vp.YOffset != m.hunkIdx[m.currentHunk] {
		t.Errorf("z t should scroll to the hunk, got %d", m.vp.YOffset)
	}

	// z then b scrolls to the bottom of the current hunk.
	m = newReadyDiffModel()
	m.branchScrollToHunk()
	m.branchPendingZ("b")

	// z then z centres the current hunk.
	m = newReadyDiffModel()
	m.vp.Height = 10
	m.branchScrollToHunk()
	m.branchPendingZ("z")

	// z with an unknown partner key resets the count only.
	m = newReadyDiffModel()
	m.branchScrollToHunk()
	if _, cmd := m.branchPendingZ("x"); cmd != nil {
		t.Error("an unknown partner key should do nothing")
	}

	// A model with no hunks must not panic.
	m = NewDiffModel(&models.DiffResult{VersionA: "1", VersionB: "2"}, config.DiffKeys{})
	m.ready = true
	m.vp.Height = 10
	m.branchScrollToHunk()
	m.branchPendingZ("t")
	m.branchPendingZ("b")
	m.branchPendingZ("z")
}

func TestKeysDiffSearchMatchBranches(t *testing.T) {
	m := newReadyDiffModel()
	m.searchQ = "color"
	m.buildSearchMatches()
	if len(m.searchMatchIdxs) == 0 {
		t.Fatal("the fixture should contain search matches")
	}

	// Next match wraps forward.
	if _, cmd := m.branchNextSearch(); cmd != nil {
		t.Error("next search should not return a command")
	}
	first := m.searchMatchCurr
	m.branchNextSearch()
	if m.searchMatchCurr == first {
		t.Error("next search should advance the match index")
	}

	// Prev match steps back.
	m.branchPrevSearch()
	if m.searchMatchCurr != first {
		t.Error("prev search should step back")
	}

	// Without a query both branches are inert.
	m.searchQ = ""
	m.searchMatchIdxs = nil
	if _, cmd := m.branchNextSearch(); cmd != nil {
		t.Error("next search without a query should be inert")
	}
	if _, cmd := m.branchPrevSearch(); cmd != nil {
		t.Error("prev search without a query should be inert")
	}

	// Prev search without matches falls back to moving hunks.
	m.searchQ = ""
	m.searchMatchIdxs = nil
	m.count = 2
	m.branchPrevSearch()
	if m.count != 0 {
		t.Error("prev search should clear the count")
	}
}

func TestKeysDiffYankBranches(t *testing.T) {
	// Yanking a hunk with no hunks returns a command that yields nil.
	m := NewDiffModel(&models.DiffResult{VersionA: "1", VersionB: "2"}, config.DiffKeys{})
	m.ready = true
	cmd := m.yankHunk()
	if cmd == nil {
		t.Fatal("yankHunk should still return a command")
	}
	if msg := cmd(); msg != nil {
		t.Errorf("an empty diff should yank nothing, got %v", msg)
	}

	// Yank all on an empty diff is safe too.
	if msg := m.yankAll()(); msg != nil {
		t.Errorf("yank all on an empty diff should yield nil, got %v", msg)
	}

	// Yank line with no hunks is safe.
	if msg := m.yankLineContent()(); msg != nil {
		t.Errorf("yank line with no hunks should yield nil, got %v", msg)
	}

	// Yank the last hunk of a multi hunk diff so the end boundary comes
	// from the next hunk index.
	m = newReadyDiffModel()
	if len(m.hunkIdx) > 1 {
		m.currentHunk = 0
		if cmd := m.yankHunk(); cmd == nil {
			t.Fatal("yankHunk should return a command")
		}
		if msg := m.yankHunk()(); msg != nil {
			t.Errorf("yank hunk should yield nil, got %v", msg)
		}
	}

	// Note: the clipboard error branch in yankHunk and yankAll needs
	// clipboard.WriteAll to fail, which depends on the host clipboard
	// tools and cannot be forced in a unit test, so that branch stays
	// uncovered by design.

	// A pendingY fallthrough yanks the current hunk.
	m = newReadyDiffModel()
	m.pendingY = true
	if _, cmd := m.handleNormalKeyBranch("x", keyRunes("x")); cmd == nil {
		t.Error("the key after y should yank the hunk")
	}
	if m.pendingY {
		t.Error("the yank should clear pendingY")
	}
}

// --- runTLDR ------------------------------------------------------------

func TestKeysRunTLDR(t *testing.T) {
	// No result: the command yields nil and touches nothing.
	m := NewDiffModel(nil, config.DiffKeys{})
	if msg := m.runTLDR()(); msg != nil {
		t.Errorf("runTLDR without a result should yield nil, got %v", msg)
	}

	// With a result the command analyses, prints and exports.
	tmp := t.TempDir()
	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWd) }()

	m = newReadyDiffModel()
	if msg := m.runTLDR()(); msg != nil {
		t.Errorf("runTLDR should yield nil on success, got %v", msg)
	}
	if m.tldrResult == nil {
		t.Fatal("runTLDR should fill the TLDR result")
	}
	fname := "ocd-tldr-1.0.0-1.1.0.toml"
	if _, err := os.Stat(fname); err != nil {
		t.Errorf("expected the export file %s: %v", fname, err)
	}

	// A second run reuses the cached analysis.
	if msg := m.runTLDR()(); msg != nil {
		t.Errorf("a repeated runTLDR should yield nil, got %v", msg)
	}

	// An export failure is reported on stderr and the command still ends.
	blocked := filepath.Join(tmp, "blocked")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(blocked); err != nil {
		t.Fatal(err)
	}
	// Remove write and execute rights on the directory so ExportTLDR fails.
	if err := os.Chmod(blocked, 0o500); err != nil {
		t.Fatal(err)
	}
	_ = m.runTLDR()()
	if err := os.Chmod(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
}

// --- openInEditor -------------------------------------------------------

func TestKeysOpenInEditor(t *testing.T) {
	m := newReadyDiffModel()

	// An explicit pager wins and the temp file is cleaned up.
	t.Setenv("OCD_DIFF_PAGER", "less")
	if cmd := m.openInEditor(); cmd == nil {
		t.Fatal("expected an exec command for the pager")
	}

	// Without the pager variable the editor variable is used.
	t.Setenv("OCD_DIFF_PAGER", "")
	t.Setenv("EDITOR", "vi")
	if cmd := m.openInEditor(); cmd == nil {
		t.Fatal("expected an exec command for the editor")
	}

	// The fallback arms: delta when it is on PATH, otherwise less. Each
	// arm is covered depending on the host environment, so only a returned
	// command is asserted. The remaining lines, temp file creation and
	// write failures plus the exec callback bodies that remove the temp
	// file, cannot be reached from a unit test: the failures need
	// os.CreateTemp or f.WriteString to fail in ways that are not
	// portable to force, and tea.ExecProcess runs the callbacks only when
	// the program hands over the terminal. Those branches stay uncovered
	// by design.	t.Setenv("EDITOR", "")
	_, lookErr := exec.LookPath("delta")
	if cmd := m.openInEditor(); cmd == nil && lookErr != nil {
		t.Fatal("expected a fallback exec command")
	}
}

// --- highlightOnCSS uncovered paths -------------------------------------

func TestKeysHighlightOnCSS(t *testing.T) {
	style := lipgloss.NewStyle().Background(lipgloss.Color("#fde68a"))

	// Escape sequences inside the content are copied through while the
	// plain index advances only over visible text.
	content := "\x1b[31mco\x1b[0mlor: red"
	plain := "color: red"
	got := highlightOnCSS(content, plain, "color", style)
	if !strings.Contains(got, "\x1b[103") {
		t.Errorf("expected a background highlight in %q", got)
	}

	// The escape handling inside the matched copy loop: ANSI bytes land
	// between the letters of the match itself.
	content = "c\x1b[1mo\x1b[m\x1b[7mlor: red"
	got = highlightOnCSS(content, "color: red", "color: red", style)
	if !strings.Contains(got, "\x1b[103") {
		t.Errorf("expected a highlight across escapes in %q", got)
	}

	// A matching query changes the content even without prior ANSI.
	got = highlightOnCSS("abc", "abc", "b", style)
	if got == "abc" {
		t.Error("a matching query should change the content")
	}

	// A query longer than the plain text runs the inner copy loop past the
	// end of the content, which exercises the short-copy break paths.
	got = highlightOnCSS("\x1b[31mab\x1b[0m", "ab", "abcdef", style)
	if got == "" {
		t.Error("expected output for an over long query")
	}

	// A match that lands inside trailing escape bytes still terminates.
	got = highlightOnCSS("x\x1b[31m", "x", "x", style)
	if got == "" {
		t.Error("expected output for a match at the escape boundary")
	}

	// Content that runs out before the plain text does drives the copy
	// loops through their short copy break paths.
	got = highlightOnCSS("\x1b[31mab", "abcdefgh", "abcdef", style)
	if got == "" {
		t.Error("expected output for short content")
	}

	// An escape sequence at the very end of the content exercises the
	// final flush inside the escape skip loop.
	got = highlightOnCSS("ab\x1b[3", "ab", "b", style)
	if got == "" {
		t.Error("expected output for a trailing escape fragment")
	}

	// The plain text pointing past the end of the content exercises the
	// ci ran out guard inside the advance loop, and a match that starts
	// right at an escape byte exercises the matched copy loop.
	got = highlightOnCSS("\x1b[31mzz\x1b[0mred", "zzred", "red", style)
	if got == "" {
		t.Error("expected output for a match after escapes")
	}
	got = highlightOnCSS("\x1b[31mred\x1b[0m", "red", "red", style)
	if got == "" {
		t.Error("expected output for a match inside escapes")
	}
}

// --- render branch coverage ---------------------------------------------

func TestKeysRenderUnifiedBranches(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.Width = 100

	// Each parsed line kind goes through its branch with and without the
	// active hunk highlight and with a search query set.
	m.searchQ = "color"
	m.searchMatchIdxs = []int{0}
	m.searchMatchCurr = 0
	for i, pl := range m.parsed {
		_ = m.renderUnifiedLine(i, pl, true)
		line := m.renderUnifiedLine(i, pl, false)
		if pl.kind != lineEmpty && strings.TrimSpace(line) == "" {
			t.Errorf("renderUnifiedLine(%d) produced nothing", i)
		}
	}

	// A line that is not the current match keeps the plain highlight.
	m.searchMatchCurr = 1
	for i, pl := range m.parsed {
		m.renderUnifiedLine(i, pl, false)
	}
}

func TestKeysRenderHeaderAndSideBySide(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.Width = 60

	// The header with and without side-by-side column headers.
	if h := m.renderHeader(); !strings.Contains(h, "insertion") {
		t.Errorf("unexpected header:\n%s", h)
	}
	m.sideBySide = true
	if h := m.renderHeader(); !strings.Contains(h, "Old") {
		t.Errorf("side-by-side header should name the old side:\n%s", h)
	}

	var b strings.Builder
	m.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected side-by-side output")
	}

	// A nil result renders the placeholder header.
	m2 := NewDiffModel(nil, config.DiffKeys{})
	if h := m2.renderHeader(); h != "Diff: (no result)" {
		t.Errorf("unexpected nil header: %q", h)
	}
}

// A long date string is trimmed to its first ten characters, a non-desktop
// release takes the Missing status, and the Electron column gets its v
// prefix or the placeholder.
func TestPickerBuildRowsDateStatusElectron(t *testing.T) {
	m := &pickerModel{
		result: &models.FetchResult{
			RSS: []models.RSSVersion{
				{Version: "1.0.0", Type: models.Desktop, Date: "2024-01-01T00:00:00Z", IsEarly: true},
				{Version: "2.0.0", Type: models.Desktop, Date: "2024-02-02", Electron: "30.0.0"},
				{Version: "3.0.0", Type: models.Desktop, Date: "2024-03-03"},
			},
			Docker: []models.DockerTag{},
		},
	}
	m.buildRows()
	if len(m.rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2 because the early-access row is hidden", len(m.rows))
	}
	// Rows are sorted descending, so 3.0.0 comes first without its Electron
	// value, then 2.0.0 with the v prefix and the trimmed long date.
	if m.rows[0][2] != "2024-03-03" || m.rows[0][4] != "---" {
		t.Errorf("first row = %v, want the plain date and the placeholder", m.rows[0])
	}
	if m.rows[1][2] != "2024-02-02" || m.rows[1][4] != "v30.0.0" {
		t.Errorf("second row = %v, want the plain date and the v prefix", m.rows[1])
	}
	// With early access shown the filtered-out row appears again.
	m.showEarlyAccess = true
	m.buildRows()
	if len(m.rows) != 3 {
		t.Fatalf("len(rows) with early access = %d, want 3", len(m.rows))
	}
	// The early-access row keeps the long date trimmed to ten characters.
	if m.rows[2][2] != "2024-01-01" {
		t.Errorf("trimmed date = %q, want the first ten characters", m.rows[2][2])
	}
}

// The sort comparator in applyFilter falls through to the version compare
// when both versions have the same cssExtracted result.
func TestPickerApplyFilterSortsByVersion(t *testing.T) {
	m := &pickerModel{
		showMobile: true,
		rows: []table.Row{
			{"1.1.0", "Desktop", "2024-02-01", "Found", "v26"},
			{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
			{"2.0.0", "Desktop", "2024-03-01", "Found", "v27"},
		},
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
	}
	m.applyFilter()
	got := m.tbl.Rows()
	if len(got) != 3 {
		t.Fatalf("len(rows) = %d, want 3", len(got))
	}
	if got[0][0] != "2.0.0" {
		t.Errorf("first row = %s, want the highest version", got[0][0])
	}
	if got[2][0] != "1.0.0" {
		t.Errorf("last row = %s, want the lowest version", got[2][0])
	}
}

// Every view state renders something, including a state value outside the
// known set, which renders an empty string.
func TestModelViewCoversStates(t *testing.T) {
	loading := &model{state: stateLoading, loadMessages: []string{"loading"}}
	if loading.View() == "" {
		t.Error("loading state should render a view")
	}
	loadingErr := &model{state: stateLoading, err: os.ErrPermission}
	if loadingErr.View() == "" {
		t.Error("a loading error should render a view")
	}
	tableState := &model{state: stateTable}
	if tableState.View() == "" {
		t.Error("table state should render a view")
	}
	search := &model{state: stateSearch, searchIn: textinput.New()}
	if search.View() == "" {
		t.Error("search state should render a view")
	}
	confirm := &model{state: stateConfirm, selectedVersion: "1.0.0"}
	if confirm.View() == "" {
		t.Error("confirm state should render a view")
	}
}

// handleKey dispatches through every state, including a state value outside
// the known set, which returns the model unchanged.
func TestModelHandleKeyDispatchesStates(t *testing.T) {
	loading := &model{state: stateLoading}
	if _, cmd := loading.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Error("q in the loading state should quit")
	}
	tableState := &model{state: stateTable}
	if m, _ := tableState.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}); m == nil {
		t.Error("handleKey must return a model in the table state")
	}
	search := &model{state: stateSearch, searchIn: textinput.New()}
	if m, _ := search.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}); m == nil {
		t.Error("handleKey must return a model in the search state")
	}
	confirm := &model{state: stateConfirm, selectedVersion: "1.0.0"}
	if m, _ := confirm.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")}); m == nil {
		t.Error("handleKey must return a model in the confirm state")
	}
	unknown := &model{state: viewState(99)}
	if m, _ := unknown.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}); m == nil {
		t.Error("handleKey must return a model for an unknown state")
	}
}

// The Update path covers the load-ticker cap and the error result branch.
func TestModelUpdateTickerAndError(t *testing.T) {
	m := &model{
		state:        stateLoading,
		loadMessages: []string{"a", "b"},
		loadIndex:    5,
	}
	// A load index past the message count is capped at the last message.
	updated, _ := m.Update(tickMsg{})
	got := updated.(*model)
	if got.loadIndex != 1 {
		t.Errorf("loadIndex = %d, want the capped value 1", got.loadIndex)
	}

	// A ticker in the table state returns without a command.
	tableState := &model{state: stateTable}
	if _, cmd := tableState.Update(tickMsg{}); cmd != nil {
		t.Error("a tick outside the loading state should not schedule another")
	}

	// A data result carrying an error stores the error and stays loading.
	errModel := &model{state: stateLoading}
	loaded, _ := errModel.Update(dataLoadedMsg{result: &models.FetchResult{Error: os.ErrPermission}})
	if got := loaded.(*model); got.err == nil {
		t.Error("expected the error to be stored on the model")
	}
}

// An unknown view state still renders, as an empty string.
func TestModelViewUnknownState(t *testing.T) {
	unknown := &model{state: viewState(99)}
	if got := unknown.View(); got != "" {
		t.Errorf("unknown state view = %q, want an empty string", got)
	}
}

// The default newProgram constructor builds a real Bubble Tea program handle
// without running it.
func TestNewProgramDefault(t *testing.T) {
	p := newProgram(&model{state: stateLoading})
	if p == nil {
		t.Fatal("newProgram returned nil")
	}
}

// An Update message of an unknown type leaves the model unchanged.
func TestModelUpdateUnknownMsg(t *testing.T) {
	m := &model{state: stateTable}
	updated, cmd := m.Update(struct{ other int }{})
	if updated.(*model) != m || cmd != nil {
		t.Error("an unknown message should pass the model through unchanged")
	}
}

// The applyFilter sort prefers rows whose CSS is already cached over rows
// with the same version order, so the cssExtracted difference branch runs.
func TestPickerApplyFilterSortsCachedFirst(t *testing.T) {
	// cssExtracted stats .obsidian_cache/css/<version>/app.css relative to
	// the working directory, so seed a cache for one version only.
	if err := os.MkdirAll(filepath.Join(".obsidian_cache", "css", "9.9.9"), 0755); err != nil {
		t.Fatal(err)
	}
	cssFile := filepath.Join(".obsidian_cache", "css", "9.9.9", "app.css")
	if err := os.WriteFile(cssFile, []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Join(".obsidian_cache", "css", "9.9.9")) })

	m := &pickerModel{
		showMobile: true,
		rows: []table.Row{
			{"9.9.9", "Desktop", "2024-01-01", "Found", "v25"},
			{"9.9.10", "Desktop", "2024-02-01", "Found", "v26"},
		},
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
	}
	m.applyFilter()
	got := m.tbl.Rows()
	if got[0][0] != "9.9.9" {
		t.Errorf("first row = %s, want the cached version 9.9.9 first", got[0][0])
	}
}

// The RunDiffViewer export path with a JSON export covers the tldr print and
// the successful export branch.
func TestRunDiffViewerExportJSON(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	withFakeProgram(t, []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 30},
		keyRunes("e"),
		keyRunes("j"),
	}, nil)

	if err := RunDiffViewer(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "@@ -1,2 +1,2 @@\n .a {\n-  color: red;\n+  color: blue;\n }\n",
	}, config.DiffKeys{}); err != nil {
		t.Fatalf("RunDiffViewer: %v", err)
	}
}

// An unknown model type from the program yields the type assertion error.
func TestRunDiffViewerWrongModel(t *testing.T) {
	orig := newProgram
	newProgram = func(tea.Model) program { return &wrongModelProgram{} }
	t.Cleanup(func() { newProgram = orig })

	if err := RunDiffViewer(&models.DiffResult{VersionA: "1.0.0", VersionB: "1.1.0"}, config.DiffKeys{}); err == nil {
		t.Error("expected the wrong model type error")
	}
}

// The export error branch in RunDiffViewer reports the failure on stderr.
func TestRunDiffViewerExportError(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })

	// An unreadable output directory makes ExportTLDR fail after the
	// prompt, so the stderr error branch in RunDiffViewer runs.
	withFakeProgram(t, []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 30},
		keyRunes("e"),
		keyRunes("j"),
	}, nil)

	ro := filepath.Join(dir, "ro")
	if err := os.Mkdir(ro, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0755) })
	if err := os.Chdir(ro); err != nil {
		t.Fatalf("chdir ro: %v", err)
	}

	if err := RunDiffViewer(&models.DiffResult{VersionA: "1.0.0", VersionB: "1.1.0", HasDiff: true, Diff: "@@ -1,1 +1,1 @@\n a\n"}, config.DiffKeys{}); err != nil {
		t.Fatalf("RunDiffViewer: %v", err)
	}
}

// openInEditor honours OCD_DIFF_PAGER and builds the exec command.
func TestOpenInEditorCustomPager(t *testing.T) {
	t.Setenv("OCD_DIFF_PAGER", "cat")
	m := newReadyDiffModel()
	cmd := m.openInEditor()
	if cmd == nil {
		t.Fatal("openInEditor should return a command")
	}
	// Running the command through tea.ExecProcess returns an exec msg for
	// the runtime; the cleanup callback is driven through the exec seam in
	// TestDiffOpenInEditorCleanupAndWriteError.
	_ = cmd
}

// A diff with file header lines drives the lineFileHeader branches in the
// side-by-side builder and formatLine, and the wrap paths in
// renderSideContentHighlighted through a narrow viewport.
func TestDiffFileHeaderAndNarrowSide(t *testing.T) {
	m := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "--- a/app.css\n+++ b/app.css\n@@ -1,3 +1,3 @@\n .a {\n-  color: red;\n+  color: blue;\n }\n",
	}, config.DiffKeys{})
	m.ready = true
	m.build()
	m.vp.Width = 12
	m.sideBySide = true
	if v := m.View(); v == "" {
		t.Error("expected side-by-side output for a narrow viewport")
	}
	// A wide viewport with a very long line drives the wrap chunk loop.
	m2 := newReadyDiffModel()
	m2.vp.Width = 20
	m2.sideBySide = true
	if v := m2.View(); v == "" {
		t.Error("expected side-by-side output with wrapped content")
	}
	// formatLine for each parsed line kind includes the file header lines.
	style := lipgloss.NewStyle()
	for _, pl := range m.parsed {
		_ = m.formatLine(pl, &style)
	}
}

// Half page scrolling and the pending z navigation branches run through
// their key handlers with a viewport of real content.
func TestDiffHalfPageAndPendingZ(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.SetContent("line\n")
	m.vp.Height = 10

	if _, cmd := m.handleNormalKeyBranch("", tea.KeyMsg{Type: tea.KeyCtrlU}); cmd != nil {
		t.Error("half page up should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("", tea.KeyMsg{Type: tea.KeyCtrlD}); cmd != nil {
		t.Error("half page down should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("CtrlU", tea.KeyMsg{}); cmd != nil {
		t.Error("the CtrlU string key should page up")
	}
	if _, cmd := m.handleNormalKeyBranch("CtrlD", tea.KeyMsg{}); cmd != nil {
		t.Error("the CtrlD string key should page down")
	}
	// The o key opens the editor through the exec seam.
	if _, cmd := m.handleNormalKeyBranch("o", tea.KeyMsg{}); cmd == nil {
		t.Error("o should build an exec command")
	}

	// The z prefix followed by z centres the hunk with an index above half
	// the viewport height.
	m.vp.Height = 2
	m.hunkIdx = []int{0, 4}
	m.currentHunk = 1
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if !m.pendingZ {
		t.Error("z should set pendingZ")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.pendingZ {
		t.Error("the navigation should clear pendingZ")
	}

	// The t and b navigation runs the scroll_to_top and scroll_to_bottom
	// branches with a hunk index below the viewport height.
	if _, cmd := m.handleNormalKeyBranch("t", tea.KeyMsg{}); cmd != nil {
		t.Error("t should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("b", tea.KeyMsg{}); cmd != nil {
		t.Error("b should not schedule a command")
	}
	if m.count != 0 {
		t.Errorf("count = %d, want 0 after navigation", m.count)
	}
}

// The z navigation with a hunk index below half the viewport height takes
// the YOffset zero branches.
func TestDiffPendingZSmallIndex(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.SetContent("line\n")
	m.vp.Height = 40
	m.hunkIdx = []int{0, 2}
	m.currentHunk = 0

	// z then z with idx <= half clears the offset through the else branch.
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.vp.YOffset != 0 {
		t.Errorf("YOffset = %d, want 0 for a small hunk index", m.vp.YOffset)
	}

	// The scroll_to_bottom branch with an index below the viewport height
	// also clears the offset.
	if _, cmd := m.handleNormalKeyBranch("b", tea.KeyMsg{}); cmd != nil {
		t.Error("b should not schedule a command")
	}
	if m.vp.YOffset != 0 {
		t.Errorf("YOffset after b = %d, want 0", m.vp.YOffset)
	}

	// G then a digit drives the pendingG count path, then G goes to the top.
	if _, cmd := m.handleNormalKeyBranch("g", tea.KeyMsg{}); cmd != nil {
		t.Error("g should not schedule a command")
	}
	if !m.pendingG {
		t.Error("g should set pendingG")
	}
	if _, cmd := m.handleNormalKeyBranch("g", tea.KeyMsg{}); cmd != nil {
		t.Error("the second g should not schedule a command")
	}
	if m.pendingG {
		t.Error("the goto should clear pendingG")
	}
}

// A search query that matches a hunk header highlights it in the unified
// render, and an active hunk in the side-by-side render takes the active
// background branch.
func TestDiffSearchInHunkHeaderAndActiveSide(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.Width = 100
	m.searchQ = "@@"
	for i, pl := range m.parsed {
		_ = m.renderUnifiedLine(i, pl, true)
	}

	// Side-by-side with the first hunk active and file header lines present.
	m2 := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "--- a/app.css\n+++ b/app.css\n@@ -1,3 +1,3 @@\n .a {\n-  color: red;\n+  color: blue;\n }\n",
	}, config.DiffKeys{})
	m2.ready = true
	m2.build()
	m2.vp.Width = 200
	m2.sideBySide = true
	m2.currentHunk = 0
	m2.searchQ = "css"
	var b strings.Builder
	m2.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected side-by-side output for the active hunk case")
	}

	// A blank line through highlightCSSLine returns it unchanged.
	if got := highlightCSSLine("   "); got != "   " {
		t.Errorf("highlightCSSLine blank = %q, want unchanged", got)
	}
}

// A side-by-side render inside the active hunk with a search match on the
// current index drives the active file header background and the current
// match search style.
func TestDiffSideBySideActiveWithFileHeaderAndMatch(t *testing.T) {
	m := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "--- a/app.css\n+++ b/app.css\n@@ -1,3 +1,3 @@\n .app { color: cssvalue; }\n-  color: red;\n+  color: blue;\n }\n",
	}, config.DiffKeys{})
	m.ready = true
	m.build()
	m.vp.Width = 200
	m.sideBySide = true
	// First search match sits on the hunk header inside the active range.
	m.searchQ = "cssvalue"
	m.searchMatchIdxs = []int{0}
	m.searchMatchCurr = 0
	m.currentHunk = 0
	var b strings.Builder
	m.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected side-by-side output with the active match")
	}
	// Move the current match outside the parsed range so the plain search
	// style branch runs too.
	m.searchMatchCurr = 5
	b.Reset()
	m.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected side-by-side output with a stale match index")
	}
}

// A file header line that appears inside a hunk body falls inside the
// active range, so the side-by-side active file header background branch
// and the current match style run.
func TestDiffSideBySideActiveFileHeader(t *testing.T) {
	m := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "@@ -1,3 +1,3 @@\n .a {\n--- inside hunk\n+  color: cssvalue;\n }\n",
	}, config.DiffKeys{})
	m.ready = true
	m.build()
	m.vp.Width = 200
	m.sideBySide = true
	m.currentHunk = 0
	m.searchQ = "cssvalue"
	m.searchMatchIdxs = []int{0}
	m.searchMatchCurr = 0
	var b strings.Builder
	m.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected side-by-side output with an in-hunk file header")
	}
}

// A side-by-side group whose content runs past half the viewport width
// drives the wrap chunk and trailing chunk branches, and a current search
// match on a content line takes the currMatch style.
func TestDiffSideContentWrapAndCurrentMatch(t *testing.T) {
	long := "+" + strings.Repeat("x", 120)
	m := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "@@ -1,2 +1,2 @@\n .a {\n" + long + "\n",
	}, config.DiffKeys{})
	m.ready = true
	m.build()
	m.vp.Width = 40
	m.sideBySide = true
	m.currentHunk = 0
	m.searchQ = "x"
	m.searchMatchIdxs = []int{0, 1}
	m.searchMatchCurr = 1
	var b strings.Builder
	m.renderSideBySide(&b)
	if b.Len() == 0 {
		t.Error("expected wrapped side-by-side output")
	}
}

// The z navigation from branchScrollToHunk with an index above half the
// viewport height and the scroll_to_bottom branch with an index below the
// viewport height cover their offset branches.
func TestDiffScrollToHunkOffsets(t *testing.T) {
	m := newReadyDiffModel()
	var content strings.Builder
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&content, "line %d\n", i)
	}
	m.vp.SetContent(content.String())
	m.vp.Height = 6

	// z then z with an index above half the viewport height moves the
	// offset to idx - half.
	m.hunkIdx = []int{0, 8}
	m.currentHunk = 1
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.vp.YOffset == 0 {
		t.Errorf("YOffset = %d, want a positive scroll into the hunk", m.vp.YOffset)
	}

	// The scroll_to_bottom branch with an index above the viewport height
	// pins the hunk to the bottom of the screen.
	if _, cmd := m.handleNormalKeyBranch("b", tea.KeyMsg{}); cmd != nil {
		t.Error("b should not schedule a command")
	}
	if m.vp.YOffset != 5 {
		t.Errorf("YOffset after b = %d, want the clamped bottom value 5", m.vp.YOffset)
	}

	// The scroll_to_top branch pins the offset to the hunk index, clamped
	// by the viewport to the last scrollable line.
	if _, cmd := m.handleNormalKeyBranch("t", tea.KeyMsg{}); cmd != nil {
		t.Error("t should not schedule a command")
	}
	if m.vp.YOffset != 5 {
		t.Errorf("YOffset after t = %d, want the clamped value 5", m.vp.YOffset)
	}

	// G goes to the bottom through its own branch.
	if _, cmd := m.handleNormalKeyBranch("G", tea.KeyMsg{}); cmd != nil {
		t.Error("G should not schedule a command")
	}
}

// refreshViewport restores a positive offset after the render.
func TestDiffRefreshViewportRestoresOffset(t *testing.T) {
	m := newReadyDiffModel()
	m.vp.SetContent("line\n")
	m.vp.Height = 5
	m.vp.YOffset = 2
	m.refreshViewport()
	if m.vp.YOffset != 2 {
		t.Errorf("YOffset = %d, want the restored value 2", m.vp.YOffset)
	}
}

// The pending z navigation with a hunk index above half the viewport height
// covers the YOffset assignment in both the branchPendingZ switch and the
// branchScrollToHunk pending path, plus the scroll_to_bottom else branch.
func TestDiffPendingZIndexAboveHalf(t *testing.T) {
	m := newReadyDiffModel()
	var content strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&content, "line %d\n", i)
	}
	m.vp.SetContent(content.String())
	m.vp.Height = 10
	m.hunkIdx = []int{0, 60, 90}
	m.currentHunk = 1

	// z then z runs branchScrollToHunk with pendingZ set, idx 60 > half 5.
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if !m.pendingZ {
		t.Fatal("z should set pendingZ")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.vp.YOffset != 55 {
		t.Errorf("YOffset = %d, want 55", m.vp.YOffset)
	}

	// A second z pair with the last hunk index above half keeps the branch
	// live and leaves the offset at the hunk start.
	m.currentHunk = 2
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.vp.YOffset != 85 {
		t.Errorf("YOffset for the last hunk = %d, want 85", m.vp.YOffset)
	}
}

// The scroll_to_bottom branch with a hunk index below the viewport height
// and the pending z path with an index at or below half cover the offset
// zeroing branches.
func TestDiffScrollSmallIndexBranches(t *testing.T) {
	m := newReadyDiffModel()
	var content strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&content, "line %d\n", i)
	}
	m.vp.SetContent(content.String())
	m.vp.Height = 20
	m.hunkIdx = []int{0, 3}
	m.currentHunk = 1
	m.vp.YOffset = 1

	// z then b with idx 3 < h-1 19 zeroes the offset.
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("b", tea.KeyMsg{}); cmd != nil {
		t.Error("b should not schedule a command")
	}
	if m.vp.YOffset != 0 {
		t.Errorf("YOffset after z b = %d, want 0", m.vp.YOffset)
	}

	// The direct pending z path with idx <= half zeroes the offset too.
	m.vp.YOffset = 4
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if _, cmd := m.handleNormalKeyBranch("z", tea.KeyMsg{}); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m.vp.YOffset != 0 {
		t.Errorf("YOffset = %d, want 0 for a hunk index at or below half", m.vp.YOffset)
	}

	// branchScrollToHunk called directly with pendingZ armed and a hunk
	// index above half the viewport height scrolls to idx - half.
	m2 := newReadyDiffModel()
	var content2 strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&content2, "line %d\n", i)
	}
	m2.vp.SetContent(content2.String())
	m2.vp.Height = 10
	m2.hunkIdx = []int{0, 60}
	m2.currentHunk = 1
	if _, cmd := m2.branchScrollToHunk(); cmd != nil {
		t.Error("z should not schedule a command")
	}
	if !m2.pendingZ {
		t.Fatal("the first z should arm pendingZ")
	}
	if _, cmd := m2.branchScrollToHunk(); cmd != nil {
		t.Error("the second z should not schedule a command")
	}
	if m2.vp.YOffset != 55 {
		t.Errorf("YOffset = %d, want 55", m2.vp.YOffset)
	}
}

// A unified render with file header lines and a search query that matches
// nothing drives the remaining renderUnifiedLine and highlightOnCSS edge
// blocks through a plain text match that overruns the styled content.
func TestDiffUnifiedFileHeaderAndOverrunMatch(t *testing.T) {
	m := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "--- a/app.css\n+++ b/app.css\n@@ -1,3 +1,3 @@\n .a {\n-  color: red;\n+  color: blue;\n }\n",
	}, config.DiffKeys{})
	m.ready = true
	m.build()
	m.vp.Width = 100
	m.searchQ = "app.css"
	for i, pl := range m.parsed {
		_ = m.renderUnifiedLine(i, pl, false)
	}

	// A plain text query longer than the styled content pushes the matcher
	// through its short content break path with a partial escape run.
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("#fff"))
	got := highlightOnCSS("\x1b[31mab", "abc", "abc", style)
	if got == "" {
		t.Error("expected output for a query overrun")
	}

	// The plain text runs past the content inside the advance loop, so the
	// ci ran out guard breaks out mid match.
	got = highlightOnCSS("\x1b[31mab", "abcd", "cd", style)
	if got == "" {
		t.Error("expected output for an advance overrun")
	}

	// A copy loop that spends its budget on escapes leaves the rest of the
	// plain text still matching. The outer loop must stop instead of
	// re-finding the same match and growing the output without end.
	got = highlightOnCSS("\x1b[31mab", "abcbc", "bc", style)
	if got == "" {
		t.Error("expected output for a copy loop overrun with a later match")
	}

	// The advance loop itself runs out of content while plain chars remain
	// to step over, so the mid-advance break fires.
	got = highlightOnCSS("\x1b[31ma", "abc", "c", style)
	if got == "" {
		t.Error("expected output for a mid-advance overrun")
	}
}

// An unknown line kind falls through the render switch to the empty
// default, so a bad parse can never render stray output.
func TestDiffRenderUnifiedLineUnknownKind(t *testing.T) {
	m := &diffModel{}
	if got := m.renderUnifiedLine(0, parsedLine{kind: lineKind(99)}, false); got != "" {
		t.Errorf("renderUnifiedLine with an unknown kind = %q, want empty", got)
	}
}

// A PATH without any clipboard utility makes clipboard.WriteAll fail, so the
// error branches in yankHunk, yankLineContent, and yankAll run. The commands
// still report nil messages.
func TestDiffYankClipboardError(t *testing.T) {
	empty := t.TempDir()
	origPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", empty); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", origPath) })

	m := newReadyDiffModel()
	if cmd := m.yankHunk(); cmd == nil {
		t.Fatal("yankHunk should return a command")
	} else if msg := cmd(); msg != nil {
		t.Errorf("yankHunk should yield nil, got %v", msg)
	}

	if cmd := m.yankLineContent(); cmd == nil {
		t.Fatal("yankLineContent should return a command")
	} else if msg := cmd(); msg != nil {
		t.Errorf("yankLineContent should yield nil, got %v", msg)
	}

	if cmd := m.yankAll(); cmd == nil {
		t.Fatal("yankAll should return a command")
	} else if msg := cmd(); msg != nil {
		t.Errorf("yankAll should yield nil, got %v", msg)
	}
}

// The export prompt and help views render through View, and openInEditor
// covers its error and less fallback branches.
func TestDiffViewExportPromptAndHelp(t *testing.T) {
	m := newReadyDiffModel()
	m.exportAsk = true
	if v := m.View(); v == "" {
		t.Error("the export prompt should render")
	}
	m.exportAsk = false
	m.showHelp = true
	if v := m.View(); v == "" {
		t.Error("the help view should render")
	}

	// A build with empty content and HasDiff goes through the lazy build
	// branch in View.
	lazy := NewDiffModel(&models.DiffResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
		HasDiff:  true,
		Diff:     "@@ -1,1 +1,1 @@\n a\n",
	}, config.DiffKeys{})
	lazy.ready = true
	if v := lazy.View(); v == "" {
		t.Error("the lazy build view should render")
	}
}

// openInEditor falls back to less without a configured editor and honours
// a custom pager through the exec seam.
func TestDiffOpenInEditorBranches(t *testing.T) {
	m := newReadyDiffModel()

	// With no editor env vars and no delta binary, less is chosen.
	t.Setenv("OCD_DIFF_PAGER", "")
	t.Setenv("EDITOR", "")
	if cmd := m.openInEditor(); cmd == nil {
		t.Error("openInEditor should return a command for the less fallback")
	}

	// A custom pager takes the final exec branch.
	t.Setenv("OCD_DIFF_PAGER", "cat")
	if cmd := m.openInEditor(); cmd == nil {
		t.Error("openInEditor should return a command for a custom pager")
	}
}

// The cleanup callbacks run through the exec seam, and a write failure on
// the temp file returns no command.
func TestDiffOpenInEditorCleanupAndWriteError(t *testing.T) {
	m := newReadyDiffModel()

	origExec := execEditorProcess
	execEditorProcess = func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
		return func() tea.Msg { return fn(nil) }
	}
	t.Cleanup(func() { execEditorProcess = origExec })

	// A delta binary on the PATH wins over the less fallback, and the seam
	// invokes the cleanup callback that a live program would run after the
	// pager exits.
	deltaBin := t.TempDir()
	if err := os.WriteFile(filepath.Join(deltaBin, "delta"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", deltaBin)
	t.Setenv("OCD_DIFF_PAGER", "")
	t.Setenv("EDITOR", "")
	if cmd := m.openInEditor(); cmd == nil {
		t.Fatal("openInEditor should return a command when delta is present")
	} else if msg := cmd(); msg != nil {
		t.Errorf("the delta cleanup should yield nil, got %v", msg)
	}

	// A PATH without delta drives the less fallback the same way.
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	if cmd := m.openInEditor(); cmd == nil {
		t.Fatal("openInEditor should return a command for the less fallback")
	} else if msg := cmd(); msg != nil {
		t.Errorf("the less cleanup should yield nil, got %v", msg)
	}

	// A custom pager drives the final exec branch the same way.
	t.Setenv("OCD_DIFF_PAGER", "cat")
	if cmd := m.openInEditor(); cmd == nil {
		t.Fatal("openInEditor should return a command for a custom pager")
	} else if msg := cmd(); msg != nil {
		t.Errorf("the pager cleanup should yield nil, got %v", msg)
	}

	// A failing write on the temp file returns no command. The temp file
	// lands in a test directory, so the error path leaks nothing outside it.
	origWrite := writeTempDiff
	writeTempDiff = func(*os.File, string) error { return os.ErrPermission }
	t.Cleanup(func() { writeTempDiff = origWrite })
	t.Setenv("TMPDIR", t.TempDir())
	if cmd := m.openInEditor(); cmd != nil {
		t.Error("expected no command when the temp file write fails")
	}
}
