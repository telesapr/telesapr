// Package console is what a script's console adds to Go: a script has
// its functions without importing it. An engine (package script) gives
// each interpreter its own in place of those here.
package console

// Help prints what x is and what it can do, or for a string what goes
// by that name; without x it prints a summary.
func Help(x ...any) {}
