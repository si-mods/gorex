package rexapi

import (
	"encoding/json"
	"sort"
	"strings"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

// gorex.lifecycle.* serves the server's lifecycle engine to Rex clients
// (docs/MOD-017-lifecycle.md): one managed tab per caller task ID, spawned
// idempotently, observed through gorex.lifecycle_changed, and closed or
// reaped by (owner, id). The welcome lists the feature when the GoRex
// server serves the "lifecycle.*" ops (rex.CapabilityLifecycle).

// featureLifecycle is the welcome's feature of a gateway whose server
// serves the lifecycle protocol.
const featureLifecycle = "gorex.lifecycle"

// featureLifecycleVersion is the version of featureLifecycle: 1 for the
// methods and the event this file documents.
const featureLifecycleVersion = 1

// lifecycleCan fails when the GoRex server serves no lifecycle protocol.
func (c *control) lifecycleCan() *apiError {
	if !c.g.hello.Can(rex.CapabilityLifecycle) {
		return errNotSupported("the GoRex server does not serve the lifecycle protocol; update GoRex")
	}
	return nil
}

// lifecyclePaneView is a pane as a client reads it: pane_id is the Rex
// block of the pane's session, sid the server's session.
type lifecyclePaneView struct {
	Role     string   `json:"role,omitempty"`
	PaneID   string   `json:"pane_id,omitempty"`
	SID      string   `json:"sid,omitempty"`
	Label    string   `json:"label,omitempty"`
	Command  []string `json:"command,omitempty"`
	PID      int      `json:"pid,omitempty"`
	Exited   bool     `json:"exited,omitempty"`
	ExitCode int      `json:"exit_code,omitempty"`
}

// lifecycleView is a lifecycle record as a client reads it: the same
// fields, with project_id, tab_id and the panes named as Rex names them.
type lifecycleView struct {
	*rex.Lifecycle
	ProjectID    string              `json:"project_id,omitempty"`
	TabID        string              `json:"tab_id,omitempty"`
	PaneIDs      []string            `json:"pane_ids,omitempty"`
	Panes        []lifecyclePaneView `json:"panes,omitempty"`
	AgentSession string              `json:"agent_session,omitempty"`
}

// lifecycleViewOf maps a record to the shape clients read.
func lifecycleViewOf(rec *rex.Lifecycle) lifecycleView {
	if rec == nil {
		return lifecycleView{}
	}
	v := lifecycleView{Lifecycle: rec, AgentSession: rec.Agent.AgentSession}
	if rec.ProjectID != "" {
		v.ProjectID = sessionID(rec.ProjectID)
	}
	if rec.TabID != "" {
		v.TabID = nameID(kWindow, "tab "+rec.TabID)
	}
	for _, p := range rec.Panes {
		pane := lifecyclePaneView{
			Role: p.Role, SID: p.SID, Label: p.Label, Command: p.Command,
			PID: p.PID, Exited: p.Exited, ExitCode: p.ExitCode,
		}
		if p.SID != "" {
			pane.PaneID = blockID(p.SID)
			v.PaneIDs = append(v.PaneIDs, pane.PaneID)
		}
		v.Panes = append(v.Panes, pane)
	}
	return v
}

// lifecycleSpawnResult is gorex.lifecycle.spawn's result.
type lifecycleSpawnResult struct {
	Created   bool          `json:"created"`
	Lifecycle lifecycleView `json:"lifecycle"`
}

// lifecycleGetResult is gorex.lifecycle.get's result.
type lifecycleGetResult struct {
	Lifecycle lifecycleView `json:"lifecycle"`
}

// lifecycleListResult is gorex.lifecycle.list's result.
type lifecycleListResult struct {
	Lifecycles []lifecycleView `json:"lifecycles"`
}

// lifecycleTurnResult is the turn gorex.lifecycle.send delivered, as the
// CLI's delegate reports it.
type lifecycleTurnResult struct {
	Session      string `json:"session,omitempty"`
	Status       string `json:"status"`
	ExitCode     int    `json:"exit_code,omitempty"`
	AgentSession string `json:"agent_session,omitempty"`
	Result       string `json:"result,omitempty"`
	RawCapture   string `json:"raw_capture,omitempty"`
	Error        string `json:"error,omitempty"`
}

// lifecycleSendResult is gorex.lifecycle.send's result.
type lifecycleSendResult struct {
	Lifecycle lifecycleView       `json:"lifecycle"`
	Turn      lifecycleTurnResult `json:"turn"`
}

// lifecycleCloseResult is gorex.lifecycle.close's result.
type lifecycleCloseResult struct {
	Lifecycle lifecycleView `json:"lifecycle"`
}

// lifecycleReapResult is gorex.lifecycle.reap's result.
type lifecycleReapResult struct {
	Reaped  []string `json:"reaped"`
	Skipped []string `json:"skipped_taken_over"`
}

// agentSpecArg reads the agent argument: an object of id, mode and resume,
// or the agent's ID alone.
func agentSpecArg(a args) (rex.LifecycleAgentSpec, *apiError) {
	raw, ok := a["agent"]
	if !ok || string(raw) == "null" {
		return rex.LifecycleAgentSpec{}, nil
	}
	var id string
	if err := json.Unmarshal(raw, &id); err == nil {
		return rex.LifecycleAgentSpec{ID: id}, nil
	}
	o, _, aerr := a.obj("agent")
	if aerr != nil {
		return rex.LifecycleAgentSpec{}, aerr
	}
	if aerr := o.only("id", "mode", "resume"); aerr != nil {
		return rex.LifecycleAgentSpec{}, aerr
	}
	spec := rex.LifecycleAgentSpec{}
	var err *apiError
	if spec.ID, _, err = o.str("id"); err != nil {
		return spec, err
	}
	if spec.Mode, _, err = o.str("mode"); err != nil {
		return spec, err
	}
	if spec.Resume, _, err = o.str("resume"); err != nil {
		return spec, err
	}
	return spec, nil
}

// waitUntilArg checks a spawn's wait_until.
func waitUntilArg(s string) (string, *apiError) {
	switch s {
	case "":
		return "ready", nil
	case "spawning", "ready", "idle":
		return s, nil
	}
	return "", errBadRequest("wait_until must be spawning, ready or idle")
}

// currentLayout reads the layout the GoRex server keeps now, rather than
// the gateway's published model: a method that names a tab or a session
// right after a lifecycle spawn must see it, and the model follows the
// layout on the pump's settle, which may not have run yet.
func (c *control) currentLayout() (*layout.Store, *apiError) {
	raw, err := c.g.opt.Client.Layout()
	if err != nil {
		return nil, errInternal("reading the layout: %v", err)
	}
	st := layout.Parse(raw)
	return &st, nil
}

// workspaceArg resolves a project_id as Rex names a session, to the GoRex
// workspace's ID; "" stays "".
func (c *control) workspaceArg(projectID string) (string, *apiError) {
	if projectID == "" || !strings.HasPrefix(projectID, "session:") {
		return projectID, nil
	}
	st, aerr := c.currentLayout()
	if aerr != nil {
		return "", aerr
	}
	for i := range st.Sessions {
		if st.Sessions[i].ID != "" && sessionID(st.Sessions[i].ID) == projectID {
			return st.Sessions[i].ID, nil
		}
	}
	return "", errNotFound("no session %s", projectID)
}

// lifecycleByWindow finds the lifecycle a Rex window names: every record
// keeps the GoRex tab's lasting ID, which the window's ID names, so this
// works before the gateway's model has caught up with a spawn, and for a
// closed record whose tab is gone. A lasting ID itself is taken too.
func (c *control) lifecycleByWindow(tabID, owner string) (lifecycleView, *apiError) {
	res, err := c.g.opt.Client.LifecycleList(rex.LifecycleListOptions{Owner: owner})
	if err != nil {
		return lifecycleView{}, lifecycleAPIError(err)
	}
	for _, rec := range res.Lifecycles {
		if rec.TabID != "" && (rec.TabID == tabID || nameID(kWindow, "tab "+rec.TabID) == tabID) {
			return lifecycleViewOf(rec), nil
		}
	}
	return lifecycleView{}, errNotFound("no window %s", tabID)
}

// lifecycleOfSession finds the lifecycle a Rex session names by the
// project's tabs: one lifecycle there, else the call fails and names them.
func (c *control) lifecycleOfSession(projectID, owner string) (lifecycleView, *apiError) {
	ws, aerr := c.workspaceArg(projectID)
	if aerr != nil {
		return lifecycleView{}, aerr
	}
	res, err := c.g.opt.Client.LifecycleList(rex.LifecycleListOptions{Owner: owner, ProjectID: ws})
	if err != nil {
		return lifecycleView{}, lifecycleAPIError(err)
	}
	switch len(res.Lifecycles) {
	case 0:
		return lifecycleView{}, errNotFound("no lifecycle in %s", projectID)
	case 1:
		return lifecycleViewOf(res.Lifecycles[0]), nil
	}
	ids := make([]string, 0, len(res.Lifecycles))
	for _, rec := range res.Lifecycles {
		ids = append(ids, rec.ID)
	}
	sort.Strings(ids)
	return lifecycleView{}, errConflict("%s has %d lifecycles (%s); name one by id", projectID, len(ids), strings.Join(ids, ", "))
}

// lifecycleAPIError maps a lifecycle op's error to the API's code: the
// ops put lifecycle_not_found, lifecycle_conflict or lifecycle_taken_over
// at the front of the error they answer.
func lifecycleAPIError(err error) *apiError {
	msg := err.Error()
	switch {
	case strings.Contains(msg, rex.LifecycleCodeNotFound):
		return errNotFound("%s", msg)
	case strings.Contains(msg, rex.LifecycleCodeTakenOver):
		return errConflict("%s", msg)
	case strings.Contains(msg, rex.LifecycleCodeConflict):
		return errConflict("%s", msg)
	}
	return errInternal("%s", msg)
}

// methodGorexLifecycleSpawn creates one managed tab, or returns the one an
// earlier spawn of the same (owner, id) made.
func methodGorexLifecycleSpawn(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("id", "owner", "kind", "dir", "name", "project_id", "space",
		"agent", "prompt", "keep", "keep_branch", "branch", "ttl_ms", "wait_until"); aerr != nil {
		return nil, aerr
	}
	id, aerr := a.reqStr("id")
	if aerr != nil {
		return nil, aerr
	}
	owner, aerr := a.reqStr("owner")
	if aerr != nil {
		return nil, aerr
	}
	if strings.TrimSpace(id) == "" || strings.TrimSpace(owner) == "" {
		return nil, errBadRequest("id and owner must not be empty")
	}
	kind, _, aerr := a.str("kind")
	if aerr != nil {
		return nil, aerr
	}
	if kind == "" {
		kind = "agent"
	}
	if kind != "agent" && kind != "shell" {
		return nil, errBadRequest("kind must be agent or shell")
	}
	dir, _, aerr := a.str("dir")
	if aerr != nil {
		return nil, aerr
	}
	name, _, aerr := a.str("name")
	if aerr != nil {
		return nil, aerr
	}
	rawProject, _, aerr := a.str("project_id")
	if aerr != nil {
		return nil, aerr
	}
	project, aerr := c.workspaceArg(rawProject)
	if aerr != nil {
		return nil, aerr
	}
	space, _, aerr := a.str("space")
	if aerr != nil {
		return nil, aerr
	}
	agent, aerr := agentSpecArg(a)
	if aerr != nil {
		return nil, aerr
	}
	prompt, _, aerr := a.str("prompt")
	if aerr != nil {
		return nil, aerr
	}
	keep, _, aerr := a.boolean("keep")
	if aerr != nil {
		return nil, aerr
	}
	keepBranch, present, aerr := a.boolean("keep_branch")
	if aerr != nil {
		return nil, aerr
	}
	if !present {
		keepBranch = true
	}
	branch, _, aerr := a.str("branch")
	if aerr != nil {
		return nil, aerr
	}
	ttl, _, aerr := a.int("ttl_ms")
	if aerr != nil {
		return nil, aerr
	}
	if ttl < 0 {
		return nil, errBadRequest("ttl_ms must not be negative")
	}
	waitUntil, _, aerr := a.str("wait_until")
	if aerr != nil {
		return nil, aerr
	}
	if waitUntil, aerr = waitUntilArg(waitUntil); aerr != nil {
		return nil, aerr
	}
	res, err := c.g.opt.Client.LifecycleSpawn(rex.LifecycleSpawnOptions{
		ID: id, Owner: owner, Kind: kind, Dir: dir, Name: name, ProjectID: project,
		Space: space, Agent: agent, Prompt: prompt, Keep: keep, KeepBranch: keepBranch,
		Branch: branch, TTLMs: int64(ttl), WaitUntil: waitUntil,
	})
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	return lifecycleSpawnResult{Created: res.Created, Lifecycle: lifecycleViewOf(res.Lifecycle)}, nil
}

// methodGorexLifecycleGet reads one lifecycle.
func methodGorexLifecycleGet(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("id", "owner", "session_id", "tab_id", "include_capture"); aerr != nil {
		return nil, aerr
	}
	id, _, aerr := a.str("id")
	if aerr != nil {
		return nil, aerr
	}
	owner, _, aerr := a.str("owner")
	if aerr != nil {
		return nil, aerr
	}
	session, _, aerr := a.str("session_id")
	if aerr != nil {
		return nil, aerr
	}
	tab, _, aerr := a.str("tab_id")
	if aerr != nil {
		return nil, aerr
	}
	capture, _, aerr := a.boolean("include_capture")
	if aerr != nil {
		return nil, aerr
	}
	if id == "" && session == "" && tab == "" {
		return nil, errBadRequest("give id, session_id or tab_id")
	}
	opt := rex.LifecycleGetOptions{ID: id, Owner: owner, IncludeCapture: capture}
	if tab != "" {
		view, aerr := c.lifecycleByWindow(tab, owner)
		if aerr != nil {
			return nil, aerr
		}
		if id != "" && (id != view.ID || (owner != "" && owner != view.Owner)) {
			return nil, errConflict("id %s and tab_id %s name different lifecycles", id, tab)
		}
		opt.ID, opt.Owner = view.ID, view.Owner
	}
	if id == "" && session != "" {
		if strings.HasPrefix(session, "session:") {
			view, aerr := c.lifecycleOfSession(session, owner)
			if aerr != nil {
				return nil, aerr
			}
			opt.ID, opt.Owner = view.ID, view.Owner
		} else {
			opt.SID = session
		}
	}
	res, err := c.g.opt.Client.LifecycleGet(opt)
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	return lifecycleGetResult{Lifecycle: lifecycleViewOf(res.Lifecycle)}, nil
}

// methodGorexLifecycleList lists the lifecycles a filter selects.
func methodGorexLifecycleList(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("owner", "prefix", "state", "states", "project_id", "space"); aerr != nil {
		return nil, aerr
	}
	owner, _, aerr := a.str("owner")
	if aerr != nil {
		return nil, aerr
	}
	prefix, _, aerr := a.str("prefix")
	if aerr != nil {
		return nil, aerr
	}
	state, _, aerr := a.str("state")
	if aerr != nil {
		return nil, aerr
	}
	states, _, aerr := a.strs("states")
	if aerr != nil {
		return nil, aerr
	}
	if state != "" {
		states = append(states, state)
	}
	rawProject, _, aerr := a.str("project_id")
	if aerr != nil {
		return nil, aerr
	}
	project, aerr := c.workspaceArg(rawProject)
	if aerr != nil {
		return nil, aerr
	}
	space, _, aerr := a.str("space")
	if aerr != nil {
		return nil, aerr
	}
	for _, s := range states {
		if !lifecycleStateName(s) {
			return nil, errBadRequest("state %q is not a lifecycle state", s)
		}
	}
	res, err := c.g.opt.Client.LifecycleList(rex.LifecycleListOptions{
		Owner: owner, Prefix: prefix, States: states, ProjectID: project, Space: space,
	})
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	out := make([]lifecycleView, 0, len(res.Lifecycles))
	for _, rec := range res.Lifecycles {
		out = append(out, lifecycleViewOf(rec))
	}
	return lifecycleListResult{Lifecycles: out}, nil
}

// lifecycleStateName tells whether s names a state of the machine.
func lifecycleStateName(s string) bool {
	switch rex.LifecycleState(s) {
	case rex.LifecyclePending, rex.LifecycleSpawning, rex.LifecycleAwaitingPrompt,
		rex.LifecycleReady, rex.LifecycleBusy, rex.LifecycleIdle, rex.LifecycleClosing,
		rex.LifecycleClosed, rex.LifecycleFailed:
		return true
	}
	return false
}

// methodGorexLifecycleSend delivers a warm follow-up prompt.
func methodGorexLifecycleSend(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("id", "owner", "prompt", "turn", "async", "timeout_ms"); aerr != nil {
		return nil, aerr
	}
	id, aerr := a.reqStr("id")
	if aerr != nil {
		return nil, aerr
	}
	owner, _, aerr := a.str("owner")
	if aerr != nil {
		return nil, aerr
	}
	prompt, aerr := a.reqStr("prompt")
	if aerr != nil {
		return nil, aerr
	}
	if strings.TrimSpace(prompt) == "" {
		return nil, errBadRequest("prompt must not be empty")
	}
	turn, _, aerr := a.int("turn")
	if aerr != nil {
		return nil, aerr
	}
	async, _, aerr := a.boolean("async")
	if aerr != nil {
		return nil, aerr
	}
	timeoutMs, _, aerr := a.int("timeout_ms")
	if aerr != nil {
		return nil, aerr
	}
	if timeoutMs < 0 {
		return nil, errBadRequest("timeout_ms must not be negative")
	}
	// owner is optional here, so read the record first: the server searches
	// every owner of a bare id.
	if id != "" && owner == "" {
		view, aerr := c.lifecycleAnyOwner(id)
		if aerr != nil {
			return nil, aerr
		}
		owner = view.Owner
	}
	res, err := c.g.opt.Client.LifecycleSend(rex.LifecycleSendOptions{
		ID: id, Owner: owner, Prompt: prompt, Turn: turn, Async: async, TimeoutMs: timeoutMs,
	})
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	return lifecycleSendResult{
		Lifecycle: lifecycleViewOf(res.Lifecycle),
		Turn: lifecycleTurnResult{
			Session: res.Delegate.Session, Status: res.Delegate.Status,
			ExitCode: res.Delegate.ExitCode, AgentSession: res.Delegate.AgentSession,
			Result: res.Delegate.Result, RawCapture: res.Delegate.RawCapture,
			Error: res.Delegate.Error,
		},
	}, nil
}

// lifecycleAnyOwner reads the lifecycle id names, whichever owner made it.
func (c *control) lifecycleAnyOwner(id string) (lifecycleView, *apiError) {
	res, err := c.g.opt.Client.LifecycleGet(rex.LifecycleGetOptions{ID: id})
	if err != nil {
		return lifecycleView{}, lifecycleAPIError(err)
	}
	return lifecycleViewOf(res.Lifecycle), nil
}

// methodGorexLifecycleClose ends a lifecycle's tab.
func methodGorexLifecycleClose(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("id", "owner", "session_id", "keep_branch", "force"); aerr != nil {
		return nil, aerr
	}
	id, _, aerr := a.str("id")
	if aerr != nil {
		return nil, aerr
	}
	owner, _, aerr := a.str("owner")
	if aerr != nil {
		return nil, aerr
	}
	session, _, aerr := a.str("session_id")
	if aerr != nil {
		return nil, aerr
	}
	keepBranch, present, aerr := a.boolean("keep_branch")
	if aerr != nil {
		return nil, aerr
	}
	if !present {
		keepBranch = true
	}
	force, _, aerr := a.boolean("force")
	if aerr != nil {
		return nil, aerr
	}
	if id == "" && session == "" {
		return nil, errBadRequest("give id or session_id")
	}
	if id == "" {
		view, aerr := c.lifecycleOfSession(session, owner)
		if aerr != nil {
			return nil, aerr
		}
		id, owner = view.ID, view.Owner
	}
	res, err := c.g.opt.Client.LifecycleClose(rex.LifecycleCloseOptions{
		ID: id, Owner: owner, KeepBranch: keepBranch, Force: force,
	})
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	return lifecycleCloseResult{Lifecycle: lifecycleViewOf(res.Lifecycle)}, nil
}

// methodGorexLifecycleReap sweeps the expired or abandoned lifecycles a
// filter selects, leaving the ones a human took over.
func methodGorexLifecycleReap(c *control, a args) (any, *apiError) {
	if aerr := c.lifecycleCan(); aerr != nil {
		return nil, aerr
	}
	if aerr := a.only("owner", "prefix", "state", "states", "project_id", "space",
		"idle_for_ms", "include_failed", "force", "dry_run"); aerr != nil {
		return nil, aerr
	}
	owner, _, aerr := a.str("owner")
	if aerr != nil {
		return nil, aerr
	}
	prefix, _, aerr := a.str("prefix")
	if aerr != nil {
		return nil, aerr
	}
	state, _, aerr := a.str("state")
	if aerr != nil {
		return nil, aerr
	}
	states, _, aerr := a.strs("states")
	if aerr != nil {
		return nil, aerr
	}
	if state != "" {
		states = append(states, state)
	}
	for _, s := range states {
		if !lifecycleStateName(s) {
			return nil, errBadRequest("state %q is not a lifecycle state", s)
		}
	}
	rawProject, _, aerr := a.str("project_id")
	if aerr != nil {
		return nil, aerr
	}
	project, aerr := c.workspaceArg(rawProject)
	if aerr != nil {
		return nil, aerr
	}
	space, _, aerr := a.str("space")
	if aerr != nil {
		return nil, aerr
	}
	idleMs, _, aerr := a.int("idle_for_ms")
	if aerr != nil {
		return nil, aerr
	}
	if idleMs < 0 {
		return nil, errBadRequest("idle_for_ms must not be negative")
	}
	includeFailed, _, aerr := a.boolean("include_failed")
	if aerr != nil {
		return nil, aerr
	}
	force, _, aerr := a.boolean("force")
	if aerr != nil {
		return nil, aerr
	}
	dryRun, _, aerr := a.boolean("dry_run")
	if aerr != nil {
		return nil, aerr
	}
	res, err := c.g.opt.Client.LifecycleReap(rex.LifecycleReapOptions{
		Owner: owner, Prefix: prefix, States: states, ProjectID: project, Space: space,
		IdleForMs: int64(idleMs), IncludeFailed: includeFailed, Force: force, DryRun: dryRun,
	})
	if err != nil {
		return nil, lifecycleAPIError(err)
	}
	reaped, skipped := res.Reaped, res.Skipped
	if reaped == nil {
		reaped = []string{}
	}
	if skipped == nil {
		skipped = []string{}
	}
	return lifecycleReapResult{Reaped: reaped, Skipped: skipped}, nil
}

// lifecycleChangedPayload is the payload of gorex.lifecycle_changed: the
// record, and the state it had before this transition.
type lifecycleChangedPayload struct {
	lifecycleView
	PreviousState string `json:"previous_state,omitempty"`
}

// emitLifecycleChange tells the connections of a lifecycle transition the
// server reported: the session's connections, and those that asked for
// every event.
func (g *Gateway) emitLifecycleChange(ev rex.Event) {
	if ev.Lifecycle == nil {
		return
	}
	session := ""
	if ev.Lifecycle.ProjectID != "" {
		session = sessionID(ev.Lifecycle.ProjectID)
	}
	g.emitSession(session, "gorex.lifecycle_changed", lifecycleChangedPayload{
		lifecycleView: lifecycleViewOf(ev.Lifecycle),
		PreviousState: string(ev.PreviousState),
	})
}

// lifecycleEntry is gorex.lifecycle.spawn's entry of the help document.
var lifecycleEntry = map[string]any{
	"name":        "gorex.lifecycle.spawn",
	"description": "Create one managed tab and its sessions, or return the one an earlier spawn of the same (owner, id) made. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.spawn"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":         map[string]any{"type": "string", "description": "The caller's task ID, unique per owner: a retry with it returns the same lifecycle."},
			"owner":      map[string]any{"type": "string", "description": "The caller's namespace, such as ci or app:desktop."},
			"kind":       map[string]any{"type": "string", "description": "agent or shell; agent by default."},
			"dir":        map[string]any{"type": "string", "description": "The folder the tab starts in."},
			"name":       map[string]any{"type": "string", "description": "The tab's label."},
			"project_id": map[string]any{"type": "string", "description": "The session of the project to place the tab in."},
			"space":      map[string]any{"type": "string", "description": "The space of the tab's project."},
			"agent": map[string]any{
				"type":        "object",
				"description": "The agent to start: id, mode and resume.",
				"properties": map[string]any{
					"id":     map[string]any{"type": "string"},
					"mode":   map[string]any{"type": "string"},
					"resume": map[string]any{"type": "string"},
				},
			},
			"prompt":      map[string]any{"type": "string", "description": "The first turn's prompt."},
			"keep":        map[string]any{"type": "boolean", "description": "Keep the tab after a clean synchronous turn."},
			"keep_branch": map[string]any{"type": "boolean", "description": "Keep the worktree's branch on close; true by default."},
			"branch":      map[string]any{"type": "string", "description": "The git branch the worktree runs on."},
			"ttl_ms":      map[string]any{"type": "integer", "description": "How long an idle tab lives before reap, in milliseconds."},
			"wait_until":  map[string]any{"type": "string", "description": "When spawn returns: spawning, ready (the default) or idle."},
		},
		"required":             []any{"id", "owner"},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"created":   map[string]any{"type": "boolean", "description": "Whether this call made the lifecycle."},
			"lifecycle": map[string]any{"type": "object", "description": "The record: id, owner, kind, state, seq, project_id, tab_id, panes, agent, turn."},
		},
		"required":             []any{"created", "lifecycle"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"id\": \"example-42\", \"owner\": \"ci\",\n  \"kind\": \"agent\", \"dir\": \"~/src/gorex\",\n  \"prompt\": \"Fix the startup overlay\"\n}",
	"response_example": "{\n  \"created\": true,\n  \"lifecycle\": {\"id\": \"example-42\", \"owner\": \"ci\", \"state\": \"busy\", \"seq\": 5, \"tab_id\": \"window:…\", \"pane_ids\": [\"block:…\"]}\n}",
	"validation_notes": []any{
		"Repeating the spawn with the same (owner, id) and options returns the same record with created: false; different options fail with conflict.",
		"A spawn whose process, layout placement or first prompt fails closes what it made and answers the record in failed, with error and raw_capture.",
		"wait_until spawning returns as soon as the tab is placed; ready (the default) waits for the first prompt's acceptance; idle waits for the first turn to end.",
		"A server whose welcome does not list gorex.lifecycle fails with not_supported.",
	},
}

// lifecycleGetEntry is gorex.lifecycle.get's entry of the help document.
var lifecycleGetEntry = map[string]any{
	"name":        "gorex.lifecycle.get",
	"description": "Read one managed tab by its (owner, id), its session or its window. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.get"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":              map[string]any{"type": "string", "description": "The caller's task ID."},
			"owner":           map[string]any{"type": "string", "description": "The ID's owner."},
			"session_id":      map[string]any{"type": "string", "description": "The Rex session of the lifecycle's project, or a pane's sid."},
			"tab_id":          map[string]any{"type": "string", "description": "The Rex window of the lifecycle's tab."},
			"include_capture": map[string]any{"type": "boolean", "description": "Read the primary pane's live screen into raw_capture."},
		},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"lifecycle": map[string]any{"type": "object", "description": "The record."}},
		"required":             []any{"lifecycle"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"id\": \"example-42\", \"owner\": \"ci\"\n}",
	"response_example": "{\n  \"lifecycle\": {\"id\": \"example-42\", \"state\": \"idle\"}\n}",
	"validation_notes": []any{
		"Give id, session_id or tab_id; without one the call fails with bad_request.",
		"A miss answers not_found.",
	},
}

// lifecycleListEntry is gorex.lifecycle.list's entry of the help document.
var lifecycleListEntry = map[string]any{
	"name":        "gorex.lifecycle.list",
	"description": "List the managed tabs a filter selects, oldest first. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.list"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"owner":      map[string]any{"type": "string", "description": "Only this owner's lifecycles."},
			"prefix":     map[string]any{"type": "string", "description": "Only IDs that start with this."},
			"state":      map[string]any{"type": "string", "description": "Only this state."},
			"states":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Only these states."},
			"project_id": map[string]any{"type": "string", "description": "Only this project, as a session ID."},
			"space":      map[string]any{"type": "string", "description": "Only this space."},
		},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"lifecycles": map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "description": "The records."},
		},
		"required":             []any{"lifecycles"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"owner\": \"ci\", \"state\": \"idle\"\n}",
	"response_example": "{\n  \"lifecycles\": []\n}",
	"validation_notes": []any{
		"A state the machine does not know fails with bad_request.",
	},
}

// lifecycleSendEntry is gorex.lifecycle.send's entry of the help document.
var lifecycleSendEntry = map[string]any{
	"name":        "gorex.lifecycle.send",
	"description": "Deliver a warm follow-up prompt to a lifecycle's agent, with the same acceptance check as delegate. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.send"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":         map[string]any{"type": "string", "description": "The lifecycle's ID."},
			"owner":      map[string]any{"type": "string", "description": "The ID's owner."},
			"prompt":     map[string]any{"type": "string", "description": "The turn's prompt."},
			"turn":       map[string]any{"type": "integer", "description": "The turn's number, for idempotency."},
			"async":      map[string]any{"type": "boolean", "description": "Return once the prompt is accepted, not after the turn."},
			"timeout_ms": map[string]any{"type": "integer", "description": "How long a synchronous send waits for the turn."},
		},
		"required":             []any{"id", "prompt"},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"lifecycle": map[string]any{"type": "object", "description": "The record after the turn."},
			"turn": map[string]any{
				"type":                 "object",
				"description":          "The turn, as delegate reports it.",
				"properties":           map[string]any{"status": map[string]any{"type": "string"}},
				"required":             []any{"status"},
				"additionalProperties": true,
			},
		},
		"required":             []any{"lifecycle", "turn"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"id\": \"example-42\", \"prompt\": \"Add a test\"\n}",
	"response_example": "{\n  \"lifecycle\": {\"id\": \"example-42\", \"state\": \"busy\"},\n  \"turn\": {\"status\": \"running\"}\n}",
	"validation_notes": []any{
		"A lifecycle with no agent turn answers bad_request or conflict.",
		"A turn already delivered with the same number and prompt returns its result without pasting again.",
	},
}

// lifecycleCloseEntry is gorex.lifecycle.close's entry of the help document.
var lifecycleCloseEntry = map[string]any{
	"name":        "gorex.lifecycle.close",
	"description": "Close a managed tab, keeping its git branch unless keep_branch is false. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.close"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":          map[string]any{"type": "string", "description": "The lifecycle's ID."},
			"owner":       map[string]any{"type": "string", "description": "The ID's owner."},
			"session_id":  map[string]any{"type": "string", "description": "The Rex session of the lifecycle's project."},
			"keep_branch": map[string]any{"type": "boolean", "description": "Keep the worktree and its branch; true by default."},
			"force":       map[string]any{"type": "boolean", "description": "Close a tab a human took over."},
		},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type":                 "object",
		"properties":           map[string]any{"lifecycle": map[string]any{"type": "object", "description": "The record, in closed."}},
		"required":             []any{"lifecycle"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"id\": \"example-42\"\n}",
	"response_example": "{\n  \"lifecycle\": {\"id\": \"example-42\", \"state\": \"closed\"}\n}",
	"validation_notes": []any{
		"Closing a closed lifecycle returns it unchanged.",
		"A tab a human took over fails with conflict unless force; a worktree is never removed with --force.",
	},
}

// lifecycleReapEntry is gorex.lifecycle.reap's entry of the help document.
var lifecycleReapEntry = map[string]any{
	"name":        "gorex.lifecycle.reap",
	"description": "Sweep the expired or abandoned managed tabs a filter selects, leaving the ones a human took over. GoRex's own method: use it only when the welcome's features list gorex.lifecycle.",
	"invoke":      map[string]any{"method": "gorex.lifecycle.reap"},
	"input_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"owner":          map[string]any{"type": "string", "description": "Only this owner's lifecycles."},
			"prefix":         map[string]any{"type": "string", "description": "Only IDs that start with this."},
			"state":          map[string]any{"type": "string", "description": "Only this state."},
			"states":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Only these states."},
			"project_id":     map[string]any{"type": "string", "description": "Only this project, as a session ID."},
			"space":          map[string]any{"type": "string", "description": "Only this space."},
			"idle_for_ms":    map[string]any{"type": "integer", "description": "Reap an idle lifecycle not updated for this long."},
			"include_failed": map[string]any{"type": "boolean", "description": "Evict failed tombstones too."},
			"force":          map[string]any{"type": "boolean", "description": "Reap a tab a human took over."},
			"dry_run":        map[string]any{"type": "boolean", "description": "List what would be reaped."},
		},
		"additionalProperties": false,
	},
	"output_schema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"reaped":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The IDs reaped, or that a dry run would."},
			"skipped_taken_over": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "The IDs left because a human took them over."},
		},
		"required":             []any{"reaped", "skipped_taken_over"},
		"additionalProperties": false,
	},
	"request_example":  "{\n  \"owner\": \"ci\", \"idle_for_ms\": 600000\n}",
	"response_example": "{\n  \"reaped\": [\"example-41\"], \"skipped_taken_over\": []\n}",
	"validation_notes": []any{
		"A dry run names what it would reap and closes nothing.",
		"A lifecycle a human took over is skipped into skipped_taken_over unless force.",
	},
}

// llmsLifecycle documents gorex.lifecycle.* for /llms.txt.
var llmsLifecycle = []byte(`
### gorex.lifecycle.spawn, .get, .list, .send, .close, .reap

Feature: ` + "`gorex.lifecycle`" + `. One managed tab per caller task ID, spawned idempotently and observed through
` + "`gorex.lifecycle_changed`" + `.

- ` + "`gorex.lifecycle.spawn`" + ` (` + "`id`" + `, ` + "`owner`" + `, ` + "`kind`" + `, ` + "`dir`" + `, ` + "`name`" + `, ` + "`project_id`" + `, ` + "`space`" + `,
  ` + "`agent`" + ` ({id, mode, resume}), ` + "`prompt`" + `, ` + "`keep`" + `, ` + "`keep_branch`" + `, ` + "`branch`" + `, ` + "`ttl_ms`" + `,
  ` + "`wait_until`" + `): the record, and ` + "`created`" + ` false when an earlier spawn made it.
- ` + "`gorex.lifecycle.get`" + ` (` + "`id`" + ` and ` + "`owner`" + `, or ` + "`session_id`" + ` or ` + "`tab_id`" + `; ` + "`include_capture`" + `): the record.
- ` + "`gorex.lifecycle.list`" + ` (` + "`owner`" + `, ` + "`prefix`" + `, ` + "`state`" + `, ` + "`states`" + `, ` + "`project_id`" + `, ` + "`space`" + `): ` + "`lifecycles`" + `.
- ` + "`gorex.lifecycle.send`" + ` (` + "`id`" + `, ` + "`owner`" + `, ` + "`prompt`" + `, ` + "`turn`" + `, ` + "`async`" + `, ` + "`timeout_ms`" + `): the record and ` + "`turn`" + `.
- ` + "`gorex.lifecycle.close`" + ` (` + "`id`" + `, ` + "`owner`" + `, ` + "`session_id`" + `, ` + "`keep_branch`" + `, ` + "`force`" + `): the record in ` + "`closed`" + `.
- ` + "`gorex.lifecycle.reap`" + ` (` + "`owner`" + `, ` + "`prefix`" + `, ` + "`state`" + `, ` + "`idle_for_ms`" + `, ` + "`include_failed`" + `,
  ` + "`force`" + `, ` + "`dry_run`" + `): ` + "`reaped`" + ` and ` + "`skipped_taken_over`" + `.

` + "`gorex.lifecycle_changed`" + ` is a server event, sent to a session's connections and to those that asked
for every event: its payload is the record and ` + "`previous_state`" + `. A close of a tab a human took over
fails with ` + "`conflict`" + ` unless ` + "`force`" + `, and reap leaves such a tab alone unless ` + "`force`" + `.
`)
