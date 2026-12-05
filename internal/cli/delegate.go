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
	Project         string
	Dir             string
	Name            string
	Prompt          string
	Mode            string
	SessionID       string
	Resume          string
	ResultSID       string
	Labels          map[string]string
	Async           bool
	Keep            bool
	Timeout         time.Duration
	CancelOnTimeout bool
	AsJSON          bool
	CmdName         string
}

func delegateCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("delegate", errOut)
	agent := fs.String("agent", "auto", "agent CLI ID (auto, claude, omp, codex, agy, devin)")
	dir := fs.String("dir", "", "working directory on the target host")
	name := fs.String("name", "", "tab label on the target host (defaults to a short prompt summary)")
	mode := fs.String("mode", "full", "execution mode hint (full, read-only, or yolo)")
	sessionID := fs.String("session", "", "existing delegated session ID for a warm follow-up turn")
	resume := fs.String("resume", "", "agent conversation ID for a cold follow-up")
	resultSID := fs.String("result", "", "fetch the latest result of a delegated session ID")
	var labelPairs stringList
	fs.Var(&labelPairs, "label", "attach KEY=VALUE label to the delegated session (repeatable)")
	async := fs.Bool("async", false, "return immediately after starting the turn")
	keep := fs.Bool("keep", false, "keep the delegated tab open after clean synchronous exit")
	timeout := fs.Duration("timeout", 10*time.Minute, "synchronous wait timeout (0 waits indefinitely)")
	cancelOnTimeout := fs.Bool("cancel-on-timeout", false, "kill the remote session if --timeout expires")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}

	labels, err := parseLabelMap(labelPairs)
	if err != nil {
		fmt.Fprintln(errOut, "gorex delegate:", err)
		return ExitUsage, true
	}

	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if *resultSID == "" && prompt == "" {
		fmt.Fprintln(errOut, "gorex delegate: prompt required after -- (or pass --result SESSION)")
		return ExitUsage, true
	}

	return runDelegate(delegateParams{
		Agent:           *agent,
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
		Timeout:         *timeout,
		CancelOnTimeout: *cancelOnTimeout,
		AsJSON:          *asJSON,
		CmdName:         "gorex delegate",
	}, out, errOut)
}

func runDelegate(p delegateParams, out, errOut io.Writer) (int, bool) {
	cmdName := p.CmdName
	if cmdName == "" {
		cmdName = "gorex delegate"
	}
	if p.Timeout < 0 {
		fmt.Fprintf(errOut, "%s: --timeout must not be negative\n", cmdName)
		return ExitUsage, true
	}
	if p.Mode != "full" && p.Mode != "read-only" && p.Mode != "yolo" {
		fmt.Fprintf(errOut, "%s: invalid --mode %q (want full, read-only, or yolo)\n", cmdName, p.Mode)
		return ExitUsage, true
	}
	if p.Project != "" && p.Dir != "" {
		fmt.Fprintf(errOut, "%s: use --project or --dir, not both\n", cmdName)
		return ExitUsage, true
	}
	if p.ResultSID == "" && strings.TrimSpace(p.Prompt) == "" {
		fmt.Fprintf(errOut, "%s: prompt must not be empty\n", cmdName)
		return ExitUsage, true
	}
	if code, stop := guardEphemeral(errOut); stop {
		return code, true
	}

	c, code := connect(errOut)
	if c == nil {
		return code, true
	}
	defer c.Close()

	h, err := c.Hello()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return ExitServer, true
	}
	if !h.Can(rex.CapabilityDelegate) {
		fmt.Fprintf(errOut, "%s: server does not support delegate; upgrade GoRex on that host\n", cmdName)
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
			fmt.Fprintln(errOut, err)
			return ExitFailed, true
		}
		return emitDelegateResult(out, errOut, hostLabel, res, p.AsJSON), true
	}

	dir := p.Dir
	if p.Project != "" {
		raw, err := c.Layout()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return codeFor(err), true
		}
		st := layout.Parse(raw)
		proj, err := resolveProject(&st, p.Project, serverTarget == "")
		if err != nil {
			fmt.Fprintf(errOut, "%s: %v\n", cmdName, err)
			return codeFor(err), true
		}
		dir = proj.Dir
	}

	// Handle Ctrl-C during synchronous waits by cancelling the remote session.
	ctx, stop := signal.NotifyContext(onInterrupt(context.Background()), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Always start the remote turn asynchronously so we receive the session
	// handle immediately and never block a single RPC past the server's
	// keepalive timeout. For synchronous mode we then subscribe to OSC 7501
	// session events + periodic DelegateResult checks.
	var started rex.DelegateResult
	closeOnComplete := false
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
		closeOnComplete = !p.Keep && !p.Async
		started, err = c.Delegate(rex.DelegateOptions{
			Agent:  p.Agent,
			Dir:    dir,
			Name:   p.Name,
			Prompt: p.Prompt,
			Mode:   p.Mode,
			Resume: p.Resume,
			From:   delegateOrigin(),
			Labels: p.Labels,
			Keep:   true, // CLI closes cleanly after observing completion when !p.Keep
			Async:  true,
		})
	}
	if err != nil {
		if p.AsJSON {
			WriteJSON(out, map[string]any{
				"host":      hostLabel,
				"session":   p.SessionID,
				"serverDir": delegateServerDir(),
				"error":     err.Error(),
			})
		} else {
			fmt.Fprintln(errOut, err)
		}
		return ExitFailed, true
	}

	if p.Async || started.Status != "running" {
		if closeOnComplete && started.Status == "completed" {
			_ = c.Kill(started.Session)
		}
		return emitDelegateResult(out, errOut, hostLabel, started, p.AsJSON), true
	}

	res, exitCode := waitDelegateSubscribed(ctx, c, hostLabel, started, p.Timeout, p.CancelOnTimeout, closeOnComplete)
	if exitCode == ExitInterrupted {
		return ExitInterrupted, true
	}
	return emitDelegateResult(out, errOut, hostLabel, res, p.AsJSON), true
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
			if closeOnComplete && r.Status == "completed" {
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
	Host         string `json:"host,omitempty"`
	ServerDir    string `json:"serverDir,omitempty"`
	Session      string `json:"session"`
	Agent        string `json:"agent,omitempty"`
	Mode         string `json:"mode,omitempty"`
	Status       string `json:"status"`
	ExitCode     int    `json:"exitCode,omitempty"`
	AgentSession string `json:"agentSession,omitempty"`
	Result       string `json:"result,omitempty"`
	RawCapture   string `json:"rawCapture,omitempty"`
	Error        string `json:"error,omitempty"`
}

func emitDelegateResult(out, errOut io.Writer, host string, r rex.DelegateResult, asJSON bool) int {
	if asJSON {
		WriteJSON(out, delegateOutput{
			Host:         host,
			ServerDir:    delegateServerDir(),
			Session:      r.Session,
			Agent:        r.Agent,
			Mode:         r.Mode,
			Status:       r.Status,
			ExitCode:     r.ExitCode,
			AgentSession: r.AgentSession,
			Result:       r.Result,
			RawCapture:   r.RawCapture,
			Error:        r.Error,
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
