// Package atomicfile replaces a file whole or not at all, so that a
// write that fails, for a full disk or a crash, leaves the file that
// was there.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Write puts data into the file at path, in place of what it held. It
// is written to a new file beside it, synced and renamed over it, so
// that a failure at any step leaves the old contents. A symbolic link
// is followed: the file it leads to is replaced. The file keeps its
// permissions, and a new one gets perm less the umask; one that can't
// be written to is refused, as os.WriteFile would.
//
// Where no file can be made beside it (a folder that is not ours, with
// a file that is) or the path is no ordinary file, it is written in
// place, which is all that can be done there.
func Write(path string, data []byte, perm fs.FileMode) error {
	target := path
	if t, err := filepath.EvalSymlinks(path); err == nil {
		target = t
	} else if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		// It leads to no file yet, so there is nothing to lose.
		return os.WriteFile(path, data, perm)
	}
	fi, err := os.Stat(target)
	exists := err == nil
	if exists {
		if !fi.Mode().IsRegular() {
			return os.WriteFile(target, data, perm)
		}
		// A rename asks nothing of the file it replaces, so whether it
		// may be written to is asked here.
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_ = f.Close()
		perm = fi.Mode().Perm()
	}
	f, err := createBeside(target, perm)
	if errors.Is(err, fs.ErrPermission) && exists {
		return os.WriteFile(target, data, perm)
	}
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err := fill(f, data, perm, exists); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// createBeside makes a new file in target's folder, named after it.
func createBeside(target string, perm fs.FileMode) (*os.File, error) {
	dir, base := filepath.Split(target)
	for i := 0; ; i++ {
		// Hidden where a leading dot hides, and short enough for a file
		// whose own name is as long as the system takes.
		if len(base) > 100 {
			base = base[:100]
		}
		name := filepath.Join(dir, fmt.Sprintf(".%s.%d-%d.tmp", base, os.Getpid(), i))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) && i < 1000 {
			continue
		}
		return f, err
	}
}

// fill writes data to f, onto the disk, and closes it. With keep, f is
// given perm whatever the umask took from it.
func fill(f *os.File, data []byte, perm fs.FileMode, keep bool) error {
	_, err := f.Write(data)
	if err == nil && keep {
		if fi, serr := f.Stat(); serr == nil && fi.Mode().Perm() != perm {
			err = f.Chmod(perm)
		}
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
