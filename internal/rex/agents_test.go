//go:build darwin || linux

package rex

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gorex/internal/layout"
)

func TestDetectAgentsInDirs(t *testing.T) {
	dir := t.TempDir()
	writeBin := func(name string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	writeBin("claude", 0o755)
	writeBin("codex", 0o755)
	writeBin("hermes", 0o755)
	writeBin("agy", 0o644) // not executable, must be skipped
	if err := os.Mkdir(filepath.Join(dir, "omp"), 0o755); err != nil {
		t.Fatal(err) // directory, must be skipped
	}

	got := detectAgentsInDirs([]string{dir}, "/bin/zsh")
	if len(got) != 3 {
		t.Fatalf("got %d agents (%+v), want 3", len(got), got)
	}
	if got[0].ID != "claude" || got[0].Name != "Claude Code" {
		t.Errorf("agent 0 = %+v, want claude", got[0])
	}
	qClaude, _ := PathWord("/bin/zsh", filepath.Join(dir, "claude"))
	wantClaude := []string{"/bin/zsh", "-lic", "exec " + qClaude}
	if !slices.Equal(got[0].Command, wantClaude) {
		t.Errorf("claude command = %v, want %v", got[0].Command, wantClaude)
	}
	if got[1].ID != "codex" || got[1].Name != "Codex" {
		t.Errorf("agent 1 = %+v, want codex", got[1])
	}
	if got[2].ID != "hermes" || got[2].Name != "Hermes" {
		t.Errorf("agent 2 = %+v, want hermes", got[2])
	}

	// Unknown shell falls back to the resolved binary path.
	gotOther := detectAgentsInDirs([]string{dir}, "/usr/bin/customsh")
	if len(gotOther) != 3 {
		t.Fatalf("got %d agents for custom shell, want 3", len(gotOther))
	}
	wantPath := []string{filepath.Join(dir, "claude")}
	if !slices.Equal(gotOther[0].Command, wantPath) {
		t.Errorf("custom shell command = %v, want %v", gotOther[0].Command, wantPath)
	}

	// POSIX and fish each quote special characters in resolved paths with their own rules.
	specialBin := "/opt/alice's tools/bin\\claude"
	gotPosix := agentCommand("/bin/zsh", "claude", specialBin)
	wantPosix := []string{"/bin/zsh", "-lic", `exec '/opt/alice'\''s tools/bin\claude'`}
	if !slices.Equal(gotPosix, wantPosix) {
		t.Errorf("posix command = %q, want %q", gotPosix, wantPosix)
	}
	gotFish := agentCommandWithArgs("/opt/homebrew/bin/fish", "claude", specialBin, []string{"-p", "hi"})
	wantFish := []string{"/opt/homebrew/bin/fish", "-lic", `exec '/opt/alice\'s tools/bin\\claude' $argv`, "--", "-p", "hi"}
	if !slices.Equal(gotFish, wantFish) {
		t.Errorf("fish command = %q, want %q", gotFish, wantFish)
	}
}

func TestAgentsListRPC(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	prevProbe := probeShellPathFunc
	probeShellPathFunc = func(string) string { return dir }
	t.Cleanup(func() {
		probeShellPathFunc = prevProbe
		ResetAgentsCacheForTest()
	})
	ResetAgentsCacheForTest()

	s, _ := testServer(t)
	c := pipe(s, "")
	t.Cleanup(func() { c.Close() })
	h, err := c.Hello()
	if err != nil || !h.Can(CapabilityAgents) {
		t.Fatalf("hello %v %v: missing %s", h.Capabilities, err, CapabilityAgents)
	}
	res, err := c.AgentsList()
	if err != nil {
		t.Fatalf("AgentsList: %v", err)
	}
	if !slices.ContainsFunc(res.Agents, func(a AgentInfo) bool { return a.ID == "claude" }) {
		t.Fatalf("AgentsList = %+v, want claude present", res.Agents)
	}
}

func TestResolvePaneCommand(t *testing.T) {
	binDir := t.TempDir()
	toolPath := filepath.Join(binDir, "myagent")
	if err := os.WriteFile(toolPath, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	workDir := t.TempDir()
	relPath := filepath.Join(workDir, "localtool")
	if err := os.WriteFile(relPath, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	prevProbe := probeShellPathFunc
	probeShellPathFunc = func(string) string { return binDir }
	t.Cleanup(func() { probeShellPathFunc = prevProbe })

	// 1. Bare command resolved via login shell PATH and wrapped with -lic exec.
	got, err := resolvePaneCommand([]string{"myagent", "--model", "acme/fast"}, workDir, t.TempDir(), "/bin/zsh")
	if err != nil {
		t.Fatalf("resolve bare command: %v", err)
	}
	qTool, _ := PathWord("/bin/zsh", toolPath)
	want := []string{"/bin/zsh", "-lic", "exec " + qTool + ` "$@"`, "--", "--model", "acme/fast"}
	if !slices.Equal(got, want) {
		t.Fatalf("bare command = %q, want %q", got, want)
	}

	// 2. Absolute path is also wrapped with login shell so user rc env loads.
	gotAbs, err := resolvePaneCommand([]string{toolPath, "--flag"}, workDir, t.TempDir(), "/bin/zsh")
	if err != nil {
		t.Fatalf("resolve abs command: %v", err)
	}
	wantAbs := []string{"/bin/zsh", "-lic", "exec " + qTool + ` "$@"`, "--", "--flag"}
	if !slices.Equal(gotAbs, wantAbs) {
		t.Fatalf("abs command = %q, want %q", gotAbs, wantAbs)
	}

	// 3. Relative path resolves against pane dir.
	gotRel, err := resolvePaneCommand([]string{"./localtool"}, workDir, t.TempDir(), "/bin/zsh")
	if err != nil {
		t.Fatalf("resolve rel command: %v", err)
	}
	qRel, _ := PathWord("/bin/zsh", relPath)
	wantRel := []string{"/bin/zsh", "-lic", "exec " + qRel}
	if !slices.Equal(gotRel, wantRel) {
		t.Fatalf("rel command = %q, want %q", gotRel, wantRel)
	}

	// 4. Existing shell invocations are never double-wrapped.
	shellCmd := []string{"/bin/sh", "-c", "sleep 30"}
	gotShell, err := resolvePaneCommand(shellCmd, workDir, t.TempDir(), "/bin/zsh")
	if err != nil || !slices.Equal(gotShell, shellCmd) {
		t.Fatalf("shell command = %q (err=%v), want %q", gotShell, err, shellCmd)
	}
	wrappedAgent := []string{"/bin/zsh", "-lic", "exec '/opt/bin/omp'"}
	gotWrapped, err := resolvePaneCommand(wrappedAgent, workDir, t.TempDir(), "/bin/zsh")
	if err != nil || !slices.Equal(gotWrapped, wrappedAgent) {
		t.Fatalf("wrapped command = %q (err=%v), want %q", gotWrapped, err, wrappedAgent)
	}

	// 5. Nonexistent bare or absolute commands return an explicit error.
	if _, err := resolvePaneCommand([]string{"definitely-not-a-real-binary-xyz"}, workDir, t.TempDir(), "/bin/zsh"); err == nil {
		t.Fatalf("expected error for nonexistent bare command")
	}
	if _, err := resolvePaneCommand([]string{filepath.Join(binDir, "missing")}, workDir, t.TempDir(), "/bin/zsh"); err == nil {
		t.Fatalf("expected error for nonexistent absolute path")
	}
}

func TestTabCreateAndSplitCommandLaunch(t *testing.T) {
	binDir := t.TempDir()
	okBin := filepath.Join(binDir, "fake-agent-ok")
	if err := os.WriteFile(okBin, []byte("#!/bin/sh\nsleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	failBin := filepath.Join(binDir, "fake-agent-fail")
	if err := os.WriteFile(failBin, []byte("#!/bin/sh\necho 'boom: missing api key' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	prevProbe := probeShellPathFunc
	probeShellPathFunc = func(string) string { return binDir }
	t.Cleanup(func() { probeShellPathFunc = prevProbe })
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ENV", "")

	s, _ := testServer(t)
	c := pipe(s, "")
	t.Cleanup(func() { c.Close() })

	// 1. Nonexistent command fails explicitly and leaves no tab or session.
	badRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: t.TempDir(), Command: []string{"no-such-cmd-xyz"}})
	if err != nil {
		t.Fatalf("tab.create RPC: %v", err)
	}
	if badRes.Code != "create_failed" || !strings.Contains(badRes.Error, "no-such-cmd-xyz") {
		t.Fatalf("nonexistent cmd = %+v, want create_failed", badRes)
	}
	if infos, err := c.List(); err != nil || len(infos) != 0 {
		t.Fatalf("sessions after nonexistent cmd = %+v (err=%v), want 0", infos, err)
	}

	// 2. Command that exits immediately non-zero fails explicitly and rolls back.
	failRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: t.TempDir(), Command: []string{"fake-agent-fail"}})
	if err != nil {
		t.Fatalf("tab.create failing cmd RPC: %v", err)
	}
	if failRes.Code != "create_failed" || !strings.Contains(failRes.Error, "exited immediately") || !strings.Contains(failRes.Error, "boom: missing api key") {
		t.Fatalf("failing cmd = %+v, want create_failed with exit reason", failRes)
	}
	if infos, err := c.List(); err != nil || len(infos) != 0 {
		t.Fatalf("sessions after failing cmd = %+v (err=%v), want 0", infos, err)
	}

	// 3. Bare command found via login shell PATH launches and persists in layout.
	okRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: t.TempDir(), Command: []string{"fake-agent-ok", "--model", "test/m1"}})
	if err != nil || okRes.Code != "" || okRes.New == "" {
		t.Fatalf("tab.create ok cmd = %+v (err=%v)", okRes, err)
	}
	raw, err := c.Layout()
	if err != nil {
		t.Fatalf("layout: %v", err)
	}
	st := layout.Parse(raw)
	if _, found := find(&st, "", okRes.New); !found {
		t.Fatalf("session %s missing from layout after tab.create", okRes.New)
	}

	// 4. pane.split with failing command fails explicitly and leaves layout untouched.
	splitFail, err := c.Command(LayoutCommand{Op: "pane.split", SID: okRes.New, Command: []string{"fake-agent-fail"}})
	if err != nil {
		t.Fatalf("pane.split failing cmd RPC: %v", err)
	}
	if splitFail.Code != "create_failed" {
		t.Fatalf("pane.split failing cmd = %+v, want create_failed", splitFail)
	}

	// 5. pane.split with bare command succeeds and persists in layout.
	splitOk, err := c.Command(LayoutCommand{Op: "pane.split", SID: okRes.New, Command: []string{"fake-agent-ok"}})
	if err != nil || splitOk.Code != "" || splitOk.New == "" {
		t.Fatalf("pane.split ok cmd = %+v (err=%v)", splitOk, err)
	}
	raw, err = c.Layout()
	if err != nil {
		t.Fatalf("layout after split: %v", err)
	}
	st = layout.Parse(raw)
	if _, found := find(&st, "", splitOk.New); !found {
		t.Fatalf("session %s missing from layout after pane.split", splitOk.New)
	}
}
