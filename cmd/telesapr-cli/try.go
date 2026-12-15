package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/agent"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/ui"
)

// This file is run's side of a try of a script on a copy of the drawing
// (agent.Session.Try, the MCP tool try_script): the window, or mcp
// --headless, writes the drawing and its settings to a temporary folder
// and starts run with --settings, --as and --report on them.

// copyFlags are run's options for a copy of a drawing.
type copyFlags struct {
	// settings is the JSON file of an agent.Settings, as the file the
	// sketch is a copy of, report the file a try reports to and saveAs
	// where it saves the copy.
	settings, as, report, saveAs string
	// timeout, if not 0, stops the try after so long: the child's own
	// limit, which holds when the program that started it is gone.
	timeout time.Duration
}

// takes reports whether arg is one of the options.
func (cf *copyFlags) takes(arg string) bool {
	switch arg {
	case "--settings", "--as", "--report", "--save-as", "--timeout":
		return true
	}
	return false
}

// set gives the option arg its value.
func (cf *copyFlags) set(arg, value string) error {
	switch arg {
	case "--timeout":
		d, err := time.ParseDuration(value)
		if err != nil || d <= 0 {
			return fmt.Errorf("--timeout needs a time, as 30s or 5m, not %q", value)
		}
		cf.timeout = d
	case "--settings":
		cf.settings = value
	case "--as":
		cf.as = value
	case "--report":
		cf.report = value
	case "--save-as":
		cf.saveAs = value
	}
	return nil
}

// readSettings reads the settings file, nil for none.
func (cf *copyFlags) readSettings() (*agent.Settings, error) {
	if cf.settings == "" {
		return nil, nil
	}
	data, err := os.ReadFile(cf.settings)
	if err != nil {
		return nil, fmt.Errorf("reading the settings: %w", err)
	}
	var set agent.Settings
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, fmt.Errorf("reading the settings %s: %w", cf.settings, err)
	}
	return &set, nil
}

// applySettings gives the application the settings, as Configuration
// sets them.
func applySettings(host *ui.ScriptHost, set *agent.Settings) {
	if set.ChordTolPct > 0 {
		host.SetChordTolerance(set.ChordTolPct)
	}
	if set.MaxSegments > 0 {
		host.SetMaxSegments(set.MaxSegments)
	}
	host.SetCheckClosedContour(set.CheckClosedContour)
	if set.Export != nil {
		host.SetExportOptions(*set.Export)
	}
}

// runTry runs the script in scriptFile, its form given the values form,
// on the copy in sketchFile as the AI connection runs one, writing each report of how far it is to
// stdout as a line of JSON and what came of it to the report file. Its
// status is a failure only when there is no report to read.
func runTry(ctx context.Context, cf copyFlags, set *agent.Settings, sketchFile, library, scriptFile string, form map[string]string, stdout, stderr io.Writer) int {
	agent.GoFirst()
	src, err := os.ReadFile(scriptFile)
	if err != nil {
		fmt.Fprintf(stderr, "Cannot read '%s': %v\n", scriptFile, err)
		return exitLoad
	}
	code, err := script.ApplyForm(string(src), form)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", scriptFile, err)
		return exitScript
	}
	start := time.Now()
	rep := &tryReport{path: cf.report}
	ctx, unlimit := limitTry(ctx, cf.timeout, rep)
	defer unlimit()
	// What the scripts print, and what the program has to say while
	// they run, is the report's: standard output is the progress's.
	// What loading the copy has to say, of a linked file missing or a
	// damaged file, is kept for the report: the script's run starts
	// the capture again.
	out := &agent.Capture{}
	out.Start()
	host, err := copySession(sketchFile, cf.as, set, out)
	said := out.Stop()
	if err != nil {
		fmt.Fprintf(stderr, "%s%s\n", said, capitalized(err.Error()))
		return exitLoad
	}
	loaded := time.Since(start)
	progress := agent.ProgressWriter(stdout)
	if said != "" {
		// Told as progress too, for a try stopped before its report.
		progress(agent.Progress{Message: strings.TrimSpace(said), Output: said})
	}
	engine, done, err := tryEngine(host, set, library, out)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitScript
	}
	defer done()
	tried, err := agent.NewSession(engine, out).TryHere(ctx, code, cf.saveAs, progress)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitScript
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		tried.Error, tried.TimedOut = timedOut(cf.timeout), true
	}
	tried.Output = said + tried.Output
	tried.LoadSeconds = math.Round(loaded.Seconds()*1000) / 1000
	if err := rep.write(tried); err != nil {
		fmt.Fprintf(stderr, "Cannot write the report: %v\n", err)
		return exitScript
	}
	return exitOK
}

// limitTry is ctx ended after timeout, if not 0, with the program ended
// a grace after that, its report written; unlimit stops both.
func limitTry(ctx context.Context, timeout time.Duration, rep *tryReport) (limited context.Context, unlimit func()) {
	if timeout <= 0 {
		return ctx, func() {}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	// The context stops a script at its next statement, but not a
	// statement that runs on, a long Boolean, nor the copy's load: a
	// while after the limit the child ends itself, as the program that
	// started it would have killed it, had it been there to.
	end := time.AfterFunc(timeout+agent.TryGrace(timeout), func() {
		_ = rep.write(agent.Tried{Result: agent.Result{Error: timedOut(timeout)}, TimedOut: true})
		os.Exit(exitScript)
	})
	return ctx, func() {
		end.Stop()
		cancel()
	}
}

// tryEngine is the engine a try's script runs in on the copy host, with
// what it prints captured in out and its files guarded where set says;
// done removes the guard's folder.
func tryEngine(host *ui.ScriptHost, set *agent.Settings, library string, out *agent.Capture) (e *script.Engine, done func(), err error) {
	opts := script.Options{
		Host:    host,
		Stdout:  out,
		Stderr:  out,
		Library: library,
		Open:    func(path string) (api.Host, error) { return scriptSession(path, out) },
		New: func() api.Host {
			h, _ := scriptSession("", out)
			return h
		},
	}
	done = func() {}
	if set != nil && set.Guarded {
		if opts.Files, done, err = agent.GuardFiles(sketchFolder(host), set.Folders, library); err != nil {
			return nil, nil, err
		}
	}
	if e, err = script.New(opts); err != nil {
		done()
		return nil, nil, err
	}
	return e, done, nil
}

// timedOut is the error of a try stopped at its time limit d, as the
// program that started it says it.
func timedOut(d time.Duration) string {
	return fmt.Sprintf("the try was stopped at its time limit of %s", d)
}

// tryReport writes a try's report, once: the try's end and its time
// limit's may both come.
type tryReport struct {
	path    string
	mu      sync.Mutex
	written bool
}

// write writes tr to the report's file, unless a report was written.
func (r *tryReport) write(tr agent.Tried) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.written {
		return nil
	}
	r.written = true
	data, err := json.Marshal(tr)
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, data, 0o600)
}
