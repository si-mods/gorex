//go:build linux

package rex

import (
	"os"
	"path/filepath"
	"strconv"
)

// openFilePaths returns the paths of files held open by pid.
func openFilePaths(pid int) []string {
	if pid <= 0 {
		return nil
	}
	dir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if p, err := os.Readlink(filepath.Join(dir, e.Name())); err == nil && p != "" {
			out = append(out, p)
		}
	}
	return out
}
