//go:build darwin || linux

package rex

import (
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

// sshTunnel represents one pooled ControlMaster + streamlocal forward for an
// ssh:// host.
type sshTunnel struct {
	mu         sync.Mutex
	addr       SSHAddress
	ctlPath    string
	localSock  string
	remoteSock string
	target     sshTarget
	tcpToken   string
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
	target, err := t.ensure(ctx)
	if err != nil {
		return nil, err
	}
	conn, err := dialSSHTarget(ctx, target)
	if err != nil {
		// Stale socket; reset tunnel once and retry.
		t.close()
		target, err = t.ensure(ctx)
		if err != nil {
			return nil, err
		}
		conn, err = dialSSHTarget(ctx, target)
		if err != nil {
			t.close()
			return nil, fmt.Errorf("rex: dialing the forwarded ssh endpoint of %s: %w", addr.Host, err)
		}
	}
	c := newClient(conn, func() (net.Conn, error) {
		dctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		target, err := t.ensure(dctx)
		if err != nil {
			return nil, err
		}
		return dialSSHTarget(dctx, target)
	})
	c.keepalive = true
	c.remote = true
	return c, nil
}

// ensure starts the ControlMaster and forward if not already healthy,
// returning the local endpoint to dial: a forwarded Unix socket, or the
// host's loopback TCP listener where its sshd opens no socket.
func (t *sshTunnel) ensure(ctx context.Context) (sshTarget, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.isHealthy(ctx) {
		return t.target, nil
	}
	t.stopLocked()

	cfg, err := InspectSSHConfig(ctx, t.addr)
	if err != nil {
		return sshTarget{}, err
	}

	askpass, err := startNonInteractiveAskpass()
	if err != nil {
		return sshTarget{}, err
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
		return sshTarget{}, fmt.Errorf("rex: starting ssh for %s: %w", cfg.effectiveTarget(t.addr), err)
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
		return sshTarget{}, classifySSHError(t.addr, cfg, stderrText, prompt, err)
	}

	if !hasSocket {
		// A Unix socket first; that failing, the server's loopback TCP
		// listener, which a host whose sshd opens no socket (Windows)
		// writes to ssh-tcp.json.
		if remoteSock, err := t.discoverRemoteSocket(ctx, cfg); err == nil {
			t.remoteSock = remoteSock
			if err := t.addForward(ctx, remoteSock); err != nil {
				stderrText := stderr.String()
				t.stopLocked()
				return sshTarget{}, classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
			}
			if err := t.waitLocalSocket(ctx, done); err != nil {
				stderrText := stderr.String()
				t.stopLocked()
				return sshTarget{}, classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
			}
			t.target = sshTarget{network: "unix", address: t.localSock}
			return t.target, nil
		}
		info, err := t.discoverRemoteSSHTCP(ctx)
		if err != nil {
			t.stopLocked()
			return sshTarget{}, err
		}
		local, err := freeLocalPort()
		if err != nil {
			t.stopLocked()
			return sshTarget{}, err
		}
		if err := t.addTCPForward(ctx, local, info.Port); err != nil {
			stderrText := stderr.String()
			t.stopLocked()
			return sshTarget{}, classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
		}
		t.tcpToken = info.Token
		t.target = sshTarget{network: "tcp", address: net.JoinHostPort("127.0.0.1", strconv.Itoa(local)), token: info.Token}
		return t.target, nil
	}

	if err := t.waitLocalSocket(ctx, done); err != nil {
		stderrText := stderr.String()
		t.stopLocked()
		return sshTarget{}, classifySSHError(t.addr, cfg, stderrText, askpass.lastPrompt(), err)
	}
	t.target = sshTarget{network: "unix", address: t.localSock}
	return t.target, nil
}

// dialSSHTarget dials the forwarded endpoint, sending the token first
// when the endpoint is the server's loopback TCP listener.
func dialSSHTarget(ctx context.Context, target sshTarget) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, target.network, target.address)
	if err != nil {
		return nil, err
	}
	if target.token != "" {
		if _, err := io.WriteString(conn, target.token+"\n"); err != nil {
			conn.Close()
			return nil, fmt.Errorf("rex: sending the ssh token: %w", err)
		}
	}
	return conn, nil
}

// freeLocalPort picks a port of the loopback for one forward.
func freeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("rex: a local port for ssh: %w", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// discoverRemoteSSHTCP reads the file the server writes for clients that
// reach it over TCP: with the Windows shell, then a Unix one.
func (t *sshTunnel) discoverRemoteSSHTCP(ctx context.Context) (sshTCPInfo, error) {
	for _, command := range []string{sshTCPUnixProbe, sshTCPWinProbe} {
		out, err := t.runCommand(ctx, command)
		if err != nil {
			continue
		}
		if info, ok := parseSSHTCP(out); ok {
			return info, nil
		}
	}
	return sshTCPInfo{}, fmt.Errorf("%w on %s (start GoRex on the host or specify /path/to/server.sock in the ssh:// address)", ErrSSHNoSocket, sshTargetLabel(t.addr))
}

func sshTargetLabel(addr SSHAddress) string {
	if addr.User != "" {
		return addr.User + "@" + addr.Host
	}
	return addr.Host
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
	if t.target.network != "tcp" {
		if _, err := os.Stat(t.localSock); err != nil {
			return false
		}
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

func (t *sshTunnel) discoverRemoteSocket(ctx context.Context, cfg SSHConfig) (string, error) {
	out, err := t.runCommand(ctx, remoteSocketProbe)
	if err != nil {
		return "", fmt.Errorf("%w on %s (start GoRex on the host or specify /path/to/server.sock in the ssh:// address)", ErrSSHNoSocket, cfg.effectiveTarget(t.addr))
	}
	sock := strings.TrimSpace(string(out))
	if sock == "" || !strings.HasPrefix(sock, "/") {
		return "", fmt.Errorf("%w on %s", ErrSSHNoSocket, cfg.effectiveTarget(t.addr))
	}
	return sock, nil
}

// runCommand runs a command on the host over the ControlMaster and
// returns its output.
func (t *sshTunnel) runCommand(ctx context.Context, command string) ([]byte, error) {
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
	args = append(args, "--", t.addr.Host, command)
	cmd := exec.CommandContext(ctx, sshBinary, args...)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	cmd.Stdin = nil
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("ssh command on %s: %s", sshTargetLabel(t.addr), msg)
	}
	return out.Bytes(), nil
}

// addTCPForward forwards one local loopback port to the server's
// loopback TCP listener on the host.
func (t *sshTunnel) addTCPForward(ctx context.Context, localPort, remotePort int) error {
	args := []string{
		"-S", t.ctlPath,
		"-O", "forward",
		"-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", localPort, remotePort),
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
	t.target, t.tcpToken, t.remoteSock = sshTarget{}, "", ""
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
