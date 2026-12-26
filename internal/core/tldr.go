package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

type TLDRResult struct {
	VersionA               string           `json:"version_a" yaml:"version_a" toml:"version_a"`
	VersionB               string           `json:"version_b" yaml:"version_b" toml:"version_b"`
	VersionADate           string           `json:"version_a_date,omitempty" yaml:"version_a_date,omitempty" toml:"version_a_date,omitempty"`
	VersionBDate           string           `json:"version_b_date,omitempty" yaml:"version_b_date,omitempty" toml:"version_b_date,omitempty"`
	SemverBump             string           `json:"semver_bump" yaml:"semver_bump" toml:"semver_bump"`
	AdditionsLOC           int              `json:"additions_loc" yaml:"additions_loc" toml:"additions_loc"`
	DeletionsLOC           int              `json:"deletions_loc" yaml:"deletions_loc" toml:"deletions_loc"`
	SelectorsAdded         []string         `json:"selectors_added" yaml:"selectors_added" toml:"selectors_added"`
	SelectorsRemoved       []string         `json:"selectors_removed" yaml:"selectors_removed" toml:"selectors_removed"`
	CSSVariablesAdded      []string         `json:"css_variables_added" yaml:"css_variables_added" toml:"css_variables_added"`
	CSSVariablesRemoved    []string         `json:"css_variables_removed" yaml:"css_variables_removed" toml:"css_variables_removed"`
	CSSVariablesChanged    []VariableChange `json:"css_variables_changed" yaml:"css_variables_changed" toml:"css_variables_changed"`
	ImportantCount         int              `json:"important_count" yaml:"important_count" toml:"important_count"`
	AverageSpecificity     float64          `json:"average_specificity" yaml:"average_specificity" toml:"average_specificity"`
	TotalSelectorsAnalyzed int              `json:"total_selectors_analyzed" yaml:"total_selectors_analyzed" toml:"total_selectors_analyzed"`
	ColorCounts            map[string]int   `json:"color_counts,omitempty" yaml:"color_counts,omitempty" toml:"color_counts,omitempty"`
	Specificities          []float64        `json:"-" yaml:"-" toml:"-"`
}

type VariableChange struct {
	Name     string `json:"name" yaml:"name" toml:"name"`
	OldValue string `json:"old_value" yaml:"old_value" toml:"old_value"`
	NewValue string `json:"new_value" yaml:"new_value" toml:"new_value"`
}

var selectorRe = regexp.MustCompile(`^\s*([.#][\w-]+(?:\s*[+>~\s][.#][\w-]+)*)\s*\{`)

var varSelectorRe = regexp.MustCompile(`^\s*(--[\w-]+)\s*:\s*(.+?);`)

func SemverBump(a, b string) string {
	va, aok := parseVersion(a)
	vb, bok := parseVersion(b)
	if !aok || !bok {
		return "unknown"
	}
	if vb[0] > va[0] {
		return "major"
	}
	if vb[1] > va[1] {
		return "minor"
	}
	if vb[2] > va[2] {
		return "patch"
	}
	return "none"
}

func parseVersion(v string) ([]int, bool) {
	var parts []int
	for _, s := range strings.SplitN(v, ".", 3) {
		var n int
		if _, err := fmt.Sscanf(s, "%d", &n); err == nil {
			parts = append(parts, n)
		} else {
			return []int{0, 0, 0}, false
		}
	}
	for len(parts) < 3 {
		parts = append(parts, 0)
	}
	return parts[:3], true
}

// countColors counts colour function and hex literal occurrences in a
// line with a single byte scan. It replaces the former five regex
// passes and reproduces their exact counting. The old patterns had no
// word boundaries, so a name inside a longer token still counted, and
// two overlaps arise: "oklch(" also matched the separate "lch("
// pattern, while "oklab(" was consumed whole by its own pattern and so
// never yielded a nested "lab(" match.
//
// Hex counting follows the old {3,8} pattern: at least three hex
// digits after "#", capped at eight, case insensitive.
func countColors(line string) map[string]int {
	counts := make(map[string]int)
	for i := 0; i < len(line); i++ {
		switch lower(line[i]) {
		case '#':
			// Count the hex digit run after the "#", capped at
			// eight digits like the old {3,8} pattern.
			j := i + 1
			for j < len(line) && j-i <= 9 && isHexDigit(line[j]) {
				j++
			}
			if j-i >= 4 { // "#" plus three or more digits
				counts["hex"]++
				i = j - 1 // resume after the consumed digits
			}
		case 'r':
			if hasFunc(line, i, "rgb") {
				counts["rgb"]++
				i += 4 // "rgb(" consumed
			} else if hasFunc(line, i, "rgba") {
				counts["rgb"]++
				i += 5 // "rgba(" consumed
			}
		case 'h':
			if hasFunc(line, i, "hwb") {
				counts["hwb"]++
				i += 4
			} else if hasFunc(line, i, "hsl") {
				counts["hsl"]++
				i += 4
			} else if hasFunc(line, i, "hsla") {
				counts["hsl"]++
				i += 5
			}
		case 'o':
			if hasFunc(line, i, "oklch") {
				// The old separate "lch(" pattern matched
				// inside "oklch(", so both keys counted.
				counts["oklch"]++
				counts["lch"]++
				i += 6
			} else if hasFunc(line, i, "oklab") {
				// "oklab(" was consumed whole by its own
				// pattern, so the nested "lab(" never
				// counted.
				counts["oklab"]++
				i += 6
			}
		case 'l':
			if hasFunc(line, i, "lab") {
				counts["lab"]++
				i += 4
			} else if hasFunc(line, i, "lch") {
				counts["lch"]++
				i += 4
			}
		case 'c':
			if hasFunc(line, i, "color") {
				counts["color()"]++
				i += 6
			}
		}
	}
	return counts
}

func lower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// hasFunc reports whether the colour function name starts at
// line[i] and is followed by an open bracket, case insensitively.
func hasFunc(line string, i int, name string) bool {
	if len(line)-i < len(name)+1 {
		return false
	}
	for k := 0; k < len(name); k++ {
		if lower(line[i+k]) != name[k] {
			return false
		}
	}
	return line[i+len(name)] == '('
}

func AnalyzeCSS(css string) *TLDRResult {
	r := &TLDRResult{}
	if css == "" {
		return r
	}
	var currentSelector string
	addedVars := map[string]string{}
	for _, line := range strings.Split(css, "\n") {
		r.AdditionsLOC++
		r.analyzeLine(line, "+", &currentSelector, varSelectorRe, addedVars, nil)
	}
	for name := range addedVars {
		r.CSSVariablesAdded = append(r.CSSVariablesAdded, name)
	}
	sortVariableLists(r)
	r.SelectorsAdded = dedupStrings(r.SelectorsAdded)
	return r
}

// sortVariableLists orders the variable lists so repeated runs and exported
// reports hold the same sequence. The lists are built from map iteration,
// which has no fixed order.
func sortVariableLists(r *TLDRResult) {
	sort.Strings(r.CSSVariablesAdded)
	sort.Strings(r.CSSVariablesRemoved)
	sort.Slice(r.CSSVariablesChanged, func(i, j int) bool {
		return r.CSSVariablesChanged[i].Name < r.CSSVariablesChanged[j].Name
	})
}

func AnalyzeDiff(diff string) *TLDRResult {
	r := &TLDRResult{}
	if diff == "" {
		return r
	}

	var currentSelector string
	addedVars := map[string]string{}
	removedVars := map[string]string{}

	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			r.AdditionsLOC++
			content := line[1:]
			r.analyzeLine(content, "+", &currentSelector, varSelectorRe, addedVars, removedVars)
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			r.DeletionsLOC++
			content := line[1:]
			r.analyzeLine(content, "-", &currentSelector, varSelectorRe, addedVars, removedVars)
		} else if !strings.HasPrefix(line, "@@") && !strings.HasPrefix(line, "---") && !strings.HasPrefix(line, "+++") {
			if sel := extractSelector(line); sel != "" {
				currentSelector = sel
			}
		}
	}

	for name, newVal := range addedVars {
		if oldVal, ok := removedVars[name]; ok {
			if oldVal != newVal {
				r.CSSVariablesChanged = append(r.CSSVariablesChanged, VariableChange{
					Name:     name,
					OldValue: oldVal,
					NewValue: newVal,
				})
			}
		} else {
			r.CSSVariablesAdded = append(r.CSSVariablesAdded, name)
		}
	}
	for name := range removedVars {
		if _, ok := addedVars[name]; !ok {
			r.CSSVariablesRemoved = append(r.CSSVariablesRemoved, name)
		}
	}
	sortVariableLists(r)

	r.SelectorsAdded = dedupStrings(r.SelectorsAdded)
	r.SelectorsRemoved = dedupStrings(r.SelectorsRemoved)
	return r
}

func (r *TLDRResult) analyzeLine(content, prefix string, currentSelector *string, varSelectorRe *regexp.Regexp, addedVars, removedVars map[string]string) {
	if sel := extractSelector(content); sel != "" {
		*currentSelector = sel
		r.TotalSelectorsAnalyzed++
		sp := specificity(sel)
		r.AverageSpecificity = (r.AverageSpecificity*float64(r.TotalSelectorsAnalyzed-1) + sp) / float64(r.TotalSelectorsAnalyzed)
		r.Specificities = append(r.Specificities, sp)
		switch prefix {
		case "+":
			r.SelectorsAdded = append(r.SelectorsAdded, sel)
		case "-":
			r.SelectorsRemoved = append(r.SelectorsRemoved, sel)
		}
	}

	if name, ok := firstCSSVarName(content); ok && isVarDefinition(content) {
		val := extractVarValue(content, varSelectorRe)
		switch prefix {
		case "+":
			addedVars[name] = val
		case "-":
			removedVars[name] = val
		}
	}

	if containsImportant(content) {
		r.ImportantCount++
	}

	for color, count := range countColors(content) {
		if r.ColorCounts == nil {
			r.ColorCounts = make(map[string]int)
		}
		r.ColorCounts[color] += count
	}
}

func extractVarValue(line string, re *regexp.Regexp) string {
	if line == "" {
		return ""
	}
	matches := re.FindStringSubmatch(line)
	if len(matches) >= 3 {
		return strings.TrimSpace(matches[2])
	}
	return ""
}

func isVarDefinition(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "--") && strings.Contains(trimmed, ":")
}

// firstCSSVarName returns the first --name token in the line, matching
// the former cssVarRe pattern --[\w-]+. Word characters are ASCII
// letters, digits and underscore, plus the hyphen. The scan honours
// nothing else: it reproduces the regex exactly, quoted strings
// included, because the old regex also matched inside strings.
func firstCSSVarName(line string) (string, bool) {
	for i := 0; i+1 < len(line); i++ {
		if line[i] != '-' || line[i+1] != '-' {
			continue
		}
		j := i + 2
		for j < len(line) && isVarNameByte(line[j]) {
			j++
		}
		if j > i+2 {
			return line[i:j], true
		}
		// "--" with no name bytes: the regex would still need a
		// match, so keep scanning after the second hyphen.
		i++
	}
	return "", false
}

func isVarNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-'
}

// containsImportant reports whether the line contains the substring
// "!important", replacing the former importantRe regex match.
func containsImportant(line string) bool {
	return strings.Contains(line, "!important")
}

func extractSelector(line string) string {
	trimmed := strings.TrimSpace(line)
	// Fast reject: the old regex needs a "." or "#" at the start.
	if trimmed == "" || trimmed[0] != '.' && trimmed[0] != '#' {
		return ""
	}
	matches := selectorRe.FindStringSubmatch(trimmed)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

func specificity(sel string) float64 {
	var score float64
	parts := strings.FieldsFunc(sel, func(r rune) bool {
		return r == ' ' || r == '>' || r == '+' || r == '~'
	})
	for _, p := range parts {
		if strings.HasPrefix(p, "#") {
			score += 100
		} else if strings.HasPrefix(p, ".") {
			score += 10
		} else {
			score += 1
		}
	}
	return score
}

func dedupStrings(s []string) []string {
	seen := make(map[string]struct{}, len(s))
	deduped := make([]string, 0, len(s))
	for _, v := range s {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			deduped = append(deduped, v)
		}
	}
	return deduped
}

func specificityStats(vals []float64) string {
	if len(vals) == 0 {
		return ""
	}
	sorted := make([]float64, len(vals))
	copy(sorted, vals)
	sort.Float64s(sorted)

	sum := 0.0
	freq := make(map[float64]int)
	for _, v := range sorted {
		sum += v
		freq[v]++
	}
	mean := sum / float64(len(sorted))

	median := 0.0
	if len(sorted)%2 == 1 {
		median = sorted[len(sorted)/2]
	} else {
		mid := len(sorted) / 2
		median = (sorted[mid-1] + sorted[mid]) / 2
	}

	modeVal := sorted[0]
	maxFreq := 0
	for v, c := range freq {
		if c > maxFreq {
			maxFreq = c
			modeVal = v
		}
	}

	return fmt.Sprintf("specificity mean %.1f  median %.1f  mode %.1f", mean, median, modeVal)
}

func (r *TLDRResult) MarshalJSON() ([]byte, error) {
	type Alias TLDRResult
	return json.MarshalIndent((*Alias)(r), "", "  ")
}

func (r *TLDRResult) MarshalYAML() ([]byte, error) {
	type Alias TLDRResult
	return yaml.Marshal((*Alias)(r))
}

func ExportTLDR(t *TLDRResult, path, format string) error {
	var data []byte
	var err error
	switch format {
	case "json":
		data, err = t.MarshalJSON()
	case "yaml":
		data, err = t.MarshalYAML()
	default:
		data, err = t.MarshalTOML()
	}
	if err != nil {
		return fmt.Errorf("marshal %s: %w", format, err)
	}
	return os.WriteFile(path, data, 0644)
}

// tomlEncode is a variable so tests can force the encode error, which the
// BurntSushi encoder cannot produce with normal TLDR values.
var tomlEncode = func(enc *toml.Encoder, v map[string]any) error {
	return enc.Encode(v)
}

func (r *TLDRResult) MarshalTOML() ([]byte, error) {
	var buf bytes.Buffer
	encoder := toml.NewEncoder(&buf)
	v := map[string]any{
		"version_a":                r.VersionA,
		"version_b":                r.VersionB,
		"additions_loc":            r.AdditionsLOC,
		"deletions_loc":            r.DeletionsLOC,
		"selectors_added":          r.SelectorsAdded,
		"selectors_removed":        r.SelectorsRemoved,
		"css_variables_added":      r.CSSVariablesAdded,
		"css_variables_removed":    r.CSSVariablesRemoved,
		"css_variables_changed":    r.CSSVariablesChanged,
		"important_count":          r.ImportantCount,
		"average_specificity":      r.AverageSpecificity,
		"total_selectors_analyzed": r.TotalSelectorsAnalyzed,
	}
	if r.VersionADate != "" {
		v["version_a_date"] = r.VersionADate
	}
	if r.VersionBDate != "" {
		v["version_b_date"] = r.VersionBDate
	}
	if r.SemverBump != "" {
		v["semver_bump"] = r.SemverBump
	}
	if len(r.ColorCounts) > 0 {
		v["color_counts"] = r.ColorCounts
	}
	if err := tomlEncode(encoder, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (r *TLDRResult) String() string {
	figlet := []string{
		"   ____  __________ ",
		"  / __ \\/ ____/ __ \\",
		" / / / / /   / / / /",
		"/ /_/ / /___/ /_/ / ",
		"\\____/\\____/_____/  ",
	}
	artWidth := 0
	for _, l := range figlet {
		if len(l) > artWidth {
			artWidth = len(l)
		}
	}

	var right []string
	right = append(right, fmt.Sprintf("  %s -> %s  (%s)", r.VersionA, r.VersionB, r.SemverBump))
	right = append(right, fmt.Sprintf("  %d insertions(+), %d deletions(-)", r.AdditionsLOC, r.DeletionsLOC))

	var parts []string
	netDelta := r.AdditionsLOC - r.DeletionsLOC
	if netDelta >= 0 {
		parts = append(parts, fmt.Sprintf("+%d LOC", netDelta))
	} else {
		parts = append(parts, fmt.Sprintf("%d LOC", netDelta))
	}
	if n := len(r.SelectorsAdded); n > 0 {
		parts = append(parts, fmt.Sprintf("+%d selectors", n))
	}
	if n := len(r.SelectorsRemoved); n > 0 {
		parts = append(parts, fmt.Sprintf("-%d selectors", n))
	}
	if n := len(r.CSSVariablesAdded); n > 0 {
		parts = append(parts, fmt.Sprintf("+%d variables", n))
	}
	if n := len(r.CSSVariablesRemoved); n > 0 {
		parts = append(parts, fmt.Sprintf("-%d variables", n))
	}
	if n := len(r.CSSVariablesChanged); n > 0 {
		parts = append(parts, fmt.Sprintf("~%d changed", n))
	}
	if r.ImportantCount > 0 {
		parts = append(parts, fmt.Sprintf("%d !important", r.ImportantCount))
	}
	var specificityLine string
	if r.TotalSelectorsAnalyzed > 0 {
		specificityLine = specificityStats(r.Specificities)
	}
	if len(r.ColorCounts) > 0 {
		colors := make([]string, 0, len(r.ColorCounts))
		for c := range r.ColorCounts {
			colors = append(colors, c)
		}
		sort.Strings(colors)
		var colorParts []string
		for _, c := range colors {
			colorParts = append(colorParts, fmt.Sprintf("%s:%d", c, r.ColorCounts[c]))
		}
		parts = append(parts, strings.Join(colorParts, " "))
	}
	for len(parts) > 0 {
		n := 3
		if n > len(parts) {
			n = len(parts)
		}
		right = append(right, "  "+strings.Join(parts[:n], ", "))
		parts = parts[n:]
	}
	if specificityLine != "" {
		right = append(right, "  "+specificityLine)
	}

	maxLines := len(figlet)
	// The right side holds at most five lines, so the branch below never
	// fires with the current content budget.
	if len(right) > maxLines {
		maxLines = len(right)
	}
	var out strings.Builder
	for i := 0; i < maxLines; i++ {
		l := ""
		if i < len(figlet) {
			l = figlet[i]
		}
		r := ""
		if i < len(right) {
			r = right[i]
		}
		out.WriteString(l)
		if r != "" {
			if i >= len(figlet) {
				out.WriteString(strings.Repeat(" ", artWidth))
			}
			out.WriteString("  ")
			out.WriteString(r)
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (r *TLDRResult) StatString() string {
	figlet := []string{
		"   ____  __________ ",
		"  / __ \\/ ____/ __ \\",
		" / / / / /   / / / /",
		"/ /_/ / /___/ /_/ / ",
		"\\____/\\____/_____/  ",
	}
	artWidth := 0
	for _, l := range figlet {
		if len(l) > artWidth {
			artWidth = len(l)
		}
	}

	var right []string
	right = append(right, fmt.Sprintf("  %s", r.VersionA))

	var parts []string
	parts = append(parts, fmt.Sprintf("%d LOC", r.AdditionsLOC))
	if n := len(r.SelectorsAdded); n > 0 {
		parts = append(parts, fmt.Sprintf("+%d selectors", n))
	}
	if n := len(r.SelectorsRemoved); n > 0 {
		parts = append(parts, fmt.Sprintf("-%d selectors", n))
	}
	if n := len(r.CSSVariablesAdded); n > 0 {
		parts = append(parts, fmt.Sprintf("+%d variables", n))
	}
	if n := len(r.CSSVariablesRemoved); n > 0 {
		parts = append(parts, fmt.Sprintf("-%d variables", n))
	}
	if n := len(r.CSSVariablesChanged); n > 0 {
		parts = append(parts, fmt.Sprintf("~%d changed", n))
	}
	if r.ImportantCount > 0 {
		parts = append(parts, fmt.Sprintf("%d !important", r.ImportantCount))
	}
	var specificityLine string
	if r.TotalSelectorsAnalyzed > 0 {
		specificityLine = specificityStats(r.Specificities)
	}
	if len(r.ColorCounts) > 0 {
		colors := make([]string, 0, len(r.ColorCounts))
		for c := range r.ColorCounts {
			colors = append(colors, c)
		}
		sort.Strings(colors)
		var colorParts []string
		for _, c := range colors {
			colorParts = append(colorParts, fmt.Sprintf("%s:%d", c, r.ColorCounts[c]))
		}
		parts = append(parts, strings.Join(colorParts, " "))
	}
	for len(parts) > 0 {
		n := 3
		if n > len(parts) {
			n = len(parts)
		}
		right = append(right, "  "+strings.Join(parts[:n], ", "))
		parts = parts[n:]
	}
	if specificityLine != "" {
		right = append(right, "  "+specificityLine)
	}

	return statLayout(figlet, right, artWidth)
}

// statLayout merges the figure lines with the right column beside it. A
// right column longer than the figure continues past it, padded to the art
// width. The analysis output stays within the five figure lines, so the
// overflow path is driven by the direct tests.
func statLayout(figlet []string, right []string, artWidth int) string {
	maxLines := len(figlet)
	if len(right) > maxLines {
		maxLines = len(right)
	}
	var out strings.Builder
	for i := 0; i < maxLines; i++ {
		l := ""
		if i < len(figlet) {
			l = figlet[i]
		}
		r := ""
		if i < len(right) {
			r = right[i]
		}
		out.WriteString(l)
		if r != "" {
			if i >= len(figlet) {
				out.WriteString(strings.Repeat(" ", artWidth))
			}
			out.WriteString("  ")
			out.WriteString(r)
		}
		out.WriteString("\n")
	}
	return out.String()
}
