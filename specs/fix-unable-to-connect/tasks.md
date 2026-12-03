# Tasks: fix-unable-to-connect

> Implements [bugfix](bugfix.md) with [design](design.md). Status: `[ ]` todo · `[-]` in progress · `[x]` done

The tests cite `// fix-unable-to-connect R<n>` only once the spec is active
(spec-trace refuses citations of a draft).

- [ ] T1. Capture: `errlog.go` sets klog's `stderrthreshold=FATAL` and `one_output=true` through a private `flag.FlagSet`, restored on `restore`; `stderr_unix.go` / `stderr_windows.go` redirect fd 2 (D2); `main.go` starts the capture before the first `Switch`, restores it after `conn.Close()`, and restores before printing a failed first `Switch`; `TestCaptureLogsKeepsTheTerminalClean` rewritten on an `os.Pipe` with `t.Cleanup`, `TestCaptureLogsWritesEachLineOnce`, a test of klog and fd-2 writes interleaved in one file, the restore test
  - _Covers: R1, R2, R3 · Depends on: — · Verified by: the tests (each fails on the old code), the T6 pty run_
- [ ] T2. `pkg/client`: `Classify(err) (Kind, reason)`; `watchStatus` and `Status` carry `Kind` and `Reason`; `TestConnErrorReason` with real client-go error strings
  - _Covers: R4, R5 · Depends on: — · Verified by: `TestConnErrorReason`; the Clusters screen's `Err` unchanged (existing tests)_
- [ ] T3. `pkg/model` and `session.go`: `ConnStatus.Kind`, `Reason`; the tick reads the Overview status before load on Overview and Recommendations; the picker heading after 3 s, once per connection, deferred behind an open panel; body and issue row before load; issue lines before a recovery dropped; golden screen `unreachable`
  - _Covers: R4, R6, R7, R8 · Depends on: T2 · Verified by: `TestUnreachableOpensPickerOnce`, `TestUnreachableBodyAndIssue`, `TestUnreachableRecovers`, `TestSwitchToUnreachableReopensPicker`, golden screens_
- [ ] T4. Regression tests for every Unchanged bullet (Clusters screen member error and no picker; loaded-then-dropped; `resolved:` line; failed `Switch`; restore back to stderr)
  - _Covers: Unchanged · Depends on: T1, T3 · Verified by: the tests_
- [ ] T5. Docs: CHANGELOG `[Unreleased]` `### Fixed`; README: the log paragraph (troubleshooting, "A red `Issue:` line"), the `c` section (a switch to a context that cannot be reached), a troubleshooting entry for the `Unable to connect` picker, and one for a terminal left blank after a crash (run `reset`, then see the log file); `TODO.md`: plugin stdin sharing (D2), `Sanitize` replacing docs links (D4 note); `specs/README.md` index
  - _Covers: R1–R8 · Depends on: T1–T4 · Verified by: review_
- [ ] T6. Verify: `scripts/verify.sh`, `make lint`, `scripts/kind-it.sh`, `GOOS=windows go vet ./cmd/...` and `scripts/build.sh -a` (the Windows file compiles); the binary through a pty with its own `HOME` and `KUBECONFIG`: two made-up contexts under `.invalid` and a throwaway kind cluster: no klog line on screen, `Connecting…` then the picker after about 3 s, `esc` closes it for good, a switch to the other dead context reopens it, a switch to kind loads with no picker and no issue; the log file has each line once; a context that does not exist prints its error on exit
  - _Covers: R1–R8 · Depends on: T1–T5 · Verified by: command output and the pty run, recorded here as a dated note_
