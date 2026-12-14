package script

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/script/api"
)

// This file is the numbers of a script's form: what a field's number
// is, its bounds, and the one check of a value given for a field, in
// the window's dialog, with --set or over MCP. A script has lengths in
// mm and angles in degrees; a value given may be in another unit, and
// what is said of it is in that one.

// formUnit is a unit a field's number can be given in.
type formUnit struct {
	// names are what may stand after the number, the one messages use
	// first.
	names []string
	// per is how many mm, or degrees, one of it is.
	per float64
}

// The units a length and an angle may be given in.
var (
	lengthUnits = []formUnit{
		{[]string{"mm"}, 1},
		{[]string{"cm"}, 10},
		{[]string{"in", `"`}, 25.4},
		{[]string{"ft", "'"}, 304.8},
		// After mm, which ends in it.
		{[]string{"m"}, 1000},
	}
	angleUnits = []formUnit{{[]string{"degrees", "deg", "°"}, 1}}
)

// formQuantities are the names of api's quantities in a script.
var formQuantities = map[string]api.Quantity{
	"QuantityNumber": api.QuantityNumber,
	"QuantityLength": api.QuantityLength,
	"QuantityAngle":  api.QuantityAngle,
}

// quantityOf is the quantity a field's Quantity names.
func quantityOf(e ast.Expr) (api.Quantity, error) {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		e = sel.Sel
	}
	if id, ok := e.(*ast.Ident); ok {
		if q, ok := formQuantities[id.Name]; ok {
			return q, nil
		}
	}
	return 0, errors.New("a Quantity is QuantityNumber, QuantityLength or QuantityAngle")
}

// boundOf is the number of a field's Min or Max, called key; nil for
// nil, which is no bound.
func boundOf(key string, e ast.Expr) (*float64, error) {
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return nil, nil
	}
	sign := 1.0
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		sign, e = -1, u.X
	}
	if lit, ok := e.(*ast.BasicLit); ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT) {
		if x, err := strconv.ParseFloat(lit.Value, 64); err == nil {
			x *= sign
			return &x, nil
		}
	}
	return nil, fmt.Errorf("a %s is not a number written out", key)
}

// checkNumber checks a field's Quantity and bounds against each other
// and its Value, and takes the Value of a length or an angle written as
// a whole number for one that may have a fraction.
func (fd *FormField) checkNumber() error {
	number := fd.Kind == FieldInt || fd.Kind == FieldFloat
	switch {
	case !number && fd.Quantity != api.QuantityNumber:
		return errors.New("a field that is a length or an angle has a number for its Value")
	case !number && (fd.Min != nil || fd.Max != nil):
		return errors.New("a field with a Min or a Max has a number for its Value")
	case !number:
		return nil
	case fd.Min != nil && fd.Max != nil && *fd.Min > *fd.Max:
		return fmt.Errorf("its Min %s is more than its Max %s", formNumber(*fd.Min), formNumber(*fd.Max))
	}
	if fd.Quantity != api.QuantityNumber {
		fd.Kind = FieldFloat
	}
	x, err := strconv.ParseFloat(fd.Value, 64)
	if err != nil {
		return err
	}
	if !fd.inRange(x) {
		return fmt.Errorf("its Value %s is not %s", fd.Value, fd.describe(fd.unit(core.UnitMM)))
	}
	return nil
}

// unit is the unit the field's number is in when it is given without
// one, in a document whose unit is u. Feet and inches count in inches,
// as in the window.
func (fd *FormField) unit(u core.Unit) formUnit {
	switch fd.Quantity {
	case api.QuantityAngle:
		return angleUnits[0]
	case api.QuantityLength:
		i := slices.IndexFunc(lengthUnits, func(l formUnit) bool { return l.per == u.MmPer() })
		return lengthUnits[max(i, 0)]
	}
	return formUnit{names: []string{""}, per: 1}
}

// rangeSlack is how far past a bound, as a part of it, a length may be
// for the rounding of its unit: 1 in is 25.4 mm only nearly. Other
// numbers are in the unit of their bounds, which are exact.
const rangeSlack = 1e-9

// inRange reports whether x, in mm or degrees, is within the field's
// bounds.
func (fd *FormField) inRange(x float64) bool {
	slack := 0.0
	if fd.Quantity == api.QuantityLength {
		slack = rangeSlack
	}
	return (fd.Min == nil || x >= *fd.Min-slack*math.Abs(*fd.Min)) &&
		(fd.Max == nil || x <= *fd.Max+slack*math.Abs(*fd.Max))
}

// formDigits is how many digits a number of a form is shown with.
const formDigits = 6

// formNumber is a number as a form and what is said of it show it.
func formNumber(x float64) string { return strconv.FormatFloat(x, 'g', formDigits, 64) }

// boundShown is a bound as it is shown, rounded to the inside of the range,
// so that what is shown can be given: 200 mm is 7.87402 in, and that a
// little more than 200 mm.
func boundShown(bound float64, isMin bool) string {
	shown := formNumber(bound)
	x, err := strconv.ParseFloat(shown, 64)
	if err != nil || x == bound || (x > bound) == isMin {
		return shown
	}
	// math.Floor's is the exponent of the first digit.
	last := math.Pow(10, math.Floor(math.Log10(math.Abs(bound)))-formDigits+1)
	if !isMin {
		last = -last
	}
	return formNumber(x + last)
}

// bounds is the field's range in unit, as "from 1 to 50 mm" with from
// and " to ", "" if it has none.
func (fd *FormField) bounds(unit formUnit, from, least, most string) string {
	var lo, hi string
	if fd.Min != nil {
		lo = boundShown(*fd.Min/unit.per, true)
	}
	if fd.Max != nil {
		hi = boundShown(*fd.Max/unit.per, false)
	}
	switch {
	case lo != "" && hi != "":
		return from + lo + " to " + hi
	case lo != "":
		return least + lo
	case hi != "":
		return most + hi
	}
	return ""
}

// describe is what the field takes, its range in unit.
func (fd *FormField) describe(unit formUnit) string {
	what := "a number"
	switch {
	case fd.Quantity == api.QuantityLength:
		what = "a length"
	case fd.Quantity == api.QuantityAngle:
		what = "an angle"
	case fd.Kind == FieldInt:
		what = "a whole number"
	}
	if b := fd.bounds(unit, "from ", "of at least ", "of at most "); b != "" {
		return strings.TrimSpace(what + " " + b + " " + unit.names[0])
	}
	if unit.names[0] != "" {
		what += " in " + unit.names[0]
	}
	return what
}

// Hint is what a dialog shows after the field's entry in a document
// whose unit is u: the unit of its number, or what kind of one it is,
// and its range.
func (fd *FormField) Hint(u core.Unit) string {
	var hint string
	unit := fd.unit(u)
	switch {
	case fd.Kind == FieldInt:
		hint = "a whole number"
	case fd.Kind != FieldFloat:
		return ""
	case unit.names[0] != "":
		hint = unit.names[0]
	default:
		hint = "a number"
	}
	if b := fd.bounds(unit, "", "at least ", "at most "); b != "" {
		hint += ", " + b
	}
	return hint
}

// Shown is the field's value as a dialog shows it, a length in u.
func (fd *FormField) Shown(u core.Unit) string {
	per := fd.unit(u).per
	if per == 1 {
		return fd.Value
	}
	x, err := strconv.ParseFloat(fd.Value, 64)
	if err != nil {
		return fd.Value
	}
	return formNumber(x / per)
}

// parseNumber reads a number, in unit or with one of units after it,
// and gives it as it is written and the unit it is in. ok is false for
// what isn't a number.
func parseNumber(text string, unit formUnit, units []formUnit) (x float64, in formUnit, ok bool) {
	in = unit
	lower := strings.ToLower(text)
find:
	for _, u := range units {
		for _, name := range u.names {
			if number, found := strings.CutSuffix(lower, name); found {
				lower, in = strings.TrimSpace(number), u
				break find
			}
		}
	}
	x, err := strconv.ParseFloat(lower, 64)
	return x, in, err == nil && !math.IsInf(x, 0) && !math.IsNaN(x)
}

// accept is the one check of a value given for a field: it returns it
// as the script has it, a length in mm and an angle in degrees, or an
// error that names the field, the value and what the field takes, in
// the unit the value was given in. A length without a unit is in u.
func (fd *FormField) accept(value string, u core.Unit) (string, error) {
	value = strings.TrimSpace(value)
	refuse := func(takes string) (string, error) {
		return "", fmt.Errorf("%w: %s is %s, not %q", ErrForm, fd.Name, takes, value)
	}
	switch fd.Kind {
	case FieldInt:
		n, err := strconv.Atoi(value)
		if err != nil || !fd.inRange(float64(n)) {
			return refuse(fd.describe(fd.unit(u)))
		}
		return strconv.Itoa(n), nil
	case FieldFloat:
		var units []formUnit
		switch fd.Quantity {
		case api.QuantityLength:
			units = lengthUnits
		case api.QuantityAngle:
			units = angleUnits
		}
		x, unit, ok := parseNumber(value, fd.unit(u), units)
		if !ok || !fd.inRange(x*unit.per) {
			return refuse(fd.describe(unit))
		}
		if unit.per == 1 {
			return strconv.FormatFloat(x, 'g', -1, 64), nil
		}
		// 1.1 in is 27.94 mm, not 27.939999999999998.
		mm, err := strconv.ParseFloat(strconv.FormatFloat(x*unit.per, 'g', 15, 64), 64)
		if err != nil || math.IsInf(mm, 0) {
			// A number in its unit, and more than one holds in mm.
			return refuse(fd.describe(unit))
		}
		return strconv.FormatFloat(mm, 'g', -1, 64), nil
	case FieldBool:
		b, err := strconv.ParseBool(value)
		if err != nil {
			return refuse("true or false")
		}
		return strconv.FormatBool(b), nil
	case FieldChoice:
		if !slices.Contains(fd.Choices, value) {
			return refuse("one of " + strings.Join(fd.Choices, ", "))
		}
	}
	return value, nil
}

// Accept checks values given by field name, as a dialog has them in a
// document whose unit is u, and returns them as ApplyForm takes them,
// with lengths in mm. The first that doesn't fit, in the order of the
// form, is the error.
func (f *Form) Accept(values map[string]string, u core.Unit) (map[string]string, error) {
	out := make(map[string]string, len(values))
	for i := range f.Fields {
		fd := &f.Fields[i]
		value, given := values[fd.Name]
		if !given {
			continue
		}
		v, err := fd.accept(value, u)
		if err != nil {
			return nil, err
		}
		out[fd.Name] = v
	}
	return out, nil
}
