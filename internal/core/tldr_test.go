package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestAnalyzeDiff(t *testing.T) {
	diff := `--- v1.0.0
+++ v1.1.0
@@ -1,5 +1,6 @@
 .class1 {
   color: red;
+  font-size: 14px;
 }
-.old-class {
-  display: none;
+.new-class {
+  display: block;
 }
 :root {
   --primary: blue;
+  --secondary: green;
-  --tertiary: yellow;
+  --primary: darkblue;
 }`

	r := AnalyzeDiff(diff)
	if r.AdditionsLOC != 5 {
		t.Errorf("AdditionsLOC = %d, want 5", r.AdditionsLOC)
	}
	if r.DeletionsLOC != 3 {
		t.Errorf("DeletionsLOC = %d, want 3", r.DeletionsLOC)
	}
	if len(r.SelectorsAdded) == 0 {
		t.Error("expected selectors added")
	}
	if len(r.CSSVariablesAdded) == 0 {
		t.Error("expected CSS variables added")
	}
	if r.ImportantCount != 0 {
		t.Errorf("ImportantCount = %d, want 0", r.ImportantCount)
	}
	if r.AverageSpecificity <= 0 {
		t.Error("expected positive average specificity")
	}
}

func TestAnalyzeDiffImportant(t *testing.T) {
	diff := `--- a
+++ b
@@ -1 +1 @@
+  color: red !important;`

	r := AnalyzeDiff(diff)
	if r.ImportantCount != 1 {
		t.Errorf("ImportantCount = %d, want 1", r.ImportantCount)
	}
}

func TestAnalyzeDiffEmpty(t *testing.T) {
	r := AnalyzeDiff("")
	if r.AdditionsLOC != 0 || r.DeletionsLOC != 0 {
		t.Error("expected zero counts for empty diff")
	}
}

func TestAnalyzeDiffSelectorAdded(t *testing.T) {
	diff := `--- a
+++ b
@@ -1 +1 @@
+.new-selector { }`

	r := AnalyzeDiff(diff)
	if len(r.SelectorsAdded) != 1 || r.SelectorsAdded[0] != ".new-selector" {
		t.Errorf("SelectorsAdded = %v, want [.new-selector]", r.SelectorsAdded)
	}
}

func TestAnalyzeDiffSelectorRemoved(t *testing.T) {
	diff := `--- a
+++ b
@@ -1 +1 @@
-.old-selector { }`

	r := AnalyzeDiff(diff)
	if len(r.SelectorsRemoved) != 1 || r.SelectorsRemoved[0] != ".old-selector" {
		t.Errorf("SelectorsRemoved = %v, want [.old-selector]", r.SelectorsRemoved)
	}
}

func TestAnalyzeDiffVariableChange(t *testing.T) {
	diff := `--- a
+++ b
@@ -1,2 +1,2 @@
-  --primary: red;
+  --primary: blue;`

	r := AnalyzeDiff(diff)
	if len(r.CSSVariablesChanged) == 0 {
		t.Fatal("expected variable change")
	}
	if r.CSSVariablesChanged[0].OldValue != "red" || r.CSSVariablesChanged[0].NewValue != "blue" {
		t.Errorf("variable change = %+v, want OldValue=red NewValue=blue", r.CSSVariablesChanged[0])
	}
	if len(r.CSSVariablesAdded) != 0 {
		t.Errorf("CSSVariablesAdded = %v, want empty", r.CSSVariablesAdded)
	}
	if len(r.CSSVariablesRemoved) != 0 {
		t.Errorf("CSSVariablesRemoved = %v, want empty", r.CSSVariablesRemoved)
	}
}

func TestAnalyzeDiffUnchangedVar(t *testing.T) {
	diff := `--- a
+++ b
@@ -1,2 +1,2 @@
-  --primary: red;
+  --primary: red;`

	r := AnalyzeDiff(diff)
	if len(r.CSSVariablesChanged) != 0 {
		t.Errorf("expected no changed variables for identical values, got %+v", r.CSSVariablesChanged)
	}
	if len(r.CSSVariablesAdded) != 0 {
		t.Errorf("CSSVariablesAdded = %v, want empty", r.CSSVariablesAdded)
	}
	if len(r.CSSVariablesRemoved) != 0 {
		t.Errorf("CSSVariablesRemoved = %v, want empty", r.CSSVariablesRemoved)
	}
}

func TestSpecificity(t *testing.T) {
	tests := []struct {
		sel  string
		want float64
	}{
		{".class", 10},
		{"#id", 100},
		{"div", 1},
		{".class1 .class2", 20},
		{"#id .class", 110},
	}
	for _, tt := range tests {
		got := specificity(tt.sel)
		if got != tt.want {
			t.Errorf("specificity(%q) = %f, want %f", tt.sel, got, tt.want)
		}
	}
}

func TestExtractSelector(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{".class { }", ".class"},
		{"#id { color: red; }", "#id"},
		{"div { }", ""},
		{"  .nested .class { }", ".nested .class"},
		{"not a selector", ""},
	}
	for _, tt := range tests {
		got := extractSelector(tt.line)
		if got != tt.want {
			t.Errorf("extractSelector(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestIsVarDefinition(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"--primary: red;", true},
		{"  --secondary: blue;", true},
		{"color: red;", false},
		{"--invalid", false},
		{"var(--primary)", false},
	}
	for _, tt := range tests {
		got := isVarDefinition(tt.line)
		if got != tt.want {
			t.Errorf("isVarDefinition(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

func TestMarshalMethods(t *testing.T) {
	r := &TLDRResult{
		VersionA:     "1.0.0",
		VersionB:     "1.1.0",
		AdditionsLOC: 10,
		DeletionsLOC: 5,
	}
	jsonData, err := r.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if len(jsonData) == 0 {
		t.Error("expected non-empty JSON")
	}

	yamlData, err := r.MarshalYAML()
	if err != nil {
		t.Fatalf("MarshalYAML: %v", err)
	}
	if len(yamlData) == 0 {
		t.Error("expected non-empty YAML")
	}

	tomlData, err := r.MarshalTOML()
	if err != nil {
		t.Fatalf("MarshalTOML: %v", err)
	}
	if len(tomlData) == 0 {
		t.Error("expected non-empty TOML")
	}
}

func TestTLDRString(t *testing.T) {
	r := &TLDRResult{
		VersionA:     "1.0.0",
		VersionB:     "1.1.0",
		AdditionsLOC: 10,
		DeletionsLOC: 5,
	}
	s := r.String()
	if s == "" {
		t.Error("expected non-empty string")
	}
}

func TestSemverBump(t *testing.T) {
	tests := []struct {
		a, b string
		want string
	}{
		{"1.0.0", "2.0.0", "major"},
		{"1.0.0", "1.1.0", "minor"},
		{"1.0.0", "1.0.1", "patch"},
		{"1.0.0", "1.0.0", "none"},
		{"abc", "def", "unknown"},
	}
	for _, tt := range tests {
		got := SemverBump(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("SemverBump(%q, %q) = %q, want %q", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCountColors(t *testing.T) {
	line := "color: #fff; background: rgb(0,0,0); border: hsl(0,0%,0%);"
	counts := countColors(line)
	if counts["hex"] != 1 {
		t.Errorf("hex count = %d, want 1", counts["hex"])
	}
	if counts["rgb"] != 1 {
		t.Errorf("rgb count = %d, want 1", counts["rgb"])
	}
	if counts["hsl"] != 1 {
		t.Errorf("hsl count = %d, want 1", counts["hsl"])
	}
}

func TestCountColorsNone(t *testing.T) {
	line := "font-size: 14px; display: block;"
	counts := countColors(line)
	if len(counts) != 0 {
		t.Errorf("expected no colors, got %v", counts)
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		v      string
		want   []int
		wantOK bool
	}{
		{"1.2.3", []int{1, 2, 3}, true},
		{"0.0.0", []int{0, 0, 0}, true},
		{"10.20.30", []int{10, 20, 30}, true},
		{"1.2", []int{1, 2, 0}, true},
		{"abc", []int{0, 0, 0}, false},
		{"1.2.3.4", []int{1, 2, 3}, true},
	}
	for _, tt := range tests {
		got, ok := parseVersion(tt.v)
		if ok != tt.wantOK {
			t.Errorf("parseVersion(%q) ok = %v, want %v", tt.v, ok, tt.wantOK)
			continue
		}
		if len(got) != 3 {
			t.Errorf("parseVersion(%q) len = %d, want 3", tt.v, len(got))
			continue
		}
		for i := 0; i < 3; i++ {
			if got[i] != tt.want[i] {
				t.Errorf("parseVersion(%q)[%d] = %d, want %d", tt.v, i, got[i], tt.want[i])
			}
		}
	}
}

func TestAnalyzeDiffColorCounts(t *testing.T) {
	diff := `--- a
+++ b
@@ -1 +1 @@
+  color: #fff; background: rgb(0,0,0);`
	r := AnalyzeDiff(diff)
	if r.ColorCounts == nil {
		t.Fatal("expected color counts")
	}
	if r.ColorCounts["hex"] != 1 {
		t.Errorf("hex count = %d, want 1", r.ColorCounts["hex"])
	}
	if r.ColorCounts["rgb"] != 1 {
		t.Errorf("rgb count = %d, want 1", r.ColorCounts["rgb"])
	}
}

func TestAnalyzeDiffOklch(t *testing.T) {
	diff := `--- a
+++ b
@@ -1 +1 @@
+  color: oklch(0.5 0.2 180);`
	r := AnalyzeDiff(diff)
	if r.ColorCounts == nil {
		t.Fatal("expected color counts")
	}
	if r.ColorCounts["oklch"] != 1 {
		t.Errorf("oklch count = %d, want 1", r.ColorCounts["oklch"])
	}
}

func TestAnalyzeDiffVarOnly(t *testing.T) {
	diff := `--- a
+++ b
@@ -1,2 +1,2 @@
-  --x: red;
+  --y: blue;`
	r := AnalyzeDiff(diff)
	if len(r.CSSVariablesAdded) != 1 || r.CSSVariablesAdded[0] != "--y" {
		t.Errorf("CSSVariablesAdded = %v, want [--y]", r.CSSVariablesAdded)
	}
	if len(r.CSSVariablesRemoved) != 1 || r.CSSVariablesRemoved[0] != "--x" {
		t.Errorf("CSSVariablesRemoved = %v, want [--x]", r.CSSVariablesRemoved)
	}
	if len(r.CSSVariablesChanged) != 0 {
		t.Errorf("CSSVariablesChanged = %v, want []", r.CSSVariablesChanged)
	}
}

func TestAnalyzeCSS(t *testing.T) {
	css := ".foo {\n  color: red;\n  padding: 8px;\n}\n"
	r := AnalyzeCSS(css)
	if r == nil {
		t.Fatal("AnalyzeCSS returned nil")
	}
	if r.AdditionsLOC == 0 {
		t.Errorf("AdditionsLOC = %d, want >0", r.AdditionsLOC)
	}
	if r.TotalSelectorsAnalyzed == 0 {
		t.Error("TotalSelectorsAnalyzed should be >0 for .foo selector")
	}
	if r.AverageSpecificity <= 0 {
		t.Error("expected positive average specificity")
	}
}

func TestDedupStrings(t *testing.T) {
	input := []string{"a", "b", "a", "c", "b"}
	result := dedupStrings(input)
	if len(result) != 3 {
		t.Errorf("expected 3 deduped strings, got %d", len(result))
	}
	if result[0] != "a" || result[1] != "b" || result[2] != "c" {
		t.Errorf("unexpected deduped result: %v", result)
	}
}

// TestAnalyzeTrickyInputs pins TLDR behaviour on inputs with quoted
// strings containing "--var:" style text, comments, and multi-line
// declarations. These cases must keep the pre-optimisation results.
func TestAnalyzeTrickyInputs(t *testing.T) {
	tests := []struct {
		name string
		css  string
		want TLDRResult
	}{
		{
			name: "quoted string with var-looking content",
			css:  "a.cls {\n\tcontent: \"--x: 1\";\n\t--a: \"b --c: d\";\n\tcolor: red;\n}",
			want: TLDRResult{
				AdditionsLOC:      5,
				CSSVariablesAdded: []string{"--a"},
			},
		},
		{
			name: "comment line with var-looking content",
			css:  "/* --comment-var: red; */\n--real: blue;",
			want: TLDRResult{
				AdditionsLOC:      2,
				CSSVariablesAdded: []string{"--real"},
			},
		},
		{
			name: "multi-line declaration",
			css:  "--x: value\n  more;\n--y: ;",
			want: TLDRResult{
				AdditionsLOC:      3,
				CSSVariablesAdded: []string{"--x", "--y"},
			},
		},
		{
			name: "quoted string does not hide selector",
			css:  ".a { content: \"} .b { color: red\"; }\n.c { color: green; }",
			want: TLDRResult{
				AdditionsLOC:           2,
				SelectorsAdded:         []string{".a", ".c"},
				TotalSelectorsAnalyzed: 2,
				AverageSpecificity:     10,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AnalyzeCSS(tt.css)
			got.SelectorsAdded = dedupStrings(got.SelectorsAdded)
			if got.AdditionsLOC != tt.want.AdditionsLOC {
				t.Errorf("AdditionsLOC = %d, want %d", got.AdditionsLOC, tt.want.AdditionsLOC)
			}
			if !equalStrings(got.CSSVariablesAdded, tt.want.CSSVariablesAdded) {
				t.Errorf("CSSVariablesAdded = %v, want %v", got.CSSVariablesAdded, tt.want.CSSVariablesAdded)
			}
			if !equalStrings(got.SelectorsAdded, tt.want.SelectorsAdded) {
				t.Errorf("SelectorsAdded = %v, want %v", got.SelectorsAdded, tt.want.SelectorsAdded)
			}
			if got.TotalSelectorsAnalyzed != tt.want.TotalSelectorsAnalyzed {
				t.Errorf("TotalSelectorsAnalyzed = %d, want %d", got.TotalSelectorsAnalyzed, tt.want.TotalSelectorsAnalyzed)
			}
			if got.AverageSpecificity != tt.want.AverageSpecificity {
				t.Errorf("AverageSpecificity = %f, want %f", got.AverageSpecificity, tt.want.AverageSpecificity)
			}
		})
	}
}

// TestCountColorsTable pins colour counting on tricky lines.
func TestCountColorsTable(t *testing.T) {
	tests := []struct {
		line string
		want map[string]int
	}{
		{"color: #fff;", map[string]int{"hex": 1}},
		{"color: #abcd;", map[string]int{"hex": 1}},
		{"color: #abcdefghij;", map[string]int{"hex": 1}},
		{"color: #ab;", map[string]int{}},
		{"url(#not-hex); color: #f00;", map[string]int{"hex": 1}},
		{"##fff;", map[string]int{"hex": 1}},
		{"color: #12345678;", map[string]int{"hex": 1}},
		{"a: #fff #abc #12345;", map[string]int{"hex": 3}},
		{"color: rgb(0,0,0);", map[string]int{"rgb": 1}},
		{"color: rgba(0,0,0,0.5);", map[string]int{"rgb": 1}},
		{"color: RGB(1,2,3);", map[string]int{"rgb": 1}},
		{"color: hsl(0,0%,0%);", map[string]int{"hsl": 1}},
		{"color: hsla(0,0%,0%,0.4);", map[string]int{"hsl": 1}},
		{"color: OKLCH(0.5 0.2 180);", map[string]int{"oklch": 1, "lch": 1}},
		{"color: oklab(0.1 0.2 0.3);", map[string]int{"oklab": 1}},
		{"color: lab(50% 20 30);", map[string]int{"lab": 1}},
		{"color: lch(50% 20 30);", map[string]int{"lch": 1}},
		{"color: hwb(30 10% 20%);", map[string]int{"hwb": 1}},
		{"color: color(display-p3 1 0 0);", map[string]int{"color()": 1}},
		{"color: darkblue;", map[string]int{}},
		{"color: colorish(1);", map[string]int{}},
		{"var(--rgb(0,0,0));", map[string]int{"rgb": 1}},
	}
	for _, tt := range tests {
		got := countColors(tt.line)
		if len(got) != len(tt.want) {
			t.Errorf("countColors(%q) = %v, want %v", tt.line, got, tt.want)
			continue
		}
		for k, v := range tt.want {
			if got[k] != v {
				t.Errorf("countColors(%q)[%s] = %d, want %d", tt.line, k, got[k], v)
			}
		}
	}
}

// TestAnalyzeMatchesBaseline pins the full result against the output
// the regex implementation produced before the byte scan rewrite.
func TestAnalyzeMatchesBaseline(t *testing.T) {
	css := "/* --comment-var: red; */\n" +
		"a.cls {\n" +
		"\tcontent: \"--x: 1\";\n" +
		"\t--a: \"b --c: d\";\n" +
		"\tbackground: url(--img-x.png) #abc;\n" +
		"\tcolor: #ffffffff !important;\n" +
		"}\n" +
		"--x: value\n" +
		"  more;\n" +
		"--y: ;\n" +
		"--z:\"spaced\"  ;\n" +
		".sel + .other { color: oklab(0.1 0.2 0.3); }\n" +
		"#id > .child ~ .sib { border: 1px solid hwb(30 10% 20%); }"
	got := AnalyzeCSS(css)
	sort.Strings(got.CSSVariablesAdded)
	if got.AdditionsLOC != 13 {
		t.Errorf("AdditionsLOC = %d, want 13", got.AdditionsLOC)
	}
	if !equalStrings(got.CSSVariablesAdded, []string{"--a", "--x", "--y", "--z"}) {
		t.Errorf("CSSVariablesAdded = %v", got.CSSVariablesAdded)
	}
	if len(got.SelectorsAdded) != 0 {
		t.Errorf("SelectorsAdded = %v, want empty", got.SelectorsAdded)
	}
	if got.ImportantCount != 1 {
		t.Errorf("ImportantCount = %d, want 1", got.ImportantCount)
	}
	if got.ColorCounts["hex"] != 2 || got.ColorCounts["oklab"] != 1 || got.ColorCounts["hwb"] != 1 {
		t.Errorf("ColorCounts = %v", got.ColorCounts)
	}
	if got.TotalSelectorsAnalyzed != 0 {
		t.Errorf("TotalSelectorsAnalyzed = %d, want 0", got.TotalSelectorsAnalyzed)
	}
}

// sortVariableLists builds its lists from map iteration, so the comparison
// body only runs when the changed list holds two or more entries.
func TestSortVariableListsOrdersEveryList(t *testing.T) {
	r := &TLDRResult{
		CSSVariablesAdded:   []string{"--y", "--x"},
		CSSVariablesRemoved: []string{"--c", "--b"},
		CSSVariablesChanged: []VariableChange{
			{Name: "--z", OldValue: "1", NewValue: "2"},
			{Name: "--a", OldValue: "3", NewValue: "4"},
		},
	}

	sortVariableLists(r)

	if !equalStrings(r.CSSVariablesAdded, []string{"--x", "--y"}) {
		t.Errorf("CSSVariablesAdded = %v, want [--x --y]", r.CSSVariablesAdded)
	}
	if !equalStrings(r.CSSVariablesRemoved, []string{"--b", "--c"}) {
		t.Errorf("CSSVariablesRemoved = %v, want [--b --c]", r.CSSVariablesRemoved)
	}
	if r.CSSVariablesChanged[0].Name != "--a" || r.CSSVariablesChanged[1].Name != "--z" {
		t.Errorf("CSSVariablesChanged order = %s, %s, want --a, --z",
			r.CSSVariablesChanged[0].Name, r.CSSVariablesChanged[1].Name)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDedupStringsEmpty(t *testing.T) {
	result := dedupStrings(nil)
	if len(result) != 0 {
		t.Errorf("expected empty result, got %d", len(result))
	}
}

func TestSpecificityStats(t *testing.T) {
	vals := []float64{10, 100, 1}
	s := specificityStats(vals)
	if s == "" {
		t.Error("expected non-empty specificity stats")
	}
	if !strings.Contains(s, "mean") {
		t.Errorf("expected 'mean' in output, got %s", s)
	}
}

func TestSpecificityStatsEmpty(t *testing.T) {
	s := specificityStats(nil)
	if s != "" {
		t.Errorf("expected empty string for empty vals, got %q", s)
	}
}

// A right column longer than the figure wraps into extra lines past the
// art, padded to the art width. The analysis output never gets that wide,
// so the layout helper is driven directly.
func TestStatLayoutOverflow(t *testing.T) {
	figlet := []string{"a", "bb", "ccc"}
	right := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		right = append(right, fmt.Sprintf("line %d", i))
	}

	got := statLayout(figlet, right, 3)
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5: %q", len(lines), got)
	}
	for i := range lines {
		if i < len(figlet) {
			if want := figlet[i] + "  " + right[i]; lines[i] != want {
				t.Errorf("line %d = %q, want %q", i+1, lines[i], want)
			}
			continue
		}
		// Lines past the figure start with the art width in spaces.
		if prefix := strings.Repeat(" ", 3+2); !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("line %d = %q, want the art width padding first", i+1, lines[i])
		}
		if !strings.HasSuffix(lines[i], right[i]) {
			t.Errorf("line %d = %q, want %q at the end", i+1, lines[i], right[i])
		}
	}
}

func TestStatString(t *testing.T) {
	r := &TLDRResult{
		VersionA:     "1.0.0",
		AdditionsLOC: 10,
	}
	s := r.StatString()
	if s == "" {
		t.Error("expected non-empty StatString")
	}
}

func TestExportTLDR(t *testing.T) {
	r := &TLDRResult{
		VersionA:     "1.0.0",
		VersionB:     "1.1.0",
		AdditionsLOC: 10,
	}
	tmp := filepath.Join(t.TempDir(), "test.toml")
	err := ExportTLDR(r, tmp, "toml")
	if err != nil {
		t.Fatalf("ExportTLDR: %v", err)
	}
	if _, err := os.Stat(tmp); os.IsNotExist(err) {
		t.Error("expected file to exist")
	}
}

func TestExportTLDRJSON(t *testing.T) {
	r := &TLDRResult{
		VersionA: "1.0.0",
		VersionB: "1.1.0",
	}
	tmp := filepath.Join(t.TempDir(), "test.json")
	err := ExportTLDR(r, tmp, "json")
	if err != nil {
		t.Fatalf("ExportTLDR JSON: %v", err)
	}
	data, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"version_a"`) {
		t.Error("expected JSON output")
	}
}

func TestImportFileCSS(t *testing.T) {
	tmpCSS := filepath.Join(t.TempDir(), "theme.css")
	if err := os.WriteFile(tmpCSS, []byte(":root { --a: 1; }"), 0644); err != nil {
		t.Fatal(err)
	}
	destDir := filepath.Join(t.TempDir(), "import")
	path, err := ImportFile(tmpCSS, destDir)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if path == "" {
		t.Error("expected non-empty path")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Error("expected imported file to exist")
	}
}

func TestCopyFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src.css")
	dst := filepath.Join(t.TempDir(), "dst.css")
	if err := os.WriteFile(src, []byte("body {}"), 0644); err != nil {
		t.Fatal(err)
	}
	err := copyFileAtomic(src, dst)
	if err != nil {
		t.Fatalf("copyFileAtomic: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "body {}" {
		t.Errorf("expected 'body {}', got %s", string(data))
	}
}
