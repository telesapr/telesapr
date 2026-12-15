package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/script"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// asChild is the environment variable that makes the test binary a
// stand-in for telesapr-cli run --report (fakeChild), doing what its
// value names.
const asChild = "TELESAPR_TEST_TRY_CHILD"

func TestMain(m *testing.M) {
	if mode := os.Getenv(asChild); mode != "" {
		os.Exit(fakeChild(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeChild is a try's child that tells, in its report's output, what
// it was given: "report" says so, "sleep" never ends, "fail" fails
// before writing a report, and "oom" prints the score the out-of-memory
// killer goes by after GoFirst (Linux).
func fakeChild(mode string, args []string) int {
	switch mode {
	case "sleep":
		fmt.Println(`{"message":"started","output":"started\n"}`)
		time.Sleep(time.Hour)
		return 0
	case "fail":
		fmt.Fprintln(os.Stderr, "Cannot load 'copy.tlspr': broken")
		return 2
	case "oom":
		GoFirst()
		score, err := os.ReadFile("/proc/self/oom_score_adj")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Print(string(score))
		return 0
	}
	flags := map[string]string{}
	var files []string
	for i := 1; i < len(args); i++ {
		if strings.HasPrefix(args[i], "--") {
			flags[args[i]] = args[i+1]
			i++
			continue
		}
		files = append(files, args[i])
	}
	var set Settings
	data, err := os.ReadFile(flags["--settings"])
	if err == nil {
		err = json.Unmarshal(data, &set)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	doc, err := tlspr.LoadFile(files[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	code, _ := os.ReadFile(files[1])
	fmt.Println(`{"message":"regenerating g002, 1 of 1","done":1,"total":1}`)
	out := Tried{Result: Result{Value: filepath.Dir(files[0]), Output: fmt.Sprintf("%s chord %g segments %d guarded %v folders %v groups %d as %q save %q timeout %s code %q tmp %v\n",
		args[0], set.ChordTolPct, set.MaxSegments, set.Guarded, set.Folders, len(doc.Sketch.GroupOrder),
		flags["--as"], flags["--save-as"], flags["--timeout"], code, strings.HasPrefix(os.TempDir(), filepath.Dir(files[0])))},
		LoadSeconds: 0.5, Regenerations: 3}
	data, _ = json.Marshal(out)
	if err := os.WriteFile(flags["--report"], data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// tryChild is a child that runs this test binary as fakeChild in mode.
func tryChild(t *testing.T, mode string) Child {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Child{Path: self, Env: []string{asChild + "=" + mode}}
}

// A try writes the drawing as it is, its settings and the code for the
// child, passes on what the child says of its progress, and returns its
// report with the wall time; the drawing is not changed, and the try's
// folder is gone after.
func TestTryRunsTheChild(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sk := sketch.NewSketch()
	sk.NewFile()
	sk.ChordTolPct = 0.02
	sk.MaxSegments = 33
	host := api.NewSketchHost(sk, filepath.Join(dir, "model.tlspr"))
	files, done, err := GuardFiles(func() string { return dir }, []string{dir}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	s, _, err := Open(script.Options{Host: host, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	run(t, s, `doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))`)
	before := string(tlspr.Encode(sk, tlspr.Options{}))
	s.SetChild(tryChild(t, "report"))

	var (
		mu      sync.Mutex
		reports []Progress
	)
	ctx, watch := WatchRevision(context.Background())
	tr, err := s.Try(ctx, Trying{Code: "fmt.Println(1)", SaveAs: "out.tlspr"}, func(p Progress) {
		mu.Lock()
		defer mu.Unlock()
		reports = append(reports, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs("out.tlspr")
	for _, want := range []string{"run chord 0.02 segments 33 guarded true", "groups 2",
		fmt.Sprintf("as %q", filepath.Join(dir, "model.tlspr")), fmt.Sprintf("save %q", abs), "timeout 5m0s",
		`code "fmt.Println(1)"`, "tmp true"} {
		if !strings.Contains(tr.Output, want) {
			t.Errorf("the child was told %q, want %q in it", tr.Output, want)
		}
	}
	if tr.Regenerations != 3 || tr.LoadSeconds != 0.5 || tr.WallSeconds <= 0 {
		t.Errorf("the try reports %+v", tr)
	}
	if len(reports) != 1 || reports[0].Total != 1 {
		t.Errorf("the progress passed on is %+v", reports)
	}
	if _, ok := watch.Seen(); !ok {
		t.Error("a try tells nothing of the drawing's revision")
	}
	if after := string(tlspr.Encode(sk, tlspr.Options{})); after != before {
		t.Error("a try changed the drawing")
	}
	// The fake child says its folder as the value.
	if _, err := os.Stat(tr.Value); tr.Value == "" || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the try's folder %q was left: %v", tr.Value, err)
	}
}

// A try that runs past its time is stopped, with what the script
// printed before; one the caller stops says so; a child that fails says
// why; empty code isn't tried.
func TestTryStops(t *testing.T) {
	t.Parallel()
	s := newSession(t)
	s.SetChild(tryChild(t, "sleep"))
	tr, err := s.Try(context.Background(), Trying{Code: "for {}", Timeout: 300 * time.Millisecond}, nil)
	if err != nil || !tr.TimedOut || tr.Output != "started\n" || !strings.Contains(tr.Error, "time limit of 300ms") {
		t.Errorf("a try past its time gives %+v, %v", tr, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	tr, err = s.Try(ctx, Trying{Code: "for {}"}, nil)
	if err != nil || tr.TimedOut || tr.Error != "the try was stopped" {
		t.Errorf("a try stopped gives %+v, %v", tr, err)
	}

	s.SetChild(tryChild(t, "fail"))
	if _, err := s.Try(context.Background(), Trying{Code: "1"}, nil); err == nil || !strings.Contains(err.Error(), "Cannot load") {
		t.Errorf("a child that fails gives %v", err)
	}
	if _, err := s.Try(context.Background(), Trying{Code: " "}, nil); err == nil {
		t.Error("empty code was tried")
	}
	s.SetChild(Child{Path: filepath.Join(t.TempDir(), "none")})
	if _, err := s.Try(context.Background(), Trying{Code: "1"}, nil); err == nil {
		t.Error("a child that isn't there was started")
	}
}

// TryCopied tells its caller once the copy is taken, before the child
// runs: what changes the drawing from then on isn't in the copy. It
// tells it, once, of a try that isn't made too.
func TestTryCopied(t *testing.T) {
	t.Parallel()
	s := newSession(t)
	s.SetChild(tryChild(t, "report"))
	copies := 0
	tr, err := s.TryCopied(context.Background(), Trying{Code: "1"}, func() {
		copies++
		run(t, s, `doc.Features.SketchIn(doc.Workplane("XY"), "later")`)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if copies != 1 || !strings.Contains(tr.Output, "groups 2") {
		t.Errorf("told of the copy %d times; the child was given %q", copies, tr.Output)
	}
	copies = 0
	if _, err := s.TryCopied(context.Background(), Trying{Code: " "}, func() { copies++ }, nil); err == nil || copies != 1 {
		t.Errorf("a try of no code: %v, told %d times", err, copies)
	}
}

// One try runs at a time: a second waits, and one whose caller gives up
// while it waits isn't made.
func TestTryOneAtATime(t *testing.T) {
	t.Parallel()
	s := newSession(t)
	s.SetChild(tryChild(t, "sleep"))
	first := make(chan Tried)
	go func() {
		tr, _ := s.Try(context.Background(), Trying{Code: "1", Timeout: time.Second}, nil)
		first <- tr
	}()
	// The first holds the session's try once it reports.
	for len(s.tries) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	tr, err := s.Try(ctx, Trying{Code: "2"}, nil)
	if err != nil || tr.Error != "the try was stopped before it began" {
		t.Errorf("a try given up while another ran gives %+v, %v", tr, err)
	}
	if tr := <-first; !tr.TimedOut {
		t.Errorf("the first try gives %+v", tr)
	}
}

// The child's side runs the script, times it and measures the solid;
// a script that fails is not measured or saved.
func TestTryHere(t *testing.T) {
	t.Parallel()
	s := newSession(t)
	var lines []Progress
	tr, err := s.TryHere(context.Background(), `doc.Sketch.Rect(V(0, 0, 0), V(10, 20, 0))
doc.Features.Extrude(5, "plate")
fmt.Println("made")`, "", func(p Progress) { lines = append(lines, p) })
	if err != nil {
		t.Fatal(err)
	}
	if tr.Error != "" || tr.Output != "made\n" || tr.Regenerations == 0 || len(tr.Slowest) == 0 ||
		tr.SolidData == nil || !tr.SolidData.Sound || tr.SolidData.Volume != 1000 || !strings.Contains(tr.Solid, "1000") {
		t.Errorf("a try of an extrusion gives %+v", tr)
	}
	if len(tr.Slowest) > MostSlowest || tr.Slowest[0].Group == "" {
		t.Errorf("the slowest groups are %+v", tr.Slowest)
	}
	if len(lines) == 0 {
		t.Error("no progress was reported")
	}

	file := filepath.Join(t.TempDir(), "copy.tlspr")
	tr, err = s.TryHere(context.Background(), `nothing()`, file, nil)
	if err != nil || tr.Error == "" || tr.SolidData != nil || tr.SavedAs != "" {
		t.Errorf("a try of a script that fails gives %+v, %v", tr, err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy of a script that failed was saved: %v", err)
	}
	tr, err = s.TryHere(context.Background(), `1`, file, nil)
	if err != nil || tr.SavedAs != file {
		t.Errorf("a try saved as %s gives %+v, %v", file, tr, err)
	}
	if _, err := tlspr.LoadFile(file); err != nil {
		t.Errorf("the copy saved doesn't load: %v", err)
	}
}

// A copy's settings come back from JSON as they went.
func TestTrySettingsJSON(t *testing.T) {
	t.Parallel()
	in := Settings{ChordTolPct: 0.02, MaxSegments: 40, CheckClosedContour: true,
		Export: &api.ExportOptions{ChordTol: 0.05, MaxSegments: 64}, Library: "/lib", Guarded: true, Folders: []string{"/a"}}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Settings
	if err := json.Unmarshal(data, &out); err != nil || out.Export == nil || *out.Export != *in.Export ||
		out.ChordTolPct != in.ChordTolPct || out.Library != in.Library || len(out.Folders) != 1 {
		t.Errorf("settings %+v came back as %+v, %v", in, out, err)
	}
}

// A report its caller never takes, as one written to a socket whose
// other end stopped reading, doesn't hold up the try's end, nor the try
// after it, and none is begun once the try returned.
func TestTryReportStuck(t *testing.T) {
	t.Parallel()
	s := newSession(t)
	s.SetChild(tryChild(t, "sleep"))
	stuck := make(chan struct{})
	defer close(stuck)
	var begun atomic.Int32
	done := make(chan Tried, 1)
	go func() {
		tr, _ := s.Try(context.Background(), Trying{Code: "1", Timeout: 200 * time.Millisecond}, func(Progress) {
			begun.Add(1)
			<-stuck
		})
		done <- tr
	}()
	select {
	case tr := <-done:
		if !tr.TimedOut || tr.Output != "started\n" || begun.Load() != 1 {
			t.Errorf("the try gives %+v with %d reports begun", tr, begun.Load())
		}
	case <-time.After(time.Minute):
		t.Fatal("the try waits for a report that isn't taken")
	}
	s.SetChild(tryChild(t, "report"))
	if tr, err := s.Try(context.Background(), Trying{Code: "1"}, nil); err != nil || tr.Error != "" {
		t.Errorf("the try after it gives %+v, %v", tr, err)
	}
}
