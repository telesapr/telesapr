package sketch_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// wantMateHeld requires mate to fail because the active group can move
// neither part, naming the group to make it in.
func wantMateHeld(t testing.TB, what, in string, mate func()) {
	t.Helper()
	defer func() {
		t.Helper()
		err, ok := recover().(error)
		if !ok {
			t.Errorf("%s: no error", what)
			return
		}
		if msg := err.Error(); !strings.Contains(msg, "moves neither part") || !strings.Contains(msg, in) {
			t.Errorf("%s: %q, want it to say that the group moves neither part, and name %s", what, msg, in)
		}
	}()
	mate()
}

// heldParts links a plate three times, the second turned and moved off
// the first, so that no mate holds between the two as they lie; the
// third is active, which moves neither.
func heldParts(t *testing.T) (d *api.Doc, a, b, c api.Group) {
	t.Helper()
	d, a, b = matePart(t)
	bp := first(t, b, "point", anyEntity)
	d.Sketch.Anywhere3D()
	bp.MoveBy(api.V(31, 17, 9))
	d.Edit.Regen()
	c, err := d.Assembly.Link(platePath(t), "c")
	if err != nil {
		t.Fatal(err)
	}
	d.Sketch.Anywhere3D()
	d.Edit.Regen()
	return d, a, b, c
}

// platePath saves the plate of matePart.
func platePath(t *testing.T) string {
	t.Helper()
	p := api.New()
	p.Sketch.Rect(api.V(0, 0, 0), api.V(20, 10, 0))
	p.Sketch.Circle(api.V(5, 5, 0), 2)
	p.Features.Extrude(4, "")
	path := filepath.Join(t.TempDir(), "plate.tlspr")
	if err := p.File.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// everyMate is each mate of the Assembly menu, of the plates a and b.
var everyMate = map[string]func(t *testing.T, d *api.Doc, a, b api.Group){
	"concentric": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Concentric(first(t, a, "circle", anyEntity), first(t, b, "circle", anyEntity))
	},
	"flush": func(t *testing.T, d *api.Doc, a, b api.Group) {
		_, top := ends(a)
		bottom, _ := ends(b)
		d.Assembly.Flush(top, bottom)
	},
	"planar": func(t *testing.T, d *api.Doc, a, b api.Group) {
		_, top := ends(a)
		bottom, _ := ends(b)
		d.Assembly.Planar(top, bottom)
	},
	"hinge": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Hinge(first(t, a, "line", anyEntity), first(t, b, "line", anyEntity))
	},
	"ball": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Ball(first(t, a, "point", anyEntity), first(t, b, "point", anyEntity))
	},
	"cylindrical": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Cylindrical(first(t, a, "line", anyEntity), first(t, b, "line", anyEntity))
	},
	"slot": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Slot(first(t, a, "line", anyEntity), first(t, b, "circle", anyEntity))
	},
	"screw": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.Screw(first(t, a, "circle", anyEntity), first(t, b, "circle", anyEntity), 2)
	},
	"driven hinge": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.HingeDriven(first(t, a, "line", anyEntity), first(t, b, "line", anyEntity))
	},
	"driven concentric": func(t *testing.T, d *api.Doc, a, b api.Group) {
		d.Assembly.ConcentricDriven(first(t, a, "circle", anyEntity), first(t, b, "circle", anyEntity))
	},
}

// A mate made too late, with a part linked after its two active, is
// refused and leaves the drawing as it was: that group moves neither
// part. In the group the error names, which places the second, the same
// mate is made and solves; and so it is in the last group once the
// second is set to move in a mechanism with the third.
func TestMateTooLate(t *testing.T) {
	t.Parallel()
	for name, mate := range everyMate {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, a, b, c := heldParts(t)
			before := saved(t, d)
			wantMateHeld(t, name, "make it with g004-b the active group", func() { mate(t, d, a, b) })
			if !bytes.Equal(saved(t, d), before) {
				t.Error("the mate refused changed the drawing")
			}
			if !c.Solved() || len(c.Constraints()) != 0 || len(d.Params.List()) != 0 {
				t.Errorf("after the refusal: solved %v, %d constraints, parameters %v", c.Solved(), len(c.Constraints()), d.Params.List())
			}

			d.Activate(b)
			d.Sketch.Anywhere3D()
			mate(t, d, a, b)
			d.Activate(c)
			if !b.Solved() || len(b.Constraints()) == 0 {
				t.Errorf("made in b: solved %v, %d constraints", b.Solved(), len(b.Constraints()))
			}

			d, a, b, c = heldParts(t)
			b.AsLink().SetMoves(true)
			c.AsLink().SetMoves(true)
			mate(t, d, a, b)
			if !b.Solved() || !c.Solved() || len(c.Constraints()) == 0 {
				t.Errorf("made in the mechanism: b solved %v, c solved %v, %d constraints", b.Solved(), c.Solved(), len(c.Constraints()))
			}
		})
	}
}

// Where the parts are already as a mate asks, it is made as before
// though the group moves neither: parts linked at their files' places,
// to be held so or set to move after. So is a mate in a sketch between
// the parts of a mechanism, which solves it.
func TestMateHeldAccepted(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"concentric", "hinge", "ball", "cylindrical", "screw", "driven hinge", "driven concentric"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			path := platePath(t)
			var parts []api.Group
			for _, n := range []string{"a", "b", "c"} {
				g, err := d.Assembly.LinkAt(path, n)
				if err != nil {
					t.Fatal(err)
				}
				parts = append(parts, g)
			}
			d.Sketch.Anywhere3D()
			everyMate[name](t, d, parts[0], parts[1])
			if len(parts[2].Constraints()) == 0 {
				t.Error("no constraint made")
			}
		})
	}

	t.Run("sketch between", func(t *testing.T) {
		t.Parallel()
		d, a, b, c := heldParts(t)
		d.Activate(b)
		between := d.Features.Sketch3D("between")
		b.AsLink().SetMoves(true)
		c.AsLink().SetMoves(true)
		d.Activate(between)
		everyMate["ball"](t, d, a, b)
		d.Activate(c)
		pa, pb := first(t, a, "point", anyEntity).Pos(), first(t, b, "point", anyEntity).Pos()
		if !b.Solved() || !near3(pa, pb) {
			t.Errorf("solved %v, the points at %v and %v", b.Solved(), pa, pb)
		}
	})
}

// A part fixed where it is can't be moved by its own group either: the
// mate is refused and says what holds it.
func TestMateOfFixedPart(t *testing.T) {
	t.Parallel()
	d, a, b, c := heldParts(t)
	d.Activate(b)
	b.AsLink().Fix()
	d.Sketch.Anywhere3D()
	for _, g := range []api.Group{b, c} {
		d.Activate(g)
		wantMateHeld(t, g.Name(), "g004-b is fixed where it is", func() { everyMate["flush"](t, d, a, b) })
	}
	b.AsLink().Free()
	d.Activate(b)
	everyMate["flush"](t, d, a, b)
	if !b.Solved() {
		t.Error("freed, the part's mate doesn't solve")
	}
}
