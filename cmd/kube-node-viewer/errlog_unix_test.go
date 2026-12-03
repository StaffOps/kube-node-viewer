//go:build unix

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

package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
	"k8s.io/klog/v2"
)

// stderrToPipe points fd 2 at a pipe for the test and returns a function
// that puts fd 2 back and gives what reached the pipe.
func stderrToPipe(t *testing.T) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := unix.FcntlInt(uintptr(unix.Stderr), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Dup2(int(w.Fd()), unix.Stderr); err != nil {
		t.Fatal(err)
	}
	var done bool
	back := func() string {
		if done {
			return ""
		}
		done = true
		_ = unix.Dup2(saved, unix.Stderr)
		_ = unix.Close(saved)
		_ = w.Close()
		data, _ := io.ReadAll(r)
		_ = r.Close()
		return string(data)
	}
	t.Cleanup(func() { back() })
	return back
}

// capture runs captureLogs into a temporary file; klog's global state is
// put back however the test ends.
func capture(t *testing.T) (*errorLog, func(), string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "kube-node-viewer.log")
	logs, restore := captureLogs(path)
	t.Cleanup(restore)
	return logs, restore, path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// klog errors, the standard logger and direct writes to stderr (a credential
// plugin's) go to the file, none to the terminal.
// fix-unable-to-connect R1
func TestCaptureLogsKeepsTheTerminalClean(t *testing.T) {
	terminal := stderrToPipe(t)
	logs, restore, path := capture(t)
	klog.Errorf("watch failed: %s", "connection refused")
	log.Printf("pricing: %s", "throttled")
	fmt.Fprintln(os.Stderr, "plugin: please sign in")
	klog.Flush()
	msg, at := logs.Last()
	restore()

	if got := terminal(); got != "" {
		t.Errorf("reached the terminal:\n%s", got)
	}
	if !strings.HasSuffix(msg, "pricing: throttled") || at.IsZero() {
		t.Errorf("last = %q at %v", msg, at)
	}
	data := readFile(t, path)
	for _, want := range []string{"watch failed: connection refused", "pricing: throttled", "plugin: please sign in"} {
		if !strings.Contains(data, want) {
			t.Errorf("log file lacks %q:\n%s", want, data)
		}
	}
}

// fix-unable-to-connect R2
func TestCaptureLogsWritesEachLineOnce(t *testing.T) {
	stderrToPipe(t)
	_, restore, path := capture(t)
	klog.Errorf("watch failed once")
	klog.Warningf("a warning once")
	klog.Flush()
	restore()
	data := readFile(t, path)
	for _, want := range []string{"watch failed once", "a warning once"} {
		if n := strings.Count(data, want); n != 1 {
			t.Errorf("%q is %d times in the log file:\n%s", want, n, data)
		}
	}
}

// klog and fd 2 share the file's offset: no line overwrites another.
// fix-unable-to-connect R1
func TestCaptureLogsInterleavesKlogAndStderr(t *testing.T) {
	stderrToPipe(t)
	_, restore, path := capture(t)
	var want []string
	for i := 0; i < 20; i++ {
		k, p := fmt.Sprintf("klog line %02d", i), fmt.Sprintf("plugin line %02d", i)
		klog.Errorf("%s", k)
		klog.Flush()
		fmt.Fprintln(os.Stderr, p)
		want = append(want, k, p)
	}
	restore()
	data := readFile(t, path)
	at := 0
	for _, w := range want {
		i := strings.Index(data[at:], w)
		if i < 0 {
			t.Fatalf("%q missing or out of order:\n%s", w, data)
		}
		at += i + len(w)
	}
}

// After restore klog and fd 2 reach the terminal again (Unchanged).
// fix-unable-to-connect R3
func TestUnchangedRestoreGivesStderrBack(t *testing.T) {
	terminal := stderrToPipe(t)
	_, restore, _ := capture(t)
	restore()
	restore() // a second call does nothing
	klog.Errorf("after restore")
	klog.Flush()
	fmt.Fprintln(os.Stderr, "direct after restore")
	got := terminal()
	if !strings.Contains(got, "after restore") || !strings.Contains(got, "direct after restore") {
		t.Errorf("terminal after restore:\n%s", got)
	}
}

// The terminal's saved descriptor is close-on-exec, so a credential plugin
// or az never inherits it (design D2). Other descriptors the test process
// opens meanwhile may come and go; only new ones are checked, and one of
// them must be the terminal (the pipe fd 2 pointed at).
// fix-unable-to-connect R1
func TestRedirectStderrSavesTheTerminalCloseOnExec(t *testing.T) {
	open := func() map[int]bool {
		fds := map[int]bool{}
		for fd := 3; fd < 1024; fd++ {
			if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err == nil {
				fds[fd] = true
			}
		}
		return fds
	}
	f, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stderrToPipe(t)
	var terminal unix.Stat_t
	if err := unix.Fstat(unix.Stderr, &terminal); err != nil {
		t.Fatal(err)
	}
	before := open()
	restore, err := redirectStderr(f)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	var saved bool
	for fd := range open() {
		if before[fd] {
			continue
		}
		flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
		if err != nil {
			continue // closed again meanwhile: not ours
		}
		var st unix.Stat_t
		if unix.Fstat(fd, &st) == nil && st.Dev == terminal.Dev && st.Ino == terminal.Ino {
			saved = true
		}
		if flags&unix.FD_CLOEXEC == 0 {
			t.Errorf("fd %d opened during redirectStderr is not close-on-exec (flags %d)", fd, flags)
		}
	}
	if !saved {
		t.Error("no new descriptor points at the terminal: the saved fd is missing")
	}
}
