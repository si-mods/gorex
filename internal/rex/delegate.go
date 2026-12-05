//go:build darwin || linux || windows

package rex

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"gorex/internal/layout"
)

// Tunable timings for the interactive TUI driver; tests shorten these so
// fake TUI tests finish in milliseconds.
var (
	delegateReadyWait          = 20 * time.Second
	delegateReadyPoll          = 80 * time.Millisecond
	delegateReadyQuiet         = 400 * time.Millisecond
	delegateReadyFallbackQuiet = 1500 * time.Millisecond
	delegatePasteDelay         = 200 * time.Millisecond
	delegateEchoWait           = 600 * time.Millisecond
	delegateRetryBackoff       = 300 * time.Millisecond
	delegateEnterWait          = 2 * time.Second
	delegatePollInterval       = 100 * time.Millisecond
	delegateDefaultTimout      = 10 * time.Minute
	// delegateDismissTries bounds the Escapes that dismiss a notice over
	// the input box; delegatePromptTries bounds total prompt paste attempts
	// before failing (docs/MOD-016-peer-delegation.md, Prompt delivery).
	delegateDismissTries = 3
	delegatePromptTries  = 3
)

// errDelegateTakenOver is returned by Deliver when a human takes over the
// pane while automation is delivering a prompt.
var errDelegateTakenOver = errors.New("rex: delegated session taken over by user")

// delegateFailError carries a machine-readable errorCode and remediation hint
// from TUI delivery or pre-turn checks.
type delegateFailError struct {
	code string
	msg  string
	hint string
}

func (e *delegateFailError) Error() string { return e.msg }

// delegatedRun tracks one delegated session's live turn state and
// transcript tailing on the server (docs/MOD-016-peer-delegation.md).
type delegatedRun struct {
	mu            sync.Mutex
	sid           string
	agent         string
	model         string
	mode          string
	dir           string
	home          string
	agentSession  string
	resumed       bool
	startedAt     time.Time
	turnStartedAt time.Time
	readyMs       int64
	deliverMs     int64
	turnMs        int64
	agentAdapter  AgentAdapter
	adapter       agentTranscript
	excludeFiles  map[string]struct{}
	filePath      string
	fileOffset    int64

	turnSeq     int
	promptCount int
	promptAckCh chan struct{}
	status      string // "running", "completed", "blocked", "failed", "timeout", "taken_over"
	result      string
	errText     string
	errCode     string
	hint        string
	turnDone    chan struct{}
	stopCh      chan struct{}
	stopOnce    sync.Once
}

func (d *delegatedRun) stop() {
	d.stopOnce.Do(func() { close(d.stopCh) })
}

func (d *delegatedRun) getAgentAdapter() AgentAdapter {
	if d.agentAdapter != nil {
		return d.agentAdapter
	}
	if a := lookupAgentAdapter(d.agent); a != nil {
		return a
	}
	return &cliAgentAdapter{id: d.agent, transcript: d.adapter}
}

func (d *delegatedRun) beginTurn() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.turnSeq++
	d.turnStartedAt = time.Now()
	d.turnMs = 0
	d.status = "running"
	d.result = ""
	d.errText = ""
	d.errCode = ""
	d.hint = ""
	ch := make(chan struct{})
	d.turnDone = ch
	return ch
}

func (d *delegatedRun) finishTurn(status, result, errText string) bool {
	return d.finishTurnWithDetails(status, result, "", errText, "")
}

func (d *delegatedRun) finishTurnWithDetails(status, result, errCode, errText, hint string) bool {
	d.mu.Lock()
	changed := false
	// Allow a blocked turn to transition to completed/failed/taken_over once
	// approved or taken over by the parent agent or user.
	if d.status == "running" || (d.status == "blocked" && (status == "completed" || status == "failed" || status == "taken_over")) {
		d.status = status
		changed = true
		if !d.turnStartedAt.IsZero() && status != "running" {
			d.turnMs = time.Since(d.turnStartedAt).Milliseconds()
		}
		if result != "" {
			d.result = result
		}
		if status == "completed" || status == "taken_over" {
			d.errText = ""
			d.errCode = ""
			d.hint = ""
		} else {
			if errText != "" {
				d.errText = errText
			}
			if errCode != "" {
				d.errCode = errCode
			}
			if hint != "" {
				d.hint = hint
			}
		}
		if d.turnDone != nil {
			close(d.turnDone)
			d.turnDone = nil
		}
	}
	d.mu.Unlock()
	return changed
}

func (d *delegatedRun) snapshot(ss *session) DelegateResult {
	adapter := d.getAgentAdapter()
	status := adapter.Status(d, ss)
	result, agentSession, rawCapture := adapter.ReadResult(d, ss)

	d.mu.Lock()
	var timing *DelegateTiming
	if d.readyMs > 0 || d.deliverMs > 0 || d.turnMs > 0 {
		timing = &DelegateTiming{
			ReadyMs:   d.readyMs,
			DeliverMs: d.deliverMs,
			TurnMs:    d.turnMs,
		}
	}
	res := DelegateResult{
		Session:      d.sid,
		Agent:        d.agent,
		Model:        d.model,
		Mode:         d.mode,
		Status:       status,
		AgentSession: agentSession,
		Result:       result,
		RawCapture:   rawCapture,
		Error:        d.errText,
		ErrorCode:    d.errCode,
		Hint:         d.hint,
		Timing:       timing,
	}
	d.mu.Unlock()
	if ss != nil {
		if in := ss.info(); in.Exited {
			res.ExitCode = in.ExitCode
		}
	}
	if res.Status == "failed" && res.Error == "" {
		res.ErrorCode, res.Error, res.Hint = synthesizeFailureDiagnostics(res.RawCapture, res.ExitCode, res.ErrorCode, res.Hint)
	}
	return res
}

// doDelegate handles the "delegate" op: launches an interactive agent TUI
// via MOD-010 quick launcher, attaches it to the matching project tab via
// layout, delivers the prompt via bracketed paste + Return, and tails its
// transcript JSONL for clean results.
func (s *Server) doDelegate(req Request, peer string, kept *keptConn) (any, error) {
	if req.Delegate == nil {
		return nil, errors.New("rex: delegate requires options")
	}
	opt := *req.Delegate
	if strings.TrimSpace(opt.Prompt) == "" {
		return nil, errors.New("rex: delegate requires a non-empty prompt")
	}
	mode := opt.Mode
	if mode == "" {
		mode = "full"
	}
	if mode != "full" && mode != "read-only" && mode != "yolo" {
		return nil, fmt.Errorf("rex: invalid delegate mode %q (want full, read-only, or yolo)", mode)
	}
	if err := ValidateLabels(opt.Labels); err != nil {
		return nil, err
	}

	home, _ := s.homeDir()
	shell := s.spawner().shell()
	dir := opt.Dir
	if dir == "" {
		dir = home
	}

	agentReq, specModel := parseAgentSpec(opt.Agent)
	model := strings.TrimSpace(opt.Model)
	if specModel != "" {
		if model != "" && model != specModel {
			return nil, fmt.Errorf("rex: conflicting models in --agent %q and --model %q", opt.Agent, opt.Model)
		}
		model = specModel
	}

	agentID, resolvedPath, err := resolveDelegateAgent(agentReq, mode, model, home, shell)
	if err != nil {
		return nil, err
	}
	agentAdapter := lookupAgentAdapter(agentID)
	if agentAdapter == nil {
		return nil, fmt.Errorf("rex: unsupported delegate agent %q", agentID)
	}

	launchCmd, extraEnv, err := agentAdapter.Launch(dir, mode, opt.Resume, model)
	if err != nil {
		return nil, err
	}
	extraArgs := launchCmd
	if len(extraArgs) > 0 && extraArgs[0] == agentID {
		extraArgs = extraArgs[1:]
	}
	agentSession := opt.Resume
	if agentSession == "" {
		agentSession = launchSessionID(extraArgs)
	}
	cmd := agentCommandWithArgs(shell, agentID, resolvedPath, extraArgs)

	adapter := transcriptAdapterFor(agentID)
	startedAt := time.Now()
	var excludeFiles map[string]struct{}
	if opt.Resume == "" && adapter != nil {
		excludeFiles = adapter.ExistingFiles(dir, home, "")
	}

	tabName := delegateTabName(agentID, opt.From, opt.Name, opt.Prompt)
	agentUnset, agentSock := kept.agentEnv(peer != "")
	ss, err := s.createDelegatedTab(dir, tabName, cmd, extraEnv, peer, opt.From, agentID, opt.Labels, agentUnset, agentSock)
	if err != nil {
		return nil, err
	}

	run := &delegatedRun{
		sid:          ss.id,
		agent:        agentID,
		model:        model,
		mode:         mode,
		dir:          dir,
		home:         home,
		agentSession: agentSession,
		resumed:      opt.Resume != "",
		startedAt:    startedAt,
		agentAdapter: agentAdapter,
		adapter:      adapter,
		excludeFiles: excludeFiles,
		status:       "running",
		stopCh:       make(chan struct{}),
	}
	s.registerDelegate(run)

	turnDone := run.beginTurn()

	// Wait for the interactive TUI to finish drawing its input prompt before
	// pasting so Windows PowerShell / ConPTY init bytes do not trigger early paste.
	readyStart := time.Now()
	waitTUIReady(ss, agentID, delegateReadyWait)
	run.mu.Lock()
	run.readyMs = time.Since(readyStart).Milliseconds()
	run.mu.Unlock()
	if in := ss.info(); in.Exited {
		code, detail, hint := synthesizeFailureDiagnostics(sessionPlainText(ss), in.ExitCode, "agent_exited", "")
		msg := "delegated agent exited before accepting prompt"
		if detail != "" {
			msg = fmt.Sprintf("%s (%s)", msg, detail)
		}
		run.finishTurnWithDetails("failed", "", code, msg, hint)
		res := run.snapshot(ss)
		s.closeDelegatedTab(ss.id)
		return res, nil
	}

	// For --resume, start tailing at the current end of the resumed transcript
	// file so prior turns never falsely ack or complete the new turn.
	if run.resumed && run.adapter != nil {
		run.seekResumedTranscript(ss)
	}

	go s.tailDelegate(run, ss)
	deliverStart := time.Now()
	err = agentAdapter.Deliver(run, ss, opt.Prompt)
	run.mu.Lock()
	run.deliverMs = time.Since(deliverStart).Milliseconds()
	run.mu.Unlock()
	if err != nil {
		if errors.Is(err, errDelegateTakenOver) {
			run.finishTurn("taken_over", "", "")
			return run.snapshot(ss), nil
		}
		var failErr *delegateFailError
		if errors.As(err, &failErr) {
			run.finishTurnWithDetails("failed", "", failErr.code, failErr.msg, failErr.hint)
		} else {
			run.finishTurnWithDetails("failed", "", "prompt_delivery_failed", err.Error(), "")
		}
		res := run.snapshot(ss)
		s.closeDelegatedTab(ss.id)
		return res, nil
	}

	if opt.Async {
		return run.snapshot(ss), nil
	}

	timeout := delegateDefaultTimout
	if opt.TimeoutMs > 0 {
		timeout = time.Duration(opt.TimeoutMs) * time.Millisecond
	}
	res := s.waitDelegateTurn(run, ss, turnDone, timeout, opt.CancelOnTimeout)
	if (res.Status == "completed" || res.Status == "failed") && !opt.Keep {
		s.closeDelegatedTab(ss.id)
	}
	return res, nil
}

// doDelegateSend handles "delegate.send": sends a warm follow-up prompt
// into an already-running delegated or human-opened interactive agent TUI
// session (docs/MOD-020-orthogonal-primitives.md).
func (s *Server) doDelegateSend(req Request, _ string, _ *keptConn) (any, error) {
	if req.DelegateSend == nil {
		return nil, errors.New("rex: delegate.send requires options")
	}
	opt := *req.DelegateSend
	if strings.TrimSpace(opt.SID) == "" || strings.TrimSpace(opt.Prompt) == "" {
		return nil, errors.New("rex: delegate.send requires sid and prompt")
	}
	ss, err := s.session(opt.SID)
	if err != nil {
		return nil, err
	}
	if ss.info().Exited {
		return nil, fmt.Errorf("rex: session %q has exited; use --resume instead", opt.SID)
	}
	run := s.getDelegate(opt.SID)
	if run == nil {
		agentID := detectSessionAgent(ss, opt.Agent)
		if agentID == "" {
			return nil, fmt.Errorf("rex: session %q has no detected coding agent (pass --agent to specify one)", opt.SID)
		}
		run = s.attachDelegate(ss, agentID)
	}
	turnDone := run.beginTurn()
	deliverStart := time.Now()
	err = run.getAgentAdapter().Deliver(run, ss, opt.Prompt)
	run.mu.Lock()
	run.deliverMs = time.Since(deliverStart).Milliseconds()
	run.mu.Unlock()
	if err != nil {
		if errors.Is(err, errDelegateTakenOver) {
			run.finishTurn("taken_over", "", "")
			return run.snapshot(ss), nil
		}
		var failErr *delegateFailError
		if errors.As(err, &failErr) {
			run.finishTurnWithDetails("failed", "", failErr.code, failErr.msg, failErr.hint)
		} else {
			run.finishTurnWithDetails("failed", "", "prompt_delivery_failed", err.Error(), "")
		}
		return run.snapshot(ss), nil
	}
	if opt.Async {
		return run.snapshot(ss), nil
	}
	timeout := delegateDefaultTimout
	if opt.TimeoutMs > 0 {
		timeout = time.Duration(opt.TimeoutMs) * time.Millisecond
	}
	return s.waitDelegateTurn(run, ss, turnDone, timeout, false), nil
}

// attachDelegate attaches a lightweight delegatedRun on demand for an existing
// live agent session (e.g. a pane opened by a human via + Claude or tab new).
func (s *Server) attachDelegate(ss *session, agentID string) *delegatedRun {
	in := ss.info()
	home, _ := s.homeDir()
	dir := in.Dir
	if dir == "" {
		dir = ss.dir
	}
	agentAdapter := lookupAgentAdapter(agentID)
	transcript := transcriptAdapterFor(agentID)
	var excludeFiles map[string]struct{}
	if in.AgentSession == "" && transcript != nil {
		excludeFiles = transcript.ExistingFiles(dir, home, in.AgentConfigDir)
	}

	candidate := &delegatedRun{
		sid:          ss.id,
		agent:        agentID,
		dir:          dir,
		home:         home,
		agentSession: in.AgentSession,
		resumed:      in.AgentSession != "",
		startedAt:    time.Now(),
		agentAdapter: agentAdapter,
		adapter:      transcript,
		excludeFiles: excludeFiles,
		status:       "running",
		stopCh:       make(chan struct{}),
	}
	if candidate.resumed && candidate.adapter != nil {
		candidate.seekResumedTranscript(ss)
	}

	s.mu.Lock()
	if s.delegates == nil {
		s.delegates = make(map[string]*delegatedRun)
	}
	if existing := s.delegates[ss.id]; existing != nil {
		s.mu.Unlock()
		return existing
	}
	s.delegates[ss.id] = candidate
	s.mu.Unlock()

	go s.tailDelegate(candidate, ss)
	return candidate
}

// delegateTookOver marks an active delegated turn as taken over by a human
// and wakes any waiters immediately.
func (s *Server) delegateTookOver(sid string) {
	d := s.getDelegate(sid)
	if d == nil {
		return
	}
	if d.finishTurn("taken_over", "", "") {
		if ss, err := s.session(sid); err == nil {
			ss.notify()
		}
	}
}

// doDelegateResult handles "delegate.result": returns the latest extracted
// result and status of a delegated session.
func (s *Server) doDelegateResult(req Request, _ string, _ *keptConn) (any, error) {
	if strings.TrimSpace(req.SID) == "" {
		return nil, errors.New("rex: delegate.result requires sid")
	}
	run := s.getDelegate(req.SID)
	ss, _ := s.session(req.SID)
	if run == nil {
		if ss == nil {
			return nil, fmt.Errorf("no session %q", req.SID)
		}
		in := ss.info()
		agentID := detectSessionAgent(ss, "")
		if agentID == "" {
			agentID = in.DelegatedAgent
		}
		adapter := lookupAgentAdapter(agentID)
		if adapter == nil {
			adapter = &cliAgentAdapter{id: agentID}
		}
		status := adapter.Status(nil, ss)
		result, agentSession, rawCapture := adapter.ReadResult(nil, ss)
		return DelegateResult{
			Session:      ss.id,
			Agent:        agentID,
			Status:       status,
			ExitCode:     in.ExitCode,
			AgentSession: agentSession,
			Result:       result,
			RawCapture:   rawCapture,
		}, nil
	}
	return run.snapshot(ss), nil
}

func (s *Server) registerDelegate(d *delegatedRun) {
	s.mu.Lock()
	if s.delegates == nil {
		s.delegates = make(map[string]*delegatedRun)
	}
	s.delegates[d.sid] = d
	s.mu.Unlock()
}

func (s *Server) getDelegate(sid string) *delegatedRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.delegates == nil {
		return nil
	}
	return s.delegates[sid]
}

// resolveDelegateAgent picks the installed agent binary on this host.
func resolveDelegateAgent(requested, mode, model, home, shell string) (id, binPath string, err error) {
	if requested != "" && requested != "auto" {
		if mode == "read-only" && !agentSupportsReadOnly(requested) {
			return "", "", fmt.Errorf("rex: agent %q has no read-only flag; refusing --mode read-only", requested)
		}
		if mode == "yolo" && !agentSupportsYolo(requested) {
			return "", "", fmt.Errorf("rex: agent %q has no auto-approve flag; refusing --mode yolo", requested)
		}
		if model != "" && !agentSupportsModel(requested) {
			return "", "", fmt.Errorf("rex: agent %q does not support --model", requested)
		}
		p, ok := findAgentBinary(requested, home, shell)
		if !ok {
			return "", "", fmt.Errorf("rex: agent %q is not installed on this host", requested)
		}
		return requested, p, nil
	}
	order := []string{"claude", "omp", "codex", "agy", "devin"}
	type candidate struct {
		id   string
		path string
		rank int // 0=present, 1=unknown, 2=missing
	}
	var eligible []candidate
	for _, cand := range order {
		if mode == "read-only" && !agentSupportsReadOnly(cand) {
			continue
		}
		if mode == "yolo" && !agentSupportsYolo(cand) {
			continue
		}
		if model != "" && !agentSupportsModel(cand) {
			continue
		}
		if p, ok := findAgentBinary(cand, home, shell); ok {
			rank := 1
			switch detectAgentAuthFunc(cand, home) {
			case AgentAuthPresent:
				rank = 0
			case AgentAuthMissing:
				rank = 2
			}
			eligible = append(eligible, candidate{id: cand, path: p, rank: rank})
		}
	}
	if len(eligible) > 0 {
		best := eligible[0]
		for _, c := range eligible[1:] {
			if c.rank < best.rank {
				best = c
			}
		}
		return best.id, best.path, nil
	}
	if mode == "read-only" {
		return "", "", errors.New("rex: no installed agent on this host supports --mode read-only")
	}
	if mode == "yolo" {
		return "", "", errors.New("rex: no installed agent on this host supports --mode yolo")
	}
	if model != "" {
		return "", "", errors.New("rex: no installed agent on this host supports --model")
	}
	return "", "", errors.New("rex: no known coding agent CLI is installed on this host")
}

func agentSupportsReadOnly(agentID string) bool {
	a := defaultAgentAdapters[canonicalAgentID(agentID)]
	return a != nil && a.supportsReadOnly
}

func agentSupportsYolo(agentID string) bool {
	a := defaultAgentAdapters[canonicalAgentID(agentID)]
	return a != nil && a.supportsYolo
}

func agentSupportsModel(agentID string) bool {
	a := defaultAgentAdapters[canonicalAgentID(agentID)]
	return a != nil && a.supportsModel
}

// buildDelegateLaunch returns the extra CLI arguments and environment
// overrides for launching agentID in interactive TUI mode.
func buildDelegateLaunch(agentID, mode, resume, agentSession string) (args []string, env []string, err error) {
	return buildDelegateLaunchWithModel(agentID, mode, resume, agentSession, "")
}

func buildDelegateLaunchWithModel(agentID, mode, resume, agentSession, model string) (args []string, env []string, err error) {
	a := defaultAgentAdapters[canonicalAgentID(agentID)]
	if a == nil {
		if mode == "read-only" {
			return nil, nil, fmt.Errorf("rex: agent %q has no read-only flag; refusing --mode read-only", agentID)
		}
		if mode == "yolo" {
			return nil, nil, fmt.Errorf("rex: agent %q has no auto-approve flag; refusing --mode yolo", agentID)
		}
		if model != "" {
			return nil, nil, fmt.Errorf("rex: agent %q does not support --model", agentID)
		}
		return nil, nil, nil
	}
	return a.launchWithSession(mode, resume, agentSession, model)
}

func delegateTabName(agentID, from, explicitName, prompt string) string {
	if s := strings.TrimSpace(explicitName); s != "" {
		return s
	}
	if s := summarizeDelegatePrompt(prompt, 28); s != "" {
		return s
	}
	if from != "" {
		return fmt.Sprintf("%s (%s)", agentID, from)
	}
	return agentID
}

// summarizeDelegatePrompt turns the first non-empty line of a prompt into
// a concise sidebar tab label (at most maxRunes runes).
func summarizeDelegatePrompt(prompt string, maxRunes int) string {
	line := strings.TrimSpace(prompt)
	if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	line = strings.Join(strings.Fields(line), " ")
	if line == "" {
		return ""
	}
	rs := []rune(line)
	if len(rs) <= maxRunes {
		return line
	}
	return strings.TrimSpace(string(rs[:maxRunes])) + "…"
}

// createDelegatedTab starts the agent session and attaches it to the
// matching project in the layout (or ungrouped tabs) so desktop/iOS/web
// show the live interactive TUI immediately.
func (s *Server) createDelegatedTab(dir, name string, cmd, env []string, peer, from, agentID string, labels map[string]string, sshAgentUnset bool, sshAgentSock string) (*session, error) {
	var created *session
	var createErr error

	s.applyMu.Lock()
	defer s.applyMu.Unlock()

	s.mu.Lock()
	raw, rev := s.layout, s.layoutRev
	s.mu.Unlock()
	st := layout.Parse(raw)

	w := matchProjectForDir(&st, dir)
	if w == nil {
		w = noProject(&st)
	}
	cols, rows := 120, 36
	if w.Active >= 0 && w.Active < len(w.Tabs) {
		if c, r := s.area(w.Tabs[w.Active].Root); c > 0 && r > 0 {
			cols, rows = c, r
		}
	} else if c, r := s.largest(w); c > 0 && r > 0 {
		cols, rows = c, r
	}

	ss, err := s.create(CreateOptions{
		Command:       cmd,
		Dir:           dir,
		Env:           env,
		Cols:          cols,
		Rows:          rows,
		CreatedBy:     ActorDelegate,
		Agent:         agentID,
		ParentSession: from,
		StampInput:    true,
		Labels:        labels,
		sshAgentUnset: sshAgentUnset,
		sshAgentSock:  sshAgentSock,
	}, peer)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	ss.delegatedFrom = from
	ss.delegatedAgent = agentID
	ss.mu.Unlock()
	created = ss

	node := &layout.Node{SID: ss.id, Dir: dir}
	t := layout.Tab{ID: layout.NewTabID(), Name: layout.Label(name), Root: node}
	insertTab(w, afterLocal(w), t, false)
	projectUsed(w)

	next, err := json.Marshal(&st)
	if err != nil {
		createErr = err
	} else if _, err := s.commitLayout(next, rev); err != nil {
		createErr = err
	}
	if createErr != nil {
		_ = s.killSession(created.id)
		return nil, createErr
	}
	return created, nil
}

// matchProjectForDir finds the project whose folder equals or contains dir.
func matchProjectForDir(st *layout.Store, dir string) *layout.Workspace {
	if dir == "" {
		return nil
	}
	clean := filepath.Clean(dir)
	var best *layout.Workspace
	for i := range st.Sessions {
		w := &st.Sessions[i]
		if w.Dir == "" {
			continue
		}
		if layout.SameDir(w.Dir, clean) {
			return w
		}
		rel, err := filepath.Rel(filepath.Clean(w.Dir), clean)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if best == nil || len(w.Dir) > len(best.Dir) {
				best = w
			}
		}
	}
	return best
}

func (s *Server) closeDelegatedTab(sid string) {
	if d := s.getDelegate(sid); d != nil {
		d.stop()
	}
	_ = s.killSession(sid)
	s.mu.Lock()
	delete(s.delegates, sid)
	s.mu.Unlock()
}

func (s *Server) killSession(sid string) error {
	_, err := s.doKill(Request{Op: "kill", SID: sid}, "", nil)
	return err
}

type tuiSnapshot struct {
	exited     bool
	idle       bool
	busy       bool      // an OSC 7501 status says working or blocked
	done       bool      // an OSC 7501 status says done
	statusAt   time.Time // Updated timestamp of the active OSC 7501 status
	rows       int
	output     uint64
	lastOutput time.Time
	bracketed  bool
	plainText  string
}

func waitTUIReady(ss *session, agentID string, maxWait time.Duration) {
	waitTUIReadyWith(func() tuiSnapshot { return sampleTUI(ss) }, agentID, maxWait, time.Now, time.Sleep)
}

// sampleTUI reads what the prompt driver looks at in a session.
func sampleTUI(ss *session) tuiSnapshot {
	in := ss.info()
	state := ""
	var statusAt time.Time
	if in.Status != nil {
		state = in.Status.State
		statusAt = in.Status.Updated
	}
	return tuiSnapshot{
		exited:     in.Exited,
		idle:       state == "idle",
		busy:       state == "working" || state == "blocked",
		done:       state == "done",
		statusAt:   statusAt,
		rows:       in.Rows,
		output:     in.Output,
		lastOutput: in.LastOutput,
		bracketed:  ss.bracketedPaste(),
		plainText:  sessionPlainText(ss),
	}
}

func waitTUIReadyWith(sample func() tuiSnapshot, agentID string, maxWait time.Duration, nowFn func() time.Time, sleepFn func(time.Duration)) {
	deadline := nowFn().Add(maxWait)
	var prevOut uint64
	var prevTxt string
	var lastChange time.Time
	seenVisible := false

	for {
		now := nowFn()
		snap := sample()
		if snap.exited {
			return
		}

		txt := snap.plainText
		if txt != "" {
			if !seenVisible {
				seenVisible = true
				prevOut = snap.output
				prevTxt = txt
				if !snap.lastOutput.IsZero() && snap.lastOutput.Before(now) {
					lastChange = snap.lastOutput
				} else {
					lastChange = now
				}
			} else if snap.output != prevOut || txt != prevTxt {
				prevOut = snap.output
				prevTxt = txt
				lastChange = now
			}

			quiet := now.Sub(lastChange)
			promptReady := hasPromptIndicator(txt) || hasDismissHint(snap)
			if _, msg, _ := detectFatalScreen(screenTail(txt, snap.rows)); msg != "" && quiet >= delegateReadyQuiet {
				return
			}

			if agentID == "claude" {
				if (snap.idle || promptReady) && quiet >= delegateReadyQuiet {
					return
				}
			} else {
				if (snap.idle || snap.bracketed || promptReady) && quiet >= delegateReadyQuiet {
					return
				}
				if quiet >= delegateReadyFallbackQuiet {
					return
				}
			}
		}

		if !now.Before(deadline) {
			return
		}
		sleep := delegateReadyPoll
		if rem := deadline.Sub(now); rem < sleep {
			sleep = rem
		}
		if sleep > 0 {
			sleepFn(sleep)
		}
	}
}

// hasPromptIndicator reports whether visible terminal text contains an
// interactive TUI input prompt glyph (❯, ›, or >).
func hasPromptIndicator(txt string) bool {
	if strings.Contains(txt, "❯") || strings.Contains(txt, "›") || strings.Contains(txt, "> ") {
		return true
	}
	for _, line := range strings.Split(txt, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == ">" || strings.HasPrefix(trimmed, "> ") {
			return true
		}
	}
	return false
}

// dismissHint matches a startup modal or notice an agent's TUI shows over
// its input box until Escape closes it: an explicit "esc to dismiss/close"
// hint, or Antigravity's "┃ Introducing …" announcement card.
var dismissHint = regexp.MustCompile(`(?i)\besc(ape)?\b[^\n]{0,32}\b(dismiss|close)\b|(?m)^\s*[┃│]\s*Introducing\s+\S`)

// screenTail returns the last rows lines of a session's text, which holds
// its scrollback too: what the screen shows, for a notice on it now.
func screenTail(txt string, rows int) string {
	if rows <= 0 {
		return txt
	}
	lines := strings.Split(txt, "\n")
	if len(lines) > rows {
		lines = lines[len(lines)-rows:]
	}
	return strings.Join(lines, "\n")
}

// fatalAuthScreen matches unrecoverable authentication walls rendered by an
// agent TUI before it can accept prompts (for example Claude Code's
// "Not logged in · Please run /login").
var fatalAuthScreen = regexp.MustCompile(`(?i)\bnot logged in\b|please run\s+/login|\bauthentication required\b|\binvalid api key\b|\bapi key not found\b|\bnot authenticated\b`)

// detectFatalScreen inspects visible terminal text for an unrecoverable
// startup/auth screen so delegation can fail fast with a structured code
// instead of retrying prompt pastes until timeout.
func detectFatalScreen(txt string) (code, msg, hint string) {
	if strings.TrimSpace(txt) == "" {
		return "", "", ""
	}
	if m := fatalAuthScreen.FindString(txt); m != "" {
		line := matchingScreenLine(txt, m)
		if line == "" {
			line = m
		}
		return "not_logged_in", line, "run the agent interactively to authenticate (for example /login) or select another --agent / --model"
	}
	return "", "", ""
}

func matchingScreenLine(txt, needle string) string {
	lowerNeedle := strings.ToLower(needle)
	lines := strings.Split(txt, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" && strings.Contains(strings.ToLower(line), lowerNeedle) {
			return truncateDiagLine(line, 180)
		}
	}
	return ""
}

func lastNonEmptyLine(txt string) string {
	lines := strings.Split(txt, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return truncateDiagLine(line, 180)
		}
	}
	return ""
}

func truncateDiagLine(s string, maxRunes int) string {
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(rs[:maxRunes])) + "…"
}

func synthesizeFailureDiagnostics(rawCapture string, exitCode int, existingCode, existingHint string) (code, msg, hint string) {
	code, hint = existingCode, existingHint
	if fc, fm, fh := detectFatalScreen(rawCapture); fc != "" {
		if code == "" {
			code = fc
		}
		if hint == "" {
			hint = fh
		}
		return code, fm, hint
	}
	tail := lastNonEmptyLine(rawCapture)
	if exitCode != 0 {
		if code == "" {
			code = "agent_exited"
		}
		if tail != "" {
			return code, fmt.Sprintf("agent exited with code %d: %s", exitCode, tail), hint
		}
		return code, fmt.Sprintf("agent exited with code %d", exitCode), hint
	}
	if tail != "" {
		if code == "" {
			code = "agent_error"
		}
		return code, tail, hint
	}
	if code == "" {
		code = "agent_error"
	}
	return code, "delegated turn failed", hint
}

// hasDismissHint reports whether the screen shows a notice that Escape
// dismisses.
func hasDismissHint(snap tuiSnapshot) bool {
	return dismissHint.MatchString(screenTail(snap.plainText, snap.rows))
}

// promptProbeRunes is how much of a prompt promptOnScreen looks for.
const promptProbeRunes = 24

// squash drops the spaces and box-drawing characters of s, so a prompt
// wrapped inside an input box still reads as one run of text.
func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || (r >= 0x2500 && r <= 0x259f) {
			return -1
		}
		return r
	}, s)
}

func promptProbes(prompt string) []string {
	rs := []rune(squash(prompt))
	if len(rs) == 0 {
		return nil
	}
	if len(rs) <= promptProbeRunes {
		return []string{string(rs)}
	}
	head := string(rs[:promptProbeRunes])
	tail := string(rs[len(rs)-promptProbeRunes:])
	if head == tail {
		return []string{head}
	}
	return []string{head, tail}
}

func pastedMarkerCount(txt string) int {
	return strings.Count(strings.ToLower(txt), "[pasted")
}

// promptOnScreen reports whether the screen shows the prompt, in the
// input box or the conversation: its first or last promptProbeRunes
// characters, or a long paste the TUI collapsed to a "[Pasted..." marker.
func promptOnScreen(txt, prompt string) bool {
	if pastedMarkerCount(txt) > 0 {
		return true
	}
	sq := squash(txt)
	for _, probe := range promptProbes(prompt) {
		if strings.Contains(sq, probe) {
			return true
		}
	}
	return false
}

// promptAppearedOnScreen reports whether pasting prompt added a new
// occurrence of the prompt's head or tail (or a collapsed "[Pasted..."
// marker) on the visible screen or in scrollback compared with pre, so
// text already present in TUI chrome does not mask a swallowed paste and
// long multi-line prompts whose opening lines scrolled out of the viewport
// still match near the cursor.
func promptAppearedOnScreen(pre, cur tuiSnapshot, prompt string) bool {
	preTail := screenTail(pre.plainText, pre.rows)
	curTail := screenTail(cur.plainText, cur.rows)
	if pastedMarkerCount(curTail) > pastedMarkerCount(preTail) ||
		pastedMarkerCount(cur.plainText) > pastedMarkerCount(pre.plainText) {
		return true
	}
	probes := promptProbes(prompt)
	if len(probes) == 0 {
		return false
	}
	preTailSq, curTailSq := squash(preTail), squash(curTail)
	preFullSq, curFullSq := squash(pre.plainText), squash(cur.plainText)
	for _, probe := range probes {
		if strings.Count(curTailSq, probe) > strings.Count(preTailSq, probe) {
			return true
		}
		if strings.Count(curFullSq, probe) > strings.Count(preFullSq, probe) {
			return true
		}
	}
	return false
}

// promptEchoAllowance is how many bytes a TUI may print after a paste of
// prompt, and the Returns after it, without having taken the prompt: the
// echo of the text and a redraw of its input box.
func promptEchoAllowance(prompt string) uint64 {
	return 2*uint64(len(prompt)) + 1024
}

func turnStartedByStatus(pre, cur tuiSnapshot) bool {
	if !pre.busy && cur.busy {
		return true
	}
	if cur.done && (!pre.done || cur.statusAt.After(pre.statusAt)) {
		return true
	}
	return false
}

// agentAnsweredWithoutTranscript covers a non-status agent whose transcript
// was not matched, yet took the prompt and printed a response beyond echo
// allowance without leaving a fresh notice or idle status on screen.
func agentAnsweredWithoutTranscript(afterPaste, post tuiSnapshot, preHint bool, prompt string) bool {
	if post.exited || post.idle || (!preHint && hasDismissHint(post)) {
		return false
	}
	printed := post.output - min(post.output, afterPaste.output)
	return printed > promptEchoAllowance(prompt)
}

// promptDriver abstracts the TUI operations of deliverTurnPrompt so unit
// tests can drive splash dismissal, input-box echo checks, retries, and
// failure paths deterministically without real sleeps.
type promptDriver struct {
	agent      string
	hasAdapter bool
	now        func() time.Time
	sleep      func(time.Duration)
	sample     func() tuiSnapshot
	sendEscape func() error
	paste      func(string) error
	sendReturn func()
	accepted   func() bool
	takenOver  func() bool
	waitAck    func(maxWait time.Duration, pre snapshotStatus) bool
}

type snapshotStatus struct {
	busy     bool
	done     bool
	statusAt time.Time
}

func statusOf(s tuiSnapshot) snapshotStatus {
	return snapshotStatus{busy: s.busy, done: s.done, statusAt: s.statusAt}
}

func (st snapshotStatus) started(cur tuiSnapshot) bool {
	return turnStartedByStatus(tuiSnapshot{busy: st.busy, done: st.done, statusAt: st.statusAt}, cur)
}

// dismissNoticesWith presses Escape while the screen shows a dismissible
// notice, then waits for the TUI to settle again: at most
// delegateDismissTries times, stopping if the hint stays after Escape (as
// conversation text does).
func dismissNoticesWith(drv promptDriver) {
	for range delegateDismissTries {
		snap := drv.sample()
		if snap.exited || !hasDismissHint(snap) {
			return
		}
		if err := drv.sendEscape(); err != nil {
			return
		}
		if !waitHintGoneWith(drv, delegateReadyFallbackQuiet) {
			return
		}
		waitTUIReadyWith(drv.sample, drv.agent, delegateReadyWait, drv.now, drv.sleep)
	}
}

func waitHintGoneWith(drv promptDriver, maxWait time.Duration) bool {
	deadline := drv.now().Add(maxWait)
	for {
		snap := drv.sample()
		if snap.exited || !hasDismissHint(snap) {
			return !snap.exited
		}
		now := drv.now()
		if !now.Before(deadline) {
			return false
		}
		sleep := delegateReadyPoll
		if rem := deadline.Sub(now); rem < sleep {
			sleep = rem
		}
		if sleep > 0 {
			drv.sleep(sleep)
		}
	}
}

func waitPromptEchoWith(drv promptDriver, pre tuiSnapshot, prompt string, maxWait time.Duration) bool {
	preSt := statusOf(pre)
	deadline := drv.now().Add(maxWait)
	for {
		if drv.accepted() {
			return true
		}
		cur := drv.sample()
		if cur.exited {
			return false
		}
		if preSt.started(cur) || promptAppearedOnScreen(pre, cur, prompt) {
			return true
		}
		now := drv.now()
		if !now.Before(deadline) {
			return false
		}
		sleep := delegateReadyPoll
		if rem := deadline.Sub(now); rem < sleep {
			sleep = rem
		}
		if sleep > 0 {
			drv.sleep(sleep)
		}
	}
}

func submitPromptWith(drv promptDriver, preSt snapshotStatus, preHint bool) bool {
	for range 4 {
		drv.sendReturn()
		if drv.waitAck(delegateEnterWait, preSt) {
			return true
		}
		if snap := drv.sample(); snap.exited || (!preHint && hasDismissHint(snap)) {
			return drv.accepted()
		}
	}
	return false
}

func deliverPromptWith(drv promptDriver, prompt string) error {
	if drv.sample().exited {
		return &delegateFailError{code: "agent_exited", msg: "rex: delegated agent exited before accepting prompt"}
	}
	dismissNoticesWith(drv)
	initial := drv.sample()
	if initial.exited {
		return &delegateFailError{code: "agent_exited", msg: "rex: delegated agent exited before accepting prompt"}
	}
	if code, msg, hint := detectFatalScreen(screenTail(initial.plainText, initial.rows)); code != "" {
		return &delegateFailError{code: code, msg: fmt.Sprintf("rex: delegated %s cannot accept prompt: %s", drv.agent, msg), hint: hint}
	}

	tries := max(delegatePromptTries, 1)
	for attempt := 0; attempt < tries; attempt++ {
		if attempt > 0 {
			if drv.takenOver != nil && drv.takenOver() {
				return errDelegateTakenOver
			}
			drv.sleep(delegateRetryBackoff * time.Duration(attempt))
			if drv.takenOver != nil && drv.takenOver() {
				return errDelegateTakenOver
			}
			if drv.accepted() {
				return nil
			}
			snap := drv.sample()
			if snap.exited {
				return &delegateFailError{code: "agent_exited", msg: "rex: delegated agent exited before accepting prompt"}
			}
			if code, msg, hint := detectFatalScreen(screenTail(snap.plainText, snap.rows)); code != "" {
				return &delegateFailError{code: code, msg: fmt.Sprintf("rex: delegated %s cannot accept prompt: %s", drv.agent, msg), hint: hint}
			}
			dismissNoticesWith(drv)
		}

		pre := drv.sample()
		if pre.exited {
			return &delegateFailError{code: "agent_exited", msg: "rex: delegated agent exited before accepting prompt"}
		}
		if code, msg, hint := detectFatalScreen(screenTail(pre.plainText, pre.rows)); code != "" {
			return &delegateFailError{code: code, msg: fmt.Sprintf("rex: delegated %s cannot accept prompt: %s", drv.agent, msg), hint: hint}
		}
		preSt := statusOf(pre)
		preHint := hasDismissHint(pre)

		alreadyEchoed := attempt > 0 && promptAppearedOnScreen(initial, pre, prompt)
		echoed := alreadyEchoed
		if !alreadyEchoed {
			if err := drv.paste(prompt); err != nil {
				return err
			}
			echoed = waitPromptEchoWith(drv, pre, prompt, delegateEchoWait)
		}

		if drv.takenOver != nil && drv.takenOver() {
			return errDelegateTakenOver
		}
		if drv.accepted() {
			return nil
		}
		cur := drv.sample()
		if cur.exited {
			return errors.New("rex: delegated agent exited before accepting prompt")
		}

		// Bracketed-paste TUIs always show pasted text (or a "[Pasted..."
		// chip) in the input box before Return is pressed. When nothing
		// appeared and no turn started, the paste was swallowed (e.g. by a
		// splash overlay): retry without sending Return to an empty box.
		if !echoed && (pre.bracketed || cur.bracketed) && !preSt.started(cur) {
			continue
		}

		if !alreadyEchoed {
			drv.sleep(delegatePasteDelay)
		}
		if !preHint && hasDismissHint(drv.sample()) {
			dismissNoticesWith(drv)
			afterDismiss := drv.sample()
			if echoed && !promptAppearedOnScreen(initial, afterDismiss, prompt) && !drv.accepted() && !preSt.started(afterDismiss) {
				continue
			}
		}

		afterPaste := drv.sample()
		if !drv.hasAdapter {
			drv.sendReturn()
			return nil
		}

		if submitPromptWith(drv, preSt, preHint) {
			return nil
		}

		post := drv.sample()
		if post.exited {
			if drv.accepted() {
				return nil
			}
			return errors.New("rex: delegated agent exited before accepting prompt")
		}
		if agentAnsweredWithoutTranscript(afterPaste, post, preHint, prompt) {
			return nil
		}
		if !post.idle && !(!preHint && hasDismissHint(post)) && echoed {
			if drv.waitAck(2*delegateEnterWait, preSt) {
				return nil
			}
			if agentAnsweredWithoutTranscript(afterPaste, drv.sample(), preHint, prompt) {
				return nil
			}
		}
	}

	last := drv.sample()
	if code, msg, hint := detectFatalScreen(screenTail(last.plainText, last.rows)); code != "" {
		return &delegateFailError{code: code, msg: fmt.Sprintf("rex: delegated %s cannot accept prompt: %s", drv.agent, msg), hint: hint}
	}
	if hasDismissHint(last) {
		return &delegateFailError{
			code: "startup_notice_blocked",
			msg:  fmt.Sprintf("rex: delegated %s prompt blocked by undismissed startup notice after %d attempts", drv.agent, tries),
		}
	}
	return &delegateFailError{
		code: "prompt_delivery_failed",
		msg:  fmt.Sprintf("rex: delegated %s did not accept prompt after %d attempts", drv.agent, tries),
	}
}

// deliverTurnPrompt types a prompt into the agent's TUI, verifies it
// entered the input box, and submits it (docs/MOD-016-peer-delegation.md,
// Prompt delivery): it dismisses startup notices with Escape, retries lost
// pastes with bounded backoff, and returns an error if all attempts fail.
func deliverTurnPrompt(d *delegatedRun, ss *session, prompt string) error {
	d.mu.Lock()
	before := d.promptCount
	if d.promptAckCh == nil {
		d.promptAckCh = make(chan struct{}, 1)
	}
	ackCh := d.promptAckCh
	d.mu.Unlock()
	// Drain any stale ack signal.
	select {
	case <-ackCh:
	default:
	}

	drv := promptDriver{
		agent:      d.agent,
		hasAdapter: d.adapter != nil,
		now:        time.Now,
		sleep:      time.Sleep,
		sample:     func() tuiSnapshot { return sampleTUI(ss) },
		sendEscape: func() error { return ss.keyFromActor(KeyInput{Key: "Escape"}, ActorDelegate, d.agent, "") },
		paste:      func(text string) error { return ss.pasteFromActor(text, ActorDelegate, d.agent, "") },
		sendReturn: func() { ss.write([]byte("\r")) },
		accepted:   func() bool { return d.promptAccepted(before) },
		takenOver:  func() bool { return d.getAgentAdapter().Status(d, ss) == "taken_over" },
		waitAck: func(maxWait time.Duration, preSt snapshotStatus) bool {
			return waitPromptAck(d, ss, ackCh, before, maxWait, preSt)
		},
	}
	return deliverPromptWith(drv, prompt)
}

// waitPromptAck waits at most maxWait for the transcript to record a
// prompt, OSC 7501 status to report the turn started/completed, or the
// turn to end.
func waitPromptAck(d *delegatedRun, ss *session, ackCh chan struct{}, before int, maxWait time.Duration, preSt snapshotStatus) bool {
	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	poll := time.NewTicker(delegateReadyPoll)
	defer poll.Stop()
	for {
		if d.promptAccepted(before) {
			return true
		}
		if ss != nil && preSt.started(sampleTUI(ss)) {
			return true
		}
		select {
		case <-ackCh:
			return true
		case <-ss.done:
			// Give tailDelegate a brief window to drain any final JSONL lines
			// written right before process exit.
			d.mu.Lock()
			td := d.turnDone
			d.mu.Unlock()
			if td != nil {
				select {
				case <-td:
				case <-time.After(100 * time.Millisecond):
				}
			}
			d.mu.Lock()
			accepted := d.promptCount > before || (d.status == "completed" && d.result != "")
			d.mu.Unlock()
			return accepted
		case <-timer.C:
			if d.promptAccepted(before) {
				return true
			}
			return ss != nil && preSt.started(sampleTUI(ss))
		case <-poll.C:
		}
	}
}

// promptAccepted reports whether the transcript recorded a prompt since
// it held before, or the turn already ended.
func (d *delegatedRun) promptAccepted(before int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.promptCount > before || d.status != "running"
}

func (s *Server) tailDelegate(d *delegatedRun, ss *session) {
	ticker := time.NewTicker(delegatePollInterval)
	defer ticker.Stop()

	adapter := d.getAgentAdapter()
	var partial strings.Builder
	for {
		select {
		case <-d.stopCh:
			return
		case <-ss.done:
			// Drain any final lines written right before process exit.
			s.pollTranscriptOnce(d, ss, &partial)
			in := ss.info()
			status := "completed"
			errCode, errMsg, hint := "", "", ""
			if in.ExitCode != 0 {
				status = "failed"
				errCode, errMsg, hint = synthesizeFailureDiagnostics(sessionPlainText(ss), in.ExitCode, "agent_exited", "")
			}
			if d.finishTurnWithDetails(status, partial.String(), errCode, errMsg, hint) && ss != nil {
				ss.notify()
			}
			return
		case <-ticker.C:
			s.pollTranscriptOnce(d, ss, &partial)
			switch adapter.Status(d, ss) {
			case "taken_over":
				if d.finishTurn("taken_over", "", "") && ss != nil {
					ss.notify()
				}
			case "blocked":
				msg := ""
				if st := ss.info().Status; st != nil {
					msg = st.Message()
				}
				if d.finishTurn("blocked", partial.String(), msg) && ss != nil {
					ss.notify()
				}
			case "completed":
				if d.finishTurn("completed", partial.String(), "") && ss != nil {
					ss.notify()
				}
			case "failed":
				msg := ""
				if st := ss.info().Status; st != nil {
					msg = st.Message()
				}
				errCode, hint := "", ""
				if msg == "" {
					errCode, msg, hint = synthesizeFailureDiagnostics(sessionPlainText(ss), ss.info().ExitCode, "", "")
				}
				if d.finishTurnWithDetails("failed", partial.String(), errCode, msg, hint) && ss != nil {
					ss.notify()
				}
			}
		}
	}
}

func (d *delegatedRun) seekResumedTranscript(ss *session) {
	if d.adapter == nil {
		return
	}
	d.mu.Lock()
	dir, home, agentSid := d.dir, d.home, d.agentSession
	d.mu.Unlock()

	tty, cfgDir := "", ""
	if ss != nil {
		if ss.p != nil {
			tty = ss.p.tty()
		}
		cfgDir = ss.info().AgentConfigDir
	}
	filePath := d.adapter.FindFile(dir, tty, home, cfgDir, agentSid, time.Time{}, nil)
	if filePath == "" {
		return
	}
	st, err := os.Stat(filePath)
	if err != nil || st.IsDir() {
		return
	}
	d.mu.Lock()
	d.filePath = filePath
	d.fileOffset = st.Size()
	d.mu.Unlock()
}

func (s *Server) pollTranscriptOnce(d *delegatedRun, ss *session, partial *strings.Builder) {
	if d.adapter == nil {
		return
	}
	d.mu.Lock()
	filePath := d.filePath
	offset := d.fileOffset
	dir, home, agentSid, startedAt := d.dir, d.home, d.agentSession, d.startedAt
	exclude := d.excludeFiles
	resumed := d.resumed
	d.mu.Unlock()

	if filePath == "" {
		cliAdapter, _ := d.getAgentAdapter().(*cliAgentAdapter)
		tty, cfgDir := "", ""
		if ss != nil {
			if ss.p != nil {
				tty = ss.p.tty()
			}
			in := ss.info()
			cfgDir = in.AgentConfigDir
			// Only trust ss.info().AgentSession for adapters that inspect the
			// exact foreground PID (e.g. claude). Other agents like omp fall
			// back to the newest file in the directory on Windows and would
			// poison agentSid with an old session ID before the new session
			// writes its file.
			if cliAdapter != nil && cliAdapter.trustSessionInfo && agentSid == "" && in.AgentSession != "" {
				agentSid = in.AgentSession
				d.mu.Lock()
				d.agentSession = agentSid
				d.mu.Unlock()
			}
		}
		if resumed {
			filePath = d.adapter.FindFile(dir, tty, home, cfgDir, agentSid, time.Time{}, nil)
		} else {
			filePath = d.adapter.FindFile(dir, tty, home, cfgDir, agentSid, startedAt, exclude)
		}
		if filePath == "" {
			return
		}
		d.mu.Lock()
		d.filePath = filePath
		if cliAdapter != nil && cliAdapter.sessionFromFile != nil && d.agentSession == "" {
			if id := cliAdapter.sessionFromFile(filePath); id != "" {
				d.agentSession = id
			}
		}
		d.mu.Unlock()
	}

	f, err := os.Open(filePath)
	if err != nil {
		return
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return
		}
	}

	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			offset += int64(len(line))
			ev := d.adapter.ParseRow(line)
			if ev.PromptAccepted {
				d.mu.Lock()
				d.promptCount++
				ch := d.promptAckCh
				d.mu.Unlock()
				if ch != nil {
					select {
					case ch <- struct{}{}:
					default:
					}
				}
			}
			if ev.SessionID != "" {
				d.mu.Lock()
				if d.agentSession == "" {
					d.agentSession = ev.SessionID
				}
				d.mu.Unlock()
			}
			if ev.AssistantText != "" {
				if partial.Len() > 0 {
					partial.WriteByte('\n')
				}
				partial.WriteString(ev.AssistantText)
			}
			if ev.TurnDone {
				text := partial.String()
				partial.Reset()
				var changed bool
				if ev.IsError {
					changed = d.finishTurn("failed", text, ev.ErrorText)
				} else {
					changed = d.finishTurn("completed", text, "")
				}
				if changed && ss != nil {
					ss.notify()
				}
			}
		}
		if err != nil {
			break
		}
	}
	d.mu.Lock()
	d.fileOffset = offset
	d.mu.Unlock()
}

func (s *Server) waitDelegateTurn(d *delegatedRun, ss *session, turnDone <-chan struct{}, timeout time.Duration, cancelOnTimeout bool) DelegateResult {
	if d.getAgentAdapter().Status(d, ss) == "taken_over" {
		d.finishTurn("taken_over", "", "")
		return d.snapshot(ss)
	}
	var timer <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timer = t.C
	}
	select {
	case <-turnDone:
		return d.snapshot(ss)
	case <-ss.done:
		// Wait briefly for tailDelegate to finish draining.
		select {
		case <-turnDone:
		case <-time.After(300 * time.Millisecond):
		}
		return d.snapshot(ss)
	case <-timer:
		if cancelOnTimeout {
			s.closeDelegatedTab(ss.id)
			res := d.snapshot(ss)
			res.Status = "timeout"
			res.Error = "timed out waiting for delegated turn (session cancelled)"
			return res
		}
		res := d.snapshot(ss)
		res.Status = "running"
		res.Error = "timed out waiting for delegated turn (session still running)"
		return res
	}
}

func sessionPlainText(ss *session) string {
	if ss == nil {
		return ""
	}
	return ss.plainText()
}

func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '[': // CSI
				i += 2
				for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
					i++
				}
				continue
			case ']', 'P', '_', '^': // OSC, DCS, APC, PM
				i += 2
				for i < len(s) && s[i] != 0x07 {
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i++
						break
					}
					i++
				}
				continue
			default:
				// Intermediate bytes (e.g. \x1b(B) followed by final byte 0x30..0x7e,
				// or 2-byte ESC sequence (e.g. \x1bH, \x1bM, \x1b=, \x1b>).
				if next >= 0x20 && next <= 0x2f {
					i += 2
					for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f {
						i++
					}
					continue
				}
				if next >= 0x30 && next <= 0x7e {
					i++
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return strings.TrimSpace(b.String())
}

func newDelegateUUID() string {
	return layout.NewUUIDv4()
}
