package script

import "slices"

// pass is a rewrite of source that only put text in: the source as it
// was, and what was put in at offsets of it, in order.
type pass struct {
	src     string
	inserts []insert
}

// passes are the rewrites source went through, the first one first.
type passes []pass

// add notes a rewrite of src, if it put anything in.
func (p *passes) add(src string, inserts []insert) {
	if len(inserts) > 0 {
		*p = append(*p, pass{src: src, inserts: inserts})
	}
}

// unplace counts a place in the source as the passes left it from the
// source as it was before them: what was put in last is taken out
// first.
func (p passes) unplace(line, col int) (int, int) {
	for _, was := range slices.Backward(p) {
		line, col = unplace(was.src, was.inserts, line, col)
	}
	return line, col
}

// unkey is err with its place, which the interpreter counts in the
// source as the passes left it, counted from the source as it was.
func (p passes) unkey(err error) error {
	for _, was := range slices.Backward(p) {
		err = unkey(err, was.src, was.inserts)
	}
	return err
}

// workRound is src with every statement written so that the interpreter
// takes it for what it means in Go, where it is known not to
// (keyElements, zeroNamedResults, assignSeveral), and the rewrites made.
// None moves a line.
func workRound(src string) (string, passes) {
	var done passes
	keys := keyElements(src)
	done.add(src, keys.inserts)
	text, inserts := zeroNamedResults(keys.src)
	done.add(keys.src, inserts)
	out, inserts := assignSeveral(text)
	done.add(text, inserts)
	return out, done
}
