//go:build !darwin && !linux && !windows

package rex

import (
	"context"
	"errors"
)

// CloseSSHHost is a no-op on platforms without desktop ssh:// support.
func CloseSSHHost(string) {}

// CloseAllSSHHosts is a no-op on platforms without desktop ssh:// support.
func CloseAllSSHHosts() {}

func connectSSH(context.Context, string) (*Client, error) {
	return nil, errors.New("rex: ssh:// desktop hosts are supported on macOS, Linux, and Windows (see docs/NET-005-desktop-ssh-and-agent.md)")
}
