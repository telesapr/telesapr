# Bug: a script stops with "1:1: nil pointer" on a slice literal of method results

Found 2026-11-14 while modelling over MCP (version 0.6.5, yaegi v0.16.1). Gone since 2026-12-23
with yaegi v2, which compiles these literals as Go does (`pkg/script/literal_keys_test.go`). What
worked round it, a rewrite of the script's source, is taken out.

## What happened

A script stopped before it ran a single statement, with:

    script:1:1: nil pointer

(`a.go:1:1: nil pointer` from `telesapr-cli run`). Nothing was printed and nothing drawn: the
interpreter panicked while compiling. The position was always 1:1, so the message named neither
the line nor the construct.

The trigger is a composite literal whose element calls a method on an element of a slice that
compiled code returned:

```go
tl := doc.Sketch.Polyline(true, a, b, c)   // []api.Entity from compiled code
ents := []api.Entity{tl[0].Start()}        // panicked at compile time
```

The same thing without TeleSAPR crashes plain yaegi v0.16.1, so the fault is upstream:

```go
package main

import (
	"fmt"
	"os"
)

func main() {
	ds, _ := os.ReadDir(".")
	xs := []string{ds[0].Name()}
	fmt.Println(xs)
}
```

| Variant (plain yaegi) | Result |
|---|---|
| `[]string{ds[0].Name()}`, `ds` from `os.ReadDir` | crash |
| `[]bool{ds[0].IsDir()}`, `[]any{ds[0].Name()}` | crash |
| `[]string{(ds[0]).Name()}`, `[]string{ds[0:1][0].Name()}` | crash |
| `[]string{fs[0].Name}`, a field, `fs` from `reflect.VisibleFields` | crash |
| `[][]string{{ds[0].Name()}}`, `map[string][]string{"a": {ds[0].Name()}}` | crash |
| `struct{A string}{ds[0].Name()}` | crash |
| `var xs = []string{ds[0].Name()}`, `fmt.Println([]string{ds[0].Name()})` | crash |
| `[]string{0: ds[0].Name()}`, the element keyed | works |
| `struct{A string}{A: ds[0].Name()}`, `map[string]string{"a": ds[0].Name()}` | works |
| `x := ds[0].Name()`, `fmt.Println(ds[0].Name())`, not in a literal | works |
| `[]string{d.Name()}` with `d := ds[0]` | works |
| `[]string{strings.ToUpper(ds[0].Name())}`, `[]int{len(ds[0].Name())}` | works |
| `[]os.DirEntry{ds[0]}`, the index expression is the element | works |
| `dm["x"].Name()`, `da[0].Name()` with `dm`, `da` a map and an array built in the script | works |

## Where yaegi panics, and why

`interp/cfg.go`, the pre-order visit of a `compositeLitExpr` (about line 400): for each element
that is not a key-value, a unary or binary expression, a composite literal, an index or a type
assertion, it calls `nodeType` to give the element its type before the element is compiled. For
`ds[0].Name()` that is `nodeType2` on the call, then on the selector `ds[0].Name`, then on the
index expression `ds[0]`.

`interp/type.go`, `nodeType2`, `case indexExpr` (about line 816): the type of `ds` is a `valueT`
(a type of compiled Go, held as a `reflect.Type`), and the switch on `lt.cat` handles `arrayT`,
`mapT`, `sliceT`, `variadicT` and `genericT` only. So `t` stays nil, with no error. The caller,
`case selectorExpr` (line 978), reads `lt.incomplete` on that nil and panics. Outside a literal
the element is typed after its children are compiled, from their types, and an element with a key
goes through the `keyValueExpr` path, which never calls `nodeType` on it; neither reaches the
missing case.

The fix upstream is a `valueT` case in `nodeType2`'s `indexExpr`:

```go
case valueT:
	switch rt := lt.rtype; rt.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice:
		t = valueTOf(rt.Elem(), withScope(sc))
	case reflect.String:
		t = sc.getType("byte")
	case reflect.Ptr:
		if rt.Elem().Kind() == reflect.Array {
			t = valueTOf(rt.Elem().Elem(), withScope(sc))
		}
	}
```

Tried on a copy of v0.16.1: the program above and the crashing rows of the table compile and
run, and `go test -short ./interp` fails the same 25 tests as without it (all of the environment:
GOPATH-relative `_test` imports, `Test_previousRoot`, `switch13.go` wording, `issue-1010.go`).
