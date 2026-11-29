//go:build !darwin && !linux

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
	return nil, errors.New("rex: ssh:// desktop hosts are supported on macOS and Linux (Windows Win32-OpenSSH cannot forward Unix sockets; see docs/NET-005-desktop-ssh-and-agent.md)")
}
