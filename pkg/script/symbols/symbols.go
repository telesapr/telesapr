// Package symbols holds what the interpreter can import: the packages
// of this program a script may use, and part of the standard library.
// Of the first the tables and host.bin.gz, their types as the compiler
// exports them, are generated; the second are the interpreter's. Run "go generate" here, or "make generate",
// after changing what one of those packages exports.
package symbols

import (
	_ "embed"
	"maps"
	"path"
	"sync"

	"github.com/traefik/yaegi/v2/stdsyms"
	"github.com/traefik/yaegi/v2/stdtypes"
	"github.com/traefik/yaegi/v2/vm"

	"github.com/telesapr/telesapr/pkg/geom"
)

//go:generate go tool hostexport -o host.bin.gz -syms . -pkg symbols github.com/telesapr/telesapr/pkg/script/api github.com/telesapr/telesapr/pkg/script/console github.com/telesapr/telesapr/pkg/check github.com/telesapr/telesapr/pkg/geom github.com/telesapr/telesapr/pkg/core github.com/telesapr/telesapr/pkg/sketch github.com/telesapr/telesapr/pkg/srf github.com/telesapr/telesapr/pkg/persist/tlspr github.com/telesapr/telesapr/pkg/persist/convert

//
// What help() says about all of those, from their sources.
//go:generate go run ./gendoc -full github.com/telesapr/telesapr/pkg/script/api -fields github.com/telesapr/telesapr/pkg/script/api,github.com/telesapr/telesapr/pkg/check github.com/telesapr/telesapr/pkg/script/api github.com/telesapr/telesapr/pkg/check github.com/telesapr/telesapr/pkg/geom github.com/telesapr/telesapr/pkg/core github.com/telesapr/telesapr/pkg/sketch github.com/telesapr/telesapr/pkg/srf github.com/telesapr/telesapr/pkg/persist/tlspr github.com/telesapr/telesapr/pkg/persist/convert bufio bytes cmp context encoding/csv encoding/json errors flag fmt io io/fs math math/bits math/cmplx math/rand os path path/filepath regexp sort strconv strings sync text/tabwriter time unicode unicode/utf8

// Symbols maps an import path, with the package's name after it, to
// the package's exported symbols: a function, a variable, a constant, or
// a nil pointer to a type.
var Symbols = maps.Clone(stdsyms.Symbols)

//go:embed host.bin.gz
var hostTypes []byte

// Register gives the interpreter this program's packages, once.
var Register = sync.OnceValue(func() error {
	paths, err := stdtypes.RegisterHostData(hostTypes)
	if err != nil {
		return err
	}
	for _, p := range paths {
		vm.RegisterNativePackage(vm.NativePackage(p, Symbols[p+"/"+path.Base(p)]))
	}
	vm.FastValue[geom.Vector]()
	vm.FastValue[geom.Point2d]()
	vm.FastValue[geom.Quaternion]()
	return nil
})
