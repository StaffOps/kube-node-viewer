# Bugfix: unable-to-connect

> Status: draft · Reported: 2026-12-03 (owner, screenshot of a context whose API server name does not resolve) · Reviewed: —

## Current behavior

When the context on screen cannot be reached (the API server's name does not
resolve, the port refuses, the network times out), three things go wrong:

1. **client-go's errors are printed over the TUI.** `captureLogs`
   (`cmd/kube-node-viewer/errlog.go:86-114`) sets `klog.LogToStderr(false)`
   and `klog.SetOutput(l)`, but klog still copies every line at or above its
   `stderrthreshold` to stderr when it is not logging to stderr only, and that
   threshold defaults to ERROR (`k8s.io/klog/v2` v2.140.0, `klog.go:428-429`,
   `:930-937`). Every failed list or watch of the reflector
   (`E1203 … reflector.go:227] "Failed to watch" err="failed to list *v1.Pod:
   Get \"https://…\": dial tcp: lookup …: no such host" logger="UnhandledError"
   …`) is written straight onto the alternate screen, below the node list and
   over it, a few times a second while the reflector retries.
2. **Each line is in the log file three times.** Without klog's `one_output`,
   an ERROR line is written to the ERROR, WARNING and INFO outputs
   (`klog.go:957-969`), which `SetOutput` all set to the same writer.
3. **Overview says nothing useful.** The header's `Issue:` row shows the last
   log line as it is: the reflector's whole structured message, in red, with
   the API server URL and the Go type names (`header.go:168`, `:204`); the body
   says `Waiting for update or no nodes found...` (`layout.go:176`) as if the
   cluster were empty; nothing offers another context. The connection's own,
   sanitized error (`client.Status().Err`, URL and host removed by
   `client.Sanitize`) is read only by the Clusters screen
   (`model/clusters.go:487-490`, `clusters_layout.go:426`).

Reproduction, on `main` at 45edcc1: a kubeconfig with one context whose server
is a made-up host under `.invalid` (a top-level domain that never resolves),
the binary run with `-disable-pricing` in a 200×40 pty. After 15 s the screen
holds the `Issue:` row with the raw reflector message and three `E1203 …
reflector.go:227] "Failed to watch" …` lines drawn over the bottom of the
screen; the log file holds each of its 7 distinct lines three times (21).

## Expected behavior

**R1** WHEN the TUI is running THEN the system SHALL write what client-go and
the standard logger log only to the log file (and the header's last-line
keeper), never to the terminal, whatever the severity.

_Test: `// fix-unable-to-connect R1` on a test in `cmd/kube-node-viewer` that
captures, logs a klog error and checks stderr (redirected to a pipe) stays
empty; and the pty run in the verify task (no `E1203`-style line on screen)._

**R2** WHEN a line is logged while the TUI runs THEN the system SHALL write it
to the log file once.

_Test: `// fix-unable-to-connect R2` on the same kind of test: one
`klog.Error` gives one line in the file._

**R3** WHEN the Overview connection's watches report an error and its node
list has not loaded yet THEN the system SHALL open the context picker once for
that connection, headed `Unable to connect to <context>` with a short reason
(the last part of the sanitized error, such as `no such host`, `connection
refused` or `i/o timeout`, at most 60 characters), so another context can be
picked; `esc` closes it and leaves the screen as it is. When another panel
or popup is open at that moment, the picker opens once that one closes, unless
the node list has loaded meanwhile.

_Test: `// fix-unable-to-connect R3` on a `pkg/model` test with a session whose
status reports an error and no sync: after a tick the picker is open with the
heading and reason; more ticks with the error do not reopen it after `esc`;
a session whose status is synced, or has no error, never opens it._

**R4** WHEN the Overview connection has an error and its node list has not
loaded THEN the system SHALL show, instead of `Waiting for update or no nodes
found...`, `Unable to connect: <reason> (retrying; c: pick another context)`,
and the header's issue SHALL be `unable to connect: <reason>` instead of the
last log line; neither shows the API server URL or Go type names.

_Test: `// fix-unable-to-connect R4` on a `pkg/model` test of the full, compact
and one-line headers and of the body with such a status._

**R5** WHEN the unreachable cluster becomes reachable THEN the system SHALL
load it as before, without a restart: the watches keep retrying, and the body
and header stop saying it is unreachable once the error clears or the node
list loads.

_Test: `// fix-unable-to-connect R5` on the `pkg/model` test: the status turns
synced with no error and the next frame shows the nodes and no issue._

## Unchanged behavior

- The Clusters screen: a member that cannot connect shows its error in its
  section heading, and no picker opens (clusters-screen R3, R7).
- A context that has loaded, then loses its connection, opens no picker and
  keeps the header's issue as today (the last log line); R3 and R4 are only for
  a node list that never loaded.
- Picking a context in the picker, `esc`, and the picker's own errors (a
  failed `Switch`) work as today (interactive-tui R10).
- Other logged problems (pricing, Azure sizes, the resolved-error lines of
  fix-azure-retry) still show in the header's issue row.
- After the TUI exits, klog writes to stderr again, as today.

## Root cause

1. `stderrthreshold` left at klog's default ERROR while `captureLogs` turns
   stderr-only logging off (`errlog.go:98-99`); the fix sets the threshold to
   FATAL and `one_output` to true for the capture and restores them after.
   FATAL lines end the program anyway.
2. `one_output` left false (same place).
3. Overview never reads its connection's status: `Session.Status` is kept in
   `u.fl.overview` (`contexts.go:108`) but only `fleetTick` reads it, and only
   on the Clusters screen (`uimodel.go:605-608`).
