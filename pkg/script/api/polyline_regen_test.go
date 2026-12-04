package api

import "testing"

// countingHost counts the regenerations a script makes.
type countingHost struct {
	Host
	regenerations int
}

func (c *countingHost) Regenerate() {
	c.regenerations++
	c.Host.Regenerate()
}

// TestPolylineRegeneratesOnce draws a closed polyline in a sketch after
// a solid, and locks its corners. Polyline solves the sketch once,
// before its first line, not after each line and join. Drawn one line
// at a time, with the sketch solved between, it comes out the same.
func TestPolylineRegeneratesOnce(t *testing.T) {
	t.Parallel()
	points := []Vec{V(5, 5, 0), V(15, 5, 0), V(15, 12, 0), V(10, 16, 0), V(5, 12, 0)}
	draw := func(oneByOne bool) (d *Doc, host *countingHost, lines []Entity) {
		d = New()
		host = &countingHost{Host: d.h}
		d.h = host
		d.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))
		d.Features.Extrude(5, "plate")
		d.Features.SketchIn(d.Workplane("XY"), "outline")
		d.Sketch.Line(V(30, 2, 0), V(35, 2, 0)) // leaves a regeneration pending
		host.regenerations = 0
		if !oneByOne {
			lines = d.Sketch.Polyline(true, points...)
			return d, host, lines
		}
		for i := range points {
			lines = append(lines, d.Sketch.Line(points[i], points[(i+1)%len(points)]))
			lines[i].Start().Pos()
		}
		for i := range lines {
			d.Constrain.Coincident(lines[i].End(), lines[(i+1)%len(lines)].Start())
			lines[i].Start().Pos()
		}
		return d, host, lines
	}
	d, host, lines := draw(false)
	if host.regenerations != 1 {
		t.Errorf("Polyline regenerated %d times, want 1", host.regenerations)
	}
	for _, l := range lines {
		d.Constrain.Lock(l.Start())
	}
	ref, refHost, refLines := draw(true)
	if refHost.regenerations < len(points) {
		t.Errorf("drawn one by one with reads between, regenerated only %d times", refHost.regenerations)
	}
	for _, l := range refLines {
		ref.Constrain.Lock(l.Start())
	}
	g, rg := d.Active(), ref.Active()
	// The free line left pending has 4 degrees of freedom.
	if g.Dof() != 4 || !g.Solved() || g.Dof() != rg.Dof() {
		t.Errorf("%d DOF, solved %v; one by one %d DOF", g.Dof(), g.Solved(), rg.Dof())
	}
	for i, l := range lines {
		if p, q := l.Start().Pos(), refLines[i].Start().Pos(); p != q || p.Minus(points[i]).Magnitude() > 1e-9 {
			t.Errorf("line %d starts at %v, one by one at %v, drawn at %v", i, p, q, points[i])
		}
	}
}

// TestLookupFindsRenamedGroup looks a group up, without the
// regeneration the rename leaves pending, by a name it was given
// since the last regeneration, and by the name it had.
func TestLookupFindsRenamedGroup(t *testing.T) {
	t.Parallel()
	d := New()
	d.Sketch.Rect(V(0, 0, 0), V(10, 10, 0))
	g := d.Features.Extrude(5, "block")
	g.SetName("renamed")
	if got := d.Group("renamed"); got.H != g.H {
		t.Errorf("group by its new name: %v, want %v", got.H, g.H)
	}
	if got := d.Group("block"); got.H.V != 0 {
		t.Errorf("group by its old name: %v", got.H)
	}
}
