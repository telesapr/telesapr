package sketch_test

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestFreedomVsShowDof compares Sketch.GroupFreedom, which finds the
// free params of a group in one pass, with the algorithm behind
// Analyze > Show Underconstrained Points (MarkParamsFree, a rank test
// per param), on every fixture's every solved group: they agree on every
// param, one the solver substituted away being as free as its partner.
// pkg/solver's TestRrefFixedColumnsVsRank checks the analysis against
// the rank test's definition.
func TestFreedomVsShowDof(t *testing.T) {
	t.Parallel()
	var groups, params, free int
	for _, fixture := range corpus(t) {
		doc, err := openCorpus(fixture)
		if err != nil {
			continue
		}
		sk := doc.Sketch
		sk.GenerateAll()
		ours := map[core.HGroup]map[core.HParam]bool{}
		for _, hg := range sk.GroupOrder {
			if free := sk.GroupFreedom(hg); free != nil {
				ours[hg] = free
			}
		}
		sk.GenerateAllFindFree(sketch.GenerateAll)
		for hg, of := range ours {
			groups++
			for h, f := range of {
				params++
				p := sk.Param(h)
				if p == nil {
					continue
				}
				if p.Free != f {
					t.Errorf("%s g%x: param %x free %v for Show Underconstrained Points, %v here", fixture, hg.V, h.V, p.Free, f)
				}
				if f {
					free++
				}
			}
		}
	}
	if free == 0 {
		t.Error("no fixture has a free param")
	}
	t.Logf("%d groups, %d params, %d free", groups, params, free)
}

// largestGroup finds the fixture group that solves for the most params.
func largestGroup(b *testing.B) (string, core.HGroup) {
	best, bestFile, bestGroup := 0, "", core.HGroup{}
	for _, fixture := range corpus(&testing.T{}) {
		doc, err := openCorpus(fixture)
		if err != nil {
			continue
		}
		sk := doc.Sketch
		sk.GenerateAll()
		for _, hg := range sk.GroupOrder {
			if n := len(sk.GroupFreedom(hg)); n > best {
				best, bestFile, bestGroup = n, fixture, hg
			}
		}
	}
	b.Logf("largest group: %s g%x, %d params", bestFile, bestGroup.V, best)
	return bestFile, bestGroup
}

// BenchmarkGroupFreedom is what colouring by constraint state adds to
// each regeneration, on the largest sketch group of the fixtures;
// BenchmarkRegenerateLargest is the regeneration itself.
func BenchmarkGroupFreedom(b *testing.B) {
	file, hg := largestGroup(b)
	doc, _ := openCorpus(file)
	sk := doc.Sketch
	sk.GenerateAll()
	b.ResetTimer()
	for range b.N {
		sk.Generation++ // as a regeneration would, so the cache is missed
		sk.GroupFreedom(hg)
	}
}

func BenchmarkRegenerateLargest(b *testing.B) {
	file, _ := largestGroup(b)
	doc, _ := openCorpus(file)
	sk := doc.Sketch
	sk.GenerateAll()
	b.ResetTimer()
	for range b.N {
		sk.GenerateAll()
	}
}
