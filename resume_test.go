package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

func disableAutoResume(t *testing.T) {
	t.Helper()
	prev := prefs.RestoreAgents
	off := false
	prefs.RestoreAgents = &off
	t.Cleanup(func() { prefs.RestoreAgents = prev })
}

// TestResumeCommand checks the quoting of the command a restored pane runs
// again, by the shell it types it into.
func TestResumeCommand(t *testing.T) {
	for _, c := range []struct {
		shell string
		prog  string
		args  []string
		want  string
		ok    bool
	}{
		{shell: "bash", args: []string{"claude"}, want: "claude", ok: true},
		{shell: "/bin/zsh", args: []string{"claude", "--model", "a b"}, want: `claude --model 'a b'`, ok: true},
		{shell: "bash", args: []string{"say", "it's"}, want: `say 'it'\''s'`, ok: true},
		{shell: "fish", args: []string{`a'b`, `c\d`}, want: `'a\'b' 'c\\d'`, ok: true},
		{shell: "pwsh", args: []string{"say", "it's"}, want: `say 'it''s'`, ok: true},
		{shell: "pwsh.exe", args: []string{"node", "x y"}, want: `node 'x y'`, ok: true},
		// A quoted program is a string to PowerShell; & runs it.
		{shell: `C:\Program Files\PowerShell\7\pwsh.exe`, args: []string{`C:\Users\u\.local\bin\claude.exe`, "--resume", "8d4ae62f"}, want: `& 'C:\Users\u\.local\bin\claude.exe' --resume 8d4ae62f`, ok: true},
		{shell: "powershell", args: []string{"my tool"}, want: `& 'my tool'`, ok: true},
		{shell: "cmd", args: []string{"node", "x y"}, want: `node "x y"`, ok: true},
		{shell: "cmd.exe", args: []string{"node", "100%"}, ok: false},
		{shell: "cmd.exe", args: []string{`node`, `a"b`}, ok: false},
		{shell: "nu", args: []string{"npm", "run", "dev"}, ok: false},
		{shell: "", args: []string{"npm"}, ok: false},
		// The program's name stands in for argv when the inspection found no
		// arguments, and no program at all gets no command.
		{shell: "bash", prog: "claude", want: "claude", ok: true},
		{shell: "bash", ok: false},
		// An empty argument stays one.
		{shell: "bash", args: []string{"printf", "", "x"}, want: `printf '' x`, ok: true},
		{shell: "cmd", args: []string{"printf", "", "x"}, want: `printf "" x`, ok: true},
	} {
		got, ok := resumeCommand(c.shell, c.prog, c.args)
		if ok != c.ok || got != c.want {
			t.Errorf("resumeCommand(%q, %q, %q) = %q, %v; want %q, %v", c.shell, c.prog, c.args, got, ok, c.want, c.ok)
		}
	}
}

// TestSnapshotSavesProgram checks that the layout keeps what ran in a pane,
// not the shell at its prompt, and nothing for a host's pane.
// TestAgentContinue checks the agents whose last conversation a restored
// pane continues, by the names their programs go by.
func TestAgentContinue(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"claude", "claude --continue"},
		{"Claude.exe", "claude --continue"},
		{"/opt/homebrew/bin/omp", "omp --continue"},
		{`C:\Users\u\.local\bin\claude.exe`, "claude --continue"},
		{"pi", "pi --continue"},
		{"codex", "codex resume --last"},
		{"node", ""},
		{"npx", ""},
		{"", ""},
	} {
		if got := continueCommand(c.name); got != c.want {
			t.Errorf("continueCommand(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSnapshotSavesProgram(t *testing.T) {
	a, _ := newTestApp(t)
	p := a.tab().Focus
	p.info.Program, p.info.Args, p.info.Idle = "claude", []string{"claude", "--resume"}, false
	p.info.AgentSession, p.info.AgentConfigDir = "5d454f1b", "/c"
	n := a.savedTab(a.tab()).Root
	if n.Prog != "claude" || len(n.Args) != 2 || n.Args[1] != "--resume" || n.AgentSession != "5d454f1b" || n.AgentConfigDir != "/c" {
		t.Errorf("saved %q %q %q %q", n.Prog, n.Args, n.AgentSession, n.AgentConfigDir)
	}
	p.info.Program, p.info.Args, p.info.Idle = testShell.path, nil, true
	if n := a.savedTab(a.tab()).Root; n.Prog != "" || n.Args != nil {
		t.Errorf("a shell at its prompt saved %q %q", n.Prog, n.Args)
	}
	p.info.Program, p.info.Args, p.info.Idle = "ssh", []string{"ssh", "box"}, false
	p.host = &hostConn{savedHost: savedHost{ID: "h"}}
	if n := a.savedTab(a.tab()).Root; n.Prog != "" {
		t.Errorf("a host's pane saved %q", n.Prog)
	}
}

// TestRestoreOffersRun checks that a pane whose session the server started
// again, as a shell, offers the command it ran, and that one click types it
// into the session.
func TestRestoreOffersRun(t *testing.T) {
	disableAutoResume(t)
	a, _ := newTestApp(t)
	in, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	l := layout.Layout{Tabs: []layout.Tab{{Root: &layout.Node{
		SID: in.ID, Dir: os.TempDir(), Prog: "claude", Args: []string{"claude", "-p"},
	}}}}
	b := &App{client: a.client}
	if !b.reconcile(l) {
		t.Fatal("nothing restored")
	}
	p := b.tab().panes()[0]
	if p.SID != in.ID {
		t.Fatalf("pane attached to %q, not %q", p.SID, in.ID)
	}
	if p.resume == nil || p.resume.cmd == "" {
		t.Fatalf("pane restored with no resume, or %+v", p.resume)
	}
	if p.resume.cont != "claude --continue" {
		t.Errorf("continue command %q", p.resume.cont)
	}
	tt := ui.NewTester(b.view, 1000, 620)
	waitFor(t, tt, "the strip of the last run", func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), locales.ResumeRun())
	})
	b.runResume(p, p.resume.cmd)
	if p.resume != nil {
		t.Error("the strip stays after running")
	}
	waitForThat(t, func() bool {
		for _, in := range infos(t, a.client) {
			if in.ID == p.SID {
				return !in.LastInput.IsZero()
			}
		}
		return false
	}, "the command to reach the session")
}

// infos reads the sessions of c.
func infos(t *testing.T, c *rex.Client) []rex.SessionInfo {
	t.Helper()
	ins, err := c.List()
	if err != nil {
		t.Fatal(err)
	}
	return ins
}

// TestForegroundProgramRecorded checks the inspection the strip rests on:
// a program running in a pane's session reaches the pane's info, and the
// layout keeps it.
func TestForegroundProgramRecorded(t *testing.T) {
	a, tt := newTestApp(t)
	p := a.tab().Focus
	waitFor(t, tt, "the shell", func() bool {
		return p.info.Idle && p.term != nil && strings.Contains(p.term.Text(), testShell.prompt)
	})
	if err := a.client.Input(p.SID, []byte(testShell.run+"\r")); err != nil {
		t.Fatal(err)
	}
	waitForThat(t, func() bool {
		for _, in := range infos(t, a.client) {
			if in.ID == p.SID {
				return !in.Idle && in.Program != ""
			}
		}
		return false
	}, "the program in the foreground")
	refresh(a)
	n := a.savedTab(a.tab()).Root
	if n.Prog == "" || len(n.Args) == 0 {
		t.Fatalf("the layout kept %q %q", n.Prog, n.Args)
	}
	if n.Prog != p.info.Program {
		t.Errorf("kept %q, the session runs %q", n.Prog, p.info.Program)
	}
}

// TestRestoreOffersRunOfResumedSession checks the session the server starts
// again after a reboot: the pane attaches to the new shell, and offers the
// program the layout saved, since that one ended with the run.
func TestRestoreOffersRunOfResumedSession(t *testing.T) {
	disableAutoResume(t)
	a, tt := newTestApp(t)
	p0 := a.tab().Focus
	waitFor(t, tt, "the shell", func() bool {
		return p0.term != nil && strings.Contains(p0.term.Text(), testShell.prompt)
	})
	refresh(a)
	if !p0.info.Idle {
		t.Fatalf("the shell is %+v", p0.info)
	}
	l := layout.Layout{Tabs: []layout.Tab{{Root: &layout.Node{
		SID: p0.SID, Dir: os.TempDir(), Prog: "claude", Args: []string{"claude"},
	}}}}
	b := &App{client: a.client}
	if !b.reconcile(l) {
		t.Fatal("nothing restored")
	}
	p := b.tab().panes()[0]
	if p.SID != p0.SID {
		t.Fatalf("pane attached to %q, not the session %q", p.SID, p0.SID)
	}
	if p.resume == nil || p.resume.cmd == "" {
		t.Fatalf("no strip on the resumed session, %+v", p.resume)
	}
}

// TestResumeHintSession checks that a restored Claude Code pane continues
// the conversation the layout kept, and the last one without it.
func TestResumeHintSession(t *testing.T) {
	const id = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	for _, c := range []struct {
		shell string
		node  savedNode
		want  string
	}{
		{"bash", savedNode{Prog: "claude", Args: []string{`C:\bin\claude.exe`}, AgentSession: id}, `'C:\bin\claude.exe' --resume ` + id},
		{"bash", savedNode{Prog: "claude", AgentSession: id}, "claude --resume " + id},
		{"bash", savedNode{Prog: "claude", AgentSession: id, AgentConfigDir: "/c"}, "CLAUDE_CONFIG_DIR=/c command claude --resume " + id},
		{"bash", savedNode{Prog: "claude"}, "claude --continue"},
		// A config dir cmd cannot take leaves the last conversation.
		{"cmd", savedNode{Prog: "claude", AgentSession: id, AgentConfigDir: "%x%"}, "claude --continue"},
		{"bash", savedNode{Prog: "codex", AgentSession: id}, "codex resume --last"},
		{"bash", savedNode{Prog: "agy"}, "agy --continue"},
		// The layout is a file anyone may write: what is no UUID is not typed.
		{"bash", savedNode{Prog: "claude", AgentSession: "x; touch pwned"}, "claude --continue"},
		{"pwsh", savedNode{Prog: "claude", AgentSession: "--add"}, "claude --continue"},
		{"pwsh", savedNode{Prog: "claude", Args: []string{`C:\Users\u\.local\bin\claude.exe`}, AgentSession: id, AgentConfigDir: `C:\Users\u\.claude-team`},
			`$env:CLAUDE_CONFIG_DIR='C:\Users\u\.claude-team'; & 'C:\Users\u\.local\bin\claude.exe' --resume ` + id},
		{"pwsh", savedNode{Prog: "claude", AgentSession: id, AgentConfigDir: "x’; Write-Output INJECTED; ’"},
			"$env:CLAUDE_CONFIG_DIR='x’’; Write-Output INJECTED; ’’'; & (Get-Command claude -CommandType Application | Select-Object -First 1) --resume " + id},
		{"bash", savedNode{Prog: "claude", AgentSession: id, AgentConfigDir: "x'; touch pwned; '"},
			`CLAUDE_CONFIG_DIR='x'\''; touch pwned; '\''' command claude --resume ` + id},
	} {
		h := resumeHintFor(c.shell, &c.node)
		if h == nil || h.cont != c.want {
			t.Errorf("resumeHintFor(%q, %+v) = %+v, want cont %q", c.shell, c.node, h, c.want)
		}
	}
}

// TestHelperWait is the stand-in programs of the tests run, a copy of this
// binary: it waits GOREX_HELPER_WAIT seconds, and is no test otherwise.
func TestHelperWait(t *testing.T) {
	if n, err := strconv.Atoi(os.Getenv("GOREX_HELPER_WAIT")); err == nil {
		time.Sleep(time.Duration(n) * time.Second)
	}
}

// TestClaudeSessionRecorded runs a stand-in for Claude Code, a copy of a
// program that waits named claude, with a config dir and the file Claude
// Code keeps there: the session server finds its conversation, the layout
// keeps it, and a pane restored from that layout resumes it.
func TestClaudeSessionRecorded(t *testing.T) {
	disableAutoResume(t)
	a, tt := newTestApp(t)
	p := a.tab().Focus
	waitFor(t, tt, "the shell", func() bool {
		return p.info.Idle && p.term != nil && strings.Contains(p.term.Text(), testShell.prompt)
	})
	bin, config := t.TempDir(), t.TempDir()
	// The stand-in is this test binary, which waits as TestHelperWait: a
	// copy of a system binary may not run on macOS.
	src, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fake, run := filepath.Join(bin, "claude"), ""
	if runtime.GOOS == "windows" {
		src, fake = filepath.Join(os.Getenv("SystemRoot"), "System32", "PING.EXE"), filepath.Join(bin, "claude.exe")
		run = `set "CLAUDE_CONFIG_DIR=` + config + `" && "` + fake + `" -n 30 127.0.0.1 >nul`
	} else {
		run = "GOREX_HELPER_WAIT=30 CLAUDE_CONFIG_DIR='" + config + "' '" + fake + "' -test.run='^TestHelperWait$'"
	}
	b, err := os.ReadFile(src)
	if err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(fake, b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.client.Input(p.SID, []byte(run+"\r")); err != nil {
		t.Fatal(err)
	}
	var fg int
	var cwd string
	waitForThat(t, func() bool {
		for _, in := range infos(t, a.client) {
			if in.ID == p.SID && in.Program == "claude" {
				fg, cwd = in.Foreground, in.Dir
				return true
			}
		}
		return false
	}, "claude in the foreground")
	// Ends the stand-in before its directory goes: Windows keeps a running
	// program's file.
	t.Cleanup(func() {
		if pr, err := os.FindProcess(fg); err == nil {
			pr.Kill()
		}
		for i := 0; i < 50 && os.Remove(fake) != nil; i++ {
			time.Sleep(20 * time.Millisecond)
		}
	})
	const id = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	os.MkdirAll(filepath.Join(config, "sessions"), 0o755)
	file := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":%q}`, fg, id, cwd)
	if err := os.WriteFile(filepath.Join(config, "sessions", fmt.Sprint(fg)+".json"), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForThat(t, func() bool {
		refresh(a)
		return p.info.AgentSession == id
	}, "the conversation in the session's info")
	// The server stamps the conversation on the layout, which a run after
	// a crash restores from.
	var n *layout.Node
	waitForThat(t, func() bool {
		s := savedWorkspaces(t, a.client)
		n = layout.Find(s.Sessions[0].Tabs[0].Root, p.SID)
		return n != nil && n.AgentSession == id && n.AgentConfigDir == config && n.Prog == "claude"
	}, "the conversation in the server's layout")
	// That run starts a shell in the pane's place, at its prompt.
	again, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	n.SID = again.ID
	r := &App{client: a.client}
	if !r.reconcile(layout.Layout{Tabs: []layout.Tab{{Root: n}}}) {
		t.Fatal("nothing restored")
	}
	h := r.tab().panes()[0].resume
	var exe string
	if len(n.Args) > 0 {
		exe = n.Args[0]
	}
	want, _ := rex.ClaudeResumeExe(testShell.path, exe, id, config)
	if h == nil || h.cont != want || !strings.Contains(want, id) {
		t.Errorf("restored with %+v, want continue %q", h, want)
	}
}

// TestResumeHintOmpQuoting checks that omp resumes by its recorded UUID and
// falls back to --continue when the id is missing or not a UUID, for both
// bash and pwsh quoting.
func TestResumeHintOmpQuoting(t *testing.T) {
	const id = "5d454f1b-0c2e-4b8a-9f00-0123456789ab"
	for _, c := range []struct {
		shell string
		node  savedNode
		want  string
	}{
		{"bash", savedNode{Prog: "omp", AgentSession: id}, "omp --resume " + id},
		{"pwsh", savedNode{Prog: "omp", AgentSession: id}, "omp --resume " + id},
		{`C:\Program Files\PowerShell\7\pwsh.exe`, savedNode{Prog: "omp.exe", AgentSession: id}, "omp --resume " + id},
		{"bash", savedNode{Prog: "omp"}, "omp --continue"},
		{"pwsh", savedNode{Prog: "omp"}, "omp --continue"},
		{"bash", savedNode{Prog: "omp", AgentSession: "x; touch pwned"}, "omp --continue"},
		{"pwsh", savedNode{Prog: "omp", AgentSession: "x; Write-Output INJECTED"}, "omp --continue"},
	} {
		h := resumeHintFor(c.shell, &c.node)
		if h == nil || h.cont != c.want {
			t.Errorf("resumeHintFor(%q, %+v) = %+v, want cont %q", c.shell, c.node, h, c.want)
		}
	}
}

// TestAutoResumeRestoredPane checks P1: a restored coding-agent pane types
// its resume command automatically without a click when restoreAgents is on
// (default), non-agent commands stay manual, and with restoreAgents: false
// nothing is typed.
func TestAutoResumeRestoredPane(t *testing.T) {
	prev := prefs.RestoreAgents
	prefs.RestoreAgents = nil // default true
	t.Cleanup(func() { prefs.RestoreAgents = prev })

	a, _ := newTestApp(t)
	agentSess, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	nonAgentSess, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	disabledSess, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	st := layout.Store{
		Version: layout.Version,
		Windows: []string{"w1"},
		Sessions: []layout.Workspace{{
			ID:   "w1",
			Name: layout.NoProjectName,
			Layout: layout.Layout{
				Tabs: []layout.Tab{
					{ID: "t1", Root: &layout.Node{SID: agentSess.ID, Dir: os.TempDir(), Prog: "claude", Args: []string{"claude"}}},
					{ID: "t2", Root: &layout.Node{SID: nonAgentSess.ID, Dir: os.TempDir(), Prog: "vim", Args: []string{"vim", "a.go"}}},
					{ID: "t3", Root: &layout.Node{SID: disabledSess.ID, Dir: os.TempDir(), Prog: "claude", Args: []string{"claude"}}},
				},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := a.client.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	// Default restoreAgents=true: agent pane types without a click; vim stays manual.
	b := &App{client: a.client}
	if !b.reconcile(layout.Layout{Tabs: st.Sessions[0].Tabs[:2]}) {
		t.Fatal("nothing restored")
	}
	waitForThat(t, func() bool {
		for _, in := range infos(t, a.client) {
			if in.ID == agentSess.ID {
				return !in.LastInput.IsZero()
			}
		}
		return false
	}, "the auto-resume command to reach the agent session")
	if b.tabs[1].panes()[0].resume == nil {
		t.Error("non-agent pane auto-ran instead of staying manual")
	}

	// With restoreAgents: false, nothing is typed into the agent session.
	off := false
	prefs.RestoreAgents = &off
	cApp := &App{client: a.client}
	if !cApp.reconcile(layout.Layout{Tabs: st.Sessions[0].Tabs[2:]}) {
		t.Fatal("nothing restored with restoreAgents=false")
	}
	time.Sleep(400 * time.Millisecond)
	if cApp.tab().panes()[0].resume == nil {
		t.Error("strip disappeared with restoreAgents=false")
	}
	for _, in := range infos(t, a.client) {
		if in.ID == disabledSess.ID && !in.LastInput.IsZero() {
			t.Errorf("command was typed with restoreAgents=false: lastInput=%v", in.LastInput)
		}
	}
}

// TestAutoResumeFailedShowsLastLine checks P3: when an automatically resumed
// fake agent exits with an error message, the strip stays visible and shows
// "did not resume: <line>".
func TestAutoResumeFailedShowsLastLine(t *testing.T) {
	prev := prefs.RestoreAgents
	prefs.RestoreAgents = nil // default true
	t.Cleanup(func() { prefs.RestoreAgents = prev })

	a, _ := newTestApp(t)
	binDir := t.TempDir()
	var fakeFail string
	if runtime.GOOS == "windows" {
		fakeFail = filepath.Join(binDir, "claude-fail.cmd")
		if err := os.WriteFile(fakeFail, []byte("@echo off\r\necho auth token expired\r\nexit /b 1\r\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		fakeFail = filepath.Join(binDir, "claude-fail")
		if err := os.WriteFile(fakeFail, []byte("#!/bin/sh\necho 'auth token expired'\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	in, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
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
				Tabs: []layout.Tab{{
					ID: "t1",
					Root: &layout.Node{
						SID: in.ID, Dir: os.TempDir(), Prog: "claude",
						Args: []string{fakeFail}, AgentSession: convID,
					},
				}},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := a.client.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	b := &App{client: a.client}
	if !b.reconcile(st.Sessions[0].Layout) {
		t.Fatal("nothing restored")
	}
	tt := ui.NewTester(b.view, 1000, 620)
	waitFor(t, tt, "did not resume strip with error line", func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "did not resume: auth token expired")
	})
}

func TestResumeHintOSC7577(t *testing.T) {
	dir := t.TempDir()
	h := resumeHintFor("/bin/zsh", &savedNode{
		Dir:           dir,
		ResumeCommand: []string{"nvim", "-S", "/tmp/\u202esess.vim"},
	})
	if h == nil {
		t.Fatal("expected resumeHint for OSC 7577 node")
	}
	if strings.ContainsRune(h.cmd, '\u202e') {
		t.Errorf("display command kept BiDi override: %q", h.cmd)
	}
	if !strings.Contains(h.cont, "env -- nvim -S ") {
		t.Errorf("cont = %q, want env -- nvim -S ...", h.cont)
	}

	// Missing explicit cwd must not offer a stale resume hint.
	missing := resumeHintFor("/bin/zsh", &savedNode{
		Dir:               dir,
		ResumeCommand:     []string{"lazygit"},
		ResumeCwd:         filepath.Join(dir, "gone"),
		ResumeCwdExplicit: true,
	})
	if missing != nil {
		t.Fatalf("expected nil hint for missing explicit cwd, got %+v", missing)
	}
}
