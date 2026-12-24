package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/platform"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// TestRelinkedToOtherKind puts a point on each face of a linked part in
// turn, and has the part's file replaced by one of lines alone. Whatever
// entity has the face's place then, the drawing is drawn, and a
// constraint on no face is gone from it and listed.
func TestRelinkedToOtherKind(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	save := func(name string, draw func(d *api.Doc)) string {
		d := api.New()
		draw(d)
		path := filepath.Join(dir, name)
		if err := d.File.Save(path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	block := save("block.tlspr", func(d *api.Doc) {
		d.Sketch.Rect(api.V(0, 0, 0), api.V(10, 10, 0))
		d.Features.Extrude(10, "")
	})
	// A step of a slanting sketch: its copies stand where the block's
	// faces were.
	other := save("lines.tlspr", func(d *api.Doc) {
		for i := range 8 {
			x := float64(i)
			d.Sketch.Line(api.V(x, 0, 0), api.V(x+3, 9, 0))
		}
		d.Features.Translate(3, api.V(0, 0, 5), "")
	})
	faces, listed := 0, 0
	for k := 0; ; k++ {
		ss, p := newTestApp(t)
		d := api.NewDoc(ss.ScriptHost())
		part, err := d.Assembly.Link(block, "part")
		if err != nil {
			t.Fatal(err)
		}
		var of []core.HEntity
		for i := range ss.SK.Entities {
			if e := &ss.SK.Entities[i]; e.IsFace() && e.Group == part.H {
				of = append(of, e.H)
			}
		}
		if k == len(of) {
			break
		}
		faces++
		d.Features.Sketch3D("")
		d.Constrain.On(d.Sketch.Point(api.V(20, 20, 20)), d.Entity(of[k].V))
		part.AsLink().SetFile(other)
		// The message that says what went.
		p.DialogResponses = append(p.DialogResponses, platform.ResponseOK)
		ss.ScriptHost().Regenerate()
		ss.GW.Paint()
		for i := range ss.SK.Constraints {
			c := &ss.SK.Constraints[i]
			if c.Type == core.ConstraintPtOnFace && !ss.SK.MustEntity(c.EntityA).IsFace() {
				t.Errorf("face %d: the point is on an entity of type %d", k, ss.SK.MustEntity(c.EntityA).Type)
			}
		}
		for _, b := range ss.SK.BrokenReferences {
			if strings.Contains(b.String(), "pt-on-face") {
				listed++
			}
		}
	}
	if faces == 0 || listed != faces {
		t.Errorf("%d of %d constraints are listed as broken", listed, faces)
	}
}
