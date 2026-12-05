package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gorex/internal/layout"
	"gorex/internal/rex"
)

type delegateParams struct {
	Agent           string
	Model           string
	Project         string
	Dir             string
	Name            string
	PromptName      string
	Prompt          string
	Mode            string
	SessionID       string
	Resume          string
	ResultSID       string
	Labels          map[string]string
	Async           bool
	Keep            bool
	DryRun          bool
	Progress        bool
	Timeout         time.Duration
	CancelOnTimeout bool
	AsJSON          bool
	CmdName         string
}

func delegateCmd(args []string, out, errOut io.Writer) (int, bool) {
	wantJSON := hasJSONFlagBeforeDashDash(args)
	fs := flagSet("delegate", errOut)
	agent := fs.String("agent", "auto", "agent CLI ID (auto, claude, omp, codex, agy, devin, or id:model)")
	model := fs.String("model", "", "model name for multi-model agent CLIs")
	dir := fs.String("dir", "", "working directory on the target host")
	name := fs.String("name", "", "tab label on the target host (defaults to a short prompt summary)")
	mode := fs.String("mode", "full", "execution mode hint (full, read-only, or yolo)")
	sessionID := fs.String("session", "", "existing delegated session ID for a warm follow-up turn")
	resume := fs.String("resume", "", "agent conversation ID for a cold follow-up")
	resultSID := fs.String("result", "", "fetch the latest result of a delegated session ID")
	var labelPairs stringList
	fs.Var(&labelPairs, "label", "attach KEY=VALUE label to the delegated session (repeatable)")
	async := fs.Bool("async", false, "return immediately after starting the turn")
	keep := fs.Bool("keep", false, "keep the delegated tab open after synchronous exit")
	progress := fs.Bool("progress", false, "print phase progress updates to stderr")
	timeout := fs.Duration("timeout", 10*time.Minute, "synchronous wait timeout (0 waits indefinitely)")
	cancelOnTimeout := fs.Bool("cancel-on-timeout", false, "kill the remote session if --timeout expires")
	asJSON := fs.Bool("json", false, "print JSON")
	var flagErr strings.Builder
	if wantJSON {
		fs.SetOutput(&flagErr)
	}
	if code, stop := parse(fs, args); stop {
		if wantJSON && code != ExitOK {
			msg := strings.TrimSpace(flagErr.String())
			if msg == "" {
				msg = "invalid flags"
			}
			emitDelegateError(out, errOut, true, "", "", "", "", "invalid_usage", msg, "")
		} else if flagErr.Len() > 0 {
			fmt.Fprint(errOut, flagErr.String())
		}
		return code, true
	}

	labels, err := parseLabelMap(labelPairs)
	if err != nil {
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "invalid_usage", "gorex delegate: "+err.Error(), "")
		return ExitUsage, true
	}

	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if *resultSID == "" && prompt == "" {
		emitDelegateError(out, errOut, *asJSON, "", "", *agent, *model, "invalid_usage", "gorex delegate: prompt required after -- (or pass --result SESSION)", "")
		return ExitUsage, true
	}

	return runDelegate(delegateParams{
		Agent:           *agent,
		Model:           *model,
		Dir:             *dir,
		Name:            *name,
		Prompt:          prompt,
		Mode:            *mode,
		SessionID:       *sessionID,
		Resume:          *resume,
		ResultSID:       *resultSID,
		Labels:          labels,
		Async:           *async,
		Keep:            *keep,
		Progress:        *progress,
		Timeout:         *timeout,
		CancelOnTimeout: *cancelOnTimeout,
		AsJSON:          *asJSON,
		CmdName:         "gorex delegate",
	}, out, errOut)
}

type delegateDryRunOutput struct {
	Status     string            `json:"status"`
	Host       string            `json:"host,omitempty"`
	PromptName string            `json:"promptName,omitempty"`
	Agent      string            `json:"agent,omitempty"`
	Model      string            `json:"model,omitempty"`
	Mode       string            `json:"mode,omitempty"`
	Dir        string            `json:"dir,omitempty"`
	Name       string            `json:"name,omitempty"`
	Session    string            `json:"session,omitempty"`
	Resume     string            `json:"resume,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Prompt     string            `json:"prompt"`
}

func emitDelegateError(out, errOut io.Writer, asJSON bool, host, session, agent, model, errCode, msg, hint string) {
	if asJSON {
		WriteJSON(out, delegateOutput{
			Host:      host,
			ServerDir: delegateServerDir(),
			Session:   session,
			Agent:     agent,
			Model:     model,
			Status:    "failed",
			Error:     msg,
			ErrorCode: errCode,
			Hint:      hint,
		})
		return
	}
	fmt.Fprintln(errOut, msg)
	if hint != "" {
		fmt.Fprintf(errOut, "hint: %s\n", hint)
	}
}

func runDelegate(p delegateParams, out, errOut io.Writer) (int, bool) {
	cmdName := p.CmdName
	if cmdName == "" {
		cmdName = "gorex delegate"
	}
	if p.Timeout < 0 {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "invalid_usage", fmt.Sprintf("%s: --timeout must not be negative", cmdName), "")
		return ExitUsage, true
	}
	if p.Mode != "full" && p.Mode != "read-only" && p.Mode != "yolo" {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "invalid_usage", fmt.Sprintf("%s: invalid --mode %q (want full, read-only, or yolo)", cmdName, p.Mode), "")
		return ExitUsage, true
	}
	if p.Project != "" && p.Dir != "" {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "invalid_usage", fmt.Sprintf("%s: use --project or --dir, not both", cmdName), "")
		return ExitUsage, true
	}
	if p.ResultSID == "" && strings.TrimSpace(p.Prompt) == "" {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "invalid_usage", fmt.Sprintf("%s: prompt must not be empty", cmdName), "")
		return ExitUsage, true
	}

	if p.DryRun && p.Project == "" {
		emitDryRun(out, serverTarget, p, p.Dir)
		return ExitOK, true
	}

	if code, stop := guardEphemeral(errOut); stop {
		if p.AsJSON {
			emitDelegateError(out, errOut, true, serverTarget, p.SessionID, p.Agent, p.Model, "ephemeral_server", fmt.Sprintf("%s: cannot delegate against an ephemeral server", cmdName), "")
		}
		return code, true
	}

	var connErr strings.Builder
	connOut := errOut
	if p.AsJSON {
		connOut = &connErr
	}
	c, code := connect(connOut)
	if c == nil {
		if p.AsJSON {
			msg := strings.TrimSpace(connErr.String())
			if msg == "" {
				msg = "failed to connect to GoRex server"
			}
			emitDelegateError(out, errOut, true, serverTarget, p.SessionID, p.Agent, p.Model, "server_unreachable", msg, "")
		}
		return code, true
	}
	defer c.Close()

	h, err := c.Hello()
	if err != nil {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "server_error", err.Error(), "")
		return ExitServer, true
	}
	if !h.Can(rex.CapabilityDelegate) {
		emitDelegateError(out, errOut, p.AsJSON, serverTarget, p.SessionID, p.Agent, p.Model, "unsupported", fmt.Sprintf("%s: server does not support delegate; upgrade GoRex on that host", cmdName), "")
		return ExitFailed, true
	}

	hostLabel := serverTarget
	if hostLabel == "" {
		hostLabel = h.Host.Name
	}

	// Fetch result of an existing delegated session.
	if p.ResultSID != "" {
		res, err := c.DelegateResult(p.ResultSID)
		if err != nil {
			emitDelegateError(out, errOut, p.AsJSON, hostLabel, p.ResultSID, p.Agent, p.Model, "delegate_result_error", err.Error(), "")
			return ExitFailed, true
		}
		return emitDelegateResult(out, errOut, hostLabel, res, p.AsJSON), true
	}

	dir := p.Dir
	if p.Project != "" {
		raw, err := c.Layout()
		if err != nil {
			emitDelegateError(out, errOut, p.AsJSON, hostLabel, p.SessionID, p.Agent, p.Model, "server_error", err.Error(), "")
			return codeFor(err), true
		}
		st := layout.Parse(raw)
		proj, err := resolveProject(&st, p.Project, serverTarget == "")
		if err != nil {
			emitDelegateError(out, errOut, p.AsJSON, hostLabel, p.SessionID, p.Agent, p.Model, "unknown_project", fmt.Sprintf("%s: %v", cmdName, err), "")
			return codeFor(err), true
		}
		dir = proj.Dir
	}

	if p.DryRun {
		emitDryRun(out, hostLabel, p, dir)
		return ExitOK, true
	}

	if p.Progress {
		fmt.Fprintf(errOut, "[%s] launching %s on %s...\n", cmdName, p.Agent, hostLabel)
	}

	// Handle Ctrl-C during synchronous waits by cancelling the remote session.
	ctx, stop := signal.NotifyContext(onInterrupt(context.Background()), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Always start the remote turn asynchronously so we receive the session
	// handle immediately and never block a single RPC past the server's
	// keepalive timeout. For synchronous mode we then subscribe to OSC 7501
	// session events + periodic DelegateResult checks.
	var started rex.DelegateResult
	closeOnDone := false
	if p.SessionID != "" {
		sendAgent := p.Agent
		if sendAgent == "auto" {
			sendAgent = ""
		}
		started, err = c.DelegateSend(rex.DelegateSendOptions{
			SID:    p.SessionID,
			Prompt: p.Prompt,
			Agent:  sendAgent,
			Async:  true,
		})
	} else {
		closeOnDone = !p.Keep && !p.Async
		started, err = c.Delegate(rex.DelegateOptions{
			Agent:  p.Agent,
			Model:  p.Model,
			Dir:    dir,
			Name:   p.Name,
			Prompt: p.Prompt,
			Mode:   p.Mode,
			Resume: p.Resume,
			From:   delegateOrigin(),
			Labels: p.Labels,
			Keep:   true, // CLI closes cleanly after observing completion/failure when !p.Keep
			Async:  true,
		})
	}
	if err != nil {
		emitDelegateError(out, errOut, p.AsJSON, hostLabel, p.SessionID, p.Agent, p.Model, "delegate_launch_failed", err.Error(), "")
		return ExitFailed, true
	}

	if p.Progress {
		fmt.Fprintf(errOut, "[%s] session %s (%s) status=%s\n", cmdName, started.Session, started.Agent, started.Status)
	}

	if p.Async || started.Status != "running" {
		if closeOnDone && (started.Status == "completed" || started.Status == "failed") {
			_ = c.Kill(started.Session)
		}
		return emitDelegateResult(out, errOut, hostLabel, started, p.AsJSON), true
	}

	res, exitCode := waitDelegateSubscribed(ctx, c, hostLabel, started, p.Timeout, p.CancelOnTimeout, closeOnDone)
	if p.Progress {
		fmt.Fprintf(errOut, "[%s] session %s finished status=%s\n", cmdName, res.Session, res.Status)
	}
	if exitCode == ExitInterrupted {
		return ExitInterrupted, true
	}
	return emitDelegateResult(out, errOut, hostLabel, res, p.AsJSON), true
}

func emitDryRun(out io.Writer, host string, p delegateParams, dir string) {
	if p.AsJSON {
		WriteJSON(out, delegateDryRunOutput{
			Status:     "dry_run",
			Host:       host,
			PromptName: p.PromptName,
			Agent:      p.Agent,
			Model:      p.Model,
			Mode:       p.Mode,
			Dir:        dir,
			Name:       p.Name,
			Session:    p.SessionID,
			Resume:     p.Resume,
			Labels:     p.Labels,
			Prompt:     p.Prompt,
		})
		return
	}
	fmt.Fprintf(out, "dry-run: agent=%s", p.Agent)
	if p.Model != "" {
		fmt.Fprintf(out, " model=%s", p.Model)
	}
	fmt.Fprintf(out, " mode=%s", p.Mode)
	if dir != "" {
		fmt.Fprintf(out, " dir=%s", dir)
	}
	if p.Name != "" {
		fmt.Fprintf(out, " name=%s", p.Name)
	}
	fmt.Fprintf(out, "\n\n%s\n", p.Prompt)
}

// waitDelegateSubscribed subscribes to the server's OSC 7501 / session
// event stream and checks DelegateResult on each update (plus a 2s safety
// tick that keeps the control connection alive and handles agents without
// OSC 7501).
func waitDelegateSubscribed(
	ctx context.Context,
	c *rex.Client,
	hostLabel string,
	started rex.DelegateResult,
	timeout time.Duration,
	cancelOnTimeout bool,
	closeOnComplete bool,
) (rex.DelegateResult, int) {
	sid := started.Session
	_ = c.Subscribe()
	events := c.Events()

	var timerCh <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		timerCh = t.C
	}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()

	check := func() (rex.DelegateResult, bool, error) {
		r, err := c.DelegateResult(sid)
		if err != nil {
			return rex.DelegateResult{}, false, err
		}
		if r.Status != "running" {
			if closeOnComplete && (r.Status == "completed" || r.Status == "failed") {
				_ = c.Kill(sid)
			}
			return r, true, nil
		}
		return r, false, nil
	}

	// Check once immediately in case the turn already finished before Subscribe.
	if r, done, err := check(); err == nil && done {
		return r, ExitOK
	}

	for {
		select {
		case <-ctx.Done():
			_ = c.Kill(sid)
			return rex.DelegateResult{}, ExitInterrupted
		case <-timerCh:
			if cancelOnTimeout {
				_ = c.Kill(sid)
				r := started
				r.Status = "timeout"
				r.Error = "timed out waiting for delegated turn (session cancelled)"
				return r, ExitFailed
			}
			r := started
			r.Status = "running"
			r.Error = "timed out waiting for delegated turn (session still running)"
			return r, ExitOK
		case ev, ok := <-events:
			if !ok {
				// Connection dropped: return the session handle so the caller
				// can reconnect with wait / delegate --result instead of
				// spawning a duplicate task.
				r := started
				r.Status = "running"
				r.Error = fmt.Sprintf("connection to %s lost while waiting (session still running)", hostLabel)
				return r, ExitServer
			}
			r, done, err := check()
			if err == nil && done {
				return r, ExitOK
			}
			if ev.Kind == "takeover" && ev.Takeover != nil && ev.Takeover.SID == sid {
				if err != nil {
					r = started
				}
				r.Status = "taken_over"
				return r, ExitOK
			}
		case <-tick.C:
			r, done, err := check()
			if err != nil {
				out := started
				out.Status = "running"
				out.Error = err.Error()
				return out, ExitServer
			}
			if done {
				return r, ExitOK
			}
		}
	}
}

type delegateOutput struct {
	Host         string              `json:"host,omitempty"`
	ServerDir    string              `json:"serverDir,omitempty"`
	Session      string              `json:"session"`
	Agent        string              `json:"agent,omitempty"`
	Model        string              `json:"model,omitempty"`
	Mode         string              `json:"mode,omitempty"`
	Status       string              `json:"status"`
	ExitCode     int                 `json:"exitCode,omitempty"`
	AgentSession string              `json:"agentSession,omitempty"`
	Result       string              `json:"result,omitempty"`
	RawCapture   string              `json:"rawCapture,omitempty"`
	Error        string              `json:"error,omitempty"`
	ErrorCode    string              `json:"errorCode,omitempty"`
	Hint         string              `json:"hint,omitempty"`
	Timing       *rex.DelegateTiming `json:"timing,omitempty"`
}

func emitDelegateResult(out, errOut io.Writer, host string, r rex.DelegateResult, asJSON bool) int {
	if asJSON {
		WriteJSON(out, delegateOutput{
			Host:         host,
			ServerDir:    delegateServerDir(),
			Session:      r.Session,
			Agent:        r.Agent,
			Model:        r.Model,
			Mode:         r.Mode,
			Status:       r.Status,
			ExitCode:     r.ExitCode,
			AgentSession: r.AgentSession,
			Result:       r.Result,
			RawCapture:   r.RawCapture,
			Error:        r.Error,
			ErrorCode:    r.ErrorCode,
			Hint:         r.Hint,
			Timing:       r.Timing,
		})
	} else {
		if r.Result != "" {
			fmt.Fprintln(out, r.Result)
		} else if r.RawCapture != "" {
			fmt.Fprintln(out, r.RawCapture)
		} else {
			fmt.Fprintf(out, "%s (%s): %s\n", r.Session, r.Agent, r.Status)
		}
		if r.Status == "taken_over" && r.Error == "" {
			fmt.Fprintf(errOut, "%s (%s): taken over by user\n", r.Session, r.Agent)
		}
		if r.Error != "" {
			fmt.Fprintln(errOut, r.Error)
		}
		if r.Hint != "" {
			fmt.Fprintf(errOut, "hint: %s\n", r.Hint)
		}
	}
	switch r.Status {
	case "completed", "running", "taken_over":
		return ExitOK
	default:
		return ExitFailed
	}
}

// delegateServerDir is the directory of the server the turn went to, as
// --json prints it so a caller can assert where its task ran. A server
// reached with -S keeps its directory to itself, so this is empty then.
func delegateServerDir() string {
	if serverTarget != "" {
		return ""
	}
	return rex.Dir()
}

func delegateOrigin() string {
	host, _ := os.Hostname()
	sid := envSession()
	switch {
	case host != "" && sid != "":
		if len(sid) > 8 {
			sid = sid[:8]
		}
		return host + "/" + sid
	case host != "":
		return host
	case sid != "":
		return sid
	default:
		return ""
	}
}
