package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

const snapshotVersion = 1

type snapshotDoc struct {
	Version int             `json:"version"`
	Layout  json.RawMessage `json:"layout"`
	Panes   []snapshotPane  `json:"panes"`
}

type snapshotPane struct {
	SID               string   `json:"sid"`
	Dir               string   `json:"dir,omitempty"`
	Prog              string   `json:"prog,omitempty"`
	Args              []string `json:"args,omitempty"`
	AgentSession      string   `json:"agentSession,omitempty"`
	AgentConfigDir    string   `json:"agentConfigDir,omitempty"`
	ResumeCommand     []string `json:"resumeCommand,omitempty"`
	ResumeCwd         string   `json:"resumeCwd,omitempty"`
	ResumeCwdExplicit bool     `json:"resumeCwdExplicit,omitempty"`
}

// snapshotCmd implements `gorex snapshot [FILE]` (docs/MOD-021-restore-agent-panes.md):
// exports {version, layout, panes} from the server's current layout without
// writing any new files into GOREX_DIR.
func snapshotCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("snapshot", errOut)
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(errOut, "gorex snapshot: usage: gorex snapshot [FILE]")
		return ExitUsage, true
	}
	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()

	raw, err := c.Layout()
	if err != nil {
		fmt.Fprintln(errOut, "gorex snapshot:", err)
		return codeFor(err), true
	}
	if len(raw) == 0 || !json.Valid(raw) {
		raw = json.RawMessage(`{}`)
	}
	st := layout.Parse(raw)
	panes := make([]snapshotPane, 0)
	for _, w := range st.Sessions {
		for _, t := range w.Tabs {
			for _, r := range t.Roots() {
				for _, n := range layout.Leaves(r) {
					if n.Host != "" || n.SID == "" {
						continue
					}
					panes = append(panes, snapshotPane{
						SID:               n.SID,
						Dir:               n.Dir,
						Prog:              n.Prog,
						Args:              n.Args,
						AgentSession:      n.AgentSession,
						AgentConfigDir:    n.AgentConfigDir,
						ResumeCommand:     n.ResumeCommand,
						ResumeCwd:         n.ResumeCwd,
						ResumeCwdExplicit: n.ResumeCwdExplicit,
					})
				}
			}
		}
	}
	doc := snapshotDoc{
		Version: snapshotVersion,
		Layout:  raw,
		Panes:   panes,
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		fmt.Fprintln(errOut, "gorex snapshot:", err)
		return ExitFailed, true
	}
	b = append(b, '\n')
	if fs.NArg() == 1 {
		if err := os.WriteFile(fs.Arg(0), b, 0o600); err != nil {
			fmt.Fprintln(errOut, "gorex snapshot:", err)
			return ExitFailed, true
		}
		return ExitOK, true
	}
	_, _ = out.Write(b)
	return ExitOK, true
}

// restoreCmd implements `gorex restore [--dry-run] [--pane ID] [--wait] [--snapshot FILE] [--json]`
// (docs/MOD-021-restore-agent-panes.md).
func restoreCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("restore", errOut)
	dryRun := fs.Bool("dry-run", false, "plan restore without typing into shells")
	pane := fs.String("pane", "", "restore only this pane/session ID")
	wait := fs.Bool("wait", false, "wait for agent verification on each pane")
	snapshot := fs.String("snapshot", "", "import layout snapshot FILE into an empty target")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(errOut, "gorex restore: unexpected arguments")
		return ExitUsage, true
	}
	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()

	h, err := c.Hello()
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return codeFor(err), true
	}
	if !h.Can(rex.CapabilityRestore) {
		fmt.Fprintln(errOut, "gorex restore: the running server does not support restore.run; update GoRex")
		return ExitFailed, true
	}

	if *snapshot != "" {
		if code := importSnapshot(c, *snapshot, *dryRun, errOut); code != ExitOK {
			return code, true
		}
		if *dryRun {
			if *asJSON {
				_ = WriteJSON(out, rex.RestoreResult{Panes: []rex.RestorePaneResult{}})
			} else {
				fmt.Fprintln(out, "snapshot valid; target is empty (dry-run)")
			}
			return ExitOK, true
		}
	}

	res, err := c.RestoreRun(rex.RestoreRequest{
		Pane:   *pane,
		DryRun: *dryRun,
		Wait:   *wait,
	})
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return codeFor(err), true
	}
	if res.Panes == nil {
		res.Panes = []rex.RestorePaneResult{}
	}
	if *asJSON {
		_ = WriteJSON(out, res)
		return ExitOK, true
	}
	for _, p := range res.Panes {
		if p.Detail != "" {
			fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", p.Pane, p.Status, p.Agent, p.Detail)
		} else if p.Agent != "" {
			fmt.Fprintf(out, "%s\t%s\t%s\n", p.Pane, p.Status, p.Agent)
		} else {
			fmt.Fprintf(out, "%s\t%s\n", p.Pane, p.Status)
		}
	}
	return ExitOK, true
}

func importSnapshot(c *rex.Client, path string, dryRun bool, errOut io.Writer) int {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return ExitFailed
	}
	var doc snapshotDoc
	if err := json.Unmarshal(b, &doc); err != nil || len(doc.Layout) == 0 || !json.Valid(doc.Layout) {
		fmt.Fprintln(errOut, "gorex restore: invalid snapshot file")
		return ExitUsage
	}
	// Refuse unless the target layout and running session list have zero sessions.
	curRaw, err := c.Layout()
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return codeFor(err)
	}
	cur := layout.Parse(curRaw)
	if layoutHasSessions(cur) {
		fmt.Fprintln(errOut, "gorex restore: refusing to import snapshot: target layout already has sessions")
		return ExitFailed
	}
	live, err := c.List()
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return codeFor(err)
	}
	for _, in := range live {
		if !in.Exited {
			fmt.Fprintln(errOut, "gorex restore: refusing to import snapshot: target server already has running sessions")
			return ExitFailed
		}
	}
	if dryRun {
		return ExitOK
	}

	// Layout is the sole source of truth on import. Recreate a shell session for
	// each local leaf pane, falling back missing directories to home.
	st := layout.Parse(doc.Layout)
	home, _ := os.UserHomeDir()
	for wi := range st.Sessions {
		for ti := range st.Sessions[wi].Tabs {
			for _, r := range st.Sessions[wi].Tabs[ti].Roots() {
				for _, n := range layout.Leaves(r) {
					if n.Host != "" || n.SID == "" {
						continue
					}
					dir := n.Dir
					if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
						dir = home
					}
					created, cerr := c.Create(rex.CreateOptions{
						Dir:  dir,
						Cols: n.Cols,
						Rows: n.Rows,
					})
					if cerr != nil {
						fmt.Fprintln(errOut, "gorex restore: creating session:", cerr)
						return ExitFailed
					}
					n.SID = created.ID
				}
			}
		}
	}
	encoded, err := json.Marshal(st)
	if err != nil {
		fmt.Fprintln(errOut, "gorex restore:", err)
		return ExitFailed
	}
	if err := c.SetLayout(encoded); err != nil {
		fmt.Fprintln(errOut, "gorex restore: applying snapshot layout:", err)
		return codeFor(err)
	}
	return ExitOK
}

func layoutHasSessions(st layout.Store) bool {
	for _, w := range st.Sessions {
		for _, t := range w.Tabs {
			for _, r := range t.Roots() {
				for _, n := range layout.Leaves(r) {
					if n.SID != "" {
						return true
					}
				}
			}
		}
	}
	return false
}
