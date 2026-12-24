# PLAN

This project is a Go CLI that diffs Obsidian `app.css` across versions. It uses
one plan file, a Makefile runner, and checks each version with `make test`,
`make lint`, and `make cover`. Coverage stands at about 92.2 percent after
v0.11.0. The audit found two performance bottlenecks: selector comparison in
`check` allocates maps per pair, and TLDR analysis runs eight regexes per
line. `check` already parses `app.css` once; no further change is planned
there.

## v0.12.0

### refactor(tui): Extract testable key handlers

Files:
- edit `internal/tui/model.go`
- edit `internal/tui/diffmodel.go`
- create `internal/tui/keys_test.go`

Check: make test

- [ ] Extract each `tea.KeyMsg` switch branch in `handleTableKey`,
      `handleSearchKey`, and `handleConfirmKey` into a pure function that
      takes the model and a key string.
- [ ] Extract each branch of `handleNormalKey` and the render functions in
      `diffmodel.go` the same way.
- [ ] Cover every branch of the extracted functions with unit tests that pass
      synthetic key strings. Cover help toggle, search backspace, enter, tab,
      char, confirm y, n, q, next hunk, prev hunk, scroll, yank line, yank
      hunk, yank all, open in editor, and each render branch.
- [ ] Keep the `Update` methods as thin shells that call the extracted
      functions.

### refactor(config): Make the global path testable

Files:
- edit `internal/config/config.go`
- edit `internal/config/config_test.go`

Check: make test

- [ ] Split the path resolution from the file stat, or make
      `globalConfigPath` injectable, so the stat-error branch in `ResolveIn`
      can run in a test.
- [ ] Add a test that triggers the non-NotExist stat error.

### test(core): Cover the error branches

Files:
- create `internal/core/coverage_extra_test.go`

Check: make test

- [ ] Add an `httptest` server that returns a status other than 200 and 404,
      and cover the `extractCSS` status branch.
- [ ] Cover the `ReleaseExists` default-status error with the same server.
- [ ] Cover the non-fresh, non-force path of `ensureVersion` with an aged
      cache entry.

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

### docs: Record the coverage exception

Files:
- edit `v0.12.0-plan.md`
- edit `Makefile`

Check: make cover

- [ ] Document `main()` as an intentional runtime boundary. `main()` calls
      `os.Exit` and cannot run in a test process.
- [ ] Make the `cover` target report per-function coverage so a check can
      assert 100 percent for every other function.
