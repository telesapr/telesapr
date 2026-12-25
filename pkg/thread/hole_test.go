package thread

import (
	"math"
	"testing"
)

// TestHoleSizes reads the hole, the counterbore and the countersink of a
// few sizes off their tables, and sees each size's grow with its fit.
func TestHoleSizes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size                    string
		fine, medium, wide, tap float64
		bore, deep, sink        float64
	}{
		{"M3", 3.2, 3.4, 3.6, 2.5, 6.5, 3, 6.72},
		{"M6", 6.4, 6.6, 7, 5, 11, 6, 13.44},
		{"M8x1", 8.4, 9, 10, 7, 15, 8, 17.92},
		{"M12", 13, 13.5, 14.5, 10.25, 20, 12, 26.88},
	} {
		s, err := Parse(tc.size)
		if err != nil {
			t.Fatal(err)
		}
		for fit, want := range map[HoleFit]float64{FitFine: tc.fine, FitMedium: tc.medium, FitCoarse: tc.wide, FitTap: tc.tap} {
			if got, err := HoleDiameter(s, fit); err != nil || math.Abs(got-want) > 1e-9 {
				t.Errorf("%s %s: hole %g, %v, want %g", tc.size, fit, got, err, want)
			}
		}
		if d, k, err := Counterbore(s, FitMedium); err != nil || d != tc.bore || k != tc.deep {
			t.Errorf("%s: counterbore %g by %g, %v, want %g by %g", tc.size, d, k, err, tc.bore, tc.deep)
		}
		if d, err := Countersink(s); err != nil || d != tc.sink {
			t.Errorf("%s: countersink %g, %v, want %g", tc.size, d, err, tc.sink)
		}
	}
	last := screwSize{}
	for _, m := range screwSizes {
		if !(m.d > last.d && m.d < m.fine && m.fine < m.medium && m.medium < m.coarse) {
			t.Errorf("M%g is out of order: %+v", m.d, m)
		}
		last = m
	}
}

// TestCounterboreSizes compares the counterbores with DIN 974-1's first
// row, and sees that a coarse hole's is no narrower, and wider where the
// screw has more play in it than the row's bore leaves its head.
func TestCounterboreSizes(t *testing.T) {
	t.Parallel()
	for size, want := range map[string][2]float64{
		"M2": {4.5, 5}, "M3": {6.5, 6.5}, "M4": {8, 8.5}, "M5": {10, 10}, "M6": {11, 11.5}, "M8": {15, 15.5},
		"M10": {18, 18.5}, "M12": {20, 21}, "M14": {24, 24}, "M16": {26, 27}, "M20": {33, 34.5},
		"M24": {40, 40.5}, "M30": {50, 50.5}, "M36": {58, 60.5},
	} {
		s, err := Parse(size)
		if err != nil {
			t.Fatal(err)
		}
		for i, fit := range []HoleFit{FitMedium, FitCoarse} {
			if d, _, err := Counterbore(s, fit); err != nil || d != want[i] {
				t.Errorf("%s %v: counterbore %g, %v, want %g", size, fit, d, err, want[i])
			}
		}
	}
}

// TestHoleSizesRefused has no clearance hole for an inch thread, whose
// tap drill there is, and no head for a size without one.
func TestHoleSizesRefused(t *testing.T) {
	t.Parallel()
	inch, err := Parse("1/4-20 UNC")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := HoleDiameter(inch, FitMedium); err == nil {
		t.Error("a clearance hole for 1/4-20 UNC")
	}
	if d, err := HoleDiameter(inch, FitTap); err != nil || math.Abs(d-25.4/4+25.4/20) > 1e-9 {
		t.Errorf("tap drill %g, %v", d, err)
	}
	pipe, err := Parse("G1/2")
	if err != nil {
		t.Fatal(err)
	}
	if d, err := HoleDiameter(pipe, FitTap); err != nil || d != pipe.MinorDiameter() {
		t.Errorf("tap drill of G1/2 %g, %v", d, err)
	}
	m7, err := Parse("M7")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Counterbore(m7, FitFine); err == nil {
		t.Error("a counterbore for M7")
	}
	if _, err := Countersink(m7); err == nil {
		t.Error("a countersink for M7")
	}
	if _, err := ParseHoleFit("snug"); err == nil {
		t.Error("a fit named snug")
	}
	for _, f := range AllHoleFits() {
		if got, err := ParseHoleFit(f.String()); err != nil || got != f {
			t.Errorf("%v read back as %v, %v", f, got, err)
		}
	}
	if f, err := ParseHoleFit(""); err != nil || f != FitMedium {
		t.Errorf("no fit is %v, %v, want medium", f, err)
	}
}
