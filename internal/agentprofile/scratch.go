package agentprofile

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chenchaoyi/gtmux/internal/state"
)

// ProfileScratch only considers the names produced by Observe's CreateTemp.
// An old profile, an abandoned lock or an unreadable session is not scratch.
func ProfileScratch(now time.Time, apply bool) (int, int64, error) {
	dir := state.StorePath("participant-profiles")
	dir = filepath.Join(dir, "v2")
	for part := dir; ; part = filepath.Dir(part) {
		if err := state.CheckPrivateDirectory(part); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return 0, 0, nil
			}
			return 0, 0, err
		}
		if part == state.Dir() {
			break
		}
		if filepath.Dir(part) == part {
			return 0, 0, errors.New("invalid profile directory")
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, 0, err
	}
	defer root.Close()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0, err
	}
	var count int
	var size int64
	for _, e := range entries {
		suffix, ok := strings.CutPrefix(e.Name(), ".profile-")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		if _, err := strconv.ParseUint(suffix, 10, 32); err != nil {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return count, size, err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || int(st.Uid) != os.Geteuid() || st.Nlink != 1 || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0600 || fi.Size() > 64<<10 || now.Sub(fi.ModTime()) < 7*24*time.Hour {
			continue
		}
		eligible, err := checkScratch(root, filepath.Join(dir, e.Name()), fi, apply)
		if err != nil {
			return count, size, err
		}
		if !eligible {
			continue
		}
		count++
		size += fi.Size()
	}
	return count, size, nil
}

func checkScratch(root *os.Root, path string, expected os.FileInfo, apply bool) (bool, error) {
	f, err := state.OpenPrivateRead(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return false, nil
		}
		return false, err
	}
	actual, err := f.Stat()
	if err != nil {
		return false, err
	}
	current, err := root.Lstat(filepath.Base(path))
	if err != nil || !os.SameFile(current, actual) || !os.SameFile(expected, actual) || !expected.ModTime().Equal(actual.ModTime()) || expected.Size() != actual.Size() || actual.Sys().(*syscall.Stat_t).Nlink != 1 {
		return false, nil
	}
	if !apply {
		return true, nil
	}
	if err = root.Remove(filepath.Base(path)); err != nil {
		return false, err
	}
	return true, nil
}
