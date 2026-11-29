//go:build darwin || linux || windows

package rex

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"gorex/internal/layout"
)

// The lifecycle protocol owns the tabs the server creates for callers: one
// record per tab, driven through a state machine, placed in the layout in one
// commit, rolled back before ready, and kept across an upgrade
// (docs/MOD-017-lifecycle.md).

// LifecycleState is where a lifecycle is in its state machine.
type LifecycleState string

const (
	LifecyclePending        LifecycleState = "pending"
	LifecycleSpawning       LifecycleState = "spawning"
	LifecycleAwaitingPrompt LifecycleState = "awaiting_prompt"
	LifecycleReady          LifecycleState = "ready"
	LifecycleBusy           LifecycleState = "busy"
	LifecycleIdle           LifecycleState = "idle"
	LifecycleClosing        LifecycleState = "closing"
	LifecycleClosed         LifecycleState = "closed"
	LifecycleFailed         LifecycleState = "failed"
)

// String names a state, for the answers that report one.
func (st LifecycleState) String() string { return string(st) }

// Terminal tells a state no transition leaves.
func (st LifecycleState) Terminal() bool {
	return st == LifecycleClosed || st == LifecycleFailed
}

// Settled tells a state ready reached: the tab's panes hold work worth
// keeping, so a later failure does not roll them back.
func (st LifecycleState) Settled() bool {
	return st == LifecycleReady || st == LifecycleBusy || st == LifecycleIdle
}

// LifecyclePane is one pane of a lifecycle's tab.
type LifecyclePane struct {
	Role     string   `json:"role,omitempty"`
	PaneID   string   `json:"pane_id,omitempty"`
	SID      string   `json:"sid,omitempty"`
	Label    string   `json:"label,omitempty"`
	Command  []string `json:"command,omitempty"`
	PID      int      `json:"pid,omitempty"`
	Exited   bool     `json:"exited,omitempty"`
	ExitCode int      `json:"exit_code,omitempty"`
}

// LifecycleAgent is the agent a lifecycle's primary pane runs.
type LifecycleAgent struct {
	ID               string `json:"id,omitempty"`
	Mode             string `json:"mode,omitempty"`
	AgentSession     string `json:"agent_session,omitempty"`
	Resumed          bool   `json:"resumed,omitempty"`
	TranscriptOffset int64  `json:"transcript_offset,omitempty"`
}

// LifecyclePlacement says where a spawn put its tab.
type LifecyclePlacement struct {
	Mode       string `json:"mode,omitempty"`
	AfterTabID string `json:"after_tab_id,omitempty"`
	Focus      bool   `json:"focus,omitempty"`
}

// Lifecycle is the server's record of one managed tab.
type Lifecycle struct {
	ID        string         `json:"id"`
	Owner     string         `json:"owner"`
	Principal string         `json:"principal,omitempty"`
	Kind      string         `json:"kind"`
	State     LifecycleState `json:"state"`
	Substatus string         `json:"substatus,omitempty"`
	Seq       uint64         `json:"seq"`
	SpecHash  string         `json:"spec_hash,omitempty"`

	Dir       string `json:"dir,omitempty"`
	Space     string `json:"space,omitempty"`
	ProjectID string `json:"project_id,omitempty"`
	TabID     string `json:"tab_id,omitempty"`

	Placement LifecyclePlacement `json:"placement,omitempty"`
	Panes     []LifecyclePane    `json:"panes,omitempty"`
	Agent     LifecycleAgent     `json:"agent,omitempty"`

	Prompt           string    `json:"prompt,omitempty"`
	Turn             int       `json:"turn,omitempty"`
	Result           string    `json:"result,omitempty"`
	RawCapture       string    `json:"raw_capture,omitempty"`
	Error            string    `json:"error,omitempty"`
	ErrorCode        string    `json:"error_code,omitempty"`
	RolledBack       bool      `json:"rolled_back,omitempty"`
	Keep             bool      `json:"keep,omitempty"`
	KeepBranch       bool      `json:"keep_branch,omitempty"`
	Branch           string    `json:"branch,omitempty"`
	TTLMs            int64     `json:"ttl_ms,omitempty"`
	Deadline         time.Time `json:"deadline,omitzero"`
	CancelOnDeadline bool      `json:"cancel_on_deadline,omitempty"`
	ParentSession    string    `json:"parent_session,omitempty"`
	TookOverAt       time.Time `json:"took_over_at,omitzero"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (l *Lifecycle) clone() *Lifecycle {
	if l == nil {
		return nil
	}
	c := *l
	c.Panes = append([]LifecyclePane(nil), l.Panes...)
	for i := range c.Panes {
		c.Panes[i].Command = append([]string(nil), l.Panes[i].Command...)
	}
	return &c
}

// PrimarySID is the session of the pane that tells the lifecycle busy from
// idle; the other panes are rolled back and closed with it.
func (l *Lifecycle) PrimarySID() string {
	for _, p := range l.Panes {
		if p.Role == "primary" && p.SID != "" {
			return p.SID
		}
	}
	if len(l.Panes) > 0 {
		return l.Panes[0].SID
	}
	return ""
}

// lifecycleChangePayload is the body of a gorex.lifecycle_changed event.
type lifecycleChangePayload struct {
	ID            string         `json:"id"`
	Owner         string         `json:"owner"`
	PreviousState LifecycleState `json:"previous_state,omitempty"`
	State         LifecycleState `json:"state"`
	Substatus     string         `json:"substatus,omitempty"`
	LifecycleSeq  uint64         `json:"lifecycle_seq"`
	ProjectID     string         `json:"project_id,omitempty"`
	TabID         string         `json:"tab_id,omitempty"`
	PaneIDs       []string       `json:"pane_ids,omitempty"`
	Turn          int            `json:"turn,omitempty"`
	ErrorCode     string         `json:"error_code,omitempty"`
	Error         string         `json:"error,omitempty"`
	RolledBack    bool           `json:"rolled_back,omitempty"`
	RawCapture    string         `json:"raw_capture,omitempty"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// lifecycleChange is one transition, published to the server's watchers in
// the shape of the "gorex.lifecycle_changed" event (docs/MOD-017-lifecycle.md).
type lifecycleChange struct {
	Type      string                 `json:"type"`
	Seq       uint64                 `json:"seq"`
	SessionID string                 `json:"session_id,omitempty"`
	Payload   lifecycleChangePayload `json:"payload"`
}

// lifecycleEntry is a Lifecycle and the server's live state of it: the
// delegated run of an agent, the channel each transition closes to wake
// waiters, and the hash of the last turn's prompt.
type lifecycleEntry struct {
	rec        *Lifecycle
	run        *delegatedRun
	wake       chan struct{}
	turn       <-chan struct{}
	turnHash   string
	delivering bool
	closing    bool
}

// lifecycleRunState is what a handoff keeps of an agent lifecycle's
// transcript tailing and turn state, so the server after it goes on from the
// same byte.
type lifecycleRunState struct {
	FilePath     string    `json:"filePath,omitempty"`
	FileOffset   int64     `json:"fileOffset,omitempty"`
	StartedAt    time.Time `json:"startedAt"`
	ExcludeFiles []string  `json:"excludeFiles,omitempty"`
	Resumed      bool      `json:"resumed,omitempty"`
	Status       string    `json:"status,omitempty"`
	Result       string    `json:"result,omitempty"`
	ErrText      string    `json:"errText,omitempty"`
	TurnSeq      int       `json:"turnSeq,omitempty"`
	PromptCount  int       `json:"promptCount,omitempty"`
}

// lifecycleState is a lifecycle in a handoff: its record and, for an agent,
// what its tailer needs.
type lifecycleState struct {
	Record *Lifecycle         `json:"record"`
	Run    *lifecycleRunState `json:"run,omitempty"`
}

// LifecyclePaneSpec is a pane of a spawn's tab, or a split of two.
type LifecyclePaneSpec struct {
	Role    string          `json:"role,omitempty"`
	Label   string          `json:"label,omitempty"`
	Command []string        `json:"command,omitempty"`
	Dir     string          `json:"dir,omitempty"`
	Split   *LifecycleSplit `json:"split,omitempty"`
}

// LifecycleSplit is a split of a spawn's tab: Vertical stacks A over B,
// else A is left of B.
type LifecycleSplit struct {
	Vertical bool               `json:"vertical,omitempty"`
	Ratio    float32            `json:"ratio,omitempty"`
	A        *LifecyclePaneSpec `json:"a,omitempty"`
	B        *LifecyclePaneSpec `json:"b,omitempty"`
}

// LifecycleAgentSpec is the agent a spawn starts.
type LifecycleAgentSpec struct {
	ID     string `json:"id,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Resume string `json:"resume,omitempty"`
}

// LifecycleSpawn is a request to create one managed tab and its sessions.
type LifecycleSpawn struct {
	ID            string
	Owner         string
	Principal     string
	Kind          string // "agent" or "shell"
	Dir           string
	Name          string
	ProjectID     string
	Space         string
	CreateProject bool
	// Panes is the tab's tree of panes; nil makes one primary pane.
	Panes *LifecyclePaneSpec
	Agent LifecycleAgentSpec
	// Prompt is the first turn's prompt; empty makes no turn.
	Prompt             string
	Keep               bool
	KeepBranch         bool
	Branch             string
	TTLMs              int64
	Deadline           time.Time
	CancelOnDeadline   bool
	ParentSession      string
	Placement          LifecyclePlacement
	RecreateIfTerminal bool
	// WaitUntil is the state spawn returns at: "ready" (the default),
	// "spawning", or "idle". A failed spawn returns at its failure.
	WaitUntil string

	// peer is the remote client that started the tab, "" for this machine.
	peer string
	// agentBin and mode are resolved by a caller that did so already.
	agentBin string
	mode     string
}

// LifecycleSend is a request to deliver a warm prompt to an agent lifecycle.
type LifecycleSend struct {
	ID              string
	Owner           string
	Prompt          string
	Turn            int
	Async           bool
	Timeout         time.Duration
	CancelOnTimeout bool
}

// LifecycleGet is a lookup by ID and Owner, else by the session id or tab id
// of a lifecycle.
type LifecycleGet struct {
	ID    string
	Owner string
	SID   string
	TabID string
}

// LifecycleFilter selects the lifecycles list, close and reap look at.
type LifecycleFilter struct {
	Owner     string
	Prefix    string
	States    []LifecycleState
	ProjectID string
	Space     string
}

// LifecycleMove moves a lifecycle's tab across projects, spaces, or tab order
// while preserving its ID, TabID, and PaneIDs.
type LifecycleMove struct {
	ID          string
	Owner       string
	ProjectID   *string
	Space       *string
	BeforeTabID string
}

// LifecycleClose is a request to end a lifecycle's tab.
type LifecycleClose struct {
	ID    string
	Owner string
	SID   string
	Force bool
	// KeepBranch keeps the worktree the lifecycle ran in, recording the
	// branch on the tombstone only: the caller's `close --keep-branch`.
	KeepBranch bool
	// keepWorktree keeps the worktree a lifecycle ran in, for the server's
	// own closes (a delegate that finished, a timeout): a caller's close
	// always tries to remove it.
	keepWorktree bool
}

// LifecycleReap sweeps the lifecycles matching its filter.
type LifecycleReap struct {
	LifecycleFilter
	// IdleFor reaps an idle lifecycle not updated for this long; 0 reaps
	// only lifecycles whose own TTLMs expired.
	IdleFor time.Duration
	// IncludeFailed also evicts failed tombstones.
	IncludeFailed bool
	// Force reaps a lifecycle a human took over or one marked Keep.
	Force  bool
	DryRun bool
}

// LifecycleConflictError is a spawn of an (owner, id) that another spec
// reserved.
type LifecycleConflictError struct {
	Existing *Lifecycle
}

func (e *LifecycleConflictError) Error() string {
	return fmt.Sprintf("rex: lifecycle %q was spawned with different options", e.Existing.ID)
}

const (
	// lifecycleTombstoneTTL and lifecycleTombstoneMax bound the terminal
	// records kept addressable by (owner, id): 24 hours, and the newest
	// 1,000 per host.
	lifecycleTombstoneTTL = 24 * time.Hour
	lifecycleTombstoneMax = 1000
	// lifecycleRawCapture is how much of a failed pane's screen a record
	// keeps.
	lifecycleRawCapture = 16 << 10
)

// lifecycleReapEvery is how often the server closes the lifecycles whose
// ttl_ms expired (lifecycleTTLReaper).
var lifecycleReapEvery = time.Minute

func lifecycleKey(owner, id string) string { return owner + "\x00" + id }

func (s *Server) lifecycleEntryOf(key string) *lifecycleEntry {
	return s.lifecycles[key]
}

// lifecycleBySID finds the lifecycle a session is a pane of.
func (s *Server) lifecycleBySID(sid string) *lifecycleEntry {
	if sid == "" {
		return nil
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	for _, e := range s.lifecycles {
		for _, p := range e.rec.Panes {
			if p.SID == sid {
				return e
			}
		}
	}
	return nil
}

// lifecycleByTab finds the lifecycle of a tab.
func (s *Server) lifecycleByTab(tabID string) *lifecycleEntry {
	if tabID == "" {
		return nil
	}
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	for _, e := range s.lifecycles {
		if e.rec.TabID == tabID {
			return e
		}
	}
	return nil
}

// watchLifecycles receives every transition from now on, until stop. A
// watcher that does not keep up loses the transitions beyond its buffer, as
// the record it reads next holds their state.
func (s *Server) watchLifecycles(buffer int) (<-chan lifecycleChange, func()) {
	ch := make(chan lifecycleChange, buffer)
	s.lifecycleMu.Lock()
	if s.lifecycleSubs == nil {
		s.lifecycleSubs = map[chan lifecycleChange]struct{}{}
	}
	s.lifecycleSubs[ch] = struct{}{}
	s.lifecycleMu.Unlock()
	return ch, func() {
		s.lifecycleMu.Lock()
		delete(s.lifecycleSubs, ch)
		s.lifecycleMu.Unlock()
	}
}

// lifecycleEventLocked builds the change of e from prev, for a caller that
// holds lifecycleMu.
func (s *Server) lifecycleEventLocked(e *lifecycleEntry, prev LifecycleState) (lifecycleChange, []chan lifecycleChange, *Lifecycle) {
	s.lifecycleEventSeq++
	snap := e.rec.clone()
	ev := lifecycleChange{
		Type:      "gorex.lifecycle_changed",
		Seq:       s.lifecycleEventSeq,
		SessionID: snap.ProjectID,
		Payload: lifecycleChangePayload{
			ID: snap.ID, Owner: snap.Owner, PreviousState: prev, State: snap.State,
			Substatus: snap.Substatus, LifecycleSeq: snap.Seq, ProjectID: snap.ProjectID,
			TabID: snap.TabID, Turn: snap.Turn, ErrorCode: snap.ErrorCode, Error: snap.Error,
			RolledBack: snap.RolledBack, RawCapture: snap.RawCapture, UpdatedAt: snap.UpdatedAt,
		},
	}
	for _, p := range snap.Panes {
		if p.PaneID != "" {
			ev.Payload.PaneIDs = append(ev.Payload.PaneIDs, p.PaneID)
		}
	}
	subs := make([]chan lifecycleChange, 0, len(s.lifecycleSubs))
	for ch := range s.lifecycleSubs {
		subs = append(subs, ch)
	}
	return ev, subs, snap
}

// setLifecycleState moves e to state, changes the record further as change
// says, counts up its seq, wakes its waiters, publishes the transition and
// journals it.
func (s *Server) setLifecycleState(e *lifecycleEntry, state LifecycleState, change func(l *Lifecycle)) {
	s.setLifecycleStateFrom(e, nil, state, change)
}

// setLifecycleStateFrom is setLifecycleState for a transition that only
// leaves the states in from (every state when from is empty): the check and
// the change happen in one step, so two goroutines that see the same turn
// end make one transition and publish one event. It reports whether the
// transition happened.
func (s *Server) setLifecycleStateFrom(e *lifecycleEntry, from []LifecycleState, state LifecycleState, change func(l *Lifecycle)) bool {
	s.lifecycleMu.Lock()
	if len(from) > 0 && !slices.Contains(from, e.rec.State) {
		s.lifecycleMu.Unlock()
		return false
	}
	prev := e.rec.State
	e.rec.State = state
	e.rec.Seq++
	e.rec.UpdatedAt = time.Now().UTC()
	if change != nil {
		change(e.rec)
	}
	ev, subs, snap := s.lifecycleEventLocked(e, prev)
	close(e.wake)
	e.wake = make(chan struct{})
	s.evictLifecycleTombstonesLocked(e.rec.UpdatedAt)
	s.lifecycleMu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
	s.publishLifecycle(snap, prev)
	s.journalLifecycle(snap)
	return true
}

// wakeLifecycle wakes any caller waiting on e without changing its state.
func (s *Server) wakeLifecycle(e *lifecycleEntry) {
	s.lifecycleMu.Lock()
	close(e.wake)
	e.wake = make(chan struct{})
	s.lifecycleMu.Unlock()
}

// evictLifecycleTombstonesLocked drops the terminal records past the TTL or
// beyond the cap, oldest first, for a caller that holds lifecycleMu.
func (s *Server) evictLifecycleTombstonesLocked(now time.Time) {
	if len(s.lifecycles) == 0 {
		return
	}
	var tombs []*lifecycleEntry
	for _, e := range s.lifecycles {
		if e.rec.State.Terminal() {
			tombs = append(tombs, e)
		}
	}
	if len(tombs) == 0 {
		return
	}
	sort.Slice(tombs, func(i, j int) bool {
		if !tombs[i].rec.UpdatedAt.Equal(tombs[j].rec.UpdatedAt) {
			return tombs[i].rec.UpdatedAt.After(tombs[j].rec.UpdatedAt)
		}
		return tombs[i].rec.ID > tombs[j].rec.ID
	})
	for i, e := range tombs {
		if i < lifecycleTombstoneMax && now.Sub(e.rec.UpdatedAt) <= lifecycleTombstoneTTL {
			continue
		}
		delete(s.lifecycles, lifecycleKey(e.rec.Owner, e.rec.ID))
	}
}

// waitLifecycle waits for pred to hold of e, at most maxWait.
func (s *Server) waitLifecycle(e *lifecycleEntry, pred func(*Lifecycle) bool, maxWait time.Duration) bool {
	deadline := time.Now().Add(maxWait)
	for {
		s.lifecycleMu.Lock()
		ok := pred(e.rec)
		wake := e.wake
		s.lifecycleMu.Unlock()
		if ok {
			return true
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return false
		}
		select {
		case <-wake:
		case <-time.After(remain):
			return false
		}
	}
}

// lifecycleSnapshot returns a copy of e's record.
func (s *Server) lifecycleSnapshot(e *lifecycleEntry) *Lifecycle {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	return e.rec.clone()
}

// lifecycleStateOf returns e's state.
func (s *Server) lifecycleStateOf(e *lifecycleEntry) LifecycleState {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	return e.rec.State
}

// lifecycleWaitTurn waits for the running turn of e without reading fields
// outside lifecycleMu.
func (s *Server) lifecycleWaitTurn(e *lifecycleEntry, timeout time.Duration, cancelOnTimeout bool) DelegateResult {
	s.lifecycleMu.Lock()
	run := e.run
	sid := e.rec.PrimarySID()
	turnCh := e.turn
	s.lifecycleMu.Unlock()
	if run == nil {
		return s.lifecycleResult(e)
	}
	ss, _ := s.session(sid)
	return s.waitDelegateTurn(run, ss, turnCh, timeout, cancelOnTimeout)
}

// lifecycleTookOver latches a human takeover on the lifecycle of sid
// (docs/DSK-016-agent-pane-highlight.md): reap and close leave it alone.
func (s *Server) lifecycleTookOver(sid string, at time.Time) {
	e := s.lifecycleBySID(sid)
	if e == nil {
		return
	}
	s.lifecycleMu.Lock()
	if e.rec.TookOverAt.IsZero() {
		e.rec.TookOverAt = at.UTC()
	}
	rec := e.rec.clone()
	s.lifecycleMu.Unlock()
	s.journalLifecycle(rec)
}

// lifecycleTurnDone moves an agent lifecycle on when its turn ended.
func (s *Server) lifecycleTurnDone(d *delegatedRun, status string) {
	e := s.lifecycleBySID(d.sid)
	if e == nil {
		return
	}
	switch status {
	case "completed":
		s.setLifecycleStateFrom(e, []LifecycleState{LifecycleBusy}, LifecycleIdle, func(l *Lifecycle) {
			l.Substatus, l.Error, l.ErrorCode = "", "", ""
			d.mu.Lock()
			l.Result = d.result
			d.mu.Unlock()
		})
	case "failed":
		var raw string
		if ss, err := s.session(d.sid); err == nil {
			raw = truncateTail(sessionPlainText(ss), lifecycleRawCapture)
		}
		s.setLifecycleStateFrom(e, []LifecycleState{LifecycleBusy, LifecycleReady, LifecycleIdle}, LifecycleFailed, func(l *Lifecycle) {
			l.RolledBack = false
			l.ErrorCode = "turn_failed"
			d.mu.Lock()
			l.Error = d.errText
			d.mu.Unlock()
			if l.RawCapture == "" && raw != "" {
				l.RawCapture = raw
			}
		})
	case "blocked":
		s.setLifecycleStateFrom(e, []LifecycleState{LifecycleBusy}, LifecycleBusy, func(l *Lifecycle) {
			l.Substatus = "blocked"
			d.mu.Lock()
			l.Error = d.errText
			d.mu.Unlock()
		})
	}
}

// lifecycleSettleTurn settles a turn that ended before spawn or send marked
// the lifecycle busy: the tailer finishes fast, and the transition to busy
// must not hide that it already completed.
func (s *Server) lifecycleSettleTurn(d *delegatedRun) {
	if d == nil {
		return
	}
	d.mu.Lock()
	status := d.status
	d.mu.Unlock()
	switch status {
	case "running":
		return
	case "blocked":
		s.lifecycleTurnDone(d, "blocked")
		return
	}
	s.lifecycleTurnDone(d, status)
}

// lifecycleAgentProgress keeps a record's agent session and transcript
// offset current, so a handoff and a crash's recovery start at the last byte.
func (s *Server) lifecycleAgentProgress(sid, agentSession string, offset int64) {
	e := s.lifecycleBySID(sid)
	if e == nil {
		return
	}
	s.lifecycleMu.Lock()
	if agentSession != "" {
		e.rec.Agent.AgentSession = agentSession
	}
	e.rec.Agent.TranscriptOffset = offset
	s.lifecycleMu.Unlock()
}

// lifecyclePaneExited updates the exited pane's status and drives settled
// shell or multi-pane exits (busy/idle follows the primary pane; secondary
// exits do not fail a live primary).
func (s *Server) lifecyclePaneExited(ss *session) {
	if ss == nil {
		return
	}
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	if stopping {
		return
	}
	e := s.lifecycleBySID(ss.id)
	if e == nil {
		return
	}
	in := ss.info()
	s.lifecycleMu.Lock()
	allExited := len(e.rec.Panes) > 0
	for i := range e.rec.Panes {
		if e.rec.Panes[i].SID == ss.id {
			e.rec.Panes[i].Exited = true
			e.rec.Panes[i].ExitCode = in.ExitCode
		}
		if !e.rec.Panes[i].Exited {
			allExited = false
		}
	}
	isPrimary := e.rec.PrimarySID() == ss.id
	hasRun := e.run != nil
	state := e.rec.State
	closing := e.closing
	s.lifecycleMu.Unlock()

	if closing || !state.Settled() {
		return
	}
	// Agent primary panes are settled by tailDelegate after draining the
	// last transcript lines on <-ss.done.
	if isPrimary && hasRun {
		return
	}
	if isPrimary && in.ExitCode != 0 {
		raw := truncateTail(sessionPlainText(ss), lifecycleRawCapture)
		s.setLifecycleState(e, LifecycleFailed, func(l *Lifecycle) {
			l.RolledBack = false
			l.ErrorCode = "child_exited"
			l.Error = fmt.Sprintf("the lifecycle's primary pane exited with code %d", in.ExitCode)
			if l.RawCapture == "" {
				l.RawCapture = raw
			}
		})
		return
	}
	if allExited && in.ExitCode == 0 {
		s.setLifecycleState(e, LifecycleClosing, nil)
		s.setLifecycleState(e, LifecycleClosed, nil)
	}
}

// lifecyclePrimaryAgentExited runs in tailDelegate after the final transcript
// poll when the primary agent session exits.
func (s *Server) lifecyclePrimaryAgentExited(d *delegatedRun, ss *session) {
	if d == nil || ss == nil {
		return
	}
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	if stopping {
		return
	}
	e := s.lifecycleBySID(d.sid)
	if e == nil {
		return
	}
	in := ss.info()
	s.lifecycleMu.Lock()
	allExited := len(e.rec.Panes) > 0
	for i := range e.rec.Panes {
		if e.rec.Panes[i].SID == ss.id {
			e.rec.Panes[i].Exited = true
			e.rec.Panes[i].ExitCode = in.ExitCode
		}
		if !e.rec.Panes[i].Exited {
			allExited = false
		}
	}
	state := e.rec.State
	closing := e.closing
	s.lifecycleMu.Unlock()

	if closing || !state.Settled() {
		return
	}
	if in.ExitCode != 0 {
		raw := truncateTail(sessionPlainText(ss), lifecycleRawCapture)
		s.setLifecycleState(e, LifecycleFailed, func(l *Lifecycle) {
			l.RolledBack = false
			l.ErrorCode = "child_exited"
			if l.Error == "" {
				l.Error = fmt.Sprintf("the lifecycle's primary pane exited with code %d", in.ExitCode)
			}
			if l.RawCapture == "" {
				l.RawCapture = raw
			}
		})
		return
	}
	if allExited {
		s.setLifecycleState(e, LifecycleClosing, nil)
		s.setLifecycleState(e, LifecycleClosed, nil)
	}
}

// lifecycleClosingPanes marks lifecycles whose remaining panes are being
// closed by a client or layout command (pane.close, tab.close, kill) as
// closing, so their PTY exits record closed rather than child_exited.
func (s *Server) lifecycleClosingPanes(sids []string) {
	if len(sids) == 0 {
		return
	}
	closingSID := make(map[string]bool, len(sids))
	for _, sid := range sids {
		closingSID[sid] = true
	}
	s.lifecycleMu.Lock()
	var toClose []*lifecycleEntry
	var stopRuns []*lifecycleEntry
	seen := map[*lifecycleEntry]bool{}
	for _, e := range s.lifecycles {
		if e.rec.State.Terminal() || seen[e] {
			continue
		}
		hit := false
		allGone := len(e.rec.Panes) > 0
		primaryGone := false
		primary := e.rec.PrimarySID()
		for i := range e.rec.Panes {
			sid := e.rec.Panes[i].SID
			if closingSID[sid] {
				e.rec.Panes[i].Exited = true
				hit = true
				if sid == primary {
					primaryGone = true
				}
			}
			if !e.rec.Panes[i].Exited {
				allGone = false
			}
		}
		if !hit {
			continue
		}
		seen[e] = true
		if primaryGone {
			stopRuns = append(stopRuns, e)
		}
		if allGone {
			e.closing = true
			toClose = append(toClose, e)
		}
	}
	s.lifecycleMu.Unlock()

	for _, e := range stopRuns {
		s.forgetLifecycleRun(e)
	}
	for _, e := range toClose {
		s.forgetLifecycleRun(e)
		if st := s.lifecycleStateOf(e); !st.Terminal() && st != LifecycleClosing {
			s.setLifecycleState(e, LifecycleClosing, func(l *Lifecycle) { l.Error, l.ErrorCode = "", "" })
		}
	}
}

// lifecycleClosedPanes finishes lifecycles that lifecycleClosingPanes put
// into closing once endAll has reaped their PTYs.
func (s *Server) lifecycleClosedPanes(sids []string) {
	if len(sids) == 0 {
		return
	}
	seen := map[*lifecycleEntry]bool{}
	for _, sid := range sids {
		e := s.lifecycleBySID(sid)
		if e == nil || seen[e] {
			continue
		}
		seen[e] = true
		s.lifecycleMu.Lock()
		closing := e.closing
		state := e.rec.State
		if closing && state == LifecycleClosing {
			e.closing = false
		}
		s.lifecycleMu.Unlock()
		if closing && state == LifecycleClosing {
			s.setLifecycleState(e, LifecycleClosed, nil)
		}
	}
}

// syncLifecycleLocations keeps ProjectID and Space aligned on active
// lifecycles when layout commands move tabs or rename spaces.
func (s *Server) syncLifecycleLocations() {
	s.lifecycleMu.Lock()
	hasActive := false
	for _, e := range s.lifecycles {
		if !e.rec.State.Terminal() && e.rec.TabID != "" {
			hasActive = true
			break
		}
	}
	s.lifecycleMu.Unlock()
	if !hasActive {
		return
	}

	s.mu.Lock()
	raw := s.layout
	s.mu.Unlock()
	if len(raw) == 0 {
		return
	}
	st := layout.Parse(raw)
	type loc struct{ projectID, space string }
	tabs := map[string]loc{}
	for i := range st.Sessions {
		w := &st.Sessions[i]
		for j := range w.Tabs {
			tabs[w.Tabs[j].ID] = loc{projectID: w.ID, space: w.Space}
		}
	}

	s.lifecycleMu.Lock()
	for _, e := range s.lifecycles {
		if e.rec.State.Terminal() || e.rec.TabID == "" {
			continue
		}
		if where, ok := tabs[e.rec.TabID]; ok {
			e.rec.ProjectID = where.projectID
			e.rec.Space = where.space
		}
	}
	s.lifecycleMu.Unlock()
}

// forgetLifecycleRun drops an agent lifecycle's turn tracking and tailer.
func (s *Server) forgetLifecycleRun(e *lifecycleEntry) {
	s.lifecycleMu.Lock()
	run := e.run
	e.run = nil
	s.lifecycleMu.Unlock()
	if run != nil {
		run.stop()
		s.forgetDelegate(run.sid)
	}
}

// beginLifecycleDelivery marks prompt delivery in flight, which an upgrade
// waits for before it writes the handoff.
func (s *Server) beginLifecycleDelivery(e *lifecycleEntry) {
	s.lifecycleMu.Lock()
	e.delivering = true
	s.lifecycleMu.Unlock()
}

func (s *Server) endLifecycleDelivery(e *lifecycleEntry) {
	s.lifecycleMu.Lock()
	e.delivering = false
	s.lifecycleMu.Unlock()
}

// drainLifecycles waits, at most maxWait, for the prompt deliveries in
// flight to settle, so that a handoff records a state that is not mid-paste.
func (s *Server) drainLifecycles(maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for {
		s.lifecycleMu.Lock()
		busy := false
		for _, e := range s.lifecycles {
			if e.delivering {
				busy = true
				break
			}
		}
		s.lifecycleMu.Unlock()
		if !busy || !time.Now().Before(deadline) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// lifecycleSpawn creates one managed tab, or returns the record of the same
// (owner, id) that another spawn made (docs/MOD-017-lifecycle.md). created
// tells which. A spawn whose spec differs returns a LifecycleConflictError.
func (s *Server) lifecycleSpawn(op LifecycleSpawn) (*lifecycleEntry, bool, error) {
	owner := strings.TrimSpace(op.Owner)
	if owner == "" {
		owner = "local"
	}
	id := strings.TrimSpace(op.ID)
	if id == "" {
		id = "del-" + newDelegateUUID()
	}
	kind := op.Kind
	if kind == "" {
		kind = "agent"
	}
	if kind != "agent" && kind != "shell" {
		return nil, false, fmt.Errorf("rex: lifecycle kind %q (want agent or shell)", kind)
	}
	home, _ := s.homeDir()
	mode := op.mode
	if mode == "" {
		mode = op.Agent.Mode
	}
	if mode == "" {
		mode = "full"
	}
	if kind == "agent" && mode != "full" && mode != "read-only" && mode != "yolo" {
		return nil, false, fmt.Errorf("rex: invalid delegate mode %q (want full, read-only, or yolo)", mode)
	}
	explicitDir := strings.TrimSpace(op.Dir) != ""
	dir := strings.TrimSpace(op.Dir)
	if !explicitDir {
		dir = home
	}
	requestedAgent := ""
	if kind == "agent" {
		requestedAgent = cmp.Or(strings.TrimSpace(op.Agent.ID), "auto")
	}

	hash := lifecycleSpecHash(kind, dir, op.ProjectID, op.Panes, requestedAgent, mode, op.Agent.Resume, op.Prompt)

	now := time.Now().UTC()
	key := lifecycleKey(owner, id)
	s.lifecycleMu.Lock()
	s.evictLifecycleTombstonesLocked(now)
	if e := s.lifecycleEntryOf(key); e != nil {
		if e.rec.State.Terminal() && op.RecreateIfTerminal {
			delete(s.lifecycles, key)
		} else {
			same := e.rec.SpecHash == hash
			snap := e.rec.clone()
			s.lifecycleMu.Unlock()
			if !same {
				return e, false, &LifecycleConflictError{Existing: snap}
			}
			s.attachLifecycle(e, op.WaitUntil)
			return e, false, nil
		}
	}
	rec := &Lifecycle{
		ID: id, Owner: owner, Principal: cmp.Or(op.Principal, "local"), Kind: kind,
		SpecHash: hash, Dir: dir, ProjectID: op.ProjectID, Space: op.Space, Placement: op.Placement,
		Prompt: op.Prompt, Keep: op.Keep, KeepBranch: op.KeepBranch, Branch: op.Branch,
		TTLMs: op.TTLMs, Deadline: op.Deadline, CancelOnDeadline: op.CancelOnDeadline,
		ParentSession: op.ParentSession, CreatedAt: now, UpdatedAt: now,
		Agent: LifecycleAgent{ID: op.Agent.ID, Mode: mode, Resumed: op.Agent.Resume != ""},
	}
	if kind == "shell" {
		rec.Agent = LifecycleAgent{}
	}
	e := &lifecycleEntry{rec: rec, wake: make(chan struct{})}
	if s.lifecycles == nil {
		s.lifecycles = map[string]*lifecycleEntry{}
	}
	s.lifecycles[key] = e
	s.lifecycleMu.Unlock()
	// The reservation itself is the pending transition, from no state.
	s.setLifecycleState(e, LifecyclePending, nil)

	s.spawnLifecycle(e, op, spawnSetup{
		kind: kind, dir: dir, explicitDir: explicitDir, home: home, mode: mode,
	})
	s.attachLifecycle(e, op.WaitUntil)
	return e, true, nil
}

// spawnSetup is what a spawn resolved before placing its tab.
type spawnSetup struct {
	kind         string
	dir, home    string
	explicitDir  bool
	mode         string
	agentID      string
	agentSession string
	resumed      bool
	cmd, env     []string
	adapter      agentTranscript
	excludeFiles map[string]struct{}
}

func lifecycleReached(l *Lifecycle, waitUntil string) bool {
	switch waitUntil {
	case "spawning":
		return l.TabID != "" || l.State.Terminal()
	case "idle":
		return l.State == LifecycleIdle || (l.State == LifecycleBusy && l.Substatus == "blocked") || l.State.Terminal()
	default:
		return l.State.Settled() || l.State.Terminal()
	}
}

// attachLifecycle waits for an in-flight spawn of the same (owner, id) to
// reach waitUntil.
func (s *Server) attachLifecycle(e *lifecycleEntry, waitUntil string) {
	if waitUntil == "" {
		waitUntil = "ready"
	}
	s.waitLifecycle(e, func(l *Lifecycle) bool {
		return lifecycleReached(l, waitUntil)
	}, delegateReadyWait+delegateDefaultTimout)
}

// spawnLifecycle places the tab of e in one commit, starts its agent, and
// delivers the first prompt, rolling back whatever this spawn created when
// any of it fails before ready (#1285).
func (s *Server) spawnLifecycle(e *lifecycleEntry, op LifecycleSpawn, setup spawnSetup) {
	if !op.Deadline.IsZero() && !time.Now().Before(op.Deadline) {
		s.failLifecycle(e, "deadline_exceeded", "spawn deadline exceeded before starting", true, "")
		return
	}

	dir := setup.dir
	if setup.explicitDir {
		cleaned, code, msg := projectDir(dir)
		if code != "" {
			s.failLifecycle(e, code, msg, true, "")
			return
		}
		dir = cleaned
		setup.dir = dir
		s.lifecycleMu.Lock()
		e.rec.Dir = dir
		s.lifecycleMu.Unlock()
	}

	if setup.kind == "agent" {
		var err error
		agentID, agentBin := op.Agent.ID, op.agentBin
		if agentBin == "" {
			agentID, agentBin, err = resolveDelegateAgent(op.Agent.ID, setup.mode, setup.home, s.spawner().shell())
			if err != nil {
				s.failLifecycle(e, "agent_not_found", err.Error(), true, "")
				return
			}
		}
		resumed := op.Agent.Resume != ""
		agentSession := op.Agent.Resume
		if agentID == "claude" && agentSession == "" {
			agentSession = newDelegateUUID()
		}
		extraArgs, extraEnv, err := buildDelegateLaunch(agentID, setup.mode, op.Agent.Resume, agentSession)
		if err != nil {
			s.failLifecycle(e, "agent_not_found", err.Error(), true, "")
			return
		}
		setup.agentID = agentID
		setup.agentSession = agentSession
		setup.resumed = resumed
		setup.cmd = agentCommandWithArgs(s.spawner().shell(), agentID, agentBin, extraArgs)
		setup.env = extraEnv
		setup.adapter = transcriptAdapterFor(agentID)
		if setup.adapter != nil && !resumed {
			setup.excludeFiles = setup.adapter.ExistingFiles(dir, setup.home, "")
		}
		s.lifecycleMu.Lock()
		e.rec.Agent.ID = agentID
		e.rec.Agent.AgentSession = agentSession
		e.rec.Agent.Resumed = resumed
		s.lifecycleMu.Unlock()
	}

	s.setLifecycleState(e, LifecycleSpawning, nil)

	s.mu.Lock()
	raw := s.layout
	s.mu.Unlock()
	st := layout.Parse(raw)
	w := lifecycleWorkspace(&st, dir, op.ProjectID)
	cols, rows := 120, 36
	if w.Active >= 0 && w.Active < len(w.Tabs) {
		if c, r := s.area(w.Tabs[w.Active].Root); c > 0 && r > 0 {
			cols, rows = c, r
		}
	} else if c, r := s.largest(w); c > 0 && r > 0 {
		cols, rows = c, r
	}

	leaves := lifecyclePaneLeaves(op.Panes)
	primary := 0
	for i, leaf := range leaves {
		if leaf != nil && leaf.Role == "primary" {
			primary = i
			break
		}
	}

	a := &applying{s: s}
	var started []*session
	killMade := func() {
		sids := make([]string, 0, len(a.made))
		for _, n := range a.made {
			sids = append(sids, n.SID)
		}
		s.endAll(sids)
	}

	for i, leaf := range leaves {
		leafDir := dir
		strict := setup.explicitDir
		var command, env []string
		actor, agentName, parent := "", "", ""
		label := ""
		if leaf != nil {
			if strings.TrimSpace(leaf.Dir) != "" {
				cleaned, code, msg := projectDir(leaf.Dir)
				if code != "" {
					killMade()
					s.failLifecycle(e, code, msg, true, "")
					return
				}
				leafDir = cleaned
				strict = true
			}
			command = leaf.Command
			label = leaf.Label
		}
		if setup.kind == "agent" && i == primary {
			command, env, actor, agentName, parent = setup.cmd, setup.env, ActorDelegate, setup.agentID, op.ParentSession
		}
		ss, err := s.create(CreateOptions{
			Command: command, Dir: leafDir, DirStrict: strict, Env: env, Cols: cols, Rows: rows,
			CreatedBy: actor, Agent: agentName, ParentSession: parent, StampInput: actor != "",
		}, op.peer)
		if err != nil {
			killMade()
			code := "start_failed"
			if strings.Contains(err.Error(), FolderMissing) {
				code = FolderMissing
			}
			s.failLifecycle(e, code, err.Error(), true, "")
			return
		}
		started = append(started, ss)
		if i == primary {
			ss.mu.Lock()
			ss.delegatedFrom = op.ParentSession
			ss.delegatedAgent = setup.agentID
			ss.mu.Unlock()
		}
		in := ss.info()
		a.made = append(a.made, &layout.Node{
			SID: ss.id, Dir: ss.dir, Cols: in.Cols, Rows: in.Rows, Name: layout.PaneName(label),
		})
		pane := LifecyclePane{
			PaneID: ss.id, SID: ss.id, Command: command, PID: in.PID, Exited: in.Exited, ExitCode: in.ExitCode,
		}
		if leaf != nil {
			pane.Role, pane.Label = leaf.Role, leaf.Label
		}
		if i == primary && pane.Role == "" {
			pane.Role = "primary"
		}
		s.lifecycleMu.Lock()
		e.rec.Panes = append(e.rec.Panes, pane)
		s.lifecycleMu.Unlock()
	}

	next := 0
	var tree func(*LifecyclePaneSpec) *layout.Node
	tree = func(p *LifecyclePaneSpec) *layout.Node {
		if p != nil && p.Split != nil {
			left := tree(p.Split.A)
			right := tree(p.Split.B)
			ratio := p.Split.Ratio
			if ratio <= 0 || ratio >= 1 {
				ratio = 0.5
			}
			return &layout.Node{Vertical: p.Split.Vertical, Ratio: ratio, A: left, B: right}
		}
		n := *a.made[next]
		next++
		return &n
	}
	root := tree(op.Panes)
	name := op.Name
	if strings.TrimSpace(name) == "" {
		name = delegateTabName(setup.agentID, op.ParentSession, "", op.Prompt)
		if setup.kind == "shell" {
			name = "shell"
		}
	}
	tab := layout.Tab{ID: layout.NewTabID(), Name: layout.Label(name), Root: root}
	var projectID, space string
	res := s.change(a, func(st *layout.Store) LayoutCommand {
		var w *layout.Workspace
		if op.CreateProject && setup.explicitDir && op.ProjectID == "" {
			if w = st.Project(dir); w == nil {
				colors := make([]string, len(st.Sessions))
				for i, ws := range st.Sessions {
					colors[i] = ws.Color
				}
				spaceLabel := layout.Label(op.Space)
				ws := layout.Workspace{
					ID: layout.NewSpaceID(), Name: cmp.Or(layout.Label(filepath.Base(dir)), dir),
					Color: layout.NextColor(colors), Space: spaceLabel, Dir: dir,
					Layout: layout.Layout{Tabs: []layout.Tab{}},
				}
				st.Sessions = append(st.Sessions, ws)
				carried(st, ws.Space)
				w = &st.Sessions[len(st.Sessions)-1]
			}
		}
		if w == nil {
			w = lifecycleWorkspace(st, dir, op.ProjectID)
		}
		if op.Space != "" && w.Dir != "" {
			w.Space = layout.Label(op.Space)
			carried(st, w.Space)
		}
		a.touch(tab.ID, nil)
		at := afterLocal(w)
		if op.Placement.AfterTabID != "" {
			if i := slices.IndexFunc(w.Tabs, func(x layout.Tab) bool { return x.ID == op.Placement.AfterTabID }); i >= 0 {
				at = i + 1
			}
		}
		insertTab(w, min(at, len(w.Tabs)), tab, op.Placement.Focus)
		projectUsed(w)
		if op.Placement.Focus && !slices.Contains(st.Windows, w.ID) {
			st.Show, st.ShowAt = w.ID, time.Now()
		}
		projectID, space = w.ID, w.Space
		return LayoutCommand{}
	})
	if res.Code != "" {
		// The layout does not name the panes: the processes this spawn
		// started in a.made have no place to live, and no tab is left behind.
		killMade()
		s.failLifecycle(e, "layout_conflict", "the layout kept changing; the tab was not placed", true, "")
		return
	}
	s.lifecycleMu.Lock()
	e.rec.TabID, e.rec.ProjectID, e.rec.Space = tab.ID, projectID, space
	s.lifecycleMu.Unlock()
	s.wakeLifecycle(e)

	primarySS := started[primary]
	if op.WaitUntil == "spawning" {
		go s.driveLifecycleStartup(e, op, setup, primarySS)
		return
	}
	s.driveLifecycleStartup(e, op, setup, primarySS)
}

func (s *Server) driveLifecycleStartup(e *lifecycleEntry, op LifecycleSpawn, setup spawnSetup, primarySS *session) {
	if setup.kind != "agent" {
		s.setLifecycleState(e, LifecycleReady, nil)
		s.setLifecycleState(e, LifecycleIdle, nil)
		return
	}

	run := &delegatedRun{
		sid: primarySS.id, agent: setup.agentID, mode: setup.mode, dir: setup.dir, home: setup.home,
		agentSession: setup.agentSession, resumed: setup.resumed, startedAt: time.Now(),
		adapter: setup.adapter, excludeFiles: setup.excludeFiles, status: "running",
		stopCh: make(chan struct{}),
	}
	s.registerDelegate(run)
	turn := run.beginTurn()
	s.lifecycleMu.Lock()
	e.run, e.turn = run, turn
	s.lifecycleMu.Unlock()

	readyWait := delegateReadyWait
	if !op.Deadline.IsZero() {
		rem := time.Until(op.Deadline)
		if rem <= 0 {
			run.finishTurn("failed", "", "spawn deadline exceeded before TUI settled")
			s.rollbackLifecycle(e, "deadline_exceeded", "spawn deadline exceeded before TUI settled")
			return
		}
		if rem < readyWait {
			readyWait = rem
		}
	}

	waitTUIReady(primarySS, setup.agentID, readyWait)
	if primarySS.info().Exited {
		run.finishTurn("failed", "", "delegated agent exited before accepting prompt")
		s.rollbackLifecycle(e, "child_exited_early", "the delegated agent exited before accepting its prompt")
		return
	}
	if !op.Deadline.IsZero() && !time.Now().Before(op.Deadline) {
		run.finishTurn("failed", "", "spawn deadline exceeded while waiting for TUI")
		s.rollbackLifecycle(e, "deadline_exceeded", "spawn deadline exceeded while waiting for TUI")
		return
	}
	if run.resumed && run.adapter != nil {
		run.seekResumedTranscript(primarySS)
	}
	go s.tailDelegate(run, primarySS)

	if strings.TrimSpace(op.Prompt) == "" {
		s.setLifecycleState(e, LifecycleReady, nil)
		s.setLifecycleState(e, LifecycleIdle, nil)
		return
	}

	hash := lifecycleSpecHash("turn", "", "", nil, "", "", "", op.Prompt)
	s.lifecycleMu.Lock()
	e.turnHash = hash
	s.lifecycleMu.Unlock()
	s.setLifecycleState(e, LifecycleAwaitingPrompt, func(l *Lifecycle) { l.Turn = 1 })
	s.beginLifecycleDelivery(e)
	err := deliverTurnPrompt(run, primarySS, op.Prompt)
	s.endLifecycleDelivery(e)
	if err != nil {
		run.finishTurn("failed", "", err.Error())
		code := "prompt_not_accepted"
		switch {
		case !op.Deadline.IsZero() && !time.Now().Before(op.Deadline):
			code = "deadline_exceeded"
		case primarySS.info().Exited:
			code = "child_exited_early"
		case strings.Contains(err.Error(), "startup notice"):
			code = "prompt_blocked_by_notice"
		}
		s.rollbackLifecycle(e, code, err.Error())
		return
	}
	if !op.Deadline.IsZero() && !time.Now().Before(op.Deadline) {
		run.finishTurn("failed", "", "spawn deadline exceeded")
		s.rollbackLifecycle(e, "deadline_exceeded", "spawn deadline exceeded")
		return
	}
	s.setLifecycleState(e, LifecycleReady, nil)
	s.setLifecycleState(e, LifecycleBusy, nil)
	s.lifecycleSettleTurn(run)
}

// failLifecycle records a pre-ready failure and its state.
func (s *Server) failLifecycle(e *lifecycleEntry, code, errText string, rolledBack bool, raw string) {
	s.lifecycleMu.Lock()
	if raw != "" {
		e.rec.RawCapture = raw
	}
	s.lifecycleMu.Unlock()
	s.setLifecycleState(e, LifecycleFailed, func(l *Lifecycle) {
		l.ErrorCode, l.Error, l.RolledBack = code, errText, rolledBack
	})
}

// rollbackLifecycle closes only the panes this spawn created, keeps the screen
// of the primary pane as evidence, and ends in failed (#1285).
func (s *Server) rollbackLifecycle(e *lifecycleEntry, code, errText string) {
	s.lifecycleMu.Lock()
	e.closing = true
	sids := make([]string, 0, len(e.rec.Panes))
	for _, p := range e.rec.Panes {
		if p.SID != "" {
			sids = append(sids, p.SID)
		}
	}
	primary := e.rec.PrimarySID()
	s.lifecycleMu.Unlock()

	if ss, err := s.session(primary); err == nil {
		raw := truncateTail(sessionPlainText(ss), lifecycleRawCapture)
		s.lifecycleMu.Lock()
		e.rec.RawCapture = raw
		s.lifecycleMu.Unlock()
	}
	a := &applying{s: s}
	s.change(a, func(st *layout.Store) LayoutCommand {
		for _, sid := range sids {
			p, ok := find(st, "", sid)
			if !ok {
				continue
			}
			a.touch(p.tab().ID, p.tab())
			if unlink(p, "") {
				removeTab(p.w, p.ti)
			}
		}
		return LayoutCommand{}
	})
	s.forgetLifecycleRun(e)
	s.endAll(sids)
	s.lifecycleMu.Lock()
	e.closing = false
	for i := range e.rec.Panes {
		e.rec.Panes[i].Exited = true
	}
	s.lifecycleMu.Unlock()
	s.setLifecycleState(e, LifecycleFailed, func(l *Lifecycle) {
		l.ErrorCode, l.Error, l.RolledBack = code, errText, true
	})
}

// truncateTail keeps at most limit bytes of the end of s.
func truncateTail(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[len(s)-limit:]
}

// lifecycleWorkspace picks the workspace a spawn's tab goes in: the project
// of projectID, else the one whose folder holds dir, else the tabs of none.
func lifecycleWorkspace(st *layout.Store, dir, projectID string) *layout.Workspace {
	if projectID != "" {
		if w := st.Space(projectID); w != nil {
			return w
		}
	}
	if w := matchProjectForDir(st, dir); w != nil {
		return w
	}
	return noProject(st)
}

// lifecyclePaneLeaves lists the leaves of a pane tree in order, a nil spec
// as one primary pane.
func lifecyclePaneLeaves(spec *LifecyclePaneSpec) []*LifecyclePaneSpec {
	if spec == nil {
		return []*LifecyclePaneSpec{{Role: "primary"}}
	}
	if spec.Split != nil {
		return append(lifecyclePaneLeaves(spec.Split.A), lifecyclePaneLeaves(spec.Split.B)...)
	}
	return []*LifecyclePaneSpec{spec}
}

// lifecycleSpecHash is the hash of the options that make a spawn what it is
// for idempotency: two spawns of one (owner, id) with one hash are one.
func lifecycleSpecHash(kind, dir, projectID string, panes *LifecyclePaneSpec, agentID, mode, resume, prompt string) string {
	var b strings.Builder
	for _, part := range []string{kind, filepath.Clean(dir), projectID, lifecyclePaneSpecString(panes), agentID, mode, resume, prompt} {
		b.WriteString(part)
		b.WriteByte(0)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func lifecyclePaneSpecString(p *LifecyclePaneSpec) string {
	if p == nil {
		return "pane:primary:::"
	}
	if p.Split != nil {
		ratio := p.Split.Ratio
		if ratio <= 0 || ratio >= 1 {
			ratio = 0.5
		}
		return fmt.Sprintf("split:%t:%.3f(%s,%s)", p.Split.Vertical, ratio,
			lifecyclePaneSpecString(p.Split.A), lifecyclePaneSpecString(p.Split.B))
	}
	role := p.Role
	if role == "" {
		role = "primary"
	}
	return fmt.Sprintf("pane:%s:%s:%s:%s", role, p.Label, p.Dir, strings.Join(p.Command, "\x1f"))
}

// lifecycleSend delivers a warm prompt to an agent lifecycle, waiting for a
// spawn in flight, and returns the turn's result.
func (s *Server) lifecycleSend(op LifecycleSend) (DelegateResult, error) {
	e, err := s.lifecycleForSend(op)
	if err != nil {
		return DelegateResult{}, err
	}
	if e == nil {
		return DelegateResult{}, fmt.Errorf("rex: lifecycle %q was not found", op.ID)
	}
	if strings.TrimSpace(op.Prompt) == "" {
		return DelegateResult{}, errors.New("rex: lifecycle.send requires a prompt")
	}
	s.attachLifecycle(e, "ready")

	s.lifecycleMu.Lock()
	run := e.run
	state := e.rec.State
	id := e.rec.ID
	s.lifecycleMu.Unlock()
	if run == nil {
		return DelegateResult{}, fmt.Errorf("rex: lifecycle %q has no agent turn to send to", id)
	}
	if state.Terminal() {
		return DelegateResult{}, fmt.Errorf("rex: lifecycle %q is %s", id, state)
	}
	hash := lifecycleSpecHash("turn", "", "", nil, "", "", "", op.Prompt)
	if op.Turn > 0 {
		s.lifecycleMu.Lock()
		same := op.Turn == e.rec.Turn && e.turnHash == hash && (e.rec.State == LifecycleBusy || e.rec.State == LifecycleIdle)
		conflict := op.Turn != e.rec.Turn+1 && !same
		curTurn := e.rec.Turn
		s.lifecycleMu.Unlock()
		if same {
			return s.lifecycleResult(e), nil
		}
		if conflict {
			return DelegateResult{}, fmt.Errorf("rex: lifecycle %q is at turn %d, cannot send turn %d", id, curTurn, op.Turn)
		}
	}
	ss, _ := s.session(run.sid)
	if ss != nil && ss.info().Exited {
		return DelegateResult{}, fmt.Errorf("rex: session %q has exited; use --resume instead", run.sid)
	}
	turnDone := run.beginTurn()
	s.lifecycleMu.Lock()
	e.turn, e.turnHash = turnDone, hash
	e.rec.Turn++
	e.rec.Prompt = op.Prompt
	s.lifecycleMu.Unlock()

	s.setLifecycleState(e, LifecycleAwaitingPrompt, func(l *Lifecycle) {
		l.Substatus, l.Error, l.ErrorCode = "", "", ""
	})
	s.beginLifecycleDelivery(e)
	promptErr := deliverTurnPrompt(run, ss, op.Prompt)
	s.endLifecycleDelivery(e)
	if promptErr != nil {
		run.finishTurn("failed", "", promptErr.Error())
		nextState := LifecycleFailed
		code := "prompt_not_accepted"
		if strings.Contains(promptErr.Error(), "startup notice") {
			code = "prompt_blocked_by_notice"
		}
		if ss != nil && !ss.info().Exited {
			// A warm turn that failed leaves the TUI it ran in alive: the
			// instance returns to idle, with the error kept.
			nextState = LifecycleIdle
		}
		s.setLifecycleState(e, nextState, func(l *Lifecycle) {
			l.Error, l.ErrorCode = promptErr.Error(), code
			if nextState == LifecycleFailed {
				l.RolledBack = false
			}
		})
		return s.lifecycleResult(e), nil
	}
	s.setLifecycleState(e, LifecycleBusy, func(l *Lifecycle) { l.Substatus = "" })
	s.lifecycleSettleTurn(run)
	if op.Async {
		return s.lifecycleResult(e), nil
	}
	timeout := delegateDefaultTimout
	if op.Timeout > 0 {
		timeout = op.Timeout
	}
	return s.waitDelegateTurn(run, ss, turnDone, timeout, op.CancelOnTimeout), nil
}

// lifecycleForSend finds the lifecycle a send names.
func (s *Server) lifecycleForSend(op LifecycleSend) (*lifecycleEntry, error) {
	if op.ID != "" && op.Owner != "" {
		s.lifecycleMu.Lock()
		e := s.lifecycleEntryOf(lifecycleKey(op.Owner, op.ID))
		s.lifecycleMu.Unlock()
		return e, nil
	}
	if op.ID != "" {
		s.lifecycleMu.Lock()
		for _, e := range s.lifecycles {
			if e.rec.ID == op.ID {
				s.lifecycleMu.Unlock()
				return e, nil
			}
		}
		s.lifecycleMu.Unlock()
	}
	return nil, nil
}

func delegateStatusForLifecycle(l *Lifecycle) string {
	switch l.State {
	case LifecycleFailed:
		return "failed"
	case LifecycleIdle, LifecycleClosed:
		return "completed"
	case LifecycleBusy:
		if l.Substatus == "blocked" {
			return "blocked"
		}
		return "running"
	default:
		return "running"
	}
}

// lifecycleResult is the DelegateResult of an agent lifecycle, keeping the
// raw capture of a spawn that failed after its panes went.
func (s *Server) lifecycleResult(e *lifecycleEntry) DelegateResult {
	s.lifecycleMu.Lock()
	run := e.run
	rec := e.rec.clone()
	s.lifecycleMu.Unlock()

	exitCode := 0
	for _, p := range rec.Panes {
		if p.SID == rec.PrimarySID() {
			exitCode = p.ExitCode
			break
		}
	}
	if run == nil {
		return DelegateResult{
			Session: rec.PrimarySID(), Agent: rec.Agent.ID, Mode: rec.Agent.Mode,
			Status: delegateStatusForLifecycle(rec), ExitCode: exitCode,
			AgentSession: rec.Agent.AgentSession,
			Result:       rec.Result, RawCapture: rec.RawCapture, Error: rec.Error,
		}
	}
	var ss *session
	if sid := rec.PrimarySID(); sid != "" {
		ss, _ = s.session(sid)
	}
	res := run.snapshot(ss)
	if res.ExitCode == 0 && exitCode != 0 {
		res.ExitCode = exitCode
	}
	if res.Result == "" && rec.Result != "" {
		res.Result = rec.Result
	}
	if res.RawCapture == "" {
		res.RawCapture = rec.RawCapture
	}
	if res.Error == "" {
		res.Error = rec.Error
	}
	return res
}

// lifecycleGet reads one lifecycle: by (owner, id), else by a session or tab
// id.
func (s *Server) lifecycleGet(op LifecycleGet) (*Lifecycle, error) {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	s.evictLifecycleTombstonesLocked(time.Now().UTC())
	if op.ID != "" {
		if op.Owner != "" {
			if e := s.lifecycleEntryOf(lifecycleKey(op.Owner, op.ID)); e != nil {
				return e.rec.clone(), nil
			}
		}
		for _, e := range s.lifecycles {
			if e.rec.ID == op.ID {
				return e.rec.clone(), nil
			}
		}
	}
	for _, e := range s.lifecycles {
		if op.SID != "" && (e.rec.PrimarySID() == op.SID || lifecycleHasSID(e.rec, op.SID)) {
			return e.rec.clone(), nil
		}
		if op.TabID != "" && e.rec.TabID == op.TabID {
			return e.rec.clone(), nil
		}
	}
	return nil, fmt.Errorf("rex: no lifecycle %q", cmp.Or(op.ID, op.SID, op.TabID))
}

func lifecycleHasSID(l *Lifecycle, sid string) bool {
	for _, p := range l.Panes {
		if p.SID == sid {
			return true
		}
	}
	return false
}

// lifecycleMatches tells whether l passes f.
func lifecycleMatches(l *Lifecycle, f LifecycleFilter) bool {
	if f.Owner != "" && l.Owner != f.Owner {
		return false
	}
	if f.Prefix != "" && !strings.HasPrefix(l.ID, f.Prefix) {
		return false
	}
	if len(f.States) > 0 && !slices.Contains(f.States, l.State) {
		return false
	}
	if f.ProjectID != "" && l.ProjectID != f.ProjectID {
		return false
	}
	if f.Space != "" && l.Space != f.Space {
		return false
	}
	return true
}

// lifecycleList lists the lifecycles matching f, oldest first.
func (s *Server) lifecycleList(f LifecycleFilter) []*Lifecycle {
	s.lifecycleMu.Lock()
	s.evictLifecycleTombstonesLocked(time.Now().UTC())
	out := make([]*Lifecycle, 0, len(s.lifecycles))
	for _, e := range s.lifecycles {
		if lifecycleMatches(e.rec, f) {
			out = append(out, e.rec.clone())
		}
	}
	s.lifecycleMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// lifecycleMove moves a lifecycle's tab across projects, spaces, or tab
// positions in one layout commit while keeping ID, TabID, and PaneIDs intact.
func (s *Server) lifecycleMove(op LifecycleMove) (*Lifecycle, error) {
	s.lifecycleMu.Lock()
	var e *lifecycleEntry
	if op.Owner != "" && op.ID != "" {
		e = s.lifecycleEntryOf(lifecycleKey(op.Owner, op.ID))
	} else if op.ID != "" {
		for _, cand := range s.lifecycles {
			if cand.rec.ID == op.ID {
				e = cand
				break
			}
		}
	}
	s.lifecycleMu.Unlock()
	if e == nil {
		return nil, fmt.Errorf("rex: no lifecycle %q", op.ID)
	}
	rec := s.lifecycleSnapshot(e)
	if rec.State.Terminal() || rec.TabID == "" {
		return nil, fmt.Errorf("rex: lifecycle %q has no live tab to move", rec.ID)
	}

	var newProjectID, newSpace string
	a := &applying{s: s}
	res := s.change(a, func(st *layout.Store) LayoutCommand {
		targetProject := rec.ProjectID
		if op.ProjectID != nil && *op.ProjectID != rec.ProjectID {
			mv := moveToProject(st, LayoutCommand{Tab: rec.TabID, ToSpace: *op.ProjectID}, a)
			if mv.Code != "" && mv.Code != "same_space" {
				return mv
			}
			if mv.Space != "" {
				targetProject = mv.Space
			}
		}
		w := st.Space(targetProject)
		if w == nil {
			for i := range st.Sessions {
				if slices.ContainsFunc(st.Sessions[i].Tabs, func(t layout.Tab) bool { return t.ID == rec.TabID }) {
					w = &st.Sessions[i]
					break
				}
			}
		}
		if w == nil {
			return LayoutCommand{Code: "tab_not_found", Error: "no such tab in the GoRex layout"}
		}
		if op.Space != nil && w.Dir != "" {
			upd := updateProject(st, LayoutCommand{Space: w.ID, SpaceName: op.Space})
			if upd.Code != "" {
				return upd
			}
		}
		if op.BeforeTabID != "" {
			ti := slices.IndexFunc(w.Tabs, func(t layout.Tab) bool { return t.ID == rec.TabID })
			bi := slices.IndexFunc(w.Tabs, func(t layout.Tab) bool { return t.ID == op.BeforeTabID })
			if ti >= 0 && bi >= 0 && ti != bi {
				a.touch(w.Tabs[ti].ID, &w.Tabs[ti])
				idx := bi
				if ti < bi {
					idx--
				}
				moveTab(w, ti, idx)
			}
		}
		newProjectID, newSpace = w.ID, w.Space
		return LayoutCommand{}
	})
	if res.Code != "" {
		return nil, fmt.Errorf("rex: lifecycle move (%s): %s", res.Code, res.Error)
	}
	s.setLifecycleState(e, s.lifecycleStateOf(e), func(l *Lifecycle) {
		l.ProjectID = newProjectID
		l.Space = newSpace
	})
	return s.lifecycleSnapshot(e), nil
}

// lifecycleClose ends a lifecycle's tab: one commit unlinks the panes it
// created, then its processes end outside the lock, and the worktree it ran
// in is removed unless kept. A close always completes in closed, recording
// why a worktree stayed.
func (s *Server) lifecycleClose(op LifecycleClose) (*Lifecycle, error) {
	var e *lifecycleEntry
	if op.SID != "" {
		e = s.lifecycleBySID(op.SID)
	}
	if e == nil && op.ID != "" {
		s.lifecycleMu.Lock()
		if op.Owner != "" {
			e = s.lifecycleEntryOf(lifecycleKey(op.Owner, op.ID))
		}
		if e == nil {
			for _, cand := range s.lifecycles {
				if cand.rec.ID == op.ID {
					e = cand
					break
				}
			}
		}
		s.lifecycleMu.Unlock()
	}
	if e == nil {
		return nil, fmt.Errorf("rex: no lifecycle %q", cmp.Or(op.ID, op.SID))
	}
	rec := s.lifecycleSnapshot(e)
	if rec.State.Terminal() {
		return rec, nil
	}
	s.latchLifecycleTakeover(e)
	rec = s.lifecycleSnapshot(e)
	if !rec.TookOverAt.IsZero() && !op.Force {
		return rec, fmt.Errorf("rex: lifecycle %q was taken over by a human; pass force to close it", rec.ID)
	}

	s.lifecycleMu.Lock()
	e.closing = true
	s.lifecycleMu.Unlock()
	s.setLifecycleState(e, LifecycleClosing, func(l *Lifecycle) { l.Error, l.ErrorCode = "", "" })

	sids := make([]string, 0, len(rec.Panes))
	for _, p := range rec.Panes {
		if p.SID != "" {
			sids = append(sids, p.SID)
		}
	}
	a := &applying{s: s}
	s.change(a, func(st *layout.Store) LayoutCommand {
		for _, sid := range sids {
			p, ok := find(st, "", sid)
			if !ok {
				continue
			}
			a.touch(p.tab().ID, p.tab())
			if unlink(p, "") {
				removeTab(p.w, p.ti)
			}
		}
		return LayoutCommand{}
	})
	s.forgetLifecycleRun(e)
	s.endAll(sids)

	var wtReason, wtRaw string
	if !op.keepWorktree && !op.KeepBranch {
		wtReason, wtRaw = lifecycleRemoveWorktree(rec.Dir)
	}
	s.lifecycleMu.Lock()
	e.closing = false
	for i := range e.rec.Panes {
		e.rec.Panes[i].Exited = true
	}
	s.lifecycleMu.Unlock()

	s.setLifecycleState(e, LifecycleClosed, func(l *Lifecycle) {
		l.Error, l.ErrorCode = "", ""
		if wtReason != "" {
			l.Error = wtReason
			l.ErrorCode = "worktree_kept"
			if l.RawCapture == "" && wtRaw != "" {
				l.RawCapture = wtRaw
			}
		}
	})
	return s.lifecycleSnapshot(e), nil
}

// latchLifecycleTakeover copies any pane's human takeover onto the record, for
// a takeover the event missed.
func (s *Server) latchLifecycleTakeover(e *lifecycleEntry) {
	rec := s.lifecycleSnapshot(e)
	var earliest time.Time
	for _, p := range rec.Panes {
		if p.SID == "" {
			continue
		}
		ss, err := s.session(p.SID)
		if err != nil {
			continue
		}
		at := ss.info().AgentActor.TookOverAt
		if !at.IsZero() && (earliest.IsZero() || at.Before(earliest)) {
			earliest = at
		}
	}
	if earliest.IsZero() {
		return
	}
	s.lifecycleMu.Lock()
	if e.rec.TookOverAt.IsZero() {
		e.rec.TookOverAt = earliest.UTC()
	}
	s.lifecycleMu.Unlock()
}

// lifecycleReap sweeps the expired or abandoned lifecycles matching its
// filter in one batch layout commit + parallel endAll, skipping the ones a
// human took over, and evicts the terminal records it names.
func (s *Server) lifecycleReap(op LifecycleReap) (reaped, skipped []string, err error) {
	s.lifecycleMu.Lock()
	var idle []*lifecycleEntry
	type victimKey struct{ owner, id string }
	var evict []victimKey
	now := time.Now().UTC()
	for _, e := range s.lifecycles {
		if !lifecycleMatches(e.rec, op.LifecycleFilter) {
			continue
		}
		switch {
		case e.rec.State.Terminal():
			if e.rec.State == LifecycleClosed || op.IncludeFailed {
				evict = append(evict, victimKey{owner: e.rec.Owner, id: e.rec.ID})
			}
		case e.rec.State == LifecycleIdle:
			ttlExpired := e.rec.TTLMs > 0 && now.Sub(e.rec.UpdatedAt) >= time.Duration(e.rec.TTLMs)*time.Millisecond
			idleExpired := op.IdleFor > 0 && now.Sub(e.rec.UpdatedAt) >= op.IdleFor && (!e.rec.Keep || op.Force)
			if ttlExpired || idleExpired {
				idle = append(idle, e)
			}
		}
	}
	s.lifecycleMu.Unlock()

	sort.Slice(evict, func(i, j int) bool { return evict[i].id < evict[j].id })
	for _, v := range evict {
		if !op.DryRun {
			s.lifecycleMu.Lock()
			delete(s.lifecycles, lifecycleKey(v.owner, v.id))
			s.lifecycleMu.Unlock()
		}
		reaped = append(reaped, v.id)
	}

	var targets []*lifecycleEntry
	var targetRecs []*Lifecycle
	for _, e := range idle {
		s.latchLifecycleTakeover(e)
		rec := s.lifecycleSnapshot(e)
		if !rec.TookOverAt.IsZero() && !op.Force {
			skipped = append(skipped, rec.ID)
			continue
		}
		if op.DryRun {
			reaped = append(reaped, rec.ID)
			continue
		}
		targets = append(targets, e)
		targetRecs = append(targetRecs, rec)
	}
	sort.Strings(skipped)
	if len(targets) > 0 {
		reaped = append(reaped, s.closeLifecycleEntries(targets, targetRecs)...)
	}
	sort.Strings(reaped)
	return reaped, skipped, nil
}

// closeLifecycleEntries ends the panes of targets, which recs describes in
// the same order, in one batch layout commit and parallel endAll, then marks
// each closed: a worktree removal that failed is recorded on its record, and
// never forced (lifecycleRemoveWorktree).
func (s *Server) closeLifecycleEntries(targets []*lifecycleEntry, recs []*Lifecycle) []string {
	var batch []LayoutCommand
	var allSIDs []string
	for i, e := range targets {
		rec := recs[i]
		s.lifecycleMu.Lock()
		e.closing = true
		s.lifecycleMu.Unlock()
		s.setLifecycleState(e, LifecycleClosing, func(l *Lifecycle) { l.Error, l.ErrorCode = "", "" })
		s.forgetLifecycleRun(e)
		for _, p := range rec.Panes {
			if p.SID != "" {
				batch = append(batch, LayoutCommand{Op: "pane.close", SID: p.SID})
				allSIDs = append(allSIDs, p.SID)
			}
		}
	}

	if len(batch) > 0 {
		a := &applying{s: s}
		s.change(a, func(st *layout.Store) LayoutCommand {
			return s.applyBatch(st, LayoutCommand{Op: "layout.apply", Batch: batch}, a)
		})
	}
	s.endAll(allSIDs)

	reaped := make([]string, 0, len(targets))
	for i, e := range targets {
		rec := recs[i]
		wtReason, wtRaw := lifecycleRemoveWorktree(rec.Dir)
		s.lifecycleMu.Lock()
		e.closing = false
		for j := range e.rec.Panes {
			e.rec.Panes[j].Exited = true
		}
		s.lifecycleMu.Unlock()
		s.setLifecycleState(e, LifecycleClosed, func(l *Lifecycle) {
			l.Error, l.ErrorCode = "", ""
			if wtReason != "" {
				l.Error = wtReason
				l.ErrorCode = "worktree_kept"
				if l.RawCapture == "" && wtRaw != "" {
					l.RawCapture = wtRaw
				}
			}
		})
		reaped = append(reaped, rec.ID)
	}
	return reaped
}

// lifecycleTTLReaper closes the lifecycles whose ttl_ms expired in an idle
// or failed state, until the server stops: a coordinator that crashed after
// --ttl leaves no tab behind, and one that reached a human is left
// (docs/MOD-017-lifecycle.md, Ownership and reap).
func (s *Server) lifecycleTTLReaper() {
	t := time.NewTicker(lifecycleReapEvery)
	defer t.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-t.C:
		}
		s.sweepLifecycles(time.Now().UTC())
	}
}

// sweepLifecycles closes the idle or failed lifecycles whose ttl_ms expired
// as of now, skipping any a human took over, and returns what it closed and
// what it left. A failed instance keeps its tab until its TTL passes, as a
// human may read it; a closed tombstone stays for its (owner, id) retry.
func (s *Server) sweepLifecycles(now time.Time) (reaped, skipped []string) {
	s.lifecycleMu.Lock()
	var candidates []*lifecycleEntry
	for _, e := range s.lifecycles {
		rec := e.rec
		if rec.TTLMs <= 0 || rec.State == LifecycleClosed {
			continue
		}
		if rec.State != LifecycleIdle && !rec.State.Terminal() {
			continue
		}
		if now.Sub(rec.UpdatedAt) < time.Duration(rec.TTLMs)*time.Millisecond {
			continue
		}
		candidates = append(candidates, e)
	}
	s.lifecycleMu.Unlock()
	if len(candidates) == 0 {
		return nil, nil
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].rec.ID < candidates[j].rec.ID })

	var targets []*lifecycleEntry
	var recs []*Lifecycle
	for _, e := range candidates {
		s.latchLifecycleTakeover(e)
		rec := s.lifecycleSnapshot(e)
		if !rec.TookOverAt.IsZero() {
			skipped = append(skipped, rec.ID)
			continue
		}
		targets = append(targets, e)
		recs = append(recs, s.lifecycleSnapshot(e))
	}
	if len(targets) == 0 {
		return nil, skipped
	}
	return s.closeLifecycleEntries(targets, recs), skipped
}

// lifecycleHandoff snapshots the lifecycles and the tailers of the agent
// ones, for the server after an upgrade.
func (s *Server) lifecycleHandoff() []lifecycleState {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	out := make([]lifecycleState, 0, len(s.lifecycles))
	for _, e := range s.lifecycles {
		st := lifecycleState{Record: e.rec.clone()}
		if e.run != nil {
			e.run.mu.Lock()
			st.Run = &lifecycleRunState{
				FilePath: e.run.filePath, FileOffset: e.run.fileOffset, StartedAt: e.run.startedAt,
				Resumed: e.run.resumed, Status: e.run.status, Result: e.run.result,
				ErrText: e.run.errText, TurnSeq: e.run.turnSeq, PromptCount: e.run.promptCount,
			}
			for f := range e.run.excludeFiles {
				st.Run.ExcludeFiles = append(st.Run.ExcludeFiles, f)
			}
			sort.Strings(st.Run.ExcludeFiles)
			e.run.mu.Unlock()
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Record.CreatedAt.Equal(out[j].Record.CreatedAt) {
			return out[i].Record.CreatedAt.Before(out[j].Record.CreatedAt)
		}
		return out[i].Record.ID < out[j].Record.ID
	})
	return out
}

// adoptLifecycles takes the lifecycles a handoff carried, reattaching each
// agent tailer to the live session of its primary pane.
func (s *Server) adoptLifecycles(states []lifecycleState) {
	home, _ := s.homeDir()
	for _, st := range states {
		if st.Record == nil || st.Record.ID == "" {
			continue
		}
		rec := st.Record.clone()
		sid := rec.PrimarySID()
		ss, ssErr := s.session(sid)
		live := ssErr == nil && ss != nil && !ss.info().Exited

		switch rec.State {
		case LifecyclePending, LifecycleSpawning:
			rec.ErrorCode = "server_restarted"
			rec.Error = "the server restarted before the tab was ready"
			rec.State = LifecycleFailed
		case LifecycleAwaitingPrompt:
			if !live && rec.Turn <= 1 {
				rec.ErrorCode = "server_restarted"
				rec.Error = "the server restarted before the prompt was accepted"
				rec.State = LifecycleFailed
			} else {
				rec.State = LifecycleIdle
				rec.Substatus = "restored"
			}
		case LifecycleReady, LifecycleBusy, LifecycleIdle, LifecycleClosing:
			if !live {
				rec.State = LifecycleIdle
				rec.Substatus = "restored"
			}
		}
		rec.Seq++
		rec.UpdatedAt = time.Now().UTC()
		e := &lifecycleEntry{rec: rec, wake: make(chan struct{})}
		s.lifecycleMu.Lock()
		if s.lifecycles == nil {
			s.lifecycles = map[string]*lifecycleEntry{}
		}
		s.lifecycles[lifecycleKey(rec.Owner, rec.ID)] = e
		s.lifecycleMu.Unlock()
		s.journalLifecycle(rec.clone())

		if rec.State.Terminal() || rec.Kind != "agent" || !live {
			continue
		}
		var filePath string
		fileOffset := rec.Agent.TranscriptOffset
		startedAt := rec.CreatedAt
		resumed := rec.Agent.Resumed
		runStatus := "running"
		runResult := rec.Result
		runErr := rec.Error
		turnSeq := rec.Turn
		promptCount := rec.Turn
		if rec.State == LifecycleIdle {
			runStatus = "completed"
		} else if rec.Substatus == "blocked" {
			runStatus = "blocked"
		}
		var exclude map[string]struct{}
		if st.Run != nil {
			filePath = st.Run.FilePath
			if st.Run.FileOffset > 0 {
				fileOffset = st.Run.FileOffset
			}
			if !st.Run.StartedAt.IsZero() {
				startedAt = st.Run.StartedAt
			}
			resumed = st.Run.Resumed
			if st.Run.Status != "" {
				runStatus = st.Run.Status
			}
			if st.Run.Result != "" {
				runResult = st.Run.Result
			}
			if st.Run.ErrText != "" {
				runErr = st.Run.ErrText
			}
			if st.Run.TurnSeq > 0 {
				turnSeq = st.Run.TurnSeq
			}
			if st.Run.PromptCount > 0 {
				promptCount = st.Run.PromptCount
			}
			if len(st.Run.ExcludeFiles) > 0 {
				exclude = make(map[string]struct{}, len(st.Run.ExcludeFiles))
				for _, f := range st.Run.ExcludeFiles {
					exclude[f] = struct{}{}
				}
			}
		}
		run := &delegatedRun{
			sid: sid, agent: rec.Agent.ID, mode: rec.Agent.Mode, dir: rec.Dir, home: home,
			agentSession: rec.Agent.AgentSession, resumed: resumed, startedAt: startedAt,
			adapter: transcriptAdapterFor(rec.Agent.ID), excludeFiles: exclude,
			filePath: filePath, fileOffset: fileOffset, status: runStatus,
			result: runResult, errText: runErr, turnSeq: turnSeq, promptCount: promptCount,
			stopCh: make(chan struct{}),
		}
		var turnDone chan struct{}
		if rec.State == LifecycleBusy {
			turnDone = make(chan struct{})
			run.turnDone = turnDone
		}
		s.registerDelegate(run)
		s.lifecycleMu.Lock()
		e.run = run
		if turnDone != nil {
			e.turn = turnDone
		}
		s.lifecycleMu.Unlock()
		go s.tailDelegate(run, ss)
	}
}

// recoverLifecycles takes the lifecycles the journal kept of a run that did
// not stop cleanly: a crash, a reboot, or a server restart. A pre-ready one
// failed with the run; a settled one waits at its prompt, its agent session
// kept for a cold resume.
func (s *Server) recoverLifecycles(entries []journalEntry) {
	if len(entries) == 0 {
		return
	}
	if last := entries[len(entries)-1]; last.Event == eventStop && last.Reason != stopRestart {
		return
	}
	seen := map[string]*Lifecycle{}
	var order []string
	for _, en := range entries {
		switch en.Event {
		case eventStart:
			seen = map[string]*Lifecycle{}
			order = nil
		case eventStop:
			if en.Reason != stopRestart {
				seen = map[string]*Lifecycle{}
				order = nil
			}
		case eventLifecycle:
			if en.Lifecycle == nil || en.Lifecycle.ID == "" {
				continue
			}
			key := lifecycleKey(en.Lifecycle.Owner, en.Lifecycle.ID)
			if _, ok := seen[key]; !ok {
				order = append(order, key)
			}
			seen[key] = en.Lifecycle.clone()
		}
	}
	if len(seen) == 0 {
		return
	}
	now := time.Now().UTC()
	var journaled []*Lifecycle
	s.lifecycleMu.Lock()
	if s.lifecycles == nil {
		s.lifecycles = map[string]*lifecycleEntry{}
	}
	for _, key := range order {
		rec := seen[key]
		if _, ok := s.lifecycles[key]; ok {
			continue
		}
		switch rec.State {
		case LifecyclePending, LifecycleSpawning, LifecycleAwaitingPrompt:
			rec.ErrorCode = "server_restarted"
			rec.Error = "the server restarted before the tab was ready"
			rec.State = LifecycleFailed
		case LifecycleReady, LifecycleBusy, LifecycleIdle, LifecycleClosing:
			rec.State = LifecycleIdle
			rec.Substatus = "restored"
		}
		rec.Seq++
		rec.UpdatedAt = now
		s.lifecycles[key] = &lifecycleEntry{rec: rec, wake: make(chan struct{})}
		journaled = append(journaled, rec.clone())
	}
	s.lifecycleMu.Unlock()
	for _, rec := range journaled {
		s.journalLifecycle(rec)
	}
}

// journalLifecycle records a lifecycle's state in the layout journal, which
// a crash's recovery reads.
func (s *Server) journalLifecycle(l *Lifecycle) {
	if l == nil {
		return
	}
	s.journal.lifecycle(l)
}

// lifecycleRemoveWorktree removes dir, the linked worktree a lifecycle ran in,
// never forcing it: one with uncommitted changes or locks stays, and the
// reason and raw git output returned go on the record. It returns "", "" when
// dir is not the root of a linked git worktree (the main checkout included) or
// is gone already.
func lifecycleRemoveWorktree(dir string) (reason, raw string) {
	if dir == "" || !filepath.IsAbs(dir) {
		return "", ""
	}
	if _, ok := VolumePath(dir); !ok {
		return "", ""
	}
	dirInfo, err := os.Stat(dir)
	if err != nil || !dirInfo.IsDir() {
		return "", ""
	}
	top, common, ok := gitTop(dir)
	if !ok {
		return "", ""
	}
	// Only remove when dir itself is the root of a linked worktree (where
	// .git is a gitdir file, never the main checkout's .git directory).
	topInfo, err := os.Stat(top)
	if err != nil || !os.SameFile(dirInfo, topInfo) {
		return "", ""
	}
	gitFile, err := os.Stat(filepath.Join(top, ".git"))
	if err != nil || gitFile.IsDir() {
		return "", ""
	}
	out, err := gitOut(common, "worktree", "remove", "--", top)
	if err != nil {
		rawOut := strings.TrimSpace(strings.TrimPrefix(err.Error(), "git worktree: "))
		if out != "" {
			rawOut = strings.TrimSpace(out + "\n" + rawOut)
		}
		if rawOut == "" {
			rawOut = err.Error()
		}
		return "worktree kept: " + rawOut, rawOut
	}
	return "", ""
}
