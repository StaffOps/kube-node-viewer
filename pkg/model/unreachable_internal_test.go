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
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// connStub is a connection's status that a test changes.
type connStub struct{ st ConnStatus }

// connHarness is a model on a connection whose status the test drives, with
// the grace clock pinned.
type connHarness struct {
	t    *testing.T
	u    *UIModel
	conn *connStub
	now  time.Time
	sw   *fakeSwitcher
}

func newConnHarness(t *testing.T, context string) *connHarness {
	t.Helper()
	h := &connHarness{t: t, conn: &connStub{}, now: time.Now()}
	orig := connNow
	connNow = func() time.Time { return h.now }
	t.Cleanup(func() { connNow = orig })
	h.u = newTestUI(t)
	h.sw = &fakeSwitcher{sessions: map[string]Session{}, saved: map[string][]ViewState{}}
	h.u.SetSwitcher(h.sw)
	h.connect(context, h.conn)
	return h
}

func (h *connHarness) connect(context string, conn *connStub) {
	h.conn = conn
	h.u.Connect(Session{Cluster: NewCluster(), Info: ClusterInfo{Context: context}, View: DefaultViewState(),
		Status: func() ConnStatus { return conn.st }})
}

// tick advances the clock a second and runs what a tick does for the
// connection.
func (h *connHarness) tick() {
	h.now = h.now.Add(time.Second)
	apply(h.u, h.u.watchConn())
}

func (h *connHarness) ticks(n int) {
	for i := 0; i < n; i++ {
		h.tick()
	}
}

func (h *connHarness) pickerOpen() bool { return h.u.panel == panelContexts }

func failing(kind ConnErrKind, reason, resource string) ConnStatus {
	return ConnStatus{Err: "raw error", Kind: kind, Reason: reason, Resource: resource}
}

// fix-unable-to-connect R4: the picker opens once per connection after the
// error lasted 3 s, headed by the error's kind.
func TestUnreachableOpensPickerOnce(t *testing.T) {
	kinds := []struct {
		st      ConnStatus
		heading string
	}{
		{failing(ConnErrTransport, "no such host", ""), "Unable to connect to demo-down"},
		{failing(ConnErrForbidden, "forbidden (403)", "nodes"), "No permission to list nodes in demo-down"},
		{failing(ConnErrForbidden, "forbidden (403)", "pods"), "No permission to list pods in demo-down"},
		{failing(ConnErrForbidden, "forbidden (403)", ""), "No permission to list nodes or pods in demo-down"},
		{failing(ConnErrUnauthorized, "unauthorized (401)", ""), "Credentials rejected by demo-down"},
		{failing(ConnErrPlugin, "plugin aws-iam-authenticator not installed", ""), "Credential plugin failed for demo-down"},
		{failing(ConnErrOther, "internal error", ""), "Cannot load demo-down"},
	}
	for _, k := range kinds {
		h := newConnHarness(t, "demo-down")
		h.u.issueLog = "/state/kube-node-viewer.log"
		h.conn.st = k.st
		h.ticks(3) // first error seen on tick 1; 2 s later still inside the grace
		if h.pickerOpen() {
			t.Errorf("%s: picker before 3 s", k.heading)
		}
		h.tick()
		if !h.pickerOpen() {
			t.Fatalf("%s: picker not open after 3 s", k.heading)
		}
		out := h.u.View()
		if !strings.Contains(out, k.heading) || !strings.Contains(out, k.st.Reason) {
			t.Errorf("%s: picker:\n%s", k.heading, out)
		}
		if plugin := strings.Contains(out, "see /state/kube-node-viewer.log"); plugin != (k.st.Kind == ConnErrPlugin) {
			t.Errorf("%s: log path shown = %v", k.heading, plugin)
		}
		press(h.u, "esc")
		h.ticks(5)
		if h.pickerOpen() {
			t.Errorf("%s: picker reopened after esc", k.heading)
		}
	}

	t.Run("a picker opened by hand takes the heading, and esc keeps it closed", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.tick()
		apply(h.u, press(h.u, "c"))
		h.ticks(4)
		if out := h.u.View(); !h.pickerOpen() || !strings.Contains(out, "Unable to connect to demo-down") {
			t.Fatalf("picker opened by hand:\n%s", out)
		}
		press(h.u, "esc")
		h.ticks(5)
		if h.pickerOpen() {
			t.Error("picker reopened after esc on a picker opened by hand")
		}
	})
	t.Run("an error that clears inside the grace opens nothing", func(t *testing.T) {
		h := newConnHarness(t, "demo-slow")
		h.conn.st = failing(ConnErrTransport, "connection refused", "")
		h.ticks(2)
		h.conn.st = ConnStatus{}
		h.tick()
		h.conn.st = failing(ConnErrTransport, "connection refused", "")
		h.ticks(3)
		if h.pickerOpen() {
			t.Error("picker opened although the error cleared in between")
		}
		h.tick()
		if !h.pickerOpen() {
			t.Error("picker not open 3 s after the error came back")
		}
	})
	t.Run("a loaded connection with an error opens nothing", func(t *testing.T) {
		h := newConnHarness(t, "demo-up")
		h.conn.st = ConnStatus{Synced: true, Err: "raw", Kind: ConnErrTransport, Reason: "connection reset"}
		h.ticks(6)
		if h.pickerOpen() {
			t.Error("picker opened on a loaded connection")
		}
	})
	t.Run("on the Clusters screen it waits for Overview", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		h.u.view.Screen = ScreenClusters
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.ticks(6)
		if h.pickerOpen() {
			t.Fatal("picker opened on the Clusters screen")
		}
		h.u.view.Screen = ScreenOverview
		h.tick()
		if !h.pickerOpen() {
			t.Error("picker not open back on Overview")
		}
	})
	t.Run("on Recommendations it opens", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		h.u.view.Screen = ScreenRecommendations
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.ticks(4)
		if !h.pickerOpen() {
			t.Error("picker not open on Recommendations")
		}
	})
	t.Run("an open panel defers it", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		press(h.u, "f")
		h.ticks(5)
		if h.u.panel != panelFilters {
			t.Fatalf("panel = %v, want the filters still open", h.u.panel)
		}
		press(h.u, "esc")
		h.tick()
		if !h.pickerOpen() {
			t.Error("picker not open once the filters closed")
		}
	})
	t.Run("a starting context hidden by allow/deny opens it, listing every context", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		h.u.SetContextListsOff()
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.ticks(4)
		out := h.u.View()
		if !h.pickerOpen() || !strings.Contains(out, "Context (lists off)") || !strings.Contains(out, "broken") {
			t.Errorf("picker:\n%s", out)
		}
	})
}

// fix-unable-to-connect R6: before load the issue row shows no log line and
// the body says it is connecting, then the failure once it lasted 3 s.
func TestUnreachableBodyAndIssue(t *testing.T) {
	const raw = `"Failed to watch" err="failed to list *v1.Pod: Get \"https://api.example.com:6443/api/v1/pods\": dial tcp: lookup api.example.com: no such host"`
	for _, header := range []string{HeaderFull, HeaderCompact, "line"} {
		h := newConnHarness(t, "demo-down")
		if header == "line" {
			h.u.Update(tea.WindowSizeMsg{Width: 160, Height: headerCompactMinHeight - 1})
		} else {
			h.u.view.Header = header
		}
		h.u.SetIssues(func() (string, time.Time) { return raw, time.Now() }, "/state/kube-node-viewer.log")
		check := func(when string, want, notWant []string) {
			out := h.u.View()
			for _, w := range want {
				if !strings.Contains(out, w) {
					t.Errorf("header %q, %s: %q missing:\n%s", header, when, w, out)
				}
			}
			for _, w := range notWant {
				if strings.Contains(out, w) {
					t.Errorf("header %q, %s: %q shown:\n%s", header, when, w, out)
				}
			}
		}
		check("before any error", []string{"Connecting to demo-down…"}, []string{"Failed to watch", "Waiting for update"})
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.ticks(3)
		check("during the grace", []string{"Connecting to demo-down…"}, []string{"Failed to watch", "Unable to connect"})
		h.tick()
		press(h.u, "esc")
		issueRow := map[string]string{HeaderFull: "Issue:    Unable to connect to demo-down: no such host",
			HeaderCompact: "⚠ Unable to connect to demo-down: no such host", "line": "⚠ Unable to connect to demo-down"}[header]
		check("after the grace", []string{"Unable to connect to demo-down: no such host (retrying; c: pick another context)", issueRow},
			[]string{"Failed to watch", "api.example.com", "*v1."})
	}
}

// fix-unable-to-connect R7: once it loads, the nodes show and the retries'
// log lines from before stop showing; a later line does.
func TestUnreachableRecovers(t *testing.T) {
	h := newConnHarness(t, "demo-down")
	before := h.now
	issue, at := `"Failed to watch" err="failed to list *v1.Node: …"`, before
	h.u.SetIssues(func() (string, time.Time) { return issue, at }, "")
	h.conn.st = failing(ConnErrTransport, "no such host", "")
	h.ticks(4)
	press(h.u, "esc")

	addNodeTo(h.u.cluster, "back-node")
	h.conn.st = ConnStatus{Synced: true}
	h.tick()
	run(h.u, ChangedMsg{Gen: h.u.cluster.Generation()})
	out := h.u.View()
	if !strings.Contains(out, "back-node") || strings.Contains(out, "Failed to watch") || strings.Contains(out, "Unable to connect") {
		t.Errorf("after recovery:\n%s", out)
	}
	// the pinned clock starts at the real time (newConnHarness), so this
	// line is inside the issue window and after the recovery
	issue, at = "pricing: throttled", h.now.Add(time.Second)
	h.u.dirty = true
	if out := h.u.View(); !strings.Contains(out, "pricing: throttled") {
		t.Errorf("a line after the load is not shown:\n%s", out)
	}

	t.Run("a switch from a failing context to one that loads drops the old line", func(t *testing.T) {
		h := newConnHarness(t, "demo-down")
		issue, at := `"Failed to watch" err="failed to list *v1.Node: …"`, h.now
		h.u.SetIssues(func() (string, time.Time) { return issue, at }, "")
		h.conn.st = failing(ConnErrTransport, "no such host", "")
		h.ticks(4)
		press(h.u, "esc")
		up := &connStub{st: ConnStatus{Synced: true}}
		h.sw.sessions["b"] = Session{Cluster: storeWith("up-node"), Info: ClusterInfo{Context: "b"}, View: DefaultViewState(),
			Status: func() ConnStatus { return up.st }}
		apply(h.u, press(h.u, "c"))
		apply(h.u, press(h.u, "down", "enter"))
		h.conn = up
		h.tick()
		if out := h.u.View(); !strings.Contains(out, "up-node") || strings.Contains(out, "Failed to watch") {
			t.Errorf("after the switch:\n%s", out)
		}
	})
}

// fix-unable-to-connect R8: a switch to another dead context reopens the
// picker for it, once.
func TestSwitchToUnreachableReopensPicker(t *testing.T) {
	h := newConnHarness(t, "demo-down")
	h.conn.st = failing(ConnErrTransport, "no such host", "")
	h.ticks(4)
	if !h.pickerOpen() {
		t.Fatal("first picker not open")
	}
	other := &connStub{st: failing(ConnErrTransport, "connection refused", "")}
	h.sw.sessions["b"] = Session{Cluster: NewCluster(), Info: ClusterInfo{Context: "b"}, View: DefaultViewState(),
		Status: func() ConnStatus { return other.st }}
	apply(h.u, press(h.u, "down", "enter")) // a → b
	if h.pickerOpen() || h.u.info.Context != "b" {
		t.Fatalf("switch did not happen: context %q, picker %v", h.u.info.Context, h.pickerOpen())
	}
	h.conn = other
	h.ticks(4)
	out := h.u.View()
	if !h.pickerOpen() || !strings.Contains(out, "Unable to connect to b") || !strings.Contains(out, "connection refused") {
		t.Errorf("picker for b:\n%s", out)
	}
	press(h.u, "esc")
	h.ticks(4)
	if h.pickerOpen() {
		t.Error("picker for b reopened after esc")
	}
}

// Unchanged: a connection that loaded and then lost its connection opens no
// picker and keeps the last log line in the issue row (R4 is for a node list
// that never loaded).
// fix-unable-to-connect R4
func TestUnchangedLoadedThenDroppedKeepsTheIssueRow(t *testing.T) {
	h := newConnHarness(t, "demo-up")
	// the line is logged after the load, at the pinned clock's time
	h.u.SetIssues(func() (string, time.Time) { return "watch failed: connection reset", h.now }, "")
	h.conn.st = ConnStatus{Synced: true}
	h.tick()
	h.conn.st = ConnStatus{Synced: true, Err: "raw", Kind: ConnErrTransport, Reason: "connection reset"}
	h.ticks(6)
	out := h.u.View()
	if h.pickerOpen() || !strings.Contains(out, "watch failed: connection reset") {
		t.Errorf("loaded then dropped:\n%s", out)
	}
}

// Unchanged: a failed Switch still shows its error in the picker and keeps
// the current cluster.
// interactive-tui R10
func TestUnchangedFailedSwitchStaysInThePicker(t *testing.T) {
	h := newConnHarness(t, "a")
	h.conn.st = ConnStatus{Synced: true}
	h.tick()
	apply(h.u, press(h.u, "c"))
	apply(h.u, press(h.u, "down", "down", "enter")) // a → broken
	out := h.u.View()
	if !h.pickerOpen() || h.u.info.Context != "a" || !strings.Contains(out, "broken: unreachable") {
		t.Errorf("failed switch: context %q\n%s", h.u.info.Context, out)
	}
}

// fix-unable-to-connect R4: the picker opens through the real tick: Update
// with a tickMsg, and the commands it returns run as Bubble Tea runs them.
func TestUnreachableThroughTheTick(t *testing.T) {
	origTick := tickEvery
	tickEvery = time.Millisecond
	t.Cleanup(func() { tickEvery = origTick })
	h := newConnHarness(t, "demo-down")
	h.conn.st = failing(ConnErrTransport, "no such host", "")
	for i := 0; i < 4; i++ {
		h.now = h.now.Add(time.Second)
		_, cmd := h.u.Update(tickMsg(h.now))
		runAll(h.u, cmd)
	}
	// the contexts listed show the picker's command ran, not only the panel
	if out := h.u.View(); !h.pickerOpen() || !strings.Contains(out, "Unable to connect to demo-down") || !strings.Contains(out, "broken") {
		t.Errorf("picker through the tick:\n%s", out)
	}
}

// fix-unable-to-connect R6: a connection that loaded with no nodes still
// says so, not "Connecting…".
func TestLoadedEmptyClusterStillWaits(t *testing.T) {
	h := newConnHarness(t, "demo-empty")
	h.conn.st = ConnStatus{Synced: true}
	h.tick()
	if out := h.u.View(); !strings.Contains(out, "Waiting for update or no nodes found...") || strings.Contains(out, "Connecting") {
		t.Errorf("loaded empty cluster:\n%s", out)
	}
}
