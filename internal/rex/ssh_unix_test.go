//go:build darwin || linux

package rex

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestParseSSHGOutput(t *testing.T) {
	out := `user alice
hostname 192.0.2.10
port 2222
stricthostkeychecking ask
`
	cfg := parseSSHGOutput(out)
	if cfg.User != "alice" || cfg.Hostname != "192.0.2.10" || cfg.Port != 2222 || cfg.StrictHostKeyChecking != "ask" {
		t.Fatalf("parseSSHGOutput = %+v", cfg)
	}
}

func TestClassifySSHError(t *testing.T) {
	addr := SSHAddress{User: "alice", Host: "alice-laptop"}
	cfg := SSHConfig{User: "alice", Hostname: "192.0.2.10", Port: 2222}

	changed := classifySSHError(addr, cfg, "@@@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @@@\nHost key verification failed.\n", "", io.EOF)
	if !errors.Is(changed, ErrSSHHostKeyChanged) || !strings.Contains(changed.Error(), "192.0.2.10") {
		t.Fatalf("changed host key error = %q", changed.Error())
	}

	unknown := classifySSHError(addr, cfg, "Host key verification failed.", "The authenticity of host 'alice-laptop' can't be established.\nAre you sure you want to continue connecting (yes/no)?", io.EOF)
	if !errors.Is(unknown, ErrSSHHostKeyUnknown) {
		t.Fatalf("unknown host key error = %q", unknown.Error())
	}

	passPrompt := classifySSHError(addr, cfg, "Permission denied (publickey,password).", "alice@alice-laptop's password:", io.EOF)
	if !errors.Is(passPrompt, ErrSSHAuthUnsupported) {
		t.Fatalf("password prompt error = %q", passPrompt.Error())
	}
}

// TestFakeSSHHelper acts as a fake `ssh` binary when invoked by
// TestSSHTunnelLifecycle with GOREX_FAKE_SSH_MODE set. It implements -G,
// ControlMaster (-M -S), -O check, -O forward -L, -O exit, discovery probe,
// and error modes (changed-key, unknown-key).
func TestFakeSSHHelper(t *testing.T) {
	mode := os.Getenv("GOREX_FAKE_SSH_MODE")
	if mode == "" {
		return
	}
	var args []string
	for i, a := range os.Args {
		if a == "--" && i+1 < len(os.Args) {
			args = os.Args[i+1:]
			break
		}
	}

	var ctlPath, op, forwardSpec string
	isMaster := false
	isG := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-G":
			isG = true
		case "-M":
			isMaster = true
		case "-S":
			if i+1 < len(args) {
				i++
				ctlPath = args[i]
			}
		case "-O":
			if i+1 < len(args) {
				i++
				op = args[i]
			}
		case "-L":
			if i+1 < len(args) {
				i++
				forwardSpec = args[i]
			}
		}
	}

	if isG {
		_, _ = io.WriteString(os.Stdout, "hostname alice-laptop\nuser alice\nport 22\nstricthostkeychecking ask\n")
		os.Exit(0)
	}

	switch mode {
	case "changed-key":
		_, _ = io.WriteString(os.Stderr, "@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@\n@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\n@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@\nHost key verification failed.\n")
		os.Exit(255)
	case "unknown-key":
		// Invoke SSH_ASKPASS like OpenSSH does on first contact.
		if ap := os.Getenv("SSH_ASKPASS"); ap != "" {
			if p := os.Getenv("GOREX_SSH_ASKPASS_PROMPT"); p != "" {
				_ = os.WriteFile(p, []byte("The authenticity of host 'alice-laptop' can't be established.\nAre you sure you want to continue connecting (yes/no)?\n"), 0o600)
			}
		}
		_, _ = io.WriteString(os.Stderr, "Host key verification failed.\n")
		os.Exit(255)
	}

	if op == "check" {
		c, err := net.DialTimeout("unix", ctlPath, time.Second)
		if err != nil {
			os.Exit(255)
		}
		c.Close()
		os.Exit(0)
	}
	if op == "exit" {
		if c, err := net.DialTimeout("unix", ctlPath, time.Second); err == nil {
			_, _ = io.WriteString(c, "exit\n")
			c.Close()
		}
		os.Exit(0)
	}
	if op == "forward" {
		c, err := net.DialTimeout("unix", ctlPath, time.Second)
		if err != nil {
			os.Exit(255)
		}
		_, _ = io.WriteString(c, "forward "+forwardSpec+"\n")
		buf := make([]byte, 16)
		_, _ = c.Read(buf)
		c.Close()
		os.Exit(0)
	}

	// Discovery exec over ControlMaster (not -M and not -O).
	if !isMaster && op == "" {
		target := os.Getenv("GOREX_FAKE_SSH_REMOTE_SOCK")
		if target == "" {
			os.Exit(1)
		}
		_, _ = io.WriteString(os.Stdout, target+"\n")
		os.Exit(0)
	}

	// ControlMaster loop: listen on ctlPath and serve -L forward(s).
	_ = os.Remove(ctlPath)
	ctlLn, err := net.Listen("unix", ctlPath)
	if err != nil {
		_, _ = io.WriteString(os.Stderr, err.Error()+"\n")
		os.Exit(1)
	}
	defer func() {
		ctlLn.Close()
		_ = os.Remove(ctlPath)
	}()

	var fwdLns []net.Listener
	startForward := func(spec string) error {
		localSock, remoteSock, ok := strings.Cut(spec, ":")
		if !ok {
			return io.ErrUnexpectedEOF
		}
		_ = os.Remove(localSock)
		ln, err := net.Listen("unix", localSock)
		if err != nil {
			return err
		}
		fwdLns = append(fwdLns, ln)
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func(src net.Conn) {
					defer src.Close()
					dst, err := net.Dial("unix", remoteSock)
					if err != nil {
						return
					}
					defer dst.Close()
					go func() {
						_, _ = io.Copy(dst, src)
						_ = dst.Close()
					}()
					_, _ = io.Copy(src, dst)
				}(c)
			}
		}()
		return nil
	}

	if forwardSpec != "" {
		if err := startForward(forwardSpec); err != nil {
			_, _ = io.WriteString(os.Stderr, err.Error()+"\n")
			os.Exit(1)
		}
	}

	quit := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sig
		ctlLn.Close()
	}()

	go func() {
		for {
			c, err := ctlLn.Accept()
			if err != nil {
				close(quit)
				return
			}
			buf := make([]byte, 4096)
			n, _ := c.Read(buf)
			cmd := strings.TrimSpace(string(buf[:n]))
			if cmd == "exit" {
				c.Close()
				ctlLn.Close()
				return
			}
			if spec, ok := strings.CutPrefix(cmd, "forward "); ok {
				if err := startForward(spec); err == nil {
					_, _ = io.WriteString(c, "ok\n")
				}
			}
			c.Close()
		}
	}()

	<-quit
	for _, ln := range fwdLns {
		ln.Close()
	}
	os.Exit(0)
}

func makeFakeSSHScript(t *testing.T, mode, remoteSock string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "fake-ssh")
	body := "#!/bin/sh\n" +
		"export GOREX_FAKE_SSH_MODE=" + mode + "\n" +
		"export GOREX_FAKE_SSH_REMOTE_SOCK='" + remoteSock + "'\n" +
		"exec '" + exe + "' -test.run=^TestFakeSSHHelper$ -- \"$@\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}

func TestSSHTunnelConnectDiscoverAndClose(t *testing.T) {
	_, sock := startTestServer(t)

	origSSH := sshBinary
	t.Cleanup(func() {
		CloseAllSSHHosts()
		sshBinary = origSSH
	})
	sshBinary = makeFakeSSHScript(t, "ok", sock)

	// 1. Connect with discovery (no socket in URL).
	addr := "ssh://alice@alice-laptop"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, err := ConnectRemote(ctx, addr)
	if err != nil {
		t.Fatalf("ConnectRemote(%q): %v", addr, err)
	}
	defer c.Close()

	hello, err := c.Hello()
	if err != nil {
		t.Fatalf("Hello over ssh://: %v", err)
	}
	if hello.Version != ProtocolVersion {
		t.Fatalf("Hello.Version = %d, want %d", hello.Version, ProtocolVersion)
	}
	if _, err := c.List(); err != nil {
		t.Fatalf("List over ssh://: %v", err)
	}

	// Verify pooled socket exists, then CloseSSHHost removes it.
	parsed, _ := ParseSSHAddress(addr)
	tun, err := defaultSSHPool.get(parsed)
	if err != nil {
		t.Fatal(err)
	}
	localSock := tun.localSock
	if _, err := os.Stat(localSock); err != nil {
		t.Fatalf("expected local forwarded socket %s to exist: %v", localSock, err)
	}

	c.Close()
	CloseSSHHost(addr)
	if _, err := os.Stat(localSock); !os.IsNotExist(err) {
		t.Fatalf("expected local forwarded socket %s to be removed after CloseSSHHost", localSock)
	}
}

func TestSSHHostKeyRefusals(t *testing.T) {
	t.Setenv("GOREX_DIR", t.TempDir())
	origSSH := sshBinary
	t.Cleanup(func() {
		CloseAllSSHHosts()
		sshBinary = origSSH
	})

	// 1. Changed host key is refused with a clear message.
	sshBinary = makeFakeSSHScript(t, "changed-key", "")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := ConnectRemote(ctx, "ssh://alice@alice-laptop/run/gorex/server.sock")
	if err == nil || !strings.Contains(err.Error(), "host key") || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("changed host key err = %v, want clear changed host key error", err)
	}

	// 2. First-contact unknown host key is refused immediately (no hang).
	sshBinary = makeFakeSSHScript(t, "unknown-key", "")
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	_, err = ConnectRemote(ctx2, "ssh://alice@alice-laptop:2222/run/gorex/server.sock")
	if err == nil || !strings.Contains(err.Error(), "known_hosts") {
		t.Fatalf("unknown host key err = %v, want known_hosts error", err)
	}
}
