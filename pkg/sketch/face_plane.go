package sketch

import (
	"errors"
	"fmt"
	"math"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
	"github.com/telesapr/telesapr/pkg/topo"
)

// A constraint refers to entities, and a chamfer's face, a shell's inner
// side or a STEP solid's face has none. What stands for such a face is the
// workplane of a sketch on it (face_workplane.go), which follows it at
// every regeneration and is saved as any group is. FacePlane finds one, or
// makes one just before the active group, whose constraints may refer to
// it there.

// ErrFaceOfActiveGroup is returned for a face that isn't in the solid
// before the active group: its constraints can't refer to what the group
// itself makes.
var ErrFaceOfActiveGroup = errors.New("the face isn't in the solid before the active group")

// CheckFacePlane reports why FacePlane would refuse face, without changing
// anything.
func (sk *Sketch) CheckFacePlane(face srf.FaceID) error {
	_, err := sk.facePlaneFrame(face)
	return err
}

// facePlaneFrame is the frame of the flat face face of the solid before
// the active group.
func (sk *Sketch) facePlaneFrame(face srf.FaceID) (topo.FaceFrame, error) {
	active := sk.Group(sk.ActiveGroup())
	if active == nil {
		return topo.FaceFrame{}, errors.New("there is no active group")
	}
	var solid *Group
	if prev := active.PreviousGroup(sk); prev != nil {
		solid = sk.solidAt(prev.H)
	}
	fr, err := sk.faceFrameAt(solid, face)
	if err != nil {
		if _, now := sk.SolidFaceFrame(face); now == nil {
			return fr, fmt.Errorf("%w: %s makes it", ErrFaceOfActiveGroup, sk.GroupName(active.H))
		}
	}
	return fr, err
}

// FacePlane is the workplane in the flat face face of the solid before the
// active group, its normal out of the solid, for a constraint of the
// active group to refer to: that of a sketch on the face or a datum naming
// it, where the history has one before the active group, and otherwise
// that of a new group put there, after which the model is regenerated; the
// active group stays the active one. It is an error, and nothing is
// changed, when that solid has no such face or the face is not flat. The
// caller remembers the undo state.
func (sk *Sketch) FacePlane(face srf.FaceID) (core.HEntity, error) {
	fr, err := sk.facePlaneFrame(face)
	if err != nil {
		return core.HEntity{}, err
	}
	active := sk.Group(sk.ActiveGroup())
	if g := sk.planeGroupOf(face, fr, active); g != nil {
		return g.H.Entity(0), nil
	}

	g := NewGroup()
	g.Type = GroupDrawingWorkplane
	g.Subtype = GroupWorkplaneByFace
	g.Name = "face-plane"
	g.SolidFaces = []srf.FaceID{face}
	g.Predef.Q, g.Predef.At = fr.Quaternion(), fr.Origin
	g.Order = active.Order
	hActive := active.H
	for i := range sk.Groups {
		if sk.Groups[i].Order >= g.Order {
			sk.Groups[i].Order++
		}
	}
	hg := sk.AddGroup(g)
	ng := sk.Group(hg)
	ng.ActiveWorkplane = hg.Entity(0)
	ng.Clean = false
	sk.Active = hActive
	sk.GenerateAllTyped(GenerateDirty)
	return hg.Entity(0), nil
}

// planeGroupOf is a group before the group before whose workplane lies in
// face, found at fr, and follows it; nil when there is none.
func (sk *Sketch) planeGroupOf(face srf.FaceID, fr topo.FaceFrame, before *Group) *Group {
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g.H == before.H {
			return nil
		}
		if !g.followsSolid() || g.Suppress || g.SuppressedBy.V != 0 || g.faceProblem != "" ||
			len(g.SolidEdges) != 0 || len(g.SolidFaces) != 1 || g.SolidFaces[0] != face {
			continue
		}
		// A group between may have moved the face since; one that names it
		// there lies in another plane.
		n := g.Predef.Q.RotationN()
		if n.Dot(fr.N) > 1-geom.LengthEps && math.Abs(g.Predef.At.Minus(fr.Origin).Dot(fr.N)) < geom.LengthEps {
			return g
		}
	}
	return nil
}
