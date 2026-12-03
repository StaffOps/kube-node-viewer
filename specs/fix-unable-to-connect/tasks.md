# Tasks: fix-unable-to-connect

> Implements [bugfix](bugfix.md) with [design](design.md). Status: `[ ]` todo · `[-]` in progress · `[x]` done

The tests cite `// fix-unable-to-connect R<n>` only once the spec is active
(spec-trace refuses citations of a draft).

- [x] T1. Capture: `errlog.go` sets klog's `stderrthreshold=FATAL` and `one_output=true` through a private `flag.FlagSet`, restored on `restore`; `stderr_unix.go` / `stderr_windows.go` redirect fd 2 (D2); `main.go` starts the capture before the first `Switch`, restores it after `conn.Close()`, and restores before printing a failed first `Switch`; `TestCaptureLogsKeepsTheTerminalClean` rewritten on an `os.Pipe` with `t.Cleanup`, `TestCaptureLogsWritesEachLineOnce`, a test of klog and fd-2 writes interleaved in one file, the restore test
  - _Covers: R1, R2, R3 · Depends on: — · Verified by: the tests (each fails on the old code), the T6 pty run_
- [x] T2. `pkg/client`: `Classify(err) (Kind, reason)`; `watchStatus` and `Status` carry `Kind` and `Reason`; `TestConnErrorReason` with real client-go error strings
  - _Covers: R4, R5 · Depends on: — · Verified by: `TestConnErrorReason`; the Clusters screen's `Err` unchanged (existing tests)_
- [x] T3. `pkg/model` and `session.go`: `ConnStatus.Kind`, `Reason`; the tick reads the Overview status before load on Overview and Recommendations; the picker heading after 3 s, once per connection, deferred behind an open panel; body and issue row before load; issue lines before a recovery dropped; golden screen `unreachable`
  - _Covers: R4, R6, R7, R8 · Depends on: T2 · Verified by: `TestUnreachableOpensPickerOnce`, `TestUnreachableBodyAndIssue`, `TestUnreachableRecovers`, `TestSwitchToUnreachableReopensPicker`, golden screens_
- [x] T4. Regression tests for every Unchanged bullet: Clusters screen member error in its heading (existing `TestClustersMemberErrorsStayInTheirHeading`, `TestClustersMemberLinesOffOverviewHeader`) and no picker there (`TestUnreachableOpensPickerOnce`, Clusters subtest); loaded-then-dropped (`TestUnchangedLoadedThenDroppedKeepsTheIssueRow`); `resolved:` line (existing `TestResolvedLineClearsTheMatchingIssue`, `TestResolvedThroughCaptureLogs`); failed `Switch` (`TestUnchangedFailedSwitchStaysInThePicker`, cites interactive-tui R10); restore back to stderr (`TestUnchangedRestoreGivesStderrBack`, cites R3)
  - _Covers: Unchanged · Depends on: T1, T3 · Verified by: the tests_
- [x] T5. Docs: CHANGELOG `[Unreleased]` `### Fixed`; README: the log paragraph (troubleshooting, "A red `Issue:` line"), the `c` section (a switch to a context that cannot be reached), a troubleshooting entry for the `Unable to connect` picker, and one for a terminal left blank after a crash (run `reset`, then see the log file); `TODO.md`: plugin stdin sharing (D2), `Sanitize` replacing docs links (D4 note); `specs/README.md` index
  - _Covers: R1–R8 · Depends on: T1–T4 · Verified by: review_
- [x] T6. Verify: `scripts/verify.sh`, `make lint`, `scripts/kind-it.sh`, `GOOS=windows go vet ./cmd/...` and `scripts/build.sh -a` (the Windows file compiles); the binary through a pty with its own `HOME` and `KUBECONFIG`: two made-up contexts under `.invalid` and a throwaway kind cluster: no klog line on screen, `Connecting…` then the picker after about 3 s, `esc` closes it for good, a switch to the other dead context reopens it, a switch to kind loads with no picker and no issue; the log file has each line once; a context that does not exist prints its error on exit
  - _Covers: R1–R8 · Depends on: T1–T5 · Verified by: command output and the pty run, recorded here as a dated note_

  > **Verified 2026-12-03.** `scripts/verify.sh` green, `make lint` 0 issues,
  > `GOOS=windows go vet ./cmd/...` clean, `scripts/build.sh -a` builds the
  > five platforms (the Windows redirect compiles; not run on Windows),
  > `scripts/kind-it.sh` passes (`TestKindCluster`, `TestKindClusterAzureSizes`:
  > reachable clusters load, no picker). On the old code, with `stderrthreshold`,
  > `one_output` and the fd-2 redirect taken out, the R1 and R2 tests fail;
  > without the 3 s grace, or without the issue cut, the R4, R6 and R7 tests
  > fail. Pty run of the binary (200×40, own `HOME` and `KUBECONFIG`), two
  > made-up contexts under `.invalid` and a throwaway kind cluster (deleted
  > after): no `E…`/`reflector.go` line on screen in any run (45edcc1 drew
  > three); the picker opens headed `Unable to connect to <context>` with
  > `no such host`, the body and the issue row say the same, `esc` closes it
  > and it stays closed; `c` to the other dead context shows `Connecting to
  > <context>…`, then reopens the picker for it; `c` to the kind context loads
  > its node with no picker and no issue (this run found the stale-line gap
  > recorded in R7's correction, fixed and run again); starting on the kind
  > context opens no picker; the log file has 24 lines and no line twice
  > (45edcc1 wrote each three times); `-context does-not-exist` prints
  > `connecting: creating client: context "does-not-exist" does not exist` on
  > the terminal and exits 1. Not reached: a 403, a 401 or a credential plugin
  > on a real cluster (covered by `TestConnErrorReason` and the R4 table with
  > status stubs), Windows at run time.
  >
  > After the diff review, on 2026-12-03, with origin/main (#92) merged:
  > `scripts/verify.sh` green, `make lint` 0 issues, `GOOS=windows` and
  > `GOOS=linux GOARCH=arm64 go vet ./cmd/...` clean, `scripts/kind-it.sh`
  > passes; the full test suites pass. The reviewer's surviving mutants (the
  > tick's watch and batch, `Status` without the classification, `event()`
  > keeping the kind, `connStatus` dropping fields) and the new ones (the
  > hand-opened picker not marked, the 5xx phrase off) are each killed by the
  > new tests. Pty check of the hand-opened picker: `c` after the first frame,
  > the picker takes the `Unable to connect to <context>` heading, `esc`
  > closes it and it stays closed for 8 s; no `E…`/`reflector.go` line on
  > screen. The run showed the first frame takes 5 to 8 s with a name that
  > does not resolve, on 45edcc1 too (`TODO.md`).
