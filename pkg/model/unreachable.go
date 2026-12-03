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
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// connGrace is how long an error must last, before load, for Overview to
// call the connection failed (fix-unable-to-connect R4, design D3).
const connGrace = 3 * time.Second

// connNow is the clock of the grace and of the recovery time; tests pin it.
var connNow = time.Now

// connWatch follows the Overview connection until its node list loads
// (fix-unable-to-connect R4, R6, R7); Connect resets it, so each connection
// gets its own picker (design D5).
type connWatch struct {
	// loaded: the node watch's first list is in the store
	loaded bool
	// errSince is when the current run of errors started; zero with none
	errSince time.Time
	// failing: the error has lasted connGrace; last is that status
	failing bool
	last    ConnStatus
	// alerted: the picker was opened for this connection
	alerted bool
	// loadedAt is when the connection loaded; issue lines from before it
	// are the previous connection's or this one's retries, and are dropped
	// (fix-unable-to-connect R7)
	loadedAt time.Time
}

// connLoaded tells whether the Overview connection has loaded; a session
// with no status (tests) reads as loaded.
func (u *UIModel) connLoaded() bool {
	return u.fl.overview == nil || u.cw.loaded
}

// connSeen takes a status of the Overview connection, from a tick or a
// snapshot.
func (u *UIModel) connSeen(st ConnStatus) {
	w := &u.cw
	if w.loaded {
		return
	}
	now := connNow()
	switch {
	case st.Synced:
		w.loaded, w.failing, w.errSince = true, false, time.Time{}
		w.loadedAt = now
	case st.Err == "":
		w.failing, w.errSince = false, time.Time{}
	default:
		w.last = st
		if w.errSince.IsZero() {
			w.errSince = now
		}
		if now.Sub(w.errSince) >= connGrace {
			w.failing = true
		}
	}
}

// watchConn reads the Overview connection's status on each tick until it
// loads, and opens the picker once when it fails (fix-unable-to-connect R4).
// On the Clusters screen, or with a panel, search or command open, the
// picker waits.
func (u *UIModel) watchConn() tea.Cmd {
	if u.connLoaded() {
		return nil
	}
	u.connSeen(u.fl.overview())
	if !u.cw.failing || u.cw.alerted {
		return nil
	}
	if u.panel == panelContexts {
		// the user has the picker open already, by hand: it shows the
		// heading, and esc must close it for this connection
		u.cw.alerted = true
		return nil
	}
	if u.onClusters() || u.busy() {
		return nil
	}
	u.cw.alerted = true
	return u.openContexts()
}

// busy tells whether a panel, popup, search or command line is open.
func (u *UIModel) busy() bool {
	return u.panel != panelNone || u.searching || u.commanding
}

// connFailure is the failed connection's heading and reason, empty while it
// is not failing (fix-unable-to-connect R4, R5).
func (u *UIModel) connFailure() (heading, reason string) {
	if u.connLoaded() || !u.cw.failing {
		return "", ""
	}
	ctx := shortContext(u.info.Context)
	st := u.cw.last
	switch st.Kind {
	case ConnErrTransport:
		heading = "Unable to connect to " + ctx
	case ConnErrForbidden:
		what := st.Resource
		if what == "" {
			what = "nodes or pods"
		}
		heading = fmt.Sprintf("No permission to list %s in %s", what, ctx)
	case ConnErrUnauthorized:
		heading = "Credentials rejected by " + ctx
	case ConnErrPlugin:
		heading = "Credential plugin failed for " + ctx
	default:
		heading = "Cannot load " + ctx
	}
	return heading, st.Reason
}

// connIssue is the header's issue before load: none while connecting, the
// failure once it lasted connGrace (fix-unable-to-connect R6); ok is false
// once loaded, when the log's last line is used as before.
func (u *UIModel) connIssue() (issue string, ok bool) {
	if u.connLoaded() {
		return "", false
	}
	heading, reason := u.connFailure()
	if heading == "" {
		return "", true
	}
	return joinReason(heading, reason), true
}

// connBody replaces "Waiting for update…" before load (fix-unable-to-connect
// R6).
func (u *UIModel) connBody() (string, bool) {
	if u.connLoaded() {
		return "", false
	}
	heading, reason := u.connFailure()
	if heading == "" {
		return "Connecting to " + shortContext(u.info.Context) + "…", true
	}
	return joinReason(heading, reason) + " (retrying; c: pick another context)", true
}

// connAlertRows head the context picker while the connection is failing.
func (u *UIModel) connAlertRows() []string {
	heading, reason := u.connFailure()
	if heading == "" {
		return nil
	}
	rows := []string{u.style.red(heading)}
	if reason != "" {
		rows = append(rows, reason)
	}
	if u.cw.last.Kind == ConnErrPlugin && u.issueLog != "" {
		rows = append(rows, helpStyle("see "+u.issueLog))
	}
	return append(rows, "")
}

func joinReason(heading, reason string) string {
	if reason == "" {
		return heading
	}
	return heading + ": " + reason
}
