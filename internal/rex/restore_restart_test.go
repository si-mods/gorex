package rex

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gorex/internal/layout"
)

// TestRestartPreservesNoProjectWorkspace checks that a layout containing a
// project-less workspace (Dir == "") and one pane survives a server restart
// with its workspace, tab, and live session restored.
func TestRestartPreservesNoProjectWorkspace(t *testing.T) {
	dir, err := os.MkdirTemp("", "rex-p6-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)

	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Hello()
	if err != nil {
		c.Close()
		t.Fatal(err)
	}
	projDir := filepath.Join(dir, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		c.Close()
		t.Fatal(err)
	}
	// Create a project-less tab first (creates the NoProject workspace), then a project.
	noProjRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: dir})
	if err != nil || noProjRes.Code != "" {
		c.Close()
		t.Fatalf("tab.create no-project: %+v %v", noProjRes, err)
	}
	projRes, err := c.Command(LayoutCommand{Op: "project.create", Dir: projDir, Name: "proj"})
	if err != nil || projRes.Code != "" {
		c.Close()
		t.Fatalf("project.create: %+v %v", projRes, err)
	}
	beforeRaw, err := c.Layout()
	if err != nil {
		c.Close()
		t.Fatal(err)
	}
	before := layout.Parse(beforeRaw)
	npBefore := before.NoProject()
	if npBefore == nil || len(npBefore.Tabs) != 1 {
		c.Close()
		t.Fatalf("before restart: want NoProject with 1 tab, got %s", beforeRaw)
	}
	npID := npBefore.ID
	npTabID := npBefore.Tabs[0].ID
	npSID := noProjRes.New

	next, err := c.Restart(h.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()

	// Wait for the restored session of the project-less pane to come back live.
	deadline := time.Now().Add(10 * time.Second)
	for {
		infos, err := next.List()
		if err == nil {
			found := false
			for _, in := range infos {
				if in.ID == npSID && !in.Exited {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for restored session %s", npSID)
		}
		time.Sleep(50 * time.Millisecond)
	}

	afterRaw, err := next.Layout()
	if err != nil {
		t.Fatal(err)
	}
	after := layout.Parse(afterRaw)
	if len(after.Sessions) != len(before.Sessions) {
		t.Fatalf("workspaces after restart = %d, want %d; layout = %s", len(after.Sessions), len(before.Sessions), afterRaw)
	}
	npAfter := after.NoProject()
	if npAfter == nil {
		t.Fatalf("NoProject workspace lost after restart: %s", afterRaw)
	}
	if npAfter.ID != npID || len(npAfter.Tabs) != 1 || npAfter.Tabs[0].ID != npTabID {
		t.Fatalf("NoProject workspace mismatch after restart: got %+v, want id=%s tab=%s", npAfter, npID, npTabID)
	}
	if n := layout.Find(npAfter.Tabs[0].Root, npSID); n == nil {
		t.Fatalf("pane %s missing from NoProject tab after restart: %s", npSID, afterRaw)
	}
}

// TestRestoreOSC7577AcrossRestart verifies end-to-end OSC 7577 persistence and
// resumption across a real server restart: a program emits a signed OSC 7577
// report with an explicit cwd and shell-metacharacter arguments, the server
// restarts, and restore.run resumes the program verbatim in the reported cwd.
func TestRestoreOSC7577AcrossRestart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX sh helper script")
	}
	origPrompt, origSettle, origVerify, origGrace := restorePromptTimeout, restorePromptSettle, restoreVerifyTimeout, restoreNoSessionGrace
	restorePromptTimeout = 4 * time.Second
	restorePromptSettle = 100 * time.Millisecond
	restoreVerifyTimeout = 4 * time.Second
	restoreNoSessionGrace = 400 * time.Millisecond
	defer func() {
		restorePromptTimeout, restorePromptSettle, restoreVerifyTimeout, restoreNoSessionGrace = origPrompt, origSettle, origVerify, origGrace
	}()

	dir, err := os.MkdirTemp("", "rex-osc7577-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)

	workDir := filepath.Join(dir, "project")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(dir, "resumed.txt")
	fakeProg := filepath.Join(dir, "fake-prog")
	script := "#!/bin/sh\nprintf 'CWD=%s\\nARG1=%s\\nARG2=%s\\n' \"$PWD\" \"$1\" \"$2\" > '" + outFile + "'\nsleep 30\n"
	if err := os.WriteFile(fakeProg, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Hello()
	if err != nil {
		c.Close()
		t.Fatal(err)
	}
	tabRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: dir})
	if err != nil || tabRes.Code != "" {
		c.Close()
		t.Fatalf("tab.create: %+v %v", tabRes, err)
	}
	sid := tabRes.New

	// Write a tiny helper script that models a real program emitting OSC 7577
	// for its own PID and staying alive in the foreground.
	arg1 := "--session"
	arg2 := "$(echo PWNED); literal"
	argvEnc := strings.Join([]string{
		base64.StdEncoding.EncodeToString([]byte(fakeProg)),
		base64.StdEncoding.EncodeToString([]byte(arg1)),
		base64.StdEncoding.EncodeToString([]byte(arg2)),
	}, ",")
	cwdEnc := base64.StdEncoding.EncodeToString([]byte(workDir))
	emitScript := filepath.Join(dir, "emit.sh")
	emitBody := "#!/bin/sh\n" +
		"body=\"pid=$$:time=$(date +%s):argv=" + argvEnc + ":cwd=" + cwdEnc + "\"\n" +
		"mac=$(printf '%s:%s' \"$body\" \"$OSC7577_TOKEN\" | { sha256sum 2>/dev/null || shasum -a 256; } | awk '{print $1}')\n" +
		"printf '\\033]7577;%s:mac=%s\\007' \"$body\" \"$mac\"\n" +
		"sleep 30\n"
	if err := os.WriteFile(emitScript, []byte(emitBody), 0o755); err != nil {
		c.Close()
		t.Fatal(err)
	}
	// Wait for the shell to become idle before typing.
	readyDeadline := time.Now().Add(5 * time.Second)
	for {
		infos, err := c.List()
		if err == nil {
			ready := false
			for _, in := range infos {
				if in.ID == sid && in.Idle && in.Output > 0 {
					ready = true
					break
				}
			}
			if ready {
				break
			}
		}
		if time.Now().After(readyDeadline) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err := c.InputHuman(sid, []byte(emitScript+"\r")); err != nil {
		c.Close()
		t.Fatal(err)
	}

	// Wait until the server has accepted the OSC 7577 record.
	deadline := time.Now().Add(5 * time.Second)
	for {
		infos, err := c.List()
		if err == nil {
			got := false
			for _, in := range infos {
				if in.ID == sid && len(in.Resume) == 1 && len(in.Resume[0].Command) == 3 {
					got = true
					break
				}
			}
			if got {
				break
			}
		}
		if time.Now().After(deadline) {
			c.Close()
			t.Fatalf("timed out waiting for OSC 7577 record on session %s", sid)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Restart the server; shutdown flushes layout.json with ResumeCommand.
	next, err := c.Restart(h.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()

	// Wait for the restored session to come back live.
	deadline = time.Now().Add(10 * time.Second)
	for {
		infos, err := next.List()
		if err == nil {
			live := false
			for _, in := range infos {
				if in.ID == sid && !in.Exited {
					live = true
					break
				}
			}
			if live {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for restored session %s", sid)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Confirm layout persisted the OSC 7577 record.
	afterRaw, err := next.Layout()
	if err != nil {
		t.Fatal(err)
	}
	after := layout.Parse(afterRaw)
	var node *layout.Node
	for _, w := range after.Sessions {
		for _, tab := range w.Tabs {
			if found := layout.Find(tab.Root, sid); found != nil {
				node = found
			}
		}
	}
	if node == nil || len(node.ResumeCommand) != 3 || node.ResumeCommand[0] != fakeProg || node.ResumeCommand[2] != arg2 || !node.ResumeCwdExplicit {
		t.Fatalf("persisted node = %+v, want ResumeCommand=[%s %s %s] explicit cwd", node, fakeProg, arg1, arg2)
	}

	// Run restore.run and confirm fake-prog executed in workDir with literal args.
	res, err := next.RestoreRun(RestoreRequest{Pane: sid, Wait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Panes) != 1 || res.Panes[0].Status != "resumed" {
		t.Fatalf("restore.run = %+v, want status=resumed", res.Panes)
	}
	gotBytes, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("resumed program did not write output: %v", err)
	}
	gotOut := string(gotBytes)
	realWorkDir, _ := filepath.EvalSymlinks(workDir)
	if !strings.Contains(gotOut, "CWD="+workDir) && (realWorkDir == "" || !strings.Contains(gotOut, "CWD="+realWorkDir)) {
		t.Errorf("resumed cwd mismatch: %q (want %q)", gotOut, workDir)
	}
	if !strings.Contains(gotOut, "ARG1="+arg1+"\n") || !strings.Contains(gotOut, "ARG2="+arg2+"\n") {
		t.Errorf("resumed args mismatch (possible shell expansion): %q", gotOut)
	}
}

// TestShutdownFlushesLayoutWithNoProjectWorkspace reproduces a stale
// layout.json on disk (as after a transient rename failure on Windows) while
// the running server holds a newer layout with a project-less workspace: on
// restart, shutdown must flush the authoritative in-memory layout so the
// project-less workspace, its tab, and its pane are not lost.
func TestShutdownFlushesLayoutWithNoProjectWorkspace(t *testing.T) {
	dir, err := os.MkdirTemp("", "rex-p6-flush-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)

	c, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	h, err := c.Hello()
	if err != nil {
		c.Close()
		t.Fatal(err)
	}
	projDir := filepath.Join(dir, "proj")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		c.Close()
		t.Fatal(err)
	}
	if res, err := c.Command(LayoutCommand{Op: "project.create", Dir: projDir, Name: "proj"}); err != nil || res.Code != "" {
		c.Close()
		t.Fatalf("project.create: %+v %v", res, err)
	}
	// Snapshot the 1-workspace layout.json before adding the project-less tab.
	staleLayout, err := os.ReadFile(filepath.Join(dir, "layout.json"))
	if err != nil {
		c.Close()
		t.Fatal(err)
	}
	noProjRes, err := c.Command(LayoutCommand{Op: "tab.create", Dir: dir})
	if err != nil || noProjRes.Code != "" {
		c.Close()
		t.Fatalf("tab.create no-project: %+v %v", noProjRes, err)
	}
	if moveRes, err := c.Command(LayoutCommand{Op: "project.move", Tab: noProjRes.Tab, ToSpace: ""}); err != nil || moveRes.Code != "" {
		c.Close()
		t.Fatalf("project.move to no-project: %+v %v", moveRes, err)
	}
	npSID := noProjRes.New
	// Simulate a missed layout.json rename by reverting the file on disk to
	// the earlier 1-workspace layout while the server still holds 2 workspaces.
	if err := os.WriteFile(filepath.Join(dir, "layout.json"), staleLayout, 0o600); err != nil {
		c.Close()
		t.Fatal(err)
	}

	next, err := c.Restart(h.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		next.Shutdown()
		next.Close()
	}()

	afterRaw, err := next.Layout()
	if err != nil {
		t.Fatal(err)
	}
	after := layout.Parse(afterRaw)
	if len(after.Sessions) != 2 {
		t.Fatalf("workspaces after restart = %d, want 2; layout = %s", len(after.Sessions), afterRaw)
	}
	npAfter := after.NoProject()
	if npAfter == nil || len(npAfter.Tabs) != 1 || layout.Find(npAfter.Tabs[0].Root, npSID) == nil {
		t.Fatalf("NoProject workspace or pane %s lost after restart: %s", npSID, afterRaw)
	}
}
