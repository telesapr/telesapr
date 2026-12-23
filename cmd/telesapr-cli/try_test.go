package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/script/agent"
)

// copyFile copies from to to.
func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeFile writes text to a file in dir, and returns its path.
func writeFile(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// linkedModel is a model that links an STL file beside it, copied to a
// folder of its own, and a copy of it alone in another folder, where
// its link isn't found.
func linkedModel(t *testing.T) (original, lone string) {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "tlspr", "golden", "group", "link_stl")
	orig, work := t.TempDir(), t.TempDir()
	original, lone = filepath.Join(orig, "model.tlspr"), filepath.Join(work, "copy.tlspr")
	copyFile(t, filepath.Join(src, "normal.tlspr"), original)
	copyFile(t, filepath.Join(src, "box.stl"), filepath.Join(orig, "box.stl"))
	copyFile(t, filepath.Join(src, "normal.tlspr"), lone)
	return original, lone
}

// run --as reads a copy as if it were at the original's place, so its
// links are found, and won't save over the original; --settings gives
// it the window's chord tolerance.
func TestRunAsCopy(t *testing.T) {
	t.Parallel()
	original, lone := linkedModel(t)
	dir := filepath.Dir(lone)
	settings := writeFile(t, dir, "settings.json", `{"chordTolPct": 0.05, "maxSegments": 30, "checkClosedContour": true}`)
	script := writeFile(t, dir, "s.go", `for _, g := range doc.Groups() { fmt.Println(g, g.Analyze().Triangles()) }
fmt.Println("tolerance", doc.Edit.ChordTolerance())
fmt.Println(doc.File.Save(`+strconvQuote(original)+`))
`)
	before, _ := os.ReadFile(original)
	status, stdout, stderr := runScripting(t, "", "run", "--settings", settings, "--as", original, lone, script)
	if status != exitOK {
		t.Fatalf("run --as: status %d, stderr %q", status, stderr)
	}
	for _, want := range []string{"g003-link-stl 12", "tolerance 0.05", "a copy is not saved over it"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("run --as printed %q, want %q in it", stdout, want)
		}
	}
	if after, _ := os.ReadFile(original); string(after) != string(before) {
		t.Error("the original was saved over")
	}
	// Without --as the link is not found.
	if status, _, stderr := runScripting(t, "", "run", lone, script); status != exitLoad || !strings.Contains(stderr, "box.stl") {
		t.Errorf("run without --as: status %d, stderr %q", status, stderr)
	}
}

// strconvQuote is s as a Go string literal.
func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// run --report runs a script as a try's child: progress on standard
// output a line of JSON at a time, and what came of it in the report,
// with the copy saved where --save-as says; a script that fails is a
// report too.
func TestRunReport(t *testing.T) {
	t.Parallel()
	original, lone := linkedModel(t)
	dir := filepath.Dir(lone)
	report, saved := filepath.Join(dir, "report.json"), filepath.Join(dir, "saved.tlspr")
	script := writeFile(t, dir, "s.go", `doc.Features.SketchIn(doc.Workplane("XY"), "top")
doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))
doc.Features.Extrude(5, "plate")
fmt.Println("made")`)
	status, stdout, stderr := runScripting(t, "", "run", "--as", original, "--report", report, "--save-as", saved, lone, script)
	if status != exitOK {
		t.Fatalf("run --report: status %d, stderr %q", status, stderr)
	}
	scan := bufio.NewScanner(strings.NewReader(stdout))
	lines := 0
	for scan.Scan() {
		var p agent.Progress
		if err := json.Unmarshal(scan.Bytes(), &p); err != nil {
			t.Errorf("a line of progress is %q: %v", scan.Text(), err)
		}
		lines++
	}
	if lines == 0 {
		t.Error("no progress was printed")
	}
	tr := readReport(t, report)
	if tr.Error != "" || tr.Output != "made\n" || tr.Regenerations == 0 || len(tr.Slowest) == 0 ||
		tr.SolidData == nil || tr.SavedAs != saved || tr.LoadSeconds <= 0 {
		t.Errorf("the report is %+v", tr)
	}
	if _, err := os.Stat(saved); err != nil {
		t.Errorf("the copy wasn't saved: %v", err)
	}

	bad := writeFile(t, dir, "bad.go", "nothing()")
	if status, _, stderr := runScripting(t, "", "run", "--as", original, "--report", report, lone, bad); status != exitOK {
		t.Fatalf("run --report of a script that fails: status %d, stderr %q", status, stderr)
	}
	if tr := readReport(t, report); !strings.Contains(tr.Error, "undefined: nothing") || tr.SolidData != nil {
		t.Errorf("the report of a script that fails is %+v", tr)
	}
}

// What loading the copy says is a try's too: a linked file missing is
// in what the child says when it can't load the copy, and a damaged
// file's report is at the start of the report's output.
func TestRunReportLoadMessages(t *testing.T) {
	t.Parallel()
	_, lone := linkedModel(t)
	dir := filepath.Dir(lone)
	report := filepath.Join(dir, "report.json")
	script := writeFile(t, dir, "s.go", `fmt.Println("ran")`)
	status, _, stderr := runScripting(t, "", "run", "--report", report, lone, script)
	if status != exitLoad || !strings.Contains(stderr, "box.stl") || !strings.Contains(stderr, "is not present") {
		t.Errorf("run --report of a copy whose link is missing: status %d, stderr %q", status, stderr)
	}

	damaged := filepath.Join(dir, "damaged.tlspr")
	copyFile(t, filepath.Join("..", "..", "testdata", "tlspr", "damaged", "group_missing_workplane.tlspr"), damaged)
	status, stdout, stderr := runScripting(t, "", "run", "--report", report, damaged, script)
	if status != exitOK {
		t.Fatalf("run --report of a damaged copy: status %d, stderr %q", status, stderr)
	}
	tr := readReport(t, report)
	if !strings.Contains(tr.Output, "is damaged") || !strings.HasSuffix(tr.Output, "ran\n") {
		t.Errorf("the report's output is %q", tr.Output)
	}
	if !strings.Contains(stdout, "is damaged") {
		t.Errorf("the progress didn't tell the damage: %q", stdout)
	}
}

// A try's script that fails is not taken back on the copy: the report
// lists the group in trouble it made, and counts no regeneration of
// taking it back.
func TestRunReportFailureKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	made := `doc.Features.SketchIn(doc.Workplane("XY"), "top")
doc.Sketch.Line(V(0, 0, 0), V(10, 0, 0))
doc.Sketch.Line(V(10, 0, 0), V(10, 10, 0))
doc.Features.Extrude(5, "plate")
`
	ends := writeFile(t, dir, "ends.go", made)
	fails := writeFile(t, dir, "fails.go", made+`panic("stopped here")`)
	if status, _, stderr := runScripting(t, "", "run", "--report", report, ends); status != exitOK {
		t.Fatalf("run --report: status %d, stderr %q", status, stderr)
	}
	whole := readReport(t, report)
	if status, _, stderr := runScripting(t, "", "run", "--report", report, fails); status != exitOK {
		t.Fatalf("run --report of a script that fails: status %d, stderr %q", status, stderr)
	}
	tr := readReport(t, report)
	if !strings.Contains(tr.Error, "stopped here") || tr.RolledBack {
		t.Errorf("the report of a script that fails is %+v", tr)
	}
	trouble := false
	for _, g := range tr.Groups {
		trouble = trouble || (g.Name == "plate" && strings.Contains(g.Problem, "not closed"))
	}
	if !trouble {
		t.Errorf("the plate's problem isn't in %+v", tr.Groups)
	}
	if tr.Regenerations != whole.Regenerations {
		t.Errorf("a script that fails had %d regenerations, the same that ends %d", tr.Regenerations, whole.Regenerations)
	}
}

// A try's child keeps its time limit itself, as when the program that
// started it is gone: a script that loops is stopped, and the report
// says so with what it printed.
func TestRunReportTimeout(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	loops := writeFile(t, dir, "loops.go", `fmt.Println("looping")
n := 0
for { n++ }`)
	// A process of its own, as the child is: one that doesn't stop
	// ends itself. The limit leaves the interpreter time to start under the
	// race detector.
	start := time.Now()
	cmd := exec.Command(os.Args[0], "run", "--report", report, "--timeout", "2s", loops)
	cmd.Env = append(os.Environ(), asCLI+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run --report --timeout: %v: %s", err, out)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the try took %s", took)
	}
	tr := readReport(t, report)
	if !tr.TimedOut || !strings.Contains(tr.Error, "time limit of 2s") || tr.Output != "looping\n" {
		t.Errorf("the report of a try past its time is %+v", tr)
	}
	for _, bad := range []string{"soon", "-1s"} {
		if status, _, stderr := runScripting(t, "", "run", "--report", report, "--timeout", bad, loops); status != exitUsage ||
			!strings.Contains(stderr, "--timeout needs a time") {
			t.Errorf("--timeout %s: status %d, stderr %q", bad, status, stderr)
		}
	}
	if status, _, stderr := runScripting(t, "", "run", "--timeout", "1s", loops); status != exitUsage ||
		!strings.Contains(stderr, "with --report") {
		t.Errorf("--timeout without --report: status %d, stderr %q", status, stderr)
	}
}

// readReport reads a try's report.
func readReport(t *testing.T, path string) agent.Tried {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tr agent.Tried
	if err := json.Unmarshal(data, &tr); err != nil {
		t.Fatal(err)
	}
	return tr
}

// A client's recorded conversation with try_script against a headless
// server, whose tries run this test binary as telesapr-cli: the copy
// has the drawing's unsaved changes and chord tolerance, a try leaves
// the drawing alone, a script that fails and one past its time are
// told, and save_as saves the copy.
func TestMCPTry(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join("..", "..", "testdata", "mcp", "try.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	// Not parallel: the child is this binary, made the command by the
	// environment it inherits, in the folder the test works in.
	t.Setenv(asCLI, "1")
	t.Chdir(t.TempDir())
	answers, status, stderr := converse(t, []string{"--headless"}, strings.Split(string(recorded), "\n"))
	if status != exitOK || stderr != "" {
		t.Fatalf("mcp --headless: status %d, stderr %q", status, stderr)
	}
	for id, a := range answers {
		if a.Error != nil {
			t.Errorf("request %d was answered with the error %q", id, a.Error.Message)
		}
		// The script that fails and the one past its time are the
		// deliberate errors.
		if want := id == 4 || id == 5; a.Result.IsError != want {
			t.Errorf("request %d: isError is %v:\n%s", id, a.Result.IsError, a.text())
		}
	}
	has := func(id int, want ...string) {
		t.Helper()
		got := answers[id].text()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("request %d: want %q in\n%s", id, w, got)
			}
		}
	}
	has(3, "the drawing itself was not changed", "0.05 disc", "regenerations", "slowest groups:", "solid: ", "Volume: ",
		"The copy was saved as ")
	has(4, "undefined: nothing")
	has(5, "stopped after")
	has(6, "value: 2\n")
	if strings.Contains(answers[6].text(), "changed in TeleSAPR") {
		t.Errorf("a try was taken for a change of the drawing:\n%s", answers[6].text())
	}
	if _, err := os.Stat("tried.tlspr"); err != nil {
		t.Errorf("the copy wasn't saved: %v", err)
	}
}

// --set fills the form of a script run with --report as without; a
// value it doesn't take runs nothing and writes no report.
func TestRunReportForm(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	report := filepath.Join(dir, "report.json")
	script := writeFile(t, dir, "s.go", "var form = Form{Fields: []Field{{Name: \"r\", Value: 5.0}}}\nfmt.Println(\"r is\", form.Float(\"r\"))\n")
	for _, bad := range []string{"r=big", "q=1"} {
		status, _, stderr := runScripting(t, "", "run", "--set", bad, "--report", report, script)
		if _, err := os.Stat(report); status != exitScript || stderr == "" || err == nil {
			t.Errorf("run --set %s --report: status %d, stderr %q, a report %t", bad, status, stderr, err == nil)
		}
	}
	if status, _, stderr := runScripting(t, "", "run", "--set", "r=7.5", "--report", report, script); status != exitOK {
		t.Fatalf("run --set --report: status %d, stderr %q", status, stderr)
	}
	if tr := readReport(t, report); tr.Error != "" || !strings.Contains(tr.Output, "r is 7.5") {
		t.Errorf("the report is %+v", tr)
	}
}
