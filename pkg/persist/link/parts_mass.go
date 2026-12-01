package link

import (
	"math"

	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// partMass is the mass in g of the part that g, a link group of the
// model sk read and not regenerated, places from file: the part is read
// as the link reads it, with what the link passes it, and weighed at the
// density set on g and the scale g gives it. It is 0 where g has no
// density or the part can't be read. open holds the models being read,
// so that a file linking itself stops.
func partMass(sk *sketch.Sketch, g *sketch.Group, file string, open map[string]bool) float64 {
	if g.Density <= 0 {
		return 0
	}
	var load loadFunc
	solid := g.LinkAsSolid && IsStep(file)
	switch {
	case g.LinkOverridesKey() != "" && readerFor(file) != nil:
		load = regenerating(g, &loadCtx{open: open})
	case solid:
		load = plain(linkStepSolid)
	case loaderFor(file) != nil:
		load = plain(loaderFor(file))
	default:
		return 0
	}
	var m srf.SMesh
	var sh srf.SShell
	var rep Report
	if _, ok := cachedLoadAs(load, file, solid, g.LinkOverridesKey(), sk, &m, &sh, &rep, nil); !ok {
		return 0
	}
	if len(sh.Surface) > 0 {
		m = srf.SMesh{}
		sh.TriangulateInto(&m)
	}
	scale := g.Scale
	if scale == 0 {
		scale = 1
	}
	return math.Abs(m.CalculateVolume()*scale*scale*scale) * g.Density / 1000
}
