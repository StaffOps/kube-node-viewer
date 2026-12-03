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
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"k8s.io/klog/v2"

	"github.com/staffops/kube-node-viewer/pkg/model"
)

// errorLog takes what client-go (klog) and the standard logger print while
// the TUI owns the terminal, where it would scramble the screen. It writes it
// to a file and keeps the last line for the header.
type errorLog struct {
	mu   sync.Mutex
	out  io.Writer
	last string
	at   time.Time
}

func (l *errorLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.out != nil {
		_, _ = l.out.Write(p)
	}
	line := lastLine(string(p))
	if text, ok := strings.CutPrefix(line, model.ResolvedPrefix); ok {
		// a resolution: clear the kept error it names, never keep it
		// (fix-azure-retry R3); text must end at the end or at a comma, so
		// "eastus" does not resolve "eastus2"
		if text != "" && (l.last == text || strings.HasPrefix(l.last, text+",")) {
			l.last, l.at = "", time.Time{}
		}
		return len(p), nil
	}
	if line != "" {
		l.last, l.at = line, time.Now()
	}
	return len(p), nil
}

// Last is the last line logged and when, for the header.
func (l *errorLog) Last() (string, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last, l.at
}

// stdLogTime is the date and time the standard logger puts first.
var stdLogTime = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(\.\d+)? `)

// lastLine is the last non-empty line, without klog's header (severity,
// timestamp, pid, file:line) or the standard logger's date and time when it
// has one (fix-azure-retry R4).
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if i := strings.Index(line, "] "); i > 0 && len(line) > 0 && strings.ContainsRune("IWEF", rune(line[0])) {
		line = line[i+2:]
	}
	return stdLogTime.ReplaceAllString(line, "")
}

// captureLogs sends klog, the standard logger and the process's standard
// error to path (truncated) and to the returned errorLog, until restore is
// called (fix-unable-to-connect R1, R2). klog copies lines at or above its
// stderrthreshold to stderr even when it logs elsewhere, and writes an ERROR
// line once per severity at and below it; both are turned off. fd 2 is
// pointed at the same file, so credential plugins and runtime messages land
// there too, sharing the file's offset (design D2). If the file can't be
// opened, lines are only kept for the header and fd 2 goes to the null
// device. restore may be called more than once.
func captureLogs(path string) (l *errorLog, restore func()) {
	l = &errorLog{}
	var f *os.File
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
		f, _ = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o600)
	}
	if f != nil {
		l.out = f
	}
	flags := klogFlags()
	_ = flags.Set("stderrthreshold", "FATAL")
	_ = flags.Set("one_output", "true")
	klog.LogToStderr(false)
	klog.SetOutput(l)
	stdOut := log.Writer()
	log.SetOutput(l)

	target := f
	if target == nil {
		// no log file: stderr goes nowhere rather than over the TUI; if even
		// the null device can't be opened, fd 2 stays the terminal (nothing
		// to log it to)
		target, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	}
	var restoreStderr func()
	if target != nil {
		restoreStderr, _ = redirectStderr(target)
	}
	var once sync.Once
	return l, func() {
		once.Do(func() {
			klog.Flush()
			if restoreStderr != nil {
				restoreStderr()
			}
			klog.SetOutput(os.Stderr)
			klog.LogToStderr(true)
			// stderrthreshold and one_output stay set: watches may still be
			// logging while the program exits, and with logtostderr on
			// neither has any effect
			log.SetOutput(stdOut)
			if target != nil {
				_ = target.Close()
			}
		})
	}
}

// klogFlags gives klog's flags in a set of their own: the values are klog's
// globals, so setting them here changes klog, without touching the
// program's command line.
func klogFlags() *flag.FlagSet {
	fs := flag.NewFlagSet("klog", flag.ContinueOnError)
	klog.InitFlags(fs)
	return fs
}
