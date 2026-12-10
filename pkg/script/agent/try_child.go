package agent

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/telesapr/telesapr/pkg/sketch"
)

// TryHere is the child's side of a try (telesapr-cli run --report): it
// runs code on the session's drawing, the copy, as RunWithProgress does
// but without taking back what a script that failed changed, and says
// what came of it and what it cost. After a script that ran to its end
// it measures the solid at the active group and, with saveAs, saves the
// copy there. LoadSeconds is the caller's to fill in.
func (s *Session) TryHere(ctx context.Context, code, saveAs string, report func(Progress)) (Tried, error) {
	h := s.engine.Host()
	timings := &sketch.Timings{}
	var (
		sk  *sketch.Sketch
		gen uint64
	)
	if err := try(func() {
		h.Run(func() {
			sk = h.Sketch()
			sk.Timings, gen = timings, sk.Generation
		})
	}); err != nil {
		return Tried{}, fmt.Errorf("timing the copy: %w", err)
	}
	start := time.Now()
	res, err := s.run(ctx, code, report, false)
	if err != nil {
		return Tried{}, err
	}
	out := Tried{Result: res, ScriptSeconds: g3(time.Since(start).Seconds())}
	_ = try(func() {
		h.Run(func() {
			sk.Timings = nil
			// A script that opened another file regenerated that one.
			if now := h.Sketch(); now != sk {
				out.Regenerations = int(now.Generation)
			} else {
				out.Regenerations = int(sk.Generation - gen)
			}
			out.Slowest = slowest(sk, timings.Groups())
		})
	})
	if res.Error != "" {
		return out, nil
	}
	if m, err := s.Measure(ctx, Measuring{}); err == nil {
		out.Solid, out.SolidData = m.Text, &m.Data
	}
	if saveAs != "" {
		if err := s.engine.Doc().File.Save(saveAs); err != nil {
			out.SaveError = err.Error()
		} else {
			out.SavedAs = saveAs
		}
	}
	return out, nil
}

// slowest are the MostSlowest groups of ts that took longest, named as
// sk has them.
func slowest(sk *sketch.Sketch, ts []sketch.GroupTiming) []GroupTime {
	total := func(t sketch.GroupTiming) time.Duration { return t.Solve + t.Loops + t.Solid }
	slices.SortStableFunc(ts, func(a, b sketch.GroupTiming) int { return cmp.Compare(total(b), total(a)) })
	var out []GroupTime
	for _, t := range ts[:min(len(ts), MostSlowest)] {
		name := fmt.Sprintf("g%03x", t.Group.V)
		if g := sk.Group(t.Group); g != nil {
			name = g.DescriptionString()
		}
		out = append(out, GroupTime{Group: name, Seconds: g3(total(t).Seconds()),
			SolveSeconds: g3(t.Solve.Seconds()), SolidSeconds: g3(t.Solid.Seconds()),
			Solves: t.Solves, Solids: t.Solids})
	}
	return out
}
