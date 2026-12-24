package api

import (
	"slices"
	"strings"
	"testing"
)

// TestDeleteTakes asks what a delete would take: the solid made of the
// sketch, the sketch on that, and a dimension, not what only joins; and
// asking deletes nothing.
func TestDeleteTakes(t *testing.T) {
	t.Parallel()
	d := New()
	sides := d.Sketch.Rect(V(0, 0, 0), V(40, 20, 0))
	d.Constrain.Distance(sides[0].Start(), sides[0].End(), 40)
	base := d.Active()
	box := d.Features.Extrude(10, "box")
	d.Features.SketchIn(d.Workplane("XY"), "apart")
	apart := d.Active()

	if got, want := base.DeleteTakes(), []string{box.String()}; !slices.Equal(got, want) {
		t.Errorf("deleting the sketch takes %q, want %q", got, want)
	}
	if got := apart.DeleteTakes(); len(got) != 0 {
		t.Errorf("deleting a sketch nothing uses takes %q", got)
	}
	if got := sides[0].DeleteTakes(); len(got) != 1 || !strings.Contains(got[0], "distance") {
		t.Errorf("deleting the line takes %q, want its dimension alone", got)
	}
	if !box.Valid() || len(base.Constraints()) == 0 {
		t.Error("asking deleted something")
	}
}
