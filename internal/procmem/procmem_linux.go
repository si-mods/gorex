//go:build linux

package procmem

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// RSS returns the resident memory of process pid, in bytes: VmRSS in
// /proc/<pid>/status. A zombie or a kernel thread has none, and reads 0.
func RSS(pid int) (uint64, error) {
	if pid <= 0 {
		return 0, errBadPID
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		rest, ok := strings.CutPrefix(line, "VmRSS:")
		if !ok {
			continue
		}
		// "VmRSS:	    1234 kB"
		f := strings.Fields(rest)
		if len(f) == 0 {
			break
		}
		kb, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			return 0, err
		}
		return kb << 10, nil
	}
	return 0, nil
}

// lister lists the children of a process through procfs.
func lister() (func(pid int) ([]int, error), error) {
	return children, nil
}

// children returns the children of pid. A child belongs to the thread
// that forked it, so every task of the process can list some.
func children(pid int) ([]int, error) {
	paths, _ := filepath.Glob("/proc/" + strconv.Itoa(pid) + "/task/*/children")
	if len(paths) == 0 {
		return nil, errGone
	}
	var out []int
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, f := range strings.Fields(string(b)) {
			if c, err := strconv.Atoi(f); err == nil {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// processGroup returns the process group of pid: the fifth field of
// /proc/<pid>/stat, the third after the name, which may hold spaces and
// ends with the last ')'.
func processGroup(pid int) (int, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, err
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(f) < 3 {
		return 0, errGone
	}
	return strconv.Atoi(f[2])
}
