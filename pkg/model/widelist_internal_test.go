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

package model

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// demoRow matches the first line of a node row of the made-up cluster.
var demoRow = regexp.MustCompile(`ip-192-0-2-\d+\.ec2\.internal +cpu`)

// widest is the largest of widths, 0 for none.
func widest(widths []int) int {
	w := 0
	for _, x := range widths {
		w = max(w, x)
	}
	return w
}

// rowWidths are the screen widths of the lines of out that match row. A
// row's trailing blanks are trimmed, so the list's right edge is the widest
// row.
func rowWidths(out string, row *regexp.Regexp) []int {
	var widths []int
	for _, line := range strings.Split(out, "\n") {
		if row.MatchString(ansiCode.ReplaceAllString(line, "")) {
			widths = append(widths, lipgloss.Width(line))
		}
	}
	return widths
}

// wide-list-ondemand-colour R1: the node rows end at the window's edge
// however wide the window, the bars taking the free width.
func TestNodeRowsFillTheWindow(t *testing.T) {
	for _, width := range []int{120, 200, 320} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			u := demoUI(t)
			u.Update(tea.WindowSizeMsg{Width: width, Height: 60})
			widths := rowWidths(u.View(), demoRow)
			if len(widths) == 0 {
				t.Fatal("no node rows on screen")
			}
			if w := widest(widths); w != width {
				t.Errorf("widest node row %d cells wide, want %d", w, width)
			}
			if table := u.newNodeTable(u.view.Select(u.stats.Nodes), 0); width == 320 && table.barW <= 60 {
				t.Errorf("bar %d cells at 320, want more than 60", table.barW)
			}
		})
	}
}

// longLabelUI is a cluster whose nodes carry a label value 40 cells long,
// shown as the last column.
func longLabelUI(t *testing.T) *UIModel {
	u := newTestUI(t)
	created := metav1.Now()
	for i := 0; i < 3; i++ {
		u.cluster.AddNode(NewNode(&v1.Node{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("node-%02d", i), CreationTimestamp: created,
				Labels: map[string]string{"example.com/owner": strings.Repeat("x", 40)},
			},
			Spec: v1.NodeSpec{ProviderID: fmt.Sprintf("aws:///us-east-1a/i-%d", i)},
			Status: v1.NodeStatus{Allocatable: v1.ResourceList{
				v1.ResourceCPU: resource.MustParse("2"), v1.ResourcePods: resource.MustParse("10"),
			}},
		})).Show()
	}
	u.Refresh()
	v := u.view
	v.Columns = append(append([]Field(nil), DefaultColumns...), LabelField("example.com/owner"))
	u.SetView(v)
	return u
}

// wide-list-ondemand-colour R1: the space a hidden column leaves goes to the
// bars, and the footer still counts the column.
func TestHiddenColumnSpaceGoesToTheBar(t *testing.T) {
	u := longLabelUI(t)
	row := regexp.MustCompile(`node-0\d +cpu`)
	// the narrowest window that still shows the label column
	full := 0
	for w := 120; w < 400; w++ {
		u.Update(tea.WindowSizeMsg{Width: w, Height: 40})
		if !strings.Contains(u.View(), "columns hidden") && !strings.Contains(u.View(), "column hidden") {
			full = w
			break
		}
	}
	if full == 0 {
		t.Fatal("the label column never fits")
	}
	u.Update(tea.WindowSizeMsg{Width: full - 1, Height: 40})
	out := u.View()
	if !strings.Contains(out, "1 column hidden") {
		t.Fatalf("one cell narrower does not hide the label column:\n%s", out)
	}
	if w := widest(rowWidths(out, row)); w != full-1 {
		t.Errorf("widest node row %d cells wide with a column hidden, want %d", w, full-1)
	}
}

// wide-list-ondemand-colour R1: on a window narrower than a row's fixed part
// the row is cut at the edge with an ellipsis.
func TestNarrowWindowCutsRows(t *testing.T) {
	u := demoUI(t)
	u.Update(tea.WindowSizeMsg{Width: 60, Height: 60})
	out := u.View()
	widths := rowWidths(out, regexp.MustCompile(`ip-192-0-2-\d+\.ec2\.internal +cpu`))
	if len(widths) == 0 {
		t.Fatalf("no node rows:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		plain := ansiCode.ReplaceAllString(line, "")
		if demoRow.MatchString(plain) && (!strings.HasSuffix(plain, "…") || lipgloss.Width(line) != 60) {
			t.Errorf("row not cut at 60 with …: %q", plain)
		}
	}
}

// wide-list-ondemand-colour R1: a Clusters screen section's node rows end at
// the window's edge too.
func TestClustersSectionRowsFillTheWindow(t *testing.T) {
	u := clustersUI(t)
	u.Update(tea.WindowSizeMsg{Width: 320, Height: 60})
	u.View()
	u.cursorKey = "c:demo-prod"
	press(u, " ")
	widths := rowWidths(u.View(), demoRow)
	if len(widths) == 0 {
		t.Fatal("no node rows in the unfolded section")
	}
	if w := widest(widths); w != 320 {
		t.Errorf("widest section node row %d cells wide, want 320", w)
	}
}

// wide-list-ondemand-colour R2: with the node list hidden, the widest group
// heading ends at the window's edge, with and without prices.
func TestGroupBarsFillTheWindow(t *testing.T) {
	heading := regexp.MustCompile(`\d+ nodes? +\d+ pods? +cpu`)
	for _, pricing := range []bool{true, false} {
		t.Run(fmt.Sprintf("pricing=%v", pricing), func(t *testing.T) {
			u := demoUI(t)
			u.DisablePricing = !pricing
			v := u.view
			v.SetGroupBy(FieldZone)
			u.SetView(v)
			press(u, "n")
			u.Update(tea.WindowSizeMsg{Width: 320, Height: 60})
			widths := rowWidths(u.View(), heading)
			if len(widths) == 0 {
				t.Fatal("no group headings with bars")
			}
			if w := widest(widths); w != 320 {
				t.Errorf("widest group heading %d cells, want 320", w)
			}
		})
	}
}

// wide-list-ondemand-colour R1: the bar cache is emptied when the window's
// width changes, and kept when it does not.
func TestBarCacheFollowsTheWidth(t *testing.T) {
	u := demoUI(t)
	u.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	u.View()
	n := len(u.bars)
	if n == 0 {
		t.Fatal("no bars cached")
	}
	u.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	if len(u.bars) != n {
		t.Errorf("same width: %d cached bars, want %d", len(u.bars), n)
	}
	u.Update(tea.WindowSizeMsg{Width: 300, Height: 50})
	if len(u.bars) != 0 {
		t.Errorf("new width: %d cached bars, want 0", len(u.bars))
	}
}

// wide-list-ondemand-colour R3: OnDemand is sea green, dark and light, in the
// column and in the details popup; Unknown has no colour; the other types
// keep theirs.
func TestOnDemandColour(t *testing.T) {
	dark := lipgloss.HasDarkBackground()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(termenv.Ascii)
		lipgloss.SetHasDarkBackground(dark)
	})
	node := func(labels map[string]string) *Node {
		return NewNode(&v1.Node{ObjectMeta: metav1.ObjectMeta{Name: "node-a", Labels: labels}})
	}
	onDemand := node(map[string]string{"karpenter.sh/capacity-type": "on-demand"})
	spot := node(map[string]string{"karpenter.sh/capacity-type": "spot"})
	if c := onDemand.CapacityType(); c != CapacityOnDemand {
		t.Fatalf("fixture: capacity %s", c)
	}
	u := newTestUI(t)
	now := time.Now()
	for _, tc := range []struct {
		dark bool
		want string
	}{
		{true, "\x1b[38;2;135;215;175m"}, // #87d7af
		{false, "\x1b[38;2;0;95;95m"},    // #005f5f
	} {
		lipgloss.SetHasDarkBackground(tc.dark)
		if got := u.cell(onDemand, FieldCapacity, now); !strings.Contains(got, tc.want+"OnDemand") {
			t.Errorf("dark=%v: OnDemand cell %q, want colour %q", tc.dark, got, tc.want)
		}
		if got := strings.Join(u.nodeDetailsRows(onDemand, now), "\n"); !strings.Contains(got, tc.want+"OnDemand") {
			t.Errorf("dark=%v: details popup without the OnDemand colour", tc.dark)
		}
	}
	lipgloss.SetHasDarkBackground(true)
	if got := u.cell(spot, FieldCapacity, now); !strings.Contains(got, "\x1b[38;2;255;175;95mSpot") {
		t.Errorf("Spot cell %q lost its orange", got)
	}
	unknown := node(nil)
	if c := unknown.CapacityType(); c != CapacityUnknown {
		t.Fatalf("fixture: capacity %s", c)
	}
	if got := u.cell(unknown, FieldCapacity, now); strings.Contains(got, "\x1b[") {
		t.Errorf("Unknown cell %q is coloured", got)
	}
}
