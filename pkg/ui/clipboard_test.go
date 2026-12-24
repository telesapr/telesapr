package ui

import (
	"math"
	"testing"

	"github.com/telesapr/telesapr/pkg/platform"
)

// TestPasteTransformedRefusesNoNumber: an infinite or huge angle, scale
// or count is refused with a message and changes nothing (such an angle
// hung the program); an angle of many turns is brought within one.
func TestPasteTransformedRefusesNoNumber(t *testing.T) {
	t.Parallel()
	ss, p := newTestApp(t)
	tw := ss.TW
	paste := &tw.shown.paste
	paste.times, paste.theta, paste.scale = 2, 0.5, -1.5
	was := *paste
	for _, m := range []Edit{editPasteTimesRepeated, editPasteAngle, editPasteScale} {
		for _, s := range []string{"1/0", "-1/0", "0/0", "1e20"} {
			tw.edit.meaning = m
			n := len(p.DialogsShown)
			p.DialogResponses = []platform.Response{platform.ResponseOK}
			if !tw.EditControlDoneForPaste(s) || len(p.DialogsShown) != n+1 {
				t.Errorf("%q as parameter %d: %d messages, want 1", s, m, len(p.DialogsShown)-n)
			}
			if *paste != was {
				t.Fatalf("%q as parameter %d was taken: %+v", s, m, *paste)
			}
		}
	}
	for s, deg := range map[string]float64{"180": 180, "-180": 180, "3600000090": 90, "-370": -10} {
		tw.edit.meaning = editPasteAngle
		tw.EditControlDoneForPaste(s)
		if got := paste.theta * 180 / math.Pi; math.Abs(got-deg) > 1e-5 {
			t.Errorf("%s° became %g°, want %g°", s, got, deg)
		}
	}
}
