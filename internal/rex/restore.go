package rex

import (
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"gorex/internal/layout"
)

// Restore timing budgets (docs/MOD-021-restore-agent-panes.md). Vars so tests
// can shorten waits without changing production defaults.
var (
	restorePromptTimeout  = 5 * time.Second
	restorePromptSettle   = 200 * time.Millisecond
	restoreVerifyTimeout  = 10 * time.Second
	restoreVerifyPoll     = 150 * time.Millisecond
	restoreNoSessionGrace = 3 * time.Second
)

// agentContinueCommands maps known coding-agent binary names to their generic
// continue commands when no conversation UUID is recorded.
var agentContinueCommands = map[string]string{
	"claude": "claude --continue",
	"codex":  "codex resume --last",
	"omp":    "omp --continue",
	"pi":     "pi --continue",
	"agy":    "agy --continue",
}

// AgentKind returns the canonical coding-agent name of program path or name,
// or "" when the program is not a known coding agent.
func AgentKind(name string) string {
	k := ShellName(name)
	if _, ok := agentContinueCommands[k]; ok {
		return k
	}
	return ""
}

// AgentContinue returns the fallback continue command for the named coding
// agent, or "" when name is not a known coding agent.
func AgentContinue(name string) string {
	return agentContinueCommands[ShellName(name)]
}

// BuildResumeCommand builds the shell-quoted resume command for a saved pane
// node when it has a persisted OSC 7577 Program Resume command or ran a known
// coding agent and shell quoting is supported.
// It returns the command, canonical agent or program name, resumed conversation
// UUID (empty for OSC 7577 or --continue fallback), and whether a resume
// command applies.
func BuildResumeCommand(shell string, n layout.Node) (cmd, agent, conversation string, ok bool) {
	if QuoterOf(shell) == nil {
		return "", "", "", false
	}
	if len(n.ResumeCommand) > 0 {
		// OSC 7577 Revision 0.6: if the report explicitly specified cwd and
		// that directory no longer exists, do not resume the record.
		cwdPrefix := ""
		if n.ResumeCwd != "" {
			st, err := os.Stat(n.ResumeCwd)
			if err != nil || !st.IsDir() {
				if n.ResumeCwdExplicit {
					return "", "", "", false
				}
			} else if !layout.SameDir(n.ResumeCwd, n.Dir) {
				cwdPrefix = n.ResumeCwd
			}
		}
		if c, cok := FormatResumeCommand(shell, n.ResumeCommand, cwdPrefix); cok {
			prog := AgentKind(n.ResumeCommand[0])
			if prog == "" {
				prog = ShellName(n.ResumeCommand[0])
			}
			return c, prog, "", true
		}
		return "", "", "", false
	}
	agent = AgentKind(n.Prog)
	if agent == "" {
		return "", "", "", false
	}
	switch agent {
	case "claude":
		if IsUUID(n.AgentSession) {
			var exe string
			if len(n.Args) > 0 {
				exe = n.Args[0]
			}
			if c, cok := ClaudeResumeExe(shell, exe, n.AgentSession, n.AgentConfigDir); cok {
				return c, agent, n.AgentSession, true
			}
		}
	case "omp":
		if IsUUID(n.AgentSession) {
			if c, ook := OmpResume(shell, n.AgentSession); ook {
				return c, agent, n.AgentSession, true
			}
		}
	case "agy":
		if IsUUID(n.AgentSession) {
			if c, aok := AgyResume(shell, n.AgentSession); aok {
				return c, agent, n.AgentSession, true
			}
		}
	}
	return agentContinueCommands[agent], agent, "", true
}

// StripANSI removes ANSI/VT escape sequences from terminal text.
func StripANSI(s string) string { return stripANSI(s) }

// LastOutputLine returns the last non-empty, non-prompt output line from raw
// terminal text, truncated to at most 160 runes.
func LastOutputLine(raw string) string {
	plain := stripANSI(raw)
	rawLines := strings.Split(plain, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		// Carriage returns overwrite the current line; keep the final non-empty segment.
		if idx := strings.LastIndexByte(line, '\r'); idx >= 0 {
			if tail := strings.TrimSpace(line[idx+1:]); tail != "" {
				line = tail
			} else {
				line = strings.TrimRight(line[:idx], "\r")
			}
		}
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	chosen := lines[len(lines)-1]
	if len(lines) > 1 && looksLikePrompt(chosen) {
		chosen = lines[len(lines)-2]
	}
	return truncateRunes(chosen, 160)
}

// LastNewOutputLine extracts the last non-empty, non-prompt line from the
// output added after before.
func LastNewOutputLine(before, after string) string {
	bPlain := stripANSI(before)
	aPlain := stripANSI(after)
	var delta string
	if strings.HasPrefix(aPlain, bPlain) {
		delta = aPlain[len(bPlain):]
	} else {
		bLines := strings.Split(bPlain, "\n")
		aLines := strings.Split(aPlain, "\n")
		i := 0
		for i < len(bLines) && i < len(aLines) && bLines[i] == aLines[i] {
			i++
		}
		if i < len(aLines) {
			delta = strings.Join(aLines[i:], "\n")
		}
	}
	if line := LastOutputLine(delta); line != "" {
		return line
	}
	return LastOutputLine(aPlain)
}

func looksLikePrompt(line string) bool {
	if line == "" {
		return false
	}
	for _, suf := range []string{"$", "%", "#", ">", "❯"} {
		if strings.HasSuffix(line, suf) {
			return true
		}
	}
	return false
}

func endsWithPrompt(plain string) bool {
	lines := strings.Split(plain, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return looksLikePrompt(line)
		}
	}
	return false
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	n := 0
	for i := range s {
		if n == maxRunes {
			return s[:i]
		}
		n++
	}
	return s
}

// paneRestoreState tracks per-session restore idempotency and final status on
// the server so concurrent or repeated restore.run calls never double-launch.
type paneRestoreState struct {
	done   chan struct{}
	result RestorePaneResult
}

func (s *Server) doRestoreRun(req Request, _ string, _ *keptConn) (any, error) {
	var opts RestoreRequest
	if req.Restore != nil {
		opts = *req.Restore
	}
	s.mu.Lock()
	raw := s.layout
	s.mu.Unlock()
	st := layout.Parse(raw)

	var nodes []layout.Node
	for _, w := range st.Sessions {
		for _, t := range w.Tabs {
			for _, r := range t.Roots() {
				for _, n := range layout.Leaves(r) {
					if n.Host != "" || n.SID == "" {
						continue
					}
					if opts.Pane != "" && n.SID != opts.Pane && n.ID != opts.Pane {
						continue
					}
					nodes = append(nodes, *n)
				}
			}
		}
	}
	if opts.Pane != "" && len(nodes) == 0 {
		return nil, errors.New("rex: no such pane in layout")
	}

	out := RestoreResult{Panes: make([]RestorePaneResult, 0, len(nodes))}
	for _, n := range nodes {
		out.Panes = append(out.Panes, s.restoreOnePane(n, opts))
	}
	return out, nil
}

func (s *Server) restoreOnePane(n layout.Node, opts RestoreRequest) RestorePaneResult {
	paneID := n.SID
	if n.ID != "" {
		paneID = n.ID
	}
	s.mu.Lock()
	ss := s.sessions[n.SID]
	s.mu.Unlock()
	if ss == nil {
		ss = s.awaitRestore(n.SID)
	}
	if ss == nil || ss.hasExited() {
		return RestorePaneResult{
			Pane:   paneID,
			SID:    n.SID,
			Status: "failed",
			Detail: "session not running",
		}
	}
	nodeForCmd := n
	if ss.dir != "" {
		nodeForCmd.Dir = ss.dir
	}
	cmd, agent, conv, ok := BuildResumeCommand(ss.shell, nodeForCmd)
	if !ok {
		return RestorePaneResult{
			Pane:   paneID,
			SID:    n.SID,
			Status: "shell",
		}
	}
	if opts.DryRun {
		return RestorePaneResult{
			Pane:         paneID,
			SID:          n.SID,
			Agent:        agent,
			Conversation: conv,
			Command:      cmd,
			Status:       "resumed",
			Detail:       "dry-run",
		}
	}

	// One-shot per-SID guard: if another client already triggered restore for
	// this session, wait for or return its recorded result without typing again.
	s.mu.Lock()
	if s.restored == nil {
		s.restored = map[string]*paneRestoreState{}
	}
	if prev, exists := s.restored[n.SID]; exists {
		s.mu.Unlock()
		if opts.Wait {
			<-prev.done
			s.mu.Lock()
			res := prev.result
			s.mu.Unlock()
			return res
		}
		select {
		case <-prev.done:
			s.mu.Lock()
			res := prev.result
			s.mu.Unlock()
			return res
		default:
			return RestorePaneResult{
				Pane:         paneID,
				SID:          n.SID,
				Agent:        agent,
				Conversation: conv,
				Command:      cmd,
				Status:       "resumed",
			}
		}
	}
	state := &paneRestoreState{
		done: make(chan struct{}),
		result: RestorePaneResult{
			Pane:         paneID,
			SID:          n.SID,
			Agent:        agent,
			Conversation: conv,
			Command:      cmd,
			Status:       "resumed",
		},
	}
	s.restored[n.SID] = state
	s.mu.Unlock()

	run := func() RestorePaneResult {
		res := s.execAndVerifyRestore(ss, paneID, agent, conv, cmd)
		if res.Status == "failed" && len(n.ResumeCommand) > 0 {
			s.clearNodeResume(n.SID)
		}
		s.mu.Lock()
		state.result = res
		s.mu.Unlock()
		close(state.done)
		return res
	}
	if opts.Wait {
		return run()
	}
	go run()
	return RestorePaneResult{
		Pane:         paneID,
		SID:          n.SID,
		Agent:        agent,
		Conversation: conv,
		Command:      cmd,
		Status:       "resumed",
	}
}

// clearNodeResume removes a failed OSC 7577 resume command from the saved
// layout so a subsequent restart does not retry a failed resume (OSC 7577).
func (s *Server) clearNodeResume(sid string) {
	s.mu.Lock()
	raw, rev := s.layout, s.layoutRev
	s.mu.Unlock()
	st := layout.Parse(raw)
	changed := false
	for _, n := range localSIDs(&st) {
		if n.SID == sid && (len(n.ResumeCommand) > 0 || n.ResumeCwd != "" || n.ResumeCwdExplicit) {
			n.ResumeCommand, n.ResumeCwd, n.ResumeCwdExplicit = nil, "", false
			changed = true
		}
	}
	if !changed {
		return
	}
	l := encodeLayout(&st)
	s.mu.Lock()
	if s.layoutRev != rev || s.stopping {
		s.mu.Unlock()
		return
	}
	s.layout = l
	s.mu.Unlock()
	s.writeLayout(rev, false)
}

func (s *Server) execAndVerifyRestore(ss *session, paneID, agent, conv, cmd string) RestorePaneResult {
	base := RestorePaneResult{
		Pane:         paneID,
		SID:          ss.id,
		Agent:        agent,
		Conversation: conv,
		Command:      cmd,
	}
	if !waitShellReady(ss) {
		base.Status = "failed"
		base.Detail = "shell prompt timed out"
		return base
	}
	before := ss.plainText()
	if err := ss.inputFromActor([]byte(cmd+"\r"), ActorHuman, "", "", "restore"); err != nil {
		base.Status = "failed"
		base.Detail = err.Error()
		return base
	}
	return verifyRestore(ss, base, before)
}

// waitShellReady waits up to restorePromptTimeout for the shell to be idle
// after producing initial output (or after a short fallback) and stay idle for
// restorePromptSettle, avoiding swallowed input during shell profile startup.
func waitShellReady(ss *session) bool {
	start := time.Now()
	deadline := start.Add(restorePromptTimeout)
	var idleSince time.Time
	for time.Now().Before(deadline) {
		in := ss.info()
		if in.Exited {
			return false
		}
		hasOutput := len(ss.plainText()) > 0 || time.Since(start) >= 300*time.Millisecond
		if in.Idle && hasOutput {
			if idleSince.IsZero() {
				idleSince = time.Now()
			}
			if time.Since(idleSince) >= restorePromptSettle {
				return true
			}
		} else {
			idleSince = time.Time{}
		}
		time.Sleep(25 * time.Millisecond)
	}
	in := ss.info()
	return !in.Exited && in.Idle
}

// verifyRestore monitors ss after typing the resume command for up to
// restoreVerifyTimeout:
//   - SessionInfo.AgentSession becoming non-empty marks "resumed".
//   - Transitioning !Idle -> Idle without AgentSession marks "failed" immediately.
//   - Agents without AgentSession reporting staying !Idle for restoreNoSessionGrace
//     mark "resumed".
//   - On failure, Detail is the last non-empty non-prompt line from new output.
func verifyRestore(ss *session, base RestorePaneResult, before string) RestorePaneResult {
	start := time.Now()
	deadline := start.Add(restoreVerifyTimeout)
	reportsSession := base.Agent == "claude" || base.Agent == "omp"
	sawBusy := false
	var busySince time.Time

	for {
		in := ss.info()
		if in.Exited {
			base.Status = "failed"
			if line := LastNewOutputLine(before, ss.plainText()); line != "" {
				base.Detail = line
			} else {
				base.Detail = "exited"
			}
			return base
		}
		if in.AgentSession != "" {
			base.Status = "resumed"
			base.Conversation = in.AgentSession
			return base
		}
		if !in.Idle {
			if !sawBusy {
				sawBusy = true
				busySince = time.Now()
			}
			if !reportsSession && time.Since(busySince) >= restoreNoSessionGrace {
				base.Status = "resumed"
				return base
			}
		} else if sawBusy {
			// Give output a brief moment to flush to the screen buffer.
			time.Sleep(50 * time.Millisecond)
			base.Status = "failed"
			if line := LastNewOutputLine(before, ss.plainText()); line != "" {
				base.Detail = line
			} else {
				base.Detail = "exited"
			}
			return base
		} else if time.Since(start) >= 1500*time.Millisecond {
			// A command that exited faster than one poll interval (e.g. instant
			// auth failure) leaves the shell idle with new output ending at a
			// prompt. Fail fast instead of waiting out the full 10s budget.
			after := ss.plainText()
			if len(after) > len(before) && endsWithPrompt(after) {
				if line := LastNewOutputLine(before, after); line != "" {
					base.Status = "failed"
					base.Detail = line
					return base
				}
			}
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(restoreVerifyPoll)
	}

	in := ss.info()
	if in.AgentSession != "" {
		base.Status = "resumed"
		base.Conversation = in.AgentSession
		return base
	}
	if !in.Exited && !in.Idle {
		base.Status = "resumed"
		return base
	}
	base.Status = "failed"
	if line := LastNewOutputLine(before, ss.plainText()); line != "" {
		base.Detail = line
	} else {
		base.Detail = "did not resume"
	}
	return base
}
