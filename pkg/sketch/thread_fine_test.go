package sketch_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/persist/tlspr"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestFineThreadFirstDrawn makes chamfered threads so fine for their
// size that the foot of their ridge comes out of the turning's cone
// beside a circle, nearer than the chords of the two sag, and requires
// every solid of each sound as first drawn: M30x0.5 over 5 mm was tried
// all 32 ways, its helix's mesh crossing itself at each. Read back from
// its file and regenerated, the thread is the one saved, to the byte,
// its solids still sound.
func TestFineThreadFirstDrawn(t *testing.T) {
	t.Parallel()
	type fine struct {
		designation          string
		diameter, length     float64
		tol                  float64
		internal, shouldered bool
	}
	cases := []fine{
		{"M30x0.5", 30, 5, 0.1, false, false},
		{"M30x0.5", 30, 5, 0.3, false, true},
		{"M30x0.5", 30, 5, 0.1, true, false},
		{"M40x0.5", 40, 5, 0.1, false, false},
		{"M40x0.5", 40, 5, 0.1, true, true},
		{"M60x0.75", 60, 5, 0.1, false, true},
		{"M60x0.75", 60, 5, 0.05, false, false},
		{"M20x0.35", 20, 5, 0.3, false, false},
		{"M100x1", 100, 10, 0.3, true, false},
	}
	for _, c := range append(cases[:1:1], sweep.Pick(cases[1:], 4)...) {
		t.Run(fmt.Sprintf("%+v", c), func(t *testing.T) {
			t.Parallel()
			tc := threadCase{c.designation, c.diameter / 2, c.length, c.designation,
				sketch.ThreadOptions{Length: c.length, Internal: c.internal, Through: !c.shouldered, Chamfer: true}}
			if c.internal {
				tc.radius += 5
			}
			if c.shouldered {
				tc.height += 2
			}
			sk, _, res := tc.build(t, c.tol)
			requireSoundThread(t, sk, res)
			if res.Drawn != 1 {
				t.Errorf("drawn %d ways, want the first to do", res.Drawn)
			}

			saved := tlspr.Encode(sk, tlspr.Options{})
			doc, err := tlspr.Load(saved, "")
			if err != nil {
				t.Fatal(err)
			}
			// The chord tolerance is the reader's, not the file's.
			doc.Sketch.ChordTolPct = c.tol
			doc.Sketch.GenerateAll()
			if again := tlspr.Encode(doc.Sketch, tlspr.Options{}); !bytes.Equal(saved, again) {
				t.Error("regenerated from its file, the thread is another")
			}
			gs, err := doc.Sketch.ThreadGroups(res.Group)
			if err != nil {
				t.Fatal(err)
			}
			for _, h := range gs {
				if _, naked := meshStats(doc.Sketch, h); naked != 0 {
					t.Errorf("%s read back: %d edges open or crossed", doc.Sketch.Group(h).Name, naked)
				}
			}
		})
	}
}
