package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorex/internal/rex"
)

type sessionStartPayload struct {
	ConversationID string   `json:"conversationId"`
	SessionID      string   `json:"session_id"`
	Cwd            string   `json:"cwd"`
	WorkspacePaths []string `json:"workspacePaths"`
}

// maybeReportAgentResume emits a signed OSC 7577 Program Resume sequence to
// the controlling terminal when OSC7577_TOKEN is set and the agent passed a
// valid session identifier on stdin. Errors are ignored so hook execution
// never disrupts agent startup.
func maybeReportAgentResume(agent string) {
	token := os.Getenv("OSC7577_TOKEN")
	if token == "" {
		return
	}
	fi, err := os.Stdin.Stat()
	if err != nil || (fi.Mode()&os.ModeCharDevice) != 0 {
		return
	}
	reportAgentResume(agent, token, os.Stdin, nil, resumeOwnerPID(agent), time.Now())
}

// reportAgentResume parses a SessionStart hook JSON payload from stdin and
// writes an OSC 7577 sequence to tty (or the controlling terminal when tty is
// nil). Returns true when a report was written.
func reportAgentResume(agent, token string, stdin io.Reader, tty io.Writer, pid int, now time.Time) bool {
	if token == "" || stdin == nil || pid <= 0 {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, 64<<10))
	if err != nil || len(raw) == 0 {
		return false
	}
	var p sessionStartPayload
	if json.Unmarshal(raw, &p) != nil {
		return false
	}
	argv, cwd, ok := agentResumeArgs(agent, p)
	if !ok {
		return false
	}
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil && filepath.IsAbs(wd) {
			cwd = wd
		}
	}
	seq, ok := rex.FormatOSC7577(token, pid, now, argv, cwd)
	if !ok {
		return false
	}
	if tty != nil {
		_, err := io.WriteString(tty, seq)
		return err == nil
	}
	return writeControllingTTY(seq)
}

func agentResumeArgs(agent string, p sessionStartPayload) (argv []string, cwd string, ok bool) {
	switch agent {
	case "agy":
		id := strings.TrimSpace(p.ConversationID)
		if !rex.IsUUID(id) {
			return nil, "", false
		}
		if len(p.WorkspacePaths) > 0 {
			cwd = strings.TrimSpace(p.WorkspacePaths[0])
		}
		return []string{"agy", "--resume", id}, cwd, true
	case "claude":
		id := strings.TrimSpace(p.SessionID)
		if !rex.IsUUID(id) {
			return nil, "", false
		}
		return []string{"claude", "--resume", id}, strings.TrimSpace(p.Cwd), true
	case "codex":
		id := strings.TrimSpace(p.SessionID)
		if !rex.IsUUID(id) {
			return nil, "", false
		}
		return []string{"codex", "resume", id}, strings.TrimSpace(p.Cwd), true
	default:
		return nil, "", false
	}
}

// resumeOwnerPID walks up the parent chain from os.Getppid() to locate the
// owning agent process (skipping `/bin/sh -c` hook wrappers).
func resumeOwnerPID(agent string) int {
	ppid := os.Getppid()
	if ppid <= 1 {
		return ppid
	}
	cur := ppid
	firstNonShell := 0
	for range 6 {
		next, comm, ok := parentProcessInfo(cur)
		if !ok {
			break
		}
		name := rex.ShellName(comm)
		if name == agent {
			return cur
		}
		if firstNonShell == 0 && name != "" && rex.QuoterOf(name) == nil {
			firstNonShell = cur
		}
		if next <= 1 || next == cur {
			break
		}
		cur = next
	}
	if firstNonShell > 0 {
		return firstNonShell
	}
	return ppid
}
