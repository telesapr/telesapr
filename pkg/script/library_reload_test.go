package script

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// libraryConsole is a console on a library folder that a test changes.
type libraryConsole struct {
	t       *testing.T
	dir     string
	e       *Engine
	notices bytes.Buffer
}

func newLibraryConsole(t *testing.T) *libraryConsole {
	t.Helper()
	c := &libraryConsole{t: t, dir: t.TempDir()}
	e, err := New(Options{Host: newHost(), Library: c.dir, Notices: &c.notices, Stdout: &c.notices, Stderr: &c.notices})
	if err != nil {
		t.Fatal(err)
	}
	c.e = e
	return c
}

// write writes a file of the library.
func (c *libraryConsole) write(name, text string) {
	c.t.Helper()
	path := filepath.Join(c.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

// feed gives the console a line and returns what it shows.
func (c *libraryConsole) feed(line string) (string, error) {
	c.t.Helper()
	shown, more, err := c.e.Feed(context.Background(), line)
	if more {
		c.t.Fatalf("%s: the console wants more", line)
	}
	return shown, err
}

// want checks what the console shows for a line.
func (c *libraryConsole) want(line, want string) {
	c.t.Helper()
	if got, err := c.feed(line); err != nil || got != want {
		c.t.Errorf("%s: %q (%v), want %q", line, got, err, want)
	}
}

// wantError checks that a line fails, saying each of want.
func (c *libraryConsole) wantError(line string, want ...string) {
	c.t.Helper()
	got, err := c.feed(line)
	if err == nil {
		c.t.Errorf("%s: %q, want an error saying %q", line, got, want)
		return
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			c.t.Errorf("%s: %v, want an error saying %q", line, err, w)
		}
	}
	// The library's folder is said as it is, and on Windows its short
	// name can have a ~ in it, as C:\Users\RUNNER~1.
	if said := strings.ReplaceAll(err.Error(), c.dir, ""); strings.Contains(said, "@") || strings.Contains(said, "~") {
		c.t.Errorf("%s: the error names a version: %v", line, err)
	}
}

// A console sees a library file changed since it imported the package,
// at the next statement that names it as at one that imports it again,
// and keeps its variables.
func TestLibraryReload(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	c.write("gears/gears.go", "package gears\n\nvar Count = 0\n\nfunc Size() int { Count++; return 1 }\n\nfunc Calls() int { return Count }\n")
	c.want(`import "gears"`, "")
	c.want(`import r "strings"`, "")
	c.want("n, s := 41, \"kept\"", "")
	c.want("xs := []float64{1.5, 2.5}", "")
	c.want("line := doc.Sketch.Line(V(0, 0, 0), V(7, 0, 0))", "")
	c.want("func old() int { return gears.Size() }", "")
	c.want("gears.Size()", "1")
	c.want("gears.Calls()", "1")
	if c.notices.Len() != 0 {
		t.Errorf("nothing changed, and the console said %q", c.notices.String())
	}

	c.write("gears/gears.go", "package gears\n\nvar Count = 0\n\nfunc Size() int { Count++; return 2 }\n\nfunc Calls() int { return Count }\n\nfunc New() string { return \"new\" }\n")
	c.want("n + 1", "42")
	if c.notices.Len() != 0 {
		t.Errorf("a statement without the package said %q", c.notices.String())
	}
	c.want("gears.Size()", "2")
	for _, w := range []string{"its files changed: gears.", "variables are kept", "define a function that calls it again"} {
		if !strings.Contains(c.notices.String(), w) {
			t.Errorf("the console said %q, want it to say %q", c.notices.String(), w)
		}
	}
	c.want("gears.New()", `"new"`)
	c.want("gears.Calls()", "1")
	c.want("old()", "1")
	c.want("func old() int { return gears.Size() }", "")
	c.want("old()", "2")
	c.want("n", "41")
	c.want(`r.ToUpper(s)`, `"KEPT"`)
	c.want("xs[1]", "2.5")
	c.want("line.Length()", "7")
	c.want("rand.Intn(1) + len(fmt.Sprint(math.Pi)[:1])", "1")

	// An import of it again reads it again too, and leaves one name.
	c.write("gears/gears.go", "package gears\n\nfunc Size() int { return 3 }\n")
	c.want(`import "gears"`, "")
	c.want("gears.Size()", "3")
	c.want(`import g "gears"`, "")
	c.want("g.Size() + gears.Size()", "6")
	c.wantError("gears.New()", "undefined selector: gears.New")
	c.wantError(`import "nothere"`, "no such package", "nothere")
	c.wantError("nope(1)", "undefined: nope")
	c.wantError("xs[5]", "index out of range")
}

// What a package imports from the library is read again with it, and
// only what has changed is.
func TestLibraryReloadDependencies(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	c.write("shop/size/size.go", "package size\n\nconst Module = 2\n")
	c.write("shop/other/other.go", "package other\n\nvar N = 0\n\nfunc Next() int { N++; return N }\n")
	c.write("gears/gears.go", "package gears\n\nimport (\n\t\"shop/other\"\n\tz \"shop/size\"\n)\n\nfunc Pitch(n int) int { return z.Module * n }\n\nfunc Next() int { return other.Next() }\n")
	c.want(`import "gears"`, "")
	c.want("gears.Pitch(10) + gears.Next()", "21")
	c.write("shop/size/size.go", "package size\n\nconst Module = 3\n")
	c.want("gears.Pitch(10)", "30")
	if got := c.notices.String(); !strings.Contains(got, "changed: gears, shop/size.") {
		t.Errorf("the console said %q", got)
	}
	c.want("gears.Next()", "2")
	c.want(`import "shop/size"`, "")
	c.want("size.Module", "3")

	// Both names follow a change of the one under the other.
	c.write("shop/size/size.go", "package size\n\nconst Module = 4\n")
	c.want("gears.Pitch(1)", "4")
	c.want("size.Module", "4")
	// A package may start to import another, and nested ones.
	c.write("gears/teeth/teeth.go", "package teeth\n\nimport \"shop/size\"\n\nconst N = 7 * size.Module\n")
	c.write("gears/gears.go", "package gears\n\nimport \"gears/teeth\"\n\nfunc Pitch(n int) int { return teeth.N * n }\n")
	c.want("gears.Pitch(2)", "56")
	c.write("shop/size/size.go", "package size\n\nconst Module = 1\n")
	c.want("gears.Pitch(2)", "14")

	// One that imports itself says so, and by what way.
	c.write("shop/size/size.go", "package size\n\nimport \"gears\"\n\nconst Module = gears.N\n")
	c.wantError("gears.Pitch(1)", "import cycle not allowed", "gears imports gears/teeth imports shop/size imports gears")
	c.write("shop/size/size.go", "package size\n\nconst Module = 2\n")
	c.want("gears.Pitch(1)", "14")
}

// A library file that no longer compiles is an error of the statements
// that name its package, with the place in the file, and of no others;
// corrected, it is read again, and the variables are still there.
func TestLibraryReloadBroken(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	const good = "package gears\n\nimport \"shop/size\"\n\ntype Gear struct{ N int }\n\nfunc Make(n int) Gear { return Gear{n * size.Module} }\n"
	c.write("shop/size/size.go", "package size\n\nconst Module = 1\n")
	c.write("gears/gears.go", "package gears\n\nfunc Make(n int) int { return n + }\n")

	// Broken from the start, it can be imported once it is corrected.
	c.wantError(`import "gears"`, `library package "gears": gears/gears.go:3:35`)
	c.wantError(`import "gears"`, "gears/gears.go:3:35")
	c.write("gears/gears.go", good)
	c.want(`import "gears"`, "")
	c.want("g := gears.Make(5)", "")
	c.want("k, name := 1, \"a\"", "")

	for i, bad := range []struct{ file, text, want string }{
		{"gears/gears.go", "package gears\n\nfunc Make(n int) int { return nothere }\n", "gears/gears.go:3:31: undefined: nothere"},
		{"gears/gears.go", "package gears\n\nfunc Make(\n", "gears/gears.go:"},
		{"gears/gears.go", "package gears\n\nvar a, b = 1, f()\n\nfunc f() int { panic(\"no luck\") }\n\nfunc Make(n int) int { return n }\n", "no luck"},
		{"gears/gears.go", "package gears\n\nimport \"shop/nothere\"\n\nfunc Make(n int) int { return nothere.N }\n", `no such package "shop/nothere"`},
		{"shop/size/size.go", "package size\n\nconst Module = missing\n", "shop/size/size.go:3:"},
	} {
		c.write(bad.file, bad.text)
		c.wantError("gears.Make(1)", `library package "gears"`, bad.want)
		c.want("k + g.N", fmt.Sprint(6+i))
		c.want(fmt.Sprintf("v%d := []string{name, \"b%d\"}", i, i), "")
		c.want("k++", "")
		c.wantError("gears.Make(1)", bad.want)
		// Corrected, and changed.
		c.write("shop/size/size.go", fmt.Sprintf("package size\n\nconst Module = %d\n", i+2))
		c.write("gears/gears.go", good)
		c.want("gears.Make(10).N", fmt.Sprint(10*(i+2)))
		c.want("g.N", "5")
		c.want(fmt.Sprintf("v%d[1] + name", i), fmt.Sprintf(`"b%da"`, i))
	}
	// Its type's fields are the same, so the value of the first is one.
	c.want("g = gears.Make(1)", "")
	c.want("g.N", "6")
	// With other fields it isn't, and the console says why.
	c.write("gears/gears.go", strings.Replace(good, "N int }", "N int; Name string }", 1)+"\n")
	c.write("gears/gears.go", strings.ReplaceAll(strings.Replace(good, "N int }", "N int; Name string }", 1), "Gear{n * size.Module}", "Gear{N: n}"))
	c.wantError("g = gears.Make(1)", "before its library package was read again")
	c.want("g := gears.Make(9)", "")
	c.want("g.N", "9")
}

// A generic function of a package read again is the new one, for types
// it was used with before too.
func TestLibraryReloadGeneric(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	const src = "package gears\n\nfunc Twice[T int | float64](x T) T { return x * 2 }\n"
	c.write("gears/gears.go", src)
	c.want(`import "gears"`, "")
	c.want("gears.Twice(4)", "8")
	c.write("gears/gears.go", strings.Replace(src, "x * 2", "x * 20", 1))
	c.want("gears.Twice(4)", "80")
	c.want("gears.Twice(0.5)", "10")
}

// A dot import follows the files too, without a name to tell it by.
func TestLibraryReloadDotImport(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 1 }\n")
	c.want(`import . "gears"`, "")
	c.want("Teeth()", "1")
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 2 }\n")
	c.want("Teeth()", "2")
	c.want("doc.Active().Name()", c.mustShow("doc.Active().Name()"))
}

func (c *libraryConsole) mustShow(line string) string {
	c.t.Helper()
	s, err := c.feed(line)
	if err != nil {
		c.t.Fatal(err)
	}
	return s
}

// A package taken out of the library stays in the console that has it,
// and can't be imported again; another folder's package of that name
// takes its place.
func TestLibraryReloadRemoved(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 1 }\n")
	c.want(`import "gears"`, "")
	if err := os.RemoveAll(filepath.Join(c.dir, "gears")); err != nil {
		t.Fatal(err)
	}
	c.want("gears.Teeth()", "1")
	c.wantError(`import "gears"`, `no such package "gears"`)
	c.dir = t.TempDir()
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 2 }\n")
	c.e.SetLibrary(c.dir)
	c.want("gears.Teeth()", "2")
}

// Statements run together, as an AI program's, read the library as
// they come to it, and a program sees it as it is.
func TestLibraryReloadRun(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	ctx := context.Background()
	const code = "import \"gears\"\nn := gears.Teeth()\nn"
	const program = "package main\n\nimport \"gears\"\n\nfunc main() { println(gears.Teeth()) }\n"
	for want := 1; want <= 3; want++ {
		c.write("gears/gears.go", fmt.Sprintf("package gears\n\nfunc Teeth() int { return %d }\n", want))
		shown, err := c.e.Run(ctx, "script", code)
		if err != nil || shown != fmt.Sprint(want) {
			t.Errorf("run %d gave %q (%v)", want, shown, err)
		}
		if _, err := c.e.Run(ctx, "prog.go", program); err != nil {
			t.Errorf("program %d: %v", want, err)
		}
	}
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return no }\n")
	for name, src := range map[string]string{"script": code, "prog.go": program} {
		_, err := c.e.Run(ctx, name, src)
		serr, ok := errors.AsType[*Error](err)
		if !ok || !strings.Contains(err.Error(), "gears/gears.go:3:27: undefined: no") || !strings.Contains(serr.Source, `import "gears"`) {
			t.Errorf("%s with a broken library gave %v", name, err)
		}
	}
}

// A package that never ends starting is stopped as a script is, and
// the console is whole after it.
func TestLibraryReloadCancelled(t *testing.T) {
	t.Parallel()
	c := newLibraryConsole(t)
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 1 }\n")
	c.want(`import "gears"`, "")
	c.write("gears/gears.go", "package gears\n\nimport \"time\"\n\nvar n = wait()\n\nfunc wait() int {\n\tfor {\n\t\ttime.Sleep(time.Millisecond)\n\t}\n}\n\nfunc Teeth() int { return n }\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(50*time.Millisecond, cancel)
	_, _, err := c.e.Feed(ctx, "gears.Teeth()")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the stopped import gave %v", err)
	}
	c.write("gears/gears.go", "package gears\n\nfunc Teeth() int { return 3 }\n")
	c.want(`import "gears"`, "")
	c.want("gears.Teeth()", "3")
}

// The files given to the interpreter are a file system as Go has it.
func TestLibraryFS(t *testing.T) {
	t.Parallel()
	l := newLibrary(&Engine{}).fs
	l.serve("shop~size@2", map[string]string{"a.go": "package size\n", "b.go": "package size\n\nvar N = 1\n"})
	l.serve("gears", map[string]string{"gears.go": "package gears\n"})
	for dir, want := range map[string][]string{"src/shop~size@2": {"a.go", "b.go"}, "src/gears": {"gears.go"}} {
		if err := fstest.TestFS(subFS{l, dir}, want...); err != nil {
			t.Errorf("%s: %v", dir, err)
		}
	}
	if _, err := l.Open("src/nothere"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("with no library, Open gave %v", err)
	}
}

// subFS is the folder dir of l as a file system of its own.
type subFS struct {
	l   *libraryFS
	dir string
}

func (s subFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return s.l.Open(path.Join(s.dir, name))
}
