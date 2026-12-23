package symbols

import "strconv"

// Exit is what a script's os.Exit panics with instead of ending the
// program, which may be the application with a drawing open.
type Exit int

func (e Exit) Error() string { return "os.Exit(" + strconv.Itoa(int(e)) + ")" }
