package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

var errNoActiveProject = errors.New("no active project")

// tabCmd dispatches `gorex tab`, which opens a plain tab in a project and
// lists the tabs a caller can target.
func tabCmd(args []string, out, errOut io.Writer) (int, bool) {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "gorex tab: use `gorex [-S HOST] tab new|list`")
		return ExitUsage, true
	}
	switch args[0] {
	case "new", "create":
		return tabNewCmd(args[1:], out, errOut)
	case "ls", "list":
		return tabListCmd(args[1:], out, errOut)
	case "-h", "--help", "help":
		fmt.Fprint(out, `gorex tab — open and list project tabs

Usage:
  gorex [-S HOST] tab new [--project PROJECT] [--dir DIR] [--name LABEL] [--agent NAME] [--idempotency-key KEY] [--label KEY=VALUE]... [--json] [-- COMMAND...]
  gorex [-S HOST] tab list [--project PROJECT] [--json]

Without --project, tab new uses the project of GOREX_SESSION, else the
project an open window shows, and exits 3 with the project list when there
is none. Unlike `+"`gorex new`"+`, it never guesses among projects.
`)
		return ExitOK, true
	default:
		fmt.Fprintf(errOut, "gorex tab: unknown subcommand %q (use new or list)\n", args[0])
		return ExitUsage, true
	}
}

// createProjectTab makes one tab with one pane in project, running command
// when one is given. It is the placement a delegated turn uses, `tab.create`
// in the project's space, so the pane is a real tab of the project, never an
// orphan session.
func createProjectTab(c *rex.Client, proj *layout.Workspace, dir, name, agent, idempotencyKey string, labels map[string]string, command []string) (rex.LayoutCommand, error) {
	return c.Command(rex.LayoutCommand{
		Op:             "tab.create",
		Space:          proj.ID,
		Dir:            dir,
		Name:           name,
		Command:        command,
		CreatedBy:      rex.ActorCLI,
		Agent:          agent,
		ParentSession:  callerParentSession(""),
		IdempotencyKey: idempotencyKey,
		Labels:         labels,
	})
}

// activeProject is the project `tab new` places in when --project is not
// given: the caller's own GOREX_SESSION project, else the project an open
// window shows. It picks no other project, so a caller with no context gets
// the list instead of a tab in the wrong one.
func activeProject(st *layout.Store) (*layout.Workspace, error) {
	projects := projectsOf(st)
	if len(projects) == 0 {
		return nil, errNoAvailableProject
	}
	if sid := currentLocalSession(); sid != "" {
		for _, w := range projects {
			if workspaceHasSID(w, sid) {
				return w, nil
			}
		}
	}
	for _, id := range st.Windows {
		if w := st.Space(id); w != nil && w.Dir != "" {
			return w, nil
		}
	}
	names := make([]string, len(projects))
	for i, w := range projects {
		names[i] = w.Name
	}
	return nil, fmt.Errorf("%w; pass --project with one of: %s", errNoActiveProject, strings.Join(names, ", "))
}

type tabNewJSON struct {
	Session   string `json:"session"`
	Project   string `json:"project,omitempty"`
	ProjectID string `json:"projectId,omitempty"`
	Tab       string `json:"tab"`
	Name      string `json:"name,omitempty"`
}

func tabNewCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("tab new", errOut)
	project := fs.String("project", "", "project name or ID (defaults to the active project)")
	dir := fs.String("dir", "", "directory to start in (defaults to the project's folder)")
	name := fs.String("name", "", "tab label")
	agent := fs.String("agent", rex.ActorCLI, "agent label for the tab badge")
	idemKey := fs.String("idempotency-key", "", "idempotency key (deduplicates retries within 5 minutes)")
	var labelPairs stringList
	fs.Var(&labelPairs, "label", "attach KEY=VALUE label to the session (repeatable)")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	labels, err := parseLabelMap(labelPairs)
	if err != nil {
		fmt.Fprintln(errOut, "gorex tab new:", err)
		return ExitUsage, true
	}
	if code, stop := guardEphemeral(errOut); stop {
		return code, true
	}
	projectSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "project" {
			projectSet = true
		}
	})
	if projectSet && strings.TrimSpace(*project) == "" {
		fmt.Fprintln(errOut, "gorex tab new: --project requires a project name or ID")
		return ExitUsage, true
	}
	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()
	raw, err := c.Layout()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return codeFor(err), true
	}
	st := layout.Parse(raw)
	var proj *layout.Workspace
	if projectSet {
		proj, err = resolveProject(&st, *project, serverTarget == "")
	} else {
		proj, err = activeProject(&st)
	}
	if err != nil {
		fmt.Fprintln(errOut, "gorex tab new:", err)
		return codeFor(err), true
	}
	res, err := createProjectTab(c, proj, localDir(*dir), *name, *agent, *idemKey, labels, fs.Args())
	if err != nil {
		fmt.Fprintln(errOut, err)
		return codeFor(err), true
	}
	if res.Code != "" {
		fmt.Fprintf(errOut, "gorex: %s: %s\n", res.Code, res.Error)
		return codeForResult(res), true
	}
	tabName, projectName := layout.Label(*name), proj.Name
	if raw, err := c.Layout(); err == nil {
		st := layout.Parse(raw)
		if t, w := findTab(&st, res.Tab); t != nil {
			tabName = t.Name
			if w != nil {
				projectName = w.Name
			}
		}
	}
	if *asJSON {
		WriteJSON(out, tabNewJSON{
			Session:   res.New,
			Project:   projectName,
			ProjectID: proj.ID,
			Tab:       res.Tab,
			Name:      tabName,
		})
		return ExitOK, true
	}
	fmt.Fprintln(out, res.New)
	return ExitOK, true
}

// findTab is the tab of id and the workspace that holds it.
func findTab(st *layout.Store, id string) (*layout.Tab, *layout.Workspace) {
	for i := range st.Sessions {
		w := &st.Sessions[i]
		for j := range w.Tabs {
			if w.Tabs[j].ID == id {
				return &w.Tabs[j], w
			}
		}
	}
	return nil, nil
}

type tabJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name,omitempty"`
	Project   string   `json:"project"`
	ProjectID string   `json:"projectId"`
	Sessions  []string `json:"sessions"`
}

func tabListCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("tab list", errOut)
	project := fs.String("project", "", "project name or ID (defaults to every project)")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintln(errOut, "gorex tab list: unexpected arguments")
		return ExitUsage, true
	}
	projectSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "project" {
			projectSet = true
		}
	})
	if projectSet && strings.TrimSpace(*project) == "" {
		fmt.Fprintln(errOut, "gorex tab list: --project requires a project name or ID")
		return ExitUsage, true
	}
	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()
	raw, err := c.Layout()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return codeFor(err), true
	}
	st := layout.Parse(raw)
	var workspaces []*layout.Workspace
	if projectSet {
		w, err := resolveProject(&st, *project, serverTarget == "")
		if err != nil {
			fmt.Fprintln(errOut, "gorex tab list:", err)
			return codeFor(err), true
		}
		workspaces = []*layout.Workspace{w}
	} else {
		// Every tab is a target a caller can pick, projectless ones too.
		for i := range st.Sessions {
			workspaces = append(workspaces, &st.Sessions[i])
		}
	}
	list := make([]tabJSON, 0)
	for _, w := range workspaces {
		for _, t := range w.Tabs {
			sids := []string{}
			for _, r := range t.Roots() {
				for _, l := range layout.Leaves(r) {
					if l.SID != "" {
						sids = append(sids, l.SID)
					}
				}
			}
			list = append(list, tabJSON{ID: t.ID, Name: t.Name, Project: w.Name, ProjectID: w.ID, Sessions: sids})
		}
	}
	if *asJSON {
		WriteJSON(out, list)
		return ExitOK, true
	}
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TAB\tNAME\tPROJECT\tSESSIONS")
	for _, t := range list {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", t.ID, printable(t.Name), printable(t.Project), strings.Join(t.Sessions, ","))
	}
	tw.Flush()
	return ExitOK, true
}
