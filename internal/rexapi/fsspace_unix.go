//go:build darwin || linux

package rexapi

import (
	"errors"
	"syscall"
)

// freeSpace returns the bytes free on the filesystem of path.
func freeSpace(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// isDiskFull tells the error of a write that ran out of room.
func isDiskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
