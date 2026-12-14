package step

import (
	"errors"
	"fmt"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// A file of several shapes read as a solid. A shape that can't be read
// exactly costs the others nothing: it goes in as the triangles of its
// mesh, each a flat face of the shell, where they close it, and is named
// with the reason (FlatShape). A group's solid is a shell or a mesh, not
// both, so a shape whose triangles don't close, or too many of them,
// leaves the whole file to the mesh.

// maxFlat is how many triangles the shapes read as triangles may have
// together: each is a surface with three trims, so a large part's would
// make every Boolean and drawing of the solid slow. Past it the file is
// read as a mesh.
const maxFlat = 20000

// Solid is a model read as a shell of solids.
type Solid struct {
	Shell *srf.SShell
	// Faces counts the faces of the placed shapes, and Exact those of
	// them on the file's own surfaces: all but the Flat shapes'.
	Faces, Exact int
	// Flat are the shapes that could not be read exactly and are made of
	// triangles in the shell.
	Flat []FlatShape
}

// FlatShape is a shape read as triangles where the others are exact.
type FlatShape struct {
	// Shape is its index in the model, and Name its product's name,
	// quoted, or "shape n".
	Shape     int
	Name      string
	Triangles int
	// Err is why its own surfaces could not be used.
	Err error
}

// title is how a report names shape i: its product's name, or its place
// in the file.
func (m *Model) title(i int) string {
	if n := m.Shapes[i].Name; n != "" {
		return fmt.Sprintf("%q", n)
	}
	return fmt.Sprintf("shape %d", i+1)
}

// shells are the model's shapes as shells, each shape's faces given
// identities of its own.
func (m *Model) shells(tol srf.Tolerance) ([]*srf.SShell, []FlatShape, error) {
	out := make([]*srf.SShell, len(m.Shapes))
	errs := make([]error, len(m.Shapes))
	exact := 0
	for _, pl := range m.Placements {
		i := pl.Shape
		if out[i] != nil || errs[i] != nil {
			continue
		}
		if out[i], errs[i] = m.ShellOf(i, srf.OriginFor(uint32(i+1), 0), tol); errs[i] == nil {
			exact++
		}
	}
	var flat []FlatShape
	total := 0
	for i, err := range errs {
		if err == nil {
			continue
		}
		first := fmt.Errorf("%s: %w", m.title(i), err)
		if exact == 0 {
			return nil, nil, first
		}
		tris, err := flatten(m.Shapes[i], tol)
		if err != nil {
			return nil, nil, fmt.Errorf("%w; nor as triangles: %w", first, err)
		}
		n := len(tris.Faces)
		if total += n; total > maxFlat {
			return nil, nil, fmt.Errorf("%w; too large to take as triangles", first)
		}
		if out[i], err = buildSolid(tris, srf.OriginFor(uint32(i+1), 0), tol); err != nil {
			return nil, nil, fmt.Errorf("%w; nor as triangles: %w", first, err)
		}
		flat = append(flat, FlatShape{Shape: i, Name: m.title(i), Triangles: n, Err: errs[i]})
	}
	return out, flat, nil
}

// flatFiner is how much finer a shape is triangulated again where its
// triangles cross at the file's tolerance, as a thread's flanks do where
// the chords are wider than the gap between two of them.
const flatFiner = 5

// flatten is a shape with the triangles of its mesh for faces, in the
// colours of the faces they are of. The mesh must be that of a sound
// solid, at the chord tolerance of tol or flatFiner times finer.
func flatten(sh *Shape, tol srf.Tolerance) (*Shape, error) {
	if !slices.Contains(solidKinds, sh.Kind) {
		return nil, errors.New("an open shell")
	}
	out, err := flattenAt(sh, tol.ChordTolMm())
	if err != nil {
		if fine, err := flattenAt(sh, tol.ChordTolMm()/flatFiner); err == nil {
			return fine, nil
		}
	}
	return out, err
}

func flattenAt(sh *Shape, tol float64) (*Shape, error) {
	rep := Report{Reasons: map[string]int{}, Details: map[string]string{}}
	sm := tessellateShape(sh, tol, &rep)
	if rep.Skipped > 0 {
		return nil, fmt.Errorf("%d of its faces can't be read", rep.Skipped)
	}
	if checkMesh(sh, sm, false, &rep); rep.BrokenSolids > 0 {
		return nil, errors.New(rep.MeshProblem())
	}
	// Vertex to vertex, as checkMesh looked at it.
	var m srf.SMesh
	for fi, tris := range sm.faces {
		for _, t := range tris {
			m.AddTriangle(srf.STriangle{Meta: srf.STriMeta{RGBA: sm.colours[fi]}, A: t.p[0], B: t.p[1], C: t.p[2]})
		}
	}
	m.SnapTJunctions()
	out := &Shape{ID: sh.ID, Kind: sh.Kind, Name: sh.Name}
	for _, t := range m.Triangles {
		out.Faces = append(out.Faces, &Face{
			ID: sh.ID, Color: t.Meta.RGBA, HasColor: true,
			Bounds: []*Bound{{Poly: []geom.Vector{t.A, t.B, t.C}}},
		})
	}
	return out, nil
}

// Solid is the model's placed shapes as one shell of solids. It fails
// where no shape can be read exactly, and where one that can't won't
// close as triangles either.
func (m *Model) Solid(tol srf.Tolerance) (*Solid, error) {
	if len(m.Placements) == 0 {
		return nil, errors.New("the file holds no solid or shell that can be read")
	}
	for k, pl := range m.Placements {
		if _, ok := pl.T.rotation(); !ok {
			return nil, fmt.Errorf("placement %d, of %s, mirrors or stretches it", k+1, m.title(pl.Shape))
		}
	}
	shapes, flat, err := m.shells(tol)
	if err != nil {
		return nil, err
	}
	out := &Solid{Flat: flat}
	for k, pl := range m.Placements {
		q, _ := pl.T.rotation()
		var placed srf.SShell
		placed.MakeFromTransformationOf(shapes[pl.Shape], pl.T.T, q, 1)
		n := len(m.Shapes[pl.Shape].Faces)
		if len(m.Shapes[pl.Shape].Tris) > 0 {
			// Counted as one, as the mesh's report does.
			n = 1
		}
		out.Faces += n
		if !slices.ContainsFunc(flat, func(f FlatShape) bool { return f.Shape == pl.Shape }) {
			out.Exact += n
		}
		if k == 0 {
			out.Shell = &placed
			continue
		}
		var both srf.SShell
		both.MakeFromAssemblyOf(out.Shell, &placed)
		out.Shell = &both
	}
	return out, nil
}
