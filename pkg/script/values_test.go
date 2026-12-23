package script

import "testing"

// A call of two results beside other arguments is said in the
// script's words, not the interpreter's; alone it prints both.
func TestSeveralValuesBesideArguments(t *testing.T) {
	t.Parallel()
	got := console(t, newHost(),
		`fmt.Println(doc.Active().Analyze().Bounds())`,
		`fmt.Println("box", doc.Active().Analyze().Bounds())`,
		`fmt.Printf("%v\n", doc.Active().Analyze().Bounds())`,
	)
	const msg = "error: multiple-value doc.Active().Analyze().Bounds() (value of type (lo api.Vec, hi api.Vec)) in single-value context; name each value first, as in lo, hi := g.Analyze().Bounds()\n"
	want := "{0 0 0} {0 0 0}\n" + msg + msg
	if got != want {
		t.Errorf("the console showed:\n%s\nwant:\n%s", got, want)
	}
}
