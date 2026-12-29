package sketch_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// countedCtx is a context that is done from the call of Err number at
// on: a check stopped at a given step of its own, whatever the machine's
// speed.
type countedCtx struct {
	context.Context
	calls atomic.Int64
	at    int64
}

func (c *countedCtx) Done() <-chan struct{} { return make(chan struct{}) }

func (c *countedCtx) Err() error {
	if c.calls.Add(1) >= c.at {
		return context.Canceled
	}
	return nil
}

// linkedScrew is the M8 screw with its nut, linked twice: once in phase,
// where their ridges collide, and once where its flanks only touch.
func linkedScrew(t *testing.T) *api.Doc {
	t.Helper()
	d := api.New()
	for _, p := range []struct {
		file, name string
		z          float64
	}{{"screw_m8", "screw", 0}, {"nut_m8", "nut", 0}, {"nut_m8", "free nut", 100}} {
		g, err := d.Assembly.Link("../../testdata/thread/"+p.file+".tlspr", p.name)
		if err != nil {
			t.Fatal(err)
		}
		if p.z != 0 {
			g.AsLink().Move(api.V(0, 0, p.z))
		}
	}
	return d
}

// TestInterferencesStopped stops a check of a screw and its nut at
// moments spread over all of it, most inside the Boolean of the two: it
// ends within a few calls of the context, always says that it was
// stopped and how far it had come, and leaves the sketch to be checked
// again with the same answer.
func TestInterferencesStopped(t *testing.T) {
	t.Parallel()
	d := linkedScrew(t)
	d.Groups()
	sk := d.Host().Sketch()
	whole := &countedCtx{Context: context.Background(), at: 1 << 40}
	want, _, err := sk.InterferencesContext(whole, sk.ActiveGroup())
	if err != nil || len(want) != 1 {
		t.Fatalf("unstopped: %d found, %v; want 1", len(want), err)
	}
	calls := whole.calls.Load()
	moments := int64(12)
	if sweep.Thin() {
		moments = 4
	}
	for k := range moments {
		ctx := &countedCtx{Context: context.Background(), at: 1 + k*(calls*9/10)/(moments-1)}
		found, _, err := sk.InterferencesContext(ctx, sk.ActiveGroup())
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "was stopped") {
			t.Errorf("stopped at step %d of %d: %d found, error %v", ctx.at, calls, len(found), err)
		}
		// The other goroutines of a loop each come to the stop once, and
		// go on to those before the one that stopped first.
		if over := ctx.calls.Load() - ctx.at; over > 2000 {
			t.Errorf("stopped at step %d of %d, it went on for %d more", ctx.at, calls, over)
		}
	}
	got, _ := sk.Interferences(sk.ActiveGroup())
	if !reflect.DeepEqual(got, want) {
		t.Error("the check finds something else after those that were stopped")
	}
}

// TestInterferencesStoppedKeepsFound stops a check between two pairs of
// parts: the pair found before that is returned, with the error.
func TestInterferencesStoppedKeepsFound(t *testing.T) {
	t.Parallel()
	d := api.New()
	for i := range 3 {
		d.Features.SketchIn(d.Workplane("XY"), "")
		d.Sketch.Rect(api.V(float64(8*i), 0, 0), api.V(float64(8*i+10), 10, 0))
		d.Features.Extrude(10, "").SetCombine(api.Assemble)
	}
	d.Groups()
	sk := d.Host().Sketch()
	whole := &countedCtx{Context: context.Background(), at: 1 << 40}
	if all, _, err := sk.InterferencesContext(whole, sk.ActiveGroup()); err != nil || len(all) != 2 {
		t.Fatalf("unstopped: %d found, %v; want 2", len(all), err)
	}
	one := false
	for at := whole.calls.Load(); at > 0 && !one; at-- {
		found, _, err := sk.InterferencesContext(&countedCtx{Context: context.Background(), at: at}, sk.ActiveGroup())
		if err == nil {
			t.Fatalf("stopped at step %d, no error", at)
		}
		one = len(found) == 1 && strings.Contains(err.Error(), "1 of 2 pairs")
	}
	if !one {
		t.Error("no moment to stop at leaves the first pair found and the second not checked")
	}
}

// TestInterferencesStopSoon checks that a check whose time is up in the
// middle ends soon after by the clock. It isn't parallel: beside the
// package's other tests under the race detector the clock measured how
// long they kept the processors, once more than 5 s.
func TestInterferencesStopSoon(t *testing.T) {
	d := linkedScrew(t)
	d.Groups()
	sk := d.Host().Sketch()
	// Not a part of the whole check's time, taken first: on a busy machine
	// one run can take many times another's. The whole takes over a second.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, _, err := sk.InterferencesContext(ctx, sk.ActiveGroup())
	if end, _ := ctx.Deadline(); time.Since(end) > 5*time.Second {
		t.Errorf("ended %v after its time was up", time.Since(end))
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %v, want that the time was up", err)
	}
}
