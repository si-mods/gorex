package rex

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// sshBinary is the OpenSSH client binary name; tests replace it.
var sshBinary = "ssh"

// remoteSocketProbe finds the first existing GoRex or Rex Unix socket on the
// remote host.
const remoteSocketProbe = `for p in "$GOREX_SERVER" "${GOREX_DIR:+$GOREX_DIR/server.sock}" "${XDG_DATA_HOME:+$XDG_DATA_HOME/gorex/server.sock}" "$HOME/.local/share/gorex/server.sock" "$HOME/Library/Application Support/GoRex/server.sock" "$HOME/.gorex/server.sock" "${XDG_RUNTIME_DIR:+$XDG_RUNTIME_DIR/rex/server.sock}" "$HOME/.local/share/rex/server.sock" "/run/rex/server.sock" "/var/run/rex/server.sock" "$HOME/Library/Application Support/rex/server.sock"; do [ -n "$p" ] && [ -S "$p" ] && printf '%s\n' "$p" && exit 0; done; exit 1`

// SSHConfig holds effective settings parsed from `ssh -G`.
type SSHConfig struct {
	Hostname              string
	User                  string
	Port                  int
	StrictHostKeyChecking string
	IdentityFiles         []string
	UserKnownHostsFiles   []string
}

// effectiveTarget returns the user@hostname resolved by `ssh -G`, falling back
// to addr.Target().
func (c SSHConfig) effectiveTarget(addr SSHAddress) string {
	host := c.Hostname
	if host == "" {
		host = addr.Host
	}
	user := c.User
	if user == "" {
		user = addr.User
	}
	if user != "" {
		return user + "@" + host
	}
	return host
}

// InspectSSHConfig runs `ssh -G` to read the effective OpenSSH configuration
// for addr.
func InspectSSHConfig(ctx context.Context, addr SSHAddress) (SSHConfig, error) {
	args := []string{"-G"}
	if addr.Port > 0 {
		args = append(args, "-p", strconv.Itoa(addr.Port))
	}
	if addr.User != "" {
		args = append(args, "-l", addr.User)
	}
	args = append(args, "--", addr.Host)

	cmd := exec.CommandContext(ctx, sshBinary, args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return SSHConfig{}, fmt.Errorf("ssh -G %s: %s", addr.Host, msg)
	}
	return parseSSHGOutput(out.String()), nil
}

func parseSSHGOutput(out string) SSHConfig {
	var cfg SSHConfig
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		k, v, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToLower(k) {
		case "hostname":
			if cfg.Hostname == "" {
				cfg.Hostname = v
			}
		case "user":
			if cfg.User == "" {
				cfg.User = v
			}
		case "port":
			if cfg.Port == 0 {
				if p, err := strconv.Atoi(v); err == nil {
					cfg.Port = p
				}
			}
		case "stricthostkeychecking":
			if cfg.StrictHostKeyChecking == "" {
				cfg.StrictHostKeyChecking = strings.ToLower(v)
			}
		case "identityfile":
			if v != "" {
				cfg.IdentityFiles = append(cfg.IdentityFiles, v)
			}
		case "userknownhostsfile":
			for _, f := range strings.Fields(v) {
				if f != "" {
					cfg.UserKnownHostsFiles = append(cfg.UserKnownHostsFiles, f)
				}
			}
		}
	}
	return cfg
}
