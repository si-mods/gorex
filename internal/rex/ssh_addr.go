package rex

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Sentinel errors for desktop SSH connections so UI callers can localize them.
var (
	ErrSSHHostKeyChanged  = errors.New("ssh host key changed")
	ErrSSHHostKeyUnknown  = errors.New("ssh host key not in known_hosts")
	ErrSSHAuthUnsupported = errors.New("ssh password or passphrase authentication is unsupported")
	ErrSSHNoSocket        = errors.New("no gorex socket found on ssh host")
)

// SSHAddress is a parsed ssh://[user@]host[:port][/socket] host address
// (docs/NET-005-desktop-ssh-and-agent.md, matching docs/IOS-023-ssh-hosts.md
// with user optional on desktop so ~/.ssh/config defaults apply).
type SSHAddress struct {
	User   string
	Host   string
	Port   int
	Socket string
}

// sshTarget is what a client dials for an ssh:// host: the forwarded
// Unix socket, or the forwarded loopback TCP listener of a host whose
// sshd opens no socket, with the token that listener demands first.
type sshTarget struct {
	network string
	address string
	token   string
}

// The file the server writes for clients that reach it over TCP: read
// with the Windows shell first, then a Unix one, since the host may run
// either.
const (
	sshTCPWinProbe  = `cmd /c if defined GOREX_DIR (type "%GOREX_DIR%\ssh-tcp.json") else (type "%USERPROFILE%\.gorex\ssh-tcp.json")`
	sshTCPUnixProbe = `cat "${GOREX_DIR:-$HOME/.gorex}/ssh-tcp.json" 2>/dev/null`
)

// IsSSHAddress reports whether s starts with the ssh:// scheme.
func IsSSHAddress(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) >= len("ssh://") && strings.EqualFold(s[:len("ssh://")], "ssh://")
}

// ParseSSHAddress parses an ssh://[user@]host[:port][/socket] address.
// Passwords, queries, fragments, spaces, control characters, and leading '-'
// in user or host are refused.
func ParseSSHAddress(raw string) (SSHAddress, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return SSHAddress{}, errors.New("ssh address must not contain control characters")
		}
	}
	s := strings.Trim(raw, " ")
	if !IsSSHAddress(s) {
		return SSHAddress{}, errors.New("ssh address must start with ssh://")
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			return SSHAddress{}, errors.New("ssh address must not contain spaces or control characters")
		}
	}
	if strings.ContainsAny(s, "?#") {
		return SSHAddress{}, errors.New("ssh address must not contain a query or fragment")
	}

	rest := s[len("ssh://"):]
	authority, pathPart := rest, ""
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		authority = rest[:idx]
		pathPart = rest[idx:]
	}
	if authority == "" {
		return SSHAddress{}, errors.New("ssh address needs a host")
	}

	var addr SSHAddress
	hostPort := authority
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		userPart := authority[:at]
		hostPort = authority[at+1:]
		if userPart == "" {
			return SSHAddress{}, errors.New("ssh address has an empty user before @")
		}
		if strings.ContainsRune(userPart, ':') {
			return SSHAddress{}, errors.New("ssh address must not contain a password")
		}
		u, err := url.PathUnescape(userPart)
		if err != nil {
			return SSHAddress{}, fmt.Errorf("invalid ssh user encoding: %w", err)
		}
		if strings.ContainsRune(u, ':') {
			return SSHAddress{}, errors.New("ssh address must not contain a password")
		}
		if u == "" || strings.HasPrefix(u, "-") {
			return SSHAddress{}, errors.New("invalid ssh user")
		}
		for _, r := range u {
			if r <= 0x20 || r == 0x7f {
				return SSHAddress{}, errors.New("ssh user must not contain spaces or control characters")
			}
		}
		addr.User = u
	}

	if hostPort == "" {
		return SSHAddress{}, errors.New("ssh address needs a host")
	}
	host, port, err := parseSSHHostPort(hostPort)
	if err != nil {
		return SSHAddress{}, err
	}
	if strings.HasPrefix(host, "-") {
		return SSHAddress{}, errors.New("ssh host must not start with -")
	}
	addr.Host = host
	addr.Port = port

	if pathPart != "" && pathPart != "/" {
		sock, err := url.PathUnescape(pathPart)
		if err != nil {
			return SSHAddress{}, fmt.Errorf("invalid ssh socket path encoding: %w", err)
		}
		if !strings.HasPrefix(sock, "/") {
			return SSHAddress{}, errors.New("ssh socket must be an absolute path")
		}
		for _, r := range sock {
			if r < 0x20 || r == 0x7f {
				return SSHAddress{}, errors.New("ssh socket path must not contain control characters")
			}
		}
		addr.Socket = sock
	}

	return addr, nil
}

func parseSSHHostPort(hostPort string) (string, int, error) {
	// Bracketed IPv6 literal: [::1] or [::1]:2222
	if strings.HasPrefix(hostPort, "[") {
		if strings.HasSuffix(hostPort, "]") {
			host := hostPort[1 : len(hostPort)-1]
			if host == "" {
				return "", 0, errors.New("ssh address needs a host")
			}
			return host, 0, nil
		}
		h, p, err := net.SplitHostPort(hostPort)
		if err != nil {
			return "", 0, errors.New("invalid ssh host or port")
		}
		port, err := parseSSHPort(p)
		if err != nil {
			return "", 0, err
		}
		return h, port, nil
	}
	if strings.Count(hostPort, ":") == 1 {
		h, p, err := net.SplitHostPort(hostPort)
		if err != nil || h == "" {
			return "", 0, errors.New("invalid ssh host or port")
		}
		port, err := parseSSHPort(p)
		if err != nil {
			return "", 0, err
		}
		return h, port, nil
	}
	if strings.ContainsRune(hostPort, ':') {
		return "", 0, errors.New("wrap IPv6 ssh hosts in [brackets]")
	}
	return hostPort, 0, nil
}

func parseSSHPort(p string) (int, error) {
	if p == "" {
		return 0, errors.New("ssh port is empty")
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("ssh port must be between 1 and 65535")
	}
	return n, nil
}

// Target returns user@host when User is set, otherwise host.
func (a SSHAddress) Target() string {
	if a.User != "" {
		return a.User + "@" + a.Host
	}
	return a.Host
}

// Canonical returns the normalized ssh:// URL string for pool keying.
func (a SSHAddress) Canonical() string {
	var b strings.Builder
	b.WriteString("ssh://")
	if a.User != "" {
		b.WriteString(url.PathEscape(a.User))
		b.WriteByte('@')
	}
	if strings.ContainsRune(a.Host, ':') {
		b.WriteByte('[')
		b.WriteString(a.Host)
		b.WriteByte(']')
	} else {
		b.WriteString(a.Host)
	}
	if a.Port > 0 {
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(a.Port))
	}
	if a.Socket != "" {
		// Encode each path segment so slashes remain separators.
		parts := strings.Split(a.Socket, "/")
		for i, seg := range parts {
			if i > 0 {
				b.WriteByte('/')
			}
			b.WriteString(url.PathEscape(seg))
		}
	}
	return b.String()
}

// ValidateSSHHost validates a bare hostname or IP literal (without user, port,
// or path) for the structured SSH host form. IPv6 literals may be bracketed or
// unbracketed and are returned unbracketed.
func ValidateSSHHost(raw string) (string, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("ssh host must not contain control characters")
		}
	}
	h := strings.TrimSpace(raw)
	if h == "" {
		return "", errors.New("ssh host is required")
	}
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
		if h == "" {
			return "", errors.New("ssh host is required")
		}
	}
	if strings.HasPrefix(h, "-") {
		return "", errors.New("ssh host must not start with -")
	}
	for _, r := range h {
		if r <= 0x20 || r == 0x7f {
			return "", errors.New("ssh host must not contain spaces or control characters")
		}
	}
	if strings.ContainsAny(h, "/@?#[]") {
		return "", errors.New("ssh host must not contain user, path, query, or fragment")
	}
	if strings.ContainsRune(h, ':') && net.ParseIP(h) == nil {
		return "", errors.New("ssh host must not contain a port")
	}
	return h, nil
}

// ValidateSSHPort validates an optional SSH port string (1–65535, or empty for
// default port 22).
func ValidateSSHPort(raw string) (int, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return 0, errors.New("ssh port must not contain control characters")
		}
	}
	p := strings.TrimSpace(raw)
	if p == "" {
		return 0, nil
	}
	return parseSSHPort(p)
}

// ValidateSSHUser validates an optional SSH username for the structured SSH
// host form. An empty username is allowed on desktop so ~/.ssh/config applies.
func ValidateSSHUser(raw string) (string, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("ssh user must not contain control characters")
		}
	}
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", nil
	}
	if strings.HasPrefix(u, "-") {
		return "", errors.New("ssh user must not start with -")
	}
	if strings.ContainsAny(u, ":/?#") {
		return "", errors.New("ssh user contains an invalid character")
	}
	for _, r := range u {
		if r <= 0x20 || r == 0x7f {
			return "", errors.New("ssh user must not contain spaces or control characters")
		}
	}
	return u, nil
}

// ValidateSSHSocket validates an optional remote GoRex Unix socket path for the
// structured SSH host form. An empty socket discovers the remote socket.
func ValidateSSHSocket(raw string) (string, error) {
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("ssh socket must not contain control characters")
		}
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if !strings.HasPrefix(s, "/") || s == "/" {
		return "", errors.New("ssh socket must be an absolute path")
	}
	if strings.ContainsAny(s, "?#") {
		return "", errors.New("ssh socket must not contain a query or fragment")
	}
	return s, nil
}

// BuildSSHAddress composes and validates an SSHAddress from structured form
// fields, matching ParseSSHAddress grammar.
func BuildSSHAddress(user, host, port, socket string) (SSHAddress, error) {
	u, err := ValidateSSHUser(user)
	if err != nil {
		return SSHAddress{}, err
	}
	h, err := ValidateSSHHost(host)
	if err != nil {
		return SSHAddress{}, err
	}
	p, err := ValidateSSHPort(port)
	if err != nil {
		return SSHAddress{}, err
	}
	s, err := ValidateSSHSocket(socket)
	if err != nil {
		return SSHAddress{}, err
	}
	addr := SSHAddress{User: u, Host: h, Port: p, Socket: s}
	// Guarantee full agreement with ParseSSHAddress.
	if _, err := ParseSSHAddress(addr.Canonical()); err != nil {
		return SSHAddress{}, err
	}
	return addr, nil
}
