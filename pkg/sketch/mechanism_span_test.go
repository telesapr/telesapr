package sketch_test

import (
	"math"
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// spanFourBar is fourBar, moving, with between called after the crank
// is linked and before the coupler, to add the groups that stand
// between them. Its mates are made in the rocker's group, but for the
// crank's hinge on the ground when between makes it and says so.
func spanFourBar(t *testing.T, between func(d *api.Doc, ground, crank api.Group) (hinged bool)) (d *api.Doc, ground, crank, coupler, rocker api.Group, closeAt func() float64) {
	t.Helper()
	dir := t.TempDir()
	d = api.New()
	link := func(length float64, name string) api.Group {
		g, err := d.Assembly.Link(barFile(t, dir, length), name)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	ground, crank = link(60, "ground"), link(20, "crank")
	hinged := between(d, ground, crank)
	coupler, rocker = link(60, "coupler"), link(50, "rocker")
	for _, g := range []api.Group{crank, coupler, rocker} {
		g.AsLink().SetMoves(true)
	}
	ug, ucr, uco, ur := uprights(t, ground), uprights(t, crank), uprights(t, coupler), uprights(t, rocker)
	turn := func(g api.Group, deg float64) {
		c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
		g.AsLink().SetOrientation(api.V(c, s, 0), api.V(-s, c, 0))
	}
	turn(crank, 80)
	turn(coupler, 10)
	turn(rocker, -100)
	d.Activate(rocker)
	if !hinged {
		d.Assembly.Hinge(ug[0], ucr[0])
	}
	d.Assembly.Hinge(ucr[20], uco[0])
	d.Assembly.Hinge(uco[60], ur[0])
	end, pin := ur[50].Start(), ug[60]
	d.Constrain.On(end, pin)
	closeAt = func() float64 {
		a, b := pin.Start().Pos(), pin.End().Pos()
		p := end.Pos()
		return b.Minus(a).Cross(p.Minus(a)).Magnitude() / b.Minus(a).Magnitude()
	}
	return d, ground, crank, coupler, rocker, closeAt
}

// barsState is where the three bars of a four-bar are, and their
// freedom, to compare one layout of its groups with another.
type barsState struct {
	u, w, at [3]api.Vec
	dof      [3]int
}

func barsOf(bars ...api.Group) barsState {
	var s barsState
	for i, g := range bars {
		s.u[i], s.w[i] = g.AsLink().Orientation()
		s.at[i] = g.AsLink().Offset()
		s.dof[i] = g.Dof()
	}
	return s
}

func (s barsState) near(o barsState) bool {
	for i := range 3 {
		if !near3(s.u[i], o.u[i]) || !near3(s.w[i], o.w[i]) || !near3(s.at[i], o.at[i]) || s.dof[i] != o.dof[i] {
			return false
		}
	}
	return true
}

// checkFourBar checks that the three bars are one mechanism, each
// solved with the four-bar's one freedom, and the loop closed.
func checkFourBar(t *testing.T, how string, crank, coupler, rocker api.Group, closeAt func() float64) {
	t.Helper()
	if got := names(coupler.AsLink().Mechanism()); !slices.Equal(got, []string{"crank", "coupler", "rocker"}) {
		t.Errorf("%s: mechanism of the coupler %v, want the three bars", how, got)
	}
	for _, g := range []api.Group{crank, coupler, rocker} {
		if !g.Solved() || g.Dof() != 1 {
			t.Errorf("%s: %s solved %v, %d DOF; want solved, 1", how, g.Name(), g.Solved(), g.Dof())
		}
	}
	if off := closeAt(); off > 1e-6 {
		t.Errorf("%s: the loop is open by %g", how, off)
	}
}

// A 3D sketch between the crank and the coupler with a line on the
// crank's far pin reads the crank: it is solved after the mechanism,
// holding the parts, and follows the crank, as it does moved after
// the rocker. The bars stand where they do then, with the same
// freedom, and the move and its undo and redo give the same model.
func TestSketchReadingPartSolvedAfter(t *testing.T) {
	t.Parallel()
	var follower api.Group
	var line api.Entity
	var pin api.Entity
	d, _, crank, coupler, rocker, closeAt := spanFourBar(t, func(d *api.Doc, _, crank api.Group) bool {
		pin = uprights(t, crank)[20]
		follower = d.Features.Sketch3D("follower")
		line = d.Sketch.Line(pin.Start().Pos(), pin.End().Pos())
		d.Constrain.Coincident(line.Start(), pin.Start())
		d.Constrain.Coincident(line.End(), pin.End())
		return false
	})
	checkFourBar(t, "between", crank, coupler, rocker, closeAt)
	follows := func(how string) {
		t.Helper()
		if !follower.Solved() || follower.Dof() != 0 {
			t.Errorf("%s: follower solved %v, %d DOF; want solved, 0", how, follower.Solved(), follower.Dof())
		}
		if !near3(line.Start().Pos(), pin.Start().Pos()) || !near3(line.End().Pos(), pin.End().Pos()) {
			t.Errorf("%s: the line is at %v-%v, the crank's pin at %v-%v", how,
				line.Start().Pos(), line.End().Pos(), pin.Start().Pos(), pin.End().Pos())
		}
	}
	follows("between")
	between := barsOf(crank, coupler, rocker)

	step(d)
	if err := follower.History().MoveToEnd(); err != nil {
		t.Fatal(err)
	}
	checkFourBar(t, "after", crank, coupler, rocker, closeAt)
	follows("after")
	if after := barsOf(crank, coupler, rocker); !after.near(between) {
		t.Errorf("the bars between %+v, with the sketch after %+v", between, after)
	}
	if !d.Edit.Undo() {
		t.Fatal("no undo")
	}
	follows("undone")
	if got := barsOf(crank, coupler, rocker); !got.near(between) {
		t.Errorf("undone: the bars %+v, want %+v", got, between)
	}
	if !d.Edit.Redo() {
		t.Fatal("no redo")
	}
	follows("redone")
}

// A mate made in a sketch between the parts, the crank's hinge on the
// ground, names parts and nothing of the sketch: it holds the parts,
// and is solved with them, as when the rocker's group holds it. The
// sketch keeps no freedom of its own.
func TestSketchMateSolvedInMechanism(t *testing.T) {
	t.Parallel()
	var holder api.Group
	_, _, crank, coupler, rocker, closeAt := spanFourBar(t, func(d *api.Doc, ground, crank api.Group) bool {
		holder = d.Features.Sketch3D("holder")
		d.Assembly.Hinge(uprights(t, ground)[0], uprights(t, crank)[0])
		return true
	})
	checkFourBar(t, "mate between", crank, coupler, rocker, closeAt)
	if n := len(holder.Constraints()); n != 2 {
		t.Fatalf("the holder has %d constraints, want the hinge's 2", n)
	}
	if !holder.Solved() || holder.Dof() != 0 {
		t.Errorf("holder solved %v, %d DOF; want solved, 0", holder.Solved(), holder.Dof())
	}
	between := barsOf(crank, coupler, rocker)

	_, _, crank2, coupler2, rocker2, closeAt2 := fourBar(t, true)
	checkFourBar(t, "in a row", crank2, coupler2, rocker2, closeAt2)
	if inRow := barsOf(crank2, coupler2, rocker2); !inRow.near(between) {
		t.Errorf("the bars with the mate between %+v, in a row %+v", between, inRow)
	}
	// The freedom of each part counts the mate as well.
	for i, pair := range [][2]api.Group{{crank, crank2}, {coupler, coupler2}, {rocker, rocker2}} {
		a, b := pair[0].AsLink().Freedom(), pair[1].AsLink().Freedom()
		if a.Turns != b.Turns || a.Slides != b.Slides || a.Invariant != b.Invariant {
			t.Errorf("bar %d: freedom with the mate between %+v, in a row %+v", i, a, b)
		}
	}
}

// A sketch and its extrusion between the crank and the coupler,
// referring to no part: the mechanism goes on past them, its parts
// solved before the extrusion's solid is made. The bars stand where
// they do with the two groups before the crank, and the model's solid
// is the chain of the group order.
func TestSolidBetweenParts(t *testing.T) {
	t.Parallel()
	var ext api.Group
	d, _, crank, coupler, rocker, closeAt := spanFourBar(t, func(d *api.Doc, _, _ api.Group) bool {
		d.Features.SketchIn(d.Workplane("XY"), "block sketch")
		d.Sketch.Rect(api.V(200, 0, 0), api.V(220, 10, 0))
		ext = d.Features.Extrude(5, "block")
		return false
	})
	checkFourBar(t, "between", crank, coupler, rocker, closeAt)
	if !ext.Solved() || ext.Problem() != "" {
		t.Fatalf("the extrusion: solved %v, problem %q", ext.Solved(), ext.Problem())
	}
	between, vol := barsOf(crank, coupler, rocker), rocker.Analyze().Volume()

	step(d)
	if _, err := ext.History().MoveWithSourcesBefore(crank); err != nil {
		t.Fatal(err)
	}
	checkFourBar(t, "before", crank, coupler, rocker, closeAt)
	if before := barsOf(crank, coupler, rocker); !before.near(between) {
		t.Errorf("the bars with the block between %+v, before %+v", between, before)
	}
	if !d.Edit.Undo() || !barsOf(crank, coupler, rocker).near(between) {
		t.Error("undo of the move: the bars moved")
	}
	sameChain(t, d, vol, rocker, crank, coupler, rocker)
}

// sameChain checks that vol, the volume of the model up to last, is
// the one the group order gives with the parts where the mechanism put
// them: unflagged, each part is held where it stands, its mates met,
// and the solids are made one group after another, as before
// mechanisms. The unflagging is undone after.
func sameChain(t *testing.T, d *api.Doc, vol float64, last api.Group, parts ...api.Group) {
	t.Helper()
	step(d)
	was := barsOf(parts...)
	for _, g := range parts {
		g.AsLink().SetMoves(false)
	}
	if now := barsOf(parts...); !near3(now.at[0], was.at[0]) || !near3(now.u[2], was.u[2]) {
		t.Errorf("unflagged, the parts moved: %+v, were %+v", now, was)
	}
	if v := last.Analyze().Volume(); math.Abs(v-vol) > 1e-9*vol {
		t.Errorf("volume %g, with the parts unflagged %g", vol, v)
	}
	if !d.Edit.Undo() {
		t.Error("no undo of the unflagging")
	}
}

// A sketch in a workplane through a point of the crank, and a solid
// made from it, between the crank and the coupler: both read the
// crank, and are made after the mechanism is solved, where the crank
// stands then, as they are moved after the rocker; the model's solid
// is the chain of the group order.
func TestSolidOnPartBetweenParts(t *testing.T) {
	t.Parallel()
	var sk, ext api.Group
	var at api.Entity
	d, _, crank, coupler, rocker, closeAt := spanFourBar(t, func(d *api.Doc, _, crank api.Group) bool {
		at = uprights(t, crank)[20].End()
		sk = d.Features.SketchAt(at, api.V(1, 0, 0), api.V(0, 1, 0), "boss sketch")
		d.Sketch.Circle(at.Pos(), 3)
		ext = d.Features.Extrude(2, "boss")
		return false
	})
	checkFourBar(t, "between", crank, coupler, rocker, closeAt)
	if !ext.Solved() || ext.Problem() != "" {
		t.Fatalf("the boss: solved %v, problem %q", ext.Solved(), ext.Problem())
	}
	origin := func() api.Vec {
		for _, e := range sk.Entities() {
			if e.Kind() == "point" {
				return e.Pos()
			}
		}
		t.Fatal("the boss sketch has no origin")
		return api.Vec{}
	}
	if !near3(origin(), at.Pos()) {
		t.Errorf("the boss sketch's origin %v, the crank's point %v", origin(), at.Pos())
	}
	between, vol := barsOf(crank, coupler, rocker), rocker.Analyze().Volume()

	sameChain(t, d, vol, rocker, crank, coupler, rocker)

	step(d)
	if _, err := ext.History().MoveToEndWithSources(); err != nil {
		t.Fatal(err)
	}
	checkFourBar(t, "after", crank, coupler, rocker, closeAt)
	if after := barsOf(crank, coupler, rocker); !after.near(between) {
		t.Errorf("the bars with the boss between %+v, after %+v", between, after)
	}
	if !near3(origin(), at.Pos()) {
		t.Errorf("after: the boss sketch's origin %v, the crank's point %v", origin(), at.Pos())
	}
}

// A link that doesn't move between the crank and the coupler is the
// ground: solved before the parts, a mechanism of its own, and the
// bars stand where they do with it before the crank.
func TestFixedLinkBetweenParts(t *testing.T) {
	t.Parallel()
	var mid api.Group
	d, _, crank, coupler, rocker, closeAt := spanFourBar(t, func(d *api.Doc, ground, _ api.Group) bool {
		var err error
		mid, err = d.Assembly.Link(ground.AsLink().File(), "mid")
		if err != nil {
			t.Fatal(err)
		}
		mid.AsLink().Move(api.V(0, 100, 0))
		mid.AsLink().Fix()
		return false
	})
	checkFourBar(t, "between", crank, coupler, rocker, closeAt)
	if got := names(mid.AsLink().Mechanism()); !slices.Equal(got, []string{"mid"}) {
		t.Errorf("mechanism of mid %v, want itself", got)
	}
	if !mid.Solved() || mid.Dof() != 0 {
		t.Errorf("mid solved %v, %d DOF; want solved, 0", mid.Solved(), mid.Dof())
	}
	at := mid.AsLink().Offset()
	between := barsOf(crank, coupler, rocker)

	step(d)
	if err := mid.History().MoveBefore(crank); err != nil {
		t.Fatal(err)
	}
	checkFourBar(t, "before", crank, coupler, rocker, closeAt)
	if before := barsOf(crank, coupler, rocker); !before.near(between) {
		t.Errorf("the bars with mid between %+v, before %+v", between, before)
	}
	if !near3(mid.AsLink().Offset(), at) {
		t.Errorf("mid moved from %v to %v", at, mid.AsLink().Offset())
	}
	if !d.Edit.Undo() || !barsOf(crank, coupler, rocker).near(between) {
		t.Error("undo of the move: the bars moved")
	}
}

// A sketch that reads the crank, a line on its pin, and holds it, its
// hinge on the ground, can be solved neither before the parts nor
// after them: it ends the mechanism there, and the crank is a
// mechanism of its own.
func TestSketchReadingAndHoldingPartEndsMechanism(t *testing.T) {
	t.Parallel()
	_, _, crank, coupler, _, _ := spanFourBar(t, func(d *api.Doc, ground, crank api.Group) bool {
		pin := uprights(t, crank)[20]
		d.Features.Sketch3D("both")
		line := d.Sketch.Line(pin.Start().Pos(), pin.End().Pos())
		d.Constrain.Coincident(line.Start(), pin.Start())
		d.Assembly.Hinge(uprights(t, ground)[0], uprights(t, crank)[0])
		return true
	})
	if got := names(crank.AsLink().Mechanism()); !slices.Equal(got, []string{"crank"}) {
		t.Errorf("mechanism of the crank %v, want the crank alone", got)
	}
	if got := names(coupler.AsLink().Mechanism()); !slices.Equal(got, []string{"coupler", "rocker"}) {
		t.Errorf("mechanism of the coupler %v, want the coupler and the rocker", got)
	}
}
