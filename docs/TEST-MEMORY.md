# Test suite memory findings

This document records the investigation into the memory growth of the full
test suite. The investigation ran on 25 December 2026 against the tree at
commit `5278d88`. The code fix is planned in `PLAN.md` and is not applied
yet.

## Summary

One test spins in an endless loop. `TestDiffUnifiedFileHeaderAndOverrunMatch`
in `internal/tui/keys_test.go` calls `highlightOnCSS` with a plain text that
runs past the styled content. The outer match loop of `highlightOnCSS` then
finds the same match again on every pass and appends escape bytes to its
output without end. The test binary grew to 11.3 GB and the kernel ended it.

Every other test binary stays below 35 MB peak. The merged coverage run shows
the same picture once the spin test is left out. The earlier idea that merged
runs are heavy on their own is not correct.

## How to reproduce

1. Put the sampler below in a file and make it executable. It reads the peak
   resident set size (RSS), the largest amount of physical memory the process
   held at one time.
2. Run the one suspect test with a short timeout. The timeout stops the loop
   and prints its stack:

   ```sh
   GOMEMLIMIT=1GiB go test -exec /tmp/rsswrap.sh ./internal/tui/ \
       -run '^TestDiffUnifiedFileHeaderAndOverrunMatch$' -count=1 -timeout 2s
   ```

3. Read the stack in the panic output. It names `highlightOnCSS` at
   `internal/tui/diffmodel.go:422`, the outer `strings.Index` call.

Sampler:

```sh
#!/usr/bin/env bash
"$@" &
pid=$!
peak=0
while kill -0 "$pid" 2>/dev/null; do
  v=$(awk '/^VmHWM:/{print $2}' "/proc/$pid/status" 2>/dev/null)
  if [ -n "$v" ] && [ "$v" -gt "$peak" ]; then peak=$v; fi
  sleep 0.05
done
wait "$pid"
echo "PEAK_RSS_KB=$peak" >&2
```

## Measurements

| Run | Peak RSS |
| --- | --- |
| Suspect test alone, stopped at 2 s | 1282980 kB, about 640 MB per second |
| Full tui package | kernel ended `tui.test` at 11347480 kB anon RSS |
| tui package with the suspect test skipped | 32368 kB |
| `go test -coverpkg=./... ./...` with the test skipped | every binary below 34924 kB |
| models, cache, config, cmd, sources, core packages | 4072 to 29712 kB each |

The kernel log named the process: `Out of memory: Killed process 7580
(tui.test) ... anon-rss:11347480kB`. The package run reached that size within
about ten seconds of starting.

## Why GOMEMLIMIT did not hold

`GOMEMLIMIT` is a soft limit on the memory that the Go runtime manages. The
runtime collects waste harder as the heap nears the limit, but data that a
live pointer holds must stay. The spinning loop keeps its `strings.Builder`
alive, so the live set grew past every cap and the process died. A short
`go test -timeout` is the guard that works here, because the timeout panic
prints the stack of the loop.

## The cause

`highlightOnCSS` at `internal/tui/diffmodel.go:403` walks two index counters
over two texts. The styled text `content` holds ANSI escape codes, which are
the byte sequences that carry colours. The plain text `plain` is the same
text without them. The counter `ci` walks `content`, and `pi` walks `plain`.

The outer loop finds the next match of the query in `plain`, then two inner
loops move the counters:

1. The advance loop moves `ci` up to the match and moves `pi` once per plain
   byte. Its guard stops when `ci` reaches the end of `content`.
2. The copy loop writes the matched bytes and moves `pi` with them. Its guard
   stops the same way.

The reproducer is `highlightOnCSS("\x1b[31mab", "abcd", "cd", style)`. The
plain text is longer than the text under the escapes. The advance loop gives
out content after two plain bytes, so `pi` stops short of the match at
`target = 2`. The copy loop then cannot move `pi` either. The outer loop
looks again from the same `pi`, finds the same match, and writes the
background escape pair again. Nothing moves, nothing ends, and the output
grows by two escape sequences per pass at a measured 640 MB per second.

The comment on the test says it means to exercise the overrun break path.
That path exists in the copy loop and ends on its own for the shorter
overrun case above it. The advance loop case is the one that spins.

## Side observations

These defects showed up during the investigation. None of them relates to
memory.

1. `TestGapBranchScrollToHunk` fails on its own:
   `YOffset = 2, want 0` at `gap_coverage_test.go:149` and `:167`.
2. `TestGapDiffModelViewBranches` fails on its own: it expects a search bar
   in the view at `gap_coverage_test.go:256`.
3. `TestAnalyzeTrickyInputs/multi-line_declaration` in `internal/core`
   failed once with `CSSVariablesAdded = [--y --x], want [--x --y]` and
   passed on the next run. The assertion reads a map in range order, and
   range order changes between runs.
4. `internal/sources` needs about 25 seconds in every suite run, while the
   other packages need under one second.

## The chosen fix

Plan section: `PLAN.md`, `fix(tui): Stop the highlightOnCSS match loop on
exhausted content`.

The fix adds one guard to the outer loop: when a match is found but `ci` has
already reached the end of `content`, no bytes remain to realise the match,
so the loop stops. Each pass consumes at least one byte of `content`, so the
counter must reach the end and the loop must end. The overrun tests keep
their meaning: both return non-empty output and both return at once.

Rejected alternatives:

1. Cap the passes at the plain text length. The cap hides the broken
   invariant and still writes a wrong result for zero-progress passes.
2. Change the test input at `keys_test.go:1450`. The production code must end
   for any input pair, and the test comment shows the overrun path is the
   intended coverage target.
