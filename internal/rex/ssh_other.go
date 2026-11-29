//go:build !darwin && !linux

package rex

import (
	"context"
	"errors"
	"io"
)

// SSHAskpassHandler answers interactive SSH prompts.
type SSHAskpassHandler func(prompt string) (answer string, ok bool)

// SetSSHAskpassHandler is a no-op on platforms without desktop ssh:// support.
func SetSSHAskpassHandler(SSHAskpassHandler) {}

// CloseSSHHost is a no-op on platforms without desktop ssh:// support.
func CloseSSHHost(string) {}

// CloseAllSSHHosts is a no-op on platforms without desktop ssh:// support.
func CloseAllSSHHosts() {}

// RunSSHAskpassClient returns an error on platforms without desktop ssh:// support.
func RunSSHAskpassClient(string, io.Writer) error {
	return errors.New("ssh:// desktop hosts are supported on macOS and Linux (Windows Win32-OpenSSH cannot forward Unix sockets)")
}

func connectSSH(context.Context, string) (*Client, error) {
	return nil, errors.New("rex: ssh:// desktop hosts are supported on macOS and Linux (Windows Win32-OpenSSH cannot forward Unix sockets; see docs/NET-005-desktop-ssh-and-agent.md)")
}
