# PLAN

This project is a Go CLI that diffs Obsidian `app.css` across versions. It uses
one plan file, a Makefile runner, and checks each version with `make test`,
`make lint`, and `make cover`. Coverage stands at about 92.2 percent after
v0.11.0, measured per function with `go tool cover -func`. The audit found two
performance bottlenecks: selector comparison in `check` allocates maps per
pair, and TLDR analysis runs eight regexes per line. `check` already parses
`app.css` once; no further change is planned there.

The v0.12.0 release has two goals. First, raise test coverage to 100 percent
for every function except `main()`. Second, cut the cost of the cold run of
`ocd origin`, the first run with an empty `.obsidian_cache`, which is dominated
by `core.EnsureAllCSS` downloading the app.css of every public desktop version.

## v0.12.0

The memory investigation below ran first. The suite now completes green with
every binary below a 35 MB peak, so `make test` and `make cover` are stable
on this host.

### investigation(test): Find the large memory use in the test suite

Files:
- none; the outcome lives in this plan

Check: a written plan, no code change yet.

Observed behaviour: full-package runs of `go test ./internal/tui/` and merged
profiles over all packages grew past the memory available on this host and the
runtime killed the process. Single-package test runs stay small. The cause is
unconfirmed, so the first step is measurement, not a fix.

Plan of investigation:

- [x] Reproduce with a memory ceiling. Run each package with
      `GOMEMLIMIT` set and a peak-RSS sampler to record peak RSS per package.
      Identify which package or test binary grows.
- [x] Split the suspects. Run `go test ./internal/tui/ -run TestKeys...`
      group by group. A single test that allocates hundreds of megabytes
      points at test data; a flat but high baseline across all tests points
      at package init or lipgloss stylesheet setup.
- [x] Take a heap profile of the worst binary with
      `go test ./internal/tui/ -run <suspect> -memprofile mem.out` and read
      it with `go tool pprof -top`. Look for large retained byte slices,
      diff strings, or parsed line slices held by test models. A
      `-memprofile` was not needed: the `go test -timeout` panic stack named
      the growing loop directly.
- [x] Check the known heavy paths. `newReadyDiffModel` builds a full model
      with a rendered viewport per call, `TestKeysRenderUnifiedBranches`
      renders every parsed line twice, and the side-by-side wrap tests render
      with narrow widths that force many wrap chunks. Count how many models
      each test builds and whether any slice keeps growing across loop
      iterations. These paths are all bounded: the fixtures hold a few
      hundred bytes and the wrap loops shrink their input each pass.
- [x] Check the merged coverage runs. `go test -coverpkg=./... ./...` builds
      one binary with every test in it; the combined binary can exceed the
      memory of any single package run without any single test being at
      fault. If that is the case, prefer per-package profiles merged with
      `gocovmerge`-style tooling over one merged run. Measured with the spin
      test skipped, every merged binary stays below 35 MB, so the merged runs
      were never at fault: they only carried the same one bad test.
- [x] Record the measured numbers, the confirmed cause, and the chosen fix,
      and only then plan the code change as its own section.

Findings: one test spins the `highlightOnCSS` match loop when the plain text
runs past the styled content, and its binary grows to 11.3 GB. With that
test skipped, the full tui package peaks at 32 MB and every other package
below 35 MB. `GOMEMLIMIT` cannot cap the growth because the spinning loop
keeps its buffer alive.

### fix(tui): Stop the highlightOnCSS match loop on exhausted content

Files:
- edit `internal/tui/diffmodel.go`
- edit `internal/tui/keys_test.go`

Check: make test

`highlightOnCSS` spins forever when the plain text runs past the styled
content, which is the case `TestDiffUnifiedFileHeaderAndOverrunMatch` feeds
it at `keys_test.go:1450`. The advance loop gives out content short of the
match, the copy loop cannot move the plain index either, and the outer loop
finds the same match again on every pass. The single test allocated 1.28 GB
in 2 s, about 640 MB per second, and the kernel ended the package run at
11.3 GB anon RSS.

- [x] Add a guard at the top of the outer match loop: when a match is found
      but `ci` has already reached `len(content)`, no bytes remain to realise
      the match, so stop the loop. Each pass consumes at least one byte of
      `content`, so the counter must reach the end and the loop must end.
- [x] Add a regression case where the copy loop spends its budget on escapes
      and a later plain tail still matches, for example
      `highlightOnCSS("\x1b[31mab", "abcbc", "bc", style)`, and assert a
      non-empty result.
- [x] Run the full tui package with the peak-RSS sampler and record a peak
      below 35 MB. The overrun tests keep their assertions unchanged: both
      must return non-empty output.

Result: the guard landed in `highlightOnCSS` and the regression case sits in
`TestDiffUnifiedFileHeaderAndOverrunMatch`. That test now finishes in under
one second instead of hanging. The full tui package runs to completion in
5.3 s at a peak of 35508 kB, and the only remaining failures are the two
unrelated `TestGap*` defects noted below.

Note: one map-order flake remains in `TestAnalyzeTrickyInputs`. It needs its
own section.

### test(tui): Restore the pending z zeroing and the search bar assertion

Files:
- edit `internal/tui/diffmodel.go`
- edit `internal/tui/gap_coverage_test.go`

Check: make test

The key handler extraction left two defects behind. `branchScrollToHunk`
kept a divergent copy of the pending z scroll logic without the zeroing else
branch that the live pre-extraction path had, so a hunk at or below half the
viewport height scrolled to the hunk line instead of staying at the top, and
`TestGapBranchScrollToHunk` failed with `YOffset = 2, want 0`. The search
bar assertion in `TestGapDiffModelViewBranches` failed because the styled
placeholder splits the word with escape bytes, which `strings.Contains`
cannot see through.

- [x] Restore the zeroing else branch in `branchScrollToHunk` so a hunk at
      or below half the viewport height keeps the offset at 0. This matches
      `branchPendingZ` and the pre-extraction behaviour, and the redundant
      `GotoTop` and line-step loop go with it.
- [x] Strip ANSI with the existing `stripANSI` helper before the search bar
      assertion, and correct the stale hunk comment in the scroll test.
- [x] Run the full suite green. All eight packages pass with the sampler
      attached and no binary above a 35 MB peak.

### refactor(tui): Extract testable key handlers

Files:
- edit `internal/tui/model.go`
- edit `internal/tui/diffmodel.go`
- create `internal/tui/keys_test.go`

Check: make test

- [x] Extract each `tea.KeyMsg` switch branch in `handleTableKey`,
      `handleSearchKey`, and `handleConfirmKey` into a pure function that
      takes the model and a key string.
- [x] Extract each branch of `handleNormalKey` and the render functions in
      `diffmodel.go` the same way.
- [x] Cover every branch of the extracted functions with unit tests that pass
      synthetic key strings. Cover help toggle, search backspace, enter, tab,
      char, confirm y, n, q, next hunk, prev hunk, scroll, yank line, yank
      hunk, yank all, open in editor, and each render branch.
- [x] Keep the `Update` methods as thin shells that call the extracted
      functions.
- [x] Close the reported gaps from `go tool cover -func`: `openInEditor`
      (66.7 percent), `model.Update` (65.2 percent), `highlightOnCSS`
      (70 percent), `handleNormalKey` (82.2 percent), `yankHunk`
      (81.8 percent), `handleConfirmKey` (83.3 percent), `yankAll`
      (80 percent), and `runTLDR` (85.7 percent).

Result: the handlers are pure `branch` functions in `model.go` and
`diffmodel.go`, the `Update` methods call them, and `keys_test.go` drives
each branch with synthetic key strings. The last uncovered blocks were the
mid-advance break in `highlightOnCSS`, the unknown-kind return in
`renderUnifiedLine`, and the write-failure, delta-lookup, and cleanup paths
in `openInEditor`. A `writeTempDiff` seam and an `execEditorProcess` seam
now drive the last three, and the package reads 100 percent per function.

### refactor(config): Make the global path testable

Files:
- edit `internal/config/config.go`
- edit `internal/config/config_test.go`

Check: make test

- [ ] Split the path resolution from the file stat, or make
      `globalConfigPath` injectable, so the stat-error branch in `mergeFiles`
      can run in a test.
- [ ] Add a test that triggers the non-NotExist stat error. The profile shows
      `config.go` lines 145 and 149 are uncovered: the `os.Stat` non-NotExist
      error that returns `fmt.Errorf("stat config ...")`, and the
      `globalConfigPath` `os.UserHomeDir` error branch (85.7 percent).

### test(core): Cover the remaining error branches

Files:
- edit `internal/core/coverage_extra_test.go`
- edit `internal/core/diff_test.go`
- edit `internal/core/export_test.go`
- edit `internal/core/tldr_test.go`
- edit `internal/core/sweep.go`

Check: make test

The original entries in this section are already covered by
`coverage_extra_test.go`: the `extractCSS` non-200/404 status branch, the
`ReleaseExists` default-status error, and the non-fresh path of
`ensureVersion`. Replace them with the branches still shown as uncovered in
`go tool cover -func`:

- [x] Cover the branches of `simpleUnifiedDiff` (diff.go, 70.4 percent):
      a pair of stylesheets large enough to skip Myers, equal lines, a moved
      or inserted line, a deleted line, and lines that trail in `a` or `b`
      alone. Add a test that forces `simpleUnifiedDiff` through a large
      `app.css` pair.
- [x] Cover the error branches of `ExportFile` (83.3 percent): the empty
      directory with a failing `os.Getwd`, `os.MkdirAll` failure, a marshal
      function that returns an error, and an unwritable output path.
- [x] Cover the residual `extract.go` branches: the failed `io.Copy` write in
      `extractCSS` (download write error), the `copyFileAtomic` close-error
      branch (72.2 percent), and the `tempPathIn` close-error branch
      (77.8 percent).
- [x] Cover the remaining branches of `TLDRResult.StatString` (75 percent) and
      `TLDRResult.String` (90.6 percent).
- [x] Remove the dead `marker.remove` branch in `probeReleases`: a version
      recorded in the marker is always skipped in the same run, so the
      branch could never fire. The marker method keeps its direct tests in
      `probe_cache_test.go`, and the function doc now says the entry ages
      out instead.

Result: the listed branches were covered in earlier commits. `StatString`
gave its layout loop to a `statLayout` helper, and a direct test drives the
overflow path, because the analysis output can never wrap past the five
figure lines. `probeReleases` lost a branch that no input could reach. The
core package now reads 100 percent per function.

### test(cmd/origin): Cover the RunE error branches

Files:
- edit `cmd/origin_test.go`
- edit `cmd/origin.go`

Check: make test

The profile shows `NewOriginCmd` at 88.7 percent. The uncovered lines are the
error returns inside `RunE`:

- [x] Cover the cache-initialisation error by pointing the metadata cache at
      an unwritable location so `cache.New` fails.
- [x] Cover the "no Obsidian versions found" error by serving an empty RSS
      list with an empty cache of extracted CSS.
- [x] Cover the origin export error by forcing `ExportFile` to fail, for
      example with an unwritable output directory.
- [x] Cover the working-directory fallback in the export block. `getwdFn`
      is a seam in `cmd/origin.go` like the one in `core.ExportFile`, and
      `TestOriginCmdExportDirFallback` injects a failure so the report
      exports into the directory written as ".".

Result: the three `RunE` error branches run under tests, and the last
uncovered block was the "." fallback for a failed working-directory lookup,
which surfaced after the incremental sweep landed. `NewOriginCmd` reads 100
percent in `go tool cover -func`.

### perf(core): Cache selector signatures

Files:
- edit `internal/core/selectors.go`
- create `internal/core/selectors_bench_test.go`

Check: make test

- [ ] Precompute one class and id signature per compound in the theme index
      before the target loop, so the pair loop stops re-splitting and
      re-tokenizing.
- [ ] Cache `splitSelector` results per selector string.
- [ ] Benchmark `ocd check` with the flexcyon theme before and after. Record
      the numbers in the test file header.

### perf(tldr): Reduce regex work per line

Files:
- edit `internal/core/tldr.go`
- create `internal/core/tldr_bench_test.go`

Check: make test

- [ ] Benchmark `ocd stat` and `ocd diff --tldr` on a large `app.css` first.
      Skip this feature when the benchmark shows no cost.
- [ ] Replace the per-line regex set with one pass over each line, or with a
      byte scan, and keep the output identical.

### perf(tui): Build an early-access lookup

Files:
- edit `internal/tui/model.go`

Check: make test

- [ ] Build a map of early-access versions once in `buildRows`.
- [ ] Consult the map in `applyFilters` instead of scanning `m.result.RSS`
      for each row.

### perf(origin): Download and search ascending with an early stop

Files:
- edit `internal/core/origin.go`
- edit `internal/core/sweep.go`
- edit `cmd/origin.go`
- edit `internal/core/origin_test.go`

Check: make test

The cold path in `cmd/origin.go` calls `EnsureAllCSS` over every version, which
downloads each app.css, and then calls `FindOrigin`. `FindOrigin` scans in
ascending version order, and the first version that contains the target is the
origin. Today the run downloads every version even when the target appears in
one of the first few releases.

- [ ] Add `core.FindOriginIncremental(target string, isVariable bool,
      versions []string, opts SweepOptions) *OriginResult`. It walks the
      versions in ascending order. For each version it uses an already cached
      app.css when one is fresh; otherwise it downloads that one version and
      parses it. It records the first version that contains the target as
      `Introduced`, marks `Found`, and stops, so versions newer than the origin
      are never downloaded.
- [ ] Run `probeReleases` once over the versions that need a download before
      the loop, so a version with no release is marked unavailable instead of
      causing a failed download. Pass the availability result into the loop.
- [ ] Lead `cmd/origin.go` through `FindOriginIncremental` instead of
      `EnsureAllCSS` plus `FindOrigin`. Keep the `Cache: ...` summary line by
      having the incremental path build the same `SweepResult` counts.
- [ ] State the output change in the command help: when the loop stops early,
      `Versions` lists the versions searched up to and including the origin,
      not every later version. Update `TestFindOriginReportsScannedVersions`
      and any test that asserts the full `Versions` list so they match the new
      `Scanned` and `Versions` values.
- [ ] Verify with a test that serves two versions and asks for a target found
      only in the older one: assert the newer version is never downloaded.

### perf(sweep): Persist the unavailable-versions probe result

Files:
- edit `internal/core/sweep.go`
- edit `internal/core/extract.go`
- create `internal/core/probe_cache_test.go`

Check: make test

Every `EnsureAllCSS` run re-sends a HEAD probe for each pending version that
has no GitHub release, even when nothing changed. About 10 of the 108 public
desktop versions have no release, so each expired or forced run repeats those
round trips.

- [ ] Write a small marker file under `CSSDir` that lists the versions found
      to have no release, keyed by the version string.
- [ ] Consult the marker in `probeReleases` before sending the HEAD requests,
      and only probe versions that are new or whose marker entry is older than
      the configured cache age.
- [ ] Re-probe a version after the cache age passes so a release that appears
      later is still picked up. This keeps the guarantee that is currently
      documented in `sweep.go` and `AGENTS.md`.
- [ ] Add tests that seed a marker file and assert the unavailable versions
      are skipped without a network call, and that an aged marker is probed
      again.

### perf(origin): Add a bounded sweep concurrency flag

Files:
- edit `cmd/origin.go`
- edit `cmd/check.go`
- edit `cmd/origin_test.go`

Check: make test

`SweepOptions.Concurrency` and `ParallelFor` already honour a caller-supplied
limit, and `DefaultSweepConcurrency` is 8. Expose that knob so users can bound
the load on GitHub during a cold run.

- [ ] Add a `--concurrency` flag to `origin` and `--compat-sweep` that maps to
      `SweepOptions.Concurrency` with a default of `DefaultSweepConcurrency`.
- [ ] Document the flag in the command help and in `docs/CONFIG.md`.
- [ ] Add a test that passes a concurrency of zero and asserts the default is
      used, and one that passes a value and asserts `ParallelFor` keeps the
      in-flight count within that bound.

### perf(origin): Verified no-change notes

These are the options the audit considered and then rejected for the reasons
shown. Record them so the analysis is not repeated.

- [ ] Probe reuse between the sweep phases is already implemented. Phase one
      HEAD-probes the pending versions and phase two downloads only the
      available ones. The probe result cannot be reused for the download,
      because the GET itself must confirm the release through any redirect.
- [ ] `EnsureAllCSS` already skips cached-fresh versions before probing, so
      only genuinely expired or missing versions are touched. No change is
      planned there.
- [ ] The cold run downloads every version because the origin answer spans the
      whole public history. The incremental early stop is the only way to
      avoid that cost, and it applies only when the target is introduced early.

### docs: Record the coverage exception

Files:
- edit `v0.12.0-plan.md`
- edit `Makefile`

Check: make cover

- [ ] Document `main()` as an intentional runtime boundary. `main()` calls
      `os.Exit` and cannot run in a test process.
- [ ] Make the `cover` target report per-function coverage so a check can
      assert 100 percent for every other function.
