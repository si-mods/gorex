//go:build darwin || linux || windows

package rex

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// AgentAdapter isolates per-agent CLI launch flags, prompt delivery, status
// reporting, and result extraction behind four small methods
// (docs/MOD-020-orthogonal-primitives.md).
type AgentAdapter interface {
	Launch(dir, mode, model, resumeID string) (cmd []string, env []string, err error)
	Deliver(d *delegatedRun, ss *session, prompt string) error
	Status(d *delegatedRun, ss *session) string
	ReadResult(d *delegatedRun, ss *session) (result, agentSession, rawCapture string)
}

type cliAgentAdapter struct {
	id               string
	supportsReadOnly bool
	supportsYolo     bool
	modelFlag        string
	trustSessionInfo bool
	transcript       agentTranscript
	launchArgs       func(mode, resumeID, agentSession string) (args []string, env []string, err error)
	sessionFromFile  func(filePath string) string
}

var defaultAgentAdapters = map[string]*cliAgentAdapter{
	"claude": {
		id:               "claude",
		supportsReadOnly: true,
		supportsYolo:     true,
		modelFlag:        "--model",
		trustSessionInfo: true,
		transcript:       claudeTranscript{},
		launchArgs: func(mode, resumeID, agentSession string) (args []string, env []string, err error) {
			if resumeID != "" {
				args = append(args, "--resume", resumeID)
			} else if agentSession != "" {
				args = append(args, "--session-id", agentSession)
			}
			switch mode {
			case "read-only":
				args = append(args, "--permission-mode", "plan")
			case "yolo":
				args = append(args, "--permission-mode", "bypassPermissions")
			}
			// Strip nested-session markers (as in yetone/magpie's cleanClaudeEnv)
			// without overriding entrypoint.
			env = []string{"CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT=", "CLAUDE_CODE_SSE_PORT="}
			return args, env, nil
		},
	},
	"codex": {
		id:               "codex",
		supportsReadOnly: true,
		supportsYolo:     true,
		modelFlag:        "--model",
		transcript:       codexTranscript{},
		launchArgs: func(mode, resumeID, _ string) (args []string, env []string, err error) {
			if resumeID != "" {
				args = append(args, "resume", resumeID)
			}
			switch mode {
			case "read-only":
				args = append(args, "--sandbox", "read-only")
			case "yolo":
				args = append(args, "--full-auto")
			}
			return args, nil, nil
		},
	},
	"omp": {
		id:         "omp",
		modelFlag:  "--model",
		transcript: ompTranscript{},
		launchArgs: func(_, resumeID, _ string) (args []string, env []string, err error) {
			if resumeID != "" {
				args = append(args, "--resume", resumeID)
			}
			return args, nil, nil
		},
		sessionFromFile: func(filePath string) string {
			return ompID(filepath.Base(filePath))
		},
	},
	"agy": {
		id:         "agy",
		modelFlag:  "--model",
		transcript: agyTranscript{},
		launchArgs: func(_, _, _ string) ([]string, []string, error) {
			return nil, nil, nil
		},
	},
	"devin": {
		id:         "devin",
		modelFlag:  "--model",
		transcript: devinTranscript{},
		launchArgs: func(_, _, _ string) ([]string, []string, error) {
			return nil, []string{"DEVIN_SESSION_STORE=files"}, nil
		},
	},
}

// canonicalAgentID maps a program name, OSC 7501 app name, or agent label to
// one of the registered AgentAdapter IDs, or "" if unknown.
func canonicalAgentID(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	if strings.ContainsAny(s, `/\`) {
		s = filepath.Base(strings.ReplaceAll(s, `\`, "/"))
	}
	for _, ext := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		s = strings.TrimSuffix(s, ext)
	}
	switch s {
	case "claude", "claude code", "claude-code":
		return "claude"
	case "codex":
		return "codex"
	case "agy", "antigravity", "antigravity-cli":
		return "agy"
	case "omp", "oh-my-pi":
		return "omp"
	case "devin":
		return "devin"
	default:
		return ""
	}
}

// lookupAgentAdapter returns the AgentAdapter for agentID, or nil when no
// supported adapter is registered for it.
func lookupAgentAdapter(agentID string) AgentAdapter {
	id := canonicalAgentID(agentID)
	if id == "" {
		return nil
	}
	return defaultAgentAdapters[id]
}

// detectSessionAgent infers which supported coding agent is running in ss from
// delegation metadata, actor labels, OSC 7501 status, foreground process, or
// explicit fallback.
func detectSessionAgent(ss *session, explicitAgent string) string {
	if ss != nil {
		in := ss.info()
		candidates := []string{
			in.DelegatedAgent,
			in.AgentActor.Agent,
		}
		if in.Status != nil {
			candidates = append(candidates, in.Status.App)
		}
		for _, st := range in.Statuses {
			candidates = append(candidates, st.App)
		}
		candidates = append(candidates, in.Program)
		if in.Command {
			candidates = append(candidates, in.Shell)
		}
		for _, cand := range candidates {
			if id := canonicalAgentID(cand); id != "" {
				return id
			}
		}
	}
	if explicitAgent != "" && explicitAgent != "auto" {
		return canonicalAgentID(explicitAgent)
	}
	return ""
}

func (a *cliAgentAdapter) Launch(_ string, mode, model, resumeID string) ([]string, []string, error) {
	agentSession := ""
	if a.id == "claude" && resumeID == "" {
		agentSession = newDelegateUUID()
	}
	args, env, err := a.launchWithSession(mode, model, resumeID, agentSession)
	if err != nil {
		return nil, nil, err
	}
	cmd := make([]string, 0, 1+len(args))
	cmd = append(cmd, a.id)
	cmd = append(cmd, args...)
	return cmd, env, nil
}

func (a *cliAgentAdapter) launchWithSession(mode, model, resumeID, agentSession string) ([]string, []string, error) {
	if mode == "" {
		mode = "full"
	}
	if mode == "read-only" && !a.supportsReadOnly {
		return nil, nil, fmt.Errorf("rex: agent %q has no read-only flag; refusing --mode read-only", a.id)
	}
	if mode == "yolo" && !a.supportsYolo {
		return nil, nil, fmt.Errorf("rex: agent %q has no auto-approve flag; refusing --mode yolo", a.id)
	}
	model = strings.TrimSpace(model)
	if model != "" && a.modelFlag == "" {
		return nil, nil, fmt.Errorf("rex: agent %q has no model flag; refusing --model", a.id)
	}
	var args, env []string
	var err error
	if a.launchArgs != nil {
		args, env, err = a.launchArgs(mode, resumeID, agentSession)
		if err != nil {
			return nil, nil, err
		}
	}
	if model != "" {
		args = append(args, a.modelFlag, model)
	}
	return args, env, nil
}

func (a *cliAgentAdapter) Deliver(d *delegatedRun, ss *session, prompt string) error {
	return deliverTurnPrompt(d, ss, prompt)
}

func (a *cliAgentAdapter) Status(d *delegatedRun, ss *session) string {
	var runStatus string
	var turnStarted time.Time
	var hasTranscriptFile bool
	if d != nil {
		d.mu.Lock()
		runStatus = d.status
		turnStarted = d.turnStartedAt
		hasTranscriptFile = d.filePath != ""
		d.mu.Unlock()
		switch runStatus {
		case "completed", "failed", "timeout", "taken_over":
			return runStatus
		}
	}
	if ss != nil {
		in := ss.info()
		if !in.AgentActor.TookOverAt.IsZero() && (turnStarted.IsZero() || !in.AgentActor.TookOverAt.Before(turnStarted)) {
			return "taken_over"
		}
		if in.Exited {
			if in.ExitCode == 0 {
				return "completed"
			}
			return "failed"
		}
		if st := in.Status; st != nil {
			switch st.State {
			case "blocked":
				return "blocked"
			case "error":
				if !hasTranscriptFile && (turnStarted.IsZero() || !st.Updated.Before(turnStarted)) {
					return "failed"
				}
			case "done":
				if !hasTranscriptFile && (turnStarted.IsZero() || !st.Updated.Before(turnStarted)) {
					return "completed"
				}
			}
		}
	}
	if runStatus != "" {
		return runStatus
	}
	return "running"
}

func (a *cliAgentAdapter) ReadResult(d *delegatedRun, ss *session) (result, agentSession, rawCapture string) {
	status := ""
	if d != nil {
		d.mu.Lock()
		result = d.result
		agentSession = d.agentSession
		status = d.status
		d.mu.Unlock()
	}
	if ss != nil {
		if agentSession == "" {
			agentSession = ss.info().AgentSession
		}
		if status == "" || status == "running" {
			status = a.Status(d, ss)
		}
		if result == "" || status == "blocked" || status == "failed" || status == "taken_over" {
			rawCapture = sessionPlainText(ss)
		}
	}
	return result, agentSession, rawCapture
}

func launchSessionID(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--session-id" {
			return args[i+1]
		}
	}
	return ""
}
