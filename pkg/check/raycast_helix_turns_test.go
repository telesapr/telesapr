package check_test

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// helixTurnsCase is a helix of two turns about the y axis, of
// rectangles on XY from x 2 to 4, each from y lo to hi; with lean, of
// one rectangle on the plane x = 5, from z 1 to 3, y lo to hi, which
// turns about y though its plane does not hold it.
type helixTurnsCase struct {
	pitch float64
	ys    [][2]float64
	lean  bool
}

func (c helixTurnsCase) build(d *api.Doc) {
	d.Edit.SetChordTolerance(0.01)
	var axis api.Entity
	if c.lean {
		d.Features.Sketch3D("")
		axis = d.Sketch.Line(api.V(0, 0, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		at := d.Sketch.Point(api.V(5, 0, 0))
		d.Features.SketchAt(at, api.V(0, 0, 1), api.V(0, 1, 0), "")
		for _, y := range c.ys {
			d.Sketch.Rect(api.V(5, y[0], 1), api.V(5, y[1], 3))
		}
	} else {
		d.Features.SketchIn(d.Workplane("XY"), "")
		axis = d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		for _, y := range c.ys {
			d.Sketch.Rect(api.V(2, y[0], 0), api.V(4, y[1], 0))
		}
	}
	d.Features.Helix(axis, 720, 2*c.pitch, "")
}

// turnsVolume is the volume of the helix of two turns at the pitch of
// rectangles on XY from x 2 to 4, each from y lo to hi: in each
// direction about the axis, the length the rectangles' turns cover
// along it, their overlaps once, times the rectangle's moment about the
// axis, 6.
func turnsVolume(pitch float64, ys [][2]float64) float64 {
	const n, turns = 3600, 2
	v := 0.0
	for s := range n {
		psi := 2 * math.Pi * (float64(s) + 0.5) / n
		var iv [][2]float64
		for th := psi; th < turns*2*math.Pi; th += 2 * math.Pi {
			for _, y := range ys {
				z := pitch * th / (2 * math.Pi)
				iv = append(iv, [2]float64{z + y[0], z + y[1]})
			}
		}
		slices.SortFunc(iv, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
		covered, top := 0.0, math.Inf(-1)
		for _, x := range iv {
			if lo := math.Max(x[0], top); x[1] > lo {
				covered += x[1] - lo
			}
			top = math.Max(top, x[1])
		}
		v += 6 * covered * 2 * math.Pi / n
	}
	return v
}

// A helix whose turns overlap one another, no point in more than two of
// them, is the union of its pieces of half a turn (since 2026-12-08),
// sound, agreeing with the oracle ray by ray and of the volume the turns
// cover: a rectangle 6 high at a pitch of 4, whose next turn comes 2
// into it; one exactly 4 high, each turn's top lying on the next one's
// foot; two rectangles 2 high, 0.5 apart, the lower's next turn reaching
// into the upper; a rectangle 6 high at a pitch of 3, each turn's top on
// the foot of the turn after next; and a rectangle 4.2 high on a plane
// leaning to the axis. They were refused since 2026-11-29; before, each
// was made as one sweep crossing or lying on itself, which Check Solid
// failed: the first 452 mm³ where the oracle's solid is 377, the two
// loops 302 where it is 283.
func TestOracleHelixTurnsUnited(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		helixTurnsCase
		onlyShort bool
	}{
		"one loop":  {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 6}}}, true},
		"on itself": {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 4}}}, false},
		"two loops": {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 2}, {2.5, 4.5}}}, false},
		"two deep":  {helixTurnsCase{pitch: 3, ys: [][2]float64{{0, 6}}}, false},
		"lean":      {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 4.2}}, lean: true}, false},
	} {
		if sweep.Thin() && !c.onlyShort {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			c.build(d)
			if p := d.Active().Problem(); p != "" {
				t.Fatalf("the kernel refused it: %s", p)
			}
			sk := d.Host().Sketch()
			if r := check.Group(sk, sk.Group(sk.ActiveGroup())); !r.Sound() {
				t.Errorf("not sound: %s", r.Summary())
			}
			if want := turnsVolume(c.pitch, c.ys); !c.lean && !near(meshVolume(d), want, 3e-3) {
				t.Errorf("the mesh's volume %g, want %g", meshVolume(d), want)
			}
			if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
				t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
			}
		})
	}
}

// A helix of twenty turns whose turns overlap, a rectangle 6 high at a
// pitch of 4, is the union of its forty half turns, sound, agreeing
// with the oracle ray by ray and of the volume the turns cover: the
// rectangle's moment about the axis, 6, times 6 for the first turn and
// the pitch for each after it, in each direction. The half turns were
// united one at a time into the shell so far, 16 s of wall time at
// twenty turns and 35 at forty on 32 processors (2026-12-10); they are
// united as a balanced tree now, a level's unions at once (joinPairwise,
// pkg/sketch). In HEAVY.
func TestOracleHelixManyTurnsUnited(t *testing.T) {
	t.Parallel()
	const turns, pitch = 20, 4.0
	d := api.New()
	d.Edit.SetChordTolerance(0.01)
	d.Features.SketchIn(d.Workplane("XY"), "")
	axis := d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
	axis.SetConstruction(true)
	d.Sketch.Rect(api.V(2, 0, 0), api.V(4, 6, 0))
	d.Features.Helix(axis, 360*turns, turns*pitch, "")
	if p := d.Active().Problem(); p != "" {
		t.Fatalf("the kernel refused it: %s", p)
	}
	sk := d.Host().Sketch()
	if r := check.Group(sk, sk.Group(sk.ActiveGroup())); !r.Sound() {
		t.Errorf("not sound: %s", r.Summary())
	}
	if want := 6 * 2 * math.Pi * (6 + pitch*(turns-1)); !near(meshVolume(d), want, 3e-3) {
		t.Errorf("the mesh's volume %g, want %g", meshVolume(d), want)
	}
	if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
		t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
	}
}

// A helix whose turns lie three deep over one another is refused by
// name, the problem marked where they meet: a rectangle 6 high at a
// pitch of 2.5, or of 2, its top on the foot of the third turn on. The
// union of its pieces of half a turn left a cap's edge open where the
// corner of another cap lay on it (2026-12-08), and is not tried.
func TestOracleHelixTurnsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]helixTurnsCase{
		"three deep": {pitch: 2.5, ys: [][2]float64{{0, 6}}},
		"on itself":  {pitch: 2, ys: [][2]float64{{0, 6}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			c.build(d)
			sk := d.Host().Sketch()
			sk.GenerateAll()
			g := sk.Group(sk.ActiveGroup())
			if !strings.HasPrefix(g.Problem.Msg, sketch.ErrHelixTurnsOverlap.Error()) {
				t.Fatalf("problem %q, want that the turns overlap", g.Problem.Msg)
			}
			if !g.Problem.HasPoint {
				t.Error("the problem marks no point")
			}
			if n := len(g.ThisShell.Surface); n != 0 {
				t.Errorf("a refused group made %d surfaces", n)
			}
		})
	}
}

// A helix whose turns come close to one another is made, sound and
// agreeing with the oracle ray by ray: a rectangle 3.9 high at a pitch
// of 4; two rectangles 1.5 high, 0.5 apart, the lower's next turn short
// of the upper; and a rectangle 3.9 high on a plane leaning to the
// axis, whose extent along the axis, 4.12, is more than the pitch,
// though each turn's section is 3.9 high.
func TestOracleHelixTurnsClear(t *testing.T) {
	t.Parallel()
	turns := func(h float64) float64 { return 2 * 2 * math.Pi * 3 * 2 * h }
	for name, c := range map[string]struct {
		helixTurnsCase
		want      float64
		onlyShort bool
	}{
		"clear":     {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 3.9}}}, turns(3.9), true},
		"two loops": {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 1.5}, {2, 3.5}}}, turns(3), false},
		"lean":      {helixTurnsCase{pitch: 4, ys: [][2]float64{{0, 3.9}}, lean: true}, 0, false},
	} {
		if testing.Short() && !c.onlyShort {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			c.build(d)
			if p := d.Active().Problem(); p != "" {
				t.Fatalf("the kernel refused it: %s", p)
			}
			sk := d.Host().Sketch()
			if r := check.Group(sk, sk.Group(sk.ActiveGroup())); !r.Sound() {
				t.Errorf("not sound: %s", r.Summary())
			}
			if v := meshVolume(d); c.want > 0 && !near(v, c.want, 3e-3) {
				t.Errorf("the mesh's volume %g, want %g", v, c.want)
			}
			if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
				t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
			}
		})
	}
}

// A ridge whose foot spans exactly the pitch, its turns touching at the
// foot's ends along a curve as a thread's do, is made, and united with
// the tube its foot lies in is sound and agrees with the oracle: a
// trapezoid from y 0 to 4 at x 2.2, its crest from 1.5 to 2.5 at x 3,
// at a pitch of 4, on a tube from x 1 to 2.5.
func TestOracleHelixTurnsTouchAtFoot(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Edit.SetChordTolerance(0.01)
	d.Features.SketchIn(d.Workplane("XY"), "")
	axis := d.Sketch.Line(api.V(0, -8, 0), api.V(0, 12, 0))
	axis.SetConstruction(true)
	d.Sketch.Rect(api.V(1, -6, 0), api.V(2.5, 14, 0))
	d.Features.Lathe(axis, "")
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Polyline(true, api.V(2.2, 0, 0), api.V(3, 1.5, 0), api.V(3, 2.5, 0), api.V(2.2, 4, 0))
	d.Features.Helix(axis, 720, 8, "")
	if p := d.Active().Problem(); p != "" {
		t.Fatalf("the kernel refused it: %s", p)
	}
	sk := d.Host().Sketch()
	if r := check.Group(sk, sk.Group(sk.ActiveGroup())); !r.Sound() {
		t.Errorf("not sound: %s", r.Summary())
	}
	if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
		t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
	}
}
