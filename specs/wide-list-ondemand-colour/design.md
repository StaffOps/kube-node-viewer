# Design: wide-list-ondemand-colour

> Implements [requirements](requirements.md).

## Current state

- Content below the header box is laid out at window − 2 (`contentMargin`,
  `pkg/model/layout.go:91-96`); the margin and the cursor `▌ ` are both two
  cells, so a row laid out at that width ends at the window's edge.
- Node rows: `newNodeTable` (`layout.go:805-870`) starts the bar at
  `nodeBarWidth` (36), drops columns with `FitColumns` (`view.go:563-571`,
  which stops at the first column that does not fit), then adds the spare
  width to the bar, at most `maxNodeBarWidth - nodeBarWidth` (24,
  `layout.go:867`). `tail` pads every cell of a row's first line
  (`layout.go:875-882`). The Overview list and each Clusters screen section
  (`clusters_layout.go:601-614`, at the section's width) use it.
- Group headings with bars, only when the node list is hidden
  (`layout.go:365-390`): `groupTable` computes `spare = width - (name, nodes,
  pods, resource) - 2 - priceW` and clamps the bar to 36..60
  (`layout.go:710-718`); the `- 2` (the gap before the price) is taken also
  when no heading has a price.
- Capacity cell: `cell` (`layout.go:975-990`, `FieldCapacity`) colours Spot,
  Reserved and Fargate; it is used by the node list and by the details popup
  (`nodedetails.go:106`). The header's cost uses `costValue` (`header.go:47`,
  `#87d7af` / `#005f5f`), as do the footer notices (`noticeStyle`,
  `layout.go:38`).
- Bars are cached by fill, width, percentage flag and cell in `u.bars`
  (`uimodel.go:189-209`), never cleared; with widths between 36 and 60 the
  cache stayed bounded.

Measured on the golden scenes at 168 cells: `groups-folded` heading bars are
60 (the cap applies; lines end at 152), so that file changes; `main` and
`clusters-unfolded` already reach 168 and do not change in width.

## Target state

- Node table: the bar is 36 plus all the spare width after the shown
  columns.
- Group table: the bar is `max(spare, 36)`, with the price gap subtracted
  only when the widest price text (price, reserved note, idle part) is not
  empty.
- `OnDemand` is drawn with a new `onDemandStyle`.
- The bar cache is emptied in the `tea.WindowSizeMsg` handler
  (`uimodel.go:555`) when the width differs from the last one; `render`'s own
  changes of `u.width` within a frame (margin, Clusters sections) do not
  empty it.

## Components touched

| Path | Change |
|------|--------|
| `pkg/model/layout.go` | drop `maxNodeBarWidth`; node and group bars take all free width; price gap only with a price; `onDemandStyle` |
| `pkg/model/uimodel.go` | empty `u.bars` on a width change |
| `pkg/model/*_test.go` | width and colour tests |
| `pkg/model/testdata/screens/` | regenerated where widths change |
| `.static/` | README images regenerated (`scripts/screenshots.sh`) |
| `README.md`, `CHANGELOG.md`, `specs/interactive-tui/requirements.md`, `specs/README.md` | docs |

## Decisions

### D1: The bars take all the free width, with no ceiling

**Choice**: remove `maxNodeBarWidth`; node and group bars grow into every
free cell, also the space a hidden column leaves.

**Justification, strongest first**:
1. It is what the owner asked for: the list ends at the window's edge on any
   window, like the header.
2. The bar is already the one elastic part of a row; nothing else moves.
3. One rule (all free width to the bar) instead of two (a ceiling, plus a
   case for space left by a hidden column).

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| Very long bars on very wide windows | the percentage stays at the bar's end, next to `PODS`; bars stay comparable within a list |
| Sections of the Clusters screen can have bars of different widths on one screen (each section has its own columns) | today they already differ on narrow windows; the percentage is printed; one width across sections is out of scope |
| A hidden column's space goes to the bar while the footer says a column is hidden | the footer still counts it; the list still ends at the edge |
| More cached bar strings | the cache is emptied when the window's width changes, so it holds only the bar widths of the current window (summary, node, pending and one per Clusters section) |

**When this would be wrong**: users find long bars harder to read than a
ragged right edge, or a benchmark shows rendering a wide window is
noticeably slower.

**Reversal action**: put the ceiling constant back in the two places (a
few lines), regenerate the golden screens and README images.

**Alternatives discarded**: a higher ceiling — still stops short on a wider
window, which is the complaint; spreading free width over column gaps — the
columns drift apart and rows get harder to follow.

### D2: OnDemand in the header's cost colour

**Choice**: a new `onDemandStyle` with `costValue`'s colours, declared with
the other capacity styles, used by the capacity cell (list and details
popup).

**Justification, strongest first**:
1. The owner chose it from five rendered candidates.
2. It is far from Spot's orange, the contrast the owner wants.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| The same colour as the header's cost and the footer notices | the owner chose it knowing about the header cost; notices are in the footer, far from the column |
| Close to the usage green (`--style`, default `#04B575`) and `Ready`'s green: `OnDemand` may read as "good" | it is a paler, bluer green; the owner saw it next to the other columns in the image |

**When this would be wrong**: the owner or users read `OnDemand` as a
status, or confuse it with a usage colour.

**Reversal action**: change the two colour values, or drop the case
(one line), and regenerate the README images.

**Alternatives discarded**: cyan, lavender, light grey, bold white — shown
to the owner, not picked.

## Invariants

- Requests, never usage: the bars' fill does not change, only their length.
- No line wider than the window (`fit` cuts any line that is).
- Columns are dropped before the bar goes under 36 cells.

## Failure modes

| Failure | Behavior | How the user notices |
|---------|----------|----------------------|
| An off-by-one in the spare width | a line one cell too wide is cut with `…` by `fit` | an ellipsis at the right edge; the width tests catch it |
| A terminal without colour | `OnDemand` plain, as before | none |

## Test plan

- `pkg/model` tests at 120, 200 and 320 cells: node rows' first lines are the
  window's width; bars wider than 60 at 320; a Clusters screen section; group
  headings with the list hidden, with and without pricing; each fails on the
  old code at 320. A hidden-column case with a label column wider than 26
  cells at a width where it just does not fit (fails on the old code, which
  gives the bar at most 24 of the freed cells). A window narrower than the
  fixed part: rows end with `…`.
- A colour test with the profile and background set by the test: dark and
  light values for `OnDemand`, `Unknown` uncoloured, the details popup's
  Instance line coloured.
- A test that sends `tea.WindowSizeMsg` with a new width and finds the bar
  cache emptied, and with the same width finds it kept.
- `BenchmarkRender` given sub-benchmarks at 200 and 320 cells (`newBenchUI`
  takes the width; test code only), run on the commit before T1 and after,
  recorded in tasks.
- Golden screens regenerated and the diff reviewed; README images
  regenerated.
- The binary through a pty on a throwaway kind cluster, wide and narrow.
