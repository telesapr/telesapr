package srf

import (
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
)

// FindCurve and FindSurface find each handle there is, and none that is
// not, in a shell numbered from 1, in one a Boolean dropped some from,
// and in one numbered in no order.
func TestFindByHandle(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		handles []uint32
	}{
		{"in order", []uint32{1, 2, 3, 4, 5}},
		{"some dropped", []uint32{2, 3, 7, 8, 11, 12}},
		{"no order", []uint32{9, 2, 14, 1, 3, 6}},
		{"none", nil},
	} {
		var s SShell
		at := map[uint32]int{}
		for i, h := range c.handles {
			s.Curve = append(s.Curve, SCurve{H: core.HSCurve{V: h}})
			s.Surface = append(s.Surface, SSurface{H: core.HSSurface{V: h}})
			at[h] = i
		}
		for h := range uint32(16) {
			var curve *SCurve
			var surface *SSurface
			if i, ok := at[h]; ok {
				curve, surface = &s.Curve[i], &s.Surface[i]
			}
			if s.FindCurve(core.HSCurve{V: h}) != curve {
				t.Errorf("%s: the wrong curve for handle %d", c.name, h)
			}
			if s.FindSurface(core.HSSurface{V: h}) != surface {
				t.Errorf("%s: the wrong surface for handle %d", c.name, h)
			}
		}
	}
}
