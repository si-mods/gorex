//go:build darwin || linux || windows

package rex

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The "lifecycle.*" ops are the lifecycle engine over the control
// connection, for the Rex API gateway and the CLI
// (CapabilityLifecycle, docs/MOD-017-lifecycle.md). A remote client's
// owner is namespaced under its peer key, so one peer reads, closes and
// reaps only the lifecycles it started.

// Codes at the front of a "lifecycle.*" op's error, which a client reads
// to tell a conflict from a record that is not there.
const (
	LifecycleCodeNotFound  = "lifecycle_not_found"
	LifecycleCodeConflict  = "lifecycle_conflict"
	LifecycleCodeTakenOver = "lifecycle_taken_over"
)

// lifecycleOpError writes an op's error with its code at the front.
func lifecycleOpError(code string, err error) error {
	return fmt.Errorf("rex: %s: %s", code, strings.TrimPrefix(err.Error(), "rex: "))
}

// lifecycleWireError names the failure a lifecycle op answers, for a
// client to tell a conflict from a record that is not there.
func lifecycleWireError(err error) error {
	var conflict *LifecycleConflictError
	switch {
	case errors.As(err, &conflict):
		return lifecycleOpError(LifecycleCodeConflict, err)
	case strings.Contains(err.Error(), "taken over by a human"):
		return lifecycleOpError(LifecycleCodeTakenOver, err)
	case strings.Contains(err.Error(), "no lifecycle"):
		return lifecycleOpError(LifecycleCodeNotFound, err)
	}
	return err
}

// lifecycleOwnerForPeer namespaces a remote client's owner under its peer
// key: one peer cannot read, close or reap another's lifecycles. A
// connection on this machine's own socket keeps the owner it names.
func lifecycleOwnerForPeer(peer, owner string) string {
	if peer == "" {
		return owner
	}
	return "peer:" + peer + "/" + owner
}

// lifecycleOwnedByPeer tells whether owner is a record of the peer's,
// namespaced by lifecycleOwnerForPeer.
func lifecycleOwnedByPeer(owner, peer string) bool {
	if peer == "" {
		return true
	}
	return strings.HasPrefix(owner, "peer:"+peer+"/")
}

// LifecycleSpawnOptions are the parameters of the "lifecycle.spawn" op.
type LifecycleSpawnOptions struct {
	ID                 string             `json:"id,omitempty"`
	Owner              string             `json:"owner,omitempty"`
	Kind               string             `json:"kind,omitempty"`
	Dir                string             `json:"dir,omitempty"`
	Name               string             `json:"name,omitempty"`
	ProjectID          string             `json:"projectID,omitempty"`
	Space              string             `json:"space,omitempty"`
	CreateProject      bool               `json:"createProject,omitempty"`
	Panes              *LifecyclePaneSpec `json:"panes,omitempty"`
	Agent              LifecycleAgentSpec `json:"agent,omitempty"`
	Prompt             string             `json:"prompt,omitempty"`
	Keep               bool               `json:"keep,omitempty"`
	KeepBranch         bool               `json:"keepBranch,omitempty"`
	Branch             string             `json:"branch,omitempty"`
	TTLMs              int64              `json:"ttlMs,omitempty"`
	Deadline           time.Time          `json:"deadline,omitzero"`
	CancelOnDeadline   bool               `json:"cancelOnDeadline,omitempty"`
	ParentSession      string             `json:"parentSession,omitempty"`
	Placement          LifecyclePlacement `json:"placement,omitempty"`
	RecreateIfTerminal bool               `json:"recreateIfTerminal,omitempty"`
	WaitUntil          string             `json:"waitUntil,omitempty"`
}

// LifecycleGetOptions are the parameters of the "lifecycle.get" op.
type LifecycleGetOptions struct {
	ID             string `json:"id,omitempty"`
	Owner          string `json:"owner,omitempty"`
	SID            string `json:"sid,omitempty"`
	TabID          string `json:"tabID,omitempty"`
	IncludeCapture bool   `json:"includeCapture,omitempty"`
}

// LifecycleListOptions are the parameters of the "lifecycle.list" op.
type LifecycleListOptions struct {
	Owner     string   `json:"owner,omitempty"`
	Prefix    string   `json:"prefix,omitempty"`
	States    []string `json:"states,omitempty"`
	ProjectID string   `json:"projectID,omitempty"`
	Space     string   `json:"space,omitempty"`
}

// LifecycleSendOptions are the parameters of the "lifecycle.send" op.
type LifecycleSendOptions struct {
	ID        string `json:"id"`
	Owner     string `json:"owner,omitempty"`
	Prompt    string `json:"prompt"`
	Turn      int    `json:"turn,omitempty"`
	Async     bool   `json:"async,omitempty"`
	TimeoutMs int    `json:"timeoutMs,omitempty"`
}

// LifecycleCloseOptions are the parameters of the "lifecycle.close" op.
type LifecycleCloseOptions struct {
	ID         string `json:"id,omitempty"`
	Owner      string `json:"owner,omitempty"`
	SID        string `json:"sid,omitempty"`
	KeepBranch bool   `json:"keepBranch,omitempty"`
	Force      bool   `json:"force,omitempty"`
}

// LifecycleReapOptions are the parameters of the "lifecycle.reap" op.
type LifecycleReapOptions struct {
	Owner         string   `json:"owner,omitempty"`
	Prefix        string   `json:"prefix,omitempty"`
	States        []string `json:"states,omitempty"`
	ProjectID     string   `json:"projectID,omitempty"`
	Space         string   `json:"space,omitempty"`
	IdleForMs     int64    `json:"idleForMs,omitempty"`
	IncludeFailed bool     `json:"includeFailed,omitempty"`
	Force         bool     `json:"force,omitempty"`
	DryRun        bool     `json:"dryRun,omitempty"`
}

// LifecycleSpawnResult is "lifecycle.spawn"'s answer: created tells that
// this call made the lifecycle, false that it returned the one an earlier
// spawn of the same (owner, id) made.
type LifecycleSpawnResult struct {
	Created   bool       `json:"created"`
	Lifecycle *Lifecycle `json:"lifecycle"`
}

// LifecycleGetResult is "lifecycle.get"'s answer.
type LifecycleGetResult struct {
	Lifecycle *Lifecycle `json:"lifecycle"`
}

// LifecycleListResult is "lifecycle.list"'s answer.
type LifecycleListResult struct {
	Lifecycles []*Lifecycle `json:"lifecycles"`
}

// LifecycleSendResult is "lifecycle.send"'s answer: the record after the
// turn and the turn's result, as "delegate.send" reports it.
type LifecycleSendResult struct {
	Lifecycle *Lifecycle     `json:"lifecycle"`
	Delegate  DelegateResult `json:"delegate"`
}

// LifecycleCloseResult is "lifecycle.close"'s answer.
type LifecycleCloseResult struct {
	Lifecycle *Lifecycle `json:"lifecycle"`
}

// LifecycleReapResult is "lifecycle.reap"'s answer.
type LifecycleReapResult struct {
	Reaped []string `json:"reaped"`
	// Skipped are the lifecycles a human took over, which reap leaves.
	Skipped []string `json:"skipped"`
}

// lifecycleStates converts wire state names to the state machine's.
func lifecycleStateFilter(names []string) []LifecycleState {
	if len(names) == 0 {
		return nil
	}
	out := make([]LifecycleState, 0, len(names))
	for _, name := range names {
		out = append(out, LifecycleState(name))
	}
	return out
}

func lifecycleDeadline(deadline time.Time) time.Time {
	if deadline.IsZero() {
		return time.Time{}
	}
	return deadline.UTC()
}

// doLifecycleSpawn creates one managed tab, or returns the one a spawn
// of the same (owner, id) made.
func (s *Server) doLifecycleSpawn(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleSpawn == nil {
		return nil, errors.New("rex: lifecycle.spawn requires options")
	}
	o := *req.LifecycleSpawn
	principal := "local"
	if peer != "" {
		principal = "peer:" + peer
	}
	e, created, err := s.lifecycleSpawn(LifecycleSpawn{
		ID: o.ID, Owner: lifecycleOwnerForPeer(peer, o.Owner), Principal: principal,
		Kind: o.Kind, Dir: o.Dir, Name: o.Name, ProjectID: o.ProjectID, Space: o.Space,
		CreateProject: o.CreateProject, Panes: o.Panes, Agent: o.Agent, Prompt: o.Prompt,
		Keep: o.Keep, KeepBranch: o.KeepBranch, Branch: o.Branch, TTLMs: o.TTLMs,
		Deadline: lifecycleDeadline(o.Deadline), CancelOnDeadline: o.CancelOnDeadline,
		ParentSession: o.ParentSession, Placement: o.Placement,
		RecreateIfTerminal: o.RecreateIfTerminal, WaitUntil: o.WaitUntil,
		peer: peer,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	return LifecycleSpawnResult{Created: created, Lifecycle: s.lifecycleSnapshot(e)}, nil
}

// doLifecycleGet reads one lifecycle, by its (owner, id), session or tab.
func (s *Server) doLifecycleGet(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleGet == nil {
		return nil, errors.New("rex: lifecycle.get requires options")
	}
	o := *req.LifecycleGet
	rec, err := s.lifecycleGet(LifecycleGet{
		ID: o.ID, Owner: lifecycleOwnerForPeer(peer, o.Owner), SID: o.SID, TabID: o.TabID,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	if !lifecycleOwnedByPeer(rec.Owner, peer) {
		return nil, lifecycleOpError(LifecycleCodeNotFound, fmt.Errorf("rex: no lifecycle %q", o.ID))
	}
	if o.IncludeCapture {
		if sid := rec.PrimarySID(); sid != "" {
			if ss, err := s.session(sid); err == nil {
				rec.RawCapture = truncateTail(sessionPlainText(ss), lifecycleRawCapture)
			}
		}
	}
	return LifecycleGetResult{Lifecycle: rec}, nil
}

// doLifecycleList lists the lifecycles a filter selects.
func (s *Server) doLifecycleList(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleList == nil {
		return nil, errors.New("rex: lifecycle.list requires options")
	}
	o := *req.LifecycleList
	f := LifecycleFilter{
		Prefix: o.Prefix, States: lifecycleStateFilter(o.States),
		ProjectID: o.ProjectID, Space: o.Space,
	}
	// A remote peer lists its own lifecycles, whichever owner it named.
	if o.Owner != "" {
		f.Owner = lifecycleOwnerForPeer(peer, o.Owner)
	}
	recs := s.lifecycleList(f)
	out := make([]*Lifecycle, 0, len(recs))
	for _, rec := range recs {
		if lifecycleOwnedByPeer(rec.Owner, peer) {
			out = append(out, rec)
		}
	}
	return LifecycleListResult{Lifecycles: out}, nil
}

// doLifecycleSend delivers a warm prompt and answers the turn's result.
func (s *Server) doLifecycleSend(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleSend == nil {
		return nil, errors.New("rex: lifecycle.send requires options")
	}
	o := *req.LifecycleSend
	rec, gerr := s.lifecycleGet(LifecycleGet{ID: o.ID, Owner: lifecycleOwnerForPeer(peer, o.Owner)})
	if gerr != nil {
		return nil, lifecycleWireError(gerr)
	}
	if !lifecycleOwnedByPeer(rec.Owner, peer) {
		return nil, lifecycleOpError(LifecycleCodeNotFound, fmt.Errorf("rex: no lifecycle %q", o.ID))
	}
	timeout := delegateDefaultTimout
	if o.TimeoutMs > 0 {
		timeout = time.Duration(o.TimeoutMs) * time.Millisecond
	}
	res, err := s.lifecycleSend(LifecycleSend{
		ID: rec.ID, Owner: rec.Owner, Prompt: o.Prompt,
		Turn: o.Turn, Async: o.Async, Timeout: timeout,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	after, gerr := s.lifecycleGet(LifecycleGet{ID: rec.ID, Owner: rec.Owner})
	if gerr != nil {
		return nil, lifecycleWireError(gerr)
	}
	return LifecycleSendResult{Lifecycle: after, Delegate: res}, nil
}

// doLifecycleClose ends a lifecycle's tab.
func (s *Server) doLifecycleClose(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleClose == nil {
		return nil, errors.New("rex: lifecycle.close requires options")
	}
	o := *req.LifecycleClose
	rec, err := s.lifecycleGet(LifecycleGet{
		ID: o.ID, Owner: lifecycleOwnerForPeer(peer, o.Owner), SID: o.SID,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	if !lifecycleOwnedByPeer(rec.Owner, peer) {
		return nil, lifecycleOpError(LifecycleCodeNotFound, fmt.Errorf("rex: no lifecycle %q", cmp.Or(o.ID, o.SID)))
	}
	rec, err = s.lifecycleClose(LifecycleClose{
		ID: rec.ID, Owner: rec.Owner, KeepBranch: o.KeepBranch, Force: o.Force,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	return LifecycleCloseResult{Lifecycle: rec}, nil
}

// doLifecycleReap sweeps the lifecycles a filter selects.
func (s *Server) doLifecycleReap(req Request, peer string, _ *keptConn) (any, error) {
	if req.LifecycleReap == nil {
		return nil, errors.New("rex: lifecycle.reap requires options")
	}
	o := *req.LifecycleReap
	if peer != "" && strings.TrimSpace(o.Owner) == "" {
		// A sweep a remote peer asks must name the owner it sweeps: the
		// namespace alone cannot tell one peer's owners apart.
		return nil, errors.New("rex: lifecycle.reap from another machine needs an owner")
	}
	reaped, skipped, err := s.lifecycleReap(LifecycleReap{
		LifecycleFilter: LifecycleFilter{
			Owner: lifecycleOwnerForPeer(peer, o.Owner), Prefix: o.Prefix,
			States: lifecycleStateFilter(o.States), ProjectID: o.ProjectID, Space: o.Space,
		},
		IdleFor:       time.Duration(o.IdleForMs) * time.Millisecond,
		IncludeFailed: o.IncludeFailed, Force: o.Force, DryRun: o.DryRun,
	})
	if err != nil {
		return nil, lifecycleWireError(err)
	}
	if reaped == nil {
		reaped = []string{}
	}
	if skipped == nil {
		skipped = []string{}
	}
	return LifecycleReapResult{Reaped: reaped, Skipped: skipped}, nil
}
