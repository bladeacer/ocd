package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/bladeacer/ocd/internal/config"
	"github.com/bladeacer/ocd/internal/core"
	"github.com/bladeacer/ocd/internal/models"
)

type lineKind int

const (
	lineContext lineKind = iota
	lineAdd
	lineDel
	lineHunkHeader
	lineFileHeader
	lineEmpty
)

type parsedLine struct {
	text       string
	kind       lineKind
	oldLineNum int
	newLineNum int
}

type diffModel struct {
	result *models.DiffResult
	vp     viewport.Model
	ready  bool

	parsed  []parsedLine
	hunkIdx []int

	currentHunk int
	insertions  int
	deletions   int

	sideBySide bool

	searchMode bool
	searchIn   textinput.Model
	searchQ    string

	pendingG bool
	pendingZ bool
	pendingY bool
	count    int

	searchMatchIdxs []int
	searchMatchCurr int
	showHelp        bool

	tldrResult *core.TLDRResult

	exportFormat string
	exportAsk    bool

	summaryStyle lipgloss.Style
	hintStyle    lipgloss.Style
	content      string

	keybinds map[string][]string
}

var (
	cssFgGray      = "\033[38;2;107;114;128m"
	cssFgPurple    = "\033[38;2;167;139;250;1m"
	cssFgBlue      = "\033[38;2;96;165;250m"
	cssFgYellow    = "\033[38;2;251;191;36m"
	cssFgGray2     = "\033[38;2;156;163;175m"
	cssItalic      = "\033[3m"
	cssResetFg     = "\033[39m"
	cssResetItalic = "\033[23m"
)

func NewDiffModel(result *models.DiffResult, keybinds config.DiffKeys) *diffModel {
	ti := textinput.New()
	ti.Placeholder = "Search..."
	ti.CharLimit = 80
	ti.Width = 40

	kb := buildKeybinds(keybinds)

	return &diffModel{
		result:       result,
		searchIn:     ti,
		summaryStyle: lipgloss.NewStyle().Foreground(lipgloss.Color("#6b7280")),
		hintStyle:    lipgloss.NewStyle().Foreground(lipgloss.Color("#6b7280")),
		keybinds:     kb,
	}
}

func buildKeybinds(k config.DiffKeys) map[string][]string {
	kb := map[string][]string{
		"prev_hunk":        {"{", "h"},
		"next_hunk":        {"}", "l"},
		"scroll_down":      {"j", "down"},
		"scroll_up":        {"k", "up"},
		"toggle_side":      {"v"},
		"quit":             {"q"},
		"help":             {"?"},
		"export":           {"e"},
		"next_search":      {"n"},
		"prev_search":      {"N"},
		"scroll_to_hunk":   {"z"},
		"scroll_to_top":    {"t"},
		"scroll_to_bottom": {"b"},
		"yank":             {"y"},
		"yank_all":         {"Y"},
	}
	if len(k.PrevHunk) > 0 {
		kb["prev_hunk"] = k.PrevHunk
	}
	if len(k.NextHunk) > 0 {
		kb["next_hunk"] = k.NextHunk
	}
	if len(k.ScrollDown) > 0 {
		kb["scroll_down"] = k.ScrollDown
	}
	if len(k.ScrollUp) > 0 {
		kb["scroll_up"] = k.ScrollUp
	}
	if k.ToggleSideBySide != "" {
		kb["toggle_side"] = []string{k.ToggleSideBySide}
	}
	if len(k.Quit) > 0 {
		kb["quit"] = k.Quit
	}
	if k.Help != "" {
		kb["help"] = []string{k.Help}
	}
	if k.Export != "" {
		kb["export"] = []string{k.Export}
	}
	if k.NextSearch != "" {
		kb["next_search"] = []string{k.NextSearch}
	}
	if k.PrevSearch != "" {
		kb["prev_search"] = []string{k.PrevSearch}
	}
	if k.ScrollToHunk != "" {
		kb["scroll_to_hunk"] = []string{k.ScrollToHunk}
	}
	if k.ScrollToTopOfHunk != "" {
		kb["scroll_to_top"] = []string{k.ScrollToTopOfHunk}
	}
	if k.ScrollToBottomOfHunk != "" {
		kb["scroll_to_bottom"] = []string{k.ScrollToBottomOfHunk}
	}
	return kb
}

func keyMatch(key string, keys []string) bool {
	for _, k := range keys {
		if key == k {
			return true
		}
	}
	return false
}

func (m *diffModel) Init() tea.Cmd {
	return nil
}

func (m *diffModel) build() {
	if m.content != "" {
		return
	}

	if m.result.Error != nil {
		m.content = fmt.Sprintf("Error: %v", m.result.Error)
		return
	}

	if !m.result.HasDiff {
		m.content = ""
		return
	}

	raw := strings.Split(m.result.Diff, "\n")
	m.parsed = nil
	m.hunkIdx = nil
	m.searchMatchIdxs = nil
	m.searchMatchCurr = 0
	m.insertions = 0
	m.deletions = 0
	oldStart, newStart := 0, 0
	inHunk := false

	for _, line := range raw {
		if strings.HasPrefix(line, "@@") {
			oldStart, newStart = parseHunkHeader(line)
			inHunk = true
			m.hunkIdx = append(m.hunkIdx, len(m.parsed))
			m.parsed = append(m.parsed, parsedLine{text: line, kind: lineHunkHeader})
			continue
		}

		if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") {
			m.parsed = append(m.parsed, parsedLine{text: line, kind: lineFileHeader})
			continue
		}

		if !inHunk || line == "" {
			m.parsed = append(m.parsed, parsedLine{text: line, kind: lineEmpty})
			continue
		}

		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			m.insertions++
			m.parsed = append(m.parsed, parsedLine{
				text: line, kind: lineAdd,
				oldLineNum: 0, newLineNum: newStart,
			})
			newStart++

		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			m.deletions++
			m.parsed = append(m.parsed, parsedLine{
				text: line, kind: lineDel,
				oldLineNum: oldStart, newLineNum: 0,
			})
			oldStart++

		default:
			m.parsed = append(m.parsed, parsedLine{
				text: line, kind: lineContext,
				oldLineNum: oldStart, newLineNum: newStart,
			})
			oldStart++
			newStart++
		}
	}

	m.render()
}

func parseHunkHeader(h string) (oldStart, newStart int) {
	oldStart, newStart = 1, 1
	rest := h
	if idx := strings.Index(rest, "@@"); idx >= 0 {
		rest = rest[idx+2:]
	}
	if idx := strings.Index(rest, "@@"); idx >= 0 {
		rest = strings.TrimSpace(rest[:idx])
	}
	parts := strings.Fields(rest)
	for _, p := range parts {
		if strings.HasPrefix(p, "-") {
			v := parseLeadingNum(p[1:])
			if v > 0 {
				oldStart = v
			}
		}
		if strings.HasPrefix(p, "+") {
			v := parseLeadingNum(p[1:])
			if v > 0 {
				newStart = v
			}
		}
	}
	return
}

func parseLeadingNum(s string) int {
	var n int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		} else {
			break
		}
	}
	return n
}

func (m *diffModel) renderHeader() string {
	if m.result == nil {
		return "Diff: (no result)"
	}
	bump := core.SemverBump(m.result.VersionA, m.result.VersionB)
	header := fmt.Sprintf("Diff: %s -> %s  (%s)", m.result.VersionA, m.result.VersionB, bump)
	summary := m.summaryStyle.Render(
		fmt.Sprintf("1 file changed, %d insertion(s)(+), %d deletion(s)(-)", m.insertions, m.deletions),
	)
	s := header + "\n" + summary
	if m.sideBySide {
		s += m.renderColumnHeaders()
	}
	return s
}

func (m *diffModel) renderColumnHeaders() string {
	half := (m.vp.Width - 3) / 2
	half = max(half, 20)
	oldLabel := fmt.Sprintf("Old (%s)", m.result.VersionA)
	newLabel := fmt.Sprintf("New (%s)", m.result.VersionB)
	if m.result.VersionA == "" {
		oldLabel = "Old"
	}
	if m.result.VersionB == "" {
		newLabel = "New"
	}
	leftHdr := lipgloss.NewStyle().Width(half - 2).Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}).Render(oldLabel)
	rightHdr := lipgloss.NewStyle().Width(half - 2).Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}).Render(newLabel)
	div := lipgloss.NewStyle().Width(3).Render(" │ ")
	sep := lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#9ca3af", Dark: "#374151"}).Render(
		strings.Repeat("─", half-2) + "─┼─" + strings.Repeat("─", half-2),
	)
	return "\n" + lipgloss.JoinHorizontal(lipgloss.Top, leftHdr, div, rightHdr) + "\n" + sep
}

func (m *diffModel) render() {
	var b strings.Builder
	if m.sideBySide {
		m.renderSideBySide(&b)
	} else {
		m.renderUnified(&b)
	}
	m.content = b.String()
}

func highlightCSSLine(raw string) string {
	line := raw
	trimmed := strings.TrimSpace(line)

	if trimmed == "" {
		return line
	}

	if strings.HasPrefix(trimmed, "/*") {
		return cssFgGray + cssItalic + line + cssResetFg + cssResetItalic
	}

	if strings.HasPrefix(trimmed, "@") {
		parts := strings.SplitN(trimmed, " ", 2)
		idx := strings.Index(line, parts[0])
		return line[:idx] + cssFgPurple + parts[0] + cssResetFg + line[idx+len(parts[0]):]
	}

	if trimmed == "}" || trimmed == "{" {
		return cssFgGray2 + line + cssResetFg
	}

	colonIdx := strings.Index(trimmed, ":")
	if colonIdx > 0 && !strings.HasPrefix(trimmed, ".") && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "//") && !strings.HasPrefix(trimmed, "*") {
		prop := trimmed[:colonIdx]

		if !strings.Contains(prop, " ") {
			propIdx := strings.Index(line, prop)
			return line[:propIdx] + cssFgYellow + prop + cssResetFg + line[propIdx+len(prop):]
		}
	}

	if strings.HasSuffix(trimmed, "{") || (!strings.Contains(trimmed, ":") && !strings.Contains(trimmed, ";")) {
		return cssFgBlue + line + cssResetFg
	}

	return line
}

func highlightSubstring(plain, query string, style lipgloss.Style) string {
	if query == "" {
		return plain
	}
	lower := strings.ToLower(plain)
	q := strings.ToLower(query)
	var out strings.Builder
	start := 0
	for {
		idx := strings.Index(lower[start:], q)
		if idx < 0 {
			out.WriteString(plain[start:])
			break
		}
		abs := start + idx
		out.WriteString(plain[start:abs])
		out.WriteString(style.Render(plain[abs : abs+len(query)]))
		start = abs + len(query)
	}
	return out.String()
}

// highlightOnCSS applies a search highlight (background only) to a CSS-highlighted
// ANSI string. The background ANSI code is extracted from the lipgloss style and
// inserted around each match in the CSS-encoded content, preserving foreground colors.
func highlightOnCSS(content, plain, query string, style lipgloss.Style) string {
	if query == "" || !strings.Contains(strings.ToLower(plain), strings.ToLower(query)) {
		return content
	}
	// Extract the background ANSI open from the style (render empty, strip trailing reset)
	raw := style.Render("")
	bgOpen := raw
	// raw is "\033[48;2;...m\033[0m" — strip the final reset (4 bytes)
	if len(bgOpen) >= 4 && bgOpen[len(bgOpen)-4:] == "\033[0m" {
		bgOpen = bgOpen[:len(bgOpen)-4]
	}
	bgClose := "\033[49m"

	lower := strings.ToLower(plain)
	q := strings.ToLower(query)
	var out strings.Builder
	ci, pi := 0, 0

	for {
		idx := strings.Index(lower[pi:], q)
		if idx < 0 {
			out.WriteString(content[ci:])
			break
		}
		if ci >= len(content) {
			// The plain text runs past the styled content, so no bytes
			// remain to realise this match. Every pass below consumes at
			// least one content byte, so stopping here ends the loop
			// instead of re-finding the same match forever.
			break
		}
		target := pi + idx

		// Advance ci through content to match plain up to target
		for pi < target {
			if ci >= len(content) {
				break
			}
			if content[ci] == '\033' {
				out.WriteByte('\033')
				ci++
				for ci < len(content) && content[ci] != 'm' {
					out.WriteByte(content[ci])
					ci++
				}
				if ci < len(content) {
					out.WriteByte(content[ci])
					ci++
				}
			} else {
				out.WriteByte(content[ci])
				ci++
				pi++
			}
		}

		// Insert search highlight background
		out.WriteString(bgOpen)

		// Copy matched text
		for i := 0; i < len(query); i++ {
			if ci >= len(content) {
				break
			}
			if content[ci] == '\033' {
				out.WriteByte('\033')
				ci++
				for ci < len(content) && content[ci] != 'm' {
					out.WriteByte(content[ci])
					ci++
				}
				if ci < len(content) {
					out.WriteByte(content[ci])
					ci++
				}
			} else {
				out.WriteByte(content[ci])
				ci++
				pi++
			}
		}

		// Reset background only (preserves CSS foreground)
		out.WriteString(bgClose)
	}
	return out.String()
}

func (m *diffModel) renderUnified(b *strings.Builder) {
	activeStart, activeEnd := m.activeRange()

	for i, pl := range m.parsed {
		atActive := i >= activeStart && i < activeEnd
		b.WriteString(m.renderUnifiedLine(i, pl, atActive))
		b.WriteString("\n")
	}
}

// renderUnifiedLine renders one line of the unified view. It is the extracted
// form of the per-kind switch inside renderUnified so tests can call each
// branch directly.
func (m *diffModel) renderUnifiedLine(i int, pl parsedLine, atActive bool) string {
	hl := lipgloss.NewStyle().Background(lipgloss.AdaptiveColor{Light: "#eab308", Dark: "#854d0e"})
	currMatch := lipgloss.NewStyle().Background(lipgloss.AdaptiveColor{Light: "#ef4444", Dark: "#b91c1c"})
	addBg := lipgloss.AdaptiveColor{Light: "#dcfce7", Dark: "#0a2e0a"}
	delBg := lipgloss.AdaptiveColor{Light: "#fee2e2", Dark: "#2e0a0a"}
	activeHunkBg := lipgloss.AdaptiveColor{Light: "#e0e7ff", Dark: "#0f2a3f"}
	activeLineBg := lipgloss.AdaptiveColor{Light: "#bfdbfe", Dark: "#1e3a5f"}
	hunkFg := lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}
	fileFg := lipgloss.AdaptiveColor{Light: "#4f46e5", Dark: "#6366f1"}

	highlightStyle := func(i int) lipgloss.Style {
		if m.searchMatchCurr >= 0 && m.searchMatchCurr < len(m.searchMatchIdxs) && m.searchMatchIdxs[m.searchMatchCurr] == i {
			return currMatch
		}
		return hl
	}

	switch pl.kind {
	case lineContext:
		return m.renderUnifiedContextLine(pl, i, atActive, highlightStyle(i), activeHunkBg)
	case lineAdd:
		return m.renderUnifiedAddLine(pl, i, atActive, highlightStyle(i), addBg, activeHunkBg)
	case lineDel:
		return m.renderUnifiedDelLine(pl, i, atActive, highlightStyle(i), delBg, activeHunkBg)
	case lineHunkHeader:
		return m.renderUnifiedHunkLine(pl, i, atActive, highlightStyle(i), hunkFg, activeHunkBg, activeLineBg)
	case lineFileHeader:
		return m.renderUnifiedFileLine(pl, i, atActive, highlightStyle(i), fileFg, activeHunkBg)
	case lineEmpty:
		return ""
	}
	return ""
}

func (m *diffModel) renderUnifiedContextLine(pl parsedLine, i int, atActive bool, hl lipgloss.Style, activeHunkBg lipgloss.AdaptiveColor) string {
	displayText := pl.text
	if len(displayText) > 0 && displayText[0] == ' ' {
		displayText = displayText[1:]
	}
	content := highlightCSSLine(displayText)
	nums := lineNums(pl)
	if m.searchQ != "" && strings.Contains(strings.ToLower(displayText), strings.ToLower(m.searchQ)) {
		content = highlightOnCSS(content, displayText, m.searchQ, hl)
	}
	if atActive {
		s := lipgloss.NewStyle().Background(activeHunkBg)
		return s.Render(fmt.Sprintf("%s | %s", nums, content))
	}
	s := lipgloss.NewStyle().Faint(true)
	return s.Render(fmt.Sprintf("%s | %s", nums, content))
}

func (m *diffModel) renderUnifiedAddLine(pl parsedLine, i int, atActive bool, hl lipgloss.Style, addBg, activeHunkBg lipgloss.AdaptiveColor) string {
	displayText := pl.text
	if len(displayText) > 0 && displayText[0] == '+' {
		displayText = displayText[1:]
	}
	content := highlightCSSLine(displayText)
	nums := lineNums(pl)
	if m.searchQ != "" && strings.Contains(strings.ToLower(displayText), strings.ToLower(m.searchQ)) {
		content = highlightOnCSS(content, displayText, m.searchQ, hl)
	}
	if atActive {
		s := lipgloss.NewStyle().Background(addBg)
		return s.Render(fmt.Sprintf("%s |%s%s", nums, string(pl.text[0]), content))
	}
	s := lipgloss.NewStyle().Faint(true).Background(addBg)
	return s.Render(fmt.Sprintf("%s |%s%s", nums, string(pl.text[0]), content))
}

func (m *diffModel) renderUnifiedDelLine(pl parsedLine, i int, atActive bool, hl lipgloss.Style, delBg, activeHunkBg lipgloss.AdaptiveColor) string {
	displayText := pl.text
	if len(displayText) > 0 && displayText[0] == '-' {
		displayText = displayText[1:]
	}
	content := highlightCSSLine(displayText)
	nums := lineNums(pl)
	if m.searchQ != "" && strings.Contains(strings.ToLower(displayText), strings.ToLower(m.searchQ)) {
		content = highlightOnCSS(content, displayText, m.searchQ, hl)
	}
	if atActive {
		s := lipgloss.NewStyle().Background(delBg)
		return s.Render(fmt.Sprintf("%s |%s%s", nums, string(pl.text[0]), content))
	}
	s := lipgloss.NewStyle().Faint(true).Background(delBg)
	return s.Render(fmt.Sprintf("%s |%s%s", nums, string(pl.text[0]), content))
}

func (m *diffModel) renderUnifiedHunkLine(pl parsedLine, i int, atActive bool, hl lipgloss.Style, hunkFg, activeHunkBg, activeLineBg lipgloss.AdaptiveColor) string {
	text := fmt.Sprintf("  %s", pl.text)
	if m.searchQ != "" && strings.Contains(strings.ToLower(text), strings.ToLower(m.searchQ)) {
		text = highlightSubstring(text, m.searchQ, hl)
	}
	if atActive {
		s := lipgloss.NewStyle().Foreground(hunkFg).Bold(true).Background(activeHunkBg)
		line := s.Render(text)
		if len(m.hunkIdx) > 0 && m.currentHunk < len(m.hunkIdx) && i == m.hunkIdx[m.currentHunk] {
			s = lipgloss.NewStyle().Foreground(hunkFg).Bold(true).Background(activeLineBg)
			line = s.Render(text)
		}
		return line
	}
	s := lipgloss.NewStyle().Foreground(hunkFg).Bold(true)
	return s.Render(text)
}

func (m *diffModel) renderUnifiedFileLine(pl parsedLine, i int, atActive bool, hl lipgloss.Style, fileFg, activeHunkBg lipgloss.AdaptiveColor) string {
	text := fmt.Sprintf("  %s", pl.text)
	if m.searchQ != "" && strings.Contains(strings.ToLower(text), strings.ToLower(m.searchQ)) {
		text = highlightSubstring(text, m.searchQ, hl)
	}
	if atActive {
		s := lipgloss.NewStyle().Foreground(fileFg).Background(activeHunkBg)
		return s.Render(text)
	}
	s := lipgloss.NewStyle().Foreground(fileFg)
	return s.Render(text)
}

func lineNums(pl parsedLine) string {
	oldNum := ""
	newNum := ""
	if pl.oldLineNum > 0 {
		oldNum = fmt.Sprintf("%d", pl.oldLineNum)
	}
	if pl.newLineNum > 0 {
		newNum = fmt.Sprintf("%d", pl.newLineNum)
	}
	return fmt.Sprintf("%4s %4s", oldNum, newNum)
}

func (m *diffModel) renderSideBySide(b *strings.Builder) {
	half := (m.vp.Width - 3) / 2
	half = max(half, 20)
	hl := lipgloss.NewStyle().Background(lipgloss.AdaptiveColor{Light: "#eab308", Dark: "#854d0e"})
	currMatch := lipgloss.NewStyle().Background(lipgloss.AdaptiveColor{Light: "#ef4444", Dark: "#b91c1c"})
	addBg := lipgloss.AdaptiveColor{Light: "#dcfce7", Dark: "#0a2e0a"}
	delBg := lipgloss.AdaptiveColor{Light: "#fee2e2", Dark: "#2e0a0a"}
	activeHunkBg := lipgloss.AdaptiveColor{Light: "#e0e7ff", Dark: "#0f2a3f"}
	activeLineBg := lipgloss.AdaptiveColor{Light: "#bfdbfe", Dark: "#1e3a5f"}
	hunkFg := lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}
	fileFg := lipgloss.AdaptiveColor{Light: "#4f46e5", Dark: "#6366f1"}
	divider := lipgloss.NewStyle().Width(3).Render(" │ ")

	groups := m.groupSideBySide()
	activeStart, activeEnd := m.activeRange()

	for i, g := range groups {
		oldContent := g.oldContent
		newContent := g.newContent
		oldNum := ""
		newNum := ""
		if g.oldLineNum > 0 {
			oldNum = strconv.Itoa(g.oldLineNum)
		}
		if g.newLineNum > 0 {
			newNum = strconv.Itoa(g.newLineNum)
		}

		atActive := i >= activeStart && i < activeEnd

		switch g.kind {
		case lineHunkHeader:
			text := g.oldContent
			if atActive {
				s := lipgloss.NewStyle().Foreground(hunkFg).Bold(true).Background(activeHunkBg)
				if len(m.hunkIdx) > 0 && m.currentHunk < len(m.hunkIdx) && i == m.hunkIdx[m.currentHunk] {
					s = lipgloss.NewStyle().Foreground(hunkFg).Bold(true).Background(activeLineBg)
				}
				b.WriteString(s.Render(text))
			} else {
				s := lipgloss.NewStyle().Foreground(hunkFg).Bold(true)
				b.WriteString(s.Render(text))
			}
			b.WriteString("\n")
			continue
		case lineFileHeader:
			text := g.oldContent
			if atActive {
				s := lipgloss.NewStyle().Foreground(fileFg).Background(activeHunkBg)
				b.WriteString(s.Render(text))
			} else {
				s := lipgloss.NewStyle().Foreground(fileFg)
				b.WriteString(s.Render(text))
			}
			b.WriteString("\n")
			continue
		case lineEmpty:
			b.WriteString("\n")
			continue
		}

		oldStyled := renderSideContent(oldContent, oldNum, half-2)
		newStyled := renderSideContent(newContent, newNum, half-2)

		if m.searchQ != "" {
			oldDisplay := oldContent
			if len(oldDisplay) > 0 {
				c := oldDisplay[0]
				if c == '+' || c == '-' || c == ' ' {
					oldDisplay = oldDisplay[1:]
				}
			}
			newDisplay := newContent
			if len(newDisplay) > 0 {
				c := newDisplay[0]
				if c == '+' || c == '-' || c == ' ' {
					newDisplay = newDisplay[1:]
				}
			}
			searchStyle := hl
			if m.searchMatchCurr >= 0 && m.searchMatchCurr < len(m.searchMatchIdxs) && m.searchMatchIdxs[m.searchMatchCurr] == i {
				searchStyle = currMatch
			}
			if m.searchQ != "" && strings.Contains(strings.ToLower(oldDisplay), strings.ToLower(m.searchQ)) {
				css := highlightCSSLine(oldDisplay)
				oldStyled = renderSideContentHighlighted(highlightOnCSS(css, oldDisplay, m.searchQ, searchStyle), oldNum, half-2)
			}
			if m.searchQ != "" && strings.Contains(strings.ToLower(newDisplay), strings.ToLower(m.searchQ)) {
				css := highlightCSSLine(newDisplay)
				newStyled = renderSideContentHighlighted(highlightOnCSS(css, newDisplay, m.searchQ, searchStyle), newNum, half-2)
			}
		}

		oldStyle := lipgloss.NewStyle().Width(half - 2)
		newStyle := lipgloss.NewStyle().Width(half - 2)
		switch g.kind {
		case lineDel:
			if atActive {
				oldStyle = oldStyle.Background(delBg)
				newStyle = newStyle.Background(activeHunkBg)
			} else {
				oldStyle = oldStyle.Background(delBg).Faint(true)
				newStyle = newStyle.Faint(true)
			}
		case lineAdd:
			if atActive {
				oldStyle = oldStyle.Background(activeHunkBg)
				newStyle = newStyle.Background(addBg)
			} else {
				oldStyle = oldStyle.Faint(true)
				newStyle = newStyle.Background(addBg).Faint(true)
			}
		case lineContext:
			if atActive {
				oldStyle = oldStyle.Background(activeHunkBg)
				newStyle = newStyle.Background(activeHunkBg)
			} else {
				oldStyle = oldStyle.Faint(true)
				newStyle = newStyle.Faint(true)
			}
		}
		oldPadded := oldStyle.Render(oldStyled)
		newPadded := newStyle.Render(newStyled)

		line := lipgloss.JoinHorizontal(lipgloss.Top, oldPadded, divider, newPadded)

		b.WriteString(line)
		b.WriteString("\n")
	}
}

func renderSideContent(content, num string, width int) string {
	if content == "" {
		return strings.Repeat(" ", width)
	}
	displayText := content
	if len(displayText) > 0 {
		first := displayText[0]
		if first == '+' || first == '-' || first == ' ' {
			displayText = displayText[1:]
		}
	}
	var prefix string
	if num != "" {
		prefix = padRight(num, 4)
	} else {
		prefix = "    "
	}
	text := displayText
	maxContent := width - len([]rune(prefix)) - 1
	maxContent = max(maxContent, 1)
	if len([]rune(text)) > maxContent {
		var wrapped strings.Builder
		runes := []rune(text)
		first := true
		for len(runes) > 0 {
			chunk := maxContent
			if chunk > len(runes) {
				chunk = len(runes)
			}
			if first {
				wrapped.WriteString(prefix)
				wrapped.WriteString(" ")
				first = false
			} else {
				wrapped.WriteString("     ")
			}
			wrapped.WriteString(highlightCSSLine(string(runes[:chunk])))
			runes = runes[chunk:]
			if len(runes) > 0 {
				wrapped.WriteString("\n")
			}
		}
		return wrapped.String()
	}
	return prefix + " " + highlightCSSLine(text)
}

// renderSideContentHighlighted is like renderSideContent but accepts pre-highlighted
// display text and skips its own CSS highlighting pass.
func renderSideContentHighlighted(content, num string, width int) string {
	if content == "" {
		return strings.Repeat(" ", width)
	}
	displayText := content
	if len(displayText) > 0 {
		first := displayText[0]
		if first == '+' || first == '-' || first == ' ' {
			displayText = displayText[1:]
		}
	}
	var prefix string
	if num != "" {
		prefix = padRight(num, 4)
	} else {
		prefix = "    "
	}
	text := displayText
	maxContent := width - len([]rune(prefix)) - 1
	maxContent = max(maxContent, 1)
	if len([]rune(text)) > maxContent {
		var wrapped strings.Builder
		runes := []rune(text)
		first := true
		for len(runes) > 0 {
			chunk := maxContent
			if chunk > len(runes) {
				chunk = len(runes)
			}
			if first {
				wrapped.WriteString(prefix)
				wrapped.WriteString(" ")
				first = false
			} else {
				wrapped.WriteString("     ")
			}
			wrapped.WriteString(string(runes[:chunk]))
			runes = runes[chunk:]
			if len(runes) > 0 {
				wrapped.WriteString("\n")
			}
		}
		return wrapped.String()
	}
	return prefix + " " + text
}

type sbGroup struct {
	oldContent string
	newContent string
	oldLineNum int
	newLineNum int
	kind       lineKind
}

func (m *diffModel) groupSideBySide() []sbGroup {
	var groups []sbGroup
	for _, pl := range m.parsed {
		switch pl.kind {
		case lineContext:
			groups = append(groups, sbGroup{
				oldContent: pl.text,
				newContent: pl.text,
				oldLineNum: pl.oldLineNum,
				newLineNum: pl.newLineNum,
				kind:       lineContext,
			})
		case lineDel:
			groups = append(groups, sbGroup{
				oldContent: pl.text,
				newContent: "",
				oldLineNum: pl.oldLineNum,
				newLineNum: 0,
				kind:       lineDel,
			})
		case lineAdd:
			groups = append(groups, sbGroup{
				oldContent: "",
				newContent: pl.text,
				oldLineNum: 0,
				newLineNum: pl.newLineNum,
				kind:       lineAdd,
			})
		case lineHunkHeader:
			groups = append(groups, sbGroup{
				oldContent: pl.text,
				newContent: pl.text,
				kind:       lineHunkHeader,
			})
		case lineFileHeader:
			groups = append(groups, sbGroup{
				oldContent: pl.text,
				newContent: pl.text,
				kind:       lineFileHeader,
			})
		default:
			groups = append(groups, sbGroup{
				oldContent: pl.text,
				newContent: pl.text,
				kind:       lineEmpty,
			})
		}
	}
	return groups
}

func (m *diffModel) formatLine(pl parsedLine, numStyle *lipgloss.Style) string {
	oldNum := ""
	newNum := ""
	if pl.oldLineNum > 0 {
		oldNum = fmt.Sprintf("%d", pl.oldLineNum)
	}
	if pl.newLineNum > 0 {
		newNum = fmt.Sprintf("%d", pl.newLineNum)
	}
	nums := fmt.Sprintf("%4s %4s", oldNum, newNum)

	switch pl.kind {
	case lineHunkHeader:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#a78bfa")).Bold(true).Render(
			fmt.Sprintf("  %s", pl.text),
		)
	case lineAdd:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#22c55e")).Render(
			fmt.Sprintf("%s |%s", nums, pl.text),
		)
	case lineDel:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#ef4444")).Render(
			fmt.Sprintf("%s |%s", nums, pl.text),
		)
	case lineFileHeader:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#6366f1")).Render(
			fmt.Sprintf("  %s", pl.text),
		)
	case lineEmpty:
		return ""
	default:
		return fmt.Sprintf("%s | %s", numStyle.Render(nums), pl.text)
	}
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n > 3 {
		return string(runes[:n-3]) + "..."
	}
	return string(runes[:n])
}

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func stripANSI(s string) string {
	var out strings.Builder
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			continue
		}
		if inEscape {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEscape = false
			}
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (m *diffModel) refreshViewport() {
	if m.content == "" {
		m.build()
	}
	yOff := m.vp.YOffset
	m.render()
	m.vp.SetContent(m.content)
	if yOff > 0 {
		m.vp.YOffset = yOff
	}
}

func (m *diffModel) viewportHeight(totalHeight int) int {
	h := totalHeight - 5
	if m.sideBySide {
		h -= 2
	}
	h = max(h, 3)
	return h
}

func (m *diffModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.vp.Width = msg.Width - 2
		m.vp.Height = m.viewportHeight(msg.Height)
		m.ready = true
		m.build()
		m.vp.SetContent(m.content)
		return m, nil

	case tea.KeyMsg:
		if m.searchMode {
			return m.handleSearchKey(msg)
		}
		return m.handleNormalKey(msg)
	}

	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

const (
	keyEscape    = "esc"
	keyEnter     = "enter"
	keyCtrlC     = "ctrl+c"
	keyTab       = "tab"
	keyBackspace = "backspace"
)

func (m *diffModel) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyEscape, keyCtrlC:
		m.searchMode = false
		m.searchQ = ""
		m.searchIn.Blur()
		m.refreshViewport()
		return m, nil

	case keyEnter, keyTab:
		m.searchMode = false
		m.searchQ = m.searchIn.Value()
		m.searchIn.Blur()
		m.buildSearchMatches()
		if len(m.searchMatchIdxs) > 0 {
			m.searchMatchCurr = 0
		}
		m.render()
		m.vp.SetContent(m.content)
		if len(m.searchMatchIdxs) > 0 {
			m.scrollToMatch()
		}
		return m, nil

	case keyBackspace:
		val := m.searchIn.Value()
		if len(val) > 0 {
			m.searchIn.SetValue(val[:len(val)-1])
		}
		m.searchQ = m.searchIn.Value()
		m.refreshViewport()
		return m, nil
	}

	if len(msg.String()) == 1 {
		m.searchIn, _ = m.searchIn.Update(msg)
		m.searchQ = m.searchIn.Value()
		m.refreshViewport()
		return m, nil
	}

	return m, nil
}

func (m *diffModel) buildSearchMatches() {
	m.searchMatchIdxs = nil
	m.searchMatchCurr = 0
	if m.searchQ == "" {
		return
	}
	q := strings.ToLower(m.searchQ)
	for i, pl := range m.parsed {
		if strings.Contains(strings.ToLower(pl.text), q) {
			m.searchMatchIdxs = append(m.searchMatchIdxs, i)
		}
	}
}

func (m *diffModel) scrollToMatch() {
	if len(m.searchMatchIdxs) == 0 {
		return
	}
	idx := m.searchMatchIdxs[m.searchMatchCurr]
	m.vp.GotoTop()
	for j := 0; j < idx; j++ {
		m.vp.LineDown(1)
	}
}

func (m *diffModel) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleNormalKeyBranch(msg.String(), msg)
}

// handleNormalKeyBranch runs one branch of the normal mode key switch. key is
// the string form of msg so tests can drive each branch with a plain string.
func (m *diffModel) handleNormalKeyBranch(key string, msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.showHelp {
		return m.branchCloseHelp()
	}

	if m.exportAsk {
		return m.branchExportAsk(key)
	}

	if keyMatch(key, m.keybinds["quit"]) || key == keyCtrlC {
		return m.branchQuit()
	}

	if key == keyEscape {
		return m.branchEscape()
	}

	if m.pendingZ {
		return m.branchPendingZ(key)
	}

	switch {
	case keyMatch(key, m.keybinds["prev_hunk"]):
		return m.branchPrevHunk()
	case keyMatch(key, m.keybinds["next_hunk"]):
		return m.branchNextHunk()
	case keyMatch(key, m.keybinds["next_search"]):
		return m.branchNextSearch()
	case keyMatch(key, m.keybinds["prev_search"]):
		return m.branchPrevSearch()
	case keyMatch(key, m.keybinds["scroll_down"]):
		return m.branchScrollDown()
	case keyMatch(key, m.keybinds["scroll_up"]):
		return m.branchScrollUp()
	case keyMatch(key, m.keybinds["toggle_side"]):
		return m.branchToggleSide()
	case key == "g":
		return m.branchPendingG()
	case key == "G":
		return m.branchGotoBottom()
	case keyMatch(key, m.keybinds["scroll_to_hunk"]):
		return m.branchScrollToHunk()
	case key == "/":
		return m.branchEnterSearch()
	case keyMatch(key, m.keybinds["yank"]):
		return m.branchYank()
	case keyMatch(key, m.keybinds["yank_all"]):
		return m.branchYankAll()
	case keyMatch(key, m.keybinds["export"]):
		return m.branchExport()
	case keyMatch(key, m.keybinds["help"]):
		return m.branchToggleHelp()
	case key == "o":
		return m.branchOpenEditor()
	case key == "CtrlU":
		return m.branchHalfUp()
	case key == "CtrlD":
		return m.branchHalfDown()
	}

	if m.pendingY {
		m.pendingY = false
		return m, m.yankHunk()
	}
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false

	if msg.Type == tea.KeyRunes && len(msg.Runes) == 1 {
		r := msg.Runes[0]
		if unicode.IsDigit(r) {
			m.count = m.count*10 + int(r-'0')
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// branchCloseHelp closes the help overlay. Each branch method below runs one
// branch of handleNormalKeyBranch so tests can call them directly.
func (m *diffModel) branchCloseHelp() (tea.Model, tea.Cmd) {
	m.showHelp = false
	m.count = 0
	return m, nil
}

func (m *diffModel) branchExportAsk(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "t", "j", "y", "T", "J", "Y":
		switch key {
		case "t", "T":
			m.exportFormat = "toml"
		case "j", "J":
			m.exportFormat = "json"
		case "y", "Y":
			m.exportFormat = "yaml"
		}
		m.exportAsk = false
		m.computeTLDR()
		return m, tea.Quit
	case keyEscape:
		m.exportAsk = false
		m.count = 0
		return m, nil
	case "q", keyCtrlC:
		m.exportAsk = false
		m.count = 0
		return m, tea.Quit
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchQuit() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	return m, tea.Quit
}

func (m *diffModel) branchEscape() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	if m.searchMode {
		m.searchMode = false
		m.searchQ = ""
		m.searchIn.Blur()
		m.refreshViewport()
	}
	return m, nil
}

func (m *diffModel) branchPendingZ(key string) (tea.Model, tea.Cmd) {
	m.pendingZ = false
	m.pendingG = false
	switch {
	case keyMatch(key, m.keybinds["scroll_to_hunk"]):
		if len(m.hunkIdx) > 0 {
			idx := m.hunkIdx[m.currentHunk]
			half := m.vp.Height / 2
			if idx > half {
				m.vp.YOffset = idx - half
			} else {
				m.vp.YOffset = 0
			}
		}
		m.count = 0
		return m, nil
	case keyMatch(key, m.keybinds["scroll_to_top"]):
		if len(m.hunkIdx) > 0 {
			m.vp.YOffset = m.hunkIdx[m.currentHunk]
		}
		m.count = 0
		return m, nil
	case keyMatch(key, m.keybinds["scroll_to_bottom"]):
		if len(m.hunkIdx) > 0 {
			idx := m.hunkIdx[m.currentHunk]
			h := m.vp.Height
			if idx >= h-1 {
				m.vp.YOffset = idx - h + 1
			} else {
				m.vp.YOffset = 0
			}
		}
		m.count = 0
		return m, nil
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchPrevHunk() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.count = 0
	m.prevHunk()
	return m, nil
}

func (m *diffModel) branchNextHunk() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.count = 0
	m.nextHunk()
	return m, nil
}

func (m *diffModel) branchNextSearch() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	if m.searchQ != "" && len(m.searchMatchIdxs) > 0 {
		m.searchMatchCurr = (m.searchMatchCurr + 1) % len(m.searchMatchIdxs)
		m.render()
		m.vp.SetContent(m.content)
		m.scrollToMatch()
		m.count = 0
		return m, nil
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchPrevSearch() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	if m.searchQ != "" && len(m.searchMatchIdxs) > 0 {
		m.searchMatchCurr = (m.searchMatchCurr - 1 + len(m.searchMatchIdxs)) % len(m.searchMatchIdxs)
		m.render()
		m.vp.SetContent(m.content)
		m.scrollToMatch()
		m.count = 0
		return m, nil
	}
	n := m.count
	n = max(n, 1)
	for i := 0; i < n; i++ {
		m.prevHunk()
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchScrollDown() (tea.Model, tea.Cmd) {
	m.pendingG = false
	n := m.count
	n = max(n, 1)
	m.vp.LineDown(n)
	m.count = 0
	return m, nil
}

func (m *diffModel) branchScrollUp() (tea.Model, tea.Cmd) {
	m.pendingG = false
	n := m.count
	n = max(n, 1)
	m.vp.LineUp(n)
	m.count = 0
	return m, nil
}

func (m *diffModel) branchToggleSide() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.sideBySide = !m.sideBySide
	yOff := m.vp.YOffset
	m.render()
	m.vp.SetContent(m.content)
	if yOff > 0 && yOff < len(m.parsed) {
		m.vp.YOffset = yOff
	}
	return m, nil
}

func (m *diffModel) branchPendingG() (tea.Model, tea.Cmd) {
	m.pendingZ = false
	if m.pendingG {
		m.pendingG = false
		m.vp.GotoTop()
	} else {
		m.pendingG = true
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchGotoBottom() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.vp.GotoBottom()
	m.count = 0
	return m, nil
}

func (m *diffModel) branchScrollToHunk() (tea.Model, tea.Cmd) {
	m.pendingG = false
	if m.pendingZ {
		m.pendingZ = false
		if len(m.hunkIdx) > 0 {
			idx := m.hunkIdx[m.currentHunk]
			half := m.vp.Height / 2
			if idx > half {
				m.vp.YOffset = idx - half
			} else {
				m.vp.YOffset = 0
			}
		}
	} else {
		m.pendingZ = true
	}
	m.count = 0
	return m, nil
}

func (m *diffModel) branchEnterSearch() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.searchMode = true
	m.searchIn.Focus()
	m.searchIn.SetValue("")
	m.searchQ = ""
	m.refreshViewport()
	return m, nil
}

func (m *diffModel) branchYank() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	if m.pendingY {
		m.pendingY = false
		return m, m.yankLineContent()
	}
	m.pendingY = true
	return m, nil
}

func (m *diffModel) branchYankAll() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	return m, m.yankAll()
}

func (m *diffModel) branchExport() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	m.count = 0
	m.exportAsk = true
	return m, nil
}

func (m *diffModel) branchToggleHelp() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	m.showHelp = !m.showHelp
	m.count = 0
	return m, nil
}

func (m *diffModel) branchOpenEditor() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.pendingY = false
	return m, m.openInEditor()
}

func (m *diffModel) branchHalfUp() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.vp.HalfViewUp()
	return m, nil
}

func (m *diffModel) branchHalfDown() (tea.Model, tea.Cmd) {
	m.pendingG = false
	m.pendingZ = false
	m.vp.HalfViewDown()
	return m, nil
}

func (m *diffModel) yankText(start, end int) string {
	var lines []string
	for i := start; i < end && i < len(m.parsed); i++ {
		lines = append(lines, m.parsed[i].text)
	}
	return strings.Join(lines, "\n")
}

func (m *diffModel) yankHunk() tea.Cmd {
	return func() tea.Msg {
		if len(m.hunkIdx) == 0 {
			return nil
		}
		start := m.hunkIdx[m.currentHunk]
		end := len(m.parsed)
		if m.currentHunk+1 < len(m.hunkIdx) {
			end = m.hunkIdx[m.currentHunk+1]
		}
		text := m.yankText(start, end)
		if err := clipboard.WriteAll(text); err != nil {
			fmt.Fprintf(os.Stderr, "clipboard error: %v\n", err)
		}
		return nil
	}
}

func (m *diffModel) yankLineContent() tea.Cmd {
	return func() tea.Msg {
		if len(m.hunkIdx) == 0 || m.currentHunk >= len(m.hunkIdx) {
			return nil
		}
		start := m.hunkIdx[m.currentHunk]
		if start >= 0 && start < len(m.parsed) {
			text := m.parsed[start].text
			if strings.HasPrefix(text, "@@") {
				if parts := strings.Split(text, "@@"); len(parts) >= 3 {
					text = strings.TrimSpace(parts[2])
				}
			}
			if err := clipboard.WriteAll(text); err != nil {
				fmt.Fprintf(os.Stderr, "clipboard error: %v\n", err)
			}
		}
		return nil
	}
}

func (m *diffModel) runTLDR() tea.Cmd {
	return func() tea.Msg {
		if m.result == nil {
			return nil
		}
		if m.tldrResult == nil {
			m.tldrResult = core.AnalyzeDiff(m.result.Diff)
			m.tldrResult.VersionA = m.result.VersionA
			m.tldrResult.VersionB = m.result.VersionB
			m.tldrResult.SemverBump = core.SemverBump(m.result.VersionA, m.result.VersionB)
		}
		fmt.Print(m.tldrResult.String())
		fname := fmt.Sprintf("ocd-tldr-%s-%s.toml", m.result.VersionA, m.result.VersionB)
		if err := core.ExportTLDR(m.tldrResult, fname, "toml"); err != nil {
			fmt.Fprintf(os.Stderr, "export error: %v\n", err)
		} else {
			fmt.Printf("Exported: %s\n", fname)
		}
		return nil
	}
}

func (m *diffModel) computeTLDR() {
	if m.result == nil {
		return
	}
	m.tldrResult = core.AnalyzeDiff(m.result.Diff)
	m.tldrResult.VersionA = m.result.VersionA
	m.tldrResult.VersionB = m.result.VersionB
	m.tldrResult.SemverBump = core.SemverBump(m.result.VersionA, m.result.VersionB)
}

func (m *diffModel) yankAll() tea.Cmd {
	return func() tea.Msg {
		text := m.yankText(0, len(m.parsed))
		if err := clipboard.WriteAll(text); err != nil {
			fmt.Fprintf(os.Stderr, "clipboard error: %v\n", err)
		}
		return nil
	}
}

// writeTempDiff is a variable so tests can inject a write failure into
// openInEditor.
var writeTempDiff = func(f *os.File, diff string) error {
	_, err := f.WriteString(diff)
	return err
}

// execEditorProcess is a variable so tests can drive the cleanup callback
// that tea.ExecProcess runs only inside a live program.
var execEditorProcess = tea.ExecProcess

func (m *diffModel) openInEditor() tea.Cmd {
	f, err := os.CreateTemp("", "ocd-diff-*.txt")
	if err != nil {
		return nil
	}
	tmpPath := f.Name()
	if err := writeTempDiff(f, m.result.Diff); err != nil {
		_ = f.Close()
		return nil
	}
	_ = f.Close()

	editor := os.Getenv("OCD_DIFF_PAGER")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		if _, err := exec.LookPath("delta"); err == nil {
			editor = "delta"
		} else {
			editor = "less"
		}
	}
	if editor == "less" {
		cmd := exec.Command("less", "-R", tmpPath)
		return execEditorProcess(cmd, func(err error) tea.Msg {
			_ = os.Remove(tmpPath)
			return nil
		})
	}
	cmd := exec.Command(editor, tmpPath)
	return execEditorProcess(cmd, func(err error) tea.Msg {
		_ = os.Remove(tmpPath)
		return nil
	})
}

func (m *diffModel) nextHunk() {
	if len(m.hunkIdx) == 0 {
		return
	}
	m.currentHunk = (m.currentHunk + 1) % len(m.hunkIdx)
	m.vp.YOffset = m.hunkIdx[m.currentHunk]
	m.render()
	m.vp.SetContent(m.content)
}

func (m *diffModel) prevHunk() {
	if len(m.hunkIdx) == 0 {
		return
	}
	m.currentHunk--
	if m.currentHunk < 0 {
		m.currentHunk = len(m.hunkIdx) - 1
	}
	m.vp.YOffset = m.hunkIdx[m.currentHunk]
	m.render()
	m.vp.SetContent(m.content)
}

func (m *diffModel) activeRange() (int, int) {
	if len(m.hunkIdx) == 0 {
		return 0, 0
	}
	start := m.hunkIdx[m.currentHunk]
	end := len(m.parsed)
	if m.currentHunk+1 < len(m.hunkIdx) {
		end = m.hunkIdx[m.currentHunk+1]
	}
	return start, end
}

func (m *diffModel) View() string {
	if !m.ready {
		return "\n  Loading diff view..."
	}
	if m.content == "" && m.result.HasDiff && m.result.Error == nil {
		m.build()
		m.vp.SetContent(m.content)
	} else if !m.result.HasDiff && m.result.Error == nil {
		return fmt.Sprintf("Diff: %s -> %s\n\nNo differences found.", m.result.VersionA, m.result.VersionB)
	} else if m.result.Error != nil {
		return fmt.Sprintf("Error: %v", m.result.Error)
	}

	if m.exportAsk {
		return m.renderExportPrompt()
	}

	if m.showHelp {
		return m.renderHelp()
	}

	header := m.renderHeader()
	var searchBar string
	if m.searchMode {
		searchBar = "\n" + searchBoxStyle.Render(m.searchIn.View())
	}

	hunkInfo := ""
	if len(m.hunkIdx) > 0 {
		hunkInfo = m.hintStyle.Render(
			fmt.Sprintf("hunk %d/%d", m.currentHunk+1, len(m.hunkIdx)),
		)
	}

	footer := m.hintStyle.Render(
		fmt.Sprintf("\n%s  %s/%s  %s/%s  /  %s  %s  q  ? help",
			hunkInfo,
			m.keybinds["prev_hunk"][0],
			m.keybinds["next_hunk"][0],
			m.keybinds["scroll_up"][0],
			m.keybinds["scroll_down"][0],
			m.keybinds["next_search"][0],
			m.keybinds["export"][0],
		),
	)

	return header + "\n\n" + m.vp.View() + searchBar + footer
}

func (m *diffModel) renderExportPrompt() string {
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}).
		Padding(1, 2).
		Foreground(lipgloss.AdaptiveColor{Light: "#1f2937", Dark: "#e5e7eb"})
	content := "Export TLDR analysis as:\n\n" +
		"  [T]OML  [J]SON  [Y]AML\n\n" +
		"  Esc to cancel"
	box := style.Render(content)
	w := m.vp.Width
	w = max(w, 40)
	pad := (w - lipgloss.Width(box)) / 2
	pad = max(pad, 0)
	return lipgloss.NewStyle().PaddingLeft(pad).Render(box)
}

func (m *diffModel) renderHelp() string {
	helpContent := []string{
		"  Diff Viewer Help",
		"",
		fmt.Sprintf("  %s/%s   Jump prev/next hunk", m.keybinds["prev_hunk"][0], m.keybinds["next_hunk"][0]),
		fmt.Sprintf("  %s/%s       Scroll up/down", m.keybinds["scroll_up"][0], m.keybinds["scroll_down"][0]),
		fmt.Sprintf("  %s/%s       Next/prev search match", m.keybinds["next_search"][0], m.keybinds["prev_search"][0]),
		fmt.Sprintf("  %s/%s      Top/bottom of diff", "g", "G"),
		fmt.Sprintf("  %s/%s/%s  Center/top/bottom current hunk", m.keybinds["scroll_to_hunk"][0], m.keybinds["scroll_to_top"][0], m.keybinds["scroll_to_bottom"][0]),
		fmt.Sprintf("  %s         Export TLDR analysis (TOML/JSON/YAML)", m.keybinds["export"][0]),
		fmt.Sprintf("  %s         Toggle side-by-side", m.keybinds["toggle_side"][0]),
		"  /         Search within diff",
		fmt.Sprintf("  %s         Yank current hunk to clipboard", m.keybinds["yank"][0]),
		fmt.Sprintf("  %s         Yank entire diff to clipboard", m.keybinds["yank_all"][0]),
		"  yy        Yank current hunk header line content",
		"  o         Open diff viewer ($OCD_DIFF_PAGER / $EDITOR / delta / less)",
		fmt.Sprintf("  %s / Esc   Quit / Close help", m.keybinds["quit"][0]),
	}
	helpText := strings.Join(helpContent, "\n")
	helpStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.AdaptiveColor{Light: "#7c3aed", Dark: "#a78bfa"}).
		Padding(1, 2).
		Foreground(lipgloss.AdaptiveColor{Light: "#1f2937", Dark: "#e5e7eb"})
	box := helpStyle.Render(helpText)
	width := max(m.vp.Width, 80)
	pad := max((width-lipgloss.Width(box))/2, 2)
	return lipgloss.NewStyle().PaddingLeft(pad).Render("\n\n" + box + "\n\nPress ? or Esc to close help")
}

func RunDiffViewer(result *models.DiffResult, keybinds config.DiffKeys) error {
	m := NewDiffModel(result, keybinds)
	p := newProgram(m)
	final, err := p.Run()
	if err != nil {
		return err
	}
	dm, ok := final.(*diffModel)
	if !ok {
		return fmt.Errorf("unexpected model type: %T", final)
	}
	if dm.exportFormat != "" && dm.tldrResult != nil {
		fmt.Print(dm.tldrResult.String())
		fname := fmt.Sprintf("ocd-tldr-%s-%s.%s", dm.result.VersionA, dm.result.VersionB, dm.exportFormat)
		if err := core.ExportTLDR(dm.tldrResult, fname, dm.exportFormat); err != nil {
			fmt.Fprintf(os.Stderr, "export error: %v\n", err)
		} else {
			fmt.Printf("Exported: %s\n", fname)
		}
	}
	return nil
}
