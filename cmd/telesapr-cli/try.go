package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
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
}

// takes reports whether arg is one of the options.
func (cf *copyFlags) takes(arg string) bool {
	switch arg {
	case "--settings", "--as", "--report", "--save-as":
		return true
	}
	return false
}

// set gives the option arg its value.
func (cf *copyFlags) set(arg, value string) {
	switch arg {
	case "--settings":
		cf.settings = value
	case "--as":
		cf.as = value
	case "--report":
		cf.report = value
	case "--save-as":
		cf.saveAs = value
	}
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

// runTry runs the script in scriptFile on the copy in sketchFile as the
// AI connection runs one, writing each report of how far it is to
// stdout as a line of JSON and what came of it to the report file. Its
// status is a failure only when there is no report to read.
func runTry(ctx context.Context, cf copyFlags, set *agent.Settings, sketchFile, library, scriptFile string, stdout, stderr io.Writer) int {
	code, err := os.ReadFile(scriptFile)
	if err != nil {
		fmt.Fprintf(stderr, "Cannot read '%s': %v\n", scriptFile, err)
		return exitLoad
	}
	start := time.Now()
	// What the scripts print, and what the program has to say while
	// they run, is the report's: standard output is the progress's.
	out := &agent.Capture{}
	host, err := copySession(sketchFile, cf.as, set, out)
	if err != nil {
		fmt.Fprintf(stderr, "%s\n", capitalized(err.Error()))
		return exitLoad
	}
	loaded := time.Since(start)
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
	if set != nil && set.Guarded {
		files, done, err := agent.GuardFiles(sketchFolder(host), set.Folders, library)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitScript
		}
		defer done()
		opts.Files = files
	}
	engine, err := script.New(opts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitScript
	}
	tried, err := agent.NewSession(engine, out).TryHere(ctx, string(code), cf.saveAs, agent.ProgressWriter(stdout))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitScript
	}
	tried.LoadSeconds = math.Round(loaded.Seconds()*1000) / 1000
	data, err := json.Marshal(tried)
	if err == nil {
		err = os.WriteFile(cf.report, data, 0o600)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Cannot write the report: %v\n", err)
		return exitScript
	}
	return exitOK
}
