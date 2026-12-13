package api

import (
	"context"
	"errors"
	"math"
	"testing"
)

// TestInterferencesContext checks a drawing of two blocks, 2 mm into
// each other, with a context that lasts, as Interferences finds them;
// with one that is done already, which is an error and not a drawing
// with nothing interfering, and leaves the drawing to be changed and
// checked again; and with none, which the call refuses.
func TestInterferencesContext(t *testing.T) {
	t.Parallel()
	d := New()
	var blocks []Group
	for _, x := range []float64{0, 8} {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(V(x, 0, 0), V(x+10, 10, 0))
		b := d.Features.Extrude(10, "")
		b.SetCombine(Assemble)
		blocks = append(blocks, b)
	}
	found, meshOnly, err := d.Assembly.InterferencesContext(context.Background())
	if err != nil || len(meshOnly) != 0 || len(found) != 1 || math.Abs(found[0].Volume-200) > 1e-6 {
		t.Errorf("found %+v, mesh only %v, error %v; want 200 mm³ shared", found, meshOnly, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if found, _, err := d.Assembly.InterferencesContext(ctx); !errors.Is(err, context.Canceled) || len(found) != 0 {
		t.Errorf("with a context done already: %+v, error %v", found, err)
	}
	blocks[1].SetCombine(Union)
	blocks[1].SetCombine(Assemble)
	if found, _ := d.Assembly.Interferences(); len(found) != 1 || found[0].A.H != blocks[0].H {
		t.Errorf("after a check that was stopped: %+v", found)
	}

	defer func() {
		if err, ok := recover().(error); !ok {
			t.Errorf("with no context it should panic with an error, not %v", err)
		}
	}()
	_, _, _ = d.Assembly.InterferencesContext(nil) //nolint:staticcheck // SA1012: what a script gets wrong
}
