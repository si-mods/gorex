package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"gorex/internal/rex"
)

func delegateCmd(args []string, out, errOut io.Writer) (int, bool) {
	fs := flagSet("delegate", errOut)
	agent := fs.String("agent", "auto", "agent CLI ID (auto, claude, omp, codex, agy, devin)")
	dir := fs.String("dir", "", "working directory on the target host")
	name := fs.String("name", "", "tab label on the target host (defaults to a short prompt summary)")
	mode := fs.String("mode", "full", "execution mode hint (full, read-only, or yolo)")
	sessionID := fs.String("session", "", "existing delegated session ID for a warm follow-up turn")
	resume := fs.String("resume", "", "agent conversation ID for a cold follow-up")
	resultSID := fs.String("result", "", "fetch the latest result of a delegated session ID")
	async := fs.Bool("async", false, "return immediately after starting the turn")
	keep := fs.Bool("keep", false, "keep the delegated tab open after clean synchronous exit")
	timeout := fs.Duration("timeout", 10*time.Minute, "synchronous wait timeout (0 waits indefinitely)")
	cancelOnTimeout := fs.Bool("cancel-on-timeout", false, "kill the remote session if --timeout expires")
	taskID := fs.String("id", "", "task ID: a repeat call with the same --owner and --id returns that instance")
	owner := fs.String("owner", "delegate", "lifecycle owner the --id belongs to")
	ttl := fs.Duration("ttl", 0, "close the idle or failed instance after this long (0 keeps it until closed)")
	asJSON := fs.Bool("json", false, "print JSON")
	if code, stop := parse(fs, args); stop {
		return code, true
	}

	if *timeout < 0 {
		fmt.Fprintln(errOut, "gorex delegate: --timeout must not be negative")
		return ExitUsage, true
	}
	if *ttl < 0 {
		fmt.Fprintln(errOut, "gorex delegate: --ttl must not be negative")
		return ExitUsage, true
	}
	if *mode != "full" && *mode != "read-only" && *mode != "yolo" {
		fmt.Fprintf(errOut, "gorex delegate: invalid --mode %q (want full, read-only, or yolo)\n", *mode)
		return ExitUsage, true
	}

	prompt := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if *resultSID == "" && prompt == "" {
		fmt.Fprintln(errOut, "gorex delegate: prompt required after -- (or pass --result SESSION)")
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
		fmt.Fprintln(errOut, "gorex delegate: server does not support delegate; upgrade GoRex on that host")
		return ExitFailed, true
	}

	hostLabel := serverTarget
	if hostLabel == "" {
		hostLabel = h.Host.Name
	}
	lifecycle := h.Can(rex.CapabilityLifecycle)
	if !lifecycle {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["id"] || set["owner"] || set["ttl"] {
			fmt.Fprintln(errOut, "gorex delegate: --id, --owner and --ttl need a GoRex server with the lifecycle protocol; upgrade GoRex on that host")
			return ExitFailed, true
		}
	}

	// Fetch result of an existing delegated session.
	if *resultSID != "" {
		res, rec, err := delegateResultOf(c, *resultSID, lifecycle)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return ExitFailed, true
		}
		return emitDelegateResult(out, errOut, hostLabel, res, rec, *asJSON), true
	}

	// Handle Ctrl-C during synchronous waits by cancelling the remote session.
	ctx, stop := signal.NotifyContext(onInterrupt(context.Background()), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Always start the remote turn asynchronously so we receive the session
	// handle immediately and never block a single RPC past the server's
	// keepalive timeout. For synchronous mode we then subscribe to OSC 7501
	// session events + periodic DelegateResult checks. The spawn goes through
	// the lifecycle protocol when the server serves it (CapabilityLifecycle):
	// a repeat call with the same --owner and --id returns the instance that
	// is already there (docs/MOD-017-lifecycle.md). An older server keeps the
	// "delegate" ops.
	var started rex.DelegateResult
	var lc *rex.Lifecycle
	closeOnComplete := false
	switch {
	case *sessionID != "" && lifecycle:
		rec, gerr := delegateLifecycleOf(c, *sessionID)
		if gerr != nil {
			err = gerr
			break
		}
		res, serr := c.LifecycleSend(rex.LifecycleSendOptions{
			ID: rec.ID, Owner: rec.Owner, Prompt: prompt, Async: true,
		})
		if serr != nil {
			err = serr
			break
		}
		started, lc = res.Delegate, res.Lifecycle
	case *sessionID != "":
		started, err = c.DelegateSend(rex.DelegateSendOptions{
			SID:    *sessionID,
			Prompt: prompt,
			Async:  true,
		})
	case lifecycle:
		closeOnComplete = !*keep && !*async
		res, serr := c.LifecycleSpawn(rex.LifecycleSpawnOptions{
			ID:            *taskID,
			Owner:         *owner,
			Kind:          "agent",
			Dir:           *dir,
			Name:          *name,
			Agent:         rex.LifecycleAgentSpec{ID: *agent, Mode: *mode, Resume: *resume},
			Prompt:        prompt,
			Keep:          *keep,
			KeepBranch:    true,
			TTLMs:         ttl.Milliseconds(),
			ParentSession: delegateOrigin(),
			WaitUntil:     "ready",
		})
		if serr != nil {
			err = serr
			break
		}
		started, lc = delegateResultFromLifecycle(res.Lifecycle), res.Lifecycle
	default:
		closeOnComplete = !*keep && !*async
		started, err = c.Delegate(rex.DelegateOptions{
			Agent:  *agent,
			Dir:    *dir,
			Name:   *name,
			Prompt: prompt,
			Mode:   *mode,
			Resume: *resume,
			From:   delegateOrigin(),
			Keep:   true, // CLI closes cleanly after observing completion when !*keep
			Async:  true,
		})
	}
	if err != nil {
		if *asJSON {
			WriteJSON(out, map[string]any{
				"host":      hostLabel,
				"session":   *sessionID,
				"serverDir": delegateServerDir(),
				"error":     err.Error(),
			})
		} else {
			fmt.Fprintln(errOut, err)
		}
		return ExitFailed, true
	}

	// closeTab ends a tab the CLI keeps for a synchronous caller that did not
	// ask for --keep: a lifecycle close, which keeps the worktree, else the
	// legacy kill.
	closeTab := func(sid string) {
		if lc != nil {
			_, _ = c.LifecycleClose(rex.LifecycleCloseOptions{ID: lc.ID, Owner: lc.Owner, KeepBranch: true, Force: true})
			return
		}
		_ = c.Kill(sid)
	}

	if *async || started.Status != "running" {
		if closeOnComplete && started.Status == "completed" {
			closeTab(started.Session)
		}
		return emitDelegateResult(out, errOut, hostLabel, started, refreshDelegateLifecycle(c, lc, *asJSON), *asJSON), true
	}

	res, exitCode := waitDelegateSubscribed(ctx, c, hostLabel, started, *timeout, *cancelOnTimeout, closeOnComplete, closeTab)
	if exitCode == ExitInterrupted {
		return ExitInterrupted, true
	}
	return emitDelegateResult(out, errOut, hostLabel, res, refreshDelegateLifecycle(c, lc, *asJSON), *asJSON), true
}

// refreshDelegateLifecycle reads the lifecycle record again, as the turn and
// a close changed its state since the spawn answered.
func refreshDelegateLifecycle(c *rex.Client, lc *rex.Lifecycle, asJSON bool) *rex.Lifecycle {
	if !asJSON || lc == nil {
		return lc
	}
	if g, err := c.LifecycleGet(rex.LifecycleGetOptions{ID: lc.ID, Owner: lc.Owner}); err == nil {
		return g.Lifecycle
	}
	return lc
}

// delegateResultOf reads the status and result of a delegated session: its
// lifecycle record when the server manages one, else the "delegate.result"
// op (a server that predates the lifecycle protocol, or a session that is
// not a delegated tab).
func delegateResultOf(c *rex.Client, sid string, lifecycle bool) (rex.DelegateResult, *rex.Lifecycle, error) {
	if lifecycle {
		rec, err := delegateLifecycleOf(c, sid)
		if err == nil {
			return delegateResultFromLifecycle(rec), rec, nil
		}
		if !strings.Contains(err.Error(), "no lifecycle") {
			return rex.DelegateResult{}, nil, err
		}
	}
	res, err := c.DelegateResult(sid)
	return res, nil, err
}

// delegateLifecycleOf reads the lifecycle a --session or --result argument
// names: by its ID, else by the session ID of one of its panes.
func delegateLifecycleOf(c *rex.Client, idOrSID string) (*rex.Lifecycle, error) {
	if g, err := c.LifecycleGet(rex.LifecycleGetOptions{ID: idOrSID, IncludeCapture: true}); err == nil {
		return g.Lifecycle, nil
	}
	g, err := c.LifecycleGet(rex.LifecycleGetOptions{SID: idOrSID, IncludeCapture: true})
	if err != nil {
		return nil, err
	}
	return g.Lifecycle, nil
}

// delegateResultFromLifecycle maps a lifecycle record onto the fields
// delegate has always printed, so --result and --json keep them.
func delegateResultFromLifecycle(l *rex.Lifecycle) rex.DelegateResult {
	res := rex.DelegateResult{
		Session:      l.PrimarySID(),
		Agent:        l.Agent.ID,
		Mode:         l.Agent.Mode,
		Status:       delegateStatusOfLifecycle(l),
		AgentSession: l.Agent.AgentSession,
		Result:       l.Result,
		RawCapture:   l.RawCapture,
		Error:        l.Error,
	}
	for _, p := range l.Panes {
		if p.SID == res.Session {
			res.ExitCode = p.ExitCode
			break
		}
	}
	if res.Result != "" && res.Status != "blocked" && res.Status != "failed" {
		res.RawCapture = ""
	}
	return res
}

// delegateStatusOfLifecycle is the lifecycle state in delegate's words.
func delegateStatusOfLifecycle(l *rex.Lifecycle) string {
	switch l.State {
	case rex.LifecycleFailed:
		return "failed"
	case rex.LifecycleIdle, rex.LifecycleClosed:
		return "completed"
	case rex.LifecycleBusy:
		if l.Substatus == "blocked" {
			return "blocked"
		}
	}
	return "running"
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
	closeTab func(sid string),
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
				closeTab(sid)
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
		case _, ok := <-events:
			if !ok {
				// Connection dropped: return the session handle so the caller
				// can reconnect with wait / delegate --result instead of
				// spawning a duplicate task.
				r := started
				r.Status = "running"
				r.Error = fmt.Sprintf("connection to %s lost while waiting (session still running)", hostLabel)
				return r, ExitServer
			}
			if r, done, err := check(); err == nil && done {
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
	Host         string             `json:"host,omitempty"`
	ServerDir    string             `json:"serverDir,omitempty"`
	Session      string             `json:"session"`
	Agent        string             `json:"agent,omitempty"`
	Mode         string             `json:"mode,omitempty"`
	Status       string             `json:"status"`
	ExitCode     int                `json:"exitCode,omitempty"`
	AgentSession string             `json:"agentSession,omitempty"`
	Result       string             `json:"result,omitempty"`
	RawCapture   string             `json:"rawCapture,omitempty"`
	Error        string             `json:"error,omitempty"`
	Lifecycle    *delegateLifecycle `json:"lifecycle,omitempty"`
}

// delegateLifecycle names the lifecycle instance a delegate call used, for
// a caller that repeats the call by its (owner, id).
type delegateLifecycle struct {
	ID    string `json:"id"`
	Owner string `json:"owner"`
	State string `json:"state"`
}

func emitDelegateResult(out, errOut io.Writer, host string, r rex.DelegateResult, lc *rex.Lifecycle, asJSON bool) int {
	if asJSON {
		var life *delegateLifecycle
		if lc != nil {
			life = &delegateLifecycle{ID: lc.ID, Owner: lc.Owner, State: string(lc.State)}
		}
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
			Lifecycle:    life,
		})
	} else {
		if r.Result != "" {
			fmt.Fprintln(out, r.Result)
		} else if r.RawCapture != "" {
			fmt.Fprintln(out, r.RawCapture)
		} else {
			fmt.Fprintf(out, "%s (%s): %s\n", r.Session, r.Agent, r.Status)
		}
		if r.Error != "" {
			fmt.Fprintln(errOut, r.Error)
		}
	}
	switch r.Status {
	case "completed", "running":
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
	sid := os.Getenv("GOREX_SESSION")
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
