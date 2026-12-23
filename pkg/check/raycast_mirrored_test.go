package check_test

import (
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/check"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// mirroredCase is two loops turned about the y axis: rectangles 6 high
// on XY from x a0 to a1 and b0 to b1, or with r > 0 circles of radius r
// about (a0, 3) and (b0, 3); with lean, rectangles on the plane x = 5
// from z a0 to a1 and its mirror image, z -a0 to -a1, which turn about y
// onto each other's circles though the plane does not hold the axis.
type mirroredCase struct {
	kind           string // lathe, revolve or helix
	degrees, pitch float64
	a0, a1, b0, b1 float64
	r              float64
	lean           bool
}

func (c mirroredCase) build(d *api.Doc) {
	d.Edit.SetChordTolerance(0.01)
	var axis api.Entity
	if c.lean {
		d.Features.Sketch3D("")
		axis = d.Sketch.Line(api.V(0, 0, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		at := d.Sketch.Point(api.V(5, 0, 0))
		d.Features.SketchAt(at, api.V(0, 0, 1), api.V(0, 1, 0), "")
		d.Sketch.Rect(api.V(5, 0, c.a0), api.V(5, 6, c.a1))
		d.Sketch.Rect(api.V(5, 0, -c.a0), api.V(5, 6, -c.a1))
	} else {
		d.Features.SketchIn(d.Workplane("XY"), "")
		axis = d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
		axis.SetConstruction(true)
		if c.r > 0 {
			d.Sketch.Circle(api.V(c.a0, 3, 0), c.r)
			d.Sketch.Circle(api.V(c.b0, 3, 0), c.r)
		} else {
			d.Sketch.Rect(api.V(c.a0, 0, 0), api.V(c.a1, 6, 0))
			d.Sketch.Rect(api.V(c.b0, 0, 0), api.V(c.b1, 6, 0))
		}
	}
	switch c.kind {
	case "lathe":
		d.Features.Lathe(axis, "")
	case "revolve":
		d.Features.Revolve(axis, c.degrees, "")
	case "helix":
		d.Features.Helix(axis, c.degrees, c.pitch*c.degrees/360, "")
	}
}

// Loops on opposite sides of the axis whose turned shapes overlap or
// touch are united into one solid: a rectangle and its mirror image
// lathed make the one ring, not two coincident ones; rectangles whose
// rings touch along a cylinder, or overlap in part; two circles making
// one torus; mirrored rectangles on a plane leaning to the axis; a
// revolve of half a turn, whose halves meet at their ends; revolves past
// half a turn, each loop's solid running into the other's (since
// 2026-11-29: the ring, the rings touching, the torus, the leaning pair);
// helices whose pitch brings each loop's turn into the other's, or onto
// it, touching (since 2026-12-06), and half into it, or over a turn and
// a half (since 2026-12-08); and, apart, rings and helices as
// before. Each is sound, agrees with the oracle ray by ray and has the
// ring's volume, or the helices' less what they share. Before, they
// were made as solids appended: the mirrored rectangles 452 mm³ where
// the ring is 226, failing Check Solid; and the revolves past half a
// turn and the helices meeting were refused.
func TestOracleMirroredLoopsUnited(t *testing.T) {
	t.Parallel()
	ring := func(r0, r1 float64) float64 { return math.Pi * (r1*r1 - r0*r0) * 6 }
	// A turn of the helix at a pitch of 10 runs 1 into the other's,
	// along all of each but half a turn at either end: a band 1 by 2
	// carried round 3 from the axis, a turn in all.
	band := 2 * 2 * math.Pi * 3
	// Below a pitch of 12 each turn shares with the other's a band 6
	// less half the pitch high, along all of each but half a turn at
	// either end.
	shared := func(pitch, degrees float64) float64 {
		return 2 * 2 * 3 * (6 - pitch/2) * (degrees - 180) * math.Pi / 180
	}
	for name, c := range map[string]struct {
		mirroredCase
		want      float64
		onlyShort bool
	}{
		"mirrored":             {mirroredCase{kind: "lathe", a0: 2, a1: 4, b0: -4, b1: -2}, ring(2, 4), true},
		"touching":             {mirroredCase{kind: "lathe", a0: 2, a1: 4, b0: -6, b1: -4}, ring(2, 6), false},
		"overlap":              {mirroredCase{kind: "lathe", a0: 2, a1: 4, b0: -5, b1: -3}, ring(2, 5), false},
		"circles":              {mirroredCase{kind: "lathe", a0: 3, b0: -3, r: 1.5}, 2 * math.Pi * math.Pi * 3 * 1.5 * 1.5, false},
		"lean":                 {mirroredCase{kind: "lathe", a0: 1, a1: 3, lean: true}, math.Pi * (34 - 26) * 6, true},
		"half turn":            {mirroredCase{kind: "revolve", degrees: 180, a0: 2, a1: 4, b0: -4, b1: -2}, ring(2, 4), false},
		"apart":                {mirroredCase{kind: "lathe", a0: 2, a1: 4, b0: -8, b1: -6}, ring(2, 4) + ring(6, 8), false},
		"helix apart":          {mirroredCase{kind: "helix", degrees: 360, pitch: 20, a0: 2, a1: 4, b0: -4, b1: -2}, 2 * ring(2, 4), false},
		"helix":                {mirroredCase{kind: "helix", degrees: 360, pitch: 10, a0: 2, a1: 4, b0: -4, b1: -2}, 2*ring(2, 4) - band, false},
		"helix touches":        {mirroredCase{kind: "helix", degrees: 720, pitch: 12, a0: 2, a1: 4, b0: -4, b1: -2}, 4 * ring(2, 4), false},
		"helix half into":      {mirroredCase{kind: "helix", degrees: 360, pitch: 11, a0: 2, a1: 4, b0: -4, b1: -2}, 2*ring(2, 4) - shared(11, 360), false},
		"helix 10 turn a half": {mirroredCase{kind: "helix", degrees: 540, pitch: 10, a0: 2, a1: 4, b0: -4, b1: -2}, 3*ring(2, 4) - shared(10, 540), false},
		"helix touches 1.5":    {mirroredCase{kind: "helix", degrees: 540, pitch: 12, a0: 2, a1: 4, b0: -4, b1: -2}, 3 * ring(2, 4), false},
		"revolve 270":          {mirroredCase{kind: "revolve", degrees: 270, a0: 2, a1: 4, b0: -4, b1: -2}, ring(2, 4), true},
		"revolve 200 touching": {mirroredCase{kind: "revolve", degrees: 200, a0: 2, a1: 4, b0: -6, b1: -4}, ring(2, 6) * 200 / 360, false},
		"revolve 300 torus":    {mirroredCase{kind: "revolve", degrees: 300, a0: 3, b0: -3, r: 1.5}, 2 * math.Pi * math.Pi * 3 * 1.5 * 1.5, false},
		"lean revolve 200":     {mirroredCase{kind: "revolve", degrees: 200, a0: 1, a1: 3, lean: true}, leanRevolved(200), false},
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
			if v := meshVolume(d); !near(v, c.want, 3e-3) {
				t.Errorf("the mesh's volume %g, want %g", v, c.want)
			}
			if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
				t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
			}
		})
	}
}

// leanRevolved is the volume of the mirrored rectangles on the plane
// x = 5, z 1 to 3 and -3 to -1, y 0 to 6, revolved about y by degrees,
// more than the angle between them: at a distance rho from the axis
// they lie at angles of plus and minus a = atan(sqrt(rho² - 25) / 5)
// from the plane through x, and the union spans degrees plus 2a there.
func leanRevolved(degrees float64) float64 {
	turn := degrees * math.Pi / 180
	f := func(rho float64) float64 { return 6 * (turn + 2*math.Atan(math.Sqrt(rho*rho-25)/5)) * rho }
	lo, hi, n := math.Sqrt(26), math.Sqrt(34), 1000
	h := (hi - lo) / float64(n)
	sum := f(lo) + f(hi)
	for i := 1; i < n; i++ {
		w := 2.0
		if i%2 == 1 {
			w = 4
		}
		sum += w * f(lo+float64(i)*h)
	}
	return sum * h / 3
}

// A ring inside another's turned shape, from loops on opposite sides of
// the axis, is the larger ring: x 2 to 4 and y 1 to 5 inside x -5 to -1
// and y 0 to 6. Before, it was made of both appended, 603 mm³ where the
// ring is 452, and passed Check Solid: no surface crossed another.
func TestOracleMirroredLoopInside(t *testing.T) {
	t.Parallel()
	d := api.New()
	d.Edit.SetChordTolerance(0.01)
	d.Features.SketchIn(d.Workplane("XY"), "")
	axis := d.Sketch.Line(api.V(0, -8, 0), api.V(0, 10, 0))
	axis.SetConstruction(true)
	d.Sketch.Rect(api.V(2, 1, 0), api.V(4, 5, 0))
	d.Sketch.Rect(api.V(-5, 0, 0), api.V(-1, 6, 0))
	d.Features.Lathe(axis, "")
	if p := d.Active().Problem(); p != "" {
		t.Fatalf("the kernel refused it: %s", p)
	}
	if v, want := meshVolume(d), math.Pi*24*6; !near(v, want, 3e-3) {
		t.Errorf("the mesh's volume %g, want %g", v, want)
	}
	if diffs := oracleOf(t, d).Diff(meshOf(d), 24, 0.03); len(diffs) != 0 {
		t.Errorf("%d rays disagree with the mesh, as %+v", len(diffs), diffs[0])
	}
}

// Loops on opposite sides of the axis whose turned shapes overlap where
// the Boolean can't unite them are refused by name, the problem marked
// where they meet: a leaning pair revolved a quarter turn (the helices
// whose loops run into or onto each other's turns are united, since
// 2026-12-06 and 2026-12-08). Before, each was made as two solids appended, which
// Check Solid failed: the revolve of 270° 339 mm³ where the solid is
// 227 (united since 2026-11-29).
func TestOracleMirroredLoopsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]mirroredCase{
		"lean revolve": {kind: "revolve", degrees: 90, a0: 1, a1: 3, lean: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			c.build(d)
			sk := d.Host().Sketch()
			sk.GenerateAll()
			g := sk.Group(sk.ActiveGroup())
			if !strings.HasPrefix(g.Problem.Msg, sketch.ErrTurnedProfilesOverlap.Error()) {
				t.Fatalf("problem %q, want that the loops overlap", g.Problem.Msg)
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
