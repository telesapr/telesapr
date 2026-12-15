package sketch_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// checkKind is one of the three checks that can be stopped, run on a
// sketch with a context and without: what it returns is compared as a
// whole, so that a stopped check and a plain one are told apart by
// anything they give.
type checkKind struct {
	name  string
	run   func(ctx context.Context, sk *sketch.Sketch) (any, error)
	plain func(sk *sketch.Sketch) any
	// stopped is the error type the check gives, by its message.
	stopped string
	// small makes a sketch the check takes a moment over; where it is nil
	// that is the screw and its nuts.
	small func(t *testing.T) *sketch.Sketch
}

func checkKinds() []checkKind {
	return []checkKind{
		{"Clearances",
			func(ctx context.Context, sk *sketch.Sketch) (any, error) {
				return sk.ClearancesContext(ctx, sk.ActiveGroup(), 0)
			},
			func(sk *sketch.Sketch) any { return sk.Clearances(sk.ActiveGroup(), 0) },
			"clearance check was stopped", nil},
		{"ClearancesWithin",
			func(ctx context.Context, sk *sketch.Sketch) (any, error) {
				return sk.ClearancesWithinContext(ctx, sk.ActiveGroup(), 0)
			},
			func(sk *sketch.Sketch) any { return sk.ClearancesWithin(sk.ActiveGroup(), 0) },
			"clearance check was stopped", nil},
		{"WallThickness",
			func(ctx context.Context, sk *sketch.Sketch) (any, error) {
				return sk.WallThicknessContext(ctx, sk.ActiveGroup(), 0.5)
			},
			func(sk *sketch.Sketch) any {
				r, err := sk.WallThickness(sk.ActiveGroup(), 0.5)
				if err != nil {
					panic(err)
				}
				return r
			},
			"wall check was stopped", smallPlates},
	}
}

// smallPlates is two blocks, one with a hole through it, side by side.
func smallPlates(t *testing.T) *sketch.Sketch {
	t.Helper()
	d := api.New()
	for i := range 2 {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(float64(30*i), 0, 0), api.V(float64(30*i+20), 20, 0))
		d.Features.Extrude(10, "").SetCombine(api.Assemble)
	}
	d.Groups()
	return d.Host().Sketch()
}

// madeSketch is the screw and its nuts as a sketch whose solids are made.
func madeSketch(t *testing.T) *sketch.Sketch {
	t.Helper()
	d := linkedScrew(t)
	d.Groups()
	return d.Host().Sketch()
}

// TestClearanceChecksStopped stops each check at moments spread over all
// of it: it ends within a few calls of the context, says that it was
// stopped, and leaves the sketch to be checked again with the answer of
// a sketch that was never stopped, also of the one a check that came to
// its end left.
func TestClearanceChecksStopped(t *testing.T) {
	t.Parallel()
	for _, k := range checkKinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			build := madeSketch
			if k.small != nil {
				build = k.small
			}
			sk := build(t)
			want := k.plain(build(t))
			whole := &countedCtx{Context: context.Background(), at: 1 << 40}
			got, err := k.run(whole, sk)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("unstopped context: error %v, result differs from the plain call: %v", err, !reflect.DeepEqual(got, want))
			}
			calls := whole.calls.Load()
			moments := int64(10)
			if testing.Short() {
				moments = 3
			}
			for m := range moments {
				ctx := &countedCtx{Context: context.Background(), at: 1 + m*(calls*9/10)/(moments-1)}
				_, err := k.run(ctx, sk)
				if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), k.stopped) {
					t.Errorf("stopped at step %d of %d: error %v", ctx.at, calls, err)
				}
				if over := ctx.calls.Load() - ctx.at; over > 2000 {
					t.Errorf("stopped at step %d of %d, it went on for %d more", ctx.at, calls, over)
				}
				if again := k.plain(sk); !reflect.DeepEqual(again, want) {
					t.Fatalf("the check gives another answer after one stopped at step %d", ctx.at)
				}
			}
		})
	}
}

// TestClearanceChecksCancelled gives each check a context that is done
// already: it returns the error and nothing found, and no goroutine is
// left behind.
func TestClearanceChecksCancelled(t *testing.T) {
	// Counts goroutines of the whole process: alone.
	sk := madeSketch(t)
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancelCause(context.Background())
	cause := errors.New("enough")
	cancel(cause)
	for _, k := range checkKinds() {
		got, err := k.run(ctx, sk)
		if !errors.Is(err, cause) {
			t.Errorf("%s: error %v, want the context's cause", k.name, err)
		}
		if r, ok := got.(sketch.WallReport); ok && r.Samples != 0 || reflect.ValueOf(got).Kind() == reflect.Slice && reflect.ValueOf(got).Len() != 0 {
			t.Errorf("%s: %+v found with no time", k.name, got)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines before, %d after", before, after)
	}
}

// TestClearanceChecksStopSoon has each check's time run out in the middle
// of it, by the clock, and wants it to end soon after.
func TestClearanceChecksStopSoon(t *testing.T) {
	t.Parallel()
	for _, k := range checkKinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			if testing.Short() {
				t.Skip("takes seconds of processor")
			}
			sk := madeSketch(t)
			// Not a part of the whole check's time, taken first: on a busy
			// machine one run can take many times another's.
			after := 30 * time.Millisecond
			if k.name == "WallThickness" {
				after = 500 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), after)
			defer cancel()
			_, err := k.run(ctx, sk)
			end, _ := ctx.Deadline()
			late := time.Since(end)
			if err == nil && late < 0 {
				t.Skipf("the whole check takes less than %v: too short to be stopped in", after)
			}
			t.Logf("stopped %v after its time was up", late)
			if late > 5*time.Second {
				t.Errorf("ended %v after its time was up", late)
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("error %v, want that the time was up", err)
			}
		})
	}
}

// TestClearanceChecksStoppedKeepFound stops a check of gaps between two
// pairs: the gaps of the pairs compared are returned, nearest first.
func TestClearanceChecksStoppedKeepFound(t *testing.T) {
	t.Parallel()
	d := api.New()
	for i := range 3 {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(float64(20*i), 0, 0), api.V(float64(20*i+10), 10, 0))
		d.Features.Extrude(10, "").SetCombine(api.Assemble)
	}
	d.Groups()
	sk := d.Host().Sketch()
	whole := &countedCtx{Context: context.Background(), at: 1 << 40}
	all, err := sk.ClearancesContext(whole, sk.ActiveGroup(), 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("unstopped: %d found, %v; want 3", len(all), err)
	}
	some := false
	for at := whole.calls.Load(); at > 0 && !some; at-- {
		found, err := sk.ClearancesContext(&countedCtx{Context: context.Background(), at: at}, sk.ActiveGroup(), 0)
		if err == nil {
			t.Fatalf("stopped at step %d, no error", at)
		}
		for i := 1; i < len(found); i++ {
			if found[i-1].Gap > found[i].Gap {
				t.Fatalf("found out of order: %v", found)
			}
		}
		stopped, _ := errors.AsType[*sketch.ClearancesStopped](err)
		some = len(found) > 0 && stopped.Done < stopped.Pairs && stopped.Pairs == 3 &&
			strings.Contains(err.Error(), fmt.Sprintf("%d of 3 pairs", stopped.Done))
	}
	if !some {
		t.Error("no moment to stop at leaves some pairs found and some not checked")
	}
}

// BenchmarkClearanceChecks times each check with a context that is never
// done (no stop is called) and with one that lasts, the stop called in
// every loop.
func BenchmarkClearanceChecks(b *testing.B) {
	d := linkedScrew(&testing.T{})
	d.Groups()
	sk := d.Host().Sketch()
	for _, k := range checkKinds() {
		b.Run(k.name+"/plain", func(b *testing.B) {
			for range b.N {
				_, _ = k.run(context.Background(), sk)
			}
		})
		b.Run(k.name+"/stoppable", func(b *testing.B) {
			ctx := b.Context()
			for range b.N {
				_, _ = k.run(ctx, sk)
			}
		})
	}
}

// TestWallCheckStoppedListsOnce stops a wall check while it takes its
// points in: each is in the report once, followed onto the surfaces or
// not, so no more of them than a check that came to its end lists.
func TestWallCheckStoppedListsOnce(t *testing.T) {
	t.Parallel()
	d := api.New()
	block(d, 0, 0, 10, 10, 1)
	d.Groups()
	sk := d.Host().Sketch()
	whole := &countedCtx{Context: context.Background(), at: 1 << 40}
	all, err := sk.WallThicknessContext(whole, sk.ActiveGroup(), 5)
	if err != nil || len(all.Thin) == 0 {
		t.Fatalf("unstopped: %d thin points, %v", len(all.Thin), err)
	}
	// The last calls are the taking in, one a point.
	last := whole.calls.Load()
	for _, back := range []int64{0, 10, int64(len(all.Thin)) / 2} {
		r, err := sk.WallThicknessContext(&countedCtx{Context: context.Background(), at: last - back}, sk.ActiveGroup(), 5)
		if err == nil {
			t.Fatalf("stopped %d calls before the end, no error", back)
		}
		if len(r.Thin) != len(all.Thin) || r.Thinnest.Thickness != all.Thinnest.Thickness {
			t.Errorf("stopped %d calls before the end: %d thin points, the thinnest %g; want %d and %g",
				back, len(r.Thin), r.Thinnest.Thickness, len(all.Thin), all.Thinnest.Thickness)
		}
	}
}
