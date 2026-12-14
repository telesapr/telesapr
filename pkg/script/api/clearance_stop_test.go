package api

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestClearanceContexts checks two blocks 5 mm apart with a context that
// lasts, as the plain calls find them; with one that is done already,
// which is an error and not a drawing with nothing near; and with none,
// which the calls refuse. The drawing is checked again after.
func TestClearanceContexts(t *testing.T) {
	t.Parallel()
	d := New()
	var last Group
	for _, x := range []float64{0, 15} {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(V(x, 0, 0), V(x+10, 10, 0))
		last = d.Features.Extrude(10, "")
		last.SetCombine(Assemble)
	}
	ctx := context.Background()
	for name, c := range map[string]struct {
		plain func() []Clearance
		with  func(context.Context) ([]Clearance, error)
	}{
		"Assembly.Clearances":            {func() []Clearance { return d.Assembly.Clearances(0) }, func(c context.Context) ([]Clearance, error) { return d.Assembly.ClearancesContext(c, 0) }},
		"Assembly.ClearancesWithin":      {func() []Clearance { return d.Assembly.ClearancesWithin(0) }, func(c context.Context) ([]Clearance, error) { return d.Assembly.ClearancesWithinContext(c, 0) }},
		"GroupAnalysis.Clearances":       {func() []Clearance { return last.Analyze().Clearances(0) }, func(c context.Context) ([]Clearance, error) { return last.Analyze().ClearancesContext(c, 0) }},
		"GroupAnalysis.ClearancesWithin": {func() []Clearance { return last.Analyze().ClearancesWithin(0) }, func(c context.Context) ([]Clearance, error) { return last.Analyze().ClearancesWithinContext(c, 0) }},
	} {
		want := c.plain()
		if len(want) != 1 || want[0].Gap < 4.99 || want[0].Gap > 5.01 {
			t.Fatalf("%s: %+v, want one gap of 5 mm", name, want)
		}
		if got, err := c.with(ctx); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s with a context that lasts: %+v, %v; want %+v", name, got, err, want)
		}
		done, cancel := context.WithCancel(ctx)
		cancel()
		got, err := c.with(done)
		if _, ok := errors.AsType[*sketch.ClearancesStopped](err); !ok || !errors.Is(err, context.Canceled) || len(got) != 0 {
			t.Errorf("%s with a context done already: %+v, %v", name, got, err)
		}
		if again := c.plain(); !reflect.DeepEqual(again, want) {
			t.Errorf("%s after a stopped check: %+v, want %+v", name, again, want)
		}
		func() {
			defer func() {
				if _, ok := recover().(error); !ok {
					t.Errorf("%s with no context should panic with an error", name)
				}
			}()
			_, _ = c.with(nil) //nolint:staticcheck // SA1012: what a script gets wrong
		}()
	}
}

// TestWallThicknessContext measures a block 10 mm thick with a context
// that lasts, as WallThickness does; with one that is done already, which
// is an error that says it was stopped; and with none, which it refuses.
func TestWallThicknessContext(t *testing.T) {
	t.Parallel()
	d := New()
	d.Features.SketchIn(d.Workplane("XY"), "")
	d.Sketch.Rect(V(0, 0, 0), V(20, 20, 0))
	b := d.Features.Extrude(10, "")
	want := b.Analyze().WallThickness(0)
	got, err := b.Analyze().WallThicknessContext(context.Background(), 0)
	if err != nil || !reflect.DeepEqual(got, want) || want.Thinnest.Thickness < 9.99 || want.Thinnest.Thickness > 10.01 {
		t.Errorf("with a context that lasts: %+v, %v; want %+v of 10 mm", got, err, want)
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if r, err := b.Analyze().WallThicknessContext(done, 0); !errors.Is(err, context.Canceled) || r.Samples != 0 {
		t.Errorf("with a context done already: %+v, %v", r, err)
	} else if _, ok := errors.AsType[*sketch.WallThicknessStopped](err); !ok {
		t.Errorf("error %T, want *sketch.WallThicknessStopped", err)
	}
	if again := b.Analyze().WallThickness(0); !reflect.DeepEqual(again, want) {
		t.Errorf("after a stopped check: %+v, want %+v", again, want)
	}
	defer func() {
		if _, ok := recover().(error); !ok {
			t.Error("with no context it should panic with an error")
		}
	}()
	_, _ = b.Analyze().WallThicknessContext(nil, 0) //nolint:staticcheck // SA1012: what a script gets wrong
}
