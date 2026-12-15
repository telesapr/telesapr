package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/agent"
)

// tryChildEnv makes the test binary a try's telesapr-cli (TestMain).
const tryChildEnv = "TELESAPR_TEST_UI_TRY_CHILD"

// fakeTryChild is telesapr-cli run --report as far as the window sees
// it: it says in its report what it was given, the settings as they
// came and how many groups the copy has; as tryChildEnv's "sleep", it
// runs on till it is killed.
func fakeTryChild(args []string) int {
	if os.Getenv(tryChildEnv) == "sleep" {
		fmt.Println(`{"message":"started"}`)
		time.Sleep(time.Hour)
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
	settings, err := os.ReadFile(flags["--settings"])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	doc, err := tlspr.LoadFile(files[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	data, _ := json.Marshal(agent.Tried{Result: agent.Result{
		Output: fmt.Sprintf("%s\ngroups %d requests %d\n", settings, len(doc.Sketch.GroupOrder), len(doc.Sketch.Requests))},
		WallSeconds: 0.5})
	if err := os.WriteFile(flags["--report"], data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// A program's try copies the drawing as the window holds it, unsaved
// changes and the window's settings with it, to the child, shows the
// script in the console, and leaves the drawing alone; the user may
// refuse it.
func TestAgentTry(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	ctx := context.Background()
	if _, err := a.r.Run(ctx, "doc.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))"); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var (
		requests int
		revision uint64
		n        int
	)
	a.on(func() {
		a.ss.ChordTol = 0.03
		a.ss.applyEngineSettings()
		s, err := a.ss.Console().agentSession()
		if err != nil {
			t.Error(err)
			return
		}
		s.SetChild(agent.Child{Path: self, Env: []string{tryChildEnv + "=1"}})
		requests, revision, n = len(a.ss.SK.Requests), a.ss.SK.Revision().Change, len(a.w.Texts)
	})
	tr, err := a.r.Try(ctx, agent.Trying{Code: "doc.Sketch.Circle(V(0, 0, 0), 5)"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"chordTolPct":0.03`, `"guarded":true`, fmt.Sprintf("requests %d", requests)} {
		if !strings.Contains(tr.Output, want) {
			t.Errorf("the child was given %q, want %q in it", tr.Output, want)
		}
	}
	var unsaved bool
	a.on(func() {
		if got := len(a.ss.SK.Requests); got != requests || a.ss.SK.Revision().Change != revision {
			t.Errorf("the try changed the drawing: %d requests, revision %d; were %d, %d",
				got, a.ss.SK.Revision().Change, requests, revision)
		}
		unsaved = a.ss.SK.Unsaved
		// Held busy till the copy was taken, the console is let go.
		if a.ss.Console().Busy() {
			t.Error("the console is busy after a try")
		}
	})
	if !unsaved {
		t.Error("the try saved the drawing")
	}
	if got := a.shown(n); !strings.HasPrefix(got, "ai try> doc.Sketch.Circle(V(0, 0, 0), 5)\n") ||
		!strings.Contains(got, "Tried on a copy of the drawing in ") {
		t.Errorf("the console showed %q", got)
	}

	a.on(func() {
		a.ss.AgentConfirm = true
		a.p.DialogResponses = []platform.Response{platform.ResponseNo}
	})
	if _, err := a.r.Try(ctx, agent.Trying{Code: "1", SaveAs: "tried.tlspr"}, nil); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a refused try: %v", err)
	}
	// The user was asked of a try on a copy, and where it is saved.
	abs, _ := filepath.Abs("tried.tlspr")
	a.on(func() {
		shown := a.p.DialogsShown
		if len(shown) == 0 {
			t.Error("the user wasn't asked")
			return
		}
		d := shown[len(shown)-1]
		if !strings.Contains(d.Message, "try this script on a copy of the drawing") ||
			!strings.Contains(d.Description, "The copy is then saved as "+abs+".") ||
			!slices.Contains(d.Labels, "&Try") {
			t.Errorf("the user was asked %q, %q, %q", d.Message, d.Description, d.Labels)
		}
		if a.ss.Console().Busy() {
			t.Error("the console is busy after a refused try")
		}
	})
}

// Script > Stop stops a program's try after its copy is taken, when the
// console is free again, and is greyed only when nothing runs; a try
// that can't be made, as with no telesapr-cli, isn't asked about.
func TestAgentTryStopped(t *testing.T) {
	t.Parallel()
	a := newAgentApp(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	setChild := func(c agent.Child) {
		a.on(func() {
			s, err := a.ss.Console().agentSession()
			if err != nil {
				t.Error(err)
				return
			}
			s.SetChild(c)
		})
	}
	stopGreyed := func() (greyed bool) {
		// As the menu shows it, which refreshEnabled keeps.
		a.on(func() {
			enabled, known := a.ss.GW.enabledState[cmdScriptStop]
			if !known {
				t.Error("the menu has no Stop")
			}
			greyed = !enabled
		})
		return greyed
	}
	setChild(agent.Child{Path: self, Env: []string{tryChildEnv + "=sleep"}})
	a.on(func() { a.ss.AgentConfirm = false })
	if !stopGreyed() {
		t.Error("Stop is offered with nothing running")
	}
	started := make(chan struct{}, 1)
	done := make(chan agent.Tried, 1)
	go func() {
		tr, err := a.r.Try(context.Background(), agent.Trying{Code: "1"}, func(agent.Progress) {
			select {
			case started <- struct{}{}:
			default:
			}
		})
		if err != nil {
			t.Error(err)
		}
		done <- tr
	}()
	select {
	case <-started:
	case <-time.After(time.Minute):
		t.Fatal("the try's child didn't start")
	}
	if stopGreyed() {
		t.Error("Stop is greyed while a try runs")
	}
	a.on(func() {
		if a.ss.Console().Busy() {
			t.Error("the console is busy once the copy is taken")
		}
		a.ss.MenuScript(cmdScriptStop)
	})
	select {
	case tr := <-done:
		if tr.Error != "the try was stopped" {
			t.Errorf("a try stopped from the menu gives %+v", tr)
		}
	case <-time.After(time.Minute):
		t.Fatal("Script > Stop didn't stop the try")
	}
	if !stopGreyed() {
		t.Error("Stop is still offered after the try")
	}

	setChild(agent.Child{Path: filepath.Join(t.TempDir(), "none")})
	var asked int
	a.on(func() {
		a.ss.AgentConfirm = true
		asked = len(a.p.DialogsShown)
	})
	if _, err := a.r.Try(context.Background(), agent.Trying{Code: "1"}, nil); err == nil {
		t.Error("a try with no child was made")
	}
	a.on(func() {
		if len(a.p.DialogsShown) != asked {
			t.Error("the user was asked about a try that can't be made")
		}
	})
}
