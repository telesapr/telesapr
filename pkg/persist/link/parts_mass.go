package link

import (
	"cmp"
	"math"

	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// partMass is the mass in g of the part that g, a link group of the
// model sk read and not regenerated, places from file: the part is read
// as the link reads it, with what the link passes it, and weighed at the
// density set on g, or else the file's, and the scale g gives it. It is
// 0 where neither has a density or the part can't be read. open holds
// the models being read, so that a file linking itself stops.
func partMass(sk *sketch.Sketch, g *sketch.Group, file string, open map[string]bool) float64 {
	model := readerFor(file) != nil
	if g.Density <= 0 && !model {
		// Only a model has a density of its own.
		return 0
	}
	var load loadFunc
	solid := g.LinkAsSolid && IsStep(file)
	switch {
	case g.LinkOverridesKey() != "" && model:
		load = regenerating(g, &loadCtx{open: open})
	case solid:
		load = plain(linkStepSolid)
	case loaderFor(file) != nil:
		load = plain(loaderFor(file))
	default:
		return 0
	}
	volume, material, ok := cachedVolume(load, file, solid, g.LinkOverridesKey(), sk)
	if !ok {
		return 0
	}
	scale := cmp.Or(g.Scale, 1)
	weighed := sketch.Group{Density: g.Density, Scale: scale, LinkMaterial: material}
	return weighed.LinkedMass(math.Abs(volume * scale * scale * scale))
}

// cachedVolume is the volume of what cachedLoadAs reads, and what the
// file weighs by. The volume is kept with the file's entry in the cache:
// a bill of materials asks for every part's at each reload, where the
// solid would be copied and triangulated again each time.
func cachedVolume(load loadFunc, path string, solid bool, overrides string, sk *sketch.Sketch) (float64, sketch.FileMaterial, bool) {
	if st, ok := stampOf(path); ok {
		key := keyOf(st, solid, overrides, sk)
		loadMu.Lock()
		e := loadCache[key]
		if e != nil && e.volume != nil && e.current() {
			loadUses++
			e.use = loadUses
			volume, material := *e.volume, e.rep.Material
			loadMu.Unlock()
			return volume, material, true
		}
		loadMu.Unlock()
	}
	var m srf.SMesh
	var sh srf.SShell
	var rep Report
	if _, ok := cachedLoadAs(load, path, solid, overrides, sk, &m, &sh, &rep, nil); !ok {
		return 0, sketch.FileMaterial{}, false
	}
	if len(sh.Surface) > 0 {
		m = srf.SMesh{}
		sh.TriangulateInto(&m)
	}
	volume := m.CalculateVolume()
	if st, ok := stampOf(path); ok {
		loadMu.Lock()
		if e := loadCache[keyOf(st, solid, overrides, sk)]; e != nil {
			e.volume = &volume
		}
		loadMu.Unlock()
	}
	return volume, rep.Material, true
}
