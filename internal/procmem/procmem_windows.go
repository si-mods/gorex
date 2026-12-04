//go:build windows

package procmem

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// processMemoryCounters is PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// RSS returns the resident memory of process pid, in bytes: the
// WorkingSetSize of GetProcessMemoryInfo.
func RSS(pid int) (uint64, error) {
	if pid <= 0 {
		return 0, errBadPID
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var c processMemoryCounters
	c.cb = uint32(unsafe.Sizeof(c))
	if r, _, err := getProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		return 0, err
	}
	return uint64(c.WorkingSetSize), nil
}

// lister lists the children of a process from one Toolhelp snapshot of
// the system's processes. A process keeps the id of its parent after the
// parent ended, and the system may give that id to a new process: a child
// that started before the process it names as its parent is not its, and
// is left out. A child whose start, or whose parent's, cannot be read is
// kept.
func lister() (func(pid int) ([]int, error), error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	kids := map[int][]int{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID != e.ParentProcessID {
			kids[int(e.ParentProcessID)] = append(kids[int(e.ParentProcessID)], int(e.ProcessID))
		}
	}
	return func(pid int) ([]int, error) {
		born, ok := started(pid)
		if !ok {
			return kids[pid], nil
		}
		var out []int
		for _, c := range kids[pid] {
			if at, ok := started(c); ok && at < born {
				continue
			}
			out = append(out, c)
		}
		return out, nil
	}, nil
}

// started returns when a process started, in 100-nanosecond intervals.
func started(pid int) (int64, bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0, false
	}
	return created.Nanoseconds() / 100, true
}

// processGroup fails: Windows has no process groups of this kind.
func processGroup(int) (int, error) {
	return 0, errors.ErrUnsupported
}
