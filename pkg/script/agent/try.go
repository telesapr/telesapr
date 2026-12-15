package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// This file tries a script on a copy of the drawing, to find what it
// costs and whether its Booleans hold before it is run on the drawing
// itself. The copy is the drawing as it is in memory, unsaved changes
// and all, with the settings it is regenerated with; it is written to
// a temporary folder and a child telesapr-cli run works on it
// (doc/dev-notes/mcp.md, "Trying a script on a copy"). A child, and not
// a second engine here, so that a time limit can stop a script that
// loops, and one that exhausts memory takes down the child, not the
// window (GoFirst).

// Trying is what Try tries.
type Trying struct {
	// Code is the script, Go statements or a whole program, as Run
	// takes it.
	Code string `json:"code"`
	// Timeout stops the try after so long; DefaultTryTimeout for 0, and
	// at most MaxTryTimeout.
	Timeout time.Duration `json:"timeout,omitempty"`
	// SaveAs, if not "", is a .tlspr file the copy is saved to after
	// the script ran to its end, instead of being thrown away. A
	// relative path is taken from the directory the program with the
	// drawing works in; the script's guard, if it has one, guards it.
	SaveAs string `json:"saveAs,omitempty"`
}

// The time a try may take.
const (
	DefaultTryTimeout = 5 * time.Minute
	MaxTryTimeout     = time.Hour
)

// TryGrace is how long past its time limit d a try's child, given the
// limit (run --timeout), may take to stop and report before it ends
// itself; the program that started it kills it twice as long past. A
// tenth of the limit, at least 1 s, for the state of the copy read
// after a script stopped, and at most 5 s.
func TryGrace(d time.Duration) time.Duration {
	return min(5*time.Second, max(time.Second, d/10))
}

// Tried is what came of a try: what Run would have returned, had the
// script run on the drawing, and what it cost.
type Tried struct {
	// Result is as Run gives it, of the copy, but RolledBack is never
	// set: the copy is thrown away, and so what a script that failed
	// changed is kept, and Status and Groups tell of it.
	Result
	// LoadSeconds is how long the child took to read the copy and
	// regenerate it, ScriptSeconds how long the script ran, and
	// WallSeconds the whole try, the child started and waited for.
	LoadSeconds   float64 `json:"loadSeconds"`
	ScriptSeconds float64 `json:"scriptSeconds"`
	WallSeconds   float64 `json:"wallSeconds"`
	// Regenerations is how many times the script had the model
	// regenerated.
	Regenerations int `json:"regenerations"`
	// Slowest are the groups that took longest while the script ran,
	// the slowest first, at most MostSlowest of them.
	Slowest []GroupTime `json:"slowest,omitempty"`
	// Solid is the solid at the active group after the script, as
	// Measure says it: soundness, volume, bounds; and SolidData the
	// same as data. Neither is there when the script failed.
	Solid     string       `json:"solid,omitempty"`
	SolidData *Measurement `json:"solidData,omitempty"`
	// SavedAs is the absolute path the copy was saved to, for SaveAs.
	SavedAs string `json:"savedAs,omitempty"`
	// SaveError is why the copy couldn't be saved, for SaveAs.
	SaveError string `json:"saveError,omitempty"`
	// TimedOut is whether the try was stopped at its time limit.
	TimedOut bool `json:"timedOut,omitempty"`
}

// GroupTime is what a group took while a script ran, summed over the
// regenerations, as telesapr-cli --profile reports it.
type GroupTime struct {
	// Group is the group's name, as Doc.Group takes it.
	Group string `json:"group"`
	// Seconds is the sum of solving, making loops and building the
	// solid; SolveSeconds and SolidSeconds are the first and the last.
	Seconds      float64 `json:"seconds"`
	SolveSeconds float64 `json:"solveSeconds"`
	SolidSeconds float64 `json:"solidSeconds"`
	// Solves and Solids count how many times it was solved and its
	// solid built.
	Solves int `json:"solves"`
	Solids int `json:"solids"`
}

// MostSlowest is how many of the slowest groups a try lists.
const MostSlowest = 5

// Settings are what a copy of a drawing is regenerated and scripted
// with besides its file: the application's settings, which a .tlspr
// file does not hold. telesapr-cli run --settings reads them, as JSON.
type Settings struct {
	// ChordTolPct is the chord tolerance in percent of the model's
	// size, MaxSegments the most pieces of a curve, and
	// CheckClosedContour whether loops are checked for crossing
	// themselves, as Configuration sets them.
	ChordTolPct        float64 `json:"chordTolPct"`
	MaxSegments        int     `json:"maxSegments"`
	CheckClosedContour bool    `json:"checkClosedContour"`
	// Export are the export settings.
	Export *api.ExportOptions `json:"export,omitempty"`
	// Library is the script library, "" for none.
	Library string `json:"library,omitempty"`
	// Guarded has the script's files guarded (GuardFiles), to the
	// drawing's folder, Folders and a temporary folder of its own.
	Guarded bool     `json:"guarded,omitempty"`
	Folders []string `json:"folders,omitempty"`
}

// Child is the telesapr-cli a try starts.
type Child struct {
	// Path is the program; "" for telesapr-cli beside this program,
	// or else on the PATH.
	Path string
	// Env is added to the environment the program inherits.
	Env []string
}

// cliName is telesapr-cli's file name here.
func cliName() string {
	if runtime.GOOS == "windows" {
		return "telesapr-cli.exe"
	}
	return "telesapr-cli"
}

// path is the program to start.
func (c Child) path() (string, error) {
	if c.Path != "" {
		return c.Path, nil
	}
	if runtime.GOOS == "js" {
		return "", errors.New("a try starts telesapr-cli, which a browser can't; use run_script")
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), cliName())
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside, nil
		}
	}
	p, err := exec.LookPath(cliName())
	if err != nil {
		return "", fmt.Errorf("finding %s, which a try runs, beside this program or on the PATH: %w", cliName(), err)
	}
	return p, nil
}

// SetChild has the session's tries start c.
func (s *Session) SetChild(c Child) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.child = c
}

// CanTry is why the session's tries can't be made, nil where they can:
// a browser's page starts no telesapr-cli, and one may not be found.
func (s *Session) CanTry() error {
	s.mu.Lock()
	c := s.child
	s.mu.Unlock()
	p, err := c.path()
	if err != nil {
		return err
	}
	if _, err := exec.LookPath(p); err != nil {
		return fmt.Errorf("finding %s, which a try runs: %w", p, err)
	}
	return nil
}

// drawingCopy is a drawing as a try takes it.
type drawingCopy struct {
	data     []byte
	as       string
	settings Settings
}

// snapshot is the session's drawing as it is now, with its settings,
// read on the goroutine that owns the sketch.
func (s *Session) snapshot() (c drawingCopy, err error) {
	h := s.engine.Host()
	err = try(func() {
		h.Run(func() {
			sk := h.Sketch()
			c.data = tlspr.Encode(sk, tlspr.Options{})
			if n, ok := h.(api.FileNamer); ok {
				c.as = n.FileName()
			}
			o := h.ExportOptions()
			c.settings = Settings{ChordTolPct: sk.ChordTolPct, MaxSegments: sk.MaxSegments,
				CheckClosedContour: sk.CheckClosedContour, Export: &o}
		})
	})
	if err != nil {
		return drawingCopy{}, fmt.Errorf("copying the drawing: %w", err)
	}
	c.settings.Library = s.engine.Library()
	if f := s.engine.Files(); f != nil {
		// The drawing's folder as it is now: the copy's is another, and
		// a new drawing's is the working directory, which a guard
		// given no folder of its own may not have.
		c.settings.Guarded = true
		c.settings.Folders = slices.Clone(f.Write)
		if f.Folder != nil {
			if dir := f.Folder(); dir != "" {
				c.settings.Folders = append(c.settings.Folders, dir)
			}
		}
	}
	return c, nil
}

// Try runs code on a copy of the drawing in a child telesapr-cli, with
// the drawing's settings, and says what came of it and what it cost;
// the drawing, its undo and its revision are left alone. report, if not
// nil, is told how far the script is, as RunWithProgress tells it; a
// report that doesn't return is left behind when the try is over. One
// try runs at a time in a session; another waits for it. The error is
// of a try that couldn't be made at all; a script that failed, ran out
// of time or was stopped is a Tried.
func (s *Session) Try(ctx context.Context, t Trying, report func(Progress)) (Tried, error) {
	return s.TryCopied(ctx, t, nil, report)
}

// TryCopied is Try that calls copied, if not nil, once the drawing is
// copied, or once it is clear it won't be: a caller that holds off
// changes to the drawing, so that the copy isn't of one half changed,
// lets them go there, before the try runs. The copy is the drawing as
// it is when the try is asked for, also of a try that waits for
// another.
func (s *Session) TryCopied(ctx context.Context, t Trying, copied func(), report func(Progress)) (Tried, error) {
	release := sync.OnceFunc(func() {
		if copied != nil {
			copied()
		}
	})
	defer release()
	if strings.TrimSpace(t.Code) == "" {
		return Tried{}, errors.New("no code to try")
	}
	switch {
	case t.Timeout <= 0:
		t.Timeout = DefaultTryTimeout
	case t.Timeout > MaxTryTimeout:
		t.Timeout = MaxTryTimeout
	}
	if t.SaveAs != "" {
		abs, err := filepath.Abs(t.SaveAs)
		if err != nil {
			return Tried{}, fmt.Errorf("saving the copy as %s: %w", t.SaveAs, err)
		}
		t.SaveAs = abs
	}

	s.mu.Lock()
	end := s.track(ctx, false)
	c, err := s.snapshot()
	child := s.child
	s.mu.Unlock()
	release()
	defer end()
	if err != nil {
		return Tried{}, err
	}
	select {
	case s.tries <- struct{}{}:
		defer func() { <-s.tries }()
	case <-ctx.Done():
		return Tried{Result: Result{Error: "the try was stopped before it began"}}, nil
	}
	return runChild(ctx, child, c, t, report)
}

// tryPatience is how long a try that is over waits for what it doesn't
// control: the child's output held open, and a report its caller is
// still taking.
const tryPatience = 2 * time.Second

// The files of a try, in its temporary folder.
const (
	tryCopy     = "copy.tlspr"
	trySettings = "settings.json"
	tryScript   = "try.go"
	tryReport   = "report.json"
)

// runChild writes the copy, its settings and the script to a temporary
// folder, runs the child on them and reads its report.
func runChild(ctx context.Context, child Child, c drawingCopy, t Trying, report func(Progress)) (Tried, error) {
	program, err := child.path()
	if err != nil {
		return Tried{}, err
	}
	dir, err := os.MkdirTemp("", "telesapr-try-")
	if err != nil {
		return Tried{}, fmt.Errorf("making the try's folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	args, err := writeTry(dir, c, t)
	if err != nil {
		return Tried{}, err
	}

	// The child keeps the time limit itself, and reports what it did
	// by then; it is killed only if it doesn't stop, and dies with
	// this program where the system can say so (runProcess).
	runCtx, cancel := context.WithTimeout(ctx, t.Timeout+2*TryGrace(t.Timeout))
	defer cancel()
	cmd := exec.CommandContext(runCtx, program, args...)
	// What the child puts in temporary folders, its guard's own among
	// them, goes in the try's, and so is removed with it even when the
	// child is killed.
	temp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(temp, 0o700); err != nil {
		return Tried{}, fmt.Errorf("making the try's folder: %w", err)
	}
	cmd.Env = append(os.Environ(), "TMPDIR="+temp, "TMP="+temp, "TEMP="+temp)
	cmd.Env = append(cmd.Env, child.Env...)
	lines := newProgressLines(report)
	stderr := &tailBuffer{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = lines, stderr
	// The copying of the child's output ends this long after the child
	// is killed, even if something it started holds the pipes.
	cmd.WaitDelay = tryPatience

	start := time.Now()
	runErr := runProcess(cmd)
	wall := g3(time.Since(start).Seconds())
	lines.end()

	switch {
	case ctx.Err() != nil:
		return Tried{Result: Result{Output: lines.output(), Error: "the try was stopped"}, WallSeconds: wall}, nil
	case runCtx.Err() != nil:
		return Tried{Result: Result{Output: lines.output(),
			Error: fmt.Sprintf("the try was stopped at its time limit of %s", t.Timeout)},
			WallSeconds: wall, TimedOut: true}, nil
	}
	out, err := readTried(dir, runErr, stderr.String())
	if err != nil {
		return Tried{}, err
	}
	out.WallSeconds = wall
	return out, nil
}

// writeTry writes the copy, its settings and the script of t to the
// try's folder dir, and gives the child's arguments.
func writeTry(dir string, c drawingCopy, t Trying) ([]string, error) {
	settings, err := json.Marshal(c.settings)
	if err != nil {
		return nil, fmt.Errorf("writing the settings: %w", err)
	}
	for name, data := range map[string][]byte{tryCopy: c.data, trySettings: settings, tryScript: []byte(t.Code)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			return nil, fmt.Errorf("writing the try's %s: %w", name, err)
		}
	}
	args := []string{"run", "--settings", filepath.Join(dir, trySettings), "--report", filepath.Join(dir, tryReport),
		"--timeout", t.Timeout.String()}
	if c.as != "" {
		args = append(args, "--as", c.as)
	}
	if t.SaveAs != "" {
		args = append(args, "--save-as", t.SaveAs)
	}
	return append(args, filepath.Join(dir, tryCopy), filepath.Join(dir, tryScript)), nil
}

// readTried reads the report the child left in the try's folder dir; an
// error where it left none, with why the child ended, runErr, and what
// it said on standard error.
func readTried(dir string, runErr error, stderr string) (Tried, error) {
	var out Tried
	data, err := os.ReadFile(filepath.Join(dir, tryReport))
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err == nil {
		return out, nil
	}
	if runErr != nil {
		err = runErr
	}
	if msg := strings.TrimSpace(stderr); msg != "" {
		return Tried{}, fmt.Errorf("trying the script: %w: %s", err, msg)
	}
	return Tried{}, fmt.Errorf("trying the script: %w", err)
}

// progressLines reads the child's standard output, a Progress as JSON
// on each line, and passes each on to report, until end. What the
// script printed is kept too, for a try that has no report at its end.
// The reports go by a pacer, which Write doesn't wait for: one that is
// stuck, as on a socket whose other end stopped reading, would hold up
// the copying of the child's output, and that the wait for the child,
// whatever its WaitDelay.
type progressLines struct {
	// reports, if not nil, passes on the reports. The child paces them.
	reports *pacer

	mu      sync.Mutex
	partial []byte
	printed strings.Builder
}

// newProgressLines passes the child's reports to report, if not nil.
func newProgressLines(report func(Progress)) *progressLines {
	p := &progressLines{}
	if report != nil {
		p.reports = newPacer(report, 0)
	}
	return p
}

func (p *progressLines) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.partial = append(p.partial, b...)
	for {
		i := bytes.IndexByte(p.partial, '\n')
		if i < 0 {
			break
		}
		var pr Progress
		if json.Unmarshal(p.partial[:i], &pr) == nil {
			p.printed.WriteString(pr.Output)
			if p.reports != nil {
				p.reports.add(pr)
			}
		}
		p.partial = p.partial[i+1:]
	}
	return len(b), nil
}

// end stops the reports: the try returns.
func (p *progressLines) end() {
	if p.reports != nil {
		p.reports.closeWithin(tryPatience)
	}
}

// output is what the script printed, as the reports told it.
func (p *progressLines) output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.printed.String()
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	mu  sync.Mutex
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.max; over > 0 {
		b.buf = b.buf[over:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

// ProgressWriter is what a try's child writes its reports with: each a
// line of JSON on w, which Try reads back.
func ProgressWriter(w io.Writer) func(Progress) {
	var mu sync.Mutex
	enc := json.NewEncoder(w)
	return func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(p)
	}
}
