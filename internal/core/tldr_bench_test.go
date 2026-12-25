package core

import (
	"strings"
	"testing"
)

// buildSyntheticCSS builds a large, realistic app.css-like stylesheet.
// It mixes variables, @media blocks, selectors, colours, !important,
// comments and quoted strings so the analysis exercises every path.
func buildSyntheticCSS(blocks int) string {
	var b strings.Builder
	b.WriteString(":root {\n")
	for i := 0; i < 40; i++ {
		b.WriteString("\t--syn-var-")
		b.WriteString(synItoa(i))
		b.WriteString(": oklch(0.7 0.1 ")
		b.WriteString(itoa(i * 7))
		b.WriteString(");\n")
	}
	b.WriteString("}\n\n")
	for i := 0; i < blocks; i++ {
		n := synItoa(i)
		b.WriteString("/* block ")
		b.WriteString(n)
		b.WriteString(" with a quoted \"--not-a-var: value\" string */\n")
		b.WriteString(".theme-" + n + " .workspace-leaf-content > .view-header {\n")
		b.WriteString("\tbackground: rgb(" + itoa(i%256) + ", 128, 128);\n")
		b.WriteString("\tcolor: #" + hexColor(i) + ";\n")
		b.WriteString("\tborder-color: hsla(" + itoa(i%360) + ", 50%, 50%, 0.5);\n")
		b.WriteString("\tfont-weight: 600 !important;\n")
		b.WriteString("\t--local-var-" + n + ": lab(50% 20 30);\n")
		b.WriteString("\tcontent: \"--quoted-" + n + ": inside string\";\n")
		b.WriteString("\tmargin: 0 auto;\n")
		b.WriteString("}\n\n")
		b.WriteString("@media (max-width: 768px) {\n")
		b.WriteString("\t.mobile-" + n + " .nav-point,\n")
		b.WriteString("\t.mobile-" + n + " .nav-point + .sidebar {\n")
		b.WriteString("\t\topacity: 0.9;\n")
		b.WriteString("\t\taccent-color: color(display-p3 1 0 0);\n")
		b.WriteString("\t}\n")
		b.WriteString("}\n\n")
	}
	return b.String()
}

func synItoa(i int) string {
	if i == 0 {
		return "0"
	}
	var digits []byte
	for i > 0 {
		digits = append([]byte{byte('0' + i%10)}, digits...)
		i /= 10
	}
	return string(digits)
}

func hexColor(i int) string {
	const hex = "0123456789abcdef"
	c := i % 0xffffff
	out := make([]byte, 6)
	for j := 5; j >= 0; j-- {
		out[j] = hex[c%16]
		c /= 16
	}
	return string(out)
}

func BenchmarkAnalyzeCSSLarge(b *testing.B) {
	css := buildSyntheticCSS(1500)
	b.Logf("synthetic CSS size: %d bytes", len(css))
	b.SetBytes(int64(len(css)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		AnalyzeCSS(css)
	}
}

func BenchmarkAnalyzeDiffLarge(b *testing.B) {
	base := buildSyntheticCSS(750)
	var sb strings.Builder
	sb.WriteString("--- v1.0.0\n+++ v1.1.0\n")
	for _, line := range strings.Split(base, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sb.WriteString("+")
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	diff := sb.String()
	b.Logf("synthetic diff size: %d bytes", len(diff))
	b.SetBytes(int64(len(diff)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		AnalyzeDiff(diff)
	}
}
