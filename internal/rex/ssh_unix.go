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

// SSHAskpassHandler answers interactive SSH prompts (host key confirmation,
// password, passphrase). Returning ok=false refuses the prompt.
type SSHAskpassHandler func(prompt string) (answer string, ok bool)

var (
	sshAskpassMu      sync.Mutex
	sshAskpassHandler SSHAskpassHandler
)

// SetSSHAskpassHandler sets the process-wide interactive handler for SSH
// askpass prompts. Pass nil to fail non-interactively without hanging.
func SetSSHAskpassHandler(h SSHAskpassHandler) {
	sshAskpassMu.Lock()
	sshAskpassHandler = h
	sshAskpassMu.Unlock()
}

func getSSHAskpassHandler() SSHAskpassHandler {
	sshAskpassMu.Lock()
	defer sshAskpassMu.Unlock()
	return sshAskpassHandler
}

// SSHConfig holds effective settings parsed from `ssh -G`.
type SSHConfig struct {
	Hostname              string
	User                  string
	Port                  int
	StrictHostKeyChecking string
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

func (p *sshPool) get(addr SSHAddress) (*sshTunnel, error) {
	key := addr.Canonical()
	p.mu.Lock()
	t := p.tunnels[key]
	if t == nil {
		dir, err := sshSocketDir()
		if err != nil {
			p.mu.Unlock()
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
	p.mu.Unlock()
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
	p.mu.Unlock()
	for _, t := range all {
		t.close()
	}
}

// sshSocketDir returns a 0700 directory for SSH ControlPath and forwarded
// sockets, keeping paths short enough for Unix sun_path limits (104 bytes on
// macOS, 108 bytes on Linux).
func sshSocketDir() (string, error) {
	dir := filepath.Join(Dir(), "ssh")
	// 12-hex + ".sock" = 17 chars; leave margin for OpenSSH's temp suffix.
	if len(filepath.Join(dir, "0123456789ab.sock.000000")) > 96 {
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("gorex-ssh-%d", os.Getuid()))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("rex: creating ssh socket dir: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	return dir, nil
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

	// Inspect effective config via ssh -G (best effort for non-standard fake ssh).
	_, _ = InspectSSHConfig(ctx, t.addr)

	askpass, err := startAskpassBridge(getSSHAskpassHandler())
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
		return "", fmt.Errorf("rex: starting ssh for %s: %w", t.addr.Host, err)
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
		return "", classifySSHError(t.addr, stderrText, prompt, err)
	}

	if !hasSocket {
		remoteSock, err := t.discoverRemoteSocket(ctx)
		if err != nil {
			t.stopLocked()
			return "", err
		}
		t.remoteSock = remoteSock
		if err := t.addForward(ctx, remoteSock); err != nil {
			stderrText := stderr.String()
			t.stopLocked()
			return "", classifySSHError(t.addr, stderrText, askpass.lastPrompt(), err)
		}
	}

	if err := t.waitLocalSocket(ctx, done); err != nil {
		stderrText := stderr.String()
		t.stopLocked()
		return "", classifySSHError(t.addr, stderrText, askpass.lastPrompt(), err)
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

func (t *sshTunnel) discoverRemoteSocket(ctx context.Context) (string, error) {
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
		return "", fmt.Errorf("no gorex socket found on %s (start GoRex on the host or specify /path/to/server.sock in the ssh:// address)", t.addr.Host)
	}
	sock := strings.TrimSpace(out.String())
	if sock == "" || !strings.HasPrefix(sock, "/") {
		return "", fmt.Errorf("no gorex socket found on %s", t.addr.Host)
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
// actionable error message.
func classifySSHError(addr SSHAddress, stderrText, prompt string, err error) error {
	lowerErr := strings.ToLower(stderrText)
	lowerPrompt := strings.ToLower(prompt)

	if strings.Contains(stderrText, "REMOTE HOST IDENTIFICATION HAS CHANGED") ||
		strings.Contains(lowerErr, "host key verification failed") ||
		strings.Contains(stderrText, "POSSIBLE DNS SPOOFING") {
		return fmt.Errorf("ssh host key for %s has changed; refusing to connect (check ~/.ssh/known_hosts)", addr.Host)
	}
	if strings.Contains(lowerPrompt, "authenticity of host") ||
		strings.Contains(lowerPrompt, "continue connecting") {
		return fmt.Errorf("ssh host key for %s is not in known_hosts; verify and trust it first (for example: ssh %s)", addr.Host, addr.Target())
	}
	if prompt != "" {
		return fmt.Errorf("ssh authentication for %s requires interactive input (%s); load your key in ssh-agent or connect interactively", addr.Host, strings.TrimSpace(prompt))
	}
	if strings.Contains(lowerErr, "permission denied") {
		return fmt.Errorf("ssh authentication failed for %s: permission denied", addr.Host)
	}
	if msg := firstErrorLine(stderrText); msg != "" {
		return fmt.Errorf("ssh %s: %s", addr.Host, msg)
	}
	return fmt.Errorf("ssh %s: %w", addr.Host, err)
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

// askpassBridge runs a per-connect SSH_ASKPASS helper so ssh never hangs on
// /dev/tty. Without an interactive handler it records the prompt and exits 1.
type askpassBridge struct {
	dir        string
	scriptPath string
	promptFile string
	sockPath   string
	ln         net.Listener
}

func startAskpassBridge(handler SSHAskpassHandler) (*askpassBridge, error) {
	base, err := sshSocketDir()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(base, "ap-")
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(dir, 0o700)

	b := &askpassBridge{
		dir:        dir,
		scriptPath: filepath.Join(dir, "askpass.sh"),
		promptFile: filepath.Join(dir, "prompt.txt"),
	}

	if handler == nil {
		script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$GOREX_SSH_ASKPASS_PROMPT\"\nexit 1\n"
		if err := os.WriteFile(b.scriptPath, []byte(script), 0o700); err != nil {
			_ = os.RemoveAll(dir)
			return nil, err
		}
		return b, nil
	}

	b.sockPath = filepath.Join(dir, "ask.sock")
	ln, err := net.Listen("unix", b.sockPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	_ = os.Chmod(b.sockPath, 0o600)
	b.ln = ln

	exe, err := os.Executable()
	if err != nil {
		ln.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	// Quote exe safely for POSIX sh.
	quotedExe := "'" + strings.ReplaceAll(exe, "'", "'\\''") + "'"
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$GOREX_SSH_ASKPASS_PROMPT\"\nexec " + quotedExe + " -ssh-askpass \"$1\"\n"
	if err := os.WriteFile(b.scriptPath, []byte(script), 0o700); err != nil {
		ln.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				prompt, err := r.ReadString('\n')
				if err != nil {
					return
				}
				ans, ok := handler(strings.TrimRight(prompt, "\r\n"))
				if !ok {
					_, _ = io.WriteString(conn, "deny\n")
					return
				}
				_, _ = io.WriteString(conn, "ok\n"+ans+"\n")
			}(c)
		}
	}()

	return b, nil
}

func (b *askpassBridge) env() []string {
	env := []string{
		"SSH_ASKPASS=" + b.scriptPath,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=gorex",
		"GOREX_SSH_ASKPASS_PROMPT=" + b.promptFile,
	}
	if b.sockPath != "" {
		env = append(env, "GOREX_SSH_ASKPASS_SOCK="+b.sockPath)
	}
	return env
}

func (b *askpassBridge) lastPrompt() string {
	data, err := os.ReadFile(b.promptFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (b *askpassBridge) close() {
	if b.ln != nil {
		b.ln.Close()
	}
	if b.dir != "" {
		_ = os.RemoveAll(b.dir)
	}
}

// RunSSHAskpassClient is invoked by `gorex -ssh-askpass <prompt>` when OpenSSH
// calls the askpass script. It connects to GOREX_SSH_ASKPASS_SOCK, sends the
// prompt, and writes the answer to w.
func RunSSHAskpassClient(prompt string, w io.Writer) error {
	sock := os.Getenv("GOREX_SSH_ASKPASS_SOCK")
	if sock == "" {
		return errors.New("ssh cannot ask questions without an interactive handler")
	}
	c, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err := io.WriteString(c, strings.ReplaceAll(prompt, "\n", " ")+"\n"); err != nil {
		return err
	}
	r := bufio.NewReader(c)
	status, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "ok" {
		return errors.New("prompt refused")
	}
	ans, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	_, err = io.WriteString(w, strings.TrimRight(ans, "\r\n")+"\n")
	return err
}
