# Design: fix-unable-to-connect

> Decisions for [bugfix](bugfix.md).

## Current vs target

| | Now | After |
|--|-----|-------|
| klog ERROR lines while the TUI runs | file, and stderr (the screen) | file only (threshold FATAL) |
| Lines in the file | ERROR lines three times | once (`one_output`) |
| Credential plugin stderr, runtime messages | the screen | the file (fd 2 redirected; Windows: see D2) |
| Capture | after the first `Switch`, restored before `conn.Close()` | before the first `Switch`, restored after every connection is closed |
| Overview, error before load | raw log line in the issue row; "Waiting for update…" | after 3 s: picker headed by the error's kind, short reason; body and issue row say the same |
| Overview, before load, no error | "Waiting for update…" | `Connecting to <context>…` |
| After recovery | the raw line stays up to 2 min | issue lines from before the load are dropped |

## Components touched

| Path | Change |
|------|--------|
| `cmd/kube-node-viewer/errlog.go` | klog flags through a private `flag.FlagSet` (`stderrthreshold=FATAL`, `one_output=true`), restored after; calls the fd-2 redirect |
| `cmd/kube-node-viewer/stderr_unix.go`, `stderr_windows.go` | redirect fd 2 to the log file and back (D2) |
| `cmd/kube-node-viewer/main.go` | capture before the first `Switch`; restore after `conn.Close()`; a failed first `Switch` restores before `log.Fatalf` |
| `pkg/client/watchstatus.go` | `watchStatus` keeps the error's kind and reason; `Classify(err) (Kind, reason)`; `Status` carries them |
| `pkg/client/controller.go` | `Status` gets `Kind`, `Reason` |
| `cmd/kube-node-viewer/session.go` | `connStatus` passes `Kind`, `Reason` |
| `pkg/model/contexts.go` | `ConnStatus` gets `Kind`, `Reason`; the picker's heading rows; per-connection alert state reset in `Connect` |
| `pkg/model/uimodel.go` | the tick reads the Overview status before load on Overview and Recommendations (D3) |
| `pkg/model/header.go`, `layout.go` | issue row and body before load (R6); issue lines before the recovery dropped (D5) |
| `README.md` | the log paragraph, the `c` section, a troubleshooting entry |
| `TODO.md` | plugin stdin sharing (D2); `Sanitize` replacing any URL, a docs link in a plugin's install hint included, with "the API server" |

## D1. One popup: the picker, headed by the error

**Choice**: the context picker opens with a heading row (`Unable to connect to
<context>`, or the kind's heading) and the reason, above the list; no separate
alert.

**Justification, strongest first**:
1. The owner asked for "just one clean popup saying 'unable to connect', and
   the contexts popup appearing to pick another cluster" (translated from
   Portuguese). The request can be read as one popup or as two; the single
   picker with a heading is the implementing agent's reading, accepted by the
   spec review, not the owner's sign-off. The owner is told of it on
   2026-12-03; if they want two, the reversal below applies.
2. One `esc` closes it; an alert first would cost a key press before the only
   useful action.
3. The picker already shows its own errors in red under the list
   (`contexts.go:206-208`); a heading uses the same panel code.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| The heading competes with the list for height on a short window | two rows; the list scrolls as today |
| Someone who only wants to read the error must close a picker | `esc` once; the body and the issue row still say it (R6) |

**When this would be wrong**: the owner reads two popups into the request, or
users close the picker without seeing the heading.

**Reversal action**: two popups: an alert panel that opens the picker on
`enter` or by itself on close; the heading code moves to it. Half a day.

**Alternatives discarded**: an alert, then the picker — two steps for one
action; a footer notice only — easy to miss, and the owner asked for a popup.

## D2. Redirect fd 2 for the capture

**Choice**: on unix, `captureLogs` duplicates fd 2, points fd 2 at the log
file (`unix.Dup2`, `golang.org/x/sys/unix`, already in go.sum, BSD-3-Clause),
and puts the original back on restore. fd 2 is pointed at the same
`*os.File` the capture writes klog to (its `Fd()`), so both share one file
offset and lines never overwrite each other. On Windows it sets `os.Stderr` and the
process's standard error handle (`windows.SetStdHandle`) to the file, so klog,
the standard logger and plugins started after the capture write there; what
the runtime writes through the handle it read at start-up is not covered.

**Justification, strongest first**:
1. client-go gives exec credential plugins `os.Stderr`
   (`exec.go:214`, `:460`); only fd 2 itself catches their output, whatever
   they are.
2. A Go panic or runtime message also goes to fd 2; on screen it lands in the
   alternate screen and vanishes on exit, in the file it stays.
3. The capture starts before the first connection (R3), so the plugins'
   authenticators are built with the redirected fd.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| A `kubelogin` device-code prompt goes to the file, not the screen | the picker says `Credential plugin failed for <context>` with `see <log file>`; the user runs `kubectl` once to sign in |
| A crash's stack trace is in the file, not on the terminal after exit | a panic Bubble Tea recovers still prints `Caught panic: <value>` to stdout after restoring the terminal (`bubbletea` `tea.go:840-848`); only the stack (`debug.PrintStack`, stderr) goes to the file, which the README names; a panic in another goroutine ends the process with its trace in the file |
| Plugins still share the TUI's stdin with `interactiveMode: IfAvailable` | known limitation, a `TODO.md` item; not changed here |
| Windows covers less | stated in R1; no Windows run in this change |

**When this would be wrong**: users rely on a plugin's prompt on screen
(device code, MFA) while the TUI starts.

**Reversal action**: drop the dup; plugin output returns to the screen.
An hour.

**Alternatives discarded**: setting `os.Stderr` only — misses anything holding
fd 2 directly; wrapping every plugin through kubeconfig edits — changes the
user's files.

## D3. Trigger: an error for 3 s before load

**Choice**: on each 1 s tick, while the screen is Overview or Recommendations
and the Overview connection has not loaded, read its status; the first time
its error has been present on ticks spanning 3 s, with no tick without an
error in between, open the picker (once per connection, D5). An error that
clears resets the clock.

**Justification, strongest first**:
1. The reflector retries a failed list after 0.8–1.6 s, then 1.6–3.2 s
   (`defaultBackoffInit` 800 ms, factor 2, jitter 1.0,
   `client-go/tools/cache/reflector.go:62-67`); a cluster whose first list
   fails once and then works clears its error within the first retry, inside
   3 s, provided that retry's list itself returns quickly; how long a list
   takes on a slow but reachable cluster is unmeasured.
2. A dead name fails at once and keeps failing, so the picker opens about 3 s
   after start.
3. The tick already runs every second (`uimodel.go:534-543`); no new timer.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| 3 s wait on a dead cluster | the body says `Connecting to <context>…` meanwhile |
| A cluster whose first two lists fail and the third works pops the picker | unmeasured how often; `esc` and the cluster loads under it |
| A blackholed address waits until its dial times out before any error | client-go's dial timeout is 30 s; the body says `Connecting…` meanwhile (R6) |

**When this would be wrong**: the picker opens on clusters that load a few
seconds later in normal use.

**Reversal action**: raise the constant, or require N failures counted in
`watchStatus`. Minutes.

**Alternatives discarded**: the first error — pops on one transient failure;
N failures counted in `pkg/client` — needs a counter per informer and the same
3 s in practice.

## D4. Reason: first line, fixed phrases, 60 runes

**Choice**: `pkg/client.Classify` returns a kind and a reason: fixed phrases
for the known shapes of R5's table, else the last `": "` part of the first
line of `Sanitize(err)`, cut at a word boundary to 60 runes with `…`.

> **Corrected 2026-12-03 (diff review).** A status of 500 or above reads
> `server error (<code>)`: its message carries the server's or a proxy's body,
> which `Sanitize` does not clean of bare host names. In the other cases a
> bare DNS name left after `Sanitize` is replaced by `a name`.

**Justification, strongest first**:
1. client-go errors repeat the request (`Get "https://…/api/v1/pods?limit=500…"`);
   the useful part is at the end (`no such host`).
2. A plugin's error carries an install hint over several lines; the first line
   names the problem.
3. 60 runes fit the picker's width at 80 columns with the heading's indent.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| Detail lost | the full message is in the log file |
| Fixed phrases follow client-go's wording | pinned by the table test with real strings |

**When this would be wrong**: users need the dropped part to act (an RBAC
verb, a certificate name).

**Reversal action**: widen or drop the cut. Minutes.

**Alternatives discarded**: the whole sanitized error — the request path and
type names the owner called grotesque.

## D5. Once per connection; drop issue lines from before the load

**Choice**: the alert state lives on the model and is reset in `Connect`, so
each connection (a start, a `c` switch, a Clusters-screen `enter`) can open the
picker once. When a connection that had an error before load loads, the model
records the time; `recentIssue` drops lines logged before it.

> **Corrected 2026-12-03 (T6 pty run).** The time is recorded when any
> connection loads, not only one that had an error: after a switch from a dead
> context, the dead watches' last line is older than the new connection's
> load, and was shown until the 2-minute window ran out.

**Justification, strongest first**:
1. `esc` must stick: the watches keep failing every few seconds.
2. A switch to another dead context is a new decision and gets its picker
   (R8).
3. The reflector's last `Failed to watch` line stays in the 2-minute issue
   window after recovery (`header.go:59-69`); a time cut needs no matching of
   log text, unlike a `resolved:` line.

**Trade-offs accepted**:

| Cost | Why acceptable |
|------|----------------|
| Another problem logged during the outage (pricing) is dropped from the header too | it is in the log file; pricing logs again on its next failure |
| A problem logged between a connection's start and its first list (rare: pricing starts on nodes) is not shown | in the log file |

**When this would be wrong**: users want the picker again after closing it
while the cluster stays down.

**Reversal action**: reset the alert state on a timer. Minutes.

**Alternatives discarded**: logging a `resolved: …` line on recovery — needs
the exact text of klog's line, which client-go owns.

## Invariants

- Requests, never usage; the Clusters screen's members are untouched.
- No API server URL, host, address or Go type name in the picker, the body or
  the issue row (R5).
- The watches of Overview keep retrying (no `stopper` for Overview).

## Failure modes

| Failure | Behavior | How the user notices |
|---------|----------|----------------------|
| Log file cannot be opened | fd 2 goes to the null device during the capture; klog lines kept for the header only | the issue row still works; README says where the file is |
| Plugin waits on a prompt | its prompt is in the file; the list times out or fails | picker: `Credential plugin failed for <context>`, `see <log file>` |
| Classify meets an unknown error | `Cannot load <context>` or `Unable to connect…` with the cut last part | the full text in the log file |

## Test plan

- `cmd/kube-node-viewer`: R1, R2 and the restore with fd 2 on an `os.Pipe`.
- `pkg/client`: R5's table with real client-go error strings.
- `pkg/model`: R4, R6, R7, R8 and the unchanged bullets with status stubs and
  a fake clock; golden screen `unreachable`.
- pty run (T6): a made-up kubeconfig with a context under `.invalid`, a second
  dead one and a kind cluster: no klog line on screen, the picker after about
  3 s, `esc`, dead-to-dead reopens, dead-to-kind loads; the log file has each
  line once; a missing context prints its error on exit.
