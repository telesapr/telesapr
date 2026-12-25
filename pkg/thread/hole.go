package thread

import (
	"fmt"
	"math"
	"strings"
)

// HoleFit is what a hole is to a screw of a size: the room it leaves the
// screw to pass, by the series of ISO 273, or the hole its thread is
// tapped in.
type HoleFit int

const (
	// FitMedium is the clearance hole for general use.
	FitMedium HoleFit = iota
	// FitFine is the close clearance hole.
	FitFine
	// FitCoarse is the wide clearance hole.
	FitCoarse
	// FitTap is the hole drilled before the thread is tapped.
	FitTap
)

// holeFitNames are the fits' names in files, scripts and on the screen.
var holeFitNames = [...]string{FitMedium: "medium", FitFine: "fine", FitCoarse: "coarse", FitTap: "tap"}

func (f HoleFit) String() string {
	if f >= 0 && int(f) < len(holeFitNames) {
		return holeFitNames[f]
	}
	return fmt.Sprintf("HoleFit(%d)", int(f))
}

// AllHoleFits are the fits, in the order a list shows them.
func AllHoleFits() []HoleFit { return []HoleFit{FitFine, FitMedium, FitCoarse, FitTap} }

// ParseHoleFit is the fit of a name, as HoleFit.String writes it, in any
// letter case; "" is medium.
func ParseHoleFit(name string) (HoleFit, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return FitMedium, nil
	}
	for f, n := range holeFitNames {
		if strings.EqualFold(name, n) {
			return HoleFit(f), nil
		}
	}
	return 0, fmt.Errorf("unknown fit %q: fine, medium, coarse or tap", name)
}

// screwSize is what a hole takes from a metric screw of diameter d: its
// clearance holes, and its heads.
type screwSize struct {
	d                    float64
	fine, medium, coarse float64
	// capD and capK are the largest diameter of a socket head cap screw's
	// head, knurled, and its height; 0 for a size that has none.
	capD, capK float64
	// bore is the counterbore's diameter for that head by DIN 974-1's first
	// row, screws without washers; 0 where it is not confirmed.
	bore float64
	// sinkD is the diameter a countersunk socket screw's head would have
	// were its edge sharp, which the countersink takes; 0 for none.
	sinkD float64
}

// screwSizes are the clearance holes of ISO 273:1979 (read in IS 1821:1987,
// which reprints it), the heads of ISO 4762 (DIN 912) and those of ISO
// 10642, in millimetres, and the counterbores of DIN 974-1:2008. The
// standard itself was not at hand: they are of tables that quote it, two
// that agree from M3 to M20 and one or two for the sizes above. For M2 and
// M2.5 the one that has them differs from the others at M3, so those are
// left out.
var screwSizes = []screwSize{
	{d: 1.6, fine: 1.7, medium: 1.8, coarse: 2, capD: 3.14, capK: 1.6},
	{d: 1.8, fine: 2, medium: 2.1, coarse: 2.2},
	{d: 2, fine: 2.2, medium: 2.4, coarse: 2.6, capD: 3.98, capK: 2},
	{d: 2.5, fine: 2.7, medium: 2.9, coarse: 3.1, capD: 4.68, capK: 2.5},
	{d: 3, fine: 3.2, medium: 3.4, coarse: 3.6, capD: 5.68, capK: 3, bore: 6.5, sinkD: 6.72},
	{d: 3.5, fine: 3.7, medium: 3.9, coarse: 4.2},
	{d: 4, fine: 4.3, medium: 4.5, coarse: 4.8, capD: 7.22, capK: 4, bore: 8, sinkD: 8.96},
	{d: 5, fine: 5.3, medium: 5.5, coarse: 5.8, capD: 8.72, capK: 5, bore: 10, sinkD: 11.2},
	{d: 6, fine: 6.4, medium: 6.6, coarse: 7, capD: 10.22, capK: 6, bore: 11, sinkD: 13.44},
	{d: 7, fine: 7.4, medium: 7.6, coarse: 8},
	{d: 8, fine: 8.4, medium: 9, coarse: 10, capD: 13.27, capK: 8, bore: 15, sinkD: 17.92},
	{d: 10, fine: 10.5, medium: 11, coarse: 12, capD: 16.27, capK: 10, bore: 18, sinkD: 22.4},
	{d: 12, fine: 13, medium: 13.5, coarse: 14.5, capD: 18.27, capK: 12, bore: 20, sinkD: 26.88},
	{d: 14, fine: 15, medium: 15.5, coarse: 16.5, capD: 21.33, capK: 14, bore: 24, sinkD: 30.8},
	{d: 16, fine: 17, medium: 17.5, coarse: 18.5, capD: 24.33, capK: 16, bore: 26, sinkD: 33.6},
	{d: 18, fine: 19, medium: 20, coarse: 21},
	{d: 20, fine: 21, medium: 22, coarse: 24, capD: 30.33, capK: 20, bore: 33, sinkD: 40.32},
	{d: 22, fine: 23, medium: 24, coarse: 26},
	{d: 24, fine: 25, medium: 26, coarse: 28, capD: 36.39, capK: 24, bore: 40},
	{d: 27, fine: 28, medium: 30, coarse: 32},
	{d: 30, fine: 31, medium: 33, coarse: 35, capD: 45.39, capK: 30, bore: 50},
	{d: 33, fine: 34, medium: 36, coarse: 38},
	{d: 36, fine: 37, medium: 39, coarse: 42, capD: 54.46, capK: 36, bore: 58},
}

// screwOf is the entry of a metric thread's diameter.
func screwOf(s Spec) (screwSize, error) {
	if s.Form == FormMetric {
		for _, m := range screwSizes {
			if same(m.d, s.Diameter) {
				return m, nil
			}
		}
	}
	return screwSize{}, fmt.Errorf("no clearance hole is listed for %s: they are of the metric sizes M1.6 to M36; "+
		"give the diameter, or take the hole for its tap", s)
}

// HoleDiameter is the diameter of the hole for a screw of thread s: its
// clearance hole of ISO 273, or with FitTap the drill for its tap. That
// is the thread's diameter less its pitch for the 60° threads, the common
// rule, and the internal thread's minor diameter for the others.
func HoleDiameter(s Spec, fit HoleFit) (float64, error) {
	if fit == FitTap {
		if s.Form == FormMetric || s.Form == FormUnified {
			return s.Diameter - s.Pitch, nil
		}
		return s.MinorDiameter(), nil
	}
	m, err := screwOf(s)
	if err != nil {
		return 0, err
	}
	switch fit {
	case FitFine:
		return m.fine, nil
	case FitCoarse:
		return m.coarse, nil
	}
	return m.medium, nil
}

// Counterbore is the bore that takes the head of a socket head cap screw
// (ISO 4762) of thread s flush: that of DIN 974-1, or wider where the hole
// gives the shank more room than that gives the head, as a coarse one can.
// The head then has as much, and the bore is the next half millimetre up,
// as it is where no counterbore is listed. A tapped hole's is as a medium
// one's.
func Counterbore(s Spec, fit HoleFit) (diameter, depth float64, err error) {
	m, err := screwOf(s)
	if err != nil {
		return 0, 0, err
	}
	if m.capD == 0 {
		return 0, 0, fmt.Errorf("no socket head cap screw is listed for %s: give the counterbore's diameter and depth", s)
	}
	if fit == FitTap {
		fit = FitMedium
	}
	hole, err := HoleDiameter(s, fit)
	if err != nil {
		return 0, 0, err
	}
	return max(m.bore, math.Ceil(2*(m.capD+hole-m.d)-1e-9)/2), m.capK, nil
}

// Countersink is the diameter of the 90° countersink that takes the head
// of a countersunk socket screw (ISO 10642) of thread s flush: that of
// the head were its edge sharp.
func Countersink(s Spec) (float64, error) {
	m, err := screwOf(s)
	if err != nil {
		return 0, err
	}
	if m.sinkD == 0 {
		return 0, fmt.Errorf("no countersunk socket screw is listed for %s: give the countersink's diameter", s)
	}
	return m.sinkD, nil
}
