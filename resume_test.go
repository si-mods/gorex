package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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

// TestSnapshotSavesProgram checks that savedTab keeps the foreground program
// name (for sidebar icons) and the chosen OSC 7577 resume record, not the
// shell at its prompt, and nothing for a remote host's pane.
func TestSnapshotSavesProgram(t *testing.T) {
	a, _ := newTestApp(t)
	p := a.tab().Focus
	p.info.Program, p.info.Idle = "nvim", false
	p.info.Resume = []rex.ProgramResumeRecord{{
		PID: 42, Program: "nvim", Cwd: "/work", CwdExplicit: true, Chosen: true,
		Command: []string{"nvim", "-S", "/state/s.vim"},
	}}
	n := a.savedTab(a.tab()).Root
	if n.Prog != "nvim" || len(n.ResumeCommand) != 3 || n.ResumeCommand[2] != "/state/s.vim" || n.ResumeCwd != "/work" || !n.ResumeCwdExplicit {
		t.Errorf("saved %+v", n)
	}
	p.info.Program, p.info.Idle, p.info.Resume = testShell.path, true, nil
	if n := a.savedTab(a.tab()).Root; n.Prog != "" || len(n.ResumeCommand) != 0 {
		t.Errorf("a shell at its prompt saved %+v", n)
	}
	p.info.Program, p.info.Idle = "ssh", false
	p.host = &hostConn{savedHost: savedHost{ID: "h"}}
	if n := a.savedTab(a.tab()).Root; n.Prog != "" || len(n.ResumeCommand) != 0 {
		t.Errorf("a host's pane saved %+v", n)
	}
}

// TestRestoreOffersRun checks that a pane whose session the server started
// again, as a shell, offers the OSC 7577 command its program reported, and
// that one click types it into the session.
func TestRestoreOffersRun(t *testing.T) {
	disableAutoResume(t)
	a, _ := newTestApp(t)
	in, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	l := layout.Layout{Tabs: []layout.Tab{{Root: &layout.Node{
		SID: in.ID, Dir: os.TempDir(), Prog: "nvim", ResumeCommand: []string{"nvim", "-S", "/tmp/s.vim"},
	}}}}
	b := &App{client: a.client}
	if !b.reconcile(l) {
		t.Fatal("nothing restored")
	}
	p := b.tab().panes()[0]
	if p.SID != in.ID {
		t.Fatalf("pane attached to %q, not %q", p.SID, in.ID)
	}
	if p.resume == nil || p.resume.cmd == "" || p.resume.exec == "" {
		t.Fatalf("pane restored with no resume, or %+v", p.resume)
	}
	tt := ui.NewTester(b.view, 1000, 620)
	waitFor(t, tt, "the strip of the last run", func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), locales.ResumeRun())
	})
	b.runResume(p, p.resume.exec)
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

// TestForegroundProgramRecorded checks that a program running in a pane's
// session reaches the pane's info and savedTab records its Prog.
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
	if n.Prog == "" {
		t.Fatalf("the layout kept empty Prog")
	}
	if n.Prog != p.info.Program {
		t.Errorf("kept %q, the session runs %q", n.Prog, p.info.Program)
	}
}

// TestRestoreOffersRunOfResumedSession checks the session the server starts
// again after a reboot: the pane attaches to the new shell, and offers the
// OSC 7577 resume command the layout saved.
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
		SID: p0.SID, Dir: os.TempDir(), Prog: "claude", ResumeCommand: []string{"claude", "--resume", "abc"},
	}}}}
	b := &App{client: a.client}
	if !b.reconcile(l) {
		t.Fatal("nothing restored")
	}
	p := b.tab().panes()[0]
	if p.SID != p0.SID {
		t.Fatalf("pane attached to %q, not the session %q", p.SID, p0.SID)
	}
	if p.resume == nil || p.resume.cmd == "" || p.resume.exec == "" {
		t.Fatalf("no strip on the resumed session, %+v", p.resume)
	}
}

// TestAutoResumeRestoredPane checks that a restored pane with an OSC 7577
// command types its resume command automatically when restoreAgents is on
// (default), panes without OSC 7577 get no resume strip, and with
// restoreAgents: false nothing is typed.
func TestAutoResumeRestoredPane(t *testing.T) {
	prev := prefs.RestoreAgents
	prefs.RestoreAgents = nil // default true
	t.Cleanup(func() { prefs.RestoreAgents = prev })

	a, _ := newTestApp(t)
	oscSess, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	plainSess, err := a.client.Create(rex.CreateOptions{Command: []string{testShell.path}, Dir: os.TempDir()})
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
					{ID: "t1", Root: &layout.Node{SID: oscSess.ID, Dir: os.TempDir(), Prog: "claude", ResumeCommand: []string{"claude", "--resume", "abc"}}},
					{ID: "t2", Root: &layout.Node{SID: plainSess.ID, Dir: os.TempDir(), Prog: "vim"}},
					{ID: "t3", Root: &layout.Node{SID: disabledSess.ID, Dir: os.TempDir(), Prog: "claude", ResumeCommand: []string{"claude", "--resume", "abc"}}},
				},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := a.client.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	// Default restoreAgents=true: OSC 7577 pane types without a click; pane without OSC 7577 stays plain.
	b := &App{client: a.client}
	if !b.reconcile(layout.Layout{Tabs: st.Sessions[0].Tabs[:2]}) {
		t.Fatal("nothing restored")
	}
	waitForThat(t, func() bool {
		for _, in := range infos(t, a.client) {
			if in.ID == oscSess.ID {
				return !in.LastInput.IsZero()
			}
		}
		return false
	}, "the auto-resume command to reach the OSC 7577 session")
	if b.tabs[1].panes()[0].resume != nil {
		t.Errorf("pane without OSC 7577 got unexpected resume strip: %+v", b.tabs[1].panes()[0].resume)
	}

	// With restoreAgents: false, nothing is typed into the OSC 7577 session.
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

// TestAutoResumeFailedShowsLastLine checks that when an automatically resumed
// OSC 7577 command exits with an error message, the strip stays visible and
// shows "did not resume: <line>".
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
						ResumeCommand: []string{fakeFail},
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
	if !strings.Contains(h.exec, "env -- nvim -S ") {
		t.Errorf("exec = %q, want env -- nvim -S ...", h.exec)
	}

	// Non-OSC-7577 node returns nil even for known coding agent names.
	if legacy := resumeHintFor("/bin/zsh", &savedNode{Dir: dir, Prog: "claude"}); legacy != nil {
		t.Fatalf("expected nil hint for non-OSC-7577 node, got %+v", legacy)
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
