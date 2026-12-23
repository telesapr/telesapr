package api

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/telesapr/telesapr/pkg/export"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// Threads written to STEP and linked back as solids are sound, of the
// volume they were made with, and read without a word. A flank is one
// surface over all its turns, and the points of its bounds came to lie
// on the turn beside theirs where the pitch was small for the diameter;
// a blind nut's shoulder is a ring thinner than the chords of its rims
// are off them, whose rims crossed when they were cut at different
// angles.
func TestThreadsReadBackFromStep(t *testing.T) {
	t.Parallel()
	cases := []struct {
		designation string
		diameter    float64
		length      float64
		nut         bool
		chamfer     bool
		// short keeps the case in the quick run.
		short bool
	}{
		{designation: "M9x0.75", diameter: 9, length: 5, chamfer: true, short: true},
		{designation: "M9x0.75", diameter: 9, length: 2, nut: true, short: true},
		{designation: "M9x0.75", diameter: 9, length: 5},
		{designation: "M9x0.75-LH", diameter: 9, length: 5, chamfer: true},
		{designation: "M9x1", diameter: 9, length: 4},
		{designation: "M9x0.5", diameter: 9, length: 2},
		{designation: "M7.4x0.5", diameter: 7.4, length: 3.5},
		{designation: "M14x0.8", diameter: 14, length: 5, chamfer: true},
		{designation: "M9xPh1P0.5", diameter: 9, length: 5, chamfer: true},
		{designation: "M9x1.25", diameter: 9, length: 5, nut: true},
		{designation: "M9xPh1P0.5", diameter: 9, length: 3, nut: true},
		{designation: "M10", diameter: 10, length: 5, chamfer: true},
		{designation: "M30x0.75", diameter: 30, length: 10, chamfer: true},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s_%g_nut=%v_chamfer=%v", c.designation, c.length, c.nut, c.chamfer), func(t *testing.T) {
			t.Parallel()
			if sweep.Thin() && !c.short {
				t.Skip("a second or two of processor a thread; -short keeps a screw and a nut")
			}
			sk := sketch.NewSketch()
			sk.NewFile()
			d := NewDoc(NewSketchHost(sk, ""))
			d.Sketch.Circle(V(0, 0, 0), c.diameter/2)
			if c.nut {
				d.Sketch.Circle(V(0, 0, 0), c.diameter/2+3)
			}
			part := d.Features.Extrude(c.length+2, "part")
			g := d.Features.ThreadOnFace(part.Solid().FaceAt(V(c.diameter/2, 0, c.length/2)),
				ThreadOptions{Designation: c.designation, Length: c.length, Chamfer: c.chamfer}).AsThread().Finished()
			made := g.Analyze().Check()
			if !made.Sound() {
				t.Fatalf("made unsound: %s", made.String())
			}
			path := filepath.Join(t.TempDir(), "thread.step")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := export.WriteStep(f, sk, g.get(sk), export.Options{Scale: 1, Tol: sk.Tol(), StepOneSurfacePerFace: true, Warn: func(msg string) { t.Error(msg) }}); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			back := New()
			l, err := back.Assembly.LinkStep(path, "part", true)
			if err != nil {
				t.Fatal(err)
			}
			if p := l.AsLink().Problem(); p != "" {
				t.Errorf("problem %q", p)
			}
			r := l.Analyze().Check()
			if !r.Sound() || math.Abs(r.Volume-made.Volume) > 0.001*made.Volume {
				t.Errorf("read back as %s, made with a volume of %.2f", r.String(), made.Volume)
			}
		})
	}
}
