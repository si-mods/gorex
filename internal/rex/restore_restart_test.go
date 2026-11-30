package rex

import (
	"os"
	"path/filepath"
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
