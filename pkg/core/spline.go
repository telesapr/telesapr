package core

import "github.com/telesapr/telesapr/pkg/geom"

// splineTerm is a value expressed as a constant part plus multiples of
// X[i-1], X[i] and X[i+1].
type splineTerm struct{ w, x, y, z float64 }

func (a splineTerm) plus(b splineTerm) splineTerm {
	return splineTerm{a.w + b.w, a.x + b.x, a.y + b.y, a.z + b.z}
}

func (a splineTerm) minus(b splineTerm) splineTerm {
	return splineTerm{a.w - b.w, a.x - b.x, a.y - b.y, a.z - b.z}
}

func (a splineTerm) scaledBy(s float64) splineTerm {
	return splineTerm{a.w * s, a.x * s, a.y * s, a.z * s}
}

func wrapInt(v, n int) int {
	for v >= n {
		v -= n
	}
	for v < 0 {
		v += n
	}
	return v
}

// SplineBeziers is the C2 cubic spline of a cubic with the points given,
// in the order of its Entity.Point, as the control points of its
// segments: open, its start, the control points of its end tangents
// either side of the points it goes through between, and its end; or
// periodic, the points it goes through. The control points are linear
// in the points given. It is nil where there are too many points.
func SplineBeziers(points []geom.Vector, periodic bool) [][4]geom.Vector {
	ep := len(points) - 4
	if periodic {
		ep = len(points) - 3
	}

	// The number of unknowns to solve for.
	n := ep
	if periodic {
		n = 3 + ep
	}
	if n >= geom.BandedMaxUnknowns {
		return nil
	}
	// The number of on-curve points, one more than the number of segments.
	pts := 2 + ep
	if periodic {
		pts = 4 + ep
	}

	// The starting and finishing control points that define our end tangents
	// (if the spline isn't periodic), and the on-curve points.
	var ctrlS, ctrlF geom.Vector
	pt := make([]geom.Vector, 0, pts)
	if periodic {
		pt = append(append(pt, points...), points[0])
	} else {
		ctrlS, ctrlF = points[1], points[ep+2]
		pt = append(append(append(pt, points[0]), points[2:ep+2]...), points[ep+3])
	}

	// The unknowns that we will be solving for, a set for each coordinate.
	var X [3][geom.BandedMaxUnknowns]float64
	// For a cubic Bezier section f(t) as t goes from 0 to 1,
	//    f' (0) = 3*(P1 - P0)
	//    f' (1) = 3*(P3 - P2)
	//    f''(0) = 6*(P0 - 2*P1 + P2)
	//    f''(1) = 6*(P3 - 2*P2 + P1)
	for a := range 3 {
		var bm geom.BandedMatrix
		bm.N = n

		for i := range n {
			var im, it, ip int
			if periodic {
				im = wrapInt(i-1, n)
				it = i
				ip = wrapInt(i+1, n)
			} else {
				im = i
				it = i + 1
				ip = i + 2
			}
			// The on-curve interpolated point
			C := splineTerm{w: pt[it].Element(a)}
			// control point one back, C - X[i]
			B := C.plus(splineTerm{y: -1})
			// control point one forward, C + X[i]
			D := C.plus(splineTerm{y: 1})
			// control point two back
			var A, E splineTerm
			if i == 0 && !periodic {
				A = splineTerm{w: ctrlS.Element(a)}
			} else {
				// pt[im] + X[i-1]
				A = splineTerm{w: pt[im].Element(a), x: 1}
			}
			// control point two forward
			if i == n-1 && !periodic {
				E = splineTerm{w: ctrlF.Element(a)}
			} else {
				// pt[ip] - X[i+1]
				E = splineTerm{w: pt[ip].Element(a), z: -1}
			}
			// Write the second derivatives of each segment, dropping constant
			fprevPP := C.minus(B.scaledBy(2)).plus(A)
			fnextPP := C.minus(D.scaledBy(2)).plus(E)
			eq := fprevPP.minus(fnextPP)

			bm.B[i] = -eq.w
			if periodic {
				bm.A[i][wrapInt(i-2, n)] = eq.x
				bm.A[i][wrapInt(i-1, n)] = eq.y
				bm.A[i][i] = eq.z
			} else {
				// The wrapping would work, except when n = 1 and everything
				// wraps to zero...
				if i > 0 {
					bm.A[i][i-1] = eq.x
				}
				bm.A[i][i] = eq.y
				if i < n-1 {
					bm.A[i][i+1] = eq.z
				}
			}
		}
		bm.Solve()
		X[a] = bm.X
	}
	xv := func(i int) geom.Vector {
		return geom.Vector{X: X[0][i], Y: X[1][i], Z: X[2][i]}
	}

	beziers := make([][4]geom.Vector, 0, pts-1)
	for i := range pts - 1 {
		var p0, p1, p2, p3 geom.Vector
		switch {
		case periodic:
			p0 = pt[i]
			p1 = p0.Plus(xv(wrapInt(i-1, n)))
		case i == 0:
			p0 = pt[0]
			p1 = ctrlS
		default:
			p0 = pt[i]
			p1 = p0.Plus(xv(i - 1))
		}
		switch {
		case periodic:
			p3 = pt[i+1]
			p2 = p3.Minus(xv(wrapInt(i, n)))
		case i == pts-2:
			p3 = pt[pts-1]
			p2 = ctrlF
		default:
			p3 = pt[i+1]
			p2 = p3.Minus(xv(i))
		}
		beziers = append(beziers, [4]geom.Vector{p0, p1, p2, p3})
	}
	return beziers
}
