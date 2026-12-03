package sketch_test

import (
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// threeSketches is three sketches on XY, each a line held horizontal
// and at a length, the last one active and the model regenerated.
func threeSketches(t *testing.T) (d *api.Doc, gs [3]api.Group, lines [3]api.Entity) {
	t.Helper()
	d = api.New()
	for i, name := range []string{"a", "b", "c"} {
		gs[i] = d.Features.SketchIn(d.Workplane("XY"), name)
		lines[i] = d.Sketch.Line(api.V(0, 0, 0), api.V(10, 1, 0))
		d.Constrain.Horizontal(lines[i])
		d.Constrain.Length(lines[i], 10)
	}
	d.Host().Sketch().Refresh()
	return d, gs, lines
}

// constraintOf is the constraint of type typ in group g.
func constraintOf(t *testing.T, sk *sketch.Sketch, g api.Group, typ core.ConstraintType) core.HConstraint {
	t.Helper()
	for _, c := range sk.Constraints {
		if c.Group == g.H && c.Type == typ {
			return c.H
		}
	}
	t.Fatalf("no %v in %s", typ, g.Name())
	return core.HConstraint{}
}

// Deleting only a constraint regenerates nothing at once: its group and
// the ones after it are left to the scheduled regeneration, the ones
// before kept as they are, and the freedom it held comes back with it.
func TestDeleteConstraintMarksDirty(t *testing.T) {
	t.Parallel()
	d, gs, _ := threeSketches(t)
	sk := d.Host().Sketch()
	dof := gs[1].Dof()
	hc := constraintOf(t, sk, gs[1], core.ConstraintHorizontal)
	before := slices.Clone(sk.Constraints)

	sk.UndoRemember()
	sk.DeleteSelection([]sketch.Selection{{Constraint: hc}})
	if sk.Constraint(hc) != nil {
		t.Fatal("the constraint is still there")
	}
	if !sk.RegenerationPending() {
		t.Error("no regeneration scheduled")
	}
	for i, want := range []bool{true, false, false} {
		if got := sk.Group(gs[i].H).Clean; got != want {
			t.Errorf("group %s clean %v, want %v", gs[i].Name(), got, want)
		}
	}
	sk.Refresh()
	if got := gs[1].Dof(); got != dof+1 {
		t.Errorf("DOF %d after the delete, want %d", got, dof+1)
	}

	sk.UndoUndo()
	sk.Refresh()
	if !slices.EqualFunc(sk.Constraints, before, func(a, b core.Constraint) bool { return a.H == b.H }) {
		t.Error("undo did not bring the constraint back")
	}
	if got := gs[1].Dof(); got != dof {
		t.Errorf("DOF %d after undo, want %d", got, dof)
	}
	sk.UndoRedo()
	sk.Refresh()
	if sk.Constraint(hc) != nil || gs[1].Dof() != dof+1 {
		t.Errorf("redo: constraint there %v, DOF %d, want gone, %d", sk.Constraint(hc) != nil, gs[1].Dof(), dof+1)
	}
}

// A selection with nothing to delete leaves the model as it is.
func TestDeleteNothingRegeneratesNothing(t *testing.T) {
	t.Parallel()
	d, gs, _ := threeSketches(t)
	sk := d.Host().Sketch()
	sk.DeleteSelection([]sketch.Selection{{Constraint: core.HConstraint{V: 0x7fff0000}}})
	if sk.RegenerationPending() {
		t.Error("a regeneration was scheduled")
	}
	for _, g := range gs {
		if !sk.Group(g.H).Clean {
			t.Errorf("group %s made dirty", g.Name())
		}
	}
}

// Deleting a request still regenerates at once, and takes the
// constraints on it with it.
func TestDeleteRequestRegeneratesAtOnce(t *testing.T) {
	t.Parallel()
	d, gs, lines := threeSketches(t)
	sk := d.Host().Sketch()
	n := len(sk.Constraints)
	sk.DeleteSelection([]sketch.Selection{{Entity: lines[1].H}})
	if sk.RegenerationPending() {
		t.Error("deleting a request left the regeneration for later")
	}
	if got := len(sk.Constraints); got != n-2 {
		t.Errorf("%d constraints, want %d: the line's two pruned", got, n-2)
	}
	for _, g := range gs {
		if !sk.Group(g.H).Clean {
			t.Errorf("group %s not regenerated", g.Name())
		}
	}
}

// A script reading the freedom right after a delete reads it as the
// regenerated model has it.
func TestScriptDeleteThenDof(t *testing.T) {
	t.Parallel()
	d, gs, _ := threeSketches(t)
	d.Activate(gs[1])
	dof := gs[1].Dof()
	for _, c := range gs[1].Constraints() {
		if c.Type() == core.ConstraintPtPtDistance {
			c.Delete()
		}
	}
	if got := gs[1].Dof(); got != dof+1 {
		t.Errorf("DOF %d after Delete, want %d", got, dof+1)
	}
}

// Deleting a mate made in a sketch between a mechanism's parts solves
// the parts again: the loop it closed opens.
func TestDeleteMateBetweenParts(t *testing.T) {
	t.Parallel()
	var holder api.Group
	d, _, _, _, rocker, _ := spanFourBar(t, func(d *api.Doc, ground, crank api.Group) bool {
		holder = d.Features.Sketch3D("holder")
		d.Assembly.Hinge(uprights(t, ground)[0], uprights(t, crank)[0])
		return true
	})
	if !rocker.Solved() {
		t.Fatal("the four-bar does not solve to start with")
	}
	sk := d.Host().Sketch()
	free := rocker.AsLink().Freedom()
	cs := holder.Constraints()
	sel := make([]sketch.Selection, len(cs))
	for i, c := range cs {
		sel[i] = sketch.Selection{Constraint: c.H}
	}
	sk.DeleteSelection(sel)
	if !sk.RegenerationPending() {
		t.Fatal("no regeneration scheduled")
	}
	sk.Refresh()
	after := rocker.AsLink().Freedom()
	if after.Turns+after.Slides <= free.Turns+free.Slides {
		t.Errorf("the rocker's freedom %+v before, %+v without the crank's hinge; want more", free, after)
	}
}
