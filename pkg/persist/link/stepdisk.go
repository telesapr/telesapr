package link

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/telesapr/telesapr/pkg/persist/step"
)

// A STEP file's tessellation is kept on disk between sessions (roadmap
// 17.4): a large part takes seconds to triangulate, and the same file
// at the same chord tolerance always gives the same mesh. The cache is
// TELESAPR_CACHE_DIR, or the user's cache folder's telesapr/step; a
// file is named by a hash of the STEP file's contents, the chord
// tolerance and the format's version, so that it holds wherever the
// file is, as in a packed model (pkg/persist/pack). What can't
// be read or written there is simply made again. Under go test, only
// TELESAPR_CACHE_DIR is used.

// stepDiskVersion changes when what is kept, or how it is made, does.
// 2: the format of stepdisk_format.go in place of encoding/gob.
// 3: the report says which solids' meshes are broken and how the
// validation properties compare.
// 4: a shell used against its orientation (a void) turned over whole,
// its faces' bounds as well as their normals.
// 5: the bounds of a thread's flank laid out on their own turns.
// 6: a part compared with what the file declares at edges as fine as its
// faces.
const stepDiskVersion = 6

var (
	// stepDiskHits and stepDiskWrites count, for the tests.
	stepDiskHits, stepDiskWrites atomic.Int64
)

// stepCacheDir is the folder of the kept tessellations, or "".
func stepCacheDir() string {
	if d := os.Getenv("TELESAPR_CACHE_DIR"); d != "" {
		return filepath.Join(d, "step")
	}
	// Tests keep nothing in the user's folder unless told where.
	if testing.Testing() {
		return ""
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "telesapr", "step")
}

// StepCacheName is the name the tessellation of a STEP file with
// these contents, at chord tolerance pct, is kept under.
func StepCacheName(contents []byte, pct float64) string {
	sum := sha256.Sum256(contents)
	h := sha256.Sum256([]byte(fmt.Sprintf("%d|%x|%g", stepDiskVersion, sum, pct)))
	return hex.EncodeToString(h[:16]) + ".mesh"
}

// StepCacheDir is the folder the tessellations are kept in, or "" for
// none.
func StepCacheDir() string { return stepCacheDir() }

// stepDiskFile is the file the tessellation for key is kept in.
func stepDiskFile(key stepKey) string {
	dir := stepCacheDir()
	if dir == "" {
		return ""
	}
	contents, err := os.ReadFile(key.path)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, StepCacheName(contents, key.pct))
}

// readStepDisk is the kept tessellation for key, if there is one.
func readStepDisk(key stepKey) (*step.Result, bool) {
	file := stepDiskFile(key)
	if file == "" {
		return nil, false
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	res, err := decodeStepDisk(f)
	if err != nil {
		return nil, false
	}
	stepDiskHits.Add(1)
	return res, true
}

// writeStepDisk keeps res for key, best effort: written aside, then
// renamed, so that a reader never sees half of one.
func writeStepDisk(key stepKey, res *step.Result) {
	file := stepDiskFile(key)
	if file == "" || os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "step-*.tmp")
	if err != nil {
		return
	}
	err = encodeStepDisk(tmp, res)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), file) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	stepDiskWrites.Add(1)
}
