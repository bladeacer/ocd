package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bladeacer/ocd/internal/cache"
	"github.com/bladeacer/ocd/internal/models"
	"github.com/bladeacer/ocd/internal/sources"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func TestPickerSelectCurrentFirstStep(t *testing.T) {
	m := &pickerModel{
		step: stepPickFirst,
		result: &models.FetchResult{
			RSS:    []models.RSSVersion{},
			Docker: []models.DockerTag{},
		},
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
			table.WithRows([]table.Row{
				{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
			}),
			table.WithFocused(true),
		),
	}
	_, _ = m.selectCurrent()
	if m.firstVer != "1.0.0" {
		t.Errorf("firstVer = %q, want %q", m.firstVer, "1.0.0")
	}
	if m.step != stepPickSecond {
		t.Errorf("step = %d, want %d", m.step, stepPickSecond)
	}
}

func TestPickerSelectCurrentSecondStep(t *testing.T) {
	m := &pickerModel{
		step:     stepPickSecond,
		firstVer: "1.0.0",
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
			table.WithRows([]table.Row{
				{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
				{"1.1.0", "Desktop", "2024-02-01", "Found", "v26"},
			}),
			table.WithFocused(true),
		),
	}
	_, _ = m.selectCurrent()
	if m.secondVer != "1.0.0" {
		t.Errorf("secondVer = %q, want %q", m.secondVer, "1.0.0")
	}
	if !m.done {
		t.Error("done should be true")
	}
}

func TestPickerSelectCurrentNoRow(t *testing.T) {
	m := &pickerModel{
		step: stepPickFirst,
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
	_, _ = m.selectCurrent()
	if m.firstVer != "" {
		t.Errorf("firstVer = %q, want empty", m.firstVer)
	}
}

func TestPickerBuildRows(t *testing.T) {
	m := &pickerModel{
		step: stepPickFirst,
		result: &models.FetchResult{
			RSS: []models.RSSVersion{
				{Version: "1.0.0", Type: models.Desktop, Date: "2024-01-01", Electron: "25"},
				{Version: "1.1.0", Type: models.Mobile, Date: "2024-02-01", Electron: "26"},
			},
			Docker: []models.DockerTag{
				{Version: "1.0.0"},
			},
		},
	}
	m.buildRows()
	if len(m.rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(m.rows))
	}
	if m.rows[0][0] != "1.1.0" {
		t.Errorf("rows[0][0] = %q, want %q", m.rows[0][0], "1.1.0")
	}
	if m.rows[0][3] != "N/A" {
		t.Errorf("rows[0][3] = %q, want %q", m.rows[0][3], "N/A")
	}
}

func TestPickerBuildRowsFiltersFirst(t *testing.T) {
	m := &pickerModel{
		step:     stepPickSecond,
		firstVer: "1.0.0",
		result: &models.FetchResult{
			RSS: []models.RSSVersion{
				{Version: "1.0.0", Type: models.Desktop, Date: "2024-01-01"},
				{Version: "1.1.0", Type: models.Desktop, Date: "2024-02-01"},
			},
			Docker: []models.DockerTag{},
		},
	}
	m.buildRows()
	if len(m.rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(m.rows))
	}
	if m.rows[0][0] != "1.1.0" {
		t.Errorf("rows[0][0] = %q, want %q", m.rows[0][0], "1.1.0")
	}
}

func TestPickerApplyFilterHideMobile(t *testing.T) {
	m := &pickerModel{
		showMobile: false,
		rows: []table.Row{
			{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
			{"1.1.0", "Mobile", "2024-02-01", "N/A", "v26"},
			{"1.2.0", "Desktop", "2024-03-01", "Found", "v27"},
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
	if len(m.tbl.Rows()) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(m.tbl.Rows()))
	}
	for _, r := range m.tbl.Rows() {
		if r[1] == "Mobile" {
			t.Error("Mobile row should be filtered out")
		}
	}
}

func TestPickerApplyFilterSearch(t *testing.T) {
	m := &pickerModel{
		searchQ: "1.0",
		search:  textinput.New(),
		rows: []table.Row{
			{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
			{"1.1.0", "Desktop", "2024-02-01", "Found", "v26"},
			{"2.0.0", "Mobile", "2024-03-01", "N/A", "v27"},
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
	if len(m.tbl.Rows()) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(m.tbl.Rows()))
	}
}

func TestPickerHandleKeySlash(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showMobile: true,
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}
	_, _ = m.handleKey(msg)
	if !m.searchMode {
		t.Error("searchMode should be true after pressing /")
	}
	if !m.search.Focused() {
		t.Error("search input should be focused")
	}
}

func TestPickerHandleKeyM(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showMobile: false,
		rows: []table.Row{
			{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
		},
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}}
	_, _ = m.handleKey(msg)
	if !m.showMobile {
		t.Error("showMobile should be true after pressing m")
	}
}

func TestPickerHandleKeyEnter(t *testing.T) {
	m := &pickerModel{
		step:   stepPickFirst,
		search: textinput.New(),
		result: &models.FetchResult{
			RSS:    []models.RSSVersion{},
			Docker: []models.DockerTag{},
		},
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
			table.WithRows([]table.Row{
				{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
			}),
			table.WithFocused(true),
		),
	}
	msg := tea.KeyMsg{Type: tea.KeyEnter}
	_, _ = m.handleKey(msg)
	if m.firstVer != "1.0.0" {
		t.Errorf("firstVer = %q, want %q", m.firstVer, "1.0.0")
	}
}

func TestPickerHandleSearchKeyEscape(t *testing.T) {
	m := &pickerModel{
		searchMode: true,
		searchQ:    "test",
		search:     textinput.New(),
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
	m.search.SetValue("test")
	msg := tea.KeyMsg{Type: tea.KeyEscape}
	_, _ = m.handleSearchKey(msg)
	if m.searchMode {
		t.Error("searchMode should be false")
	}
	if m.searchQ != "" {
		t.Errorf("searchQ = %q, want empty", m.searchQ)
	}
}

func TestPickerHandleSearchKeyEnter(t *testing.T) {
	m := &pickerModel{
		searchMode: true,
		search:     textinput.New(),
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
	m.search.SetValue("1.0")
	msg := tea.KeyMsg{Type: tea.KeyEnter}
	_, _ = m.handleSearchKey(msg)
	if m.searchMode {
		t.Error("searchMode should be false")
	}
	if m.searchQ != "1.0" {
		t.Errorf("searchQ = %q, want %q", m.searchQ, "1.0")
	}
}

func TestPickerHandleSearchKeyBackspace(t *testing.T) {
	m := &pickerModel{
		searchMode: true,
		search:     textinput.New(),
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
	m.search.SetValue("ab")
	msg := tea.KeyMsg{Type: tea.KeyBackspace}
	_, _ = m.handleSearchKey(msg)
	if m.search.Value() != "a" {
		t.Errorf("search value = %q, want %q", m.search.Value(), "a")
	}
	if m.searchQ != "a" {
		t.Errorf("searchQ = %q, want %q", m.searchQ, "a")
	}
}

func TestPickerHandleSearchKeyCharacter(t *testing.T) {
	m := &pickerModel{
		searchMode: true,
		search:     textinput.New(),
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
	m.search.Focus()
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}}
	_, _ = m.handleSearchKey(msg)
	if m.searchQ != "x" {
		t.Errorf("searchQ = %q, want %q", m.searchQ, "x")
	}
}

func TestPickerCSSExtracted(t *testing.T) {
	m := &pickerModel{}
	result := m.cssExtracted("nonexistent")
	if result {
		t.Error("cssExtracted should return false for non-existent file")
	}
}

func TestNewPicker(t *testing.T) {
	c, err := cache.New(0)
	if err != nil {
		t.Fatalf("cache.New: %v", err)
	}
	f := sources.NewFetcher(c)
	m := NewPicker(f, false)
	if m == nil {
		t.Fatal("expected non-nil picker")
	}
	if m.showMobile {
		t.Error("expected showMobile=false by default")
	}
	if m.step != stepPickFirst {
		t.Error("expected stepPickFirst")
	}
}

func TestPickerInit(t *testing.T) {
	c, err := cache.New(0)
	if err != nil {
		t.Fatalf("cache.New: %v", err)
	}
	f := sources.NewFetcher(c)
	m := NewPicker(f, false)
	cmd := m.Init()
	if cmd == nil {
		t.Error("expected non-nil command from Init")
	}
}

func TestPickerViewLoading(t *testing.T) {
	m := &pickerModel{
		spinner: newSpinnerModel([]string{"Loading..."}),
	}
	v := m.View()
	if !strings.Contains(v, "Loading") {
		t.Errorf("expected loading view, got %q", v)
	}
}

func TestPickerViewError(t *testing.T) {
	m := &pickerModel{
		err: errTest("something went wrong"),
	}
	v := m.View()
	if !strings.Contains(v, "something went wrong") {
		t.Errorf("expected error in view, got %q", v)
	}
}

func TestPickerViewHelp(t *testing.T) {
	m := &pickerModel{
		showHelp: true,
		result: &models.FetchResult{
			RSS:    []models.RSSVersion{},
			Docker: []models.DockerTag{},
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
	v := m.View()
	if !strings.Contains(v, "Picker Help") {
		t.Errorf("expected help in view, got %q", v)
	}
}

func TestPickerHandleKeyQuestionMark(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showMobile: true,
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}}
	_, _ = m.handleKey(msg)
	if !m.showHelp {
		t.Error("showHelp should be true after pressing ?")
	}
}

func TestPickerHandleKeyEscape(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showMobile: true,
	}
	// Esc with help not showing should do nothing
	msg := tea.KeyMsg{Type: tea.KeyEscape}
	_, _ = m.handleKey(msg)
}

func TestPickerHandleKeyEscapeHelp(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showHelp: true,
	}
	msg := tea.KeyMsg{Type: tea.KeyEscape}
	_, _ = m.handleKey(msg)
	if m.showHelp {
		t.Error("showHelp should be false after Esc")
	}
}

func TestPickerHandleKeyE(t *testing.T) {
	m := &pickerModel{
		search: textinput.New(),
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
				{Title: "Type", Width: 10},
				{Title: "Date", Width: 12},
				{Title: "Docker", Width: 8},
				{Title: "Electron", Width: 10},
			}),
		),
		showMobile: true,
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}}
	_, _ = m.handleKey(msg)
	if !m.showEarlyAccess {
		t.Error("showEarlyAccess should be true after pressing e")
	}
}

func TestPickerBuildRowsEarlyAccessSameVersion(t *testing.T) {
	m := &pickerModel{
		step: stepPickFirst,
		result: &models.FetchResult{
			RSS: []models.RSSVersion{
				{Version: "1.15.1", Type: models.Desktop, IsEarly: true},
				{Version: "1.15.1", Type: models.Desktop, IsEarly: false},
			},
		},
		tbl: testPickerTable(),
	}
	m.buildRows()
	m.applyFilter()
	if len(m.tbl.Rows()) != 1 {
		t.Fatalf("expected 1 row (the public 1.15.1 Desktop), got %d", len(m.tbl.Rows()))
	}
	if m.tbl.Rows()[0][0] != "1.15.1" {
		t.Errorf("expected 1.15.1, got %s", m.tbl.Rows()[0][0])
	}
}

func TestPickerToggleEarlyAccessRebuildsRows(t *testing.T) {
	m := &pickerModel{
		step:   stepPickFirst,
		search: textinput.New(),
		tbl:    testPickerTable(),
		result: &models.FetchResult{
			RSS: []models.RSSVersion{
				{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
				{Version: "2.0.0", Type: models.Desktop, IsEarly: true},
			},
		},
	}
	m.buildRows()
	m.applyFilter()
	if len(m.tbl.Rows()) != 1 {
		t.Fatalf("expected 1 row before toggle, got %d", len(m.tbl.Rows()))
	}

	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}}
	_, _ = m.handleKey(msg)
	if len(m.tbl.Rows()) != 2 {
		t.Fatalf("expected 2 rows after toggle, got %d", len(m.tbl.Rows()))
	}
}

func testPickerTable() table.Model {
	return table.New(
		table.WithColumns([]table.Column{
			{Title: "V", Width: 14},
			{Title: "Type", Width: 10},
			{Title: "Date", Width: 12},
			{Title: "Docker", Width: 8},
			{Title: "Electron", Width: 10},
		}),
	)
}

func TestPickerApplyFilterEarlyAccessNoResult(t *testing.T) {
	m := &pickerModel{
		showEarlyAccess: false,
		rows: []table.Row{
			{"1.0.0", "Desktop", "2024-01-01", "Found", "v25"},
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
	if len(m.tbl.Rows()) != 1 {
		t.Errorf("expected 1 row (no result to check), got %d", len(m.tbl.Rows()))
	}
}

func TestPickerHandleKeyQuestionMarkSearch(t *testing.T) {
	m := &pickerModel{
		searchMode: true,
		search:     textinput.New(),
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
	m.search.Focus()
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}}
	_, _ = m.handleSearchKey(msg)
	if m.searchMode {
		t.Error("searchMode should be false after ?")
	}
	if !m.showHelp {
		t.Error("showHelp should be true after ? in search")
	}
}

func TestPickerModelUpdateDataLoaded(t *testing.T) {
	m := &pickerModel{
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
			}),
		),
	}
	msg := dataLoadedMsg{result: &models.FetchResult{}}
	_, _ = m.Update(msg)
	if m.result == nil {
		t.Error("expected result to be set")
	}
}

func TestPickerModelUpdateDataLoadedError(t *testing.T) {
	m := &pickerModel{
		tbl: table.New(
			table.WithColumns([]table.Column{
				{Title: "V", Width: 14},
			}),
		),
	}
	msg := dataLoadedMsg{result: &models.FetchResult{Error: fmt.Errorf("fetch error")}}
	_, cmd := m.Update(msg)
	if cmd != nil {
		t.Error("expected nil command on error")
	}
	if m.err == nil {
		t.Error("expected err to be set")
	}
}
