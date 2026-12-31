package sketch_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// halfRound is a right triangle, its short sides 50 and 100, with an arc
// of radius 25 on the side of 50: the arc's centre has one place, on that
// side, where its equations lose a freedom. All of it is free to move. It
// stands askew, as it was drawn: set square to the axes, the equations
// lose the freedom to the bit, the rank test drops one, and few drags go
// wrong.
type halfRound struct {
	d          *api.Doc
	sk         *sketch.Sketch
	h          *dragHooks
	hypotenuse api.Entity
	short      api.Entity
	arc        api.Entity
}

func newHalfRound() *halfRound {
	d, sk, h := followDoc(false)
	f := &halfRound{d: d, sk: sk, h: h}
	a := api.V(55.54807242836774, -124.86897789460284, 0)
	b := api.V(162.23075998198132, -91.42044763778422, 0)
	c := api.V(63.50519783636301, -75.50619682179368, 0)
	d.Batch(func() {
		f.hypotenuse = d.Sketch.Line(a, b)
		long := d.Sketch.Line(b, c)
		f.short = d.Sketch.Line(c, a)
		f.arc = d.Sketch.Arc(api.V(59.5263181100353, -100.18753625535919, 0), c, a)
		d.Constrain.Coincident(f.hypotenuse.End(), long.Start())
		d.Constrain.Coincident(long.End(), f.short.Start())
		d.Constrain.Coincident(f.hypotenuse.Start(), f.short.End())
		d.Constrain.Perpendicular(f.short, long)
		d.Constrain.Coincident(f.short.Start(), f.arc.Start())
		d.Constrain.Coincident(f.short.End(), f.arc.End())
		d.Constrain.Length(f.short, 50)
		d.Constrain.Radius(f.arc, 25)
		d.Constrain.Length(long, 100)
	})
	d.Edit.Regen()
	return f
}

// heading is the direction of the short side, in degrees.
func (f *halfRound) heading() float64 {
	a, b := f.short.Start().Pos(), f.short.End().Pos()
	return math.Atan2(b.Y-a.Y, b.X-a.X) * 180 / math.Pi
}

// turn is twice the triangle's area, signed by the way it is turned.
func (f *halfRound) turn() float64 {
	return cross2(f.hypotenuse.Start().Pos(), f.hypotenuse.End().Pos(), f.short.Start().Pos())
}

// drag drags p 300 mm toward dir degrees, in moves of step mm, and says
// what first went wrong: a move that did not solve, that turned the
// triangle over, or that turned it round by more than the point's move
// can across the short side, twice over.
func (f *halfRound) drag(p api.Entity, dir, step float64) error {
	from := p.Pos()
	heading, turn := f.heading(), f.turn()
	limit := 20 + 2*step/50*180/math.Pi
	sin, cos := math.Sincos(dir * math.Pi / 180)
	for r := step; r <= 300; r += step {
		dragTo(f.d, f.sk, f.h, p, api.V(from.X+r*cos, from.Y+r*sin, 0))
		now := f.heading()
		by := math.Abs(math.Remainder(now-heading, 360))
		switch {
		case !activeSolved(f.sk):
			return fmt.Errorf("at %g mm the sketch did not solve", r)
		case f.turn()*turn < 0:
			return fmt.Errorf("at %g mm the triangle turned over", r)
		case by > limit:
			return fmt.Errorf("at %g mm the triangle turned by %.0f°", r, by)
		}
		heading = now
	}
	// The point follows the mouse, not left behind by moves refused.
	to := api.V(from.X+300*cos, from.Y+300*sin, 0)
	if d := math.Hypot(p.Pos().X-to.X, p.Pos().Y-to.Y); d > 5 {
		return fmt.Errorf("the point ended %.1f mm from the mouse", d)
	}
	return nil
}

var halfRoundGrid = sweep.Grid{Axes: []sweep.Axis{
	sweep.Floats("dir", 0, 15, 30, 45, 60, 75, 90, 105, 120, 135, 150, 165,
		180, 195, 210, 225, 240, 255, 270, 285, 300, 315, 330, 345),
	sweep.Floats("step", 1, 5, 20, 60),
	sweep.Bools("corner"),
}, Sample: 64, Parallel: true}

// A figure whose equations lose a freedom where it stands follows the
// mouse: it neither turns over nor turns half round at a move, dragged by
// the arc's end or by the triangle's far corner.
func TestDragHalfRoundFollows(t *testing.T) {
	t.Parallel()
	halfRoundGrid.Run(func(p sweep.Point) error {
		f := newHalfRound()
		by := f.arc.End()
		if p.Bool("corner") {
			by = f.hypotenuse.End()
		}
		return f.drag(by, p.Float("dir"), p.Float("step"))
	}).Require(t)
}
