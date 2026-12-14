package script

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
)

// unitForm is a form of statements with a length, an angle and plain
// numbers, bounded and not.
const unitForm = `var form = Form{Fields: []Field{
	{Name: "width", Quantity: QuantityLength, Value: 30, Min: 1, Max: 200},
	{Name: "depth", Quantity: QuantityLength, Value: 2.5},
	{Name: "gap", Quantity: QuantityLength, Value: 0.0, Min: 0},
	{Name: "lean", Quantity: QuantityAngle, Value: 15.0, Min: -90, Max: 90},
	{Name: "turn", Quantity: QuantityAngle, Value: 0},
	{Name: "teeth", Value: 24, Min: 5, Max: nil},
	{Name: "ratio", Quantity: QuantityNumber, Value: 1.5, Max: 2.5},
	{Name: "count", Value: 1, Min: -1000000000, Max: 1000000000},
	{Name: "name", Value: "plate"},
}}
`

func readUnitForm(t *testing.T) *Form {
	t.Helper()
	f, err := ReadForm(unitForm)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A field's value and range show in the document's unit; a shown bound
// can always be given.
func TestFormShownInUnit(t *testing.T) {
	t.Parallel()
	f := readUnitForm(t)
	for _, c := range []struct {
		name        string
		unit        core.Unit
		shown, hint string
	}{
		{"width", core.UnitMM, "30", "mm, 1 to 200"},
		{"width", core.UnitInches, "1.1811", "in, 0.0393701 to 7.87401"},
		{"width", core.UnitFeetInches, "1.1811", "in, 0.0393701 to 7.87401"},
		{"width", core.UnitMeters, "0.03", "m, 0.001 to 0.2"},
		{"depth", core.UnitMM, "2.5", "mm"},
		{"gap", core.UnitInches, "0", "in, at least 0"},
		{"lean", core.UnitInches, "15", "degrees, -90 to 90"},
		{"turn", core.UnitMM, "0", "degrees"},
		{"teeth", core.UnitInches, "24", "a whole number, at least 5"},
		{"ratio", core.UnitInches, "1.5", "a number, at most 2.5"},
		{"name", core.UnitInches, "plate", ""},
	} {
		fd := f.Field(c.name)
		if got := fd.Shown(c.unit); got != c.shown {
			t.Errorf("%s in unit %d shows %q, want %q", c.name, c.unit, got, c.shown)
		}
		if got := fd.Hint(c.unit); got != c.hint {
			t.Errorf("%s in unit %d hints %q, want %q", c.name, c.unit, got, c.hint)
		}
	}
	for _, bound := range []string{"0.0393701", "7.87401", "1 mm", "200mm"} {
		if _, err := f.Accept(map[string]string{"width": bound}, core.UnitInches); err != nil {
			t.Errorf("a bound as it is shown: %v", err)
		}
	}
}

// Values are taken in the document's unit or the one they are written
// with, and given on in mm and degrees.
func TestFormAccept(t *testing.T) {
	t.Parallel()
	f := readUnitForm(t)
	for _, c := range []struct {
		name, value string
		unit        core.Unit
		want        string
	}{
		{"width", "40", core.UnitMM, "40"},
		{"width", "1.1", core.UnitInches, "27.94"},
		{"width", "0.1", core.UnitMeters, "100"},
		{"width", " 40 mm ", core.UnitInches, "40"},
		{"width", "1.5in", core.UnitMM, "38.1"},
		{"width", `1.5"`, core.UnitMM, "38.1"},
		{"width", "2 CM", core.UnitMM, "20"},
		{"width", "0.5ft", core.UnitMM, "152.4"},
		{"width", "0.5'", core.UnitMM, "152.4"},
		{"width", "0.1m", core.UnitInches, "100"},
		{"gap", "0", core.UnitInches, "0"},
		{"depth", "-3", core.UnitMM, "-3"},
		{"lean", "30", core.UnitInches, "30"},
		{"lean", "30deg", core.UnitMM, "30"},
		{"lean", "-30 °", core.UnitMM, "-30"},
		{"teeth", "30", core.UnitInches, "30"},
		{"ratio", "2.5", core.UnitInches, "2.5"},
		{"count", "1000000000", core.UnitMM, "1000000000"},
		{"count", "-1000000000", core.UnitMM, "-1000000000"},
		{"depth", "1e300m", core.UnitMM, "1e+303"},
	} {
		got, err := f.Accept(map[string]string{c.name: c.value}, c.unit)
		if err != nil || !maps.Equal(got, map[string]string{c.name: c.want}) {
			t.Errorf("%s=%s in unit %d: %v (%v), want %s", c.name, c.value, c.unit, got, err, c.want)
			continue
		}
		// What was accepted is taken as it is when the script runs.
		if _, err := ApplyForm(unitForm, got); err != nil {
			t.Errorf("%s=%s, accepted as %s: %v", c.name, c.value, got[c.name], err)
		}
	}
}

// A value that isn't a number or is out of range is refused with the
// field, the value and the range in the unit it was given in.
func TestFormAcceptRefuses(t *testing.T) {
	t.Parallel()
	f := readUnitForm(t)
	for _, c := range []struct {
		name, value string
		unit        core.Unit
		want        string
	}{
		{"width", "250", core.UnitMM, `width is a length from 1 to 200 mm, not "250"`},
		{"width", "0.5", core.UnitMM, `width is a length from 1 to 200 mm, not "0.5"`},
		{"width", "10", core.UnitInches, `width is a length from 0.0393701 to 7.87401 in, not "10"`},
		{"width", "10in", core.UnitMM, `width is a length from 0.0393701 to 7.87401 in, not "10in"`},
		{"width", "250mm", core.UnitInches, `width is a length from 1 to 200 mm, not "250mm"`},
		{"width", "wide", core.UnitMeters, `width is a length from 0.001 to 0.2 m, not "wide"`},
		{"width", "30deg", core.UnitMM, "width is a length from 1 to 200 mm"},
		{"width", "", core.UnitMM, `width is a length from 1 to 200 mm, not ""`},
		{"depth", "deep", core.UnitMM, `depth is a length in mm, not "deep"`},
		{"depth", "Inf", core.UnitMM, "depth is a length in mm"},
		{"gap", "-1", core.UnitMM, `gap is a length of at least 0 mm, not "-1"`},
		{"lean", "91", core.UnitInches, `lean is an angle from -90 to 90 degrees, not "91"`},
		{"turn", "5mm", core.UnitMM, `turn is an angle in degrees, not "5mm"`},
		{"teeth", "4", core.UnitMM, `teeth is a whole number of at least 5, not "4"`},
		{"teeth", "2.5", core.UnitMM, `teeth is a whole number of at least 5, not "2.5"`},
		{"count", "1000000001", core.UnitMM, `count is a whole number from`},
		{"count", "-1000000001", core.UnitMM, `count is a whole number from`},
		{"ratio", "2.500000001", core.UnitMM, `ratio is a number of at most 2.5`},
		{"depth", "1e308m", core.UnitMM, `depth is a length in m, not "1e308m"`},
		{"depth", "-1e308m", core.UnitMM, `depth is a length in m, not "-1e308m"`},
		{"depth", "1e308", core.UnitMeters, `depth is a length in m, not "1e308"`},
		{"ratio", "3", core.UnitMM, `ratio is a number of at most 2.5, not "3"`},
		{"ratio", "1mm", core.UnitMM, `ratio is a number of at most 2.5, not "1mm"`},
	} {
		_, err := f.Accept(map[string]string{c.name: c.value}, c.unit)
		if !errors.Is(err, ErrForm) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s=%s in unit %d: %v, want %q", c.name, c.value, c.unit, err, c.want)
		}
		if c.unit != core.UnitMM {
			continue
		}
		if _, err := ApplyForm(unitForm, map[string]string{c.name: c.value}); !errors.Is(err, ErrForm) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("ApplyForm with %s=%s: %v, want %q", c.name, c.value, err, c.want)
		}
	}
}

// A Quantity or a bound that doesn't go with its field is said when the
// form is read.
func TestFormNumberErrors(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ field, want string }{
		{`Value: 1, Min: 2`, "its Value 1 is not a whole number of at least 2"},
		{`Value: 5.0, Quantity: QuantityLength, Max: 2`, "its Value 5 is not a length of at most 2 mm"},
		{`Value: 1, Min: 3, Max: 2`, "its Min 3 is more than its Max 2"},
		{`Value: 1, Min: low`, "a Min is not a number written out"},
		{`Value: 1, Max: "9"`, "a Max is not a number written out"},
		{`Value: "x", Min: 1`, "a field with a Min or a Max has a number"},
		{`Value: true, Quantity: QuantityAngle`, "a length or an angle has a number"},
		{`Value: 1, Quantity: Length`, "a Quantity is QuantityNumber, QuantityLength or QuantityAngle"},
		{`Value: 1, Quantity: 2`, "a Quantity is QuantityNumber"},
	} {
		_, err := ReadForm("var f = Form{Fields: []Field{{Name: \"a\", " + c.field + "}}}")
		if !errors.Is(err, ErrForm) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", c.field, err, c.want)
		}
	}
}

// Every bound shown is inside the range, whatever the unit, and near it.
func TestBoundShownInside(t *testing.T) {
	t.Parallel()
	for mm := 0.07; mm < 5000; mm *= 1.37 {
		for _, per := range []float64{25.4, 304.8, 1000} {
			for _, b := range []float64{mm / per, -mm / per} {
				lo, err1 := strconv.ParseFloat(boundShown(b, true), 64)
				hi, err2 := strconv.ParseFloat(boundShown(b, false), 64)
				if err1 != nil || err2 != nil || lo < b || hi > b || lo-hi > 3e-5*max(b, -b) {
					t.Fatalf("a bound of %g shows as %g below and %g above", b, lo, hi)
				}
			}
		}
	}
}
