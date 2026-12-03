# Tasks: wide-list-ondemand-colour

> Implements [design](design.md). Status: `[ ]` todo · `[-]` in progress · `[x]` done

The tests cite `// wide-list-ondemand-colour R<n>` only once the spec is
active (spec-trace refuses citations of a draft).

- [x] T1. `pkg/model/layout.go`: drop `maxNodeBarWidth`; node and group bars take all free width; the group price gap only with price text; `pkg/model/uimodel.go`: empty the bar cache when `tea.WindowSizeMsg` brings a new width; tests
  - _Covers: R1, R2 · Depends on: — · Verified by: the width tests of the test plan and the cache test; each width test fails on the old code at 320 cells_
- [x] T2. `onDemandStyle` for `OnDemand` in the capacity cell; test
  - _Covers: R3 · Depends on: — · Verified by: the colour test (dark, light, `Unknown`, details popup); fails on the old code_
- [x] T3. `pkg/model/bench_test.go`: `newBenchUI` takes the width; render sub-benchmarks at 200 and 320 cells, run on the commit before T1 and after, recorded here
  - _Covers: R1 · Depends on: T1 · Verified by: the numbers in a dated note_

  > **Measured 2026-12-03.** `go test -run x -bench 'Render/width=.*/pods=15000$'
  > -benchtime=200x -count=6 ./pkg/model/`, mean ns/op, on the commit before
  > T1 (layout.go and uimodel.go from HEAD) and after: 200 cells 3.41 → 3.54
  > ms (noise), 320 cells 3.17 → 4.07 ms per snapshot and frame (the bars are
  > 215 cells instead of 60). The cause is unmeasured: the benchmark redraws
  > the same fills, so the bar cache is warm and gradient interpolation is
  > not it; building and measuring longer lines is the likely cost.
  > Acceptable for a frame redrawn on change.
- [x] T4. Golden screens (`-update`, diff reviewed); README images (`scripts/screenshots.sh`); README colour table (`OnDemand` row) ; dated notes in interactive-tui requirements (R14 bar ceiling, capacity colours); CHANGELOG `[Unreleased]` `### Changed` (the colour and the bar are behaviour changes: a minor release)
  - _Covers: R1–R3 · Depends on: T1, T2 · Verified by: review_
- [x] T5. Verify: `scripts/verify.sh`, `make lint`; the binary through a pty on a throwaway kind cluster (own kubeconfig) at 300 and 100 cells: node rows end at the right edge, the narrow window hides columns and counts them; the note names no cluster
  - _Covers: R1–R3 · Depends on: T1–T4 · Verified by: command output and the run, recorded here as a dated note_

  > **Verified 2026-12-03.** `scripts/verify.sh` and `make lint` green. The
  > seven new tests pass; with layout.go and uimodel.go from the commit before
  > T1 all fail but `TestNarrowWindowCutsRows` (a regression guard, true
  > before too) and the 120-cell case (the old 60-cell ceiling already
  > reached the edge there). Golden screens: only `groups-folded` changed
  > (heading bars 60 → 76 cells). README images regenerated. The binary
  > through a pty on a throwaway kind cluster (own kubeconfig, deleted after),
  > `-disable-pricing`: at 300 cells the bar is 215 cells and the column title
  > line ends at cell 300 (the one node row ends one cell short: `Ready` is
  > shorter than the `STATUS` title, which led to R1's correction); at 100
  > cells no line is wider than the window and the footer counts the hidden
  > columns. Colours checked on the README image, not in the pty run.
  >
  > After the diff review, on 2026-12-03: the width tests also fail when a
  > matched line is cut with `…` (an overshoot `fit` would hide); new
  > `TestGroupBarsKeepTheirMinimum` (36 cells at 80); `TestOnDemandColour`
  > checks Spot, Reserved and Fargate dark and light and `/Auto` after the
  > colour reset, and restores the saved colour profile. Of the review's
  > surviving mutants, group minimum 1, node spare +3, group gap removed +3,
  > Reserved's light colour and a coloured `/Auto` are now killed.
