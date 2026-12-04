//go:build darwin

package rex

import (
	"bytes"
	"encoding/binary"

	"gorex/internal/procmem"
)

const (
	proxFDTypeVnode        = 1
	procPidFDVnodePathInfo = 2
	vnodeFDInfoPathSize    = 1200
	vnodeFDInfoPathOffset  = 176
)

// openFilePaths returns the paths of regular files/vnodes held open by pid.
func openFilePaths(pid int) []string {
	if pid <= 0 || !procmem.Libproc() {
		return nil
	}
	fdBytes := make([]byte, 4096)
	n := procmem.PidInfo(pid, procPidListFDs, 0, fdBytes)
	if n < 0 {
		return nil
	}
	if int(n) > len(fdBytes) {
		fdBytes = make([]byte, n)
		n = procmem.PidInfo(pid, procPidListFDs, 0, fdBytes)
		if n < 0 {
			return nil
		}
	}
	var out []string
	var buf [vnodeFDInfoPathSize]byte
	for off := 0; off+8 <= int(n); off += 8 {
		fd := int32(binary.LittleEndian.Uint32(fdBytes[off : off+4]))
		typ := binary.LittleEndian.Uint32(fdBytes[off+4 : off+8])
		if typ != proxFDTypeVnode {
			continue
		}
		if procmem.PidFdInfo(pid, fd, procPidFDVnodePathInfo, buf[:]) < vnodeFDInfoPathOffset+1 {
			continue
		}
		path := buf[vnodeFDInfoPathOffset:]
		if i := bytes.IndexByte(path, 0); i >= 0 {
			path = path[:i]
		}
		if len(path) > 0 {
			out = append(out, string(path))
		}
	}
	return out
}
