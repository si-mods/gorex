//go:build darwin || linux

package rex

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// sshBinary is the OpenSSH client binary name; tests replace it.
var sshBinary = "ssh"

// SSHConfig holds effective settings parsed from `ssh -G`.
type SSHConfig struct {
	Hostname              string
	User                  string
	Port                  int
	StrictHostKeyChecking string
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
		}
	}
	return cfg
}

// sshTunnel represents one pooled ControlMaster + streamlocal forward for an
// ssh:// host.
type sshTunnel struct {
	mu         sync.Mutex
	addr       SSHAddress
	ctlPath    string
	localSock  string
	remoteSock string
	cmd        *exec.Cmd
	done       chan struct{}
	exitErr    error
	stderr     *bytes.Buffer
}

type sshPool struct {
	mu      sync.Mutex
	tunnels map[string]*sshTunnel
	// tempDir is an atomic private 0700 temp dir created only when
	// GOREX_DIR/ssh would exceed Unix sun_path limits; removed on closeAll.
	tempDir string
}

func newSSHPool() *sshPool {
	return &sshPool{tunnels: map[string]*sshTunnel{}}
}

var defaultSSHPool = newSSHPool()

// CloseSSHHost closes the pooled SSH ControlMaster and removes the local
// forwarded socket for an ssh:// host address.
func CloseSSHHost(rawAddr string) {
	addr, err := ParseSSHAddress(rawAddr)
	if err != nil {
		return
	}
	defaultSSHPool.close(addr.Canonical())
}

// CloseAllSSHHosts closes every pooled SSH ControlMaster managed by this process.
func CloseAllSSHHosts() {
	defaultSSHPool.closeAll()
}

func (p *sshPool) socketDirLocked() (string, error) {
	dir := filepath.Join(Dir(), "ssh")
	// 12-hex + ".sock.000000" leaves margin for OpenSSH's temp suffix under
	// macOS's 104-byte and Linux's 108-byte sun_path limits.
	if len(filepath.Join(dir, "0123456789ab.sock.000000")) <= 96 {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("rex: creating ssh socket dir: %w", err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("rex: securing ssh socket dir: %w", err)
		}
		return dir, nil
	}
	if p.tempDir == "" {
		td, err := os.MkdirTemp("", "gorex-ssh-")
		if err != nil {
			return "", fmt.Errorf("rex: creating temp ssh socket dir: %w", err)
		}
		if err := os.Chmod(td, 0o700); err != nil {
			_ = os.RemoveAll(td)
			return "", fmt.Errorf("rex: securing temp ssh socket dir: %w", err)
		}
		p.tempDir = td
	}
	return p.tempDir, nil
}

func (p *sshPool) get(addr SSHAddress) (*sshTunnel, error) {
	key := addr.Canonical()
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.tunnels[key]
	if t == nil {
		dir, err := p.socketDirLocked()
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(key))
		tag := hex.EncodeToString(sum[:6])
		t = &sshTunnel{
			addr:       addr,
			ctlPath:    filepath.Join(dir, tag+".ctl"),
			localSock:  filepath.Join(dir, tag+".sock"),
			remoteSock: addr.Socket,
		}
		p.tunnels[key] = t
	}
	return t, nil
}

func (p *sshPool) close(key string) {
	p.mu.Lock()
	t := p.tunnels[key]
	delete(p.tunnels, key)
	p.mu.Unlock()
	if t != nil {
		t.close()
	}
}

func (p *sshPool) closeAll() {
	p.mu.Lock()
	all := make([]*sshTunnel, 0, len(p.tunnels))
	for k, t := range p.tunnels {
		all = append(all, t)
		delete(p.tunnels, k)
	}
	td := p.tempDir
	p.tempDir = ""
	p.mu.Unlock()
	for _, t := range all {
		t.close()
	}
	if td != "" {
		_ = os.RemoveAll(td)
	}
}

// connectSSH connects to a remote GoRex server over ssh:// using a pooled
// system ssh ControlMaster and local AF_UNIX socket forward.
func connectSSH(ctx context.Context, rawAddr string) (*Client, error) {
	addr, err := ParseSSHAddress(rawAddr)
	if err != nil {
		return nil, err
	}
	t, err := defaultSSHPool.get(addr)
	if err != nil {
		return nil, err
	}
	localSock, err := t.ensure(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", localSock)
	if err != nil {
		// Stale socket; reset tunnel once and retry.
		t.close()
		localSock, err = t.ensure(ctx)
		if err != nil {
			return nil, err
		}
		conn, err = (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", localSock)
		if err != nil {
			t.close()
			return nil, fmt.Errorf("rex: dialing forwarded ssh socket for %s: %w", addr.Host, err)
		}
	}
	c := newClient(conn, func() (net.Conn, error) {
		dctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		sock, err := t.ensure(dctx)
		if err != nil {
			return nil, err
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(dctx, "unix", sock)
	})
	c.keepalive = true
	c.remote = true
	return c, nil
}

// ensure starts the ControlMaster and local AF_UNIX forward if not already
// healthy, returning the local Unix socket path.
func (t *sshTunnel) ensure(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.isHealthy(ctx) {
		return t.localSock, nil
	}
	t.stopLocked()

	cfg, err := InspectSSHConfig(ctx, t.addr)
	if err != nil {
		return "", err
	}

	askpass, err := startNonInteractiveAskpass()
	if err != nil {
		return "", err
	}
	defer askpass.close()

	// Clean any stale sockets before starting the master.
	_ = os.Remove(t.ctlPath)
	_ = os.Remove(t.localSock)

	hasSocket := t.remoteSock != ""
	args := t.masterArgs(hasSocket)

	var stderr bytes.Buffer
	cmd := exec.Command(sshBinary, args...)
	cmd.Stderr = &stderr
	cmd.Stdout = io.Discard
	cmd.Stdin = nil
	cmd.Env = append(os.Environ(), askpass.env()...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("rex: starting ssh for %s: %w", cfg.effectiveTarget(t.addr), err)
	}
	done := make(chan struct{})
	t.cmd = cmd
	t.done = done
	t.stderr = &stderr
	go func() {
		t.exitErr = cmd.Wait()
		close(done)
	}()

	if err := t.waitControlReady(ctx, done); err != nil {
		prompt := askpass.lastPrompt()
		stderrText := stderr.String()
		t.stopLocked()
		return "", classifySSHError(t.addr, cfg, stderrText, prompt, err)
	}

	if !hasSocket {
		remoteSock, err := t.discoverRemoteSocket(ctx, cfg)
		if err != nil {
			t.stopLocked()
			return "", err
		}
		t.remoteSock = remoteSock
		if err := t.addForward(ctx, remoteSock); err != nil {
			stderrText := stderr.String()
			t.stopLocked()
			return "", classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
		}
	}

	if err := t.waitLocalSocket(ctx, done); err != nil {
		stderrText := stderr.String()
		t.stopLocked()
		return "", classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
	}
	return t.localSock, nil
}

func (t *sshTunnel) masterArgs(withForward bool) []string {
	args := []string{
		"-N", "-M",
		"-S", t.ctlPath,
		"-o", "ControlPersist=no",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StreamLocalBindUnlink=yes",
		"-o", "StreamLocalBindMask=0177",
		"-o", "StrictHostKeyChecking=ask",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ForwardAgent=no",
	}
	if t.addr.Port > 0 {
		args = append(args, "-p", strconv.Itoa(t.addr.Port))
	}
	if t.addr.User != "" {
		args = append(args, "-l", t.addr.User)
	}
	if withForward {
		args = append(args, "-L", t.localSock+":"+t.remoteSock)
	}
	args = append(args, "--", t.addr.Host)
	return args
}

func (t *sshTunnel) isHealthy(ctx context.Context) bool {
	if t.cmd == nil || t.done == nil {
		return false
	}
	select {
	case <-t.done:
		return false
	default:
	}
	if _, err := os.Stat(t.localSock); err != nil {
		return false
	}
	chkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	args := []string{"-S", t.ctlPath, "-O", "check"}
	if t.addr.Port > 0 {
		args = append(args, "-p", strconv.Itoa(t.addr.Port))
	}
	if t.addr.User != "" {
		args = append(args, "-l", t.addr.User)
	}
	args = append(args, "--", t.addr.Host)
	return exec.CommandContext(chkCtx, sshBinary, args...).Run() == nil
}

func (t *sshTunnel) waitControlReady(ctx context.Context, done <-chan struct{}) error {
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			if t.exitErr != nil {
				return t.exitErr
			}
			return errors.New("ssh exited before establishing control connection")
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			if _, err := os.Stat(t.ctlPath); err != nil {
				continue
			}
			chkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			args := []string{"-S", t.ctlPath, "-O", "check"}
			if t.addr.Port > 0 {
				args = append(args, "-p", strconv.Itoa(t.addr.Port))
			}
			if t.addr.User != "" {
				args = append(args, "-l", t.addr.User)
			}
			args = append(args, "--", t.addr.Host)
			err := exec.CommandContext(chkCtx, sshBinary, args...).Run()
			cancel()
			if err == nil {
				return nil
			}
		}
	}
}

func (t *sshTunnel) waitLocalSocket(ctx context.Context, done <-chan struct{}) error {
	tick := time.NewTicker(30 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(t.localSock); err == nil {
			return nil
		}
		select {
		case <-done:
			if t.exitErr != nil {
				return t.exitErr
			}
			return errors.New("ssh exited before forwarding socket")
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// remoteSocketProbe finds the first existing GoRex or Rex Unix socket on the
// remote host.
const remoteSocketProbe = `for p in "$GOREX_SERVER" "${GOREX_DIR:+$GOREX_DIR/server.sock}" "${XDG_DATA_HOME:+$XDG_DATA_HOME/gorex/server.sock}" "$HOME/.local/share/gorex/server.sock" "$HOME/Library/Application Support/GoRex/server.sock" "$HOME/.gorex/server.sock" "${XDG_RUNTIME_DIR:+$XDG_RUNTIME_DIR/rex/server.sock}" "$HOME/.local/share/rex/server.sock" "/run/rex/server.sock" "/var/run/rex/server.sock" "$HOME/Library/Application Support/rex/server.sock"; do [ -n "$p" ] && [ -S "$p" ] && printf '%s\n' "$p" && exit 0; done; exit 1`

func (t *sshTunnel) discoverRemoteSocket(ctx context.Context, cfg SSHConfig) (string, error) {
	args := []string{
		"-S", t.ctlPath,
		"-o", "ControlMaster=no",
		"-o", "BatchMode=yes",
	}
	if t.addr.Port > 0 {
		args = append(args, "-p", strconv.Itoa(t.addr.Port))
	}
	if t.addr.User != "" {
		args = append(args, "-l", t.addr.User)
	}
	args = append(args, "--", t.addr.Host, remoteSocketProbe)

	cmd := exec.CommandContext(ctx, sshBinary, args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	cmd.Stdin = nil
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%w on %s (start GoRex on the host or specify /path/to/server.sock in the ssh:// address)", ErrSSHNoSocket, cfg.effectiveTarget(t.addr))
	}
	sock := strings.TrimSpace(out.String())
	if sock == "" || !strings.HasPrefix(sock, "/") {
		return "", fmt.Errorf("%w on %s", ErrSSHNoSocket, cfg.effectiveTarget(t.addr))
	}
	return sock, nil
}

func (t *sshTunnel) addForward(ctx context.Context, remoteSock string) error {
	args := []string{
		"-S", t.ctlPath,
		"-O", "forward",
		"-L", t.localSock + ":" + remoteSock,
	}
	if t.addr.Port > 0 {
		args = append(args, "-p", strconv.Itoa(t.addr.Port))
	}
	if t.addr.User != "" {
		args = append(args, "-l", t.addr.User)
	}
	args = append(args, "--", t.addr.Host)
	cmd := exec.CommandContext(ctx, sshBinary, args...)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("ssh forward failed: %s", msg)
	}
	return nil
}

func (t *sshTunnel) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stopLocked()
}

func (t *sshTunnel) stopLocked() {
	if t.ctlPath != "" {
		if _, err := os.Stat(t.ctlPath); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			args := []string{"-S", t.ctlPath, "-O", "exit"}
			if t.addr.Port > 0 {
				args = append(args, "-p", strconv.Itoa(t.addr.Port))
			}
			if t.addr.User != "" {
				args = append(args, "-l", t.addr.User)
			}
			args = append(args, "--", t.addr.Host)
			_ = exec.CommandContext(ctx, sshBinary, args...).Run()
			cancel()
		}
	}
	if t.cmd != nil && t.done != nil {
		select {
		case <-t.done:
		case <-time.After(1500 * time.Millisecond):
			if t.cmd.Process != nil {
				// Kill the Setsid process group so no child ssh process leaks.
				_ = syscall.Kill(-t.cmd.Process.Pid, syscall.SIGKILL)
				_ = t.cmd.Process.Kill()
			}
			<-t.done
		}
	}
	t.cmd = nil
	t.done = nil
	if t.localSock != "" {
		_ = os.Remove(t.localSock)
	}
	if t.ctlPath != "" {
		_ = os.Remove(t.ctlPath)
	}
}

// classifySSHError turns OpenSSH stderr and any askpass prompt into a clear,
// actionable error wrapping the corresponding sentinel error.
func classifySSHError(addr SSHAddress, cfg SSHConfig, stderrText, prompt string, err error) error {
	target := cfg.effectiveTarget(addr)
	lowerErr := strings.ToLower(stderrText)
	lowerPrompt := strings.ToLower(prompt)

	if strings.Contains(stderrText, "REMOTE HOST IDENTIFICATION HAS CHANGED") ||
		strings.Contains(lowerErr, "host key verification failed") ||
		strings.Contains(stderrText, "POSSIBLE DNS SPOOFING") {
		if strings.Contains(lowerPrompt, "authenticity of host") ||
			strings.Contains(lowerPrompt, "continue connecting") {
			return fmt.Errorf("%w for %s; verify and trust it first (for example: ssh %s)", ErrSSHHostKeyUnknown, target, target)
		}
		return fmt.Errorf("%w for %s; refusing to connect (check ~/.ssh/known_hosts)", ErrSSHHostKeyChanged, target)
	}
	if strings.Contains(lowerPrompt, "authenticity of host") ||
		strings.Contains(lowerPrompt, "continue connecting") {
		return fmt.Errorf("%w for %s; verify and trust it first (for example: ssh %s)", ErrSSHHostKeyUnknown, target, target)
	}
	if prompt != "" {
		return fmt.Errorf("%w for %s; load your key in ssh-agent", ErrSSHAuthUnsupported, target)
	}
	if strings.Contains(lowerErr, "permission denied") {
		return fmt.Errorf("%w for %s: permission denied", ErrSSHAuthUnsupported, target)
	}
	if msg := firstErrorLine(stderrText); msg != "" {
		return fmt.Errorf("ssh %s: %s", target, msg)
	}
	return fmt.Errorf("ssh %s: %w", target, err)
}

func firstErrorLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		return line
	}
	return ""
}

// nonInteractiveAskpass runs a minimal 0700 SSH_ASKPASS script that records
// what OpenSSH asked and exits 1 immediately so ssh never hangs on /dev/tty.
type nonInteractiveAskpass struct {
	dir        string
	scriptPath string
	promptFile string
}

func startNonInteractiveAskpass() (*nonInteractiveAskpass, error) {
	dir, err := os.MkdirTemp("", "gorex-ap-")
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	b := &nonInteractiveAskpass{
		dir:        dir,
		scriptPath: filepath.Join(dir, "askpass.sh"),
		promptFile: filepath.Join(dir, "prompt.txt"),
	}
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$GOREX_SSH_ASKPASS_PROMPT\"\nexit 1\n"
	if err := os.WriteFile(b.scriptPath, []byte(script), 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return b, nil
}

func (b *nonInteractiveAskpass) env() []string {
	return []string{
		"SSH_ASKPASS=" + b.scriptPath,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=gorex",
		"GOREX_SSH_ASKPASS_PROMPT=" + b.promptFile,
	}
}

func (b *nonInteractiveAskpass) lastPrompt() string {
	data, err := os.ReadFile(b.promptFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (b *nonInteractiveAskpass) close() {
	if b.dir != "" {
		_ = os.RemoveAll(b.dir)
	}
}
