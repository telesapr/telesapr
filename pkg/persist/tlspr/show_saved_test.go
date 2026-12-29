package tlspr_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// openShown opens the file at path as the window does: the file's own
// solid shown and the groups solved, their solids left to a job. It is
// nil where the file's solid can't be shown.
func openShown(t *testing.T, path string) *sketch.Sketch {
	t.Helper()
	doc, err := tlspr.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sk := doc.Sketch
	if !sk.ShowSaved(doc.Mesh, doc.Shell) {
		return nil
	}
	sk.DeferShells = true
	sk.GenerateAll()
	sk.DeferShells = false
	if !sk.ShowsSaved() {
		t.Fatal("the saved solid is gone after the solve")
	}
	return sk
}

// state is what a regeneration leaves that a save and the browser show.
func state(sk *sketch.Sketch) string {
	var b strings.Builder
	for _, h := range sk.GroupOrder {
		g := sk.Group(h)
		b.WriteString(g.Name + "|" + g.Problem.Msg + "|" + g.FaceProblem() + "|" + g.Note + "\n")
	}
	for _, r := range sk.BrokenReferences {
		b.WriteString(r.String() + "\n")
	}
	return b.String()
}

// Every model opened with its saved solid shown is, once the job behind
// it has ended or a regeneration on the thread has made the solids, the
// one that opening it in full makes: the same file to the byte, and the
// same problems. What is shown meanwhile is the file's solid, near the
// model's own in volume.
func TestShowSavedThenOwn(t *testing.T) {
	t.Parallel()
	files, err := fixtures.Walk(".tlspr")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range fixtures.Sample(files) {
		path := fixtures.Path(rel)
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			sk := openShown(t, path)
			if sk == nil {
				t.Skip("it holds no solid to show")
			}
			doc, err := tlspr.LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			full := doc.Sketch
			full.GenerateAll()
			want, wantState := tlspr.Encode(full, tlspr.Options{}), state(full)
			// A model whose solve moves the last bits of a value each time
			// is compared as solved again, as it is behind what is shown.
			full.GenerateAll()
			again := tlspr.Encode(full, tlspr.Options{})

			g := sk.Group(sk.ActiveGroup())
			g.GenerateDisplayItems(sk)
			if g.DisplayMesh.IsEmpty() {
				t.Error("nothing is shown")
			}

			job := sk.NewShellJob()
			job.Run()
			if !sk.Apply(job) {
				t.Fatal("the job's solids don't fit the model")
			}
			check := func(how string, sk *sketch.Sketch) {
				t.Helper()
				if sk.ShowsSaved() || sk.AnyShellsStale() {
					t.Errorf("%s: the saved solid is shown %v, a solid stale %v", how, sk.ShowsSaved(), sk.AnyShellsStale())
				}
				if got := state(sk); got != wantState {
					t.Errorf("%s: groups\n%swant\n%s", how, got, wantState)
				}
				if got := tlspr.Encode(sk, tlspr.Options{}); !bytes.Equal(got, want) && !bytes.Equal(got, again) {
					t.Errorf("%s: another file than opening in full makes", how)
				}
			}
			check("a job", sk)

			thread := openShown(t, path)
			last := thread.GroupOrder[len(thread.GroupOrder)-1]
			thread.MarkGroupDirty(last, false)
			thread.GenerateAllTyped(sketch.GenerateDirty)
			check("an edit on the thread", thread)
		})
	}
}
