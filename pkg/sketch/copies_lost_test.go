package sketch_test

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/script/api"
)

// solidIs requires g's solid so far to be sound and of volume want.
func solidIs(t *testing.T, g api.Group, want float64, what string) {
	t.Helper()
	if r := g.Analyze().Check(); !r.Sound() || math.Abs(r.Volume-want) > 1e-6 {
		t.Errorf("%s: %s, want a volume of %g", what, r.String(), want)
	}
	if m := g.Analyze().MassProperties(); math.Abs(m.Volume-want) > 1e-6 {
		t.Errorf("%s: the parts weighed have a volume of %g, want %g", what, m.Volume, want)
	}
	if g.ForceToMesh() {
		return
	}
	if rc := g.Analyze().RayCheck(); len(rc.Disagree) > 0 {
		t.Errorf("%s: the ray-cast oracle disagrees on %d of %d rays", what, len(rc.Disagree), rc.Rays)
	}
}

// saysLost requires g to say that its copies would leave out lost.
func saysLost(t *testing.T, g, lost api.Group, what string) {
	t.Helper()
	if p := g.Problem(); !strings.Contains(p, "no copies are made") || !strings.Contains(p, lost.Name()) {
		t.Errorf("%s: problem %q", what, p)
	}
}

// post adds a post of 125 mm³, apart from all else, after the group src.
func post(d *api.Doc, src api.Group) api.Group {
	d.Activate(src)
	rectIn(d, "XY", "square", api.V(50, 50, 0), api.V(55, 55, 0))
	return d.Features.Extrude(5, "post")
}

// A group added between copies and what they copy: the copies, joined to
// the solid before their source, would leave its solid out of the model.
// They say so and make none, and all else stays, until the group is
// moved after them.
func TestCopiesKeepASolidBetween(t *testing.T) {
	t.Parallel()
	for name, copies := range map[string]func(d *api.Doc, path api.Entity) api.Group{
		"translate": func(d *api.Doc, _ api.Entity) api.Group {
			return d.Features.Translate(2, api.V(20, 0, 0), "copies")
		},
		"rotate": func(d *api.Doc, _ api.Entity) api.Group {
			return d.Features.Rotate(2, d.Origin(), d.Workplane("XY").Normal(), 180, "copies")
		},
		"mirror": func(d *api.Doc, _ api.Entity) api.Group {
			return d.Features.Mirror(d.Workplane("YZ"), "copies")
		},
		"mirror of the solid": func(d *api.Doc, _ api.Entity) api.Group {
			m := d.Features.Mirror(d.Workplane("YZ"), "copies")
			m.AsMirror().SetMirrorSolid(true)
			return m
		},
		"pattern": func(d *api.Doc, path api.Entity) api.Group {
			return d.Features.PatternAlongPath([]api.Entity{path}, 2, "copies")
		},
		"triangles": func(d *api.Doc, _ api.Entity) api.Group {
			g := d.Features.Translate(2, api.V(20, 0, 0), "copies")
			g.SetForceToMesh(true)
			return g
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := api.New()
			d.Features.SketchIn(d.Workplane("XY"), "path")
			path := d.Sketch.Line(api.V(15, -20, 0), api.V(45, -20, 0))
			path.SetConstruction(true)
			rectIn(d, "XY", "base", api.V(10, 0, 0), api.V(20, 10, 0))
			src := d.Features.Extrude(5, "block")
			c := copies(d, path)
			if p := c.Problem(); p != "" {
				t.Fatalf("with nothing between: %s", p)
			}
			solidIs(t, c, 1000, "with nothing between")

			between := post(d, src)
			d.Activate(c)
			saysLost(t, c, between, "with a post between")
			solidIs(t, c, 625, "with a post between")
			lost := saved(t, d)
			back := roundTrip(t, d)
			saysLost(t, back.Group("copies"), back.Group("post"), "read back")

			step(d)
			if _, err := between.History().MoveToEndWithSources(); err != nil {
				t.Fatal(err)
			}
			after := saved(t, d)
			if !d.Edit.Undo() || !bytes.Equal(saved(t, d), lost) {
				t.Error("undoing the move doesn't come back to the post between")
			}
			saysLost(t, c, between, "undone")
			solidIs(t, c, 625, "undone")
			if !d.Edit.Redo() || !bytes.Equal(saved(t, d), after) {
				t.Error("redoing the move doesn't come back to the post after")
			}
			d.Activate(between)
			if p := c.Problem(); p != "" {
				t.Errorf("with the post after: %s", p)
			}
			solidIs(t, c, 1000, "the copies with the post after")
			solidIs(t, between, 1125, "with the post after")
		})
	}
}

// Copies of copies are joined to the solid before the first source: they
// too would leave out a group between that and the first copies. A group
// that changes nothing is none to lose, and a group after both is kept.
func TestCopiesOfCopiesKeepASolidBetween(t *testing.T) {
	t.Parallel()
	d := api.New()
	src := block(d, 10, 0, 20, 10, 5)
	row := d.Features.Translate(2, api.V(20, 0, 0), "row")
	rows := d.Features.Translate(2, api.V(0, 20, 0), "rows")
	d.Activate(src)
	rectIn(d, "XY", "only a sketch", api.V(0, 40, 0), api.V(5, 45, 0))
	d.Activate(rows)
	if p := rows.Problem(); p != "" {
		t.Fatalf("with a sketch between: %s", p)
	}
	solidIs(t, rows, 2000, "with a sketch between")

	between := post(d, src)
	d.Activate(rows)
	for _, g := range []api.Group{row, rows} {
		saysLost(t, g, between, g.Name())
		solidIs(t, g, 625, g.Name())
	}
	rectIn(d, "XY", "last", api.V(70, 70, 0), api.V(75, 75, 0))
	last := d.Features.Extrude(5, "last post")
	solidIs(t, last, 750, "a post after them")

	// Its solid left out, there is none to lose.
	between.SetSuppress(api.SuppressSolid)
	if p := rows.Problem(); p != "" {
		t.Errorf("with the post's solid left out: %s", p)
	}
	solidIs(t, last, 2125, "with the post's solid left out")
}

// A fillet between copies and their source changes the solid they are
// joined to.
func TestCopiesKeepAFilletBetween(t *testing.T) {
	t.Parallel()
	d := api.New()
	rect := d.Sketch.Rect(api.V(10, 0, 0), api.V(20, 10, 0))
	src := d.Features.Extrude(5, "")
	c := d.Features.Translate(2, api.V(20, 0, 0), "copies")
	d.Activate(src)
	f := d.Features.Fillet([]api.Entity{rect[0]}, 1, "round")
	d.Activate(c)
	saysLost(t, c, f, "with a fillet between")
	// The ray-cast oracle builds no fillets.
	if r, want := c.Analyze().Check(), f.Analyze().Check().Volume; !r.Sound() || r.Volume != want || want >= 500 {
		t.Errorf("with a fillet between: %s, want the filleted block's volume, %g", r.String(), want)
	}
}
