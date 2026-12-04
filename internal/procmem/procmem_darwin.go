//go:build darwin

package procmem

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// libproc's functions, loaded on first use.
var (
	libOnce           sync.Once
	procPidinfo       func(pid, flavor int32, arg uint64, buf unsafe.Pointer, size int32) int32
	procPidfdinfo     func(pid, fd, flavor int32, buf unsafe.Pointer, size int32) int32
	procListchildpids func(ppid int32, buf unsafe.Pointer, size int32) int32
)

const (
	// procPidTaskInfo is PROC_PIDTASKINFO, whose struct proc_taskinfo
	// has pti_resident_size, a uint64, at offset 8.
	procPidTaskInfo  = 4
	procTaskInfoSize = 96
)

var errNoLibproc = errors.New("procmem: libproc is not available")

func loadLibproc() {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return
	}
	purego.RegisterLibFunc(&procPidinfo, lib, "proc_pidinfo")
	purego.RegisterLibFunc(&procPidfdinfo, lib, "proc_pidfdinfo")
	purego.RegisterLibFunc(&procListchildpids, lib, "proc_listchildpids")
}

// Libproc reports whether libproc loaded: PidInfo and PidFdInfo answer -1
// without it. This package is the one loader of libproc in GoRex.
func Libproc() bool {
	libOnce.Do(loadLibproc)
	return procPidinfo != nil && procPidfdinfo != nil
}

// PidInfo is libproc's proc_pidinfo of the flavor, filling buf: the bytes
// it filled, 0 or less when it failed, -1 without libproc or a buffer.
func PidInfo(pid int, flavor int32, arg uint64, buf []byte) int32 {
	libOnce.Do(loadLibproc)
	if procPidinfo == nil || len(buf) == 0 {
		return -1
	}
	return procPidinfo(int32(pid), flavor, arg, unsafe.Pointer(&buf[0]), int32(len(buf)))
}

// PidFdInfo is libproc's proc_pidfdinfo of the descriptor fd of pid, as
// PidInfo is proc_pidinfo.
func PidFdInfo(pid int, fd, flavor int32, buf []byte) int32 {
	libOnce.Do(loadLibproc)
	if procPidfdinfo == nil || len(buf) == 0 {
		return -1
	}
	return procPidfdinfo(int32(pid), fd, flavor, unsafe.Pointer(&buf[0]), int32(len(buf)))
}

// RSS returns the resident memory of process pid, in bytes:
// pti_resident_size of proc_pidinfo's PROC_PIDTASKINFO.
func RSS(pid int) (uint64, error) {
	if pid <= 0 {
		return 0, errBadPID
	}
	libOnce.Do(loadLibproc)
	if procPidinfo == nil {
		return 0, errNoLibproc
	}
	var buf [procTaskInfoSize]byte
	if n := PidInfo(pid, procPidTaskInfo, 0, buf[:]); n < procTaskInfoSize {
		return 0, fmt.Errorf("procmem: no task info of process %d", pid)
	}
	return binary.LittleEndian.Uint64(buf[8:16]), nil
}

// lister lists the children of a process with libproc.
func lister() (func(pid int) ([]int, error), error) {
	libOnce.Do(loadLibproc)
	if procListchildpids == nil {
		return nil, errNoLibproc
	}
	return children, nil
}

// children returns the children of pid. proc_listchildpids returns no
// more than the buffer holds: a full buffer is read again, twice as large.
func children(pid int) ([]int, error) {
	buf := make([]int32, 64)
	for {
		n := procListchildpids(int32(pid), unsafe.Pointer(&buf[0]), int32(len(buf)*4))
		if n < 0 {
			return nil, fmt.Errorf("procmem: no children of process %d", pid)
		}
		if int(n) >= len(buf) && len(buf) < maxChildren {
			buf = make([]int32, len(buf)*2)
			continue
		}
		out := make([]int, 0, n)
		for _, c := range buf[:min(int(n), len(buf))] {
			out = append(out, int(c))
		}
		return out, nil
	}
}

// maxChildren is the most children of one process children reads.
const maxChildren = 1 << 16

// processGroup returns the process group of pid, kinfo_proc's e_pgid.
func processGroup(pid int) (int, error) {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	if int(k.Proc.P_pid) != pid {
		return 0, errGone
	}
	return int(k.Eproc.Pgid), nil
}
