# Bugfix: unable-to-connect

> Status: shipped (v0.18.0, 2026-12-08) · Reported: 2026-12-03 (owner, screenshot of a context whose API server name does not resolve) · Reviewed: 2026-12-03 (spec-refuter, two rounds; 4 HIGH, 9 MEDIUM, 12 LOW, all applied)

> **Corrected 2026-12-03 (spec-refuter review of 29053ef; 4 HIGH, 6 MEDIUM, 7
> LOW).** Credential plugins write to fd 2 too (H1); errors are classified, not
> all called "Unable to connect", with a grace period (H2); the reason has a
> fixed table (H3); recovery clears the old issue (H4); design.md added (M1);
> `c` to a dead context, screens, tests and README specified (M2–M6, L1–L7).

> **Corrected 2026-12-03 (spec-refuter, second round; 3 MEDIUM, 5 LOW).** No
> log line in the issue row before load (M1); D1 records whose decision the
> single picker is (M2); the 403 heading names the refused resource (M3); fd 2
> shares the log file's descriptor (L1); the D3 timing marked unmeasured (L2);
> README `reset` hint (L3); Windows build in T6 (L4); the heading of other
> errors stated (L5).

> **Corrected 2026-12-03 (diff review of 5495614; 3 MEDIUM, 7 LOW).** A
> picker opened by hand while the connection fails counts as its picker, so
> `esc` closes it for good (R4); a 5xx gets a fixed reason and a bare DNS name
> left in any other reason is replaced, since a proxy's body can name hosts
> (R5), program names, version numbers and API groups kept (re-review); an x509
> name mismatch gets a fixed phrase (R5); a loaded cluster with
> no nodes keeps `Waiting for update or no nodes found...` (R6).

## Current behavior

When the context on screen cannot be reached (the API server's name does not
resolve, the port refuses, the network times out), or its credentials fail:

1. **client-go's errors are printed over the TUI.** `captureLogs`
   (`cmd/kube-node-viewer/errlog.go:86-111`) sets `klog.LogToStderr(false)`
   and `klog.SetOutput(l)`, but klog still copies every line at or above its
   `stderrthreshold` to stderr when it is not logging to stderr only
   (`k8s.io/klog/v2` v2.140.0, `klog.go:933`), and that threshold defaults to
   ERROR (`klog.go:429`). Every failed list or watch of the reflector
   (`E1203 … reflector.go:227] "Failed to watch" err="failed to list *v1.Pod:
   Get \"https://…\": dial tcp: lookup …: no such host" logger="UnhandledError"
   …`) is written onto the alternate screen, over the node list, at each retry.
2. **Credential plugins write onto the TUI too.** client-go gives an exec
   credential plugin `os.Stderr` (`k8s.io/client-go` v0.37.2,
   `plugin/pkg/client/auth/exec/exec.go:214`, `:460`), so what `aws eks
   get-token`, `gke-gcloud-auth-plugin` or `kubelogin` print goes to the
   terminal whatever klog does. With `interactiveMode: IfAvailable` the plugin
   also gets the TUI's stdin (`exec.go:213`, `:462-464`).
3. **Each line is in the log file three times.** Without klog's `one_output`,
   an ERROR line is written to the ERROR, WARNING and INFO outputs
   (`klog.go:961-972`), which `SetOutput` all set to the same writer.
4. **Overview says nothing useful.** The header's issue row shows the last log
   line as it is: the reflector's whole structured message, in red, with the
   API server URL and Go type names (`header.go:168`, `:204`); the body says
   `Waiting for update or no nodes found...` (`layout.go:176`) as if the cluster
   were empty; nothing offers another context. The connection's own, sanitized
   error (`client.Status().Err`) is read only by the Clusters screen
   (`model/clusters.go:487-490`, `clusters_layout.go:426`).
5. **The capture starts late and ends early.** It starts after the first
   connection is built (`main.go:113` vs `:138`), and logs are restored before
   the connections are closed (`main.go:140` vs the deferred `conn.Close()`).

Reproduction, on `main` at 45edcc1: a kubeconfig with one context whose server
is a made-up host under `.invalid` (a top-level domain that never resolves),
the binary run with `-disable-pricing` in a 200×40 pty. After 15 s the screen
holds the issue row with the raw reflector message and three `E1203 …
reflector.go:227] "Failed to watch" …` lines drawn over the bottom of the
screen; the log file holds each of its 7 distinct lines three times (21).

## Expected behavior

"Loaded" below means the connection's node watch has its first list in the
store (`ConnStatus.Synced`). "Before load" means not loaded yet.

**R1** WHEN the TUI is running THEN the system SHALL send everything written
to the process's standard error (klog lines below FATAL, the standard logger,
credential plugins' output, Go runtime messages) to the log file, never to the
terminal; on Windows, where fd 2 cannot be redirected the same way, klog, the
standard logger and plugins started after the capture SHALL go to the file
(design D2).

_Test: `// fix-unable-to-connect R1` on `TestCaptureLogsKeepsTheTerminalClean`
(rewritten): with fd 2 on an `os.Pipe`, a `klog.Error`, a `log.Printf` and a
write to `os.Stderr` during the capture leave the pipe empty and reach the
file; klog's global state restored in `t.Cleanup`. Also the pty run (T6)._

**R2** WHEN a line is logged while the TUI runs THEN the system SHALL write it
to the log file once.

_Test: `// fix-unable-to-connect R2` on `TestCaptureLogsWritesEachLineOnce`:
one `klog.Error` gives one line in the file._

**R3** WHEN the capture starts and ends THEN the system SHALL start it before
the first connection is built and end it after every connection is closed; a
failure to build the first connection SHALL end the capture before its message
is printed, so the message reaches the terminal.

_Test: manual — `main.go` wiring, checked in the T6 pty run with a kubeconfig
naming a context that does not exist (message printed on exit) and by review._

**R4** WHEN the Overview connection's watches have reported an error for 3
seconds without a success in between, before load, THEN the system SHALL open
the context picker once for that connection, headed by the error's kind and
the context's short name (`shortContext`), with a short reason (R5). A
picker the user opened with `c` while the connection fails shows the same
heading and counts as that connection's picker:

| Kind (from the error) | Heading |
|---|---|
| transport: DNS, refused, reset, timeout, TLS, EOF | `Unable to connect to <context>` |
| 403 Forbidden | `No permission to list <resource> in <context>`, the resource from the error's details (`nodes`, `pods`, `nodeclaims`), else `nodes or pods` |
| 401 Unauthorized | `Credentials rejected by <context>` |
| exec credential plugin failure | `Credential plugin failed for <context>` |
| any other error: another API status (5xx, 404), or neither an API status nor a transport error | `Cannot load <context>` |

A credential plugin failure adds `see <log file>` under the reason, since the
plugin's own output is in the file (R1). `esc` closes the picker and leaves the
screen as it is; `enter` on another context switches to it. When another panel
or popup is open at that moment, the picker opens once that one closes, unless
the connection has loaded meanwhile. It applies while the screen is Overview or
Recommendations; on the Clusters screen it waits until the user goes to
Overview or Recommendations (the section heading already shows the error,
clusters-screen R3). It applies also when the starting context is hidden by
`contexts.allow`/`deny` (the picker then lists every context, as today).

_Test: `// fix-unable-to-connect R4` on `TestUnreachableOpensPickerOnce`
(pkg/model), a table over status stubs and a fake clock: one row per kind with
its heading, including a 403 on pods (`No permission to list pods in …`) and
a 403 with no details (`nodes or pods`); an error that clears before 3 s opens
nothing; an error that
persists 3 s opens it once, and more ticks after `esc` do not reopen it; a
loaded connection with an error opens nothing; a session on the Clusters screen
opens it only after `tab` to Overview; a session on Recommendations opens it; a
filters panel open defers it; a starting context hidden by allow/deny opens it
listing every context; a picker opened with `c` takes the heading and stays
closed after `esc`. `TestUnreachableThroughTheTick` drives it through
`Update(tickMsg)` and the commands it returns; `TestStatusCarriesTheClassification`
(pkg/client) and `TestConnStatusPassesTheClassification` (cmd) pin the
classification from the controller to the model._

**R5** WHEN the system shows a connection error's reason THEN it SHALL take
the first line of the sanitized error, map known cases to fixed phrases, and
otherwise keep the last `": "`-separated part, cut by runes at a word boundary
to at most 60 characters with `…`. The API server URL, host, address and Go
type names never appear.

| Error (shape) | Reason |
|---|---|
| `x509: certificate has expired or is not yet valid: …` | `certificate expired or not yet valid` |
| `x509: certificate signed by unknown authority` | `certificate signed by an unknown authority` |
| `… (Client.Timeout exceeded while awaiting headers)` | `timed out` |
| `dial tcp …: i/o timeout` | `timed out` |
| `nodes is forbidden: User "…" cannot list resource "nodes" …` | `forbidden (403)` |
| `getting credentials: exec: executable <name> not found` + newlines + install hint | `plugin <name> not installed` |
| `dial tcp: lookup …: no such host` | `no such host` |
| `dial tcp …: connect: connection refused` | `connection refused` |
| `Unauthorized` | `unauthorized (401)` |
| `… EOF` | `connection closed by the server` |
| any API status 500 or above (its body can name hosts) | `server error (<code>)` |
| `x509: certificate is valid for …, not …` | `certificate not valid for the API server's name` |
| other, with a bare DNS name left after `Sanitize` (a dotted name whose last label is two or more letters) | the name replaced by `a name`; program names (`kubelogin.exe`, `.cmd`, `.bat`, `.sh`, `.ps1`), version numbers (`TLS 1.2`) and an API group before its version (`client.authentication.k8s.io/v1alpha1`, which names an API, not a server) kept |

_Test: `// fix-unable-to-connect R5` on `TestConnErrorReason` (pkg/client), the
rows above with real client-go error strings, plus one long unknown error cut
at a word boundary with `…` and one multi-line error kept to its first line._

**R6** WHEN the Overview connection is before load THEN the body SHALL say
`Connecting to <context>…` while it has no error or its error has lasted less
than 3 s (a slow or blackholed address waits here until its dial times out),
and `<Heading>: <reason> (retrying; c: pick another context)` once the error
has lasted 3 s (R4); and the header's issue row SHALL show no log line before
load: nothing during `Connecting…`, and `<heading>: <reason>` after the 3 s. Only the issue row and the body change; the
`Cluster:` row still shows the server, as today.

_Test: `// fix-unable-to-connect R6` on `TestUnreachableBodyAndIssue`
(pkg/model): the full, compact and one-line headers and the body, with the
issue source returning a raw `"Failed to watch" …` line throughout: before the
error and during the grace, no issue and `Connecting to <context>…`; after the
grace, the heading and reason in both; and a loaded cluster with no nodes
keeps `Waiting for update or no nodes found...` (`TestLoadedEmptyClusterStillWaits`); plus the golden screen `unreachable`._

**R7** WHEN a connection that had an error before load then loads THEN the
system SHALL show it as before, without a restart (the watches keep retrying),
and the header SHALL stop showing issue lines logged before it loaded.

> **Corrected 2026-12-03 (T6 pty run).** A switch from a context that cannot
> be reached to one that loads at once left the dead connection's raw
> `"Failed to watch"` line in the issue row for up to two minutes: the new
> connection had no error before load, so no cut applied. The cut now applies
> to every connection: issue lines logged before the connection on screen
> loaded are not shown (design D5).

_Test: `// fix-unable-to-connect R7` on `TestUnreachableRecovers` (pkg/model):
the status turns synced with no error while the issue source still returns a
`"Failed to watch" …` line from before; the next frame shows the nodes and no
issue; a line logged after the load is shown; and a switch from a failing
context to one that loads with no error drops the old raw line too._

**R8** WHEN the user switches with `c` to a context that cannot be reached
THEN the system SHALL switch to it as today (the previous cluster's watches
stop) and, once R4 holds for the new connection, open the picker again headed
for that context.

_Test: `// fix-unable-to-connect R8` on `TestSwitchToUnreachableReopensPicker`
(pkg/model): a switch to a session whose status reports an error reopens the
picker headed with the new context, once._

## Unchanged behavior

Each bullet is a regression test (`TestUnchanged…`, task T4):

- The Clusters screen: a member that cannot connect shows its error in its
  section heading, and no picker opens on that screen (clusters-screen R3,
  R7).
- A connection that has loaded, then loses its connection, opens no picker
  and keeps the issue row as today (the last log line).
- A `resolved: …` line still clears the matching issue (fix-azure-retry R3).
- A failed `Switch` (kubeconfig error) still shows its error in the picker and
  keeps the current cluster (interactive-tui R10).
- After `restore`, klog and the standard logger write to stderr again, and fd 2
  is the terminal again.

## Root cause

1. `stderrthreshold` left at ERROR while `captureLogs` turns stderr-only
   logging off (`errlog.go:98-99`).
2. fd 2 itself is never redirected, so anything that writes to `os.Stderr`
   (credential plugins, the runtime) bypasses klog.
3. `one_output` left false (same place).
4. Overview never reads its connection's status: `Session.Status` is kept in
   `u.fl.overview` (`contexts.go:108`) but only `fleetTick` reads it, and only
   on the Clusters screen (`uimodel.go:605-608`); and errors carry no kind.
5. `main.go` orders the capture after the first `Switch` and restores it
   before `conn.Close()`.
