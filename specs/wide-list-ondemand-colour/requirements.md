# Requirements: wide-list-ondemand-colour

> Status: shipped (v0.18.0, 2026-12-08) · Owner: Carlos Gomes · Reviewed: 2026-12-03 (spec-refuter, two rounds; 4 HIGH, 5 MEDIUM, 5 LOW, then 2 MEDIUM, 4 LOW; all applied; diff review 2026-12-03: 1 HIGH, 3 MEDIUM, 4 LOW, applied, and it checked R1's corrected wording)

## Context

Two requests from the owner on 2026-12-03, from screenshots of the main
screen:

1. On a wide window the header box spans the whole width, but the node list
   stops well short of the right edge. Each node's usage bar grows into free
   width only up to 60 cells ([interactive-tui](../interactive-tui/requirements.md)
   R14, note of 2026-11-02, T10b), so on a window wider than the list needs
   the columns end in the middle of the screen. The owner wants the list to
   fit the window like the header does.
2. In the `CAPACITY` column `Spot`, `Reserved` and `Fargate` have a colour
   and `OnDemand` has none. The owner wants `OnDemand` coloured too, so it
   stands apart from `Spot`. From an image of five candidates (cyan, sea
   green, lavender, light grey, bold white) the owner picked sea green,
   knowing it is the colour of the cost in the header.

## Usage examples

A window 260 cells wide, before and after (bars shortened, `|` is the
window's right edge):

```text
before: ▌ node-a   cpu ██████░░░░  60%  23/58  m6g.xlarge  ...  us-east-1a  Ready                  |
after:  ▌ node-a   cpu ████████████████████░░░░░░░░░░░░  60%  23/58  m6g.xlarge  ...  us-east-1a  Ready |
```

The node list hidden with `n` and groups by zone: each zone's heading line
with the widest price ends at the edge; with `--disable-pricing` the widest
heading line, which then ends with its bar, ends at the edge.

> **Corrected 2026-12-03 (implementation).** R1 first said "the first line
> of every node row is exactly as wide as the window". A row's trailing
> blanks are trimmed (`tail`, `pkg/model/layout.go`), so only the line with
> the widest last cell reaches the edge (a node row, or the column titles);
> R1 now says the widest line.

## Requirements

**R1** WHEN the node list is shown THEN the system SHALL give every cell the
shown columns leave free to the nodes' usage bars, so on any window at least as wide as a row's
fixed part (indent, name, resource, the 36-cell minimum bar and pods) the
list's last shown column ends at the window's right edge: the widest of the
column title line and the first lines of the node rows is exactly as wide as
the window (a line's trailing blanks are not drawn, so a line with a shorter
last cell ends earlier). On a narrower
window the row is cut at the edge with `…`, as today. This
holds also when columns are hidden because the window is too narrow for
them: the space a hidden column leaves goes to the bars. All bars of one
list (the Overview list, or one section of the Clusters screen) have one
width.

- [ ] at windows of 120, 200 and 320 cells the widest first line of a node
  row is the window's width, and the bars are wider than 60 cells at 320
- [ ] with a hidden column wider than 26 cells (a long label value), at a
  width where it just does not fit, the widest first line of a node row is
  still the window's width and the footer still counts the hidden column
- [ ] on a window narrower than the fixed part, each node row ends with `…`
  at the window's edge
- [ ] the widest node row of a Clusters screen section is the window's width

**R2** WHEN the node list is hidden (`n`) and group headings carry usage
bars THEN the system SHALL give their bars the free width the same way, so
the widest heading line ends at the window's right edge: when some heading
has price text (a price, the reserved note or the idle part), the widest line
with that text; when none has (pricing disabled, or every price unknown),
the widest line, which ends with its bar.

- [ ] at 320 cells the widest group heading line is the window's width, with
  and without pricing

**R3** WHEN a node's capacity type is On-Demand THEN the system SHALL draw
`OnDemand` in sea green (`#87d7af` on a dark terminal, `#005f5f` on a light
one), the colour of the cost in the header, wherever the capacity cell is
drawn: the `CAPACITY` column and the Instance line of the details popup.
`/Auto` after it stays uncoloured.

- [ ] with a true-colour profile, `OnDemand` carries the dark value on a dark
  background and the light value on a light one; `Unknown` carries no colour;
  `Spot`, `Reserved` and `Fargate` keep theirs

## Counter-examples

- The system SHALL NOT draw a bar narrower than 36 cells; columns are dropped
  (lowest priority first, counted in the footer) before the bar shrinks
  (interactive-tui R14).
- The system SHALL NOT change the colours of `Spot`, `Reserved`, `Fargate`
  (orange, magenta, blue) or colour `Unknown`.
- The system SHALL NOT change the cluster summary bar above the list, the
  Recommendations screen or the CSV/JSON export (which has no colours).
- The system SHALL NOT give a bar to a group folded with `space` while the
  node list is shown: it stays a one-line heading.

## Out of scope

- Spreading free width over the gaps between columns instead of the bars.
- One bar width across the sections of the Clusters screen (each section
  keeps its own column widths, clusters-screen design).
- A colour for `Unknown`.
