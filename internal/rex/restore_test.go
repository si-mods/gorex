package rex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gorex/internal/layout"
)

func TestOmpResumeAndBuildResumeCommand(t *testing.T) {
	const id = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	for _, tc := range []struct {
		shell string
		id    string
		want  string
		ok    bool
	}{
		{"bash", id, "omp --resume " + id, true},
		{"pwsh", id, "omp --resume " + id, true},
		{"bash", "a'b", `omp --resume 'a'\''b'`, true},
		{"pwsh", "a'b", `omp --resume 'a''b'`, true},
		{"nu", id, "", false},
	} {
		got, ok := OmpResume(tc.shell, tc.id)
		if ok != tc.ok || got != tc.want {
			t.Errorf("OmpResume(%q, %q) = %q, %v; want %q, %v", tc.shell, tc.id, got, ok, tc.want, tc.ok)
		}
	}

	for _, tc := range []struct {
		shell    string
		node     layout.Node
		wantCmd  string
		wantAg   string
		wantConv string
		wantOK   bool
	}{
		{"bash", layout.Node{Prog: "omp", AgentSession: id}, "omp --resume " + id, "omp", id, true},
		{"pwsh", layout.Node{Prog: "omp.exe", AgentSession: id}, "omp --resume " + id, "omp", id, true},
		{"bash", layout.Node{Prog: "omp"}, "omp --continue", "omp", "", true},
		{"bash", layout.Node{Prog: "agy", AgentSession: id}, "agy --resume " + id, "agy", id, true},
		{"bash", layout.Node{Prog: "agy"}, "agy --continue", "agy", "", true},
		{"pwsh", layout.Node{Prog: "omp", AgentSession: "x; Write-Output INJECTED"}, "omp --continue", "omp", "", true},
		{"bash", layout.Node{Prog: "claude", AgentSession: id}, "claude --resume " + id, "claude", id, true},
		{"pwsh", layout.Node{Prog: "claude", Args: []string{`C:\bin\claude.exe`}, AgentSession: id, AgentConfigDir: `C:\cfg`},
			`$env:CLAUDE_CONFIG_DIR='C:\cfg'; & 'C:\bin\claude.exe' --resume ` + id, "claude", id, true},
		{"bash", layout.Node{Prog: "codex"}, "codex resume --last", "codex", "", true},
		{"nu", layout.Node{Prog: "omp", AgentSession: id}, "", "", "", false},
		{"bash", layout.Node{Prog: "vim", Args: []string{"vim", "a.go"}}, "", "", "", false},
	} {
		cmd, ag, conv, ok := BuildResumeCommand(tc.shell, tc.node)
		if ok != tc.wantOK || cmd != tc.wantCmd || ag != tc.wantAg || conv != tc.wantConv {
			t.Errorf("BuildResumeCommand(%q, %+v) = (%q, %q, %q, %v); want (%q, %q, %q, %v)",
				tc.shell, tc.node, cmd, ag, conv, ok, tc.wantCmd, tc.wantAg, tc.wantConv, tc.wantOK)
		}
	}
}

func TestLastNewOutputLine(t *testing.T) {
	before := "old error from earlier\r\nPS C:\\work> "
	after := before + "claude --resume 123\r\n\x1b[31mlogin expired: run claude login\x1b[0m\r\nPS C:\\work> "
	if got := LastNewOutputLine(before, after); got != "login expired: run claude login" {
		t.Fatalf("LastNewOutputLine = %q, want %q", got, "login expired: run claude login")
	}
	// When no prompt follows, return the last non-empty new line directly.
	if got := LastNewOutputLine("hello\n", "hello\nfatal: auth failed\n"); got != "fatal: auth failed" {
		t.Fatalf("LastNewOutputLine no-prompt = %q, want %q", got, "fatal: auth failed")
	}
}

func TestRestoreRunFakeAgentArgvAndFailure(t *testing.T) {
	dir, err := os.MkdirTemp("", "rex-restore-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)

	// Shorten verify waits for a fast test.
	oldVerify := restoreVerifyTimeout
	oldGrace := restoreNoSessionGrace
	restoreVerifyTimeout = 3 * time.Second
	restoreNoSessionGrace = 500 * time.Millisecond
	t.Cleanup(func() {
		restoreVerifyTimeout = oldVerify
		restoreNoSessionGrace = oldGrace
	})

	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		c.Shutdown()
		c.Close()
	}()

	h, err := c.Hello()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(h.Capabilities, CapabilityRestore) {
		t.Fatalf("Hello capabilities missing %q: %v", CapabilityRestore, h.Capabilities)
	}

	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	argvFile := filepath.Join(dir, "argv.txt")
	var fakeOK, fakeFail string
	var shellCmd []string
	if runtime.GOOS == "windows" {
		shellCmd = []string{"cmd.exe"}
		fakeOK = filepath.Join(binDir, "claude-ok.cmd")
		fakeFail = filepath.Join(binDir, "claude-fail.cmd")
		// Record argv and stay alive past restoreVerifyTimeout (10s) so verifyRestore sees !Idle.
		okScript := "@echo off\r\necho %*>>\"" + argvFile + "\"\r\nping -n 15 127.0.0.1 >nul\r\n"
		failScript := "@echo off\r\necho login expired: please re-authenticate\r\nexit /b 1\r\n"
		if err := os.WriteFile(fakeOK, []byte(okScript), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fakeFail, []byte(failScript), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		shellCmd = []string{"/bin/sh"}
		fakeOK = filepath.Join(binDir, "claude-ok")
		fakeFail = filepath.Join(binDir, "claude-fail")
		okScript := "#!/bin/sh\necho \"$*\" >> '" + argvFile + "'\nsleep 15\n"
		failScript := "#!/bin/sh\necho 'login expired: please re-authenticate'\nexit 1\n"
		if err := os.WriteFile(fakeOK, []byte(okScript), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fakeFail, []byte(failScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	okSess, err := c.Create(CreateOptions{Command: shellCmd, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	failSess, err := c.Create(CreateOptions{Command: shellCmd, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	shellSess, err := c.Create(CreateOptions{Command: shellCmd, Dir: dir, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}

	const convID = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	st := layout.Store{
		Version: layout.Version,
		Windows: []string{"w1"},
		Sessions: []layout.Workspace{{
			ID:   "w1",
			Name: layout.NoProjectName,
			Layout: layout.Layout{
				Tabs: []layout.Tab{
					{ID: "t1", Root: &layout.Node{SID: okSess.ID, Dir: dir, Prog: "claude", Args: []string{fakeOK}, AgentSession: convID}},
					{ID: "t2", Root: &layout.Node{SID: failSess.ID, Dir: dir, Prog: "claude", Args: []string{fakeFail}, AgentSession: convID}},
					{ID: "t3", Root: &layout.Node{SID: shellSess.ID, Dir: dir}},
				},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := c.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	// 1. Dry-run plans commands without typing.
	dry, err := c.RestoreRun(RestoreRequest{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(dry.Panes) != 3 {
		t.Fatalf("dry-run panes = %d, want 3: %+v", len(dry.Panes), dry.Panes)
	}
	if _, err := os.Stat(argvFile); err == nil {
		t.Fatal("dry-run wrote argvFile")
	}

	// 2. Real restore on the OK pane types --resume <convID> and stays running.
	resOK, err := c.RestoreRun(RestoreRequest{Pane: okSess.ID, Wait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resOK.Panes) != 1 || resOK.Panes[0].Status != "resumed" || resOK.Panes[0].Agent != "claude" {
		t.Fatalf("ok restore = %+v", resOK.Panes)
	}
	argvBytes, err := os.ReadFile(argvFile)
	if err != nil {
		t.Fatalf("argv file not written: %v", err)
	}
	if !strings.Contains(string(argvBytes), "--resume "+convID) {
		t.Fatalf("argv file = %q, want --resume %s", string(argvBytes), convID)
	}

	// Idempotency: a second restore.run on the same pane does not type again.
	beforeLines := strings.Count(strings.TrimSpace(string(argvBytes)), "\n") + 1
	if _, err := c.RestoreRun(RestoreRequest{Pane: okSess.ID, Wait: true}); err != nil {
		t.Fatal(err)
	}
	afterBytes, _ := os.ReadFile(argvFile)
	afterLines := strings.Count(strings.TrimSpace(string(afterBytes)), "\n") + 1
	if afterLines != beforeLines {
		t.Fatalf("second restore.run typed again: lines %d -> %d", beforeLines, afterLines)
	}

	// 3. Failing fake agent exits 1 and reports failed with its error line.
	resFail, err := c.RestoreRun(RestoreRequest{Pane: failSess.ID, Wait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resFail.Panes) != 1 || resFail.Panes[0].Status != "failed" {
		t.Fatalf("fail restore = %+v, want failed", resFail.Panes)
	}
	if !strings.Contains(resFail.Panes[0].Detail, "login expired") {
		t.Fatalf("fail detail = %q, want substring %q", resFail.Panes[0].Detail, "login expired")
	}

	// 4. Plain shell pane reports status "shell".
	resShell, err := c.RestoreRun(RestoreRequest{Pane: shellSess.ID, Wait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(resShell.Panes) != 1 || resShell.Panes[0].Status != "shell" {
		t.Fatalf("shell restore = %+v, want shell", resShell.Panes)
	}
}

func TestFormatResumeCommand(t *testing.T) {
	cases := []struct {
		name  string
		shell string
		argv  []string
		cwd   string
		want  string
		ok    bool
	}{
		{
			name:  "posix_bare_with_metachars",
			shell: "/bin/zsh",
			argv:  []string{"nvim", "-S", "$(reboot)", "a; b"},
			want:  "env -- nvim -S '$(reboot)' 'a; b'",
			ok:    true,
		},
		{
			name:  "posix_abs_with_cwd",
			shell: "/bin/bash",
			argv:  []string{"/usr/local/bin/nvim", "-S", "/tmp/s.vim"},
			cwd:   "/tmp/my dir",
			want:  "cd -- '/tmp/my dir' && /usr/local/bin/nvim -S /tmp/s.vim",
			ok:    true,
		},
		{
			name:  "fish_bare_with_cwd",
			shell: "/usr/bin/fish",
			argv:  []string{"pi", "--session", "a'b"},
			cwd:   "/tmp/work",
			want:  `cd /tmp/work; and command pi --session 'a\'b'`,
			ok:    true,
		},
		{
			name:  "pwsh_bare",
			shell: "pwsh.exe",
			argv:  []string{"nvim", "-S", "a; b"},
			want:  "& (Get-Command nvim -CommandType Application | Select-Object -First 1) -S 'a; b'",
			ok:    true,
		},
		{
			name:  "cmd_rejects_percent",
			shell: "cmd.exe",
			argv:  []string{"nvim", "%PATH%"},
			ok:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := FormatResumeCommand(tc.shell, tc.argv, tc.cwd)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("FormatResumeCommand(%q, %q, %q) = (%q, %v), want (%q, %v)",
					tc.shell, tc.argv, tc.cwd, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestBuildResumeCommandOSC7577(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()

	// OSC 7577 takes precedence over hardcoded agent --continue fallback.
	n := layout.Node{
		Dir:           dir,
		Prog:          "pi",
		ResumeCommand: []string{"pi", "--session", "/tmp/s.jsonl"},
		ResumeCwd:     other,
	}
	cmd, agent, _, ok := BuildResumeCommand("/bin/bash", n)
	if !ok || agent != "pi" || !strings.Contains(cmd, "cd -- ") || !strings.Contains(cmd, "env -- pi --session /tmp/s.jsonl") {
		t.Fatalf("got (%q, %q, %v)", cmd, agent, ok)
	}

	// Missing explicit cwd refuses resumption (OSC 7577 Revision 0.6).
	missing := filepath.Join(dir, "gone")
	nMissing := layout.Node{
		Dir:               dir,
		ResumeCommand:     []string{"lazygit"},
		ResumeCwd:         missing,
		ResumeCwdExplicit: true,
	}
	if cmd, _, _, ok := BuildResumeCommand("/bin/bash", nMissing); ok {
		t.Fatalf("expected missing explicit cwd to be skipped, got %q", cmd)
	}

	// Missing non-explicit cwd still resumes in the session's current directory.
	nImplicit := layout.Node{
		Dir:               dir,
		ResumeCommand:     []string{"lazygit"},
		ResumeCwd:         missing,
		ResumeCwdExplicit: false,
	}
	if cmd, _, _, ok := BuildResumeCommand("/bin/bash", nImplicit); !ok || cmd != "env -- lazygit" {
		t.Fatalf("implicit missing cwd got (%q, %v), want (env -- lazygit, true)", cmd, ok)
	}
}

func TestSanitizeDisplayCommand(t *testing.T) {
	in := "nvim \u202e-S /tmp/x\u2066\x07"
	got := SanitizeDisplayCommand(in)
	if got != "nvim -S /tmp/x" {
		t.Fatalf("SanitizeDisplayCommand = %q, want %q", got, "nvim -S /tmp/x")
	}
}
