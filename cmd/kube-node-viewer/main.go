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

// Modified by the kube-node-viewer authors, 2026.

package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/staffops/kube-node-viewer/pkg/model"
	"github.com/staffops/kube-node-viewer/pkg/state"
)

//go:generate cp -r ../../ATTRIBUTION.md ./
//go:embed ATTRIBUTION.md
var attribution string

func main() {
	flags, err := ParseFlags()
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		log.Fatalf("cannot parse flags: %v", err)
	}

	if flags.ShowAttribution {
		fmt.Println(attribution)
		os.Exit(0)
	}

	if flags.Version {
		info, ok := debug.ReadBuildInfo()
		version, commit := resolveVersion(version, commit, info, ok)
		fmt.Printf("kube-node-viewer version %s\n", version)
		fmt.Printf("commit: %s\n", commit)
		fmt.Printf("built at: %s\n", date)
		fmt.Printf("built by: %s\n", builtBy)
		os.Exit(0)
	}

	style, err := model.ParseStyle(flags.Style)
	if err != nil {
		log.Fatalf("creating style, %s", err)
	}
	nodeSelector, err := labels.Parse(flags.NodeSelector)
	if err != nil {
		log.Fatalf("parsing node selector: %s", err)
	}
	// a bad state file is reported here, before the TUI takes the screen
	states := state.Load(state.DefaultPath(homeDir), os.Stderr)
	// a failed save is told in the footer once the TUI runs
	var running atomic.Pointer[tea.Program]
	saver := state.NewSaver(states, stateSaveDelay, func(err error) {
		if p := running.Load(); p != nil {
			go p.Send(model.NoticeMsg{Text: "view state not saved: " + err.Error()})
		}
	})
	defer saver.Close()

	recOpts, err := recommendOptions(flags.Config)
	if err != nil {
		log.Fatalf("config file: %s", err)
	}

	settings, err := loadSettings(settingsPath(homeDir), flags.Explicit)
	if err != nil {
		log.Fatalf("%s", err)
	}

	m := model.NewUIModel(style)
	m.DisablePricing = flags.DisablePricing
	m.SetRecommendOptions(recOpts)
	m.SetLabelPolicy(settings.policy)
	// The program exists before the watches start: Send blocks until it runs.
	program := tea.NewProgram(m, tea.WithAltScreen())
	running.Store(program)
	// from here client-go, credential plugins and pricing write to a file,
	// not the terminal the TUI is about to own, and the header shows the
	// latest line; the first connection is built inside the capture, and
	// the deferred restore runs after the deferred conn.Close below
	// (fix-unable-to-connect R3)
	logFile := filepath.Join(filepath.Dir(state.DefaultPath(homeDir)), "kube-node-viewer.log")
	logs, restoreLogs := captureLogs(logFile)
	defer restoreLogs()
	conn := &sessions{
		flags:        flags,
		nodeSelector: nodeSelector,
		states:       states,
		saver:        saver,
		program:      program,
		explicit:     flags.Explicit,
		starts:       newStartViews(settings.defaultView, settings.lastView),
	}
	defer conn.Close()
	first, err := conn.Switch(flags.Context)
	if err != nil {
		restoreLogs()
		log.Fatalf("connecting: %s", err)
	}
	m.Connect(first)
	// the context lists in effect, before SetFleet reads the saved choice
	// (context-visibility D3)
	contexts, listsOff := effectivePolicy(first.Info.Context, settings.contexts)
	conn.contexts = contexts
	if listsOff {
		m.SetContextListsOff()
		// Send blocks until the program runs
		go program.Send(model.NoticeMsg{Text: "contexts.allow/deny not applied: the context on screen is hidden by them"})
	}
	m.SetSwitcher(conn)
	conn.fleet = newFleet(conn.memberConnect, program.Send, conn.fleetContexts, conn.visitPricing)
	conn.fleet.podsOnConnect = settings.clusterPods != clusterPodsUnfolded
	m.SetFleet(conn.fleet, fleetStore{states, saver, contexts})
	m.SetViews(combinedViews{config: settings.views, state: namedViews{states, saver}})
	m.SetExportFallback(filepath.Dir(state.DefaultPath(homeDir)))

	m.SetIssues(logs.Last, logFile)
	_, err = program.Run()
	// the watches and az stop before the terminal gets fd 2 back
	conn.Close()
	restoreLogs()
	if err != nil {
		saver.Close()
		log.Fatalf("error running tea: %s", err)
	}
}

// stateSaveDelay batches view changes made in quick succession into one write.
const stateSaveDelay = 500 * time.Millisecond

// changeInterval is the most often cluster changes redraw the screen.
const changeInterval = 100 * time.Millisecond

// labelFilter is a --group-by value: 'label' or 'label=a,b,c'.
type labelFilter struct {
	label  string
	values []string
}

func parseLabelFilter(s string) (labelFilter, error) {
	label, rawValues, _ := strings.Cut(s, "=")
	filter := labelFilter{label: strings.TrimSpace(label)}
	if filter.label == "" {
		return labelFilter{}, fmt.Errorf("parsing %q: no label name given", s)
	}
	for _, v := range strings.Split(rawValues, ",") {
		if v = strings.TrimSpace(v); v != "" {
			filter.values = append(filter.values, v)
		}
	}
	return filter, nil
}

// namedViews reads named views from the state file and saves them through the
// background writer (views-and-export R2).
type namedViews struct {
	store *state.Store
	saver *state.Saver
}

func (v namedViews) ViewNames() []string                      { return v.store.ViewNames() }
func (v namedViews) View(name string) (model.ViewState, bool) { return v.store.View(name) }
func (v namedViews) SaveView(name string, s model.ViewState)  { v.saver.SaveView(name, s) }
func (v namedViews) DeleteView(name string)                   { v.saver.DeleteView(name) }

// fleetStore keeps the Clusters screen's choice in the state file
// (clusters-screen R8, R14).
// The contexts the lists hide are left out of what the model gets and kept
// in the file on save (context-visibility R7, D4).
type fleetStore struct {
	store    *state.Store
	saver    *state.Saver
	contexts model.LabelPolicy
}

func (f fleetStore) Fleet() ([]string, string, bool) {
	chosen, cloud, ok := f.store.Fleet()
	shown := chosen[:0]
	for _, c := range chosen {
		if f.contexts.Shows(c) {
			shown = append(shown, c)
		}
	}
	return shown, cloud, ok
}

func (f fleetStore) SaveFleet(contexts []string, cloud string) {
	saved, _, _ := f.store.Fleet()
	out := slices.Clone(contexts)
	for _, c := range saved {
		if !f.contexts.Shows(c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	f.saver.SaveFleet(out, cloud)
}
