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

- [x] Split the path resolution from the file stat, or make
      `globalConfigPath` injectable, so the stat-error branch in `mergeFiles`
      can run in a test.
- [x] Add a test that triggers the non-NotExist stat error. The profile shows
      `config.go` lines 145 and 149 are uncovered: the `os.Stat` non-NotExist
      error that returns `fmt.Errorf("stat config ...")`, and the
      `globalConfigPath` `os.UserHomeDir` error branch (85.7 percent).

Result: the seams landed with the tests in commit 981eac9. `globalPathFn`
injects a global-path failure into `ResolveIn`, `globalConfigPath` takes fake
getenv and home-directory functions, and `mergeFiles` takes a stat function.
`TestGlobalConfigPathHomeDirError` drives the home-directory error and
`TestMergeFilesStatError` drives the non-NotExist stat error. The package
reads 100 percent per function.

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

- [x] Precompute one class and id signature per compound in the theme index
      before the target loop, so the pair loop stops re-splitting and
      re-tokenizing.
- [x] Cache `splitSelector` results per selector string.
- [x] Benchmark `ocd check` with the flexcyon theme before and after. Record
      the numbers in the test file header.

Result: `CompareSelectors` builds one `themeIndex` per theme selector before
the target loop, and each index holds one `compoundSig` per compound.
`cachedSplitSelector` caches the split parts per selector string. The
benchmark in `selectors_bench_test.go` measures the pair loop over 500 by 500
synthetic selectors instead of the flexcyon theme, so it runs anywhere and
stays stable. At the caching commit and its parent it measured about 879 ms
and 289 MB per op before the change against about 208 ms and 65 MB after,
which is a 4.2x speedup with 9x fewer allocations. The numbers sit in the
test file header.

### perf(tldr): Reduce regex work per line

Files:
- edit `internal/core/tldr.go`
- create `internal/core/tldr_bench_test.go`

Check: make test

- [x] Benchmark `ocd stat` and `ocd diff --tldr` on a large `app.css` first.
      Skip this feature when the benchmark shows no cost.
- [x] Replace the per-line regex set with one pass over each line, or with a
      byte scan, and keep the output identical.

Result: `BenchmarkAnalyzeCSSLarge` and `BenchmarkAnalyzeDiffLarge` in
`tldr_bench_test.go` measure the analysis on a synthetic stylesheet that
mixes variables, media blocks, colours, and quoted strings. The five
per-line colour regexes are gone: `countColors` counts colour functions and
hex literals in one byte scan and reproduces their exact counting, and the
two remaining regexes run once per line.

### perf(tui): Build an early-access lookup

Files:
- edit `internal/tui/model.go`

Check: make test

- [x] Build a map of early-access versions once in `buildRows`.
- [x] Consult the map in `applyFilters` instead of scanning `m.result.RSS`
      for each row.

Result: `buildRows` fills `m.earlyAccess` once, and `applyFilters` consults
the map instead of scanning the RSS list for every row. A lazy fallback
keeps the map correct when rows are set without `buildRows`.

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

- [x] Add `core.FindOriginIncremental(target string, isVariable bool,
      versions []string, opts SweepOptions) *OriginResult`. It walks the
      versions in ascending order. For each version it uses an already cached
      app.css when one is fresh; otherwise it downloads that one version and
      parses it. It records the first version that contains the target as
      `Introduced`, marks `Found`, and stops, so versions newer than the origin
      are never downloaded.
- [x] Run `probeReleases` once over the versions that need a download before
      the loop, so a version with no release is marked unavailable instead of
      causing a failed download. Pass the availability result into the loop.
- [x] Lead `cmd/origin.go` through `FindOriginIncremental` instead of
      `EnsureAllCSS` plus `FindOrigin`. Keep the `Cache: ...` summary line by
      having the incremental path build the same `SweepResult` counts.
- [x] State the output change in the command help: when the loop stops early,
      `Versions` lists the versions searched up to and including the origin,
      not every later version. Update `TestFindOriginReportsScannedVersions`
      and any test that asserts the full `Versions` list so they match the new
      `Scanned` and `Versions` values.
- [x] Verify with a test that serves two versions and asks for a target found
      only in the older one: assert the newer version is never downloaded.

Result: `core.FindOriginIncremental` walks the versions in ascending order,
reuses fresh cache entries, and stops at the origin, and `probeReleases` runs
once over the pending versions before the loop. `cmd/origin.go` leads through
it and builds the same `SweepResult` counts for the `Cache:` line. The command
help states that the search stops at the earliest version with the target.
`TestFindOriginIncrementalStopsEarly` and
`TestFindOriginIncrementalDownloadsOlderVersionFirst` assert that the newer
version is never downloaded, and `TestFindOriginReportsScannedVersions`
matches the new `Scanned` and `Versions` values.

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

- [x] Write a small marker file under `CSSDir` that lists the versions found
      to have no release, keyed by the version string.
- [x] Consult the marker in `probeReleases` before sending the HEAD requests,
      and only probe versions that are new or whose marker entry is older than
      the configured cache age.
- [x] Re-probe a version after the cache age passes so a release that appears
      later is still picked up. This keeps the guarantee that is currently
      documented in `sweep.go` and `AGENTS.md`.
- [x] Add tests that seed a marker file and assert the unavailable versions
      are skipped without a network call, and that an aged marker is probed
      again.

Result: `unavailable.txt` under `CSSDir` records the versions with no
release, one `version unixtime` pair per line. `probeReleases` consults the
marker before it sends HEAD requests, and entries older than the cache age
are dropped and probed again. `recordUnavailable` writes the marker from the
download seam, so the incremental origin search records misses too.
`probe_cache_test.go` covers the skip without a network call, the re-probe
after the marker ages, and the write failure.

### perf(origin): Add a bounded sweep concurrency flag

Files:
- edit `cmd/origin.go`
- edit `cmd/check.go`
- edit `cmd/origin_test.go`

Check: make test

`SweepOptions.Concurrency` and `ParallelFor` already honour a caller-supplied
limit, and `DefaultSweepConcurrency` is 8. Expose that knob so users can bound
the load on GitHub during a cold run.

- [x] Add a `--concurrency` flag to `origin` and `--compat-sweep` that maps to
      `SweepOptions.Concurrency` with a default of `DefaultSweepConcurrency`.
- [x] Document the flag in the command help and in `docs/CONFIG.md`.
- [x] Add a test that passes a concurrency of zero and asserts the default is
      used, and one that passes a value and asserts `ParallelFor` keeps the
      in-flight count within that bound.

Result: `origin` and `check --compat-sweep` take a `--concurrency` flag that
maps to `SweepOptions.Concurrency`, and a value of zero or less falls back to
`DefaultSweepConcurrency`. `docs/CONFIG.md` documents the flag for both
commands, `TestCommandFlagDefaults` asserts the default of 8, and
`TestSweepAllVersionsConcurrency` checks the zero fallback and the
pass-through. The in-flight bound itself is covered by the `ParallelFor` test
in `coverage_extra_test.go`.

### perf(origin): Verified no-change notes

These are the options the audit considered and then rejected for the reasons
shown. Record them so the analysis is not repeated.

- [x] Probe reuse between the sweep phases is already implemented. Phase one
      HEAD-probes the pending versions and phase two downloads only the
      available ones. The probe result cannot be reused for the download,
      because the GET itself must confirm the release through any redirect.
- [x] `EnsureAllCSS` already skips cached-fresh versions before probing, so
      only genuinely expired or missing versions are touched. No change is
      planned there.
- [x] The cold run downloads every version because the origin answer spans the
      whole public history. The incremental early stop is the only way to
      avoid that cost, and it applies only when the target is introduced early.

### docs: Record the coverage exception

Files:
- edit `v0.12.0-plan.md`
- edit `Makefile`

Check: make cover

- [x] Document `main()` as an intentional runtime boundary. `main()` calls
      `os.Exit` and cannot run in a test process.
- [x] Make the `cover` target report per-function coverage so a check can
      assert 100 percent for every other function.

Result: the `cover` target prints the per-function breakdown and flags every
function below 100 percent except `main`, and a comment in the `Makefile`
records `main()` as the intentional runtime boundary that calls `os.Exit`.
The documentation went into the `Makefile` rather than a separate plan file,
because the check lives next to the target it guards. The per-function check
now also surfaces the remaining command gaps that the next section closes.

### refactor(core): Expose the ASAR release URL as a seam

Files:
- edit `internal/core/extract.go`
- edit `internal/core/extract_test.go`
- edit `internal/core/origin_readcss_test.go`
- edit `internal/core/probe_cache_test.go`
- edit `internal/core/coverage_extra_test.go`
- edit `internal/core/coverage_test.go`
- edit `internal/core/sweep_test.go`
- edit `internal/core/origin_incremental_test.go`

Check: make test

The download URL is an unexported variable, so only core tests can point it
at a local server. The extract command needs the same ability to prove its
success branch, and the exported `core.CSSDir` and `cache.CacheDir` already
set the cross-package seam pattern.

- [x] Rename the unexported `asarReleaseURL` to the exported `AsarReleaseURL`
      with a comment that names it as the seam for download tests.
- [x] Update the core tests that set the URL.

Result: `core.AsarReleaseURL` is the exported download pattern, with a comment
that names it as the seam and points at `core.CSSDir` and `cache.CacheDir` as
the existing pattern. Eight core test files now set `AsarReleaseURL`, and the
cmd tests in the last section use the same seam to serve a local ASAR bundle.

### test(tui): Make the interact default testable through RunBrowser

Files:
- edit `internal/tui/model.go`
- create `internal/tui/runbrowser_test.go`

Check: make test

The `runInteract` default in `cmd/interact.go` closes over
`tui.New(f, force).Run()`, so no test can execute that body: without a
terminal the real program fails, and with one it would block the suite.

- [x] Add `RunBrowser(f, force)` to the tui package that wraps
      `New(f, force).Run()` and name it as the default interact runner.
- [x] Drive `RunBrowser` with a fake `newProgram` so the real body runs and
      the selection passes through.

Result: `tui.RunBrowser` wraps `New(f, force).Run()`, and `cmd/interact.go`
sets `runInteract = tui.RunBrowser`, so the closure is gone. A probe first
showed that the real body returns fast without a terminal, but it would block
in an interactive one, so the wrapper plus the existing `newProgram` fake is
what makes it safe to run. `runbrowser_test.go` drives the real body through
the fake program and asserts the empty selection and the error passthrough.

### test(core): Drive the changed-variable sort order

Files:
- edit `internal/core/tldr_test.go`

Check: make test

`sortVariableLists` orders the variable lists after map iteration. Its
comparison body only runs when the changed list holds two or more entries,
which no test feeds it yet.

- [x] Add a test that sorts two changed variables, two added names, and two
      removed names through `sortVariableLists`.

Result: `TestSortVariableListsOrdersEveryList` feeds two changed variables,
two added names, and two removed names, and asserts all three lists come out
ordered by name. The function reads 100 percent and stays stable at
`-count=25`.

### test(cmd): Cover the remaining command branches

Files:
- edit `cmd/check.go`
- edit `cmd/stat.go`
- edit `cmd/diff.go`
- edit `cmd/interact.go`
- create `cmd/branch_test.go`

Check: make test

The per-function check flags seven command functions below 100 percent:
`NewCheckCmd`, `sweepAllVersions`, `ensureCSS`, `NewDiffCmd`,
`NewExtractCmd`, `NewInteractCmd`, and `NewStatCmd`. Their uncovered
statements are the error and fallback branches that a healthy filesystem
cannot produce in the middle of a run.

- [x] Reuse the `getwdFn` seam from `cmd/origin.go` in the check, stat, and
      diff export blocks, so the working-directory fallback branches run in
      tests.
- [x] Add a `listVersions` seam in `cmd/check.go` so the searched-list
      failure in `sweepAllVersions` runs in a test.
- [x] Point the `runInteract` default at `tui.RunBrowser`.
- [x] Cover the config-resolution failure of the check, stat, diff, and
      interact commands with an empty `HOME`.
- [x] Cover the extract, read, and export error branches: a blocked CSS cache
      directory, an `app.css` path that is a directory, an output path held
      by a regular file, and a forced download served by a local ASAR server.
- [x] Cover the compat-sweep branches: the sweep call, the no-cached-versions
      error, and the sweep cache-init failure.
- [x] Cover the picker cache-init failure, the config-provided `stat_dir` and
      `tldr_dir` defaults, and the TLDR working-directory fallback.

Result: the check, stat, and diff export blocks go through `getwdFn`, and
`sweepAllVersions` reads the cache through the `listVersions` seam.
`branch_test.go` installs one fault per helper: an empty `HOME` for the four
config failures, a 404 server and a local ASAR server through
`core.AsarReleaseURL` for the download branches, an `app.css` directory for
the read errors, a metadata cache pointed at a regular file for the cache
failures, a blocked output path and a directory in place of an export name
for the export errors, and a listing failure for the sweep branches. The
`ensureCSS` early return turned out to need the relative cache path that the
default `core.CSSDir` produces inside the working directory, which is the
real production path. Every cmd function reads 100 percent, and the package
total reads 100.0 percent of statements.

### test(main): Cover main() and make the coverage gate exact

Files:
- edit `main.go`
- edit `main_run_test.go`
- edit `Makefile`

Check: make test

The merged profile leaves exactly three statements uncovered, and all three
sit in `main()`: the error branch that prints to stderr and calls
`os.Exit(1)`. The plan recorded `main()` as an intentional runtime boundary
because an unseamed `os.Exit` ends the test process. A seam changes that.
The project already routes every other hard boundary through a variable
(`getwdFn`, `runInteract`, `newProgram`, `AsarReleaseURL`), so `main()` can
follow the same pattern and the merged total can read a full 100 percent.

- [x] Add an `osExit` variable to `main.go` that defaults to `os.Exit`, and
      call it from `main()`.
- [x] Cover the success path by running `main()` with `--version`, and
      assert a normal return plus the version line on the captured stdout.
- [x] Cover the exit path by running `main()` with an unknown subcommand,
      and assert the recorded exit code of one plus the error on the
      captured stderr.
- [x] Drop the `main()` exception from the `cover` target: remove the
      `grep -v` filter and the 0.0 percent filter from the BELOW 100 check,
      tighten the total gate from 99.9 to 100, and let the total check fail
      make instead of passing through `|| true`.
- [x] Update the Makefile comment that documents `main()` as the boundary.

Rejected: a subprocess re-exec test, where a helper environment variable
makes the test binary exit for real and the parent asserts the code. It
keeps `main()` unchanged but adds a second binary invocation and a guard
variable for three statements. The seam is one line and matches the project
pattern.

Result: `main.go` holds an `osExit` variable that defaults to `os.Exit`, and
`main_run_test.go` runs `main()` through a `withMain` helper that swaps the
output streams and records the code the seam receives. `--version` runs to a
normal return, and an unknown subcommand records an exit code of one with
the error on stderr. The `cover` target now fails make below a 100.0 percent
total and flags every function below 100 percent with no exception, and the
old gate passed the total check through `|| true`, so it never failed make
at all. `make test` reports 100.0 percent over 3571 statements, with no
BELOW 100 lines, and `make lint` reports 0 issues.

### docs(glossary): Add the Technical Names glossary

Files:
- create `docs/glossary/index.md`
- create `docs/glossary/obsidian-terms.md`
- create `docs/glossary/css-terms.md`
- create `docs/glossary/tooling-terms.md`
- edit `docs/changelogs/0.12.0.md`

Check: make check-links

The documentation uses a small set of project terms, and one concept carries
two names: the plan says cold run, and the 0.12.0 changelog says cold
search. The adacovex project keeps a Technical Names glossary at
`docs/glossary/<dictionary>/<group>-terms.md`, where each entry fixes one
part of speech, one approved form, and the words that writers must not use
instead. This project borrows that structure and applies it to the Obsidian
and CSS domain.

- [x] Create the glossary index with the linking rule, the three categories,
      the required entry fields, the key rules, and the entry template.
- [x] Add the Obsidian and release terms: app.css, ASAR bundle, desktop
      version, mobile version, Early access, theme, and theme.css.
- [x] Add the CSS parsing terms: CSS custom property, selector, compound
      selector, selector list, combinator, declaration, rule, and media
      query.
- [x] Add the tooling and workflow terms: sweep, cold run, HEAD probe,
      marker file, origin, TLDR, cache age, compatibility check, and seam.
- [x] Align the 0.12.0 changelog with the approved cold run term.

Result: the glossary lives at `docs/glossary/` with the index and three
lexicon files in the adacovex style: one part of speech, one approved form,
a Do Not Use list, and paired correct and incorrect examples per entry. The
index states the Technical Name concept, the linking rule with a heading
anchor, the three categories, the required fields, and the entry template.
Twenty-four entries cover the Obsidian artefacts, the CSS structure, and the
tool workflow, and each definition matches the behaviour in the code, such
as the 14 day default for the cache age. The changelog now uses cold run,
which settles the only two-name concept. The files sit directly in
`docs/glossary/`, because the `.gitignore` pattern for the built binary
ignores every directory named `ocd` and would have hidden a nested folder.
`make check-links` reports all 48 links valid across 27 files.

### docs: Audit the historical changelogs and extend the glossary

Files:
- edit `docs/changelogs/0.1.0.md` through `docs/changelogs/0.11.1.md`
- edit `docs/changelogs/index.md`
- edit `README.md`
- edit `docs/glossary/index.md`, `obsidian-terms.md`, `css-terms.md`, and
  `tooling-terms.md`
- create `docs/glossary/tui-terms.md`

Check: make check-links

The historical changelogs predate the STE discipline, and they carry the
violations that strict mode names: the unapproved modal, the semicolon, the
word now, the agentless passive, and verbless bullets. The audit fixes the
phrasing and keeps every fact, date, and link. The same read collects the
terms that the changelogs and the README use but the glossary lacks, so the
one-name-one-item rule holds across the whole documentation.

Two rulings for this pass. The project writes British English in its
documentation, so the British spelling overrides rule 1.14 of the skill. The
verb run stays legal as a technical verb under rule 1.12, because the
standard names computer verbs as legal and operate would not name the action
of a command.

- [x] Fix the STE violations in 0.1.0 to 0.11.1: unapproved modals, now,
      semicolons, via, therefore, previously, summary, wipe, support,
      deduplicated, agentless passives, verbless bullets, and sentences over
      the word limit.
- [x] Fix the boilerplate in 0.4.0 to 0.11.1 and the index to read follows
      instead of adheres to.
- [x] Add the glossary entries that the read found missing: version feed,
      specificity, cache, label, strict mode, relaxed mode, TUI, version
      browser, diff viewer, version picker, help overlay, keybind, and hunk.
- [x] Add the terminal UI lexicon page and the fourth category to the index.
- [x] Align the README with the approved terms: version feed, Early access,
      version picker, cold run, and the colour spellings, and link the first
      mention of each distinctive term.
- [x] Leave the README phrasing findings, such as the idiom and the spaced
      dash, for a later pass, because the request scopes the README to
      terminology.

Result: all twelve historical changelogs and the changelog index read under
the strict rules, with every fact, date, link, and code literal kept. The
fixes cover the unapproved modals, the word now, the semicolons, the
agentless passives, the verbless bullets, and the unapproved words support,
summary, wipe, deduplicated, and previously. The boilerplate now reads
follows instead of adheres to. The glossary gains thirteen entries, so the
four lexicon pages hold 37 Technical Names, and each new definition matches
the code, such as the label that `extract --from-file` derives from the
file name. The README aligns its terms and spellings with the glossary and
links the first mention of specificity, hunk, cold run, and version feed.
`make check-links` reports all 55 links valid across 28 files.
