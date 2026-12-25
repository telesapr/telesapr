package api

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/persist/link"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// AssemblyMenu holds the calls of the Assembly menu: linked parts,
// mates, interference, the bill of materials and motion. A script
// reaches it as doc.Assembly.
//
// A mate is made in the active group, and moves the part that group
// places, or every part of its mechanism (LinkGroup.SetMoves). One of
// two parts placed before it is refused, unless they already lie as the
// mate asks: the error names the group to make it in (Doc.Activate), and
// the drawing is left as it was.
type AssemblyMenu struct{ d *Doc }

// BillOfMaterials is the parts the model places by linking files, one
// item a file, or one for each scale, configuration and set of passed
// values it is linked with (BOMItem.Variant); a file two paths reach,
// as through a symbolic link, is one: each link group places one, and a step and repeat, a
// mirror or a pattern of a link group its copies, but for one where the
// part already is. Groups left out of the model place none. The parts a
// linked model links in turn count too, once for each place the model
// is, their groups named "here > there". Each file is named relative to
// the model's file, as the model's file stores a link, or absolute while
// the model is unsaved.
func (m AssemblyMenu) BillOfMaterials() (items []sketch.BOMItem) {
	d := m.d
	saveFile := ""
	if fn, ok := d.h.(FileNamer); ok {
		saveFile = fn.FileName()
	}
	d.read(func(sk *sketch.Sketch) { items = sk.BillOfMaterials(saveFile) })
	return items
}

// ExportBOM writes the bill of materials to a CSV file: part, count,
// file, the groups that place them, one part's mass and the variant
// (BOMItem.Variant), the files named as
// BillOfMaterials names them.
func (m AssemblyMenu) ExportBOM(path string) error {
	d := m.d
	if err := d.checkFile(path, true); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := sketch.WriteBOMCSV(&b, d.Assembly.BillOfMaterials()); err != nil {
		return err
	}
	if err := d.mayWrite(); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// Link brings in another sketch file, a STEP file, or a mesh file (STL
// or OBJ), as
// a group, named after the file if name is empty. The new group becomes
// active. A model (.tlspr) comes in moved off the middle of the view, so
// as not to cover what is drawn; LinkAt brings it in where its file drew
// it. A STEP file or a mesh comes in where it was drawn. A STEP file
// comes in as a reference mesh, its faces
// tessellated, with a point at each vertex and at the centre of each
// circular edge for constraints to use; g.AsLink().Info() and Problem() say
// what was read. The group names the file relative to the drawing's
// file when the drawing has one, as a saved file does, else absolute.
func (m AssemblyMenu) Link(path, name string) (g Group, err error) {
	return m.link(path, name, nil)
}

// LinkAt is Link with the part placed where its file drew it, in the
// assembly's coordinates: no move and no turn (Assembly > Link at
// Origin). It stays there as the model is regenerated, saved and
// opened again, until it is moved; g.AsLink().Fix() then holds it.
func (m AssemblyMenu) LinkAt(path, name string) (g Group, err error) {
	return m.link(path, name, func(sk *sketch.Sketch, hg core.HGroup) { sk.SeedLinkAtOrigin(hg) })
}

// link is Link with the seed the new group's params start from, nil for
// the view's.
func (m AssemblyMenu) link(path, name string, seed func(sk *sketch.Sketch, hg core.HGroup)) (g Group, err error) {
	d := m.d
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	if err := d.checkFile(path, false); err != nil {
		return Group{}, err
	}
	saveFile := ""
	if fn, ok := d.h.(FileNamer); ok {
		saveFile = fn.FileName()
	}
	return d.add(func(sk *sketch.Sketch) sketch.Group {
		g := newGroup(sketch.GroupLinked, name, "")
		g.MeshCombine = sketch.CombineAssemble
		if _, err := filepath.Abs(path); err != nil {
			fail("%v", err)
		}
		g.LinkFile = link.RelativeLink(saveFile, path)
		if name == "" {
			stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			g.Name = strings.Map(func(r rune) rune {
				if r >= 0x80 || unicode.IsLetter(r) || unicode.IsDigit(r) {
					return r
				}
				return '-'
			}, stem)
		}
		return g
	}, seed), nil
}

// LinkStep links a STEP file as Link does, as a solid when asSolid is
// set: its faces exact, so the solid takes part in Booleans, fillets
// and the rest as a solid made here does. A part of the file that can't
// be read exactly is made of flat triangles beside the others' faces,
// and a file that can't be read as a solid comes in as a reference mesh;
// g.AsLink().Problem() says which and why.
func (m AssemblyMenu) LinkStep(path, name string, asSolid bool) (Group, error) {
	d := m.d
	g, err := d.Assembly.Link(path, name)
	if err != nil || !asSolid {
		return g, err
	}
	g.AsLink().SetAsSolid(true)
	return g, nil
}

// Concentric puts two circles or arcs on one axis. Drawing free in 3d,
// their axes are made parallel and the second's centre put on the
// first's axis, by its distance from the first's centre along two
// directions square to the axis, each zero; one part may still turn
// about the axis and slide along it, as a pin in a hole. The directions
// are lines or normals of the first circle's group, or the reference
// axes; with none square to the axis, the centres are put on each
// other. In a workplane, the centres are put on each other. A
// workplane, or a normal with a point, is taken as an axis, the normal
// through its origin, as a datum on a round face or edge of a solid is
// (Datums.NameFace); a datum on a flat face, whose normal runs through
// a corner of the face, is refused.
func (m AssemblyMenu) Concentric(a, b Entity) []Constraint {
	d := m.d
	var ca, cb, na, nb Entity
	var across []core.HEntity
	free := false
	d.read(func(sk *sketch.Sketch) {
		var ok bool
		for _, e := range []Entity{a, b} {
			if _, _, ok = mateAxis(sk, e); !ok {
				fail("a concentric mate is of two circles, arcs or axes, and %s isn't one", e.describe(sk))
			}
			if k := sk.DatumKindOf(e.H); !k.IsAxis() {
				fail("%s is the datum of a flat face, a plane with no axis; mate it flush", e.describe(sk))
			}
		}
		ca, na, _ = mateAxis(sk, a)
		cb, nb, _ = mateAxis(sk, b)
		free = core.IsFreeIn3D(sk.ActiveWorkplane())
		ea := a.get(sk)
		axis := na.get(sk).NormalN(sk).WithMagnitude(1)
		for i := range sk.Entities {
			e := &sk.Entities[i]
			if e.Group != ea.Group && e.Group.V != core.HGroupReferences || !e.HasVector() {
				continue
			}
			v := e.VectorGetNum(sk)
			if v.Magnitude() < core.LengthEps || math.Abs(v.WithMagnitude(1).Dot(axis)) > 1e-6 {
				continue
			}
			if len(across) == 1 {
				u := sk.Entity(across[0]).VectorGetNum(sk).WithMagnitude(1)
				if u.Cross(v.WithMagnitude(1)).Magnitude() < 0.1 {
					continue
				}
			}
			across = append(across, e.H)
			if len(across) == 2 {
				break
			}
		}
	})
	d.checkMate(func(*sketch.Sketch) []core.Constraint {
		if !free {
			return []core.Constraint{coincidence(ca, cb)}
		}
		cs := []core.Constraint{{Type: core.ConstraintParallel, EntityA: na.H, EntityB: nb.H}}
		if len(across) < 2 {
			return append(cs, coincidence(ca, cb))
		}
		for _, dir := range across {
			cs = append(cs, core.Constraint{Type: core.ConstraintProjPtDistance, PtA: ca.H, PtB: cb.H, EntityA: dir})
		}
		return cs
	})
	if !free {
		return []Constraint{d.Constrain.Coincident(ca, cb)}
	}
	// The axes parallel first, as for Flush.
	out := d.addUnlessRedundant(nil, nil, d.cantBeParallel("axes", a, b),
		func() Constraint { return d.Constrain.Parallel(na, nb) })
	if len(across) < 2 {
		return append(out, d.Constrain.Coincident(ca, cb))
	}
	for _, dir := range across {
		out = append(out, d.constrain(func(sk *sketch.Sketch, c *core.Constraint) {
			c.Type = core.ConstraintProjPtDistance
			c.Workplane = core.NoEntity // free in 3d
			c.PtA, c.PtB, c.EntityA = ca.H, cb.H, dir
		}))
	}
	return out
}

// Flush makes two faces parallel and puts a point of the first, one
// lying on it, on the second: the faces lie in one plane, facing as
// they did, and one part may still slide and turn on the other. A
// workplane, or a normal with a point, is taken as a face, as a datum
// on a flat face of a solid is (Datums.NameFace): its origin is the
// point that lies on it. A datum on an edge, which is a line, is
// refused.
func (m AssemblyMenu) Flush(faceA, faceB Entity) []Constraint {
	d := m.d
	var on Entity
	// What the faces are parallel by: a face, or a workplane's normal;
	// and B's point where B is a normal.
	va, vb := faceA.H, faceB.H
	var bAt Entity
	d.read(func(sk *sketch.Sketch) {
		fa := faceA.get(sk)
		for _, e := range []Entity{faceA, faceB} {
			if ent := e.get(sk); !ent.IsFace() && !ent.IsWorkplane() && !isNormalAt(ent) {
				fail("a flush mate is of two faces or workplanes, and %s isn't one", e.describe(sk))
			}
			if k := sk.DatumKindOf(e.H); !k.IsPlane() {
				fail("%s is the datum of an edge, a line with no one plane; mate it concentric", e.describe(sk))
			}
		}
		switch eb := faceB.get(sk); {
		case eb.IsWorkplane():
			vb = eb.Normal
		case isNormalAt(eb):
			bAt = Entity{d, eb.Point[0]}
		}
		switch {
		case fa.IsWorkplane():
			va, on = fa.Normal, Entity{d, fa.Point[0]}
			return
		case isNormalAt(fa):
			on = Entity{d, fa.Point[0]}
			return
		}
		// A point of the first face's group, lying on it.
		p0, n := fa.FaceGetPointNum(sk), fa.FaceGetNormalNum(sk).WithMagnitude(1)
		for i := range sk.Entities {
			e := &sk.Entities[i]
			if e.Group == fa.Group && e.IsPoint() && math.Abs(e.PointGetNum(sk).Minus(p0).Dot(n)) < core.LengthEps {
				on = Entity{d, e.H}
				return
			}
		}
		fail("%s has no point lying on it to put on the other face", faceA.describe(sk))
	})
	d.checkMate(func(sk *sketch.Sketch) []core.Constraint {
		cs := []core.Constraint{{Type: core.ConstraintParallel, Workplane: core.FreeIn3D, EntityA: va, EntityB: vb}}
		if bAt.H.V == 0 {
			return append(cs, onConstraint(sk, on, faceB))
		}
		return append(cs, core.Constraint{Type: core.ConstraintProjPtDistance, PtA: on.H, PtB: bAt.H, EntityA: faceB.H})
	})
	// The faces parallel first: a point put on the plane first would
	// tilt the part to reach it, and the solver might not turn it back.
	out := d.addUnlessRedundant(nil, nil, d.cantBeParallel("faces", faceA, faceB), func() Constraint {
		// Parallel takes faces as vectors, their normals, though the
		// interface offers it for lines and normals only.
		return d.constrain(func(sk *sketch.Sketch, c *core.Constraint) {
			c.Type = core.ConstraintParallel
			c.Workplane = core.NoEntity // free in 3d
			c.EntityA, c.EntityB = va, vb
		})
	})
	if bAt.H.V == 0 {
		return append(out, d.Constrain.On(on, faceB))
	}
	// On the plane of B's normal through its point: no distance between
	// the two points along it.
	return append(out, d.constrain(func(sk *sketch.Sketch, c *core.Constraint) {
		c.Type = core.ConstraintProjPtDistance
		c.Workplane = core.NoEntity // free in 3d
		c.PtA, c.PtB, c.EntityA = on.H, bAt.H, faceB.H
	}))
}

// Hinge puts the start of line b on the start of line a, and the end of
// b on a's line: b may only turn about a, as on a pin. Where what holds
// the part already keeps it from that, the mate is refused.
func (m AssemblyMenu) Hinge(a, b Entity) []Constraint {
	d := m.d
	d.read(func(sk *sketch.Sketch) {
		for _, e := range []Entity{a, b} {
			if e.get(sk).Type != core.EntityLineSegment {
				fail("a hinge is of two line segments, and %s isn't one", e.describe(sk))
			}
		}
	})
	d.checkMate(func(sk *sketch.Sketch) []core.Constraint {
		return []core.Constraint{coincidence(a.Start(), b.Start()), onConstraint(sk, b.End(), a)}
	})
	var why string
	d.read(func(sk *sketch.Sketch) {
		why = fmt.Sprintf("%s can't be laid along %s", b.describe(sk), a.describe(sk))
	})
	was := d.placement()
	out := []Constraint{d.Constrain.Coincident(a.Start(), b.Start())}
	return d.addUnlessRedundant(out, was, why, func() Constraint { return d.Constrain.On(b.End(), a) })
}

// MotionStudy drives the parameter param from from to to in steps
// equal steps, steps+1 frames with both ends, regenerating the model at
// each. With frames not "", each frame is saved to the
// file frames names with the step's number in place of its verb, as
// "frames/f%03d.png": a picture of the view the window shows for .png,
// in the application, and otherwise what Export writes for the
// extension. A .glb or .gltf with no verb is one glTF animation of the
// whole study (MotionStudyOf). The parameter gets its expression back
// after, whatever happened. A step whose groups don't all solve is
// kept, marked so. MotionStudyOf drives several parameters together.
func (m AssemblyMenu) MotionStudy(param string, from, to float64, steps int, frames string) (out []MotionFrame, err error) {
	return m.MotionStudyOf([]Drive{{Param: param, From: from, To: to}}, steps, frames)
}

// Interferences checks the parts of the assembly up to the active
// group against each other by their shells (Analyze > Show Interfering
// Parts): each group that combines as an assembly is a part, and so is
// the solid made before the first of them. It lists the pairs that
// overlap, not those that only touch. A cut made after the parts cuts
// each one it reaches. Where the Boolean of two parts' shells fails, as
// of surfaces lying on each other, their meshes are intersected
// instead, their surfaces tell whether what those share is an overlap
// or a touch, and the pair is marked Approximate; a pair whose meshes
// fail too is listed as Failed. A part is checked by its pieces, the solids its
// shell holds, so that a linked assembly's own parts may stand in each
// other. A part with no shell, as a
// linked mesh or STEP file, can't be checked so; meshOnly lists them.
// It runs to its end however long that takes; InterferencesContext can
// be stopped.
func (m AssemblyMenu) Interferences() (found []Interference, meshOnly []Group) {
	found, meshOnly, _ = m.InterferencesContext(context.Background())
	return found, meshOnly
}

// InterferencesContext is Interferences that stops soon after ctx is
// done, as one made by context.WithTimeout, in the middle of comparing
// two parts too. It then returns the pairs found so far, and an error
// that says how many of the pairs of parts were checked: with an error,
// a pair that isn't listed may overlap all the same. The drawing can go
// on being used.
func (m AssemblyMenu) InterferencesContext(ctx context.Context) (found []Interference, meshOnly []Group, err error) {
	if ctx == nil {
		fail("InterferencesContext needs a context, as context.Background()")
	}
	d := m.d
	d.read(func(sk *sketch.Sketch) {
		fs, mo, e := sk.InterferencesContext(ctx, sk.ActiveGroup())
		err = e
		for _, f := range fs {
			found = append(found, Interference{A: Group{d, f.A}, B: Group{d, f.B}, Volume: f.Volume,
				Approximate: f.Approximate, Failed: f.Failed})
		}
		for _, h := range mo {
			meshOnly = append(meshOnly, Group{d, h})
		}
	})
	return found, meshOnly, err
}

// Clearances are the gaps between the parts of the assembly up to the
// active group that are less than below mm, the nearest first (Analyze
// > Clearance and Walls); a below of 0 lists every pair's. The parts
// are those Interferences checks, and a part with no shell, as a linked
// mesh, is taken by its triangles. Parts that touch or overlap have a
// gap of 0.
func (m AssemblyMenu) Clearances(below float64) (found []Clearance) {
	d := m.d
	d.readMesh(func(sk *sketch.Sketch) {
		for _, c := range sk.Clearances(sk.ActiveGroup(), below) {
			found = append(found, clearanceOf(d, c))
		}
	})
	return found
}

// ClearancesContext is Clearances that stops soon after ctx is done, as
// one made by context.WithTimeout, in the middle of meshing a part, of
// looking for the nearest points of two parts and of following them onto
// the surfaces too. It then returns the gaps found so far, the nearest
// first, and an error, a *sketch.ClearancesStopped, that says how many of
// the pairs of parts were compared and unwraps to why the context was
// done. Gaps found with an error are right, but the list proves nothing
// of the pairs not compared: one of them may be nearer than the nearest
// listed, or the only one under below. Not stopped, it is what Clearances
// returns, with no error. The drawing can go on being used.
func (m AssemblyMenu) ClearancesContext(ctx context.Context, below float64) (found []Clearance, err error) {
	return m.clearancesContext(ctx, below, false)
}

// ClearancesWithinContext is ClearancesWithin that stops soon after ctx
// is done, as ClearancesContext does, with what it returns when it has.
func (m AssemblyMenu) ClearancesWithinContext(ctx context.Context, below float64) (found []Clearance, err error) {
	return m.clearancesContext(ctx, below, true)
}

func (m AssemblyMenu) clearancesContext(ctx context.Context, below float64, bySolid bool) (found []Clearance, err error) {
	if ctx == nil {
		fail("the clearance check needs a context, as context.Background()")
	}
	d := m.d
	d.readMesh(func(sk *sketch.Sketch) {
		var cs []sketch.Clearance
		if bySolid {
			cs, err = sk.ClearancesWithinContext(ctx, sk.ActiveGroup(), below)
		} else {
			cs, err = sk.ClearancesContext(ctx, sk.ActiveGroup(), below)
		}
		for _, c := range cs {
			found = append(found, clearanceOf(d, c))
		}
	})
	return found, err
}

// ClearancesWithin is Clearances with each part of several solids, as
// a linked assembly, taken by its solids, and a part linked as a mesh
// by its pieces (Analyze > Clearance and Walls, "solids within
// parts"): the gaps between the solids of one part are
// listed too, and Clearance.SolidA and SolidB say which solid of a part
// a gap is to.
func (m AssemblyMenu) ClearancesWithin(below float64) (found []Clearance) {
	d := m.d
	d.readMesh(func(sk *sketch.Sketch) {
		for _, c := range sk.ClearancesWithin(sk.ActiveGroup(), below) {
			found = append(found, clearanceOf(d, c))
		}
	})
	return found
}

// clearanceOf is a sketch's clearance as a script sees it.
func clearanceOf(d *Doc, c sketch.Clearance) Clearance {
	return Clearance{A: Group{d, c.A}, B: Group{d, c.B}, Gap: c.Gap, PA: c.PA, PB: c.PB,
		Tolerance: c.Tolerance, Refined: c.Refined, SolidA: c.SolidA, SolidB: c.SolidB}
}

// isNormalAt reports whether e is a normal that runs through a point,
// as a workplane's does: a plane, or an axis.
func isNormalAt(e *core.Entity) bool {
	return e.IsNormal() && e.Point[0].V != 0
}

// mateAxis is the centre and the normal of a circle, an arc, a workplane,
// or a normal through a point, as an axis; false for anything else.
func mateAxis(sk *sketch.Sketch, e Entity) (centre, normal Entity, ok bool) {
	ent := e.get(sk)
	switch {
	case ent.Type == core.EntityCircle || ent.Type == core.EntityArcOfCircle || ent.IsWorkplane():
		return Entity{e.d, ent.Point[0]}, Entity{e.d, ent.Normal}, true
	case isNormalAt(ent):
		return Entity{e.d, ent.Point[0]}, e, true
	}
	return Entity{}, Entity{}, false
}
