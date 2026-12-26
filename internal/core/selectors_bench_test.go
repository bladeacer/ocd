package core

// Benchmark methodology
//
// The hot path benchmarked here is CompareSelectors, and specifically its
// pair loop: every target selector is tested against every theme selector
// with SelectorCovers. A real Obsidian run pairs roughly 5,000 target
// selectors with a similar number of theme selectors, so the loop runs
// about 25 million pair checks and once re-split and re-tokenised the theme
// side for every one of them.
//
// The benchmark uses synthetic data, not a real theme file, so it runs
// anywhere and stays stable:
//
//   - 500 target selectors shaped like Obsidian's: long descendant chains
//     such as ".workspace-leaf.mod-active .cm-content", plus child and
//     sibling combinators, pseudo-classes, and attribute selectors.
//   - 500 theme selectors shaped like a theme: short leftmost compounds
//     such as ".workspace-leaf" and "body", with a few long chains.
//
// Each iteration calls CompareSelectors once over the full pair space. Run
// it with a fixed iteration count for quick checks, for example
// `go test -bench=. -benchtime=10x ./internal/core/ -run XXX`, and with the
// default sampling for stable numbers.
//
// Measured results (10 iterations per run, median of three runs, on the
// 12th Gen Intel i7-1255U host), at commit 3852c8d and at its parent:
//
//	version   ns/op       B/op        allocs/op
//	before    878687620   288788478   6018973
//	after     208227054   65174921    667624
//
// The signature cache and the per-compound signatures make the pair loop
// about 4.2x faster, allocate about 4.4x less memory, and issue about 9x
// fewer allocations.
import (
	"fmt"
	"strings"
	"testing"
)

// benchTargetSelectors builds a representative Obsidian selector set.
func benchTargetSelectors(n int) map[string]bool {
	sels := make(map[string]bool, n)
	shapes := []string{
		".workspace-leaf.mod-active .cm-content",
		".workspace-leaf > .workspace-leaf-content > .view-content",
		".markdown-preview-view %d",
		".nav-file-title[data-path=%d] .nav-file-title-content",
		".tree-item-self.is-clickable:hover %d",
		".cm-s-obsidian .cm-line %d",
		"body %d",
		".theme-dark %d",
		".vault-%d .app-container .workspace",
		".modal-container .modal %d ~ .modal %d",
	}
	i := 0
	for len(sels) < n {
		shape := shapes[i%len(shapes)]
		sel := fmt.Sprintf(shape, i, i/3)
		sel = strings.ReplaceAll(sel, " %d", fmt.Sprintf(".leaf-%d", i))
		sel = strings.ReplaceAll(sel, "  ", " ")
		sels[sel] = true
		i++
	}
	return sels
}

// benchThemeSelectors builds a representative theme selector set. Theme
// selectors are usually shorter: a base compound that reaches deep into the
// target chains, plus a few chains of their own.
func benchThemeSelectors(n int) map[string]bool {
	sels := make(map[string]bool, n)
	shapes := []string{
		".workspace-leaf",
		".cm-content",
		".markdown-preview-view",
		".nav-file-title",
		".tree-item-self",
		".modal-container",
		"body",
		".theme-dark",
		".app-container",
		".workspace-leaf-content .view-content %d",
		".nav-%d",
		".cm-s-obsidian",
	}
	i := 0
	for len(sels) < n {
		shape := shapes[i%len(shapes)]
		sel := fmt.Sprintf(shape, i)
		sel = strings.ReplaceAll(sel, " %d", fmt.Sprintf(" .part-%d", i))
		sel = strings.ReplaceAll(sel, "  ", " ")
		sels[sel] = true
		i++
	}
	return sels
}

// BenchmarkCompareSelectors measures the selector-matching hot path over a
// full 500 by 500 pair space.
func BenchmarkCompareSelectors(b *testing.B) {
	target := &CSSIndex{Selectors: benchTargetSelectors(500)}
	theme := &CSSIndex{Selectors: benchThemeSelectors(500)}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep := CompareSelectors("1.0.0", "theme.css", target, theme)
		if rep.Covered+rep.Uncovered != rep.TargetCount {
			b.Fatalf("inconsistent report: %+v", rep)
		}
	}
}
