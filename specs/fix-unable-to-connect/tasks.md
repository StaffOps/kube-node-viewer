# Tasks: fix-unable-to-connect

> Implements [bugfix](bugfix.md). Status: `[ ]` todo · `[-]` in progress · `[x]` done

The tests cite `// fix-unable-to-connect R<n>` only once the spec is active
(spec-trace refuses citations of a draft).

- [ ] T1. `cmd/kube-node-viewer/errlog.go`: `captureLogs` sets klog's `stderrthreshold` to FATAL and `one_output` to true (through a private `flag.FlagSet` given to `klog.InitFlags`), restored on `restore`; tests
  - _Covers: R1, R2 · Depends on: — · Verified by: tests in `errlog_test.go` (stderr redirected to a pipe stays empty; one line in the file per `klog.Error`); each fails on the old code_
- [ ] T2. `pkg/model`: on each tick on Overview, read the connection's status until its node list loads; the first error before that opens the context picker with the `Unable to connect to <context>` heading and short reason (once per connection, after any open panel closes); the body and the header's issue say `unable to connect: <reason>` while that lasts; tests and golden screen if one changes
  - _Covers: R3, R4, R5 · Depends on: — · Verified by: `pkg/model` tests named in the bugfix; the Clusters screen tests unchanged_
- [ ] T3. Docs: CHANGELOG `[Unreleased]` `### Fixed`; `specs/README.md` index; README if it describes the empty screen or the issue row
  - _Covers: R1–R5 · Depends on: T1, T2 · Verified by: review_
- [ ] T4. Verify: `scripts/verify.sh`, `make lint`; the binary through a pty against a made-up kubeconfig whose server does not resolve (own `HOME` and `KUBECONFIG`): no klog line on screen, the picker opens with the heading, `esc` closes it, `enter` on another context switches; the log file has each line once; `scripts/kind-it.sh` (a reachable cluster still loads, no picker)
  - _Covers: R1–R5 · Depends on: T1, T2, T3 · Verified by: command output and the pty run, recorded here as a dated note_
