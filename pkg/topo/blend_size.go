package topo

import (
	"math"
	"slices"

	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// blendSize is the size a chain of the rolling ball's is blended at: a
// fillet's radius r, or a chamfer's distance r, on both faces where d2 is
// 0, else on the face first picks of the two at the edge picked
// (FilletPick.First) and d2 on the other.
type blendSize struct {
	r, d2 float64
	first srf.FaceID
}

// size is the size the pick is blended at, of picks of size r.
func (p FilletPick) size(r float64) blendSize {
	if p.R != 0 {
		r = p.R
	}
	return blendSize{r: r, d2: p.D2, first: p.First}
}

// pickSizes are the picks' sizes, r for a pick with none of its own.
func pickSizes(picks []FilletPick, r float64) []blendSize {
	out := make([]blendSize, len(picks))
	for i, p := range picks {
		out[i] = p.size(r)
	}
	return out
}

// firstSide is which of an edge's two faces f a chamfer's first distance
// lies on, d2 being its second and first FilletPick.First; at is a point
// of the edge, for a refusal.
func (t *Topology) firstSide(f [2]int, d2 float64, first srf.FaceID, at geom.Vector) (int, error) {
	if !(d2 > 0) || math.IsInf(d2, 0) {
		return 0, filletErr(at, "a chamfer's second distance must be more than zero")
	}
	id0, id1 := t.Faces[f[0]].ID, t.Faces[f[1]].ID
	switch first {
	case 0:
		if id1 < id0 {
			return 1, nil
		}
		return 0, nil
	case id0:
		return 0, nil
	case id1:
		return 1, nil
	}
	return 0, filletErr(at, "the face the chamfer's first distance is on is not at the edge")
}

// sizeOn are size's distances on edge e's faces, in the order EdgeFaces
// gives them; a fillet's radius on both.
func (t *Topology) sizeOn(e int, size blendSize, flat bool) ([2]float64, error) {
	d := [2]float64{size.r, size.r}
	if !flat || size.d2 == 0 {
		return d, nil
	}
	k, err := t.firstSide(t.EdgeFaces(e), size.d2, size.first, midpoint(t.Edges[e].Points))
	if err != nil {
		return d, err
	}
	d[1-k] = size.d2
	return d, nil
}

// sameSize refuses a pick at size of edge e, a piece of the chain picked
// before, that would blend the chain at another size: a chain is blended
// at one, and which of two was meant can't be told.
func (rb *rollingBall) sameSize(e int, size blendSize) error {
	d, err := rb.t.sizeOn(e, size, rb.flat)
	if err != nil {
		return err
	}
	f := rb.t.EdgeFaces(e)[0]
	if slices.Contains(rb.side[1], f) {
		d[0], d[1] = d[1], d[0]
	}
	if math.Abs(d[0]-rb.d[0]) <= geom.LengthEps && math.Abs(d[1]-rb.d[1]) <= geom.LengthEps {
		return nil
	}
	at := midpoint(rb.t.Edges[e].Points)
	if rb.flat {
		return filletErr(at, "this edge goes on smoothly into another picked edge chamfered at other distances on its faces: "+
			"pick one of them, or give them the same distances on the same faces")
	}
	return filletErr(at, "this edge goes on smoothly into another picked edge rounded with another radius: "+
		"pick one of them, or give them one radius")
}
