package script

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/internal/fixtures"
	"github.com/telesapr/telesapr/pkg/internal/sweep"
	"github.com/telesapr/telesapr/pkg/script/api"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// scriptRoundTripKnown are the fixtures whose script doesn't build the
// model again, with why. The list may only shrink.
var scriptRoundTripKnown = map[string]string{}

// handlePrefix is the handle part of a group's name in Describe, which
// a model made again numbers afresh.
var handlePrefix = regexp.MustCompile(`\bg[0-9a-f]{3,}-`)

// volume is a volume in Describe, compared to four figures: a solid
// made again from the same sketch is the same to the tolerance its
// curves are followed at, not to the last bit.
var volume = regexp.MustCompile(`volume ([0-9.e+-]+) mm³`)

func roundVolume(s string) string {
	return volume.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseFloat(volume.FindStringSubmatch(m)[1], 64)
		if err != nil {
			return m
		}
		return "volume " + strconv.FormatFloat(v, 'g', 4, 64) + " mm³"
	})
}

// bounds is a solid's bounds in Describe, which it prints to a
// thousandth: a bound on a tie of that rounding, as a thread's crest at
// 3.9565 mm, prints either way as the last bit falls, so two summaries
// agree when their bounds are within a thousandth.
var bounds = regexp.MustCompile(`bounds \(([^)]*)\) to \(([^)]*)\)`)

// sameLine reports whether two lines of a summary agree: the same but
// for their bounds, within a thousandth, and their volumes, within one
// in the last of their four figures. A rounding at the fourth figure
// falls either way as the meshes' points do, and the constrained
// Delaunay mesher's points inside a face fall by rounding too.
func sameLine(a, b string) bool {
	if a == b {
		return true
	}
	rest := func(s string) string { return volume.ReplaceAllString(bounds.ReplaceAllString(s, ""), "") }
	if rest(a) != rest(b) {
		return false
	}
	near := func(xs, ys []string, within func(x, y float64) bool) bool {
		if len(xs) != len(ys) {
			return false
		}
		for i := range xs {
			x, errX := strconv.ParseFloat(xs[i], 64)
			y, errY := strconv.ParseFloat(ys[i], 64)
			if errX != nil || errY != nil || !within(x, y) {
				return false
			}
		}
		return true
	}
	if va, vb := volume.FindStringSubmatch(a), volume.FindStringSubmatch(b); va != nil || vb != nil {
		if va == nil || vb == nil || !near(va[1:], vb[1:], func(x, y float64) bool { return math.Abs(x-y) <= 1.01e-3*math.Max(math.Abs(x), math.Abs(y)) }) {
			return false
		}
	}
	ma, mb := bounds.FindStringSubmatch(a), bounds.FindStringSubmatch(b)
	if ma == nil && mb == nil {
		return true
	}
	if ma == nil || mb == nil {
		return false
	}
	return near(strings.Split(ma[1]+", "+ma[2], ", "), strings.Split(mb[1]+", "+mb[2], ", "), func(x, y float64) bool { return math.Abs(x-y) <= 0.0011 })
}

// modelSummary is what the round trip compares: each group's kind,
// name, requests and constraints counted, and how it solved with its
// DOF, problem, volume and bounds as Describe says them.
func modelSummary(d *api.Doc) []string {
	var out []string
	for _, g := range d.Groups() {
		out = append(out, fmt.Sprintf("%s %q: %d requests, %d constraints",
			g.Kind(), g.Name(), len(g.Requests()), len(g.Constraints())))
	}
	desc := d.Describe()
	if i := strings.Index(desc, "groups, in the order"); i >= 0 {
		desc = desc[i:]
	}
	if i := strings.Index(desc, "active group "); i >= 0 {
		desc = desc[:i]
	}
	for l := range strings.SplitSeq(desc, "\n") {
		l = strings.TrimSuffix(handlePrefix.ReplaceAllString(l, "g-"), "; active")
		l = roundVolume(l)
		out = append(out, l)
	}
	return out
}

// roundTrip writes the fixture's script, runs it on a new document and
// says how the models differ, "" when they don't.
func roundTrip(t *testing.T, path string) (string, []string) {
	t.Helper()
	orig, err := api.Open(path)
	if err != nil {
		return "opening: " + err.Error(), nil
	}
	src, notes := orig.Script()
	sk := sketch.NewSketch()
	sk.NewFile()
	host := api.NewSketchHost(sk, "")
	if err := RunSource(context.Background(), Options{Host: host}, "model.go", src); err != nil {
		if dir := os.Getenv("TELESAPR_SCRIPT_OUT"); dir != "" {
			_ = os.WriteFile(filepath.Join(dir, strings.ReplaceAll(strings.TrimPrefix(path, "../../testdata/"), "/", "_")+".go"), []byte(src), 0o644)
		}
		return "running the script: " + err.Error(), notes
	}
	made := api.NewDoc(host)
	want, got := modelSummary(orig), modelSummary(made)
	if slices.EqualFunc(want, got, sameLine) {
		return "", notes
	}
	if dir := os.Getenv("TELESAPR_SCRIPT_OUT"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, strings.ReplaceAll(strings.TrimPrefix(path, "../../testdata/"), "/", "_")+".go"), []byte(src), 0o644)
	}
	for i := range max(len(want), len(got)) {
		var w, g string
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if !sameLine(w, g) {
			return fmt.Sprintf("differs at line %d:\n want %s\n  got %s", i, w, g), notes
		}
	}
	return "differs", notes
}

// roundTripKeptThreads are the thread variants (fixtures.ThreadVariant)
// TestScriptRoundTrip writes and runs in the ordinary run: one for each
// field the thread call writes (the hand, reversed, internal and not
// through, through and the back load flank, the round root and
// clearance, a class and phase, a run-out, starts, a thread along a
// face's edge) and the bolt's plain helix. The other variants differ
// in their designation, whose text pkg/thread's round trip covers.
var roundTripKeptThreads = []string{
	"thread/screw_m8.tlspr", "thread/screw_m8_lh.tlspr", "thread/screw_m6_down.tlspr",
	"thread/blind_m6.tlspr", "thread/nut_s20_back.tlspr", "thread/screw_butt_round.tlspr",
	"thread/screw_m10_6g.tlspr", "thread/phased_runout_m8.tlspr", "thread/lead_tr20.tlspr",
	"thread/face_m8.tlspr", "thread/bolt_m8x30.tlspr",
}

// roundTripLarge are the imported drawings whose scripts replay hundreds
// of requests and constraints, half a minute or more each, and add no
// call the other imports don't write: text_alignments keeps the text,
// in both import modes.
var roundTripLarge = []string{
	"importdxf/golden/ezdxf/text_negative_extrusion.tlspr",
	"importdxf/golden/ezdxf/text_negative_extrusion.3d.tlspr",
	"importdxf/golden/ezdxf/insert_bricscad_level_1.tlspr",
	"importdxf/golden/ezdxf/insert_bricscad_level_1.3d.tlspr",
}

// Every fixture's script builds its model again, but those listed in
// scriptRoundTripKnown. The ordinary run leaves out the thread variants
// but roundTripKeptThreads and the drawings of roundTripLarge, which
// were two thirds of its time, the race detector's takes a fifth of the
// rest (fixtures.Sample); TELESAPR_SWEEP=1 runs every fixture.
func TestScriptRoundTrip(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("writes and runs a script for every .tlspr fixture, about a minute")
	}
	paths, err := fixtures.Walk(".tlspr")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range slices.Concat(roundTripKeptThreads, roundTripLarge) {
		if !slices.Contains(paths, p) {
			t.Errorf("no fixture %s", p)
		}
	}
	paths = sweep.Without(paths, func(p string) bool {
		return fixtures.ThreadVariant(p) && !slices.Contains(roundTripKeptThreads, p) ||
			slices.Contains(roundTripLarge, p)
	})
	paths = fixtures.Sample(paths)
	type outcome struct{ path, diff string }
	results := make([]outcome, len(paths))
	t.Run("fixtures", func(t *testing.T) {
		for i, p := range paths {
			t.Run(p, func(t *testing.T) {
				t.Parallel()
				diff, _ := roundTrip(t, fixtures.Path(p))
				results[i] = outcome{p, diff}
			})
		}
	})
	ok := 0
	for _, r := range results {
		name := r.path
		_, known := scriptRoundTripKnown[name]
		switch {
		case r.diff == "":
			ok++
			if known {
				t.Errorf("%s comes back now: take it off scriptRoundTripKnown", name)
			}
		case !known:
			t.Errorf("%s: %s", name, r.diff)
		}
	}
	t.Logf("%d of %d fixtures come back from their scripts", ok, len(paths))
}
