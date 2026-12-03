/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Modified by the kube-node-viewer authors, 2026.

package model

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/paginator"
	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	v1 "k8s.io/api/core/v1"

	"github.com/staffops/kube-node-viewer/pkg/recommend"
	"github.com/staffops/kube-node-viewer/pkg/text"
)

var (
	helpStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#626262")).Render
	// white / black
	activeDot = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "235", Dark: "252"}).Render("•")
	// black / white
	inactiveDot = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "250", Dark: "238"}).Render("•")
)

// avgHoursPerMonth turns an hourly price into a monthly one; the same
// factor as the Recommendations screen (monthly-price-columns counter-example)
const avgHoursPerMonth = recommend.HoursPerMonth

// ClusterInfo names the cluster on screen, for the header (R16).
type ClusterInfo struct {
	Context string
	Server  string
	// Region is the pricing region; empty to take it from the nodes
	Region string
}

type UIModel struct {
	// cw follows the Overview connection until it loads
	// (fix-unable-to-connect)
	cw        connWatch
	progress  progress.Model
	cluster   *Cluster
	paginator paginator.Model
	width     int
	height    int
	page      int
	style     *Style
	view      ViewState
	info      ClusterInfo
	// onViewChange receives the view state after the user changes it, to save
	// it for the cluster. It must not block.
	onViewChange func(ViewState)
	// issues returns the last error logged by the Kubernetes client or
	// pricing, and when; the header shows it while it is recent
	issues func() (string, time.Time)
	// issueLog is where the full messages are
	issueLog string

	// panel is the open panel, if any; it gets the keys (R12)
	panel    panelKind
	filters  filtersPanel
	group    groupPanel
	sort     sortPanel
	columns  columnsPanel
	contexts contextsPanel
	switcher Switcher
	// views: the named views and their popup
	views      Views
	viewsPanel viewsPanel
	// notice is a short footer message, shown until noticeUntil
	notice      string
	noticeUntil time.Time
	// exportFallback is where exports go when the current directory is not
	// writable
	exportFallback string
	// the : command line
	commanding bool
	command    string
	// recommendations: the cloud's catalog and prices, the settings, the last
	// result and what it was computed for, the selected row
	advisor    Advisor
	recOpts    RecommendOptions
	recs       recommend.Result
	recFor     string
	recPending bool
	recCursor  int
	// snapSeq counts snapshots, to know when recommendations are stale
	snapSeq uint64
	// cursor: the selected row (a group heading or a node) by key, the path
	// when it is a group, a pending move, and the selected lines of the last
	// frame (content line numbers, -1 when none)
	cursorKey   string
	cursorPath  []string
	cursorDelta int
	// cursorFind makes the next layout show the page the cursor's row is
	// on, once (group-focus R3)
	cursorFind bool
	// focus narrows Overview to one group's nodes, one step per enter on a
	// heading; UI state only, never saved (group-focus D2)
	focus          []focusStep
	selFrom, selTo int
	// details popup: the node's name, the first row shown, the row count
	detailsNode string
	detailsTop  int
	detailsRows int
	// details popup tabs (node-pods): the active tab, and in the Pods tab
	// the cursor's row key and last position, the sort and the view (all
	// pods or DaemonSets); all reset when the popup opens
	detailsTab detailsTab
	podsCursor string
	podsIndex  int
	podsSort   podSort
	podsView   podsView
	// searching is true while the search text takes the keys
	searching bool
	// labelPolicy picks the node labels the panels offer (label-visibility)
	labelPolicy LabelPolicy
	// customResources is a resource list other than cpu, memory or both,
	// from --resources or saved state: the fourth step of r (R9)
	customResources []string

	// printer formats numbers with commas, built once as the view is redrawn often
	printer        *message.Printer
	bars           map[barKey]string
	DisablePricing bool

	// gen is the cluster generation on screen, kept here so handling a message
	// never takes the cluster lock
	gen uint64
	// stats is the last snapshot of the cluster. View renders from it and never
	// takes the cluster lock, so keys stay responsive while events are applied.
	stats Stats
	// frame is the last rendered view, reused until something changes
	frame string
	dirty bool
	// fl is the Clusters screen's state (clusters-screen)
	fl fleetState
	// contextListsOff: contexts.allow/deny are off for the run
	// (context-visibility R6)
	contextListsOff bool
	// podsBlind, while a Clusters section whose pods are not synced is laid
	// out, shows every figure made from pods as … (clusters-screen R15)
	podsBlind bool
}

// ChangedMsg tells the UI that cluster data or prices changed. Gen is the
// cluster generation the change belongs to; changes from a cluster the UI no
// longer shows are dropped.
type ChangedMsg struct {
	Gen uint64
}

// snapshotMsg carries a snapshot taken off the UI goroutine, and the
// connection's status read just before it when the session has one.
type snapshotMsg struct {
	gen   uint64
	stats Stats
	st    *ConnStatus
}

type barKey struct {
	// fill is the level in thousandths, finer than the bar's own cells
	fill           int
	width          int
	showPercentage bool
	cell           rune
}

// every fill at or above 100% draws the same full bar
const maxCachedBarFill = 2000

// progressBar renders the bar for a 0..1 fill level, cached because every cell of
// the gradient is a colour interpolated in Luv space and a frame draws dozens of
// bars. Rounding the level keeps the cache bounded and is finer than what the bar
// and its percentage can show. The cache needs no lock: only the view renders.
func (u *UIModel) progressBar(fill float64) string {
	if fill < 0 || math.IsNaN(fill) {
		fill = 0
	}
	rounded := int(math.Round(fill * 1000))
	if rounded > maxCachedBarFill {
		return u.progress.ViewAs(fill)
	}
	key := barKey{fill: rounded, width: u.progress.Width, showPercentage: u.progress.ShowPercentage, cell: u.progress.Full}
	if bar, ok := u.bars[key]; ok {
		return bar
	}
	bar := u.progress.ViewAs(float64(rounded) / 1000)
	u.bars[key] = bar
	return bar
}

// A node's (or group's) first bar is drawn with a block 7/8 high, which
// leaves a thin gap above it, setting it apart from the one before; its other
// resources use the full block and stay joined to it. The empty part is the
// same block in dark grey, so the gap runs along the whole bar.
const (
	barCell       = '▇'
	barJoinedCell = '█'
	barEmptyColor = "#3a3a3a"
)

// newProgress builds the usage bar, red to green.
func newProgress(style *Style, opts ...progress.Option) progress.Model {
	p := progress.New(append([]progress.Option{style.gradient, progress.WithFillCharacters(barCell, barCell)}, opts...)...)
	p.EmptyColor = barEmptyColor
	return p
}

// barRune is the cell for the bar on the given line of a stacked block: the
// first line keeps the gap above it, the next ones join it.
func barRune(line int) rune {
	if line == 0 {
		return barCell
	}
	return barJoinedCell
}

// NewUIModel starts with the default view state; SetView replaces it.
func NewUIModel(style *Style) *UIModel {
	pager := paginator.New()
	pager.Type = paginator.Dots
	pager.ActiveDot = activeDot
	pager.InactiveDot = inactiveDot
	cluster := NewCluster()
	return &UIModel{
		gen:       cluster.Generation(),
		progress:  newProgress(style),
		cluster:   cluster,
		paginator: pager,
		style:     style,
		view:      DefaultViewState(),
		printer:   message.NewPrinter(language.English),
		bars:      map[barKey]string{},
		dirty:     true,
	}
}

func (u *UIModel) Cluster() *Cluster {
	return u.cluster
}

// SetIssues gives the header the last logged error and its time, and the
// file holding them all.
func (u *UIModel) SetIssues(f func() (string, time.Time), logFile string) {
	u.issues, u.issueLog = f, logFile
}

// SetClusterInfo names the cluster in the header.
func (u *UIModel) SetClusterInfo(info ClusterInfo) {
	u.info = info
	u.dirty = true
}

// SetLabelPolicy sets which node labels the Filters, Group by, Sort and
// Columns panels offer; the zero policy offers them all.
func (u *UIModel) SetLabelPolicy(p LabelPolicy) {
	u.labelPolicy = p
}

// SetView replaces the view state, as loaded at start or for a new cluster.
func (u *UIModel) SetView(v ViewState) {
	if !knownScreen(v.Screen) {
		v.Screen = ScreenOverview
	}
	u.view = v
	if len(u.view.Resources) == 0 {
		u.view.Resources = []string{string(v1.ResourceCPU)}
	}
	u.SetResources(u.view.Resources)
	u.customResources = nil
	if !slices.ContainsFunc(u.resourceCycle(), func(r []string) bool { return slices.Equal(r, u.view.Resources) }) {
		u.customResources = slices.Clone(u.view.Resources)
	}
	if len(u.view.GroupBy) == 0 {
		u.view.ShowNodes = true
	}
	u.page = 0
	// a new cluster or a named view shows every group again (group-focus R6)
	u.focus = nil
	u.dirty = true
}

// ViewState is the view as it is now.
func (u *UIModel) ViewState() ViewState {
	return u.view
}

// OnViewChange sets the function told about view changes made from the TUI.
func (u *UIModel) OnViewChange(f func(ViewState)) {
	u.onViewChange = f
}

// setView applies a change the user made and reports it for saving.
func (u *UIModel) setView(v ViewState) {
	u.view = v
	u.dirty = true
	if len(u.view.GroupBy) == 0 {
		u.view.ShowNodes = true
	}
	u.page = 0
	if u.onViewChange != nil {
		u.onViewChange(u.view)
	}
}

// toggleNodes folds the list one level per press: first the nodes go, then
// the deepest group level, until only the top level is left; the next press
// shows everything again. Without a group-by there is nothing to fold to
// (R13).
func (u *UIModel) toggleNodes() {
	// a focus always lists its nodes (group-focus R7)
	if len(u.view.GroupBy) == 0 || u.focused() {
		return
	}
	v := u.view
	switch depth := v.VisibleDepth(); {
	case depth == 0:
		v.ShowNodes, v.GroupDepth = false, len(v.GroupBy)
	case depth > 1:
		v.GroupDepth = depth - 1
	default:
		v.ShowNodes, v.GroupDepth = true, 0
	}
	u.setView(v)
}

// toggleGroupAtCursor folds or unfolds the group under the cursor on its own
// (R17); on a node it does nothing. The page stays where it is.
// cursorOnNode tells whether the cursor is on a node row, after laying out
// any pending move (or the first frame, when none was drawn yet).
func (u *UIModel) cursorOnNode() bool {
	if u.cursorDelta != 0 || u.cursorKey == "" {
		u.dirty = true
		u.View()
	}
	return strings.HasPrefix(u.cursorKey, "n:")
}

func (u *UIModel) toggleGroupAtCursor() {
	if u.cursorDelta != 0 {
		// keys can arrive faster than frames: lay out once so the pending
		// move lands on its row before acting on it
		u.dirty = true
		u.View()
	}
	// the focused group and those above it are always drawn unfolded: a
	// fold there would be saved and not seen (group-focus R5)
	if u.cursorPath == nil || u.inFocus(u.cursorPath) {
		return
	}
	v := u.view
	v.Collapsed = append([]string(nil), v.Collapsed...)
	v.ToggleCollapsed(u.cursorPath)
	page := u.page
	u.setView(v)
	u.page = page
}

// canShowDetails tells whether a level is hidden below the barred one, which
// d can list as one-line rows.
func (u *UIModel) canShowDetails() bool {
	depth := u.view.VisibleDepth()
	return depth > 0 && depth < len(u.view.GroupBy)
}

func (u *UIModel) toggleDetails() {
	if !u.canShowDetails() || u.focused() {
		return
	}
	v := u.view
	v.Details = !v.Details
	u.setView(v)
}

func (u *UIModel) Init() tea.Cmd {
	// a saved Clusters screen connects its members (clusters-screen D3)
	u.fleetSync()
	return tea.Batch(tickCmd(), u.snapshotCmd())
}

// Refresh takes a snapshot of the cluster now, on the calling goroutine.
func (u *UIModel) Refresh() {
	u.stats = u.cluster.Stats()
	u.dirty = true
}

// snapshotCmd takes the snapshot off the UI goroutine, which may wait for the
// cluster lock while events are applied.
func (u *UIModel) snapshotCmd() tea.Cmd {
	cluster, gen, status := u.cluster, u.gen, u.fl.overview
	return func() tea.Msg {
		var st *ConnStatus
		if status != nil {
			s := status()
			st = &s
		}
		return snapshotMsg{gen: gen, stats: cluster.Stats(), st: st}
	}
}

func (u *UIModel) View() string {
	if !u.dirty {
		return u.frame
	}
	u.frame = u.render()
	u.dirty = false
	return u.frame
}

// colorizeUsage styles by how full a resource is, fuller being better for
// cost: above 80% green, 60-80% yellow, below 60% red.
func (u *UIModel) colorizeUsage(pctUsed float64, label string) string {
	if pctUsed > 80 {
		return u.style.green(label)
	} else if pctUsed >= 60 {
		return u.style.yellow(label)
	}
	return u.style.red(label)
}

// usageBar is a bar of the given total width followed by its percentage,
// coloured like colorizeUsage.
func (u *UIModel) usageBar(fill float64, width int, cell rune) string {
	defer func(w int, pct bool) { u.progress.Width, u.progress.ShowPercentage = w, pct }(u.progress.Width, u.progress.ShowPercentage)
	defer u.setBarCell(u.progress.Full)
	u.progress.Width, u.progress.ShowPercentage = max(width-5, 1), false
	u.setBarCell(cell)
	pct := fill * 100
	if math.IsNaN(pct) || pct < 0 {
		pct = 0
	}
	return u.progressBar(fill) + " " + u.colorizeUsage(pct, fmt.Sprintf("%3.0f%%", pct))
}

// clusterSummary is the cluster-wide usage and cost, one line per resource.
// It covers every watched node, whatever the filters; node and pod counts are
// in the header.
// The usage and cost are those of the nodes on screen: with filters or a
// search they cover only the nodes kept, marked so they don't read as the
// cluster's total.
func (u *UIModel) clusterSummary(stats Stats, nodes []*Node) string {
	shown := stats
	if len(nodes) != stats.NumNodes {
		g := newGroupStats("")
		for _, n := range nodes {
			g.add(n)
		}
		shown = Stats{
			NumNodes:             g.NumNodes,
			AllocatableResources: g.AllocatableResources,
			UsedResources:        g.UsedResources,
			TotalPrice:           g.TotalPrice,
			PricedNodes:          g.PricedNodes,
			UnpricedReserved:     g.ReservedNodes,
		}
	}
	var b strings.Builder
	ctw := text.NewColorTabWriter(&b, 0, 8, 1)
	u.writeClusterSummary(u.cluster.resources, shown, ctw, len(nodes) != stats.NumNodes, stats.NumNodes)
	ctw.Flush()
	return b.String()
}

// setBarCell sets the cell the bar is drawn with, filled and empty part.
func (u *UIModel) setBarCell(cell rune) {
	u.progress.Full, u.progress.Empty = cell, cell
}

func (u *UIModel) writeClusterSummary(resources []v1.ResourceName, stats Stats, w io.Writer, filtered bool, total int) {
	firstLine := true
	defer u.setBarCell(u.progress.Full)

	// each cluster-wide resource reads on its own, so every bar keeps its gap
	u.setBarCell(barCell)
	for _, res := range resources {
		allocatable := stats.AllocatableResources[res]
		used := stats.UsedResources[res]
		pctUsed := 0.0
		if allocatable.AsApproximateFloat64() != 0 {
			pctUsed = 100 * (used.AsApproximateFloat64() / allocatable.AsApproximateFloat64())
		}
		pctUsedStr := u.colorizeUsage(pctUsed, fmt.Sprintf("%0.1f%%", pctUsed))

		u.progress.ShowPercentage = false
		monthlyPrice := stats.TotalPrice * avgHoursPerMonth
		clusterPrice := u.printer.Sprintf("$%0.3f/hour | $%0.3f/month", stats.TotalPrice, monthlyPrice)
		if stats.PricedNodes < stats.NumNodes-stats.UnpricedReserved {
			// an unknown price somewhere, so this is a lower bound
			clusterPrice = ">= " + clusterPrice
		}
		if stats.UnpricedReserved > 0 {
			clusterPrice += u.printer.Sprintf(" (+%d reserved, not priced)", stats.UnpricedReserved)
		}
		if stats.NumNodes > 0 && stats.PricedNodes == 0 && stats.UnpricedReserved == 0 {
			clusterPrice = helpStyle("prices unknown")
		}
		if u.DisablePricing {
			clusterPrice = ""
		}
		if filtered {
			clusterPrice += helpStyle(u.printer.Sprintf("  (filtered: %d of %d nodes)", stats.NumNodes, total))
		}
		if firstLine {
			u.printer.Fprintf(w, "%s/%s\t%s\t%s\t%s\t%s\n",
				formatQuantity(res, used), formatQuantity(res, allocatable), pctUsedStr, res, u.progressBar(pctUsed/100.0), clusterPrice)
		} else {
			u.printer.Fprintf(w, "%s/%s\t%s\t%s\t%s\t\n",
				formatQuantity(res, used), formatQuantity(res, allocatable), pctUsedStr, res, u.progressBar(pctUsed/100.0))
		}
		firstLine = false
	}
}

type tickMsg time.Time

// tickInterval only keeps node ages and NotReady durations moving; cluster
// changes arrive as ChangedMsg.
const tickInterval = time.Second

// tickEvery is tickInterval; tests that run the tick's commands shorten it.
var tickEvery = tickInterval

func tickCmd() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (u *UIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := u.update(msg)
	return m, tea.Batch(cmd, u.maybeAnalyze())
}

func (u *UIModel) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// anything reaching Update may change what is on screen
	u.dirty = true
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if msg.Width != u.width {
			// bars grow with the window (wide-list-ondemand-colour D1): keep
			// only the current width's
			clear(u.bars)
		}
		u.width, u.height = msg.Width, msg.Height
		// the terminal has already reflowed the old frame for the new size;
		// redraw from a clean screen or its leftovers stay below the new one
		return u, tea.ClearScreen
	case ChangedMsg:
		if msg.Gen != u.gen {
			return u, nil
		}
		return u, u.snapshotCmd()
	case snapshotMsg:
		if msg.gen == u.gen {
			u.stats = msg.stats
			u.snapSeq++
			if msg.st != nil {
				u.fl.ovStatus = *msg.st
				u.connSeen(*msg.st)
			}
		}
		return u, nil
	case recsMsg:
		u.recsDone(msg)
		return u, nil
	case tea.KeyMsg:
		return u, u.handleKey(msg)
	case contextsMsg:
		u.contextsLoaded(msg)
		return u, nil
	case NoticeMsg:
		u.notify(msg.Text)
		return u, nil
	case exportDoneMsg:
		u.exported(msg)
		return u, nil
	case switchedMsg:
		return u, u.switched(msg)
	case MemberReadyMsg:
		return u, u.memberReady(msg)
	case MembersChangedMsg:
		return u, u.membersChanged(msg)
	case memberSnapshotMsg:
		u.memberSnapshotDone(msg)
		return u, nil
	case membersSnapshotMsg:
		for _, m := range msg {
			u.memberSnapshotDone(m)
		}
		return u, nil
	case MemberLeftMsg:
		u.memberLeft(msg)
		return u, nil
	case tickMsg:
		watch := u.watchConn()
		if u.onClusters() {
			return u, tea.Batch(tickCmd(), u.fleetTick(), watch)
		}
		return u, tea.Batch(tickCmd(), watch)
	}
	return u, nil
}

// handleKey routes a key to the open panel, or acts on it in the main view
// (R12). ctrl+c quits from anywhere.
func (u *UIModel) handleKey(msg tea.KeyMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case "ctrl+c":
		return tea.Quit
	case "ctrl+e":
		// not text in any panel, so it works everywhere like ctrl+c
		u.toggleHeader()
		return nil
	}
	if u.searching {
		u.searchKey(key)
		return nil
	}
	if u.commanding {
		u.commandKey(key)
		return nil
	}
	if u.panel != panelNone {
		return u.panelKey(key)
	}
	if u.onClusters() {
		if cmd, handled := u.clustersKey(key); handled {
			return cmd
		}
	}
	if u.onRecommendations() {
		switch key {
		case "up", "k", "down", "j", "enter":
			u.recsKey(key)
			return nil
		case "g", "s", "I", "o", "n", "d", "r", " ", "home", "left", "right", "h", "l", "pgup", "pgdown":
			// Overview-only keys do nothing here
			return nil
		}
	}
	switch key {
	case ":":
		u.commanding, u.command = true, ""
	case "tab":
		u.toggleScreen()
	case "q":
		return tea.Quit
	case "?":
		u.panel = panelHelp
	case "f":
		u.openFilters()
	case "g":
		u.openGroupBy()
	case "s":
		u.openSort()
	case "I":
		u.flipSort()
	case "o":
		u.openColumns()
	case "/":
		u.searching = true
	case "r":
		u.cycleResources()
	case "c":
		return u.openContexts()
	case "v":
		u.openViews()
	case "e":
		return u.export()
	case "esc":
		// esc in the main view clears a kept search first, then on
		// Overview leaves one step of the focus (group-focus R3, R8)
		switch {
		case u.view.Search != "":
			u.view.Search = ""
		case !u.onRecommendations():
			u.leaveFocus()
		}
	case "n":
		u.toggleNodes()
	case "d":
		u.toggleDetails()
	case "up", "k":
		u.cursorDelta--
	case "down", "j":
		u.cursorDelta++
	case "enter":
		// on a node: its details; on a group heading: only that group's
		// nodes (group-focus R1, R4)
		if u.cursorOnNode() {
			u.openNodeDetails()
			return nil
		}
		if u.cursorPath != nil {
			u.enterFocus(u.cursorPath)
		}
	case " ":
		u.toggleGroupAtCursor()
	case "right", "l", "pgdown":
		u.page++
	case "left", "h", "pgup":
		if u.page > 0 {
			u.page--
		}
	case "home":
		u.page = 0
	}
	return nil
}

func (u *UIModel) SetResources(resources []string) {
	u.cluster.resources = nil
	for _, r := range resources {
		u.cluster.resources = append(u.cluster.resources, v1.ResourceName(r))
	}
}
