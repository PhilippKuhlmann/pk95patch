//go:build !windows

package selfupdate

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// rootUID and topDir are replaced by tests.
var (
	rootUID uint32
	topDir  = "/"
)

// onlyRoot: the helper runs as root, so nobody else may be able to change what it starts and swaps.
// The directories above count too: who can write there can put another one in the place.
func onlyRoot(paths ...string) error {
	for _, p := range paths {
		st, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if err := rootOwned(p, st); err != nil {
			return err
		}
		if err := rootAbove(filepath.Dir(p), 0); err != nil {
			return err
		}
	}
	return nil
}

func rootOwned(p string, st os.FileInfo) error {
	if s, ok := st.Sys().(*syscall.Stat_t); !ok || s.Uid != rootUID || st.Mode().Perm()&0o022 != 0 || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s muss root gehören und darf für andere nicht beschreibbar sein", p)
	}
	return nil
}

// rootAbove checks dir and everything above it. A link (/opt on another disk) is fine: only root can
// change it when its directory passes; then its target counts.
func rootAbove(dir string, links int) error {
	for {
		st, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			to, err := os.Readlink(dir)
			if err != nil {
				return err
			}
			if links++; links > 20 {
				return fmt.Errorf("%s: zu viele Links", dir)
			}
			if !filepath.IsAbs(to) {
				to = filepath.Join(filepath.Dir(dir), to)
			}
			if err := rootAbove(filepath.Clean(to), links); err != nil {
				return err
			}
		} else if err := rootOwned(dir, st); err != nil {
			return err
		}
		if dir == topDir || dir == filepath.Dir(dir) {
			return nil
		}
		dir = filepath.Dir(dir)
	}
}
