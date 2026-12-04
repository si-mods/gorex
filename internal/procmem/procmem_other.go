//go:build !linux && !darwin && !windows

package procmem

import "errors"

var errUnsupported = errors.New("procmem: not supported on this system")

// RSS is not supported on this system.
func RSS(int) (uint64, error) { return 0, errUnsupported }

func lister() (func(pid int) ([]int, error), error) { return nil, errUnsupported }

func processGroup(int) (int, error) { return 0, errUnsupported }
