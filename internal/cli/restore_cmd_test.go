package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

func TestCLIRestoreDryRun(t *testing.T) {
	c := startServer(t)

	s1, err := c.Create(rex.CreateOptions{Dir: os.TempDir(), Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := c.Create(rex.CreateOptions{Dir: os.TempDir(), Cols: 80, Rows: 24})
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
					{ID: "t1", Root: &layout.Node{SID: s1.ID, Dir: os.TempDir(), Prog: "omp", ResumeCommand: []string{"omp", "--resume", convID}}},
					{ID: "t2", Root: &layout.Node{SID: s2.ID, Dir: os.TempDir()}},
				},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := c.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	code, handled, out, errOut := runMain(t, "restore", "--dry-run", "--json")
	if !handled || code != ExitOK {
		t.Fatalf("gorex restore --dry-run: code=%d handled=%v err=%q out=%q", code, handled, errOut, out)
	}
	var res rex.RestoreResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("unmarshal restore output %q: %v", out, err)
	}
	if len(res.Panes) != 2 {
		t.Fatalf("panes = %+v, want 2", res.Panes)
	}
	if res.Panes[0].Agent != "omp" || res.Panes[0].Status != "resumed" || !strings.Contains(res.Panes[0].Command, convID) {
		t.Errorf("pane[0] = %+v", res.Panes[0])
	}
	if res.Panes[1].Status != "shell" {
		t.Errorf("pane[1] = %+v, want shell", res.Panes[1])
	}
}

func TestCLISnapshotAndRestoreImport(t *testing.T) {
	c := startServer(t)

	s1, err := c.Create(rex.CreateOptions{Dir: os.TempDir(), Cols: 80, Rows: 24})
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
						SID: s1.ID, Dir: os.TempDir(), Prog: "claude",
						ResumeCommand: []string{"claude", "--resume", convID},
						ResumeCwd:     os.TempDir(),
					},
				}},
			},
		}},
	}
	raw, _ := json.Marshal(st)
	if err := c.SetLayout(raw); err != nil {
		t.Fatal(err)
	}

	snapFile := filepath.Join(t.TempDir(), "snap.json")
	code, handled, _, errOut := runMain(t, "snapshot", snapFile)
	if !handled || code != ExitOK {
		t.Fatalf("gorex snapshot: code=%d err=%q", code, errOut)
	}
	snapBytes, err := os.ReadFile(snapFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc snapshotDoc
	if err := json.Unmarshal(snapBytes, &doc); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if doc.Version != 1 || len(doc.Panes) != 1 || doc.Panes[0].SID != s1.ID || len(doc.Panes[0].ResumeCommand) != 3 || doc.Panes[0].ResumeCommand[2] != convID {
		t.Fatalf("snapshot doc = %+v", doc)
	}

	// Importing into a non-empty target server must be refused with a reason.
	code, handled, _, errOut = runMain(t, "restore", "--snapshot", snapFile)
	if !handled || code == ExitOK || !strings.Contains(errOut, "refusing to import snapshot") {
		t.Fatalf("restore --snapshot on non-empty target: code=%d err=%q", code, errOut)
	}

	// Importing into a fresh empty server succeeds and recreates the pane.
	dstClient := startServer(t)

	code, handled, out, errOut := runMain(t, "restore", "--snapshot", snapFile, "--json")
	if !handled || code != ExitOK {
		t.Fatalf("restore --snapshot on empty target: code=%d err=%q out=%q", code, errOut, out)
	}
	afterRaw, err := dstClient.Layout()
	if err != nil {
		t.Fatal(err)
	}
	after := layout.Parse(afterRaw)
	if len(after.Sessions) != 1 || len(after.Sessions[0].Tabs) != 1 {
		t.Fatalf("imported layout = %s", afterRaw)
	}
	root := after.Sessions[0].Tabs[0].Root
	if root == nil || root.SID == "" || len(root.ResumeCommand) != 3 || root.ResumeCommand[2] != convID {
		t.Fatalf("imported pane = %+v", root)
	}
}
