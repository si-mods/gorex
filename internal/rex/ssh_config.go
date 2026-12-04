package rex

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// sshBinary is the OpenSSH client binary name; tests replace it.
var sshBinary = "ssh"

// remoteSocketProbe finds the first existing GoRex or Rex Unix socket on the
// remote host, following MOD-013's home-directory order (~/.gorex first, then
// legacy GoRex directories, then upstream Rex).
const remoteSocketProbe = `for p in "$GOREX_SERVER" "${GOREX_DIR:+$GOREX_DIR/server.sock}" "$HOME/.gorex/server.sock" "$HOME/Library/Application Support/GoRex/server.sock" "${XDG_CONFIG_HOME:+$XDG_CONFIG_HOME/GoRex/server.sock}" "$HOME/.config/GoRex/server.sock" "${XDG_DATA_HOME:+$XDG_DATA_HOME/gorex/server.sock}" "$HOME/.local/share/gorex/server.sock" "${XDG_RUNTIME_DIR:+$XDG_RUNTIME_DIR/rex/server.sock}" "$HOME/.local/share/rex/server.sock" "/run/rex/server.sock" "/var/run/rex/server.sock" "$HOME/Library/Application Support/rex/server.sock"; do [ -n "$p" ] && [ -S "$p" ] && printf '%s\n' "$p" && exit 0; done; exit 1`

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

// SSHConfigHost is a concrete Host alias discovered in ~/.ssh/config.
type SSHConfigHost struct {
	Alias    string
	Hostname string
	User     string
	Port     int
}

// Detail formats the resolved target hint shown under the alias in the UI
// (for example "alice@192.0.2.10" or "alice@192.0.2.10:2222").
func (h SSHConfigHost) Detail() string {
	host := h.Hostname
	if host == "" {
		host = h.Alias
	}
	var b strings.Builder
	if h.User != "" {
		b.WriteString(h.User)
		b.WriteByte('@')
	}
	b.WriteString(host)
	if h.Port > 0 && h.Port != 22 {
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(h.Port))
	}
	out := b.String()
	if out == h.Alias {
		return ""
	}
	return out
}

// SSHURL returns the canonical ssh:// address using the Host alias so
// ~/.ssh/config directives (IdentityFile, ProxyJump, etc.) remain active.
func (h SSHConfigHost) SSHURL() string {
	port := h.Port
	if port == 22 {
		port = 0
	}
	return SSHAddress{User: h.User, Host: h.Alias, Port: port}.Canonical()
}

// ScanSSHConfigHosts scans the current user's ~/.ssh/config (and any Included
// files) for concrete Host aliases.
func ScanSSHConfigHosts() []SSHConfigHost {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	sshDir := filepath.Join(home, ".ssh")
	return ParseSSHConfigHosts(filepath.Join(sshDir, "config"), sshDir)
}

// ParseSSHConfigHosts parses an OpenSSH config file (following Include
// directives relative to baseDir) and returns concrete Host aliases in file
// order, skipping wildcard/negated patterns.
func ParseSSHConfigHosts(configPath, baseDir string) []SSHConfigHost {
	var order []string
	byAlias := map[string]*SSHConfigHost{}
	visited := map[string]bool{}
	parseSSHConfigFile(configPath, baseDir, 0, visited, &order, byAlias)
	out := make([]SSHConfigHost, 0, len(order))
	for _, alias := range order {
		out = append(out, *byAlias[alias])
	}
	return out
}

func parseSSHConfigFile(path, baseDir string, depth int, visited map[string]bool, order *[]string, byAlias map[string]*SSHConfigHost) {
	if depth > 8 {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if visited[abs] {
		return
	}
	visited[abs] = true

	data, err := os.ReadFile(abs)
	if err != nil {
		return
	}

	var current []*SSHConfigHost
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := splitSSHConfigDirective(line)
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "include":
			for _, pat := range strings.Fields(val) {
				pat = strings.Trim(pat, `"'`)
				if pat == "" {
					continue
				}
				if strings.HasPrefix(pat, "~/") || strings.HasPrefix(pat, `~\`) {
					if home, err := os.UserHomeDir(); err == nil && home != "" {
						pat = filepath.Join(home, pat[2:])
					}
				} else if !filepath.IsAbs(pat) && baseDir != "" {
					pat = filepath.Join(baseDir, pat)
				}
				matches, err := filepath.Glob(pat)
				if err != nil {
					continue
				}
				for _, m := range matches {
					parseSSHConfigFile(m, baseDir, depth+1, visited, order, byAlias)
				}
			}
		case "match":
			// Stop applying subsequent directives to the previous Host block.
			current = nil
		case "host":
			current = nil
			for _, tok := range strings.Fields(val) {
				tok = strings.Trim(tok, `"'`)
				if tok == "" || strings.ContainsAny(tok, "*?!") {
					continue
				}
				if _, err := ValidateSSHHost(tok); err != nil {
					continue
				}
				h, exists := byAlias[tok]
				if !exists {
					h = &SSHConfigHost{Alias: tok}
					byAlias[tok] = h
					*order = append(*order, tok)
				}
				current = append(current, h)
			}
		case "hostname":
			v := strings.Trim(val, `"'`)
			for _, h := range current {
				if h.Hostname == "" {
					h.Hostname = v
				}
			}
		case "user":
			v := strings.Trim(val, `"'`)
			for _, h := range current {
				if h.User == "" {
					h.User = v
				}
			}
		case "port":
			v := strings.Trim(val, `"'`)
			if p, err := parseSSHPort(v); err == nil {
				for _, h := range current {
					if h.Port == 0 {
						h.Port = p
					}
				}
			}
		}
	}
}

func splitSSHConfigDirective(line string) (key, val string, ok bool) {
	// OpenSSH accepts whitespace or '=' between keyword and arguments.
	i := strings.IndexAny(line, " \t=")
	if i <= 0 {
		return "", "", false
	}
	key = line[:i]
	rest := strings.TrimSpace(line[i:])
	rest = strings.TrimPrefix(rest, "=")
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", "", false
	}
	return key, rest, true
}
